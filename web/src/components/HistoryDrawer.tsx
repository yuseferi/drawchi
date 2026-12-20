import { useEffect, useMemo, useRef, useState } from 'react';
import { Excalidraw } from '@excalidraw/excalidraw';
import { X } from 'lucide-react';
import type { ExcalidrawImperativeAPI } from '@excalidraw/excalidraw/types';
import type { DrawchiAPI, Revision, RevisionContent, Session } from '../types/drawchi';

function relativeTime(value: string) {
  const time = Date.parse(value);
  if (!Number.isFinite(time)) return 'Date unavailable';
  const date = new Date(time);
  const now = new Date();
  const seconds = (time - now.getTime()) / 1000;
  const [unit, divisor]: [Intl.RelativeTimeFormatUnit, number] = Math.abs(seconds) < 60 ? ['second', 1] : Math.abs(seconds) < 3600 ? ['minute', 60] : Math.abs(seconds) < 86400 ? ['hour', 3600] : ['day', 86400];
  const relative = new Intl.RelativeTimeFormat(undefined, { numeric: 'always', style: 'short' }).format(Math.round(seconds / divisor), unit);
  const today = date.getFullYear() === now.getFullYear() && date.getMonth() === now.getMonth() && date.getDate() === now.getDate();
  const clock = date.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' });
  const absolute = today ? clock : `${date.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })} · ${clock}`;
  return `${relative} · ${absolute}`;
}

// A read-only Excalidraw preview that always fits the whole diagram in its box, and refits when
// the box changes size (the narrow-screen toggle shows and hides panes).
function PreviewCanvas({ sceneJSON, theme }: { sceneJSON: string; theme: 'light' | 'dark' }) {
  const [canvas, setCanvas] = useState<ExcalidrawImperativeAPI | null>(null);
  const box = useRef<HTMLDivElement>(null);
  const initialData = useMemo(() => { try { return JSON.parse(sceneJSON) as Parameters<typeof Excalidraw>[0]['initialData']; } catch { return undefined; } }, [sceneJSON]);
  useEffect(() => {
    const element = box.current;
    if (!canvas || !element) return;
    let frame = 0;
    let fitted = false;
    const fit = () => {
      if (!element.clientWidth || canvas.getAppState().isLoading) return;
      fitted = true;
      const elements = canvas.getSceneElements();
      if (elements.length) canvas.scrollToContent(elements, { fitToContent: true, viewportZoomFactor: 0.9 });
    };
    const schedule = () => { cancelAnimationFrame(frame); frame = requestAnimationFrame(fit); };
    const stop = canvas.onChange(() => { if (!fitted) schedule(); });
    // A hidden pane has no width; refit when the mobile switch reveals it.
    const observer = new ResizeObserver(schedule);
    observer.observe(element);
    schedule();
    return () => { cancelAnimationFrame(frame); observer.disconnect(); stop(); };
  }, [canvas]);
  return <div className="revision-canvas" ref={box}><Excalidraw initialData={initialData} viewModeEnabled theme={theme} excalidrawAPI={setCanvas}/></div>;
}

