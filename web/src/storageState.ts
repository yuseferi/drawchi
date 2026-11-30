import type { Account, Location } from './types/drawvault';

export type StorageState = 'browser' | 'ok' | 'needs_auth' | 'invalid' | 'missing' | 'locked';

export function storageState(location: Location, accounts: Account[]): StorageState {
  if (location.provider === 'browser') return 'browser';
  const account = location.accountId && accounts.find(item => item.id === location.accountId && item.provider === location.provider);
  if (!account) return 'missing';
  if (account.status === 'locked') return 'locked';
  if (account.status === 'ok') return 'ok';
  return location.provider === 'gdrive' ? 'needs_auth' : 'invalid';
}
