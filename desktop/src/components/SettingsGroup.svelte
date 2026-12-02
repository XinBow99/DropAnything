<!--
  One group of settings rows: an optional small title, the rows on one rounded
  surface with hairlines between them, and an optional note below. Groups are
  never nested. Rows use the .row class (app.css).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';

  let { title = '', children, note }: { title?: string; children: Snippet; note?: Snippet } = $props();
  const id = $props.id();
</script>

<section aria-labelledby={title ? id : undefined}>
  {#if title}
    <h2 {id} class="mb-1.5 px-4 text-[13px] font-medium text-muted">{title}</h2>
  {/if}
  <div class="divide-y divide-line overflow-clip rounded-xl bg-group">{@render children()}</div>
  {#if note}
    <div class="mt-1.5 px-4 text-[13px] text-pretty text-muted empty:hidden">{@render note()}</div>
  {/if}
</section>
