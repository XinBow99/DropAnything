<!--
  設定: output folder, network and port, appearance, close-to-tray. Most controls save as
  soon as they change; the port needs an explicit 套用 because half-typed
  numbers are not valid ports.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import EnableSmart from '../components/EnableSmart.svelte';
  import Icon from '../components/Icon.svelte';
  import SmartSettings from '../components/SmartSettings.svelte';
  import { api, type AppInfo, type Label, type Settings } from '../lib/api';
  import { formatBytes, kindLabel } from '../lib/format';
  import { act, app, refreshInterfaces } from '../lib/store.svelte';
  import LabelEditor from './LabelEditor.svelte';
  import { applyTheme, systemIsDark, type Theme } from '../lib/theme';

  let settings = $state<Settings | null>(null);
  let info = $state<AppInfo | null>(null);
  let portText = $state('');
  let portMessage = $state('');

  const status = $derived(app.status);
  const usable = $derived(app.interfaces.filter((i) => i.kind !== 'virtual'));
  const portValue = $derived(Number(portText));
  const portValid = $derived(/^\d+$/.test(portText) && portValue >= 1024 && portValue <= 65535);
  const portChanged = $derived(settings !== null && portValue !== settings.port);

  async function load(): Promise<void> {
    const [s, i] = await Promise.all([api.getSettings(), api.getAppInfo()]);
    settings = s;
    theme = s.theme;
    organize = s.organize;
    info = i;
    portText = String(s.port);
  }

  // What 跟隨系統 resolves to right now, kept current while the screen is open.
  let systemDark = $state(systemIsDark());
  // The selected theme; bound to the radios so a failed save can move the
  // selection back (settings.theme itself never changed).
  let theme = $state<Theme>('system');

  const themes: { value: Theme; label: string; swatch: string }[] = [
    { value: 'system', label: '跟隨系統', swatch: '' },
    { value: 'light', label: '淺色', swatch: 'light' },
    { value: 'dark', label: '深色', swatch: 'dark' },
  ];

  onMount(() => {
    void act(load);
    void refreshInterfaces();
    const media = window.matchMedia('(prefers-color-scheme: dark)');
    const update = () => (systemDark = media.matches);
    media.addEventListener('change', update);
    return () => media.removeEventListener('change', update);
  });

  /** Switches right away, then saves; on failure goes back to the saved theme. */
  async function setTheme(next: Theme): Promise<void> {
    applyTheme(next);
    if (!(await save({ theme: next })) && settings) {
      theme = settings.theme;
      applyTheme(theme);
    }
  }

  // The selected organize mode; like the theme, bound so it can move back.
  let organize = $state<Settings['organize']>('date');
  /** The download question is open. */
  let asking = $state(false);
  /** The label being edited; null = a new one, undefined = not editing. */
  let editing = $state<Label | null | undefined>(undefined);

  /** Saves the mode, but asks first when smart sorting has no model yet. */
  async function setOrganize(next: Settings['organize']): Promise<void> {
    const state = app.smart?.model.state;
    if (next === 'smart' && state !== 'ready' && state !== 'downloading') asking = true;
    else await save({ organize: next });
  }

  async function enableSmart(): Promise<void> {
    asking = false;
    if (await save({ organize: 'smart' })) await act(api.startModelDownload);
  }

  function declineSmart(): void {
    asking = false;
    if (settings) organize = settings.organize;
  }

  /** Re-reads what is saved without clearing an error the user should see. */
  async function reload(): Promise<void> {
    try {
      await load();
    } catch {
      // The error from the action that triggered this is more useful.
    }
  }

  /** Saves a change; on failure shows why and goes back to what is saved. */
  async function save(patch: Partial<Settings>): Promise<boolean> {
    if (!settings) return false;
    const ok = await act(() => api.saveSettings({ ...settings!, ...patch }));
    await reload();
    return ok;
  }

  async function pickFolder(): Promise<void> {
    await act(api.pickOutputDir);
    await reload();
  }

  /** Example layout for each organize mode, shown under the options. */
  function organizePreview(mode: Settings['organize']): string[] {
    if (mode === 'smart') {
      return [
        '├─ Photos/我的水瓶/2026/12/IMG_4186.HEIC',
        '├─ Photos/食物/2026/12/IMG_4190.HEIC',
        '├─ Photos/2026/12/IMG_4191.HEIC（沒把握）',
        '├─ Videos/2026/12/IMG_4187.MOV',
        '└─ Files/文件/2026-12-02/租屋合約.pdf',
      ];
    }
    return mode !== 'flat'
      ? [
          '├─ Photos/2026/12/IMG_4186.HEIC',
          '├─ Photos/2026/12/IMG_4190.HEIC + IMG_4190.MOV（Live Photo）',
          '├─ Videos/2026/12/IMG_4187.MOV',
          '└─ Files/2026-12-02/租屋合約.pdf',
        ]
      : ['├─ IMG_4186.HEIC', '├─ IMG_4187.MOV', '├─ IMG_4187_1.MOV', '└─ 租屋合約.pdf'];
  }

  async function applyPort(): Promise<void> {
    portMessage = '';
    if (!portValid) return;
    if (await save({ port: portValue })) {
      portMessage = `已改用連接埠 ${portValue}。已連線的手機需要重新掃描 QR code。`;
    }
  }
