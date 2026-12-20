import { useEffect, useRef, useState } from 'react';
import { File, Folder, Plus, Trash2 } from 'lucide-react';
import { driveRequest } from '../google';

const folderMime = 'application/vnd.google-apps.folder';
type DriveItem = { mimeType?: string; id: string; name: string; capabilities?: { canTrash?: boolean; canAddChildren?: boolean } };
type Entry = { id: string; name: string };
type Props = {
  accountId: string;
  onCancel: () => void;
  onAuthRequired: () => void;
} & (
  | { onSelect: (folder: Entry) => void; onFile?: never }
  | { onFile: (file: Entry) => void; onSelect?: never }
);
const root: Entry = { id: 'root', name: 'My Drive' };

export default function DriveExplorer({ accountId, onSelect, onFile, onCancel, onAuthRequired }: Props) {
  const importing = !!onFile;
  const [tab, setTab] = useState<'my' | 'shared'>('my');
  const [path, setPath] = useState<Entry[]>([root]);
  const [items, setItems] = useState<DriveItem[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [name, setName] = useState('');
  const [creating, setCreating] = useState(false);
  const [refresh, setRefresh] = useState(0);
  const sequence = useRef(0);
  const submitting = useRef(false);
  const current = path.at(-1)!;
  const listingDrives = tab === 'shared' && path.length === 0;

  useEffect(() => {
    const requestId = ++sequence.current;
    setBusy(true); setError(''); setItems([]);
    const load = async () => {
      let pageToken = '';
      const result: DriveItem[] = [];
      do {
        const params = new URLSearchParams({ pageSize: '100', fields: listingDrives ? 'nextPageToken,drives(id,name)' : 'nextPageToken,files(id,name,mimeType,capabilities(canTrash,canAddChildren))' });
        if (pageToken) params.set('pageToken', pageToken);
        if (!listingDrives) {
          params.set('q', `'${current.id.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}' in parents and trashed = false${importing ? '' : " and mimeType = 'application/vnd.google-apps.folder'"}`);
          params.set('supportsAllDrives', 'true'); params.set('includeItemsFromAllDrives', 'true'); params.set('orderBy', 'name_natural');
        }
        const data = await driveRequest<{ nextPageToken?: string; drives?: DriveItem[]; files?: DriveItem[] }>(accountId, `${listingDrives ? 'drives' : 'files'}?${params}`);
        if (sequence.current !== requestId) return;
        result.push(...(listingDrives ? data.drives || [] : data.files || []));
        pageToken = data.nextPageToken || '';
      } while (pageToken);
      if (sequence.current === requestId) setItems(importing && !listingDrives
          ? result.filter(item => item.mimeType === folderMime || /\.excalidraw(?:\.enc)?$/i.test(item.name))
          : result);
    };
    void load().catch(e => { if (sequence.current === requestId) { if (e.code === 'auth_required') onAuthRequired(); else setError(e.message || String(e)); } }).finally(() => { if (sequence.current === requestId) setBusy(false); });
    return () => { sequence.current++; };
  }, [accountId, tab, current?.id, listingDrives, importing, refresh]);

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
  return <section className="drive-explorer" aria-label="Google Drive folders">
    <div className="drive-tabs" role="tablist" aria-label="Drive location">
      <button role="tab" aria-selected={tab === 'my'} onClick={() => { setTab('my'); setPath([root]); }}>My Drive</button>
      <button role="tab" aria-selected={tab === 'shared'} onClick={() => { setTab('shared'); setPath([]); }}>Shared drives</button>
    </div>
    <div className="drive-location-row">
      <nav className="drive-breadcrumbs" aria-label="Current folder">
        {tab === 'shared' && <button onClick={() => setPath([])}>Shared drives</button>}
        {path.map((folder, i) => <span key={folder.id}><span aria-hidden="true"> / </span><button onClick={() => setPath(path.slice(0, i + 1))}>{folder.name}</button></span>)}
      </nav>
      {!importing && !listingDrives && <button type="button" className="icon-button" aria-label="New folder" title="New folder" disabled={busy || creating} onClick={() => { setError(''); setName(''); setCreating(true); }}><Plus size={18}/></button>}
    </div>
    <div className="drive-folder-list" aria-live="polite">
      {busy && <p>Loading…</p>}
      {!busy && !items.length && !creating && !error && <p>{listingDrives ? 'No shared drives found.' : importing ? 'No folders or drawings found.' : 'No folders found.'}</p>}
      {creating && <form className="drive-folder-row drive-new-folder" onSubmit={e => { e.preventDefault(); createFolder(); }}>
        <Folder size={17}/>
        <input aria-label="Folder name" autoFocus maxLength={255} value={name} disabled={busy} onChange={e => setName(e.target.value)} onBlur={createFolder} onKeyDown={e => {
          if (e.key === 'Escape') { e.stopPropagation(); setCreating(false); setName(''); }
        }}/>
      </form>}
      {items.map(item => <div className="drive-folder-row" key={item.id}>
        {onFile && !listingDrives && item.mimeType !== folderMime
          ? <button className="drive-folder-open" disabled={busy} onClick={() => onFile(item)}><File size={17}/>{item.name}</button>
          : <button className="drive-folder-open" disabled={busy} onClick={() => setPath([...path, { id: item.id, name: item.name }])}><Folder size={17}/>{item.name}</button>}
        {!importing && !listingDrives && item.capabilities?.canTrash && <button className="icon-button" disabled={busy} aria-label={`Move ${item.name} to trash`} title="Move to trash" onClick={() => {
          if (window.confirm(`Move “${item.name}” and its contents to Google Drive trash?`)) void action(() => driveRequest(accountId, `files/${encodeURIComponent(item.id)}?supportsAllDrives=true&fields=id,trashed`, { method: 'PATCH', body: JSON.stringify({ trashed: true }) }).then(() => {}));
        }}><Trash2 size={16}/></button>}
      </div>)}
    </div>
    {error && <div className="form-feedback error" role="alert">{error}</div>}
    <div className="drive-explorer-actions"><button className="button button-light" disabled={busy && !importing} onClick={onCancel}>Cancel</button>{onSelect && <button className="button button-dark" disabled={busy || listingDrives} onClick={() => onSelect(current)}>Select folder</button>}</div>
  </section>;
}
