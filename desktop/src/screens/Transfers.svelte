<!--
  傳送: every phone of this run as a card (progress, speed, time left), and
  their files below. Clicking a card narrows the list to that phone.
-->
<script lang="ts">
  import FileName from '../components/FileName.svelte';
  import Icon from '../components/Icon.svelte';
  import { api, type Device, type FileRow, type FileState } from '../lib/api';
  import { clockTime, fileKind, formatBytes, formatEta, formatSpeed, percent } from '../lib/format';
  import { act, app, deviceList, fileKey } from '../lib/store.svelte';

  type Filter = 'all' | 'active' | 'done' | 'problem';

  /** Rows rendered at most; the rest are summarised (a phone can send 1000+). */
  const MAX_ROWS = 300;

  const GROUPS: Record<Exclude<Filter, 'all'>, FileState[]> = {
    active: ['waiting', 'uploading', 'verifying'],
    done: ['done', 'skipped'],
    problem: ['failed'],
  };
  /** In-flight first, then problems, then waiting, then finished. */
  const ORDER: Record<FileState, number> = { uploading: 0, verifying: 1, failed: 2, waiting: 3, done: 4, skipped: 4 };

  let selected = $state<string | null>(null);
  let filter = $state<Filter>('all');

  const devices = $derived(deviceList());
  const byId = $derived(Object.fromEntries(devices.map((d) => [d.id, d])));
  const active = $derived(devices.filter((d) => d.active));
  const totalSpeed = $derived(active.reduce((sum, d) => sum + d.speed, 0));

  const inScope = $derived(
    Object.values(app.transfers.files).filter((f) => selected === null || f.deviceId === selected),
  );
  const counts = $derived({
    all: inScope.length,
    active: inScope.filter((f) => GROUPS.active.includes(f.state)).length,
    done: inScope.filter((f) => GROUPS.done.includes(f.state)).length,
    problem: inScope.filter((f) => GROUPS.problem.includes(f.state)).length,
  });
  const rows = $derived(
    inScope
      .filter((f) => filter === 'all' || GROUPS[filter].includes(f.state))
      .sort((a, b) => ORDER[a.state] - ORDER[b.state] || b.updatedAt.localeCompare(a.updatedAt)),
  );

  const TABS: { id: Filter; label: string }[] = [
    { id: 'all', label: '全部' },
    { id: 'active', label: '進行中' },
    { id: 'done', label: '完成' },
    { id: 'problem', label: '有問題' },
  ];

  function deviceLabel(d: Device): string {
    return `${d.name}（${d.addr}）`;
  }

  /** "60 / 128 個 · 1.6 GB / 3.4 GB" */
  function countLine(d: Device): string {
    const line = `${d.stored + d.skipped + d.failed} / ${d.total} 個`;
    return d.neededBytes > 0 ? `${line} · ${formatBytes(d.receivedBytes)} / ${formatBytes(d.neededBytes)}` : line;
  }

  /** "38 MB/s · 約 2 分鐘" while sending, "已完成 · 略過 3" after. */
  function rateLine(d: Device): string {
    if (d.active) {
      const eta = formatEta(d.neededBytes - d.receivedBytes, d.speed);
      return eta ? `${formatSpeed(d.speed)} · ${eta}` : formatSpeed(d.speed);
    }
    const parts = ['已完成'];
    if (d.skipped) parts.push(`略過 ${d.skipped}`);
    if (d.failed) parts.push(`失敗 ${d.failed}`);
    return parts.join(' · ');
  }

  /** "iPhone（192.168.1.42）· 512 MB", without the phone when one is selected. */
  function fileMeta(f: FileRow): string {
    const dev = byId[f.deviceId];
    return !selected && dev ? `${deviceLabel(dev)} · ${formatBytes(f.size)}` : formatBytes(f.size);
  }

  function statusText(f: FileRow): string {
    switch (f.state) {
      case 'waiting':
        return '等待手機傳送';
      case 'uploading':
        return `接收中 ${percent(f.received, f.size)}%`;
      case 'verifying':
        return '驗證中';
      case 'done':
        return '已存好';
      case 'skipped':
        return f.reason || '已略過';
      case 'failed':
        return f.reason || '失敗';
    }
  }

  function summaryLine(): string {
    const parts: string[] = [];
    if (active.length > 0) parts.push(`${active.length} 台正在傳送`);
    const finished = devices.length - active.length;
    if (finished > 0) parts.push(`${finished} 台已完成`);
    if (totalSpeed > 0) parts.push(`合計 ${formatSpeed(totalSpeed)}`);
    return parts.join(' · ');
  }
</script>

