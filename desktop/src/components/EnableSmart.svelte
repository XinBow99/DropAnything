<!--
  Asks before downloading the smart-sorting model. Esc and 先不要 decline.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { formatBytes } from '../lib/format';

  let { bytes, onaccept, ondecline }: { bytes: number; onaccept: () => void; ondecline: () => void } = $props();

  let dialog: HTMLDialogElement;
  let accepted = false;

  onMount(() => dialog.showModal());

  function accept(): void {
    accepted = true;
    dialog.close();
  }

  const facts = $derived([
    ['大小', formatBytes(bytes)],
    ['模型', 'EmbeddingGemma 2（Google，Apache 2.0）'],
    ['下載來源', 'huggingface.co'],
    ['你的照片', '只在這台電腦上判斷，不會上傳'],
  ]);
</script>

<dialog
  bind:this={dialog}
  aria-labelledby="enable-title"
  onclose={() => (accepted ? onaccept() : ondecline())}
  class="m-auto w-full max-w-120 rounded-2xl border border-line bg-canvas p-7 text-ink shadow-2xl backdrop:bg-black/40"
>
  <h2 id="enable-title" class="text-xl font-semibold">智慧分類需要下載一個模型</h2>
  <p class="mt-1.5 text-sm text-muted">只要下載一次，之後沒有網路也能分類。</p>
  <dl class="mt-5 divide-y divide-line rounded-xl border border-line text-sm">
    {#each facts as [term, detail] (term)}
      <div class="flex flex-wrap gap-x-4 gap-y-1 px-3.5 py-3">
        <dt class="w-22 shrink-0 text-muted">{term}</dt>
        <dd class="flex-[1_1_200px] font-medium">{detail}</dd>
      </div>
    {/each}
  </dl>
  <div class="mt-5 flex flex-wrap justify-end gap-2.5">
    <button type="button" onclick={() => dialog.close()} class="min-h-11 rounded-lg bg-surface px-4 text-sm font-semibold">先不要</button>
    <button type="button" onclick={accept} class="min-h-11 rounded-lg bg-accent px-4.5 text-sm font-semibold text-accent-ink">下載並啟用</button>
  </div>
</dialog>
