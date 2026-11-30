import { cpSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { defineConfig, type Plugin } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

// Copy Excalidraw's font files into public/fonts so they are served from our origin
// (see EXCALIDRAW_ASSET_PATH in src/main.tsx) rather than fetched from esm.sh.
function excalidrawFonts(): Plugin {
  return {
    name: 'drawvault-excalidraw-fonts',
    configResolved(config) {
      const src = fileURLToPath(new URL('./node_modules/@excalidraw/excalidraw/dist/prod/fonts', import.meta.url));
      if (!existsSync(src)) throw new Error(`Excalidraw fonts not found at ${src}; run npm ci`);
      cpSync(src, `${config.publicDir}/fonts`, { recursive: true });
    },
  };
}

export default defineConfig({ base: process.env.BASE_PATH || '/', plugins: [react(), tailwindcss(), excalidrawFonts()] });
