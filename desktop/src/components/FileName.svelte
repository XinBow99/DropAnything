<!--
  A file name on one line: the base truncates, the extension stays visible.
  The full name stays in the DOM (screen readers, copy, find-in-page).
-->
<script lang="ts">
  import { splitName } from '../lib/format';

  let { name, class: className = '' }: { name: string; class?: string } = $props();
  const parts = $derived(splitName(name));
</script>

<span class="flex min-w-0 {className}" title={name}><span class="truncate">{parts.base}</span><span class="shrink-0">{parts.ext}</span></span>
