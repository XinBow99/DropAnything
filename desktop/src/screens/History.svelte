<!--
  紀錄: every file stored in the current output folder, newest first, grouped
  by day, with search and a type filter. Reads the folder's index; refreshes
  when new files arrive.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import FileName from '../components/FileName.svelte';
  import Icon from '../components/Icon.svelte';
  import { api, errorText, on, type HistoryItem } from '../lib/api';
  import { categoryLabel, clockTime, dayKey, dayLabel, fileKind, formatBytes } from '../lib/format';
  import { act, app } from '../lib/store.svelte';

  type Kind = 'all' | 'image' | 'video' | 'file';

  /** Rows rendered at most; a long-used folder can hold tens of thousands. */
  const MAX_ROWS = 500;

  const TABS: { id: Kind; label: string }[] = [
    { id: 'all', label: '全部' },
    { id: 'image', label: '照片' },
    { id: 'video', label: '影片' },
    { id: 'file', label: '其他檔案' },
  ];

  let items = $state<HistoryItem[] | null>(null);
  let loadError = $state('');
  let query = $state('');
  let kind = $state<Kind>('all');
  /** Smart-sorting category to show; '' = all. */
  let category = $state('');

  async function load(): Promise<void> {
    try {
      items = await api.getHistory();
      loadError = '';
    } catch (err) {
      loadError = errorText(err);
      items = [];
    }
  }

  onMount(() => {
    void load();
    // New files arrive in bursts; reload once things settle.
    let timer: ReturnType<typeof setTimeout> | undefined;
    const reload = () => {
      clearTimeout(timer);
      timer = setTimeout(load, 800);
    };
    let lastDir = app.status?.outputDir;
    let lastOk = app.status?.outputOk;
    const offDone = on('file:done', reload);
    // Also sent for every bit of download progress, which changes no file.
    let lastSorted = '';
    const offSmart = on('smart:changed', (s) => {
      const sorted = `${s.pending}/${s.failed}`;
      if (sorted !== lastSorted) reload();
      lastSorted = sorted;
    });
    const offStatus = on('status:changed', (s) => {
      // The output folder changed or came back: its index is a different one.
      if (s.outputDir !== lastDir || s.outputOk !== lastOk) reload();
      lastDir = s.outputDir;
      lastOk = s.outputOk;
    });
    return () => {
      clearTimeout(timer);
      offDone();
      offSmart();
      offStatus();
    };
  });

  const kindOf = (i: HistoryItem) => fileKind(i.name, i.mime);
  const categories = $derived([...new Set((items ?? []).map(categoryLabel).filter(Boolean))].sort((a, b) => a.localeCompare(b, 'zh-Hant')));
  // A category can disappear (the last photo got sorted); then show everything.
  const activeCategory = $derived(categories.includes(category) ? category : '');
  const totalBytes = $derived((items ?? []).reduce((sum, i) => sum + i.size, 0));
  const matches = $derived.by(() => {
    const q = query.trim().toLowerCase();
    return (items ?? []).filter((i) => (kind === 'all' || kindOf(i) === kind) && (!activeCategory || categoryLabel(i) === activeCategory) && (!q || i.name.toLowerCase().includes(q)));
  });
  const groups = $derived.by(() => {
    const out: { key: string; label: string; rows: HistoryItem[] }[] = [];
    const now = new Date();
    for (const item of matches.slice(0, MAX_ROWS)) {
      const key = dayKey(item.storedAt);
      let group = out[out.length - 1];
      if (!group || group.key !== key) {
        group = { key, label: dayLabel(item.storedAt, now), rows: [] };
        out.push(group);
      }
      group.rows.push(item);
    }
    return out;
  });
</script>

