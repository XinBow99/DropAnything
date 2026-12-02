<!--
  連線手機: the QR code to scan, which network it points at, where files go,
  and the phones connected so far.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import Icon, { type IconName } from '../components/Icon.svelte';
  import { api, type InterfaceKind } from '../lib/api';
  import { clockTime, countdown, formatBytes, kindLabel, percent } from '../lib/format';
  import { act, app, deviceList, refreshInterfaces } from '../lib/store.svelte';

  const status = $derived(app.status);
  const usable = $derived(app.interfaces.filter((i) => i.kind !== 'virtual'));
  const devices = $derived(deviceList());

  let now = $state(new Date());
  let copied = $state(false);

  onMount(() => {
    // Tick the countdown, and pick up networks that appear or vanish
    // (a phone hotspot or USB tethering being switched on).
    const tick = setInterval(() => (now = new Date()), 1000);
    const rescan = setInterval(refreshInterfaces, 5000);
    return () => {
      clearInterval(tick);
      clearInterval(rescan);
    };
  });

  const KIND_ICON: Record<InterfaceKind, IconName> = {
    wifi: 'wifi',
    hotspot: 'phone',
    usb: 'usb',
    ethernet: 'monitor',
    other: 'monitor',
    virtual: 'monitor',
  };

  function isSelected(name: string): boolean {
    if (!status) return false;
    return name === '' ? status.autoInterface : !status.autoInterface && status.interface.name === name;
  }

  async function copyUrl(): Promise<void> {
    if (!status?.url) return;
    await act(() => api.copyText(status.url));
    copied = true;
    setTimeout(() => (copied = false), 2000);
  }
</script>

