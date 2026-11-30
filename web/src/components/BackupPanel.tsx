import { useEffect, useState } from 'react';
import { strFromU8, strToU8, unzipSync, zipSync } from 'fflate';
import type { DrawvaultAPI, ImportSummary } from '../types/drawvault';

export const LAST_BACKUP = 'goexcali_last_backup';
export default function BackupPanel({ api, onRestored, onBackedUp, beforeTransfer }: { api: DrawvaultAPI; onRestored: () => Promise<void>; onBackedUp: () => void; beforeTransfer: () => Promise<boolean> }) {
  const [protectedStorage, setProtectedStorage] = useState<boolean | null>(null);
  const [usage, setUsage] = useState('');
  const [includeAccounts, setIncludeAccounts] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [mode, setMode] = useState<'merge' | 'replace'>('merge');
  const [summary, setSummary] = useState<ImportSummary | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  useEffect(() => { void navigator.storage?.persisted?.().then(setProtectedStorage).catch(() => {}); void navigator.storage?.estimate?.().then(value => { if (value.usage != null) setUsage(`${(value.usage / 1024 / 1024).toFixed(1)} MB used${value.quota ? ` of ${(value.quota / 1024 / 1024).toFixed(0)} MB available` : ''}`); }).catch(() => {}); }, []);
  const run = async (work: () => Promise<void>) => { setBusy(true); setError(''); try { await work(); } catch (e) { setError(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); } };
  const backup = () => void run(async () => {
    if (!(await beforeTransfer())) throw new Error('Could not save current changes before backing up.');
    const result = await api.exportBackup(includeAccounts); if (!result.ok || !result.data) throw new Error(result.error || 'Could not create backup.');
    const backup = result.data;
    const files: Record<string, Uint8Array> = { 'backup.json': strToU8(JSON.stringify(backup, null, 2)), 'README.txt': strToU8('Restore backup.json or this ZIP from drawvault Storage settings. The drawings folder contains individual Excalidraw files.\nKeep this backup private, especially if accounts were included.\n') };
    const used = new Set<string>();
    backup.sessions.forEach(({ meta, sceneJSON }) => { const base = meta.title.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'drawing'; let name = base; let i = 2; while (used.has(name)) name = `${base}-${i++}`; used.add(name); files[`drawings/${name}.excalidraw`] = strToU8(sceneJSON); });
    const bytes = zipSync(files); const url = URL.createObjectURL(new Blob([bytes as BlobPart], { type: 'application/zip' })); const link = document.createElement('a'); link.href = url; link.download = `drawvault-backup-${new Date().toISOString().slice(0, 10)}.zip`; link.click(); setTimeout(() => URL.revokeObjectURL(url), 1000); localStorage.setItem(LAST_BACKUP, new Date().toISOString()); onBackedUp();
  });
  const restore = () => { if (!file || (mode === 'replace' && !window.confirm('Replace all local drawings with this backup? This cannot be undone.'))) return; void run(async () => { if (!(await beforeTransfer())) throw new Error('Could not save current changes before restoring.'); const bytes = new Uint8Array(await file.arrayBuffer()); const json = file.name.toLowerCase().endsWith('.zip') ? (() => { const entry = unzipSync(bytes)['backup.json']; if (!entry) throw new Error('This ZIP does not contain backup.json.'); return strFromU8(entry); })() : strFromU8(bytes); const result = await api.importBackup(json, mode); if (!result.ok || !result.data) throw new Error(result.error || 'Could not restore backup.'); setSummary(result.data); await onRestored(); }); };
  return <section className="backup-panel"><h3 className="settings-label">DATA SAFETY</h3><p>{protectedStorage === true ? 'Protected from automatic cleanup' : protectedStorage === false ? 'Browser may clear data when space is low' : 'Storage protection status unavailable'}{usage && <> · {usage}</>}</p><label className="backup-check"><input type="checkbox" checked={includeAccounts} onChange={e => setIncludeAccounts(e.target.checked)}/> Include accounts in backup</label><small>GitHub tokens are included in plain text when accounts are selected. Keep the backup private.</small><button className="button button-light" disabled={busy} onClick={backup}>Back up everything</button><div className="restore-controls"><label>Restore from backup…<input type="file" accept=".zip,.json,application/zip,application/json" onChange={e => { setFile(e.target.files?.[0] || null); setSummary(null); }}/></label><label>Restore mode <select value={mode} onChange={e => setMode(e.target.value as 'merge' | 'replace')}><option value="merge">Merge</option><option value="replace">Replace</option></select></label><button className="button button-light" disabled={!file || busy} onClick={restore}>Restore backup</button></div>{summary && <p role="status">Restore complete: {summary.added} added, {summary.updated} updated, {summary.skipped} skipped, {summary.accounts} accounts restored.</p>}{error && <p className="form-feedback error" role="alert">{error}</p>}</section>;
}
