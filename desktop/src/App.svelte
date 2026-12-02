<script lang="ts">
  import { onMount } from 'svelte';
  import Sidebar from './components/Sidebar.svelte';
  import { app, start } from './lib/store.svelte';
  import Connect from './screens/Connect.svelte';
  import History from './screens/History.svelte';
  import Settings from './screens/Settings.svelte';
  import Transfers from './screens/Transfers.svelte';

  onMount(() => {
    void start();
  });
</script>

<div class="flex h-dvh">
  <Sidebar />
  <!-- relative: absolute children (sr-only labels) stay inside this scroll area instead of stretching the page, which would let the whole window scroll. -->
  <!-- 設定 brings its own two scrolling panes. -->
  <main class="relative min-w-0 flex-1 {app.screen === 'settings' ? 'overflow-hidden' : 'overflow-y-auto px-10 pt-8 pb-12'}">
    {#if app.screen === 'connect'}
      <Connect />
    {:else if app.screen === 'transfers'}
      <Transfers />
    {:else if app.screen === 'history'}
      <History />
    {:else}
      <Settings />
    {/if}
  </main>
</div>