</script>

{#if asking}
  <EnableSmart bytes={(app.smart?.model.total ?? 0) - (app.smart?.model.received ?? 0)} onaccept={enableSmart} ondecline={declineSmart} />
{/if}

{#if editing !== undefined}
  <LabelEditor label={editing} onclose={() => (editing = undefined)} />
{:else}
<div class="mx-auto flex max-w-3xl flex-col gap-7">
  <h1 class="text-2xl font-semibold tracking-tight">設定</h1>

  {#if app.error}
    <p role="alert" class="rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">{app.error}</p>
  {/if}

  {#if settings}
    <section aria-labelledby="storage-title">
      <h2 id="storage-title" class="mb-2.5 text-[15px] font-semibold">檔案儲存</h2>
      <div class="divide-y divide-line rounded-xl border border-line">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-3 p-4">
          <div class="min-w-0 flex-[1_1_280px]">
            <p class="text-sm font-semibold">輸出資料夾</p>
            <p class="mt-1 truncate text-sm" title={settings.outputDir}>{settings.outputDir}</p>
            <p class="mt-1 text-[13px] text-muted">
              {#if status?.outputOk}剩餘 {formatBytes(status.freeBytes)}。{:else}<span class="text-danger">{status?.outputError || '這個資料夾目前無法使用'}。</span>{/if}
              變更後只影響之後收到的檔案，已經收到的不會搬動。
            </p>
          </div>
          <div class="flex gap-2">
            {#if status?.outputOk}
              <button type="button" onclick={() => act(api.openOutputDir)} class="min-h-10 rounded-lg px-3 text-sm font-semibold text-accent-text hover:bg-surface">開啟</button>
            {/if}
            <button type="button" onclick={pickFolder} class="min-h-10 rounded-lg bg-surface px-4 text-sm font-semibold">選擇資料夾…</button>
          </div>
        </div>

        <fieldset class="p-4" aria-describedby="organize-note">
          <legend class="float-left mb-2.5 w-full text-sm font-semibold">整理方式</legend>
          <div class="clear-both flex flex-col gap-1">
            <label class="flex cursor-pointer items-start gap-2.5 py-1.5">
              <input type="radio" name="organize" value="date" class="mt-0.5 size-4.5" bind:group={organize}
                onchange={() => setOrganize('date')} />
              <span class="flex flex-col">
                <span class="text-sm font-medium">依拍攝日期整理（建議）</span>
                <span class="text-[13px] text-muted">照片和影片依拍攝的年、月分資料夾，其他檔案依收到的日期；Live Photo 的照片和影片放在一起。</span>
              </span>
            </label>
            <label class="flex cursor-pointer items-start gap-2.5 py-1.5">
              <input type="radio" name="organize" value="flat" class="mt-0.5 size-4.5" bind:group={organize}
                onchange={() => setOrganize('flat')} />
              <span class="flex flex-col">
                <span class="text-sm font-medium">全部放在同一個資料夾</span>
                <span class="text-[13px] text-muted">不分類，檔名重複時自動加上 _1、_2。</span>
              </span>
            </label>
            <label class="flex items-start gap-2.5 py-1.5 {app.gpu === false && organize !== 'smart' ? 'text-muted' : 'cursor-pointer'}">
              <input type="radio" name="organize" value="smart" class="mt-0.5 size-4.5" bind:group={organize}
                disabled={app.gpu !== true && organize !== 'smart'} onchange={() => setOrganize('smart')} />
              <span class="flex flex-col">
                <span class="text-sm font-medium">智慧分類</span>
                <span class="text-[13px] text-muted">
                  {app.gpu === false
                    ? '這台電腦無法使用 WebGPU，不能執行模型。更新顯示卡驅動程式後再試一次。'
                    : '照片依內容分類，其他檔案依類型分類。全部在這台電腦上判斷。'}
                </span>
              </span>
            </label>
          </div>
          <div class="mt-2.5 rounded-lg border border-line bg-sidebar px-3.5 py-3 font-mono text-[13px] leading-7" aria-label="資料夾結構範例">
            <div class="font-semibold">{settings.outputDir.split(/[\\/]/).pop() || 'DropAnything'}</div>
            {#each organizePreview(organize) as line (line)}
              <div class="whitespace-pre text-ink/80">{line}</div>
            {/each}
          </div>
          <p id="organize-note" class="mt-2 text-[13px] text-muted">變更後只影響之後收到的檔案，已經收到的不會搬動。</p>
        </fieldset>
      </div>
    </section>

    {#if settings.organize === 'smart'}
      <SmartSettings onedit={(label) => (editing = label)} onremoved={reload} />
    {/if}

    <section aria-labelledby="network-title">
      <h2 id="network-title" class="mb-2.5 text-[15px] font-semibold">網路</h2>
      <div class="divide-y divide-line rounded-xl border border-line">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-3 p-4">
          <div class="flex-[1_1_280px]">
            <label for="iface" class="text-sm font-semibold">QR code 使用的網路</label>
            <p id="iface-help" class="mt-1 text-[13px] text-muted">手機和電腦要在同一個網路。自動選擇會優先用 Wi-Fi。</p>
          </div>
          <select
            id="iface"
            aria-describedby="iface-help"
            value={settings.interface}
            onchange={(e) => save({ interface: e.currentTarget.value })}
            class="min-h-10 min-w-60 rounded-lg border border-line bg-canvas px-2.5 text-sm"
          >
            <option value="">自動選擇</option>
            {#each usable as iface (iface.name + iface.ip)}
              <option value={iface.name}>{kindLabel(iface.kind)} · {iface.ip}（{iface.name}）</option>
            {/each}
            {#if settings.interface && !usable.some((i) => i.name === settings!.interface)}
              <option value={settings.interface}>{settings.interface}（目前找不到）</option>
            {/if}
          </select>
        </div>

        <form class="flex flex-wrap items-start gap-x-4 gap-y-3 p-4" onsubmit={(e) => { e.preventDefault(); void applyPort(); }}>
          <div class="flex-[1_1_280px]">
            <label for="port" class="text-sm font-semibold">連接埠</label>
            <p id="port-help" class="mt-1 text-[13px] text-muted">1024 到 65535。如果顯示「已被其他程式使用」，換一個數字。</p>
          </div>
          <div class="flex items-start gap-2">
            <div class="flex flex-col">
              <input
                id="port"
                type="text"
                inputmode="numeric"
                autocomplete="off"
                bind:value={portText}
                aria-invalid={!portValid}
                aria-describedby="port-help port-error"
                class="min-h-10 w-28 rounded-lg border px-3 text-sm tabular-nums {portValid ? 'border-line' : 'border-danger'}"
              />
              <span id="port-error" class="mt-1 text-xs text-danger">{portValid ? '' : '請輸入 1024 到 65535 的數字'}</span>
            </div>
            <button type="submit" disabled={!portValid || !portChanged} class="min-h-10 rounded-lg bg-accent px-4 text-sm font-semibold text-accent-ink disabled:opacity-40">套用</button>
          </div>
          {#if portMessage}
            <p role="status" class="basis-full text-[13px] text-success">{portMessage}</p>
          {/if}
        </form>
      </div>
    </section>

    <section aria-labelledby="look-title">
      <h2 id="look-title" class="mb-2.5 text-[15px] font-semibold">外觀</h2>
      <fieldset class="rounded-xl border border-line p-4">
        <legend class="sr-only">主題</legend>
        <div class="grid grid-cols-3 gap-3">
          {#each themes as t (t.value)}
            <!-- relative: keeps the sr-only (absolute) radio inside the card; otherwise it sits far down the page, the page scrolls, and focusing it shifts the whole window. -->
            <label class="relative flex cursor-pointer flex-col gap-2.5 rounded-lg border border-line p-2.5 has-checked:border-accent has-checked:bg-accent-soft has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-accent">
              <!-- Preview: each half pins its scheme (scheme-* classes, see app.css), so the tokens show that theme. -->
              <span class="flex h-14 overflow-hidden rounded-md border border-line" aria-hidden="true">
                {#each t.swatch ? [t.swatch] : ['light', 'dark'] as scheme (scheme)}
                  <span class="flex flex-1 flex-col gap-1.5 bg-canvas p-2 {scheme === 'dark' ? 'scheme-dark' : 'scheme-light'}">
                    <span class="h-1.5 w-3/4 rounded-full bg-ink/80"></span>
                    <span class="h-1.5 w-1/2 rounded-full bg-muted/60"></span>
                    <span class="mt-auto h-2 w-1/3 rounded-full bg-accent"></span>
                  </span>
                {/each}
              </span>
              <span class="flex items-center gap-2">
                <input type="radio" name="theme" value={t.value} class="sr-only" bind:group={theme}
                  onchange={() => setTheme(t.value)} />
                <span class="text-sm font-medium">{t.label}</span>
                {#if t.value === 'system'}
                  <span class="text-[13px] text-muted">目前{systemDark ? '深色' : '淺色'}</span>
                {/if}
              </span>
            </label>
          {/each}
        </div>
      </fieldset>
    </section>

    <section aria-labelledby="window-title">
      <h2 id="window-title" class="mb-2.5 text-[15px] font-semibold">視窗</h2>
      <label class="flex cursor-pointer items-center gap-4 rounded-xl border border-line p-4">
        <span class="flex-1">
          <span class="block text-sm font-semibold">關閉視窗時縮到系統匣</span>
          <span class="mt-1 block text-[13px] text-muted">
            {settings.closeToTray
              ? '關閉視窗後伺服器繼續運作，手機還是可以傳檔案。要完全結束，請在系統匣圖示上按右鍵選「結束」。'
              : '目前關閉視窗會直接結束程式，手機就無法再傳檔案。'}
          </span>
        </span>
        <input
          type="checkbox"
          role="switch"
          checked={settings.closeToTray}
          onchange={(e) => save({ closeToTray: e.currentTarget.checked })}
          class="relative h-7 w-12 shrink-0 cursor-pointer appearance-none rounded-full bg-muted/50 transition-colors checked:bg-accent
            before:absolute before:top-0.75 before:left-0.75 before:size-5.5 before:rounded-full before:bg-white before:shadow before:transition-transform checked:before:translate-x-5
            motion-reduce:transition-none motion-reduce:before:transition-none"
        />
      </label>
    </section>

    {#if info}
      <section aria-labelledby="about-title" class="text-[13px] text-muted">
        <h2 id="about-title" class="sr-only">關於</h2>
        <p>DropAnything {info.version}</p>
        <p class="mt-1 flex items-center gap-1.5">
          <Icon name="settings" size={14} />
          設定檔：<span class="select-all break-all">{info.settingsPath}</span>
        </p>
      </section>
    {/if}
  {:else if !app.error}
    <p class="py-10 text-center text-sm text-muted">讀取中…</p>
  {/if}
</div>
{/if}
