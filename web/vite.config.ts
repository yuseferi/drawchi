import { cpSync, existsSync, statSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { defineConfig, type Plugin } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import { VitePWA } from 'vite-plugin-pwa';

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

const base = process.env.BASE_PATH || '/';
const wasmPath = fileURLToPath(new URL('./public/drawvault.wasm', import.meta.url));

export default defineConfig({
  base,
  define: {
    __DRAWVAULT_WASM_SIZE__: JSON.stringify(existsSync(wasmPath) ? statSync(wasmPath).size : 0),
  },
  plugins: [
    react(), tailwindcss(), excalidrawFonts(),
    VitePWA({
      strategies: 'generateSW',
      registerType: 'prompt',
      injectRegister: null,
      devOptions: { enabled: false },
      manifest: {
        name: 'drawvault',
        short_name: 'drawvault',
        description: 'Every diagram, versioned. A local-first Excalidraw workspace.',
        theme_color: '#f8f8f5',
        background_color: '#f8f8f5',
        display: 'standalone',
        start_url: base,
        scope: base,
        categories: ['productivity', 'graphics'],
        icons: [
          { src: 'pwa-192.png', sizes: '192x192', type: 'image/png' },
          { src: 'pwa-512.png', sizes: '512x512', type: 'image/png' },
          { src: 'pwa-maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
        ],
      },
      workbox: {
        // Bundle fonts are part of the shell: they may load before the first SW
        // controls the page, so runtime caching alone would miss them offline.
        globPatterns: ['**/*.{html,js,css,wasm,svg,png,webmanifest}', 'assets/*.woff2', 'fonts/{Excalifont,Nunito,Lilita,ComicShanns,Cascadia,Virgil,Liberation}/**/*.{woff,woff2,ttf}'],
        globIgnores: ['fonts/Xiaolai/**/*'],
        maximumFileSizeToCacheInBytes: 20 * 1024 * 1024,
        navigateFallback: 'index.html',
        navigateFallbackDenylist: [/\/(?:about|privacy|terms)\.html(?:\?.*)?$/],
        runtimeCaching: [
          {
            urlPattern: ({ url }) => /(^|\.)(?:api\.github\.com|googleapis\.com|accounts\.google\.com|apis\.google\.com)$/.test(url.hostname),
            handler: 'NetworkOnly',
          },
          {
            urlPattern: ({ url, sameOrigin }) => sameOrigin && (/\/fonts\//.test(url.pathname) || /\/assets\/[^/]+\.woff2$/.test(url.pathname)),
            handler: 'CacheFirst',
            options: { cacheName: 'drawvault-fonts' },
          },
        ],
      },
    }),
  ],
});