export default function HistoryDrawer({ api, session, onClose, onRestore, theme, onLocked, getCurrentScene }: { api: DrawchiAPI; session: Session; onClose: () => void; onRestore: (revision: string) => Promise<void>; theme: 'light' | 'dark'; onLocked: (work: () => Promise<void>) => void; getCurrentScene: () => string }) {
  const [revisions, setRevisions] = useState<Revision[]>([]);
  const [selected, setSelected] = useState<RevisionContent | null>(null);
  const [listLoading, setListLoading] = useState('Loading history…');
  const [previewLoading, setPreviewLoading] = useState('');
  const [error, setError] = useState('');
  const [restoring, setRestoring] = useState(false);
  const [comparing, setComparing] = useState(false);
  const [currentScene, setCurrentScene] = useState('');
  const [pane, setPane] = useState<'current' | 'saved'>('saved');
  const generation = useRef(0);
  const close = useRef<HTMLButtonElement>(null);
  const loading = listLoading || previewLoading;
  useEffect(() => { const previous = document.activeElement as HTMLElement | null; close.current?.focus(); return () => previous?.focus(); }, []);
  useEffect(() => { let live = true; setListLoading('Loading history…'); api.listHistory(session.id).then(result => { if (!live) return; if (!result.ok) setError(result.error || 'Could not load history.'); else setRevisions(result.data || []); }).catch(e => { if (live) setError(String(e)); }).finally(() => { if (live) setListLoading(''); }); return () => { live = false; }; }, [api, session.id]);
  useEffect(() => () => { generation.current++; }, []);
  const select = async (revision: Revision) => { const token = ++generation.current; setSelected(null); setError(''); setPreviewLoading('Loading preview…'); try { const result = await api.loadRevision(session.id, revision.id); if (token !== generation.current) return; if (!result.ok || !result.data) { if (result.code === 'locked') { onLocked(async () => select(revision)); return; } throw new Error(result.error || 'Could not load this version.'); } setSelected(result.data); } catch (e) { if (token === generation.current) setError(e instanceof Error ? e.message : String(e)); } finally { if (token === generation.current) setPreviewLoading(''); } };
  const toggleCompare = () => { if (comparing) { setComparing(false); return; } try { setCurrentScene(getCurrentScene()); setError(''); setComparing(true); } catch (e) { setError(e instanceof Error ? e.message : 'Could not read the current drawing.'); } };
  const compare = comparing && !!selected;
  const restore = (id: string) => { setRestoring(true); setError(''); void onRestore(id).catch(e => { if ((e as { code?: string }).code === 'locked') onLocked(async () => onRestore(id)); else setError(e instanceof Error ? e.message : String(e)); }).finally(() => setRestoring(false)); };
  return <div className="history-backdrop" onMouseDown={e => { if (e.target === e.currentTarget) onClose(); }}>
    <aside className={`history-drawer ${comparing ? 'comparing' : ''}`} role="dialog" aria-modal="true" aria-labelledby="history-title" onKeyDown={e => { if (e.key === 'Escape') onClose(); }}>
      <div className="history-heading">
        <div><span className="eyebrow">YOUR DRAWING, THROUGH TIME</span><h2 id="history-title">Version history</h2></div>
        <button ref={close} className="icon-button" aria-label="Close history" onClick={onClose}><X size={20}/></button>
      </div>
      <p className="history-intro">Browse saved versions of {session.title}. Restoring a version changes your local drawing, not the remote file.</p>
      {loading && <p className="history-message" role="status">{loading}</p>}
      {error && <p className="history-message history-error" role="alert">{error}</p>}
      {!loading && !error && !revisions.length && <p className="history-message">No saved versions yet. Sync this drawing to create one.</p>}
      <div className="revision-list">
        {revisions.map(revision => <div className={`revision-row ${selected?.revision.id === revision.id ? 'selected' : ''}`} key={revision.id}>
          <button onClick={() => void select(revision)} aria-pressed={selected?.revision.id === revision.id}>
            <strong>{relativeTime(revision.createdAt)} {revision.current && <span className="current-badge">Current</span>}</strong>
            <span>{revision.author || 'Unknown author'}{session.location.provider === 'github' && revision.id ? ` · ${revision.id.slice(0, 7)}` : ''}{revision.message ? ` · ${revision.message}` : ''}</span>
          </button>
          {revision.webUrl && <a href={revision.webUrl} target="_blank" rel="noreferrer" aria-label="Open version on remote">↗</a>}
        </div>)}
      </div>
      {selected && <div className="revision-preview">
        <div className="revision-preview-heading">
          <h3>{compare ? 'Compare' : 'Preview'}</h3>
          <button className="button button-light revision-compare-toggle" aria-pressed={comparing} onClick={toggleCompare}>Compare with current drawing</button>
        </div>
        {compare ? <>
          <div className="revision-pane-toggle" role="group" aria-label="Choose which drawing to show">
            <button aria-pressed={pane === 'current'} onClick={() => setPane('current')}>Current drawing</button>
            <button aria-pressed={pane === 'saved'} onClick={() => setPane('saved')}>Saved revision</button>
          </div>
          <div className="revision-compare">
            <section className={`revision-pane ${pane === 'current' ? 'active' : ''}`} aria-label="Current drawing">
              <h4>Current drawing</h4>
              <span className="revision-pane-meta">Includes edits that haven’t been synced</span>
              <PreviewCanvas sceneJSON={currentScene} theme={theme}/>
            </section>
            <section className={`revision-pane ${pane === 'saved' ? 'active' : ''}`} aria-label="Saved revision">
              <h4>Saved revision</h4>
              <span className="revision-pane-meta">{relativeTime(selected.revision.createdAt)}</span>
              <PreviewCanvas key={selected.revision.id} sceneJSON={selected.sceneJSON} theme={theme}/>
            </section>
          </div>
        </> : <PreviewCanvas key={selected.revision.id} sceneJSON={selected.sceneJSON} theme={theme}/>}
        <p>Restoring makes this drawing Modified until you sync it.</p>
        <button className="button button-dark" disabled={restoring} onClick={() => restore(selected.revision.id)}>Restore this version</button>
      </div>}
    </aside>
  </div>;
}
