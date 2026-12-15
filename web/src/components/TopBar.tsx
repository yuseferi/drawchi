import { useEffect, useRef, useState } from 'react';
import { AlertTriangle, ArrowDownToLine, ArrowUpFromLine, Check, ChevronDown, Cloud, Copy, Download, GitBranch, HardDrive, History, LockKeyhole, LockKeyholeOpen, Menu, MoreHorizontal, Pencil, Plus, Settings2, Share2, X } from 'lucide-react';
import type { Session, SessionMeta, VaultStatus } from '../types/drawchi';
import type { StorageState } from '../storageState';
import { shareURL, SHARE_MAX_CHARS, SHARE_WARN_CHARS } from '../share';

export function StatusBadge({ status }: { status: SessionMeta['syncStatus'] }) {
  const label = status === 'synced' ? 'Synced' : status === 'modified' ? 'Modified' : status === 'conflict' ? 'Conflict' : 'Local only';
  return <span className={`status status-${status}`}><span />{label}</span>;
}

export default function TopBar({ active, storage, storageLoading, vault, onVault, tags, tagFocus, onRename, onSetTags, onMenu, onPush, onPull, onExport, onHistory, online, localSaveLabel, remoteSyncLabel, onRetryLocalSave, remoteSyncFailed, localSavePending, exportDark, onExportDark, onSettings, onChangeLocation, onMoveBrowser, onSnapshotScene, onStartRoom, busy }: {
  active: Session | null; storage: StorageState; storageLoading: boolean; vault: VaultStatus; onVault: () => void; tags: { tag: string; count: number }[]; tagFocus: number;
  onRename: (id: string, title: string) => void; onSetTags: (id: string, tags: string[]) => Promise<void>;
  onSnapshotScene: () => Promise<string>;
  onStartRoom?: () => void;
  onMenu: () => void; onPush: () => void; onPull: () => void; onExport: (format: 'json' | 'png' | 'svg' | 'copy') => void; onHistory: () => void; online: boolean; localSaveLabel: string; remoteSyncLabel: string; onRetryLocalSave?: () => void; remoteSyncFailed: boolean; localSavePending: boolean; exportDark: boolean; onExportDark: (value: boolean) => void; onSettings: () => void; onChangeLocation: () => void; onMoveBrowser: () => void; busy: boolean;
}) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState('');
  const [tagDraft, setTagDraft] = useState('');
  const [tagError, setTagError] = useState('');
  const [tagBusy, setTagBusy] = useState(false);
  const [tagOpen, setTagOpen] = useState(false);
  const [locationOpen, setLocationOpen] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const [shareOpen, setShareOpen] = useState(false);
  const [shareCopied, setShareCopied] = useState('');
  const [shareFallback, setShareFallback] = useState('');
  const [shareMessage, setShareMessage] = useState('');
  const [shareBusy, setShareBusy] = useState(false);
  const [moreOpen, setMoreOpen] = useState(false);
  const moreControl = useRef<HTMLDivElement>(null);
  const moreTrigger = useRef<HTMLButtonElement>(null);
  const locationControl = useRef<HTMLDivElement>(null);
  const exportControl = useRef<HTMLDivElement>(null);
  const locationTrigger = useRef<HTMLButtonElement>(null);
  const exportTrigger = useRef<HTMLButtonElement>(null);
  const tagTrigger = useRef<HTMLButtonElement>(null);
  const shareControl = useRef<HTMLDivElement>(null);
  const shareTrigger = useRef<HTMLButtonElement>(null);
  const shareFallbackInput = useRef<HTMLInputElement>(null);
  const shareTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const tagInput = useRef<HTMLInputElement>(null);
  const canceled = useRef(false);
  useEffect(() => { setEditing(false); setTagOpen(false); setTagDraft(''); setTagError(''); }, [active?.id]);
  useEffect(() => { setShareOpen(false); setShareCopied(''); setShareFallback(''); setShareMessage(''); if (shareTimer.current) clearTimeout(shareTimer.current); }, [active?.id, active?.location.webUrl]);
  useEffect(() => { if (busy) setShareOpen(false); }, [busy]);
  useEffect(() => { setMoreOpen(false); setLocationOpen(false); setExportOpen(false); }, [active?.id]);
  useEffect(() => {
    if (!locationOpen && !exportOpen && !tagOpen) return;
    const outside = (event: PointerEvent) => {
      const target = event.target as Node;
      if (!locationControl.current?.contains(target)) setLocationOpen(false);
      if (!exportControl.current?.contains(target)) setExportOpen(false);
      if (!(target instanceof Element) || !target.closest('.tag-control')) setTagOpen(false);
    };
    const escape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      event.preventDefault();
      event.stopPropagation();
      if (tagOpen) { setTagOpen(false); tagTrigger.current?.focus(); }
      else if (locationOpen) { setLocationOpen(false); locationTrigger.current?.focus(); }
      else if (exportOpen) { setExportOpen(false); exportTrigger.current?.focus(); }
    };
    document.addEventListener('pointerdown', outside);
    document.addEventListener('keydown', escape, true);
    return () => { document.removeEventListener('pointerdown', outside); document.removeEventListener('keydown', escape, true); };
  }, [locationOpen, exportOpen, tagOpen]);
  useEffect(() => {
    if (!moreOpen) return;
    const outside = (event: PointerEvent) => { if (!moreControl.current?.contains(event.target as Node)) setMoreOpen(false); };
    const escape = (event: KeyboardEvent) => { if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); setMoreOpen(false); moreTrigger.current?.focus(); } };
    document.addEventListener('pointerdown', outside);
    document.addEventListener('keydown', escape, true);
    return () => { document.removeEventListener('pointerdown', outside); document.removeEventListener('keydown', escape, true); };
  }, [moreOpen]);
  useEffect(() => () => { if (shareTimer.current) clearTimeout(shareTimer.current); }, []);
  useEffect(() => {
    if (!shareOpen) return;
    const outside = (event: PointerEvent) => { if (!shareControl.current?.contains(event.target as Node)) setShareOpen(false); };
    const escape = (event: KeyboardEvent) => { if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); setShareOpen(false); shareTrigger.current?.focus(); } };
    document.addEventListener('pointerdown', outside);
    document.addEventListener('keydown', escape, true);
    return () => { document.removeEventListener('pointerdown', outside); document.removeEventListener('keydown', escape, true); };
  }, [shareOpen]);
  useEffect(() => { if (tagFocus) { setTagOpen(true); requestAnimationFrame(() => tagInput.current?.focus()); } }, [tagFocus, active?.id]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'F2' && active && !(e.target instanceof HTMLInputElement) && !(e.target instanceof HTMLTextAreaElement) && !(e.target instanceof HTMLElement && e.target.isContentEditable)) { e.preventDefault(); setDraft(active.title); setEditing(true); }
    };
    window.addEventListener('keydown', onKey); return () => window.removeEventListener('keydown', onKey);
  }, [active]);
  const beginRename = () => { if (active && !busy) { canceled.current = false; setDraft(active.title); setEditing(true); } };
  const commit = () => { if (!canceled.current && active && draft.trim() && draft.trim() !== active.title) onRename(active.id, draft.trim()); setEditing(false); canceled.current = false; };
  const saveTags = async (next: string[], clear = false) => {
    if (!active || tagBusy) return;
    setTagBusy(true); setTagError('');
    try { await onSetTags(active.id, next); if (clear) setTagDraft(''); }
    catch (e) { setTagError(e instanceof Error ? e.message : String(e)); }
    finally { setTagBusy(false); }
  };
  const addTag = (value: string) => { const tag = value.trim().replace(/\s+/g, ' '); if (!tag) return; void saveTags([...(active?.tags || []), tag], true); };
  const shareUrl = active && active.location.provider !== 'browser' ? active.location.webUrl : '';
  const copyLink = async (url: string, kind: string) => {
    try {
      if (!navigator.clipboard?.writeText) throw new Error('Clipboard unavailable');
      await navigator.clipboard.writeText(url);
      setShareFallback(''); setShareCopied(kind);
      if (shareTimer.current) clearTimeout(shareTimer.current);
      shareTimer.current = setTimeout(() => setShareCopied(''), 2500);
    } catch { setShareCopied(''); setShareFallback(url); requestAnimationFrame(() => { shareFallbackInput.current?.focus(); shareFallbackInput.current?.select(); }); }
  };
  const copySnapshot = async () => {
    if (!active || shareBusy) return;
    setShareBusy(true); setShareMessage(''); setShareFallback(''); setShareCopied('');
    try {
      const url = await shareURL(await onSnapshotScene());
      if (url.length > SHARE_MAX_CHARS) { setShareMessage('This drawing is too large for a link. Export an .excalidraw file instead.'); return; }
      if (url.length > SHARE_WARN_CHARS) setShareMessage('This link is long and may not work in every app or browser. Consider exporting a file instead.');
      await copyLink(url, 'snapshot');
    } catch { setShareMessage("Couldn't create a link. Try exporting an .excalidraw file instead."); }
    finally { setShareBusy(false); }
  };
  const syncAction = storage === 'browser' ? 'Save to…' : storage === 'missing' ? 'Fix storage…' : storage === 'ok' && remoteSyncFailed ? 'Retry sync' : storage === 'ok' || storage === 'locked' ? 'Sync' : 'Reconnect';
  return <header className="topbar">
    <div className="topbar-title"><div className="title-head"><button className="icon-button menu-button" onClick={onMenu} aria-label="Toggle sidebar"><Menu size={19} /></button><div className="title-stack"><span className="eyebrow">WORKSPACE / CANVAS</span><div className="title-row">{active ? editing ? <input className="title-input" autoFocus aria-label="Session title" value={draft} onChange={(e) => setDraft(e.target.value)} onFocus={(e) => e.target.select()} onBlur={commit} onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); e.currentTarget.blur(); } if (e.key === 'Escape') { canceled.current = true; e.currentTarget.blur(); } }} /> : <button className="title-edit" onClick={beginRename} aria-label={`Rename ${active.title}`} title="Rename session (F2)"><strong>{active.title}</strong><Pencil size={13}/></button> : <strong>Your workspace</strong>}{active && <StatusBadge status={localSavePending && active.syncStatus === 'synced' ? 'modified' : active.syncStatus} />}</div></div><button className="button button-dark mobile-save" aria-label={syncAction} onClick={onPush} disabled={!active || busy || (storageLoading && storage !== 'browser') || (!online && storage !== 'missing')}><ArrowUpFromLine size={16}/><span>{syncAction}</span></button></div>
      <div className="topbar-meta">
      {active && <div className="location-control" ref={locationControl}><button ref={locationTrigger} className="location-chip" aria-controls="location-menu" aria-expanded={locationOpen} onClick={() => setLocationOpen(!locationOpen)}>{active.location.encrypted ? <LockKeyhole size={14}/> : storage !== 'ok' && storage !== 'browser' && storage !== 'locked' && !storageLoading ? <AlertTriangle size={14}/> : active.location.provider === 'github' ? <GitBranch size={14}/> : active.location.provider === 'gdrive' ? <Cloud size={14}/> : <HardDrive size={14}/>}<span>{storage !== 'ok' && storage !== 'browser' && storage !== 'locked' && !storageLoading ? 'Not connected' : storage === 'browser' ? 'This browser' : active.location.label}</span><ChevronDown className="location-chevron" size={14} aria-hidden="true"/></button>{locationOpen && <div id="location-menu" className="location-menu" onKeyDown={e => { if (e.key === 'Escape') setLocationOpen(false); }}><button disabled={!online || busy} title={!online ? "Connect to the internet to change location" : busy ? "Wait for the current save to finish" : undefined} onClick={() => { setLocationOpen(false); onChangeLocation(); }}>Change location…</button>{active.location.webUrl && <a href={active.location.webUrl} target="_blank" rel="noreferrer">Open in {active.location.provider === 'github' ? 'GitHub' : 'Drive'} ↗</a>}{active.location.provider !== 'browser' && <button disabled={busy} onClick={() => { setLocationOpen(false); onMoveBrowser(); }}>Move to this browser</button>}</div>}</div>}
      {active && <div className="tag-control"><button ref={tagTrigger} className="tag-trigger" aria-expanded={tagOpen} aria-controls="tag-editor" onClick={() => { setTagOpen(!tagOpen); if (!tagOpen) requestAnimationFrame(() => tagInput.current?.focus()); }}><span className="tag-trigger-label">{(active.tags || []).length ? active.tags.slice(0, 2).join(' · ') + (active.tags.length > 2 ? ` +${active.tags.length - 2}` : '') : 'Add tags'}</span><Plus size={13}/></button>{tagOpen && <div className="tag-editor" id="tag-editor" onKeyDown={(e) => { if (e.key === 'Escape') { setTagOpen(false); } }}><div className="tag-editor-heading"><strong>Session tags</strong><button className="icon-button" aria-label="Close tag editor" onClick={() => setTagOpen(false)}><X size={15}/></button></div><p>Organize this session with tags.</p><div className="editable-tags">{(active.tags || []).map((tag) => <span className="editable-tag" key={tag}>{tag}<button disabled={tagBusy} aria-label={`Remove ${tag} tag`} onClick={() => void saveTags((active.tags || []).filter((t) => t !== tag))}><X size={12}/></button></span>)}</div><label className="tag-input-label" htmlFor="tag-input">Add a tag</label><input ref={tagInput} id="tag-input" list="existing-tags" placeholder="Type a tag and press Enter" value={tagDraft} disabled={tagBusy} aria-describedby={tagError ? 'tag-error' : 'tag-help'} onChange={(e) => { const v = e.target.value; if (v.endsWith(',')) addTag(v.slice(0, -1)); else setTagDraft(v); }} onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ',') { e.preventDefault(); addTag(tagDraft); } else if (e.key === 'Backspace' && !tagDraft && (active.tags || []).length) { e.preventDefault(); void saveTags(active.tags.slice(0, -1)); } }}/><datalist id="existing-tags">{tags.filter(({ tag }) => !(active.tags || []).some((t) => t.toLowerCase() === tag.toLowerCase())).map(({ tag }) => <option key={tag} value={tag}/>)}</datalist><span id="tag-help" className="tag-help">Press Enter or comma to add.</span>{tagError && <span className="tag-error" id="tag-error" role="alert">{tagError}</span>}</div>}</div>}
      </div></div>
    {localSaveLabel && <div className="save-status">
      <div className="save-status-labels" role="group" aria-label="Drawing save status">
        <span className={onRetryLocalSave ? 'save-status-error' : undefined}>{localSaveLabel}</span>
        {remoteSyncLabel && <span className={remoteSyncFailed ? 'save-status-error' : undefined}>{remoteSyncLabel}</span>}
      </div>
      <span className="sr-only" role="status">{onRetryLocalSave ? localSaveLabel : remoteSyncLabel}</span>
      {onRetryLocalSave && <button className="save-status-retry" onClick={onRetryLocalSave} disabled={busy} aria-label="Retry saving on this device">Retry save</button>}
    </div>}
    <div className="top-actions">
      {!online && <span className="offline-pill">Offline</span>}
      <button className="top-action desktop-secondary" onClick={onPull} disabled={!online || !active || (storage !== 'ok' && storage !== 'locked') || storageLoading || busy} title={!online ? 'Connect to the internet to pull' : storage === 'browser' ? 'This drawing is stored only in this browser' : storage === 'locked' ? 'Unlock to pull' : storage !== 'ok' ? 'Reconnect storage to pull' : 'Pull latest version'}><ArrowDownToLine size={16} /><span>Pull latest</span></button>
      <button className="top-action desktop-secondary" onClick={onHistory} disabled={!online || !active || (storage !== 'ok' && storage !== 'locked') || storageLoading || busy} title={!online ? 'Connect to the internet to view history' : storage === 'browser' ? 'History is available for remote drawings' : storage === 'locked' ? 'Unlock to view history' : storage !== 'ok' ? 'Reconnect storage to view history' : 'Version history'}><History size={16}/><span>History</span></button>
      <div className="export-control" ref={exportControl}><button ref={exportTrigger} className="top-action" aria-controls="export-menu" onClick={() => setExportOpen(!exportOpen)} disabled={!active || busy} title="Export" aria-label="Export" aria-expanded={exportOpen}><Download size={16} /><span>Export</span></button>{exportOpen && <div id="export-menu" className="export-menu" onKeyDown={e => { if (e.key === 'Escape') setExportOpen(false); }}>{([['json','Download .excalidraw'],['png','Download PNG'],['svg','Download SVG'],['copy','Copy PNG to clipboard']] as const).map(([format,label]) => <button key={format} onClick={() => { setExportOpen(false); onExport(format); }}>{label}</button>)}<label><input type="checkbox" checked={exportDark} onChange={e => onExportDark(e.target.checked)}/> Export with dark background</label></div>}</div>
      {active && <div className="share-control" ref={shareControl}><button ref={shareTrigger} className="top-action" onClick={() => { setShareOpen(open => !open); setShareFallback(''); setShareMessage(''); }} disabled={busy} aria-label="Share" title="Share" aria-expanded={shareOpen} aria-controls="share-menu"><Share2 size={16}/><span>Share</span></button>{shareOpen && <div className="share-menu" id="share-menu" aria-label="Share drawing">
        <button className="share-primary" disabled={shareBusy} onClick={() => void copySnapshot()}>{shareCopied === 'snapshot' ? <Check size={15}/> : <Copy size={15}/>}<span>{shareBusy ? 'Creating link…' : shareCopied === 'snapshot' ? 'Snapshot link copied' : 'Copy read-only link'}</span></button>
        <p>Anyone with the link can view a read-only snapshot. It won't update when you edit this drawing.</p>
        {onStartRoom && <button disabled={shareBusy || !online} onClick={() => { setShareOpen(false); onStartRoom(); }}>Start live room</button>}
        {shareUrl && <button disabled={shareBusy} onClick={() => void copyLink(shareUrl, 'file')}>{shareCopied === 'file' ? <Check size={15}/> : <Copy size={15}/>}<span>{shareCopied === 'file' ? 'File link copied' : 'Copy file link'}</span></button>}
        {shareCopied && <span className="share-status" role="status">Link copied</span>}
        {shareMessage && <p className="share-warning" role="status">{shareMessage}</p>}
        {shareFallback && <><p className="share-warning" role="status">Clipboard unavailable. Select the link and copy it.</p><label className="share-fallback">Copy this link with Ctrl+C / ⌘C<input ref={shareFallbackInput} aria-label="Drawing link — copy with Ctrl+C or ⌘C" readOnly value={shareFallback} onFocus={event => event.currentTarget.select()} onClick={event => event.currentTarget.select()} autoFocus/></label></>}
        <button onClick={() => { setShareOpen(false); onExport('json'); }}><Download size={15}/> Export .excalidraw</button>
      </div>}</div>}
      {vault.enabled && <button className="top-action vault-header" onClick={onVault} title={vault.unlocked ? "Lock drawchi" : "Unlock drawchi"} aria-label={vault.unlocked ? "Lock drawchi" : "Unlock drawchi"}>{vault.unlocked ? <LockKeyholeOpen size={16}/> : <LockKeyhole size={16}/>}<span>{vault.unlocked ? "Unlocked" : "Locked — Unlock"}</span></button>}
      <div className="action-divider" />
      <button className="icon-button settings-button" onClick={onSettings} title="Storage settings" aria-label="Storage settings"><Settings2 size={18} /></button>
      <button className="button button-dark" aria-label={syncAction} onClick={onPush} disabled={!active || busy || (storageLoading && storage !== 'browser') || (!online && storage !== 'missing')} title={storage === 'browser' ? 'Stored only in this browser. Save a copy to GitHub or Google Drive.' : !online && storage !== 'missing' ? 'Connect to the internet to save remotely' : undefined}><ArrowUpFromLine size={16} /><span>{syncAction}</span></button>
      <div className="more-control" ref={moreControl}><button ref={moreTrigger} className="top-action more-trigger" aria-label="More actions" aria-expanded={moreOpen} aria-controls="more-menu" onClick={() => setMoreOpen(open => !open)}><MoreHorizontal size={20}/></button>{moreOpen && <div className="more-menu" id="more-menu">
        <button disabled={!online || !active || (storage !== 'ok' && storage !== 'locked') || storageLoading || busy} onClick={() => { setMoreOpen(false); onPull(); }}><ArrowDownToLine size={16}/>Pull latest</button>
        <button disabled={!online || !active || (storage !== 'ok' && storage !== 'locked') || storageLoading || busy} onClick={() => { setMoreOpen(false); onHistory(); }}><History size={16}/>History</button>
        {vault.enabled && <button onClick={() => { setMoreOpen(false); onVault(); }}>{vault.unlocked ? <LockKeyholeOpen size={16}/> : <LockKeyhole size={16}/>} {vault.unlocked ? 'Lock drawchi' : 'Unlock drawchi'}</button>}
        <button onClick={() => { setMoreOpen(false); onSettings(); }}><Settings2 size={16}/>Storage settings</button>
      </div>}</div>
    </div>
  </header>;
}
