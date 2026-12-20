import type { Account, DrawchiAPI } from './types/drawchi';

const clientId = import.meta.env.VITE_GOOGLE_CLIENT_ID as string | undefined;
const apiKey = import.meta.env.VITE_GOOGLE_API_KEY as string | undefined;
const appId = import.meta.env.VITE_GOOGLE_APP_ID as string | undefined;
export const googleConfigured = !!(clientId && apiKey && appId);
// Google publishes these globals through its own scripts, not through npm.
type GoogleWindow = Window & { google: any; gapi: any }; // eslint-disable-line @typescript-eslint/no-explicit-any
let loading: Promise<void> | undefined;
let loaded = false;
const tokens = new Map<string, { value: string; expiresAt: number }>();
const driveScope = 'https://www.googleapis.com/auth/drive.file';
// One promise per script URL: a retry after a partial failure must not append a
// second copy of a script that already loaded.
const scripts = new Map<string, Promise<void>>();
function script(src: string) {
  const cached = scripts.get(src);
  if (cached) return cached;
  const p = new Promise<void>((resolve, reject) => {
    const el = document.createElement('script');
    el.src = src; el.async = true;
    el.onload = () => resolve();
    el.onerror = () => { el.remove(); reject(new Error('Could not load Google services. Check your connection and try again.')); };
    document.head.appendChild(el);
  });
  scripts.set(src, p);
  p.catch(() => { if (scripts.get(src) === p) scripts.delete(src); });
  return p;
}
async function load() {
  if (!googleConfigured) throw new Error('Google Drive is not configured in this build.');
  if (!loading) loading = Promise.all([script('https://accounts.google.com/gsi/client'), script('https://apis.google.com/js/api.js')]).then(() => new Promise<void>((resolve, reject) => (window as unknown as GoogleWindow).gapi.load('picker', { callback: resolve, onerror: () => reject(new Error('Could not load Google Picker.')) }))).then(() => { loaded = true; }).catch((e) => { loading = undefined; throw e; });
  await loading;
}
export const prepareGoogle = load;
export async function connectGoogle(api: DrawchiAPI, email?: string, silent = false): Promise<Account> {
  if (!loaded) throw new Error('Google services are still loading. Please try again.');
  const google = (window as unknown as GoogleWindow).google;
  const response = await new Promise<{ access_token: string; expires_in: number; scope: string; error?: string }>((resolve, reject) => {
    const client = google.accounts.oauth2.initTokenClient({ client_id: clientId, scope: driveScope, login_hint: email || undefined, callback: (value: { access_token: string; expires_in: number; scope: string; error?: string }) => value.error ? reject(new Error(value.error)) : resolve(value), error_callback: () => reject(new Error('Google sign-in was cancelled or blocked.')) });
    client.requestAccessToken({ prompt: silent ? '' : 'consent', login_hint: email || undefined });
  });
  if (!response.scope?.split(' ').includes(driveScope)) throw new Error('Google Drive access was not granted.');
  // The engine rejects a token for a different account before storing anything.
  const result = await api.setGoogleToken(response.access_token, response.expires_in, email);
  if (!result.ok || !result.data) throw new Error(result.error || 'Could not connect Google Drive.');
  const account = result.data;
  if (email && account.login.toLowerCase() !== email.toLowerCase()) throw new Error(`Please reconnect the Google account ${email}.`);
  tokens.set(account.id, { value: response.access_token, expiresAt: Date.now() + Math.max(0, response.expires_in - 30) * 1000 });
  return account;
}
export async function driveRequest<T>(accountId: string, path: string, init?: RequestInit): Promise<T> {
  const token = tokens.get(accountId);
  if (!token || token.expiresAt <= Date.now()) {
    tokens.delete(accountId);
    throw Object.assign(new Error('Reconnect Google Drive.'), { code: 'auth_required', accountId });
  }
  const response = await fetch(`https://www.googleapis.com/drive/v3/${path}`, {
    ...init,
    headers: { Authorization: `Bearer ${token.value}`, ...(init?.body ? { 'Content-Type': 'application/json' } : {}), ...init?.headers },
  });
  if (response.status === 401) {
    tokens.delete(accountId);
    throw Object.assign(new Error('Reconnect Google Drive.'), { code: 'auth_required', accountId });
  }
  if (!response.ok) {
    const data = await response.json().catch(() => null);
    throw new Error(data?.error?.message || `Google Drive request failed (${response.status}).`);
  }
  return response.json() as Promise<T>;
}
export async function pickGoogle(mode: 'folder' | 'file', accountId: string): Promise<{ id: string; name: string }> {
  await load();
  const token = tokens.get(accountId);
  if (!token || token.expiresAt <= Date.now()) { tokens.delete(accountId); throw Object.assign(new Error('Reconnect Google Drive before opening the picker.'), { accountId, code: 'auth_required' }); }
  const picker = (window as unknown as GoogleWindow).google.picker;
  const builder = new picker.PickerBuilder();
  if (mode === 'folder') {
    const folders = (viewId: string) => new picker.DocsView(viewId)
      .setIncludeFolders(true)
      .setSelectFolderEnabled(true)
      .setMimeTypes('application/vnd.google-apps.folder')
      .setMode(picker.DocsViewMode.LIST);
    builder.addView(folders(picker.ViewId.DOCS).setParent('root'));
    builder.addView(folders(picker.ViewId.FOLDERS).setEnableDrives(true));
  } else {
    const files = (viewId: string) => new picker.DocsView(viewId).setIncludeFolders(true);
    builder.addView(files(picker.ViewId.DOCS).setParent('root'));
    builder.addView(files(picker.ViewId.DOCS).setEnableDrives(true));
  }
  return new Promise((resolve, reject) => {
    let settled = false;
    const done = (fn: () => void) => { if (settled) return; settled = true; fn(); };
    const instance = builder.setOAuthToken(token.value).setDeveloperKey(apiKey).setAppId(appId).setCallback((data: { action: string; docs?: { id: string; name: string }[] }) => {
      if (data.action === picker.Action.PICKED) {
        const file = data.docs?.[0];
        if (!file) { done(() => reject(new Error('No file selected.'))); return; }
        if (mode === 'file' && !/\.excalidraw(?:\.enc)?$/i.test(file.name)) { done(() => reject(new Error('Choose an .excalidraw or .excalidraw.enc file.'))); return; }
        done(() => resolve(file));
      } else if (data.action === picker.Action.CANCEL) done(() => reject(Object.assign(new Error('Selection cancelled.'), { code: 'picker_cancelled' })));
      else if (data.action === picker.Action.ERROR || data.action === 'error') done(() => reject(new Error('Google Picker could not open. Please try again.')));
      // picker.Action.LOADED is non-terminal: the user is still choosing.
    }).build();
    instance.setVisible(true);
  });
}
export function forgetGoogle(accountId: string) { tokens.delete(accountId); }