<div class="mx-auto flex max-w-5xl flex-col gap-5">
  <header class="flex flex-wrap items-end justify-between gap-x-4 gap-y-2">
    <div>
      <h1 class="text-2xl font-semibold tracking-tight">紀錄</h1>
      <p class="mt-1.5 text-[15px] text-muted">存在 <span class="font-medium text-ink">{app.status?.outputDir ?? '輸出資料夾'}</span> 的檔案。</p>
    </div>
    {#if items && items.length > 0}
      <p class="text-sm text-muted tabular-nums">共 {items.length.toLocaleString()} 個檔案 · {formatBytes(totalBytes)}</p>
    {/if}
  </header>

  {#if app.error}
    <p role="alert" class="rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">{app.error}</p>
  {/if}

  {#if loadError}
    <p role="alert" class="rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">{loadError}</p>
  {:else if items === null}
    <p class="py-10 text-center text-sm text-muted">讀取中…</p>
  {:else if items.length === 0}
    <div class="flex flex-col items-center rounded-2xl border border-dashed border-line px-6 py-14 text-center">
      <span class="grid size-12 place-items-center rounded-xl bg-surface text-muted"><Icon name="history" size={24} /></span>
      <p class="mt-4 font-semibold">還沒有收到檔案</p>
      <p class="mt-1 text-sm text-muted">從手機傳來的檔案會列在這裡。</p>
    </div>
  {:else}
    <div class="flex flex-wrap items-center gap-3">
      <label class="flex min-h-10 min-w-64 flex-1 items-center gap-2 rounded-lg border border-line px-3 focus-within:border-accent">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" class="shrink-0 text-muted" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
        <span class="sr-only">搜尋檔名</span>
        <input type="search" bind:value={query} placeholder="搜尋檔名" class="h-9 min-w-0 flex-1 bg-transparent text-sm outline-none" />
      </label>
      <div role="group" aria-label="檔案類型" class="flex flex-wrap gap-1 rounded-lg bg-surface p-1">
        {#each TABS as tab (tab.id)}
          <button
            type="button"
            aria-pressed={kind === tab.id}
            onclick={() => (kind = tab.id)}
            class="min-h-8 rounded-md px-3 text-[13px] {kind === tab.id ? 'bg-canvas font-semibold shadow-sm' : 'font-medium text-muted'}"
          >{tab.label}</button>
        {/each}
      </div>
      {#if categories.length > 0}
        <label class="flex items-center gap-2 text-sm">
          <span class="text-muted">分類</span>
          <select bind:value={() => activeCategory, (v) => (category = v)} class="min-h-10 rounded-lg border border-line bg-canvas px-2.5 text-sm">
            <option value="">全部</option>
            {#each categories as c (c)}<option value={c}>{c}</option>{/each}
          </select>
        </label>
      {/if}
    </div>

    {#if matches.length === 0}
      <p class="rounded-xl border border-dashed border-line p-8 text-center text-sm text-muted">找不到符合的檔案。</p>
    {:else}
      {#each groups as group (group.key)}
        <section aria-labelledby="day-{group.key}">
          <h2 id="day-{group.key}" class="mb-2 flex items-baseline gap-2 text-sm font-semibold">
            {group.label}
            <span class="text-[13px] font-normal text-muted">{group.rows.length} 個</span>
          </h2>
          <ul class="divide-y divide-line rounded-xl border border-line">
            {#each group.rows as item (item.hash)}
              <li class="flex items-center gap-3 py-2.5 pr-3 pl-3.5 [content-visibility:auto] [contain-intrinsic-size:auto_none_auto_56px]">
                <span class="grid size-9 shrink-0 place-items-center rounded-lg bg-surface text-muted"><Icon name={kindOf(item)} /></span>
                <span class="flex min-w-0 flex-1 flex-col">
                  <FileName name={item.name} class="text-sm font-medium" />
                  <span class="text-[13px] text-muted tabular-nums">{clockTime(item.storedAt)} · {formatBytes(item.size)}</span>
                </span>
                {#if categoryLabel(item)}
                  <span class="shrink-0 rounded-md px-2.5 py-1 text-[13px] font-semibold {item.smart ? 'text-muted' : 'bg-surface'}">{categoryLabel(item)}</span>
                {/if}
                <button
                  type="button"
                  onclick={() => act(() => api.revealFile(item.path))}
                  aria-label="在資料夾中顯示 {item.name}"
                  class="min-h-9 shrink-0 rounded-lg bg-surface px-3 text-[13px] font-semibold"
                >在資料夾中顯示</button>
              </li>
            {/each}
          </ul>
        </section>
      {/each}
      {#if matches.length > MAX_ROWS}
        <p class="text-center text-[13px] text-muted">還有 {(matches.length - MAX_ROWS).toLocaleString()} 個較舊的檔案沒有列出。用搜尋或篩選縮小範圍。</p>
      {/if}
    {/if}
  {/if}
</div>
