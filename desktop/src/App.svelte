<script lang="ts">
  import { onMount } from 'svelte';
  import Sidebar from './components/Sidebar.svelte';
  import { app, start } from './lib/store.svelte';
  import Connect from './screens/Connect.svelte';
  import History from './screens/History.svelte';
  import Placeholder from './screens/Placeholder.svelte';
  import Transfers from './screens/Transfers.svelte';

  onMount(() => {
    void start();
  });
</script>

<div class="flex h-dvh">
  <Sidebar />
  <main class="min-w-0 flex-1 overflow-y-auto px-10 pt-8 pb-12">
    {#if app.screen === 'connect'}
      <Connect />
    {:else if app.screen === 'transfers'}
      <Transfers />
    {:else if app.screen === 'history'}
      <History />
    {:else}
      <Placeholder title="設定" note="設定頁在下一步實作。現在可以在「連線手機」變更輸出資料夾和網路。" />
    {/if}
  </main>
</div>
