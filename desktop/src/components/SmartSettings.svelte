<!--
  The 智慧分類 block in 設定: model status, the user's labels and the built-in
  categories. Shown while smart sorting is the chosen organize mode.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { api, type Label } from '../lib/api';
  import { formatBytes, percent } from '../lib/format';
  import { act, app, kickSmart } from '../lib/store.svelte';
  import { refUrl } from '../smart/client';
  import { DEFAULTS } from '../smart/match';
  import Icon from './Icon.svelte';

  let { onedit, onremoved }: { onedit: (label: Label | null) => void; onremoved: () => void } = $props();

  let labels = $state<Label[]>([]);
  const smart = $derived(app.smart);
  const model = $derived(smart?.model);

  onMount(() => void act(async () => (labels = await api.listLabels())));

  function refs(label: Label): string {
    const parts: string[] = [];
    if (label.images.length) parts.push(`${label.images.length} 張圖片`);
    if (label.texts.length) parts.push(`${label.texts.length} 段文字`);
    return parts.join('、');
  }

  async function removeModel(): Promise<void> {
    if (await act(api.removeModel)) onremoved();
  }
</script>

<section aria-labelledby="smart-title">
  <h2 id="smart-title" class="mb-2.5 text-[15px] font-semibold">智慧分類</h2>
  <div class="divide-y divide-line rounded-xl border border-line">
    {#if app.gpu === false}
      <p class="p-4 text-sm text-danger" role="alert">這台電腦無法使用 WebGPU，不能執行模型。照片會留在日期資料夾。更新顯示卡驅動程式後再試一次。</p>
    {/if}

    {#if model}
      <div class="flex flex-wrap items-center gap-x-4 gap-y-3 p-4" role="status">
        {#if model.state === 'ready'}
          <Icon name="check-circle" size={20} class="text-success" />
          <div class="flex-[1_1_260px]">
            <p class="text-sm font-semibold">模型已就緒</p>
            <p class="mt-0.5 text-[13px] text-muted">EmbeddingGemma 2 · {formatBytes(model.total)} · 照片不會離開這台電腦</p>
          </div>
          <button type="button" onclick={removeModel} class="min-h-10 rounded-lg px-3 text-sm font-semibold text-accent-text hover:bg-surface">移除模型</button>
        {:else if model.state === 'downloading'}
          <div class="flex flex-[1_1_260px] flex-col gap-2">
            <p class="text-sm font-semibold">正在下載模型</p>
            <progress class="bar" value={model.received} max={model.total} aria-label="模型下載進度"></progress>
            <p class="text-[13px] text-muted tabular-nums">
              {formatBytes(model.received)} / {formatBytes(model.total)}（{percent(model.received, model.total)}%）。完成後會分類這段時間收到的照片。
            </p>
          </div>
          <button type="button" onclick={() => act(api.cancelModelDownload)} class="min-h-10 rounded-lg bg-surface px-4 text-sm font-semibold">取消下載</button>
        {:else}
          <div class="flex-[1_1_260px]">
            <p class="text-sm font-semibold {model.state === 'failed' ? 'text-danger' : ''}">{model.state === 'failed' ? '模型下載失敗' : '還沒有下載模型'}</p>
            <p class="mt-0.5 text-[13px] text-muted">{model.error ? `${model.error}。` : ''}收到的照片先放在日期資料夾，傳檔案不受影響。</p>
          </div>
          <button type="button" onclick={() => act(api.startModelDownload)} class="min-h-10 rounded-lg bg-accent px-4 text-sm font-semibold text-accent-ink">
            {model.received > 0 ? '繼續下載' : '下載模型'}（{formatBytes(model.total - model.received)}）
          </button>
        {/if}
      </div>
    {/if}

    {#if app.smartError}
      <div role="alert" class="flex flex-wrap items-center gap-3 bg-danger-soft p-4">
        <p class="flex-[1_1_260px] text-sm"><span class="font-semibold text-danger">分類暫停：</span>{app.smartError}</p>
        <button type="button" onclick={kickSmart} class="min-h-10 rounded-lg bg-accent px-4 text-sm font-semibold text-accent-ink">再試一次</button>
      </div>
    {/if}
    {#if smart && smart.failed > 0}
      <div role="alert" class="flex flex-wrap items-center gap-3 bg-danger-soft p-4">
        <p class="flex-[1_1_260px] text-sm">
          <span class="font-semibold text-danger">有 {smart.failed} 張照片無法分類。</span>照片已經存好，留在日期資料夾。
        </p>
        <button type="button" onclick={() => act(api.retrySmart)} class="min-h-10 rounded-lg bg-accent px-4 text-sm font-semibold text-accent-ink">重新分類</button>
      </div>
    {/if}

    <div class="flex flex-col gap-3 p-4">
      <div class="flex flex-wrap items-center gap-3">
        <div class="flex-[1_1_260px]">
          <h3 class="text-sm font-semibold">我的標籤</h3>
          <p class="mt-0.5 text-[13px] text-muted">用圖片認出特定的東西，用文字描述一種主題。圖片符合時比預設分類優先。</p>
        </div>
        <button type="button" onclick={() => onedit(null)} class="min-h-10 rounded-lg bg-accent px-4 text-sm font-semibold text-accent-ink">新增標籤</button>
      </div>
      {#if labels.length > 0}
        <ul class="divide-y divide-line rounded-[10px] border border-line">
          {#each labels as label (label.id)}
            <li class="flex flex-wrap items-center gap-3 px-3 py-2.5">
              {#if label.images.length > 0}
                <img src={refUrl(label.images[0])} alt="" class="size-10 rounded-lg bg-surface object-cover" />
              {:else}
                <span class="grid size-10 place-items-center rounded-lg bg-surface text-muted"><Icon name="file" /></span>
              {/if}
              <span class="flex min-w-0 flex-[1_1_200px] flex-col">
                <span class="truncate text-sm font-semibold">{label.name}</span>
                <span class="truncate text-[13px] text-muted">{refs(label)} · Photos/{label.name}</span>
              </span>
              <button type="button" onclick={() => onedit(label)} aria-label="編輯 {label.name}" class="min-h-9 rounded-lg bg-surface px-3 text-[13px] font-semibold">編輯</button>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="rounded-[10px] border border-dashed border-line px-4 py-6 text-center text-sm text-muted">例如「我的水瓶」：放幾張照片，之後拍到它就會自動歸在一起。</p>
      {/if}
    </div>

    <div class="flex flex-col gap-3 p-4">
      <div>
        <h3 class="text-sm font-semibold">預設分類</h3>
        <p class="mt-0.5 text-[13px] text-muted">沒把握的照片不會硬分，留在 Photos/年/月。</p>
      </div>
      <ul class="flex flex-wrap gap-2">
        {#each DEFAULTS as category (category.name)}
          <li class="rounded-lg bg-surface px-3 py-1.5 text-[13px] font-medium">{category.name}</li>
        {/each}
      </ul>
    </div>
  </div>
</section>
