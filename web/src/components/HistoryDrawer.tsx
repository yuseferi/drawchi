import { useEffect, useRef, useState } from 'react';
import { Excalidraw } from '@excalidraw/excalidraw';
import { X } from 'lucide-react';
import type { DrawvaultAPI, Revision, RevisionContent, Session } from '../types/drawvault';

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

export default function HistoryDrawer({ api, session, onClose, onRestore, theme, onLocked }: { api: DrawvaultAPI; session: Session; onClose: () => void; onRestore: (revision: string) => Promise<void>; theme: 'light' | 'dark'; onLocked: (work: () => Promise<void>) => void }) {
  const [revisions, setRevisions] = useState<Revision[]>([]);
  const [selected, setSelected] = useState<RevisionContent | null>(null);
  const [loading, setLoading] = useState('Loading history…');
  const [error, setError] = useState('');
  const [restoring, setRestoring] = useState(false);
  const generation = useRef(0);
  const close = useRef<HTMLButtonElement>(null);
  useEffect(() => { const previous = document.activeElement as HTMLElement | null; close.current?.focus(); return () => previous?.focus(); }, []);
  useEffect(() => { let live = true; setLoading('Loading history…'); api.listHistory(session.id).then(result => { if (!live) return; if (!result.ok) setError(result.error || 'Could not load history.'); else setRevisions(result.data || []); }).catch(e => { if (live) setError(String(e)); }).finally(() => { if (live) setLoading(''); }); return () => { live = false; }; }, [api, session.id]);
  const select = async (revision: Revision) => { const token = ++generation.current; setSelected(null); setError(''); setLoading('Loading preview…'); try { const result = await api.loadRevision(session.id, revision.id); if (token !== generation.current) return; if (!result.ok || !result.data) { if (result.code === 'locked') { onLocked(async () => select(revision)); return; } throw new Error(result.error || 'Could not load this version.'); } setSelected(result.data); } catch (e) { if (token === generation.current) setError(e instanceof Error ? e.message : String(e)); } finally { if (token === generation.current) setLoading(''); } };
  let initialData: Parameters<typeof Excalidraw>[0]['initialData'];
  try { initialData = selected ? JSON.parse(selected.sceneJSON) : undefined; } catch { initialData = undefined; }
  return <div className="history-backdrop" onMouseDown={e => { if (e.target === e.currentTarget) onClose(); }}><aside className="history-drawer" role="dialog" aria-modal="true" aria-labelledby="history-title" onKeyDown={e => { if (e.key === 'Escape') onClose(); }}><div className="history-heading"><div><span className="eyebrow">YOUR DRAWING, THROUGH TIME</span><h2 id="history-title">Version history</h2></div><button ref={close} className="icon-button" aria-label="Close history" onClick={onClose}><X size={20}/></button></div><p className="history-intro">Browse saved versions of {session.title}. Restoring a version changes your local drawing, not the remote file.</p>{loading && <p className="history-message" role="status">{loading}</p>}{error && <p className="history-message history-error" role="alert">{error}</p>}{!loading && !error && !revisions.length && <p className="history-message">No saved versions yet. Sync this drawing to create one.</p>}<div className="revision-list">{revisions.map(revision => <div className={`revision-row ${selected?.revision.id === revision.id ? 'selected' : ''}`} key={revision.id}><button onClick={() => void select(revision)} aria-pressed={selected?.revision.id === revision.id}><strong>{relativeTime(revision.createdAt)} {revision.current && <span className="current-badge">Current</span>}</strong><span>{revision.author || 'Unknown author'}{session.location.provider === 'github' && revision.id ? ` · ${revision.id.slice(0, 7)}` : ''}{revision.message ? ` · ${revision.message}` : ''}</span></button>{revision.webUrl && <a href={revision.webUrl} target="_blank" rel="noreferrer" aria-label="Open version on remote">↗</a>}</div>)}</div>{selected && <div className="revision-preview"><h3>Preview</h3><div className="revision-canvas"><Excalidraw key={selected.revision.id} initialData={initialData} viewModeEnabled theme={theme}/></div><p>Restoring makes this drawing Modified until you sync it.</p><button className="button button-dark" disabled={restoring} onClick={() => { setRestoring(true); setError(''); void onRestore(selected.revision.id).catch(e => { if ((e as { code?: string }).code === 'locked') onLocked(async () => onRestore(selected.revision.id)); else setError(e instanceof Error ? e.message : String(e)); }).finally(() => setRestoring(false)); }}>Restore this version</button></div>}</aside></div>;
}
