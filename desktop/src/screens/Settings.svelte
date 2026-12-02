<!--
  設定, in two panes: the list of topics and the rows of the selected one. When
  there is no room for both, one shows at a time. Most controls save as soon as
  they change; the port needs an explicit 套用 because half-typed numbers are
  not valid ports.
-->
<script lang="ts">
  import { onMount, tick } from 'svelte';
  import EnableSmart from '../components/EnableSmart.svelte';
  import Icon, { type IconName } from '../components/Icon.svelte';
  import SettingsGroup from '../components/SettingsGroup.svelte';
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

  const MODES: { value: Settings['organize']; label: string; note: string; example: string }[] = [
    {
      value: 'date',
      label: '依拍攝日期',
      note: '照片和影片依拍攝的年、月，其他檔案依收到的日期。Live Photo 的照片和影片放在一起。',
      example: 'Photos/2026/12/IMG_4186.HEIC',
    },
    { value: 'flat', label: '全部放在同一個資料夾', note: '不分類，檔名重複時自動加上 _1、_2。', example: 'IMG_4186.HEIC' },
    {
      value: 'smart',
      label: '智慧分類',
      note: '照片依內容，其他檔案依類型。標籤和模型在「智慧分類」設定。',
      example: 'Photos/食物/2026/12/IMG_4186.HEIC',
    },
  ];
  const mode = $derived(MODES.find((m) => m.value === organize) ?? MODES[0]);

  type Topic = 'files' | 'smart' | 'network' | 'look' | 'general';
  // Tile colours are fixed: the white icon needs 3:1 on them in both themes.
  const TOPICS: { id: Topic; label: string; icon: IconName; tile: string }[] = [
    { id: 'files', label: '檔案儲存', icon: 'folder', tile: 'bg-[#2563eb]' },
    { id: 'smart', label: '智慧分類', icon: 'tag', tile: 'bg-[#7c3aed]' },
    { id: 'network', label: '網路', icon: 'wifi', tile: 'bg-[#15803d]' },
    { id: 'look', label: '外觀', icon: 'contrast', tile: 'bg-[#3f3f46]' },
    { id: 'general', label: '一般', icon: 'settings', tile: 'bg-[#71717a]' },
  ];
  let topic = $state<Topic>('files');
  /** Only matters without room for both panes: the topic covers the list. */
  let opened = $state(false);
  const title = $derived(TOPICS.find((t) => t.id === topic)?.label ?? '');
  let heading = $state<HTMLElement>();
  let list = $state<HTMLElement>();

  async function openTopic(next: Topic): Promise<void> {
    topic = next;
    editing = undefined;
    opened = true;
    await tick();
    // In one pane the pressed button just disappeared; carry the focus along.
    if (!list?.checkVisibility()) heading?.focus();
  }

  async function backToList(): Promise<void> {
    opened = false;
    await tick();
    list?.querySelector<HTMLElement>('[aria-current]')?.focus();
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

<div class="@container/settings h-full bg-inset">
  <div class="flex h-full">
    <nav
      bind:this={list}
      aria-label="設定項目"
      class="w-full shrink-0 overflow-y-auto px-4 pt-8 pb-12 @2xl/settings:block @2xl/settings:w-60 @2xl/settings:border-r @2xl/settings:border-line {opened ? 'hidden' : ''}"
    >
      <h1 class="mb-4 px-3 text-2xl font-semibold tracking-tight">設定</h1>
      <ul class="flex flex-col gap-0.5">
        {#each TOPICS as t (t.id)}
          <li>
            <button
              type="button"
              aria-current={topic === t.id ? 'true' : undefined}
              onclick={() => openTopic(t.id)}
              class="flex min-h-11 w-full items-center gap-3 rounded-lg px-3 text-left text-[15px] {topic === t.id ? '@2xl/settings:bg-[#2563eb] @2xl/settings:text-white' : 'hover:bg-ink/5'}"
            >
              <span class="grid size-7 shrink-0 place-items-center rounded-md text-white {t.tile}"><Icon name={t.icon} size={16} /></span>
              <span class="flex-1">{t.label}</span>
              <Icon name="chevron" size={16} class="text-muted @2xl/settings:hidden" />
            </button>
          </li>
        {/each}
      </ul>
    </nav>

    {#key `${topic}/${editing === undefined ? '' : (editing?.id ?? 'new')}`}
      <div class="relative min-w-0 flex-1 overflow-y-auto px-6 pt-8 pb-12 @2xl/settings:block {opened ? '' : 'hidden'}">
        <div class="mx-auto flex max-w-2xl flex-col gap-7">
          {#if editing !== undefined}
            <LabelEditor label={editing} onclose={() => (editing = undefined)} />
          {:else}
            <header class="flex items-center gap-1">
              <button type="button" onclick={backToList} aria-label="回到設定項目" class="-ml-2 grid size-11 place-items-center rounded-lg text-accent-text hover:bg-ink/5 @2xl/settings:hidden">
                <Icon name="back" size={20} />
              </button>
              <h2 bind:this={heading} tabindex="-1" class="text-xl font-semibold tracking-tight outline-none">{title}</h2>
            </header>

            {#if app.error}
              <p role="alert" class="rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">{app.error}</p>
            {/if}

            {#if !settings}
              {#if !app.error}<p class="py-10 text-center text-sm text-muted">讀取中…</p>{/if}
            {:else if topic === 'files'}
              <SettingsGroup title="輸出資料夾">
                <p class="row"><span class="min-w-0 break-all select-text">{settings.outputDir}</span></p>
                <button type="button" class="row text-accent-text" onclick={pickFolder}>選擇資料夾…</button>
                {#if status?.outputOk}
                  <button type="button" class="row text-accent-text" onclick={() => act(api.openOutputDir)}>在檔案管理員中開啟</button>
                {/if}
                {#snippet note()}
                  {#if status?.outputOk}剩餘 {formatBytes(status.freeBytes)}。{:else}<span class="text-danger">{status?.outputError || '這個資料夾目前無法使用'}。</span>{/if}
                {/snippet}
              </SettingsGroup>

              <div role="radiogroup" aria-label="整理方式">
                <SettingsGroup title="整理方式">
                  {#each MODES as m (m.value)}
                    {@const blocked = m.value === 'smart' && app.gpu !== true && organize !== 'smart'}
                    <label class="row relative {blocked ? 'text-muted' : 'cursor-pointer'}">
                      <span class="flex-1">{m.label}</span>
                      <input type="radio" name="organize" value={m.value} class="peer sr-only" bind:group={organize} disabled={blocked} onchange={() => setOrganize(m.value)} />
                      <Icon name="check" size={20} class="invisible text-accent-text peer-checked:visible" />
                    </label>
                  {/each}
                  {#snippet note()}
                    <p>{mode.note}</p>
                    <p class="mt-1 break-all">例如 {mode.example}</p>
                    <p class="mt-1">變更後只影響之後收到的檔案，已經收到的不會搬動。</p>
                  {/snippet}
                </SettingsGroup>
              </div>
            {:else if topic === 'smart'}
              <SmartSettings
                enabled={organize === 'smart'}
                ontoggle={(on) => {
                  organize = on ? 'smart' : 'date';
                  void setOrganize(organize);
                }}
                onedit={(label) => (editing = label)}
                onremoved={reload}
              />
            {:else if topic === 'network'}
              <SettingsGroup>
                <div class="row flex-wrap">
                  <label for="iface" class="flex-1 whitespace-nowrap">QR code 使用的網路</label>
                  <select
                    id="iface"
                    aria-describedby="iface-help"
                    value={settings.interface}
                    onchange={(e) => save({ interface: e.currentTarget.value })}
                    class="min-h-9 max-w-full min-w-0 rounded-lg bg-inset px-2.5 text-sm"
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
                {#snippet note()}<p id="iface-help">手機和電腦要在同一個網路。自動選擇會優先用 Wi-Fi。</p>{/snippet}
              </SettingsGroup>

              <form onsubmit={(e) => { e.preventDefault(); void applyPort(); }}>
                <SettingsGroup>
                  <div class="row">
                    <label for="port" class="flex-1">連接埠</label>
                    <input
                      id="port"
                      type="text"
                      inputmode="numeric"
                      autocomplete="off"
                      bind:value={portText}
                      aria-invalid={!portValid}
                      aria-describedby="port-help"
                      class="min-h-9 w-24 rounded-lg border bg-inset px-2.5 text-right text-sm tabular-nums {portValid ? 'border-transparent' : 'border-danger'}"
                    />
                    <button type="submit" disabled={!portValid || !portChanged} class="min-h-9 rounded-lg px-2 text-sm font-semibold text-accent-text disabled:text-muted">套用</button>
                  </div>
                  {#snippet note()}
                    <p id="port-help" class={portValid ? '' : 'text-danger'}>
                      {portValid ? '1024 到 65535。如果顯示「已被其他程式使用」，換一個數字。' : '請輸入 1024 到 65535 的數字。'}
                    </p>
                    {#if portMessage}<p role="status" class="mt-1 text-success">{portMessage}</p>{/if}
                  {/snippet}
                </SettingsGroup>
              </form>
            {:else if topic === 'look'}
              <div role="radiogroup" aria-label="主題">
                <SettingsGroup>
                  <div class="grid grid-cols-3 gap-2 p-3">
                    {#each themes as t (t.value)}
                      <!-- relative: keeps the sr-only (absolute) radio inside the label, so focusing it never scrolls the page. -->
                      <label class="relative flex cursor-pointer flex-col items-center gap-2 rounded-lg p-2 has-focus-visible:outline-2 has-focus-visible:outline-accent">
                        <!-- Preview: each half pins its scheme (scheme-* classes, see app.css), so the tokens show that theme. -->
                        <span class="flex h-16 w-full max-w-32 overflow-hidden rounded-lg border border-line" aria-hidden="true">
                          {#each t.swatch ? [t.swatch] : ['light', 'dark'] as scheme (scheme)}
                            <span class="flex flex-1 flex-col gap-1.5 bg-canvas p-2 {scheme === 'dark' ? 'scheme-dark' : 'scheme-light'}">
                              <span class="h-1.5 w-3/4 rounded-full bg-ink/80"></span>
                              <span class="h-1.5 w-1/2 rounded-full bg-muted/60"></span>
                              <span class="mt-auto h-2 w-1/3 rounded-full bg-accent"></span>
                            </span>
                          {/each}
                        </span>
                        <span class="text-sm">{t.label}</span>
                        <input type="radio" name="theme" value={t.value} class="peer sr-only" bind:group={theme} onchange={() => setTheme(t.value)} />
                        <span class="grid size-5 place-items-center rounded-full border border-muted text-transparent peer-checked:border-accent peer-checked:bg-accent peer-checked:text-accent-ink" aria-hidden="true"><Icon name="check" size={14} /></span>
                      </label>
                    {/each}
                  </div>
                  {#snippet note()}系統目前是{systemDark ? '深色' : '淺色'}。{/snippet}
                </SettingsGroup>
              </div>
            {:else}
              <SettingsGroup>
                <label class="row cursor-pointer">
                  <span class="flex-1">關閉視窗時縮到系統匣</span>
                  <input type="checkbox" role="switch" class="switch" checked={settings.closeToTray} onchange={(e) => save({ closeToTray: e.currentTarget.checked })} />
                </label>
                {#snippet note()}
                  {settings?.closeToTray
                    ? '關閉視窗後伺服器繼續運作，手機還是可以傳檔案。要完全結束，請在系統匣圖示上按右鍵選「結束」。'
                    : '目前關閉視窗會直接結束程式，手機就無法再傳檔案。'}
                {/snippet}
              </SettingsGroup>
              {#if info}
                <SettingsGroup title="關於">
                  <p class="row"><span class="flex-1">版本</span><span class="text-muted">{info.version}</span></p>
                  <p class="row"><span class="shrink-0">設定檔</span><span class="min-w-0 flex-1 text-right text-sm break-all text-muted select-all">{info.settingsPath}</span></p>
                </SettingsGroup>
              {/if}
            {/if}
          {/if}
        </div>
      </div>
    {/key}
  </div>
</div>
