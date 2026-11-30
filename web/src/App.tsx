import { useCallback, useEffect, useRef, useState } from 'react';
import { Excalidraw, serializeAsJSON } from '@excalidraw/excalidraw';
import { AlertCircle, ArrowUpRight, LoaderCircle, Plus, X } from 'lucide-react';
import Sidebar, { type LibraryGroup } from './components/Sidebar';
import TopBar from './components/TopBar';
import StorageWizard from './components/StorageWizard';
import StorageSettings from './components/StorageSettings';
import BrandGlyph from './components/BrandGlyph';
import { connectGoogle, forgetGoogle, pickGoogle, prepareGoogle } from './google';
import { useGoWasm } from './hooks/useGoWasm';
import type { Account, ConflictInfo, Location, RemoteEntry, Result, Session, SessionMeta, Settings } from './types/drawvault';

// legacy prefix kept for data compatibility
const ACTIVE_KEY = 'goexcali_active_session';
const FILTER_KEY = 'goexcali_tag_filter';
function dataOrThrow<T>(result: Result<T>): T | null {
  if (!result.ok) throw new Error(result.error || 'Something went wrong.');
  return result.data;
}
function message(error: unknown) { return error instanceof Error ? error.message : String(error); }

export default function App() {
  const { api, error: wasmError } = useGoWasm();
  const [sessions, setSessions] = useState<SessionMeta[]>([]);
  const [tags, setTags] = useState<{ tag: string; count: number }[]>([]);
  const [filter, setFilter] = useState<string[]>(() => { try { const value = JSON.parse(localStorage.getItem(FILTER_KEY) || '[]'); return Array.isArray(value) ? value.filter((v): v is string => typeof v === 'string') : []; } catch { return []; } });
  const [tagFocus, setTagFocus] = useState(0);
  const [active, setActive] = useState<Session | null>(null);
  const [sceneKey, setSceneKey] = useState(0);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [accountsLoaded, setAccountsLoaded] = useState(false);
  const [accountsAvailable, setAccountsAvailable] = useState(false);
  const [settings, setSettings] = useState<Settings>({ defaultLocation: null });
  const [groups, setGroups] = useState<LibraryGroup[]>([]);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [modal, setModal] = useState<'settings' | 'wizard' | 'default' | null>(null);
  const [settingsAccountId, setSettingsAccountId] = useState<string | null>(null);
  const [conflict, setConflict] = useState<{ id: string; info: ConflictInfo } | null>(null);
  const [retry, setRetry] = useState<{ accountId: string; work: () => Promise<void>; attempted: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<{ text: string; error: boolean } | null>(null);
  const [backgroundError, setBackgroundError] = useState('');
  const pending = useRef<{ id: string; json: string } | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const saveChain = useRef<Promise<void>>(Promise.resolve());
  const initialized = useRef(false);
  const libraryGeneration = useRef(0);

  const showError = useCallback((error: unknown) => setNotice({ text: message(error), error: true }), []);
  const refreshSessions = useCallback(async () => {
    if (!api) return;
    const list = dataOrThrow(await api.listSessions()) || [];
    setSessions(list);
    if (api.listTags) setTags(dataOrThrow(await api.listTags()) || []);
    setActive((current) => { const meta = list.find((item) => item.id === current?.id); return current && meta ? { ...current, ...meta } : current; });
  }, [api]);
  const refreshAccounts = useCallback(async () => { if (api) { try { setAccounts(dataOrThrow(await api.listAccounts()) || []); setAccountsAvailable(true); } catch (e) { setAccountsAvailable(false); throw e; } finally { setAccountsLoaded(true); } } }, [api]);
  const remoteResult = useCallback(<T,>(result: Result<T>, accountId: string): T | null => {
    if (!result.ok && result.code === 'auth_required' && accounts.find(a => a.id === accountId)?.provider === 'gdrive') throw Object.assign(new Error(result.error || 'Reconnect Google Drive.'), { accountId, code: result.code });
    return dataOrThrow(result);
  }, [accounts]);
  const libraryFolders = useCallback(() => {
    const unique = new Map<string, Location>();
    const add = (location: Location, isDefault: boolean) => {
      if (location.provider === 'browser') return;
      const folder = location.provider === 'github' ? { ...location, path: isDefault ? location.path : location.path.split('/').slice(0, -1).join('/') } : location;
      const key = location.provider === 'github' ? JSON.stringify([location.provider, location.accountId, location.owner, location.repo, location.branch, folder.path]) : JSON.stringify([location.provider, location.accountId, location.folderId]);
      unique.set(key, folder);
    };
    sessions.forEach(s => add(s.location, false)); if (settings.defaultLocation) add(settings.defaultLocation, true);
    return [...unique].map(([key, location]) => ({ key, location, label: location.provider === 'github' ? `GitHub · ${location.owner}/${location.repo} / ${location.path || 'root'}` : `Drive · ${location.folderName || 'My Drive'}`, entries: [] as RemoteEntry[], status: 'loading' as const }));
  }, [sessions, settings]);
  const loadLibraryGroup = useCallback(async (group: LibraryGroup, account: Account | undefined, generation: number) => {
    if (!api) return;
    const update = (patch: Partial<LibraryGroup>) => { if (libraryGeneration.current === generation) setGroups(previous => previous.map(item => item.key === group.key ? { ...item, ...patch } : item)); };
    if (!accountsAvailable) { update({ status: 'error', entries: [], error: '' }); return; }
    if (!account || account.status !== 'ok') { update({ status: 'auth', entries: [], error: '' }); return; }
    update({ status: 'loading', error: '' });
    try {
      const result = await api.listRemote(JSON.stringify(group.location));
      if (!result.ok) { update({ status: result.code === 'auth_required' ? 'auth' : 'error', entries: [], error: '' }); return; }
      update({ status: 'ready', entries: result.data || [], error: '' });
    } catch { update({ status: 'error', entries: [], error: '' }); }
  }, [api, accountsAvailable]);
  const refreshRemote = useCallback(() => {
    if (!api || !accountsLoaded) return;
    const generation = ++libraryGeneration.current;
    const folders = libraryFolders();
    setGroups(folders);
    folders.forEach(folder => { void loadLibraryGroup(folder, accounts.find(a => a.id === folder.location.accountId), generation); });
  }, [api, accountsLoaded, libraryFolders, accounts, loadLibraryGroup]);
  const retryLibraryGroup = async (group: LibraryGroup) => {
    let account = accounts.find(a => a.id === group.location.accountId);
    if (!accountsAvailable) {
      try { const list = dataOrThrow(await api!.listAccounts()) || []; setAccounts(list); setAccountsAvailable(true); account = list.find(a => a.id === group.location.accountId); }
      catch { setGroups(previous => previous.map(item => item.key === group.key ? { ...item, status: 'error', error: '' } : item)); return; }
      return; // Updating the account list refreshes all groups with the newly loaded statuses.
    }
    await loadLibraryGroup(group, account, libraryGeneration.current);
  };

  useEffect(() => {
    if (!api || initialized.current) return;
    initialized.current = true;
    void (async () => {
      try {
        const list = dataOrThrow(await api.listSessions()) || [];
        setSessions(list);
        if (api.listTags) { try { setTags(dataOrThrow(await api.listTags()) || []); } catch { setBackgroundError("Couldn't load your tags. Reload this page to try again."); } }
        const remembered = localStorage.getItem(ACTIVE_KEY);
        const id = list.find((s) => s.id === remembered)?.id || list[0]?.id;
        if (id) { const session = dataOrThrow(await api.loadSession(id)); if (session) { setActive(session); localStorage.setItem(ACTIVE_KEY, id); } }
      } catch { setBackgroundError("Couldn't load your sessions. Reload this page to try again."); }
      try {
        await refreshAccounts();
        setSettings(dataOrThrow(await api.getSettings()) || { defaultLocation: null });
      } catch { setBackgroundError("Couldn't load storage settings. Reload this page to try again."); }
    })();
  }, [api, refreshAccounts]);

  const flush = useCallback(async (explicit = false) => {
    if (timer.current) { clearTimeout(timer.current); timer.current = null; }
    const item = pending.current;
    pending.current = null;
    if (item && api) {
      const previous = saveChain.current;
      const next = previous.catch(() => {}).then(async () => {
        const meta = dataOrThrow(await api.saveSession(item.id, item.json));
        if (meta) {
          setSessions((list) => list.map((s) => s.id === meta.id ? meta : s));
          setActive((current) => current?.id === meta.id ? { ...current, ...meta, sceneJSON: item.json } : current);
          setBackgroundError(current => current.startsWith("Couldn't save changes") ? '' : current);
        }
      });
      saveChain.current = next;
    }
    const saving = saveChain.current;
    try { await saving; return true; } catch (e) {
      if (item && !pending.current) pending.current = item;
      if (saveChain.current === saving) saveChain.current = Promise.resolve();
      if (explicit) showError(e); else setBackgroundError("Couldn't save changes in this browser. Your changes will be retried."); return false;
    }
  }, [api, showError]);

  useEffect(() => () => { if (timer.current) { clearTimeout(timer.current); void flush(); } }, [flush]);
  const scheduleSave = (id: string, json: string) => {
    pending.current = { id, json };
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => { void flush(); }, 800);
  };
  const action = async (work: () => Promise<void>, needsFlush = false, attempted = false) => {
    if (busy || !api) return;
    setBusy(true);
    try { if (needsFlush && !(await flush(true))) return; await work(); }
    catch (e) { const id = (e as { accountId?: string })?.accountId; if (id && !attempted) { setRetry({ accountId: id, work, attempted: false }); setNotice({ text: 'Google Drive needs your permission again.', error: true }); } else { setRetry(null); showError(e); } }
    finally { setBusy(false); }
  };
  useEffect(() => { refreshRemote(); return () => { libraryGeneration.current++; }; }, [refreshRemote]);
  const activate = (session: Session) => { setActive(session); setSceneKey((n) => n + 1); localStorage.setItem(ACTIVE_KEY, session.id); };
  const create = () => void action(async () => {
    const session = dataOrThrow(await api!.createSession('Untitled drawing'));
    if (session) { activate(session); await refreshSessions(); }
  }, true);
  const select = (id: string) => { if (id === active?.id) return; void action(async () => { const session = dataOrThrow(await api!.loadSession(id)); if (session) activate(session); }, true); };
  const rename = (id: string, title: string) => void action(async () => { dataOrThrow(await api!.renameSession(id, title)); await refreshSessions(); });
  const updateTags = async (id: string, next: string[]) => {
    if (!api?.setSessionTags) throw new Error('Tags are unavailable. Rebuild the Go engine to use them.');
    dataOrThrow(await api.setSessionTags(id, JSON.stringify(next)));
    await refreshSessions();
  };
  const changeFilter = (next: string[]) => { setFilter(next); localStorage.setItem(FILTER_KEY, JSON.stringify(next)); };
  const editTags = (id: string) => { if (id === active?.id) { setTagFocus((n) => n + 1); return; } void action(async () => { const session = dataOrThrow(await api!.loadSession(id)); if (session) { activate(session); setTagFocus((n) => n + 1); } }, true); };
  const remove = (id: string) => void action(async () => {
    dataOrThrow(await api!.deleteSession(id));
    const list = dataOrThrow(await api!.listSessions()) || [];
    setSessions(list);
    if (typeof api!.listTags === 'function') setTags(dataOrThrow(await api!.listTags()) || []);
    if (active?.id === id) {
      if (list[0]) { const session = dataOrThrow(await api!.loadSession(list[0].id)); if (session) activate(session); }
      else { setActive(null); localStorage.removeItem(ACTIVE_KEY); }
    }
  }, true);
  const sync = async (id: string, accountId: string, mode: 'push' | 'pull') => {
    const result = remoteResult(await api!.syncSession(id, mode), accountId);
    if (result?.conflict) { setConflict({ id, info: result.conflict }); await refreshSessions(); return; }
    if (mode === 'pull') { const session = dataOrThrow(await api!.loadSession(id)); if (session) activate(session); }
    await refreshSessions(); setNotice({ text: mode === 'push' ? 'Drawing synced.' : 'Latest version pulled.', error: false });
  };
  const push = () => { if (!active) return; if (active.location.provider === 'browser') { setModal('wizard'); return; } void action(() => sync(active.id, active.location.accountId, 'push'), true); };
  const importEntry = (entry: RemoteEntry) => void action(async () => { if (entry.linkedSessionId) { const linked = dataOrThrow(await api!.loadSession(entry.linkedSessionId)); if (linked) activate(linked); return; } const session = remoteResult(await api!.importRemote(JSON.stringify(entry.location)), entry.location.accountId); if (session) { activate(session); await refreshSessions(); } }, true);
  const exportJSON = () => void action(async () => {
    if (!active) return;
    const session = dataOrThrow(await api!.loadSession(active.id));
    if (!session) return;
    const url = URL.createObjectURL(new Blob([session.sceneJSON], { type: 'application/json' }));
    const link = document.createElement('a'); link.href = url; link.download = `${session.title.replace(/[\\/:*?"<>|]/g, '-') || 'drawing'}.excalidraw`; link.click(); URL.revokeObjectURL(url);
  }, true);

  if (wasmError) return <div className="state-screen"><div className="state-mark"><BrandGlyph size={46}/></div><div className="state-card"><AlertCircle size={26}/><h1>Couldn't start your workspace</h1><p>{wasmError}</p><p>Build the Go engine first, then reload this page.</p><code>make wasm</code><button className="button button-dark" onClick={() => window.location.reload()}>Try again</button></div></div>;
  if (!api) return <div className="state-screen"><div className="state-mark"><BrandGlyph size={46}/></div><LoaderCircle className="spin loading-spinner" size={27}/><p>Preparing your workspace<span className="loading-dots">...</span></p></div>;
  let initialData: Parameters<typeof Excalidraw>[0]['initialData'] = undefined;
  if (active) { try { initialData = JSON.parse(active.sceneJSON); } catch { initialData = undefined; } }
  return <div className="app-shell">
    <Sidebar sessions={sessions} tags={tags} filter={filter} onFilter={changeFilter} onEditTags={editTags} activeId={active?.id} groups={groups} collapsed={sidebarCollapsed} busy={busy} backgroundError={backgroundError} onToggle={() => setSidebarCollapsed(true)} onNew={create} onSelect={select} onRename={rename} onDelete={remove} onImport={importEntry} onImportDrive={location => void action(async () => { const file = await pickGoogle('file', location.accountId); const session = remoteResult(await api.importRemote(JSON.stringify({ provider: 'gdrive', accountId: location.accountId, fileId: file.id })), location.accountId); if (session) { activate(session); await refreshSessions(); } }, true)} onRefresh={refreshRemote} onRetryGroup={group => void retryLibraryGroup(group)} onPrepareGoogle={() => { void prepareGoogle().catch(() => {}); }} onReconnect={group => { const account = accounts.find(a => a.id === group.location.accountId); if (group.location.provider === 'github') { setSettingsAccountId(account?.id || group.location.accountId); setModal('settings'); return; } void (async () => { try { const connected = await connectGoogle(api, account?.login, true); await refreshAccounts(); await loadLibraryGroup(group, connected, libraryGeneration.current); } catch (e) { setGroups(previous => previous.map(item => item.key === group.key ? { ...item, status: 'auth', error: message(e) } : item)); } })(); }} onSettings={() => { setSettingsAccountId(null); setModal('settings'); }}/>
    <main className="workspace"><TopBar active={active} tags={tags} tagFocus={tagFocus} onRename={rename} onSetTags={updateTags} onMenu={() => setSidebarCollapsed((x) => !x)} onPush={push} onPull={() => { if (active) void action(() => sync(active.id, active.location.accountId, 'pull'), true); }} onExport={exportJSON} onSettings={() => setModal('settings')} onChangeLocation={() => setModal('wizard')} onMoveBrowser={() => { if (active) void action(async () => { dataOrThrow(await api.setLocation(active.id, JSON.stringify({ provider: 'browser' }))); await refreshSessions(); setNotice({ text: 'Drawing moved to this browser. The remote file was not deleted.', error: false }); }, true); }} busy={busy}/>
      <div className={`canvas-wrap ${busy ? 'canvas-busy' : ''}`}>{active ? <Excalidraw key={`${active.id}-${sceneKey}`} initialData={initialData} onChange={(elements, appState, files) => scheduleSave(active.id, serializeAsJSON(elements, appState, files, 'local'))}/> : <div className="empty-canvas"><div className="empty-art"><span><BrandGlyph size={57}/></span><i/><b/></div><span className="eyebrow">A LITTLE SPACE FOR BIG IDEAS</span><h1>Start with a blank canvas.</h1><p>Draw it out, make it yours, and keep all your ideas in one place.</p><button className="button button-dark" onClick={create} disabled={busy}><Plus size={17}/> Create a session <ArrowUpRight size={16}/></button></div>}</div>
      <div className="workspace-footer"><span><span className="online-dot"/> YOUR CREATIVE SPACE</span><span>MADE FOR IDEAS, BIG &amp; SMALL <span className="footer-spark"><BrandGlyph size={18}/></span></span></div>
    </main>
    {modal === 'settings' && <StorageSettings api={api} accounts={accounts} location={settings.defaultLocation} focusAccountId={settingsAccountId} onClose={() => { setSettingsAccountId(null); setModal(null); }} onAdd={() => { setSettingsAccountId(null); setModal('default'); }} onAccountsChanged={refreshAccounts} onDisconnect={async a => { dataOrThrow(await api.disconnectAccount(a.id)); if (a.provider === 'gdrive') forgetGoogle(a.id); await refreshAccounts(); }} onReconnect={async a => { if (a.provider === 'gdrive') { await connectGoogle(api, a.login, true); await refreshAccounts(); } }}/>} 
    {(modal === 'wizard' || modal === 'default') && <StorageWizard api={api} accounts={accounts} title={active?.title || 'Untitled drawing'} defaultLocation={settings.defaultLocation} isDefault={modal === 'default'} onClose={() => setModal(modal === 'default' ? 'settings' : null)} onAccountsChanged={refreshAccounts} onComplete={async location => { if (modal === 'default') { const next = remoteResult(await api.setSettings(JSON.stringify({ defaultLocation: location.provider === 'browser' ? null : location })), location.accountId || ''); if (next) setSettings(next); setModal('settings'); return; } if (!active || !(await flush(true))) return; remoteResult(await api.setLocation(active.id, JSON.stringify(location)), location.accountId || ''); await refreshSessions(); setModal(null); if (location.provider !== 'browser') void action(() => sync(active.id, location.accountId || '', 'push')); else setNotice({ text: 'Drawing saved in this browser.', error: false }); }}/>} 
    {conflict && <div className="modal-backdrop"><section className="modal storage-modal" role="dialog" aria-modal="true" aria-labelledby="conflict-title" onKeyDown={e => { if (e.key === 'Escape') setConflict(null); }}><div className="modal-top"><span className="eyebrow">SYNC NEEDS YOUR ATTENTION</span><button className="icon-button" onClick={() => setConflict(null)} aria-label="Close conflict dialog"><X size={19}/></button></div><h2 id="conflict-title">Two versions of this drawing</h2><p className="modal-intro">The remote drawing changed since your last sync. Nothing has been overwritten. Choose which version to keep.</p><div className="review-location"><strong>Remote version</strong><span>{conflict.info.remoteModifiedAt ? `Modified ${new Date(conflict.info.remoteModifiedAt).toLocaleString()}` : 'Modification time unavailable'}</span>{conflict.info.remoteWebUrl && <a href={conflict.info.remoteWebUrl} target="_blank" rel="noreferrer">View remote drawing ↗</a>}</div><div className="conflict-actions">{([['keepMine','Keep mine','Replace the remote version with this drawing.'],['takeTheirs','Use theirs','Replace this drawing with the remote version.'],['saveCopy','Keep both','Save a local copy of yours, then use theirs.']] as const).map(([choice,label,description]) => <button key={choice} disabled={busy} onClick={() => void action(async () => { const session = remoteResult(await api.resolveConflict(conflict.id, choice), active?.location.accountId || ''); setConflict(null); if (choice === 'saveCopy' && session) activate(session); else { const updated = dataOrThrow(await api.loadSession(conflict.id)); if (updated) activate(updated); } await refreshSessions(); setNotice({ text: 'Conflict resolved.', error: false }); }, true)}><strong>{label}</strong><small>{description}</small></button>)}</div></section></div>}
    {notice && <div className={`toast ${notice.error ? 'toast-error' : ''}`} role="status"><span>{notice.text}</span>{retry && <button className="reconnect-button" onClick={() => { const pendingRetry = retry; void action(async () => { await connectGoogle(api, accounts.find(a => a.id === pendingRetry.accountId)?.login, true); await refreshAccounts(); setRetry(null); await pendingRetry.work(); }, false, true); }}>Reconnect Google Drive</button>}<button onClick={() => { setNotice(null); setRetry(null); }} aria-label="Dismiss notification"><X size={16}/></button></div>}
  </div>;
}
