import type { Account, DrawchiAPI } from './types/drawchi';

const clientId = import.meta.env.VITE_GOOGLE_CLIENT_ID as string | undefined;
export const googleConfigured = !!clientId;
// Google publishes these globals through its own scripts, not through npm.
type GoogleWindow = Window & { google: any }; // eslint-disable-line @typescript-eslint/no-explicit-any
let loading: Promise<void> | undefined;
let loaded = false;
const tokens = new Map<string, { value: string; expiresAt: number }>();
const driveScope = 'https://www.googleapis.com/auth/drive';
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
  if (!loading) loading = script('https://accounts.google.com/gsi/client').then(() => { loaded = true; }).catch((e) => { loading = undefined; throw e; });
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
export function forgetGoogle(accountId: string) { tokens.delete(accountId); }
