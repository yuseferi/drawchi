import { useEffect, useRef, useState } from 'react';
import { Folder, FolderSearch, Plus, Trash2 } from 'lucide-react';
import { driveRequest, pickGoogle } from '../google';

type FolderItem = { id: string; name: string; capabilities?: { canTrash?: boolean; canAddChildren?: boolean } };
type Folder = { id: string; name: string };
const root: Folder = { id: 'root', name: 'My Drive' };

export default function DriveExplorer({ accountId, onSelect, onCancel, onAuthRequired }: { accountId: string; onSelect: (folder: Folder) => void; onCancel: () => void; onAuthRequired: () => void }) {
  const [path, setPath] = useState<Folder[]>([root]);
  const [items, setItems] = useState<FolderItem[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [name, setName] = useState('');
  const [creating, setCreating] = useState(false);
  const [refresh, setRefresh] = useState(0);
  const sequence = useRef(0);
  const submitting = useRef(false);
  const current = path.at(-1)!;

  useEffect(() => {
    const requestId = ++sequence.current;
    setBusy(true); setError(''); setItems([]);
    const load = async () => {
      let pageToken = '';
      const result: FolderItem[] = [];
      do {
        const params = new URLSearchParams({ pageSize: '100', fields: 'nextPageToken,files(id,name,capabilities(canTrash,canAddChildren))' });
        if (pageToken) params.set('pageToken', pageToken);
        params.set('q', `'${current.id.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}' in parents and mimeType = 'application/vnd.google-apps.folder' and trashed = false`);
        params.set('supportsAllDrives', 'true'); params.set('includeItemsFromAllDrives', 'true'); params.set('orderBy', 'name_natural');
        const data = await driveRequest<{ nextPageToken?: string; files?: FolderItem[] }>(accountId, `files?${params}`);
        result.push(...(data.files || []));
        pageToken = data.nextPageToken || '';
      } while (pageToken);
      if (sequence.current === requestId) setItems(result);
    };
    void load().catch(e => { if (sequence.current === requestId) { if (e.code === 'auth_required') onAuthRequired(); else setError(e.message || String(e)); } }).finally(() => { if (sequence.current === requestId) setBusy(false); });
    return () => { sequence.current++; };
    // onAuthRequired is intentionally omitted: the wizard passes a new closure each render.
  }, [accountId, current?.id, refresh]);

  const action = async (work: () => Promise<void>) => {
    setBusy(true); setError('');
    try { await work(); setRefresh(n => n + 1); }
    catch (e) { const issue = e as { code?: string; message?: string }; if (issue.code === 'auth_required') onAuthRequired(); else setError(issue.message || String(e)); }
    finally { setBusy(false); }
  };
  const createFolder = () => {
    const folderName = name.trim();
    if (submitting.current) return;
    if (!folderName) { setCreating(false); setName(''); return; }
    submitting.current = true;
    void action(async () => {
      await driveRequest(accountId, 'files?supportsAllDrives=true&fields=id,name', { method: 'POST', body: JSON.stringify({ name: folderName, mimeType: 'application/vnd.google-apps.folder', parents: [current.id] }) });
      setName('');
      setCreating(false);
    }).finally(() => { submitting.current = false; });
  };
  const chooseFolder = async () => {
    setBusy(true); setError('');
    try {
      const picked = await pickGoogle('folder', accountId);
      onSelect({ id: picked.id, name: picked.name });
    } catch (e) {
      const issue = e as { code?: string; message?: string };
      if (issue.code === 'auth_required') onAuthRequired();
      else if (issue.code !== 'picker_cancelled') setError(issue.message || String(e));
    } finally { setBusy(false); }
  };
  return <section className="drive-explorer" aria-label="Google Drive folders">
    <div className="drive-location-row">
      <nav className="drive-breadcrumbs" aria-label="Current folder">
        {path.map((folder, i) => <span key={folder.id}><span aria-hidden="true"> / </span><button onClick={() => setPath(path.slice(0, i + 1))}>{folder.name}</button></span>)}
      </nav>
      <button type="button" className="icon-button" aria-label="New folder" title="New folder" disabled={busy || creating} onClick={() => { setError(''); setName(''); setCreating(true); }}><Plus size={18}/></button>
    </div>
    <p className="drive-hint">Only folders drawchi created or you picked are listed. Choose any other folder in Google Drive with the picker.</p>
    <div className="drive-folder-list" aria-live="polite">
      {busy && <p>Loading…</p>}
      {!busy && !items.length && !creating && <p>No folders here yet.</p>}
      {creating && <form className="drive-folder-row drive-new-folder" onSubmit={e => { e.preventDefault(); createFolder(); }}>
        <Folder size={17}/>
        <input aria-label="Folder name" autoFocus maxLength={255} value={name} disabled={busy} onChange={e => setName(e.target.value)} onBlur={createFolder} onKeyDown={e => {
          if (e.key === 'Escape') { e.stopPropagation(); setCreating(false); setName(''); }
        }}/>
      </form>}
      {items.map(item => <div className="drive-folder-row" key={item.id}>
        <button className="drive-folder-open" disabled={busy} onClick={() => setPath([...path, { id: item.id, name: item.name }])}><Folder size={17}/>{item.name}</button>
        {item.capabilities?.canTrash && <button className="icon-button" disabled={busy} aria-label={`Move ${item.name} to trash`} title="Move to trash" onClick={() => {
          if (window.confirm(`Move “${item.name}” and its contents to Google Drive trash?`)) void action(() => driveRequest(accountId, `files/${encodeURIComponent(item.id)}?supportsAllDrives=true&fields=id,trashed`, { method: 'PATCH', body: JSON.stringify({ trashed: true }) }).then(() => {}));
        }}><Trash2 size={16}/></button>}
      </div>)}
    </div>
    {error && <div className="form-feedback error" role="alert">{error}</div>}
    <div className="drive-explorer-actions"><button className="button button-light" disabled={busy} onClick={onCancel}>Cancel</button><button className="button button-light" disabled={busy} onClick={() => void chooseFolder()}><FolderSearch size={16}/> Choose folder in Google Drive…</button><button className="button button-dark" disabled={busy} onClick={() => onSelect(current)}>Select folder</button></div>
  </section>;
}