<div class="mx-auto flex max-w-5xl flex-col gap-6">
  {#if status && !status.outputOk}
    <div role="alert" class="flex flex-wrap items-center gap-x-4 gap-y-3 rounded-xl border border-danger/30 bg-danger-soft px-4 py-3.5">
      <Icon name="alert" size={20} class="text-danger" />
      <p class="min-w-64 flex-1 text-sm">
        <strong class="font-semibold">找不到輸出資料夾 {status.outputDir}。</strong>
        手機暫時無法上傳。接上隨身碟，或選擇其他資料夾。
      </p>
      <button type="button" class="min-h-10 rounded-lg bg-danger px-4 text-sm font-semibold text-white" onclick={() => act(api.pickOutputDir)}>選擇資料夾</button>
    </div>
  {/if}

  {#if status?.serverError}
    <div role="alert" class="flex items-center gap-3 rounded-xl border border-danger/30 bg-danger-soft px-4 py-3.5 text-sm">
      <Icon name="alert" size={20} class="text-danger" />
      <p class="flex-1"><strong class="font-semibold">{status.serverError}。</strong>請到「設定」換一個連接埠。</p>
    </div>
  {/if}

  {#if app.error}
    <p role="alert" class="rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">{app.error}</p>
  {/if}

  <header>
    <h1 class="text-2xl font-semibold tracking-tight">連線手機</h1>
    <p class="mt-1.5 text-[15px] text-muted">用手機相機掃描 QR code，就能把照片和檔案傳到這台電腦。手機不用安裝 App。</p>
  </header>

  <div class="flex flex-wrap items-start gap-6">
    <section aria-labelledby="qr-title" class="flex min-w-80 flex-1 basis-85 flex-col items-center rounded-2xl border border-line p-7 text-center">
      <div class="grid size-63 place-items-center rounded-xl border border-line bg-white p-4">
        {#if app.qr?.image}
          <img src={app.qr.image} alt="連線用的 QR code" width="220" height="220" class="size-55" />
        {:else}
          <p class="text-sm text-muted">{status?.interface.ip ? '產生中…' : '找不到可用的網路'}</p>
        {/if}
      </div>
      <h2 id="qr-title" class="mt-5 text-[17px] font-semibold">用手機相機掃描</h2>
      {#if status?.url}
        <p class="mt-1.5 text-sm text-muted">或在手機瀏覽器輸入</p>
        <div class="mt-2.5 flex items-center gap-2 rounded-xl bg-surface py-1.5 pr-1.5 pl-3.5">
          <span class="font-medium tabular-nums">{status.url}</span>
          <button type="button" onclick={copyUrl} class="flex min-h-9 items-center gap-1.5 rounded-lg bg-canvas px-3 text-[13px] font-semibold">
            <Icon name={copied ? 'check' : 'copy'} size={16} />
            {copied ? '已複製' : '複製'}
          </button>
        </div>
      {/if}
      {#if app.qr}
        <p class="mt-4 flex flex-wrap items-center justify-center gap-x-2.5 gap-y-1 text-[13px] text-muted">
          <span>這個 QR code 只能用一次，<span class="tabular-nums">{countdown(app.qr.expiresAt, now)}</span> 後自動更新</span>
          <button type="button" onclick={() => act(api.refreshQRCode)} class="min-h-8 px-1.5 font-semibold text-accent-text">立即更新</button>
        </p>
      {/if}
    </section>

    <div class="flex min-w-0 flex-1 basis-95 flex-col gap-6">
      <section aria-labelledby="net-title">
        <h2 id="net-title" class="mb-2.5 text-[15px] font-semibold">連線方式</h2>
        <ul class="divide-y divide-line overflow-hidden rounded-xl border border-line">
          <li>
            <button type="button" aria-pressed={isSelected('')} onclick={() => act(() => api.setInterface(''))}
              class="flex min-h-15 w-full items-center gap-3 px-3.5 py-2.5 text-left {isSelected('') ? 'bg-accent-soft/50' : 'hover:bg-surface/60'}">
              <span class="grid size-9 shrink-0 place-items-center rounded-lg bg-surface" aria-hidden="true"><Icon name="refresh" /></span>
              <span class="flex min-w-0 flex-1 flex-col">
                <span class="text-sm font-semibold">自動選擇</span>
                <span class="truncate text-[13px] text-muted">
                  {status?.autoInterface && status.interface.ip ? `目前用 ${kindLabel(status.interface.kind)} · ${status.interface.ip}` : '優先使用 Wi-Fi'}
                </span>
              </span>
              {#if isSelected('')}<Icon name="check" size={20} class="text-accent" />{/if}
            </button>
          </li>
          {#each usable as iface (iface.name + iface.ip)}
            {@const selected = isSelected(iface.name)}
            <li>
              <button type="button" aria-pressed={selected} onclick={() => act(() => api.setInterface(iface.name))}
                class="flex min-h-15 w-full items-center gap-3 px-3.5 py-2.5 text-left {selected ? 'bg-accent-soft/50' : 'hover:bg-surface/60'}">
                <span class="grid size-9 shrink-0 place-items-center rounded-lg bg-surface" aria-hidden="true"><Icon name={KIND_ICON[iface.kind]} /></span>
                <span class="flex min-w-0 flex-1 flex-col">
                  <span class="text-sm font-semibold">{kindLabel(iface.kind)}</span>
                  <span class="truncate text-[13px] text-muted tabular-nums">{iface.ip} · {iface.name}</span>
                </span>
                {#if selected}<Icon name="check" size={20} class="text-accent" />{/if}
              </button>
            </li>
          {/each}
        </ul>
        <p class="mt-2.5 px-0.5 text-[13px] text-muted">手機和電腦要在同一個網路。沒有 Wi-Fi 時，可以開手機熱點，或用 USB 網路共享。</p>
      </section>

      <section aria-labelledby="folder-title">
        <h2 id="folder-title" class="mb-2.5 text-[15px] font-semibold">檔案存到</h2>
        <div class="flex items-center gap-3 rounded-xl border border-line py-3 pr-3 pl-3.5">
          <Icon name="folder" size={20} class="shrink-0 text-muted" />
          <span class="flex min-w-0 flex-1 flex-col">
            <span class="truncate text-sm font-semibold" title={status?.outputDir}>{status?.outputDir ?? '—'}</span>
            <span class="text-[13px] text-muted">
              {#if status?.outputOk}剩餘 {formatBytes(status.freeBytes)}{:else}{status?.outputError || '無法使用'}{/if}
            </span>
          </span>
          {#if status?.outputOk}
            <button type="button" onclick={() => act(api.openOutputDir)} aria-label="在檔案總管中開啟輸出資料夾"
              class="grid size-9 shrink-0 place-items-center rounded-lg text-muted hover:bg-surface"><Icon name="external" /></button>
          {/if}
          <button type="button" onclick={() => act(api.pickOutputDir)} class="min-h-9 shrink-0 rounded-lg bg-surface px-3.5 text-[13px] font-semibold">變更</button>
        </div>
      </section>

      <section aria-labelledby="device-title">
        <h2 id="device-title" class="mb-2.5 text-[15px] font-semibold">已連線的手機</h2>
        {#if devices.length > 0}
          <ul class="divide-y divide-line rounded-xl border border-line">
            {#each devices as d (d.id)}
              <li class="flex items-center gap-3 px-3.5 py-2.5">
                <span class="grid size-9 shrink-0 place-items-center rounded-lg bg-accent-soft text-accent-text" aria-hidden="true"><Icon name="phone" /></span>
                <span class="flex min-w-0 flex-1 flex-col">
                  <span class="text-sm font-semibold">{d.name}</span>
                  <span class="text-[13px] text-muted tabular-nums">{d.addr} · {clockTime(d.connectedAt)} 連線</span>
                </span>
                {#if d.active}
                  <span class="text-[13px] font-semibold text-accent-text tabular-nums">傳送中 {percent(d.receivedBytes, d.neededBytes)}%</span>
                {:else}
                  <span class="text-[13px] text-muted tabular-nums">已收到 {d.stored} 個{d.skipped ? `，略過 ${d.skipped}` : ''}</span>
                {/if}
              </li>
            {/each}
          </ul>
          <button type="button" onclick={() => (app.screen = 'transfers')} class="mt-1.5 min-h-9 px-0.5 text-[13px] font-semibold text-accent-text">查看傳送進度</button>
        {:else}
          <p class="rounded-xl border border-dashed border-line p-4 text-center text-sm text-muted">還沒有手機連線。用手機掃描左邊的 QR code 開始。</p>
        {/if}
      </section>
    </div>
  </div>
</div>