<div class="mx-auto flex max-w-5xl flex-col gap-6">
  <header class="flex flex-wrap items-end justify-between gap-x-4 gap-y-2">
    <div>
      <h1 class="text-2xl font-semibold tracking-tight">傳送</h1>
      <p class="mt-1.5 text-[15px] text-muted">每個檔案收到後都會先驗證內容完整，才存進輸出資料夾。</p>
    </div>
    {#if devices.length > 0}
      <p class="text-sm text-muted tabular-nums">{summaryLine()}</p>
    {/if}
  </header>

  {#if devices.length === 0}
    <div class="flex flex-col items-center rounded-2xl border border-dashed border-line px-6 py-14 text-center">
      <span class="grid size-12 place-items-center rounded-xl bg-surface text-muted"><Icon name="transfer" size={24} /></span>
      <p class="mt-4 font-semibold">還沒有手機傳檔案</p>
      <p class="mt-1 text-sm text-muted">用手機掃描 QR code 連線後，傳送進度會出現在這裡。</p>
      <button type="button" onclick={() => (app.screen = 'connect')} class="mt-5 min-h-10 rounded-lg bg-accent px-4 text-sm font-semibold text-accent-ink">前往連線手機</button>
    </div>
  {:else}
    <section aria-labelledby="devices-title">
      <h2 id="devices-title" class="mb-2.5 text-[15px] font-semibold">這次連線的手機</h2>
      <div class="grid grid-cols-[repeat(auto-fill,minmax(280px,1fr))] gap-3">
        {#each devices as d (d.id)}
          {@const on = selected === d.id}
          {@const pct = percent(d.receivedBytes, d.neededBytes)}
          <button
            type="button"
            aria-pressed={on}
            onclick={() => (selected = on ? null : d.id)}
            class="flex flex-col gap-3 rounded-2xl p-4 text-left {on ? 'border-2 border-accent bg-accent-soft/40 -m-px' : 'border border-line hover:bg-surface/50'}"
          >
            <span class="flex items-center gap-2.5">
              <span class="grid size-9 shrink-0 place-items-center rounded-lg {d.active ? 'bg-accent-soft text-accent-text' : 'bg-success/10 text-success'}"><Icon name="phone" /></span>
              <span class="flex min-w-0 flex-1 flex-col">
                <span class="font-semibold">{d.name}</span>
                <span class="text-xs text-muted tabular-nums">{d.addr} · {clockTime(d.connectedAt)} 連線</span>
              </span>
              {#if d.active}
                <span class="text-xl font-semibold tabular-nums">{pct}%</span>
              {:else}
                <Icon name="check-circle" size={22} class="text-success" />
              {/if}
            </span>
            <progress max="100" value={pct} aria-label="{deviceLabel(d)} 的進度" class="bar {d.active ? '' : 'bar-success'}"></progress>
            <span class="flex flex-wrap justify-between gap-x-3 gap-y-1 text-[13px] tabular-nums">
              <span>{countLine(d)}</span>
              <span class="text-muted">{rateLine(d)}</span>
            </span>
          </button>
        {/each}
      </div>
    </section>

    <section aria-labelledby="files-title">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <h2 id="files-title" class="text-[15px] font-semibold">
            {selected && byId[selected] ? `${deviceLabel(byId[selected])}的檔案` : '全部手機的檔案'}
          </h2>
          {#if selected}
            <button type="button" onclick={() => (selected = null)} class="min-h-8 px-1 text-[13px] font-semibold text-accent-text">顯示全部手機</button>
          {/if}
        </div>
        <div role="group" aria-label="篩選狀態" class="flex flex-wrap gap-1 rounded-lg bg-surface p-1">
          {#each TABS as tab (tab.id)}
            <button
              type="button"
              aria-pressed={filter === tab.id}
              onclick={() => (filter = tab.id)}
              class="min-h-8 rounded-md px-3 text-[13px] {filter === tab.id ? 'bg-canvas font-semibold shadow-sm' : 'font-medium text-muted'}"
            >
              {tab.label} <span class="tabular-nums">{counts[tab.id]}</span>
            </button>
          {/each}
        </div>
      </div>

      {#if rows.length === 0}
        <p class="rounded-xl border border-dashed border-line p-6 text-center text-sm text-muted">這個分類目前沒有檔案。</p>
      {:else}
        <ul class="divide-y divide-line rounded-xl border border-line">
          {#each rows.slice(0, MAX_ROWS) as f (fileKey(f))}
            <li class="flex flex-wrap items-center gap-x-3 gap-y-2 px-4 py-2.5 [content-visibility:auto] [contain-intrinsic-size:auto_none_auto_56px]">
              <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-surface text-muted"><Icon name={fileKind(f.name)} size={16} /></span>
              <span class="flex min-w-0 flex-[1_1_220px] flex-col">
                <FileName name={f.name} class="text-sm font-medium" />
                <span class="text-xs text-muted tabular-nums">{fileMeta(f)}</span>
              </span>
              <span class="flex min-w-0 flex-[1_1_240px] flex-col gap-1.5">
                <span class="flex items-center gap-2 text-[13px] {f.state === 'failed' ? 'text-danger' : f.state === 'skipped' || f.state === 'waiting' ? 'text-muted' : ''}">
                  {#if f.state === 'done'}
                    <Icon name="check-circle" class="shrink-0 text-success" />
                  {:else if f.state === 'skipped'}
                    <Icon name="minus-circle" class="shrink-0" />
                  {:else if f.state === 'failed'}
                    <Icon name="alert" class="shrink-0" />
                  {:else if f.state !== 'waiting'}
                    <span class="size-4 shrink-0 animate-spin rounded-full border-2 border-accent border-r-transparent motion-reduce:[animation-duration:3s]" aria-hidden="true"></span>
                  {/if}
                  <span class="min-w-0 flex-1">{statusText(f)}</span>
                  {#if f.state === 'done' && f.path}
                    <button type="button" onclick={() => act(() => api.revealFile(f.path!))} aria-label="在資料夾中顯示 {f.name}"
                      class="min-h-8 shrink-0 rounded-md px-2 text-[13px] font-semibold text-accent-text hover:bg-surface">顯示</button>
                  {/if}
                </span>
                {#if f.state === 'uploading'}
                  <progress max="100" value={percent(f.received, f.size)} aria-label={f.name} class="bar h-1"></progress>
                {/if}
              </span>
            </li>
          {/each}
        </ul>
        {#if rows.length > MAX_ROWS}
          <p class="mt-2 text-center text-[13px] text-muted">還有 {rows.length - MAX_ROWS} 個檔案沒有列出。用上面的篩選縮小範圍。</p>
        {/if}
      {/if}
    </section>
  {/if}
</div>
