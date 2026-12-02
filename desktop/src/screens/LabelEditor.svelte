<!--
  Adds or edits one of the user's labels: a name plus any mix of reference
  pictures and texts. 試試看 shows where a photo would go, with unsaved changes,
  without moving anything.
-->
<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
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

<div class="mx-auto flex max-w-4xl flex-col gap-7">
  <header class="flex flex-col items-start gap-1">
    <button type="button" onclick={onclose} class="min-h-9 text-sm font-semibold text-accent-text">‹ 設定</button>
    <h1 class="text-2xl font-semibold tracking-tight">{original ? '編輯標籤' : '新增標籤'}</h1>
  </header>

  {#if error}
    <p role="alert" class="rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">{error}</p>
  {/if}

  <div class="flex flex-wrap items-start gap-8">
    <div class="flex min-w-0 flex-[2_1_420px] flex-col gap-7">
      <div class="flex flex-col gap-1.5">
        <label for="label-name" class="text-sm font-semibold">標籤名稱</label>
        <input id="label-name" type="text" bind:value={name} maxlength="40" autocomplete="off" aria-describedby="label-path"
          class="min-h-11 rounded-lg border border-line bg-canvas px-3 text-[15px]" />
        <p id="label-path" class="text-[13px] text-muted">照片會放到 Photos/{name.trim() || '標籤名稱'}/年/月</p>
      </div>

      <section aria-labelledby="pictures-title" class="flex flex-col gap-3">
        <div>
          <h2 id="pictures-title" class="text-[15px] font-semibold">參照圖片</h2>
          <p class="mt-0.5 text-[13px] text-muted">適合特定的東西。1 張就能用，建議放 3 張不同角度。</p>
        </div>
        <ul class="grid grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] gap-3">
          {#each pictures as picture, i (picture.key)}
            <li class="flex flex-col gap-1">
              <img src={picture.src} alt="參照圖片 {i + 1}" class="aspect-square w-full rounded-[10px] border border-line bg-surface object-cover" />
              <button type="button" onclick={() => removePicture(picture)} aria-label="移除參照圖片 {i + 1}" class="min-h-9 rounded-lg text-[13px] font-semibold text-accent-text hover:bg-surface">移除</button>
            </li>
          {/each}
          <li>
            <label class="relative grid aspect-square cursor-pointer place-items-center rounded-[10px] border border-dashed border-muted text-sm font-semibold text-accent-text has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-accent">
              {busy ? '處理中…' : '加入圖片'}
              <input type="file" accept="image/*,.heic,.heif" multiple disabled={busy} onchange={addPictures} class="sr-only" />
            </label>
          </li>
        </ul>
      </section>

      <section aria-labelledby="texts-title" class="flex flex-col gap-3">
        <div>
          <h2 id="texts-title" class="text-[15px] font-semibold">文字描述</h2>
          <p class="mt-0.5 text-[13px] text-muted">適合一種主題，例如「露營的帳篷和裝備」。文字分不出是哪一個水瓶。</p>
        </div>
        {#if texts.length > 0}
          <ul class="flex flex-col gap-2">
            {#each texts as text, i (text.key)}
              <li class="flex gap-2">
                <input type="text" bind:value={text.value} maxlength="300" aria-label="文字描述 {i + 1}" placeholder="描述照片裡會出現什麼"
                  class="min-h-11 min-w-0 flex-1 rounded-lg border border-line bg-canvas px-3 text-sm" />
                <button type="button" onclick={() => (texts = texts.filter((t) => t.key !== text.key))} aria-label="移除文字描述 {i + 1}" class="min-h-11 rounded-lg px-3 text-[13px] font-semibold text-accent-text hover:bg-surface">移除</button>
              </li>
            {/each}
          </ul>
        {/if}
        <button type="button" onclick={() => texts.push({ key: nextKey++, value: '' })} class="min-h-11 self-start rounded-lg bg-surface px-4 text-sm font-semibold">加入文字</button>
      </section>

      <p class="rounded-[10px] bg-surface px-3.5 py-3 text-[13px]">
        {#if pictures.length + filled.length === 0}
          至少要有一張圖片或一段文字，才能儲存標籤。
        {:else}
          目前有 {pictures.length} 張圖片、{filled.length} 段文字。符合其中任何一個，就可能分到這個標籤。
        {/if}
      </p>
    </div>

    <section aria-labelledby="try-title" class="flex min-w-0 flex-[1_1_240px] flex-col gap-3.5 rounded-xl border border-line bg-sidebar p-5">
      <div>
        <h2 id="try-title" class="text-[15px] font-semibold">試試看</h2>
        <p class="mt-0.5 text-[13px] text-muted">選一張照片，看它會分到哪裡。不會搬動任何檔案。</p>
      </div>
      <div role="status">
        {#if trying}
          <p class="text-sm text-muted">判斷中…第一次需要幾秒載入模型。</p>
        {:else if trial}
          <div class="flex flex-col gap-1 rounded-[10px] border border-line bg-canvas p-3.5">
            <img src={trial.photo} alt="測試的照片" class="mb-2 max-h-40 w-full rounded-lg object-contain" />
            <span class="text-[13px] text-muted">會放到</span>
            <span class="text-lg font-semibold break-words">{trial.title}</span>
            <span class="text-[13px] text-muted">{trial.detail}</span>
          </div>
        {/if}
      </div>
      {#if canTry}
        <label class="relative grid min-h-11 cursor-pointer place-items-center rounded-lg bg-surface px-4 text-sm font-semibold has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-accent">
          選擇照片…
          <input type="file" accept="image/*,.heic,.heif" disabled={trying} onchange={tryIt} class="sr-only" />
        </label>
      {:else}
        <p class="text-[13px] text-muted">模型下載完成後就能使用。</p>
      {/if}
    </section>
  </div>

  <footer class="flex flex-wrap items-center gap-2.5 border-t border-line pt-5">
    {#if original && confirming}
      <span class="text-sm">確定刪除？已經歸檔的照片不會移動。</span>
      <button type="button" onclick={remove} class="min-h-11 rounded-lg px-3 text-sm font-semibold text-danger hover:bg-danger-soft">刪除</button>
      <button type="button" onclick={() => (confirming = false)} class="min-h-11 rounded-lg px-3 text-sm font-semibold hover:bg-surface">保留</button>
    {:else if original}
      <button type="button" onclick={() => (confirming = true)} class="min-h-11 rounded-lg px-3 text-sm font-semibold text-danger hover:bg-danger-soft">刪除標籤</button>
    {/if}
    <span class="flex-1"></span>
    <button type="button" onclick={onclose} class="min-h-11 rounded-lg bg-surface px-4 text-sm font-semibold">取消</button>
    <button type="button" onclick={save} disabled={!valid || busy} class="min-h-11 rounded-lg bg-accent px-5 text-sm font-semibold text-accent-ink disabled:opacity-40">儲存</button>
  </footer>
</div>
