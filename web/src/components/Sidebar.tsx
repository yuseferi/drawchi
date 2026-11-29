import { useState } from 'react';
import { ArrowDownToLine, ChevronLeft, FilePenLine, GitBranch, MoreHorizontal, Pencil, Plus, RefreshCw, Trash2 } from 'lucide-react';
import type { RemoteFile, SessionMeta } from '../types/goexcali';
import { StatusBadge } from './TopBar';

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

export default function Sidebar({ sessions, activeId, remote, configured, repoLabel, collapsed, busy, onToggle, onNew, onSelect, onRename, onDelete, onPull, onRefresh, onSettings }: {
  sessions: SessionMeta[]; activeId?: string; remote: RemoteFile[]; configured: boolean; repoLabel: string; collapsed: boolean; busy: boolean;
  onToggle: () => void; onNew: () => void; onSelect: (id: string) => void; onRename: (id: string, title: string) => void; onDelete: (id: string) => void;
  onPull: (path: string) => void; onRefresh: () => void; onSettings: () => void;
}) {
  const [editing, setEditing] = useState<string | null>(null);
  const [draft, setDraft] = useState('');
  const [menu, setMenu] = useState<string | null>(null);
  const commitRename = () => { if (editing && draft.trim()) onRename(editing, draft.trim()); setEditing(null); };
  if (collapsed) return null;
  return <aside className="sidebar">
    <div className="brand-row"><div className="brand"><span className="brand-mark"><span>✳</span></span><div><strong>goexcali<span className="brand-dot">.</span></strong><small>YOUR SPACE TO THINK</small></div></div><button className="icon-button collapse-button" onClick={onToggle} aria-label="Collapse sidebar"><ChevronLeft size={18}/></button></div>
    <div className="sidebar-content">
      <button className="new-button" onClick={onNew} disabled={busy}><Plus size={17}/><span>New session</span><span className="new-shortcut">+</span></button>
      <div className="section-heading"><span>YOUR SESSIONS</span><span className="section-count">{sessions.length.toString().padStart(2, '0')}</span></div>
      <div className="sessions-list">
        {sessions.length === 0 && <p className="sidebar-empty">No sessions yet. Start with a blank canvas.</p>}
        {sessions.map((session) => <div key={session.id} className={`session-item ${session.id === activeId ? 'is-active' : ''}`}>
          <div className="session-main" role="button" tabIndex={busy ? -1 : 0} onClick={() => { if (!busy) onSelect(session.id); }} onKeyDown={(e) => { if (!busy && e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); onSelect(session.id); } }} aria-current={session.id === activeId ? 'page' : undefined}><span className="session-icon"><FilePenLine size={16}/></span><span className="session-copy">{editing === session.id ? <input autoFocus value={draft} onChange={(e) => setDraft(e.target.value)} onClick={(e) => e.stopPropagation()} onBlur={commitRename} onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); commitRename(); } if (e.key === 'Escape') setEditing(null); }} /> : <strong>{session.title}</strong>}<span className="session-meta">{timeAgo(session.updatedAt)} <span className="meta-dot">·</span> <StatusBadge status={session.syncStatus}/></span></span></div>
          <button className="session-more icon-button" aria-label={`Actions for ${session.title}`} onClick={() => setMenu(menu === session.id ? null : session.id)}><MoreHorizontal size={17}/></button>
          {menu === session.id && <div className="item-menu"><button onClick={() => { setDraft(session.title); setEditing(session.id); setMenu(null); }}><Pencil size={14}/> Rename</button><button className="danger" onClick={() => { setMenu(null); if (window.confirm(`Delete “${session.title}”? This cannot be undone.`)) onDelete(session.id); }}><Trash2 size={14}/> Delete</button></div>}
        </div>)}
      </div>
      <div className="section-heading repo-heading"><span>GITHUB REPOSITORY</span><button className="icon-button tiny-button" onClick={onRefresh} disabled={!configured || busy} title="Refresh remote files" aria-label="Refresh remote files"><RefreshCw size={14}/></button></div>
      {configured ? <><div className="repo-label"><GitBranch size={15}/><span>{repoLabel}</span></div><div className="remote-list">{remote.length ? remote.map((file) => <button className="remote-item" key={file.path} onClick={() => onPull(file.path)} disabled={busy} title={`Pull ${file.path}`}><FilePenLine size={15}/><span>{file.name}</span><ArrowDownToLine size={14}/></button>) : <p className="sidebar-empty remote-empty">No remote drawings found.</p>}</div></> : <div className="connect-card"><div className="connect-icon"><GitBranch size={17}/></div><strong>Keep ideas in sync</strong><p>Connect a repository to save and share your drawings.</p><button onClick={onSettings}>Connect GitHub <span>↗</span></button></div>}
    </div>
    <div className="sidebar-footer"><span className="footer-orb"/><span>Made for visual thinking</span><span className="footer-spark">✳</span></div>
  </aside>;
}
