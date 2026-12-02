import { copyFileSync, mkdirSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [
    svelte(),
    tailwindcss(),
    {
      // MediaPipe loads its WebAssembly by URL; ship it instead of using a CDN.
      name: 'copy-smart-wasm',
      closeBundle() {
        const from = resolve(import.meta.dirname, 'node_modules/@mediapipe/tasks-retrieval/wasm');
        const to = resolve(import.meta.dirname, 'dist/smart-wasm');
        mkdirSync(to, { recursive: true });
        for (const ext of ['js', 'wasm']) {
          const file = `retrieval_wasm_module_internal.${ext}`;
          copyFileSync(resolve(from, file), resolve(to, file));
        }
      },
    },
    {
      // desktop/embed.go embeds dist/, which must exist even before the first
      // build; keep the committed placeholder after Vite empties the folder.
      name: 'keep-gitkeep',
      closeBundle() {
        writeFileSync(resolve(import.meta.dirname, 'dist/.gitkeep'), '');
      },
    },
  ],
  worker: {
    format: 'es', // the smart-sorting worker loads HEIC support on demand
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
  test: {
    include: ['src/**/*.test.ts'],
  },
});
