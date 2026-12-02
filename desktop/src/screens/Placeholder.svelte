<script lang="ts">
  let { title, note }: { title: string; note: string } = $props();
</script>

<div class="mx-auto max-w-5xl">
  <h1 class="text-2xl font-semibold tracking-tight">{title}</h1>
  <p class="mt-6 rounded-xl border border-dashed border-line p-8 text-center text-sm text-muted">{note}</p>
</div>
