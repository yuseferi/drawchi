/// <reference types="vite-plugin-pwa/client" />
import { registerSW } from 'virtual:pwa-register';

interface BeforeInstallPromptEvent extends Event {
  prompt(): Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

let registered = false;
let installEvent: BeforeInstallPromptEvent | undefined;
let updateAvailable: (() => void) | undefined;
const updateListeners = new Set<(apply: () => void) => void>();
const installListeners = new Set<() => void>();

export function registerPWA(): void {
  if (registered || typeof window === 'undefined') return;
  registered = true;
  window.addEventListener('beforeinstallprompt', (event) => {
    event.preventDefault();
    installEvent = event as BeforeInstallPromptEvent;
    installListeners.forEach((listener) => listener());
  });
  window.addEventListener('appinstalled', () => {
    installEvent = undefined;
    installListeners.forEach((listener) => listener());
  });
  if (import.meta.env.DEV) return;
  const updateSW = registerSW({
    immediate: true,
    onNeedRefresh() {
      const apply = () => {
        updateAvailable = undefined;
        void updateSW();
      };
      updateAvailable = apply;
      updateListeners.forEach((listener) => listener(apply));
    },
    onRegisterError(error) { console.error('Service worker registration failed:', error); },
  });
}

export function onUpdateAvailable(cb: (apply: () => void) => void): () => void {
  updateListeners.add(cb);
  if (updateAvailable) cb(updateAvailable);
  return () => { updateListeners.delete(cb); };
}

export function canInstall(): boolean {
  return !!installEvent && !isStandalone();
}

export function onInstallAvailable(cb: () => void): () => void {
  installListeners.add(cb);
  if (canInstall()) cb();
  return () => { installListeners.delete(cb); };
}

export async function promptInstall(): Promise<'accepted' | 'dismissed' | 'unavailable'> {
  if (!canInstall() || !installEvent) return 'unavailable';
  const event = installEvent;
  installEvent = undefined;
  installListeners.forEach((listener) => listener());
  try {
    await event.prompt();
    return (await event.userChoice).outcome;
  } catch {
    return 'unavailable';
  }
}

export function isStandalone(): boolean {
  return typeof window !== 'undefined' && (window.matchMedia('(display-mode: standalone)').matches || (navigator as Navigator & { standalone?: boolean }).standalone === true);
}
