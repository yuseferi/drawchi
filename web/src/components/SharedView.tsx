import { useEffect, useRef, useState } from 'react';
import { Excalidraw } from '@excalidraw/excalidraw';
import { AlertCircle, ArrowUpRight, Copy, LoaderCircle, LockKeyhole } from 'lucide-react';
import BrandGlyph from './BrandGlyph';
import { decodeScene } from '../share';

export default function SharedView({ hash, theme, ready, engineError, onRetry, onOpen, onSave }: {
  hash: string; theme: 'light' | 'dark'; ready: boolean; engineError: boolean;
  onRetry: () => void; onOpen: () => void; onSave: (scene: string) => Promise<void>;
}) {
  const [scene, setScene] = useState<string | null>(null);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    let cancelled = false;
    heading.current?.focus();
    void decodeScene(hash).then(value => { if (!cancelled) setScene(value); }).catch((error: unknown) => {
      if (!cancelled) setError(error instanceof Error ? error.message : "This link may be incomplete, invalid, or unsupported by your browser.");
    });
    return () => { cancelled = true; };
  }, [hash]);

  useEffect(() => {
    const key = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !saving) { event.preventDefault(); event.stopPropagation(); onOpen(); }
    };
    window.addEventListener('keydown', key, true);
    return () => window.removeEventListener('keydown', key, true);
  }, [onOpen, saving]);

  const save = async () => {
    if (!scene || !ready || saving) return;
    setSaving(true); setError('');
    try { await onSave(scene); }
    catch (error) { setError(error instanceof Error ? error.message : "Couldn't save a copy. Please try again."); }
    finally { setSaving(false); }
  };

  return <div className="shared-view">
    <header className="shared-header">
      <div className="shared-identity"><span className="shared-brand" aria-hidden="true"><BrandGlyph size={22}/></span><div><span className="eyebrow">DRAWCHI / SHARED DRAWING</span><h1 ref={heading} tabIndex={-1}>Read-only snapshot</h1></div></div>
      <div className="shared-actions"><button className="button button-light" onClick={onOpen} disabled={saving}>Open drawchi <ArrowUpRight size={15}/></button><button className="button button-dark" onClick={() => void save()} disabled={!ready || !scene || saving}><Copy size={15}/>{saving ? 'Saving…' : 'Save a copy'}</button></div>
    </header>
    {engineError && <div className="shared-engine-error" role="alert"><AlertCircle size={18}/><span>The workspace couldn't start. You can still view this snapshot; retry to save a copy.</span><button className="button button-light" onClick={onRetry}>Retry workspace</button></div>}
    {scene ? <><div className="shared-caption"><LockKeyhole size={13}/> This is a snapshot. Changes to the original won't appear here.{!ready && !engineError && <span role="status">Starting the workspace…</span>}</div>
      {error && <div className="shared-save-error" role="alert">{error}</div>}
      <main className="shared-canvas" aria-label="Read-only drawing"><Excalidraw initialData={JSON.parse(scene)} theme={theme} viewModeEnabled /></main></>
      : <main className="shared-state">{error ? <div className="shared-card" role="alert"><span className="shared-card-icon"><AlertCircle size={22}/></span><h2>Couldn't open this snapshot</h2><p>{error}</p><button className="button button-dark" onClick={onOpen}>Open drawchi <ArrowUpRight size={15}/></button></div> : <div className="shared-loading" role="status"><LoaderCircle className="spin" size={23}/><span>Opening snapshot…</span></div>}</main>}
  </div>;
}
