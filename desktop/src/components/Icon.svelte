<!--
  Stroke icons on a 24-unit grid, decorative by default (aria-hidden): the
  control next to them carries the accessible name.
-->
<script lang="ts" module>
  export type IconName =
    | 'logo' | 'qr' | 'transfer' | 'history' | 'settings' | 'wifi' | 'phone' | 'usb' | 'monitor'
    | 'folder' | 'copy' | 'refresh' | 'check' | 'alert' | 'external'
    | 'image' | 'video' | 'file' | 'check-circle' | 'minus-circle'
    | 'tag' | 'contrast' | 'chevron' | 'back';
</script>

<script lang="ts">
  let { name, size = 18, class: className = '' }: { name: IconName; size?: number; class?: string } = $props();
</script>

<svg
  class={className}
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="2"
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"
>
  {#if name === 'logo'}
    <path d="M8.3 8.3 7 4.8l3.6 2.2" /><path d="M15.7 8.3 17 4.8l-3.6 2.2" /><path d="M6.8 12a5.2 5.2 0 0 1 10.4 0" /><rect x="3.5" y="12" width="17" height="8.5" rx="2.2" /><path d="M12 14.2v3.6" /><path d="m10.4 16.3 1.6 1.6 1.6-1.6" /><path d="M10 10.2h.01" /><path d="M14 10.2h.01" />
  {:else if name === 'qr'}
    <rect x="3" y="3" width="7" height="7" rx="1" /><rect x="14" y="3" width="7" height="7" rx="1" /><rect x="3" y="14" width="7" height="7" rx="1" /><path d="M14 14h3v3h-3z" /><path d="M17 20h4v-3" /><path d="M20 14v.01" />
  {:else if name === 'transfer'}
    <path d="M7 3v14" /><path d="m3 13 4 4 4-4" /><path d="M17 21V7" /><path d="m21 11-4-4-4 4" />
  {:else if name === 'history'}
    <circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" />
  {:else if name === 'settings'}
    <path d="M4 6h9" /><path d="M19 6h1" /><circle cx="16" cy="6" r="2" /><path d="M4 12h3" /><path d="M13 12h7" /><circle cx="10" cy="12" r="2" /><path d="M4 18h11" /><circle cx="18" cy="18" r="2" />
  {:else if name === 'wifi'}
    <path d="M2 9a14.5 14.5 0 0 1 20 0" /><path d="M5 12.5a10 10 0 0 1 14 0" /><path d="M8.5 16a5 5 0 0 1 7 0" /><path d="M12 19.5h.01" />
  {:else if name === 'phone'}
    <rect x="7" y="2" width="10" height="20" rx="2" /><path d="M11 18h2" />
  {:else if name === 'usb'}
    <path d="M12 21V4" /><path d="m9 7 3-3 3 3" /><path d="M12 16 8 14v-3" /><path d="m12 13 4-2V8" /><circle cx="12" cy="20" r="1.5" />
  {:else if name === 'monitor'}
    <rect x="3" y="4" width="18" height="12" rx="2" /><path d="M9 20h6" /><path d="M12 16v4" />
  {:else if name === 'folder'}
    <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
  {:else if name === 'copy'}
    <rect x="9" y="9" width="11" height="11" rx="2" /><path d="M5 15V5a2 2 0 0 1 2-2h10" />
  {:else if name === 'refresh'}
    <path d="M20 11a8 8 0 1 0-2.3 5.7" /><path d="M20 4v7h-7" />
  {:else if name === 'check'}
    <path d="m5 12.5 4.5 4.5L19 7.5" />
  {:else if name === 'alert'}
    <circle cx="12" cy="12" r="9" /><path d="M12 8v5" /><path d="M12 16h.01" />
  {:else if name === 'image'}
    <rect x="3" y="3" width="18" height="18" rx="2" /><circle cx="9" cy="9" r="2" /><path d="m21 15-4.5-4.5L6 21" />
  {:else if name === 'video'}
    <rect x="2" y="6" width="14" height="12" rx="2" /><path d="m16 10.5 6-3.5v10l-6-3.5" />
  {:else if name === 'file'}
    <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" /><path d="M14 3v5h5" />
  {:else if name === 'check-circle'}
    <circle cx="12" cy="12" r="9" /><path d="m8 12.5 2.5 2.5L16 9.5" />
  {:else if name === 'minus-circle'}
    <circle cx="12" cy="12" r="9" /><path d="M8 12h8" />
  {:else if name === 'tag'}
    <path d="M3 5a2 2 0 0 1 2-2h6.5L21 12.5a1.5 1.5 0 0 1 0 2.1L14.6 21a1.5 1.5 0 0 1-2.1 0L3 11.5z" /><path d="M8 8h.01" />
  {:else if name === 'contrast'}
    <circle cx="12" cy="12" r="9" /><path d="M12 3v18" /><path d="M12 8h7.5" /><path d="M12 12h9" /><path d="M12 16h7.5" />
  {:else if name === 'chevron'}
    <path d="m9 5 7 7-7 7" />
  {:else if name === 'back'}
    <path d="m15 5-7 7 7 7" />
  {:else if name === 'external'}
    <path d="M14 4h6v6" /><path d="M20 4 11 13" /><path d="M18 14v4a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4" />
  {/if}
</svg>
