import { useEffect, useState } from 'react';

const CHANNEL = 'drawvault-tabs';

/**
 * Reports whether drawvault is open in another tab of this browser.
 *
 * Tabs share the same localStorage and IndexedDB but each runs its own engine, so two tabs
 * editing at once can overwrite each other's changes. The app can't lock across tabs, so it
 * warns instead. Tabs announce themselves over a BroadcastChannel and answer each other;
 * a tab that closes says goodbye, and silence for a while counts as closed.
 */
export function useOtherTabs(): boolean {
  const [others, setOthers] = useState(false);
  useEffect(() => {
    if (typeof BroadcastChannel === 'undefined') return;
    const id = Math.random().toString(36).slice(2);
    const channel = new BroadcastChannel(CHANNEL);
    const seen = new Map<string, number>();
    const refresh = () => {
      const now = Date.now();
      for (const [tab, at] of seen) if (now - at > 12000) seen.delete(tab);
      setOthers(seen.size > 0);
    };
    channel.onmessage = (event: MessageEvent<{ type: string; id: string }>) => {
      const { type, id: from } = event.data || {};
      if (!from || from === id) return;
      if (type === 'bye') seen.delete(from);
      else seen.set(from, Date.now());
      if (type === 'hello') channel.postMessage({ type: 'here', id });
      refresh();
    };
    channel.postMessage({ type: 'hello', id });
    const beat = setInterval(() => { channel.postMessage({ type: 'here', id }); refresh(); }, 5000);
    const bye = () => channel.postMessage({ type: 'bye', id });
    window.addEventListener('pagehide', bye);
    return () => { clearInterval(beat); window.removeEventListener('pagehide', bye); bye(); channel.close(); };
  }, []);
  return others;
}
