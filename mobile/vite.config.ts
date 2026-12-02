import { writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { defineConfig } from 'vite';

export default defineConfig({
  // The Go server serves this app under /m/.
  base: '/m/',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
  plugins: [
    {
      // mobile/embed.go embeds dist/, which must exist even before the first
      // build; keep the committed placeholder after Vite empties the folder.
      name: 'keep-gitkeep',
      closeBundle() {
        writeFileSync(resolve(import.meta.dirname, 'dist/.gitkeep'), '');
      },
    },
  ],
});
