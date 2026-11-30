import { useCallback, useEffect, useRef, useState } from 'react';
import { Excalidraw, serializeAsJSON } from '@excalidraw/excalidraw';
import { AlertCircle, ArrowUpRight, LoaderCircle, Plus, X } from 'lucide-react';
import Sidebar from './components/Sidebar';
import TopBar from './components/TopBar';
import GithubModal from './components/GithubModal';
import { useGoWasm } from './hooks/useGoWasm';
import type { GithubConfig, RemoteFile, Result, Session, SessionMeta } from './types/drawvault';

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
  const [config, setConfig] = useState<GithubConfig | null>(null);
  const [remote, setRemote] = useState<RemoteFile[]>([]);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [modal, setModal] = useState(false);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<{ text: string; error: boolean } | null>(null);
  const pending = useRef<{ id: string; json: string } | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const saveChain = useRef<Promise<void>>(Promise.resolve());
  const initialized = useRef(false);

  const showError = useCallback((error: unknown) => setNotice({ text: message(error), error: true }), []);
  const refreshSessions = useCallback(async () => {
    if (!api) return;
    const list = dataOrThrow(await api.listSessions()) || [];
    setSessions(list);
    if (api.listTags) setTags(dataOrThrow(await api.listTags()) || []);
    setActive((current) => { const meta = list.find((item) => item.id === current?.id); return current && meta ? { ...current, ...meta } : current; });
  }, [api]);
  const refreshRemote = useCallback(async (cfg: GithubConfig) => {
    if (!api) return;
    setRemote(dataOrThrow(await api.listRemoteFiles(JSON.stringify(cfg))) || []);
  }, [api]);

  useEffect(() => {
    if (!api || initialized.current) return;
    initialized.current = true;
    void (async () => {
      try {
        const list = dataOrThrow(await api.listSessions()) || [];
        setSessions(list);
        if (api.listTags) setTags(dataOrThrow(await api.listTags()) || []);
        const remembered = localStorage.getItem(ACTIVE_KEY);
        const id = list.find((s) => s.id === remembered)?.id || list[0]?.id;
        if (id) { const session = dataOrThrow(await api.loadSession(id)); if (session) { setActive(session); localStorage.setItem(ACTIVE_KEY, id); } }
      } catch (e) { showError(e); }
      try {
        const cfg = dataOrThrow(await api.getGithubConfig());
        setConfig(cfg);
        if (cfg) await refreshRemote(cfg);
      } catch (e) { showError(e); }
    })();
  }, [api, refreshRemote, showError]);

  const flush = useCallback(async () => {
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
        }
      });
      saveChain.current = next;
    }
    const saving = saveChain.current;
    try { await saving; return true; } catch (e) {
      if (item && !pending.current) pending.current = item;
      if (saveChain.current === saving) saveChain.current = Promise.resolve();
      showError(e); return false;
    }
  }, [api, showError]);

  useEffect(() => () => { if (timer.current) { clearTimeout(timer.current); void flush(); } }, [flush]);
  const scheduleSave = (id: string, json: string) => {
    pending.current = { id, json };
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => { void flush(); }, 800);
  };
  const action = async (work: () => Promise<void>, needsFlush = false) => {
    if (busy || !api) return;
    setBusy(true);
    try { if (needsFlush && !(await flush())) return; await work(); }
    catch (e) { showError(e); }
    finally { setBusy(false); }
  };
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
  const pull = (path: string) => void action(async () => {
    if (!config) { setModal(true); return; }
    const session = dataOrThrow(await api!.pullFromGitHub(JSON.stringify(config), path));
    if (session) { activate(session); await refreshSessions(); setNotice({ text: 'Drawing pulled from GitHub.', error: false }); }
  }, true);
  const push = () => void action(async () => {
    if (!config) { setModal(true); return; }
    if (!active) return;
    dataOrThrow(await api!.pushToGitHub(JSON.stringify(config), active.id));
    await refreshSessions();
    setNotice({ text: 'Drawing pushed to GitHub.', error: false });
    await refreshRemote(config);
  }, true);
  const exportJSON = () => void action(async () => {
    if (!active) return;
    const session = dataOrThrow(await api!.loadSession(active.id));
    if (!session) return;
    const url = URL.createObjectURL(new Blob([session.sceneJSON], { type: 'application/json' }));
    const link = document.createElement('a'); link.href = url; link.download = `${session.title.replace(/[\\/:*?"<>|]/g, '-') || 'drawing'}.excalidraw`; link.click(); URL.revokeObjectURL(url);
  }, true);

  if (wasmError) return <div className="state-screen"><div className="state-mark">✳</div><div className="state-card"><AlertCircle size={26}/><h1>Couldn't start your workspace</h1><p>{wasmError}</p><p>Build the Go engine first, then reload this page.</p><code>make wasm</code><button className="button button-dark" onClick={() => window.location.reload()}>Try again</button></div></div>;
  if (!api) return <div className="state-screen"><div className="state-mark">✳</div><LoaderCircle className="spin loading-spinner" size={27}/><p>Preparing your workspace<span className="loading-dots">...</span></p></div>;
  let initialData: Parameters<typeof Excalidraw>[0]['initialData'] = undefined;
  if (active) { try { initialData = JSON.parse(active.sceneJSON); } catch { initialData = undefined; } }
  return <div className="app-shell">
    <Sidebar sessions={sessions} tags={tags} filter={filter} onFilter={changeFilter} onEditTags={editTags} activeId={active?.id} remote={remote} configured={!!config} repoLabel={config ? `${config.owner}/${config.repo}` : ''} collapsed={sidebarCollapsed} busy={busy} onToggle={() => setSidebarCollapsed(true)} onNew={create} onSelect={select} onRename={rename} onDelete={remove} onPull={pull} onRefresh={() => { if (config) void action(() => refreshRemote(config)); }} onSettings={() => setModal(true)}/>
    <main className="workspace"><TopBar active={active} tags={tags} tagFocus={tagFocus} onRename={rename} onSetTags={updateTags} onMenu={() => setSidebarCollapsed((x) => !x)} onPush={push} onPull={() => { if (active?.githubPath) pull(active.githubPath); }} onExport={exportJSON} onSettings={() => setModal(true)} busy={busy}/>
      <div className={`canvas-wrap ${busy ? 'canvas-busy' : ''}`}>{active ? <Excalidraw key={`${active.id}-${sceneKey}`} initialData={initialData} onChange={(elements, appState, files) => scheduleSave(active.id, serializeAsJSON(elements, appState, files, 'local'))}/> : <div className="empty-canvas"><div className="empty-art"><span>✳</span><i/><b/></div><span className="eyebrow">A LITTLE SPACE FOR BIG IDEAS</span><h1>Start with a blank canvas.</h1><p>Draw it out, make it yours, and keep all your ideas in one place.</p><button className="button button-dark" onClick={create} disabled={busy}><Plus size={17}/> Create a session <ArrowUpRight size={16}/></button></div>}</div>
      <div className="workspace-footer"><span><span className="online-dot"/> YOUR CREATIVE SPACE</span><span>MADE FOR IDEAS, BIG &amp; SMALL <span className="footer-spark">✳</span></span></div>
    </main>
    {modal && <GithubModal api={api} config={config} onClose={() => setModal(false)} onSaved={(cfg) => { setConfig(cfg); setModal(false); setNotice({ text: 'GitHub settings saved.', error: false }); void refreshRemote(cfg).catch(showError); }}/>} 
    {notice && <div className={`toast ${notice.error ? 'toast-error' : ''}`} role="status"><span>{notice.text}</span><button onClick={() => setNotice(null)} aria-label="Dismiss notification"><X size={16}/></button></div>}
  </div>;
}
