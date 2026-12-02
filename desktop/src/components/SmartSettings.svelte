<!--
  設定 → 智慧分類: the on/off switch, the model, the user's labels and the
  built-in categories.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { api, type Label } from '../lib/api';
  import { formatBytes, percent } from '../lib/format';
  import { act, app, kickSmart } from '../lib/store.svelte';
  import { refUrl } from '../smart/client';
  import { DEFAULTS } from '../smart/match';
  import Icon from './Icon.svelte';
  import SettingsGroup from './SettingsGroup.svelte';

  let {
    enabled,
    ontoggle,
    onedit,
    onremoved,
  }: {
    /** Smart sorting is the selected organize mode. */
    enabled: boolean;
    ontoggle: (on: boolean) => void;
    onedit: (label: Label | null) => void;
    onremoved: () => void;
  } = $props();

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

<SettingsGroup>
  <label class="row {app.gpu === true || enabled ? 'cursor-pointer' : 'text-muted'}">
    <span class="flex-1">智慧分類</span>
    <input
      type="checkbox"
      role="switch"
      class="switch"
      checked={enabled}
      disabled={app.gpu !== true && !enabled}
      onchange={(e) => ontoggle(e.currentTarget.checked)}
    />
  </label>
  {#snippet note()}
    {#if app.gpu === false}
      <span class="text-danger">這台電腦無法使用 WebGPU，不能執行模型。更新顯示卡驅動程式後再試一次。</span>
    {:else}
      照片依內容分類，其他檔案依類型分類。全部在這台電腦上判斷，照片不會上傳。
    {/if}
  {/snippet}
</SettingsGroup>

{#if enabled}
  {#if model}
    <SettingsGroup title="模型">
      {#if model.state === 'ready'}
        <div class="row">
          <span class="flex-1">EmbeddingGemma 2</span>
          <span class="text-muted">已就緒 · {formatBytes(model.total)}</span>
        </div>
        <button type="button" class="row text-danger" onclick={removeModel}>移除模型</button>
      {:else if model.state === 'downloading'}
        <div class="row flex-wrap">
          <span class="flex-1">正在下載</span>
          <span class="text-muted tabular-nums">{formatBytes(model.received)} / {formatBytes(model.total)}（{percent(model.received, model.total)}%）</span>
          <progress class="bar basis-full" value={model.received} max={model.total} aria-label="模型下載進度"></progress>
        </div>
        <button type="button" class="row text-accent-text" onclick={() => act(api.cancelModelDownload)}>取消下載</button>
      {:else}
        <button type="button" class="row text-accent-text" onclick={() => act(api.startModelDownload)}>
          <span class="flex-1">{model.received > 0 ? '繼續下載模型' : '下載模型'}</span>
          <span class="text-muted">{formatBytes(model.total - model.received)}</span>
        </button>
      {/if}
      {#snippet note()}
        {#if model.state === 'failed'}
          <span role="alert" class="text-danger">{model.error}。傳檔案不受影響。</span>
        {:else if model.state === 'downloading'}
          完成後會分類這段時間收到的照片。
        {:else if model.state === 'none'}
          下載前，收到的照片先放在日期資料夾。
        {/if}
      {/snippet}
    </SettingsGroup>
  {/if}

  {#if app.smartError}
    <SettingsGroup>
      <p role="alert" class="row text-danger">分類暫停：{app.smartError}</p>
      <button type="button" class="row text-accent-text" onclick={kickSmart}>再試一次</button>
    </SettingsGroup>
  {/if}
  {#if smart && smart.failed > 0}
    <SettingsGroup>
      <p role="alert" class="row text-danger">有 {smart.failed} 張照片無法分類</p>
      <button type="button" class="row text-accent-text" onclick={() => act(api.retrySmart)}>重新分類</button>
      {#snippet note()}照片已經存好，留在日期資料夾。{/snippet}
    </SettingsGroup>
  {/if}

  <SettingsGroup title="我的標籤">
    {#each labels as label (label.id)}
      <button type="button" class="row" onclick={() => onedit(label)}>
        {#if label.images.length > 0}
          <img src={refUrl(label.images[0])} alt="" class="size-8 rounded-md bg-inset object-cover" />
        {:else}
          <span class="grid size-8 place-items-center rounded-md bg-inset text-muted"><Icon name="tag" size={16} /></span>
        {/if}
        <span class="min-w-0 flex-1 truncate">{label.name}</span>
        <span class="text-muted">{refs(label)}</span>
        <Icon name="chevron" size={16} class="shrink-0 text-muted" />
      </button>
    {/each}
    <button type="button" class="row text-accent-text" onclick={() => onedit(null)}>新增標籤…</button>
    {#snippet note()}例如「我的水瓶」：放幾張照片，之後拍到它就會歸在一起。圖片符合時比預設分類優先。{/snippet}
  </SettingsGroup>

  <SettingsGroup title="預設分類">
    <p class="row">{DEFAULTS.map((c) => c.name).join('、')}</p>
    {#snippet note()}沒把握的照片不會硬分，留在 Photos/年/月。{/snippet}
  </SettingsGroup>
{/if}
