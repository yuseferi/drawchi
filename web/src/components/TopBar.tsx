import { ArrowDownToLine, ArrowUpFromLine, Download, Menu, Settings2 } from 'lucide-react';
import type { SessionMeta } from '../types/goexcali';

export function StatusBadge({ status }: { status: SessionMeta['syncStatus'] }) {
  const label = status === 'synced' ? 'Synced' : status === 'modified' ? 'Modified' : 'Local only';
  return <span className={`status status-${status}`}><span />{label}</span>;
}

export default function TopBar({ active, onMenu, onPush, onPull, onExport, onSettings, busy }: {
  active: SessionMeta | null; onMenu: () => void; onPush: () => void; onPull: () => void;
  onExport: () => void; onSettings: () => void; busy: boolean;
}) {
  return <header className="topbar">
    <div className="topbar-title"><button className="icon-button menu-button" onClick={onMenu} aria-label="Toggle sidebar"><Menu size={19} /></button><div className="title-stack"><span className="eyebrow">WORKSPACE / CANVAS</span><div className="title-row"><strong>{active?.title || 'Your workspace'}</strong>{active && <StatusBadge status={active.syncStatus} />}</div></div></div>
    <div className="top-actions">
      <button className="top-action" onClick={onPull} disabled={!active?.githubPath || busy} title={active?.githubPath ? 'Pull latest version' : 'This session is not linked to GitHub'}><ArrowDownToLine size={16} /><span>Pull latest</span></button>
      <button className="top-action" onClick={onExport} disabled={!active || busy}><Download size={16} /><span>Export</span></button>
      <div className="action-divider" />
      <button className="icon-button settings-button" onClick={onSettings} title="GitHub settings" aria-label="GitHub settings"><Settings2 size={18} /></button>
      <button className="button button-dark" onClick={onPush} disabled={!active || busy}><ArrowUpFromLine size={16} /><span>Push to GitHub</span></button>
    </div>
  </header>;
}
