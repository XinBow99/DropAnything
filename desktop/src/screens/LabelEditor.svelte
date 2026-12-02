<!--
  Adds or edits one of the user's labels: a name plus any mix of reference
  pictures and texts. 試試看 shows where a photo would go, with unsaved changes,
  without moving anything.
-->
<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import SettingsGroup from '../components/SettingsGroup.svelte';
  import { api, errorText, type Label } from '../lib/api';
  import { toBase64 } from '../lib/format';
  import { app } from '../lib/store.svelte';
  import { labelRefs, refUrl, thumbnail, tryPhoto } from '../smart/client';
  import type { LabelRefs } from '../smart/protocol';

  let { label, onclose }: { label: Label | null; onclose: () => void } = $props();

  interface Picture {
    key: string;
    src: string;
    /** Set for pictures that are not saved yet. */
    bytes?: Uint8Array<ArrayBuffer>;
  }

  // The editor works on its own copy; it is re-created for every label.
  const original = untrack(() => label);
  let nextKey = 0;
  let name = $state(original?.name ?? '');
  let pictures = $state.raw<Picture[]>((original?.images ?? []).map((id) => ({ key: id, src: refUrl(id) })));
  let texts = $state((original?.texts ?? []).map((value) => ({ key: nextKey++, value })));

  let error = $state('');
  let busy = $state(false);
  let confirming = $state(false);
  let trial = $state<{ photo: string; title: string; detail: string } | null>(null);
  let trying = $state(false);

  const filled = $derived(texts.map((t) => t.value.trim()).filter(Boolean));
  const valid = $derived(name.trim() !== '' && pictures.length + filled.length > 0);
  const canTry = $derived(app.smart?.model.state === 'ready' && app.gpu !== false);

  const release = (p: Picture) => p.bytes && URL.revokeObjectURL(p.src);
  onDestroy(() => {
    pictures.forEach(release);
    if (trial) URL.revokeObjectURL(trial.photo);
  });

  async function addPictures(event: Event & { currentTarget: HTMLInputElement }): Promise<void> {
    const input = event.currentTarget;
    const files = [...(input.files ?? [])];
    input.value = ''; // picking the same file again fires change again
    error = '';
    busy = true;
    for (const file of files) {
      try {
        const bytes = await thumbnail(file);
        const src = URL.createObjectURL(new Blob([bytes], { type: 'image/jpeg' }));
        pictures = [...pictures, { key: `new-${crypto.randomUUID()}`, src, bytes }];
      } catch {
        error = `無法讀取「${file.name}」，請換一張圖片。`;
      }
    }
    busy = false;
  }

  function removePicture(picture: Picture): void {
    release(picture);
    pictures = pictures.filter((p) => p !== picture);
  }

  async function save(): Promise<void> {
    error = '';
    busy = true;
    try {
      await api.saveLabel({
        id: original?.id ?? '',
        name,
        images: pictures.filter((p) => !p.bytes).map((p) => p.key),
        newImages: pictures.flatMap((p) => (p.bytes ? [toBase64(p.bytes)] : [])),
        texts: filled,
      });
      onclose();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }

  async function remove(): Promise<void> {
    if (!original) return;
    error = '';
    try {
      await api.deleteLabel(original.id);
      onclose();
    } catch (err) {
      error = errorText(err);
    }
  }

  async function tryIt(event: Event & { currentTarget: HTMLInputElement }): Promise<void> {
    const input = event.currentTarget;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    trying = true;
    error = '';
    if (trial) URL.revokeObjectURL(trial.photo);
    trial = null;
    const mine = name.trim() || '這個標籤';
    const draft: LabelRefs = {
      name: mine,
      texts: filled,
      images: pictures.map((p) => (p.bytes ? { key: p.key, bytes: p.bytes } : { key: p.key, url: p.src })),
    };
    try {
      const others = (await api.listLabels()).filter((l) => l.id !== original?.id).map(labelRefs);
      const { category, by } = await tryPhoto(file, [draft, ...others]);
      const preview = URL.createObjectURL(new Blob([await thumbnail(file)], { type: 'image/jpeg' }));
      trial = {
        photo: preview,
        title: category || 'Photos/年/月',
        detail: by === 'image' ? '和參照圖片很像' : by === 'text' ? '符合文字描述' : '沒有把握，不搬動',
      };
    } catch (err) {
      error = `試不了這張照片：${errorText(err)}`;
    } finally {
      trying = false;
    }
  }
</script>

<header class="flex items-center gap-3">
  <button type="button" onclick={onclose} class="min-h-11 text-[15px] text-accent-text">取消</button>
  <h2 class="flex-1 text-center text-lg font-semibold">{original ? '編輯標籤' : '新增標籤'}</h2>
  <button type="button" onclick={save} disabled={!valid || busy} class="min-h-11 text-[15px] font-semibold text-accent-text disabled:text-muted">儲存</button>
</header>

{#if error}
  <p role="alert" class="rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>
{/if}

<SettingsGroup>
  <div class="row">
    <label for="label-name" class="shrink-0">標籤名稱</label>
    <input id="label-name" type="text" bind:value={name} maxlength="40" autocomplete="off" aria-describedby="label-path" placeholder="我的水瓶"
      class="min-h-9 min-w-0 flex-1 rounded-md bg-transparent px-2 text-right" />
  </div>
  {#snippet note()}<p id="label-path">照片會放到 Photos/{name.trim() || '標籤名稱'}/年/月</p>{/snippet}
</SettingsGroup>

<SettingsGroup title="參照圖片">
  {#if pictures.length > 0}
    <ul class="grid grid-cols-[repeat(auto-fill,minmax(6.5rem,1fr))] gap-3 p-4">
      {#each pictures as picture, i (picture.key)}
        <li class="flex flex-col">
          <img src={picture.src} alt="參照圖片 {i + 1}" class="aspect-square w-full rounded-lg bg-inset object-cover" />
          <button type="button" onclick={() => removePicture(picture)} aria-label="移除參照圖片 {i + 1}" class="min-h-9 text-[13px] text-danger">移除</button>
        </li>
      {/each}
    </ul>
  {/if}
  <label class="row relative cursor-pointer text-accent-text has-focus-visible:outline-2 has-focus-visible:-outline-offset-2 has-focus-visible:outline-accent">
    {busy ? '處理中…' : '加入圖片…'}
    <input type="file" accept="image/*,.heic,.heif" multiple disabled={busy} onchange={addPictures} class="sr-only" />
  </label>
  {#snippet note()}適合特定的東西。1 張就能用，建議放 3 張不同角度。{/snippet}
</SettingsGroup>

<SettingsGroup title="文字描述">
  {#each texts as text, i (text.key)}
    <div class="row">
      <input type="text" bind:value={text.value} maxlength="300" aria-label="文字描述 {i + 1}" placeholder="描述照片裡會出現什麼" class="min-h-9 min-w-0 flex-1 rounded-md bg-transparent" />
      <button type="button" onclick={() => (texts = texts.filter((t) => t.key !== text.key))} aria-label="移除文字描述 {i + 1}" class="min-h-9 px-2 text-[13px] text-danger">移除</button>
    </div>
  {/each}
  <button type="button" class="row text-accent-text" onclick={() => texts.push({ key: nextKey++, value: '' })}>加入文字…</button>
  {#snippet note()}
    適合一種主題，例如「露營的帳篷和裝備」。文字分不出是哪一個水瓶。
    {#if pictures.length + filled.length === 0}至少要有一張圖片或一段文字才能儲存。{/if}
  {/snippet}
</SettingsGroup>

<SettingsGroup title="試試看">
  <div role="status">
    {#if trying}
      <p class="row text-muted">判斷中…第一次需要幾秒載入模型。</p>
    {:else if trial}
      <div class="row">
        <img src={trial.photo} alt="測試的照片" class="size-16 shrink-0 rounded-lg bg-inset object-cover" />
        <span class="flex min-w-0 flex-col">
          <span class="text-[13px] text-muted">會放到</span>
          <span class="font-semibold break-words">{trial.title}</span>
          <span class="text-[13px] text-muted">{trial.detail}</span>
        </span>
      </div>
    {/if}
  </div>
  {#if canTry}
    <label class="row relative cursor-pointer text-accent-text has-focus-visible:outline-2 has-focus-visible:-outline-offset-2 has-focus-visible:outline-accent">
      選擇照片…
      <input type="file" accept="image/*,.heic,.heif" disabled={trying} onchange={tryIt} class="sr-only" />
    </label>
  {:else}
    <p class="row text-muted">模型下載完成後就能使用</p>
  {/if}
  {#snippet note()}看一張照片會分到哪裡。不會搬動任何檔案。{/snippet}
</SettingsGroup>

{#if original}
  <SettingsGroup>
    {#if confirming}
      <button type="button" class="row font-semibold text-danger" onclick={remove}>確定刪除「{original.name}」</button>
      <button type="button" class="row" onclick={() => (confirming = false)}>保留</button>
    {:else}
      <button type="button" class="row text-danger" onclick={() => (confirming = true)}>刪除標籤</button>
    {/if}
    {#snippet note()}已經歸檔的照片不會移動。{/snippet}
  </SettingsGroup>
{/if}
