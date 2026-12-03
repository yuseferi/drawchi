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
  const response = await new Promise<{ access_token: string; expires_in: number; error?: string }>((resolve, reject) => {
    const client = google.accounts.oauth2.initTokenClient({ client_id: clientId, scope: 'https://www.googleapis.com/auth/drive.file', login_hint: email || undefined, callback: (value: { access_token: string; expires_in: number; error?: string }) => value.error ? reject(new Error(value.error)) : resolve(value), error_callback: () => reject(new Error('Google sign-in was cancelled or blocked.')) });
    client.requestAccessToken({ prompt: silent ? '' : 'consent', login_hint: email || undefined });
  });
  // The engine rejects a token for a different account before storing anything.
  const result = await api.setGoogleToken(response.access_token, response.expires_in, email);
  if (!result.ok || !result.data) throw new Error(result.error || 'Could not connect Google Drive.');
  const account = result.data;
  if (email && account.login.toLowerCase() !== email.toLowerCase()) throw new Error(`Please reconnect the Google account ${email}.`);
  tokens.set(account.id, { value: response.access_token, expiresAt: Date.now() + Math.max(0, response.expires_in - 30) * 1000 });
  return account;
}
export async function pickGoogle(mode: 'folder' | 'file', accountId: string): Promise<{ id: string; name: string }> {
  await load();
  const token = tokens.get(accountId);
  if (!token || token.expiresAt <= Date.now()) { tokens.delete(accountId); throw Object.assign(new Error('Reconnect Google Drive before opening the picker.'), { accountId, code: 'auth_required' }); }
  const picker = (window as unknown as GoogleWindow).google.picker;
  const view = new picker.DocsView(mode === 'folder' ? picker.ViewId.FOLDERS : picker.ViewId.DOCS);
  // Show shared drives as well as My Drive in the picker.
  view.setEnableDrives(true);
  if (mode === 'folder') view.setIncludeFolders(true).setSelectFolderEnabled(true).setMimeTypes('application/vnd.google-apps.folder');
  else view.setIncludeFolders(true);
  return new Promise((resolve, reject) => {
    let settled = false;
    const done = (fn: () => void) => { if (settled) return; settled = true; fn(); };
    const instance = new picker.PickerBuilder().addView(view).setOAuthToken(token.value).setDeveloperKey(apiKey).setAppId(appId).setCallback((data: { action: string; docs?: { id: string; name: string }[] }) => {
      if (data.action === picker.Action.PICKED) {
        const file = data.docs?.[0];
        if (!file) { done(() => reject(new Error('No file selected.'))); return; }
        if (mode === 'file' && !/\.excalidraw(?:\.enc)?$/i.test(file.name)) { done(() => reject(new Error('Choose an .excalidraw or .excalidraw.enc file.'))); return; }
        done(() => resolve(file));
      } else if (data.action === picker.Action.CANCEL) done(() => reject(new Error('Selection cancelled.')));
      else if (data.action === picker.Action.ERROR || data.action === 'error') done(() => reject(new Error('Google Picker could not open. Please try again.')));
      // picker.Action.LOADED is non-terminal: the user is still choosing.
    }).build();
    instance.setVisible(true);
  });
}
export function forgetGoogle(accountId: string) { tokens.delete(accountId); }
