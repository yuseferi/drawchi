import { useEffect, useRef, useState } from 'react';
import { ArrowDownToLine, ChevronLeft, FilePenLine, Heart, LayoutTemplate, LockKeyhole, MoreHorizontal, Pencil, Pin, PinOff, Plus, RefreshCw, Tag, Trash2 } from 'lucide-react';
import type { DrawchiAPI, Location, RemoteEntry, SessionMeta } from '../types/drawchi';
import { DRIVE_LIBRARY_LIMIT } from '../limits';
import { StatusBadge } from './TopBar';
import BrandGlyph from './BrandGlyph';

function timeAgo(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  const mins = Math.max(0, Math.floor((Date.now() - date.getTime()) / 60000));
  if (mins < 1) return 'Just now';
  if (mins < 60) return `${mins}m ago`;
  if (mins < 1440) return `${Math.floor(mins / 60)}h ago`;
  if (mins < 10080) return `${Math.floor(mins / 1440)}d ago`;
  return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
}

export interface LibraryGroup { key: string; location: Location; label: string; entries: RemoteEntry[]; status: 'loading' | 'ready' | 'auth' | 'locked' | 'missing' | 'error'; error?: string }
export default function Sidebar({ api, thumbnails, backupReminder, onBackup, sessions, pinnedIds, onTogglePin, tags, filter, onFilter, onEditTags, activeId, groups, collapsed, busy, onToggle, onNew, onTemplates, onSelect, onRename, onDelete, onImport, onImportDrive, onRefresh, onReconnect, onRetryGroup, onPrepareGoogle, onSettings, backgroundError }: {
  api: DrawchiAPI; thumbnails: Record<string, string>; backupReminder: boolean; onBackup: () => void;
  sessions: SessionMeta[]; pinnedIds: ReadonlySet<string>; onTogglePin: (id: string) => void; activeId?: string; groups: LibraryGroup[]; collapsed: boolean; busy: boolean;
  tags: { tag: string; count: number }[]; filter: string[]; onFilter: (tags: string[]) => void; onEditTags: (id: string) => void;
  onToggle: () => void; onNew: () => void; onTemplates: () => void; onSelect: (id: string) => void; onRename: (id: string, title: string) => void; onDelete: (id: string) => void;
  onImport: (entry: RemoteEntry) => void; onImportDrive: (location: Location) => void; onRefresh: () => void; onReconnect: (group: LibraryGroup) => void; onRetryGroup: (group: LibraryGroup) => void; onPrepareGoogle: () => void; onSettings: () => void; backgroundError: string;
}) {
  const [editing, setEditing] = useState<string | null>(null);
  const [draft, setDraft] = useState('');
  const [menu, setMenu] = useState<string | null>(null);
  const [search, setSearch] = useState('');
  const [matches, setMatches] = useState<string[]>([]);
  useEffect(() => { let live = true; if (!search.trim()) { setMatches([]); return; } const timeout = setTimeout(() => { void api.searchSessions(search.trim()).then(result => { if (live) setMatches(result.ok ? (result.data || []).map(hit => hit.sessionId) : []); }).catch(() => { if (live) setMatches([]); }); }, 180); return () => { live = false; clearTimeout(timeout); }; }, [api, search, sessions]);
  const visible = sessions.filter((session) => (!search.trim() || matches.includes(session.id)) && filter.every((tag) => (session.tags || []).some((t) => t.toLowerCase() === tag.toLowerCase())));
  const pinnedVisible = visible.filter((session) => pinnedIds.has(session.id));
  const otherVisible = visible.filter((session) => !pinnedIds.has(session.id));
  const actionRefs = useRef(new Map<string, HTMLButtonElement>());
  const [focusAfter, setFocusAfter] = useState<string | null>(null);
  // Moving a row remounts it, so restore focus after the updated list has rendered.
  useEffect(() => { if (focusAfter) { actionRefs.current.get(focusAfter)?.focus(); setFocusAfter(null); } }, [focusAfter]);
  const commitRename = () => { if (editing && draft.trim()) onRename(editing, draft.trim()); setEditing(null); };
  const renderRow = (session: SessionMeta) => <div key={session.id} className={`session-item ${session.id === activeId ? 'is-active' : ''}`}>
          <div className="session-main" role="button" tabIndex={busy ? -1 : 0} onClick={() => { if (!busy) onSelect(session.id); }} onKeyDown={(e) => { if (!busy && e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); onSelect(session.id); } }} aria-current={session.id === activeId ? 'page' : undefined}><span className="session-icon">{thumbnails[session.id] ? <img className="session-thumbnail" src={`data:image/svg+xml;charset=utf-8,${encodeURIComponent(thumbnails[session.id])}`} alt=""/> : <FilePenLine size={16}/>}</span><span className="session-copy">{editing === session.id ? <input aria-label="Session title" autoFocus value={draft} onChange={(e) => setDraft(e.target.value)} onClick={(e) => e.stopPropagation()} onBlur={commitRename} onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); commitRename(); } if (e.key === 'Escape') setEditing(null); }} /> : <strong>{session.title}</strong>}<span className="session-meta">{timeAgo(session.updatedAt)} <span className="meta-dot">·</span> <StatusBadge status={session.syncStatus}/></span>{(session.tags || []).length > 0 && <span className="session-tags">{session.tags.slice(0, 2).map((tag) => <span key={tag} title={tag}>{tag}</span>)}{session.tags.length > 2 && <span>+{session.tags.length - 2}</span>}</span>}</span></div>
          <button ref={(el) => { if (el) actionRefs.current.set(session.id, el); else actionRefs.current.delete(session.id); }} className="session-more icon-button" aria-label={`Actions for ${session.title}`} aria-expanded={menu === session.id} onClick={() => setMenu(menu === session.id ? null : session.id)}><MoreHorizontal size={17}/></button>
          {menu === session.id && <div className="item-menu" onKeyDown={(e) => { if (e.key === 'Escape') setMenu(null); }}><button onClick={() => { setDraft(session.title); setEditing(session.id); setMenu(null); }}><Pencil size={14}/> Rename</button><button disabled={busy} onClick={() => { setMenu(null); setFocusAfter(session.id); onTogglePin(session.id); }}>{pinnedIds.has(session.id) ? <PinOff size={14}/> : <Pin size={14}/>} {pinnedIds.has(session.id) ? 'Unpin drawing' : 'Pin drawing'}</button><button onClick={() => { setMenu(null); onEditTags(session.id); }}><Tag size={14}/> Edit tags</button><button className="danger" onClick={() => { setMenu(null); if (window.confirm(`Delete “${session.title}”? This cannot be undone.`)) onDelete(session.id); }}><Trash2 size={14}/> Delete</button></div>}
        </div>;
  if (collapsed) return null;
  return <aside className="sidebar">
    <div className="brand-row"><div className="brand"><span className="brand-mark"><BrandGlyph size={36}/></span><div><strong>drawchi<span className="brand-dot">.</span></strong><small>EVERY DIAGRAM, VERSIONED</small></div></div><button className="icon-button collapse-button" onClick={onToggle} aria-label="Collapse sidebar"><ChevronLeft size={18}/></button></div>
      <div className="sidebar-content">
      {backgroundError && <div className="sidebar-background-error" role="status">{backgroundError}</div>}
      <button className="new-button" onClick={onNew} disabled={busy}><Plus size={17}/><span>New session</span><span className="new-shortcut">+</span></button>
      <button className="templates-button" onClick={onTemplates} disabled={busy}><LayoutTemplate size={15}/><span>Drawing templates</span></button>
      <div className="filter-area"><label className="search-label" htmlFor="session-search">Search drawings</label><input id="session-search" className="session-search" type="search" placeholder="Search title, tags or content" value={search} onChange={(e) => setSearch(e.target.value)}/>{(tags.length > 0 || filter.length > 0) && <div className="filter-chips" aria-label="Filter sessions by tag"><button className={`filter-chip ${filter.length === 0 ? 'selected' : ''}`} aria-pressed={filter.length === 0} onClick={() => onFilter([])}>All <span>{sessions.length}</span></button>{tags.map(({ tag, count }) => { const selected = filter.some((t) => t.toLowerCase() === tag.toLowerCase()); return <button key={tag} className={`filter-chip ${selected ? 'selected' : ''}`} aria-pressed={selected} onClick={() => onFilter(selected ? filter.filter((t) => t.toLowerCase() !== tag.toLowerCase()) : [...filter, tag])}>{tag} <span>{count}</span></button>; })}{filter.filter((tag) => !tags.some((t) => t.tag.toLowerCase() === tag.toLowerCase())).map((tag) => <button key={tag} className="filter-chip selected" aria-pressed="true" onClick={() => onFilter(filter.filter((t) => t !== tag))}>{tag} <span>0</span></button>)}</div>}</div>
      <div className="section-heading"><span>YOUR SESSIONS</span><span className="section-count">{sessions.length.toString().padStart(2, '0')}</span></div>
      <div className="sessions-list">
        {sessions.length === 0 && <p className="sidebar-empty">No sessions yet. Start with a blank canvas.</p>}
        {sessions.length > 0 && visible.length === 0 && <p className="sidebar-empty">No sessions match your search or tags. <button className="clear-filters" onClick={() => { setSearch(''); onFilter([]); }}>Clear filters</button></p>}
        {pinnedVisible.length > 0 && <section aria-labelledby="pinned-drawings-heading"><div className="section-heading"><span id="pinned-drawings-heading" role="heading" aria-level={3}>Pinned drawings</span><span className="section-count">{pinnedVisible.length.toString().padStart(2, '0')}</span></div>{pinnedVisible.map(renderRow)}</section>}
        {pinnedVisible.length > 0 && otherVisible.length > 0 && <div className="section-heading"><span role="heading" aria-level={3}>Other sessions</span></div>}
        {otherVisible.map(renderRow)}
      </div>
      <div className="section-heading repo-heading"><span>LIBRARY</span><button className="icon-button tiny-button" onClick={onRefresh} disabled={!groups.length || busy} title="Refresh library" aria-label="Refresh library"><RefreshCw size={14}/></button></div>
      {groups.length ? groups.map(group => <details className="library-group" key={group.key} open><summary title={group.label}>{group.label}</summary><div className="remote-list" aria-live="polite">{group.status === 'loading' ? <p className="sidebar-empty remote-empty">Loading drawings…</p> : group.status === 'locked' ? <div className="library-status"><span>Locked</span><button className="text-button" onClick={() => onReconnect(group)}>Unlock</button></div> : group.status === 'missing' ? <div className="library-status"><span>Account not connected</span><button className="text-button" disabled={busy} onClick={() => onReconnect(group)}>Fix</button></div> : group.status === 'auth' ? <div className="library-status"><span>Reconnect to see drawings</span><button className="text-button" disabled={busy} onPointerEnter={group.location.provider === 'gdrive' ? onPrepareGoogle : undefined} onFocus={group.location.provider === 'gdrive' ? onPrepareGoogle : undefined} onClick={() => onReconnect(group)}>{group.location.provider === 'gdrive' ? 'Continue with Google' : 'Reconnect'}</button>{group.error && <small>{group.error}</small>}</div> : group.status === 'error' ? <div className="library-status"><span>Couldn't load drawings</span><button className="text-button" disabled={busy} onClick={() => onRetryGroup(group)}>Retry</button>{group.error && <small>{group.error}</small>}</div> : <>{group.entries.map(file => <button className="remote-item" key={file.location.fileId || file.location.path} onClick={() => onImport(file)} disabled={busy}>{file.location.encrypted || file.name.endsWith('.enc') ? <LockKeyhole size={15}/> : <FilePenLine size={15}/>}<span>{file.name}</span><small>{file.linkedSessionId ? 'Open' : 'Import'}</small><ArrowDownToLine size={14}/></button>)}{group.location.provider === 'gdrive' && group.entries.length === DRIVE_LIBRARY_LIMIT && <p className="sidebar-empty remote-empty">Showing the first {DRIVE_LIBRARY_LIMIT} drawings.</p>}{group.entries.length === 0 && <p className="sidebar-empty remote-empty">No drawings found.</p>}{group.location.provider === 'gdrive' && <button className="text-button library-import" onClick={() => onImportDrive(group.location)}>Import from Drive…</button>}</>}</div></details>) : <div className="connect-card"><strong>Your library awaits</strong><p>Connect a location to see your remote drawings here.</p><button onClick={onSettings}>Storage settings <span>↗</span></button></div>}
    </div>
    {backupReminder && <div className="backup-reminder">Your browser-only drawings deserve a backup. <button className="text-button" onClick={onBackup}>Back up</button></div>}<div className="sidebar-footer"><span className="footer-orb"/><nav className="sidebar-page-links" aria-label="Information"><a href={`${import.meta.env.BASE_URL}about.html`}>About</a><span aria-hidden="true"> · </span><a href={`${import.meta.env.BASE_URL}privacy.html`}>Privacy</a><span aria-hidden="true"> · </span><a href={`${import.meta.env.BASE_URL}terms.html`}>Terms</a><span aria-hidden="true"> · </span><a className="sidebar-sponsor" href="https://github.com/sponsors/yuseferi" target="_blank" rel="noreferrer">Sponsor <Heart size={12} aria-hidden="true"/></a></nav><span className="footer-spark"><BrandGlyph size={18}/></span></div>
  </aside>;
}
