import { useEffect, useState } from 'react';
import { exportToSvg } from '@excalidraw/excalidraw';
import type { DrawvaultAPI, SessionMeta } from '../types/drawvault';

export function useThumbnails(api: DrawvaultAPI | undefined, sessions: SessionMeta[]) {
  const [thumbnails, setThumbnails] = useState<Record<string, string>>({});
  const signature = sessions.map(s => `${s.id}:${s.updatedAt}`).join('|');
  useEffect(() => {
    if (!api || !sessions.length || !api.getThumbnails) return;
    let cancelled = false;
    const run = async () => {
      try {
        const result = await api.getThumbnails(JSON.stringify(sessions.map(s => s.id)));
        if (!result.ok || cancelled) return;
        const cached = result.data || {}; setThumbnails(cached);
        for (const session of sessions) {
          if (cancelled) return;
          if (cached[session.id]) continue;
          await new Promise<void>(resolve => { setTimeout(resolve, 75); });
          if (cancelled) return;
          const loaded = await api.loadSession(session.id); if (!loaded.ok || !loaded.data) continue;
          try {
            const scene = JSON.parse(loaded.data.sceneJSON) as Parameters<typeof exportToSvg>[0];
            const elements = (scene.elements || []).filter((element: { isDeleted: boolean }) => !element.isDeleted);
            if (!elements.length) continue;
            const svg = await exportToSvg({ ...scene, elements, files: scene.files || null, appState: { ...scene.appState, exportBackground: true, viewBackgroundColor: '#ffffff' }, exportPadding: 8 });
            svg.setAttribute('width', '120'); svg.setAttribute('height', '80');
            const text = new XMLSerializer().serializeToString(svg); if (new TextEncoder().encode(text).length > 65536 || cancelled) continue;
            // Do not cache a render made from an out-of-date scene.
            const latest = await api.loadSession(session.id); if (!latest.ok || latest.data?.sceneJSON !== loaded.data.sceneJSON) continue;
            const saved = await api.setThumbnail(session.id, text); if (saved.ok && !cancelled) setThumbnails(previous => ({ ...previous, [session.id]: text }));
          } catch { /* Empty or unsupported drawings keep the generic icon. */ }
        }
      } catch { /* Thumbnails are optional. */ }
    };
    void run(); return () => { cancelled = true; };
  }, [api, signature]);
  return thumbnails;
}
