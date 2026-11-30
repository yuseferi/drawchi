import React from 'react';
import ReactDOM from 'react-dom/client';
import '@fontsource-variable/dm-sans';
import '@fontsource-variable/manrope';
import '@excalidraw/excalidraw/index.css';
import './style.css';
import App from './App';
import { registerPWA } from './pwa';

// Serve Excalidraw's canvas fonts from our own origin (copied into public/fonts by
// vite.config.ts) instead of its default CDN fallback.
(window as Window & { EXCALIDRAW_ASSET_PATH?: string }).EXCALIDRAW_ASSET_PATH = new URL(import.meta.env.BASE_URL, window.location.origin).toString();

registerPWA();

ReactDOM.createRoot(document.getElementById('root')!).render(<React.StrictMode><App /></React.StrictMode>);
