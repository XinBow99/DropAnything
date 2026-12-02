<script lang="ts">
  import { app, deviceList, type Screen } from '../lib/store.svelte';
  import Icon, { type IconName } from './Icon.svelte';

  const items: { id: Screen; label: string; icon: IconName }[] = [
    { id: 'connect', label: '連線手機', icon: 'qr' },
    { id: 'transfers', label: '傳送', icon: 'transfer' },
    { id: 'history', label: '紀錄', icon: 'history' },
    { id: 'settings', label: '設定', icon: 'settings' },
  ];

  const status = $derived(app.status);
  const sending = $derived(deviceList().filter((d) => d.active).length);
</script>

<nav aria-label="主選單" class="flex w-58 shrink-0 flex-col gap-5 border-r border-line bg-sidebar px-3.5 py-5">
  <div class="flex items-center gap-2 px-2">
    <Icon name="logo" size={24} class="text-accent" />
    <span class="text-base font-semibold tracking-tight">DropAnything</span>
  </div>

  <p class="mx-2 flex items-center gap-2 text-[13px] text-muted">
    {#if !status}
      <span class="size-2 animate-pulse rounded-full bg-muted" aria-hidden="true"></span>
      啟動中
    {:else if status.running}
      <span class="size-2 rounded-full bg-success" aria-hidden="true"></span>
      運作中 · 連接埠 {status.port}
    {:else}
      <span class="size-2 rounded-full bg-danger" aria-hidden="true"></span>
      伺服器沒有啟動
    {/if}
  </p>

  <ul class="flex flex-col gap-0.5">
    {#each items as item (item.id)}
      {@const current = app.screen === item.id}
      <li>
        <button
          type="button"
          aria-current={current ? 'page' : undefined}
          onclick={() => (app.screen = item.id)}
          class="flex min-h-10 w-full items-center gap-2.5 rounded-lg px-2.5 text-left text-sm {current
            ? 'bg-accent-soft font-semibold text-accent-text'
            : 'font-medium text-ink/80 hover:bg-surface'}"
        >
          <Icon name={item.icon} />
          <span class="flex-1">{item.label}</span>
          {#if item.id === 'transfers' && sending > 0}
            <span class="min-w-5 rounded-full bg-accent px-1.5 text-center text-xs font-semibold text-accent-ink" aria-label="{sending} 台手機正在傳送">{sending}</span>
          {/if}
        </button>
      </li>
    {/each}
  </ul>

  {#if status}
    <div class="mt-auto border-t border-line px-2.5 pt-3 text-xs text-muted">
      <div>檔案存到</div>
      <div class="mt-0.5 truncate font-medium text-ink/80" title={status.outputDir}>{status.outputDir}</div>
    </div>
  {/if}
</nav>
