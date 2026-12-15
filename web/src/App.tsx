import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Excalidraw, serializeAsJSON, exportToBlob, exportToSvg, useHandleLibrary } from '@excalidraw/excalidraw';
import type { ExcalidrawImperativeAPI } from '@excalidraw/excalidraw/types';
import { AlertCircle, LoaderCircle, X } from 'lucide-react';
import Sidebar, { type LibraryGroup } from './components/Sidebar';
import TopBar from './components/TopBar';
import SharedView from './components/SharedView';
import LiveRoom from './components/LiveRoom';
import { isShareHash } from './share';
import { collaborationAvailable, createRoom, isRoomHash, roomFromHash, ROOM_MAX_BYTES, type RoomInvite } from './liveCollaboration';
import StorageWizard from './components/StorageWizard';
import StorageSettings from './components/StorageSettings';
import BrandGlyph from './components/BrandGlyph';
import Welcome from './components/Welcome';
import { sampleScene } from './sampleScene';
import HistoryDrawer from './components/HistoryDrawer';
import { UnlockDialog } from './components/VaultControls';
import CommandPalette from './components/CommandPalette';
import TemplatesDialog from './components/TemplatesDialog';
import { LAST_BACKUP } from './components/BackupPanel';
import { useOnline } from './hooks/useOnline';
import { onUpdateAvailable, canInstall, onInstallAvailable, promptInstall, isStandalone } from './pwa';
import { connectGoogle, forgetGoogle, pickGoogle, prepareGoogle } from './google';
import { useGoWasm } from './hooks/useGoWasm';
import { useThumbnails } from './hooks/useThumbnails';
import { useModalDialogs } from './hooks/useDialogFocus';
import { useOtherTabs } from './hooks/useOtherTabs';
import { storageState } from './storageState';
import type { Account, ConflictInfo, Location, RemoteEntry, Result, Session, SessionMeta, Settings, VaultStatus } from './types/drawchi';

// legacy prefix kept for data compatibility
const ACTIVE_KEY = 'goexcali_active_session';
const FILTER_KEY = 'goexcali_tag_filter';
const PINNED_KEY = 'goexcali_pinned_drawings';

function readPins(): Set<string> {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(PINNED_KEY) || '[]');
    return new Set(Array.isArray(value) ? value.filter((id): id is string => typeof id === 'string') : []);
  } catch {
    return new Set();
  }
}

function drawingLink(hash: string): string {
  return isShareHash(hash) || isRoomHash(hash) ? hash : '';
}
// A cheap signature of a scene's content. Excalidraw bumps an element's version on every
// change, so ids + versions + deletion flags identify the drawing; scrolling, zooming and
// selection don't change it. Canvas background and attached files count as content too.
function sceneSignature(elements: readonly { id: string; version: number; isDeleted?: boolean }[], appState: { viewBackgroundColor?: string }, files: Record<string, unknown> | null | undefined) {
  let out = `${appState.viewBackgroundColor ?? ''}|${files ? Object.keys(files).length : 0}|`;
  for (const e of elements) out += `${e.id}:${e.version}:${e.isDeleted ? 1 : 0},`;
  return out;
}

const DEFAULT_SETTINGS: Settings = { defaultLocation: null, autoSync: false, autoSyncDelaySec: 30, previewFormat: 'none' };
function dataOrThrow<T>(result: Result<T>): T | null {
  if (!result.ok) throw Object.assign(new Error(result.error || 'Something went wrong.'), { code: result.code });
  return result.data;
}
function message(error: unknown) { return error instanceof Error ? error.message : String(error); }

function syncDestination(location: Location) {
  return JSON.stringify([location.provider, location.accountId, location.owner, location.repo, location.branch, location.path, location.fileId, location.folderId, location.name, location.encrypted]);
}

export default function App() {
  const wasm = useGoWasm();
  const { api, error: wasmError } = wasm;
  const [shareHash, setShareHash] = useState(() => drawingLink(window.location.hash));
  const guestRoom = useMemo(() => roomFromHash(shareHash), [shareHash]);
  const [hostedRoom, setHostedRoom] = useState<{ invite: RoomInvite; source: Session } | null>(null);
  const outsideWorkspace = !!shareHash || !!hostedRoom;
  const outsideWorkspaceRef = useRef(outsideWorkspace);
  outsideWorkspaceRef.current = outsideWorkspace;
  const [workspaceReady, setWorkspaceReady] = useState(false);
  const workspaceRef = useRef<HTMLElement>(null);
  const returnFocus = useRef(false);
  useEffect(() => {
    const change = () => {
      setShareHash(drawingLink(window.location.hash));
    };
    window.addEventListener('hashchange', change);
    window.addEventListener('popstate', change);
    return () => { window.removeEventListener('hashchange', change); window.removeEventListener('popstate', change); };
  }, []);
  const openWorkspace = useCallback(() => {
    if (drawingLink(window.location.hash)) window.history.replaceState(window.history.state, '', `${window.location.pathname}${window.location.search}`);
    returnFocus.current = true;
    setHostedRoom(null);
    setShareHash('');
  }, []);
  const progress = (wasm as typeof wasm & { progress?: number }).progress;
  const [excalidrawAPI, setExcalidrawAPI] = useState<ExcalidrawImperativeAPI | null>(null);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [backupVersion, setBackupVersion] = useState(0);
  // Excalidraw removes addLibrary but leaves its token in the hash on initial
  // navigation. Clear the complete import hash after its import settles, before
  // the hook's own cleanup runs. Other hashes and the query string are untouched.
  const libraryAPI = useMemo(() => excalidrawAPI && new Proxy(excalidrawAPI, {
    get(target, property) {
      if (property === 'updateLibrary') return async (...args: Parameters<typeof target.updateLibrary>) => {
        const options = args[0];
        const importHash = options.openLibraryMenu && options.defaultStatus === 'published' && new URLSearchParams(window.location.hash.slice(1)).has('addLibrary') ? window.location.hash : null;
        try { return await target.updateLibrary(...args); }
        finally { if (importHash && window.location.hash === importHash) window.history.replaceState(window.history.state, '', `${window.location.pathname}${window.location.search}`); }
      };
      const value = Reflect.get(target, property, target);
      return typeof value === 'function' ? value.bind(target) : value;
    },
  }), [excalidrawAPI]);
  useHandleLibrary({ excalidrawAPI: api ? libraryAPI : null, validateLibraryUrl: url => { try { const parsed = new URL(url); return parsed.protocol === 'https:' && (parsed.hostname === 'libraries.excalidraw.com' || parsed.hostname === 'excalidraw.com'); } catch { return false; } }, adapter: { load: async () => { if (!api) return null; const value = dataOrThrow(await api.getLibrary()); return { libraryItems: JSON.parse(value || '[]') }; }, save: async ({ libraryItems }) => { if (!api) throw new Error('Storage is unavailable.'); dataOrThrow(await api.saveLibrary(JSON.stringify(libraryItems))); } } });
  const online = useOnline();
  const [theme, setTheme] = useState<'system' | 'light' | 'dark'>(() => { const value = localStorage.getItem('goexcali_theme'); return value === 'dark' || value === 'light' ? value : 'system'; });
  const [systemDark, setSystemDark] = useState(() => window.matchMedia('(prefers-color-scheme: dark)').matches);
  const effectiveTheme = theme === 'system' ? (systemDark ? 'dark' : 'light') : theme;
  const [historyOpen, setHistoryOpen] = useState(false);
  const [exportDark, setExportDark] = useState(false);
  const [update, setUpdate] = useState<(() => void) | null>(null);
  const [installAvailable, setInstallAvailable] = useState(() => canInstall() && !isStandalone());
  const [syncing, setSyncing] = useState<{ id: string; mode: 'push' | 'pull' } | null>(null);
  const [failedSyncs, setFailedSyncs] = useState<Record<string, string>>({});
  const [editSerial, setEditSerial] = useState(0);
  const editGeneration = useRef(0);
  const lastEditAt = useRef(Date.now());
  // Consecutive failed background auto-syncs; drives exponential retry backoff.
  const autoSyncFailures = useRef(0);
  const conflictShown = useRef(new Set<string>());
  const previousOnline = useRef(online);
  const queueRequested = useRef(false);
  const queueRunning = useRef(false);
  const onlineRef = useRef(online);
  onlineRef.current = online;
  const [queuePending, setQueuePending] = useState(false);
  const queueDue = useRef(new Map<string, number>());
  const queueWake = useRef<ReturnType<typeof setTimeout> | null>(null);
  const queueStartup = useRef(false);
  const lastEditBySession = useRef(new Map<string, number>());
  useEffect(() => { const query = window.matchMedia('(prefers-color-scheme: dark)'); const change = () => setSystemDark(query.matches); query.addEventListener('change', change); return () => query.removeEventListener('change', change); }, []);
  useEffect(() => { document.documentElement.dataset.theme = effectiveTheme; localStorage.setItem('goexcali_theme', theme); }, [theme, effectiveTheme]);
  useEffect(() => { const offUpdate = onUpdateAvailable(apply => setUpdate(() => apply)); const offInstall = onInstallAvailable(() => setInstallAvailable(canInstall() && !isStandalone())); return () => { if (typeof offUpdate === 'function') offUpdate(); if (typeof offInstall === 'function') offInstall(); }; }, []);
  const [sessions, setSessions] = useState<SessionMeta[]>([]);
  const [pinnedIds, setPinnedIds] = useState(readPins);
  const pinnedDrawings = useMemo(() => sessions.filter(session => pinnedIds.has(session.id)), [sessions, pinnedIds]);
  useEffect(() => {
    const refresh = (event: StorageEvent) => {
      if (event.key === PINNED_KEY || event.key === null) setPinnedIds(readPins());
    };
    window.addEventListener('storage', refresh);
    return () => window.removeEventListener('storage', refresh);
  }, []);
  const thumbnails = useThumbnails(api, sessions);
  void backupVersion;
  useEffect(() => { void (async () => { try { if (navigator.storage?.persist && !(await navigator.storage.persisted())) await navigator.storage.persist(); } catch { /* Browser may not support persistent storage. */ } })(); }, []);
  // Capture phase: Excalidraw binds ⌘K/Ctrl+K (insert link) while the canvas has focus, so the
  // palette must see the shortcut before Excalidraw does.
  const [tags, setTags] = useState<{ tag: string; count: number }[]>([]);
  const [filter, setFilter] = useState<string[]>(() => { try { const value = JSON.parse(localStorage.getItem(FILTER_KEY) || '[]'); return Array.isArray(value) ? value.filter((v): v is string => typeof v === 'string') : []; } catch { return []; } });
  const [tagFocus, setTagFocus] = useState(0);
  const [active, setActive] = useState<Session | null>(null);
  const [sceneKey, setSceneKey] = useState(0);
  useEffect(() => {
    const workspace = workspaceRef.current;
    if (outsideWorkspace || !api || !returnFocus.current || !workspace) return;
    if (!active) { workspace.focus(); returnFocus.current = false; return; }
    const focusCanvas = () => {
      const canvas = workspace.querySelector<HTMLCanvasElement>('.excalidraw canvas.interactive');
      if (!canvas) return false;
      if (!canvas.hasAttribute('tabindex')) canvas.tabIndex = -1;
      if (!canvas.hasAttribute('aria-label')) canvas.setAttribute('aria-label', 'Drawing canvas');
      canvas.focus(); returnFocus.current = false; return true;
    };
    if (focusCanvas()) return;
    const observer = new MutationObserver(() => { if (focusCanvas()) observer.disconnect(); });
    observer.observe(workspace, { childList: true, subtree: true });
    return () => observer.disconnect();
  }, [outsideWorkspace, api, active?.id, sceneKey]);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [accountsLoaded, setAccountsLoaded] = useState(false);
  const [accountsAvailable, setAccountsAvailable] = useState(false);
  const [googleReady, setGoogleReady] = useState(false);
  useEffect(() => { if (!outsideWorkspace && accounts.some(a => a.provider === 'gdrive')) void prepareGoogle().then(() => setGoogleReady(true)).catch(() => setGoogleReady(false)); }, [accounts, outsideWorkspace]);
  const [vault, setVault] = useState<VaultStatus>({ enabled: false, unlocked: false });
  const [unlockOpen, setUnlockOpen] = useState(false);
  const unlockWork = useRef<(() => Promise<void>) | undefined>(undefined);
  const openUnlock = (work?: () => Promise<void>) => { if (unlockOpen) return; unlockWork.current = work; setUnlockOpen(true); };
  const [settings, setSettings] = useState<Settings>(DEFAULT_SETTINGS);
  const [groups, setGroups] = useState<LibraryGroup[]>([]);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [mobileSidebar, setMobileSidebar] = useState(false);
  const [modal, setModal] = useState<'settings' | 'wizard' | 'default' | 'fix' | 'templates' | null>(null);
  const [wizardProvider, setWizardProvider] = useState<'github' | 'gdrive' | undefined>();
  type WizardTarget = { kind: 'drawing'; id: string; title: string } | { kind: 'default' };
  const [wizardTarget, setWizardTarget] = useState<WizardTarget | null>(null);
  const wizardTargetRef = useRef<WizardTarget | null>(null);
  const startWizard = (target: WizardTarget, provider?: 'github' | 'gdrive') => {
    wizardTargetRef.current = target;
    setWizardTarget(target);
    setWizardProvider(provider);
    setPaletteOpen(false);
    setModal(target.kind === 'default' ? 'default' : 'wizard');
  };
  const closeWizard = (target: WizardTarget) => {
    if (wizardTargetRef.current !== target) return;
    wizardTargetRef.current = null;
    setWizardTarget(null);
    setWizardSuspended(false);
    setModal(target.kind === 'default' ? 'settings' : null);
  };
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (!outsideWorkspace && (event.metaKey || event.ctrlKey) && !event.shiftKey && !event.altKey && event.key.toLowerCase() === 'k') {
        event.preventDefault(); event.stopPropagation();
        if (!wizardTargetRef.current && modal !== 'templates') setPaletteOpen(open => !open);
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [outsideWorkspace, modal]);
  const [wizardSuspended, setWizardSuspended] = useState(false);
  const [settingsAccountId, setSettingsAccountId] = useState<string | null>(null);
  const [conflict, setConflict] = useState<{ id: string; title: string; accountId: string; provider: string; info: ConflictInfo } | null>(null);
  const [replaceRequest, setReplaceRequest] = useState<{ session: Session; run: () => Promise<void> } | null>(null);
  useModalDialogs();
  const otherTabs = useOtherTabs();
  const [retry, setRetry] = useState<{ accountId: string; work: () => Promise<void>; attempted: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<{ text: string; error: boolean } | null>(null);
  const [backgroundError, setBackgroundError] = useState('');
  type Snapshot = { id: string; json: string; generation: number };
  const pending = useRef<Snapshot | null>(null);
  const latestGeneration = useRef(new Map<string, number>());
  const savedGeneration = useRef(new Map<string, number>());
  const [failedSaveGeneration, setFailedSaveGeneration] = useState<number | null>(null);
  const saveInFlight = useRef(0);
  const [unsaved, setUnsaved] = useState(false);
  const beforeUnloadInstalled = useRef(false);
  const beforeUnload = useCallback((event: BeforeUnloadEvent) => { if (pending.current || saveInFlight.current) { event.preventDefault(); event.returnValue = ''; } }, []);
  const updateUnloadGuard = useCallback(() => { const dirty = !!pending.current || saveInFlight.current > 0; if (dirty && !beforeUnloadInstalled.current) { window.addEventListener('beforeunload', beforeUnload); beforeUnloadInstalled.current = true; } else if (!dirty && beforeUnloadInstalled.current) { window.removeEventListener('beforeunload', beforeUnload); beforeUnloadInstalled.current = false; } setUnsaved(dirty); }, [beforeUnload]);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const retryTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const retryAttempt = useRef(0);
  const flushRef = useRef<(explicit?: boolean) => Promise<boolean>>(async () => false);
  const saveChain = useRef<Promise<void>>(Promise.resolve());
  const initialized = useRef(false);
  const libraryGeneration = useRef(0);

  const showError = useCallback((error: unknown) => setNotice({ text: message(error), error: true }), []);
  const updatePin = (id: string, pinned: boolean) => {
    const next = readPins();
    if (pinned === next.has(id)) return;
    if (pinned) next.add(id);
    else next.delete(id);
    try {
      localStorage.setItem(PINNED_KEY, JSON.stringify([...next]));
      setPinnedIds(next);
    } catch {
      showError('Could not update pinned drawings on this device.');
    }
  };
  const refreshSessions = useCallback(async () => {
    if (!api) return;
    const list = dataOrThrow(await api.listSessions()) || [];
    setSessions(list);
    if (api.listTags) setTags(dataOrThrow(await api.listTags()) || []);
    setActive((current) => { const meta = list.find((item) => item.id === current?.id); return current && meta ? { ...current, ...meta } : current; });
  }, [api]);
  // Another tab saved, renamed or synced something: keep this tab's list and badges current.
  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.key !== 'goexcali_sessions_index') return;
      const target = wizardTargetRef.current;
      if (target?.kind === 'drawing') {
        try {
          const list: unknown = JSON.parse(event.newValue || '[]');
          if (Array.isArray(list) && !list.some(item => item?.id === target.id)) {
            wizardTargetRef.current = null; setWizardTarget(null); setWizardSuspended(false); setModal(null);
            setNotice({ text: 'This drawing was deleted in another tab. Save was cancelled.', error: true });
          }
        } catch { /* Leave the wizard open if the index cannot be read. */ }
      }
      void refreshSessions().catch(() => {});
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, [refreshSessions]);
  const refreshAccounts = useCallback(async () => { if (api) { try { setAccounts(dataOrThrow(await api.listAccounts()) || []); setAccountsAvailable(true); } catch (e) { setAccountsAvailable(false); throw e; } finally { setAccountsLoaded(true); } } }, [api]);
  const disconnectAccount = async (account: Account) => {
    dataOrThrow(await api!.disconnectAccount(account.id));
    if (account.provider === 'gdrive') forgetGoogle(account.id);
    await refreshAccounts();
  };
  const remoteResult = useCallback(<T,>(result: Result<T>, accountId: string): T | null => {
    if (!result.ok && result.code === 'auth_required' && accounts.find(a => a.id === accountId)?.provider === 'gdrive') throw Object.assign(new Error(result.error || 'Reconnect Google Drive.'), { accountId, code: result.code });
    return dataOrThrow(result);
  }, [accounts]);
  const libraryFolders = useCallback(() => {
    const unique = new Map<string, { location: Location; isDefault: boolean }>();
    const add = (location: Location, isDefault: boolean) => {
      if (location.provider === 'browser') return;
      const folder = location.provider === 'github' ? { ...location, path: isDefault ? location.path : location.path.split('/').slice(0, -1).join('/') } : location;
      const key = location.provider === 'github' ? JSON.stringify([location.provider, location.accountId, location.owner, location.repo, location.branch, folder.path]) : JSON.stringify([location.provider, location.accountId, location.folderId]);
      if (accountsAvailable && storageState(location, accounts) === 'missing' && !isDefault) return;
      unique.set(key, { location: folder, isDefault });
    };
    sessions.forEach(s => add(s.location, false)); if (settings.defaultLocation) add(settings.defaultLocation, true);
    return [...unique].map(([key, { location, isDefault }]) => ({ key, location, label: location.provider === 'github' ? `GitHub · ${location.owner}/${location.repo} / ${location.path || 'root'}` : `Drive · ${location.folderName || 'My Drive'}`, entries: [] as RemoteEntry[], status: isDefault && accountsAvailable && storageState(location, accounts) === 'missing' ? 'missing' as const : 'loading' as const }));
  }, [sessions, settings, accounts, accountsAvailable]);
  const loadLibraryGroup = useCallback(async (group: LibraryGroup, account: Account | undefined, generation: number) => {
    if (!api) return;
    const update = (patch: Partial<LibraryGroup>) => { if (libraryGeneration.current === generation) setGroups(previous => previous.map(item => item.key === group.key ? { ...item, ...patch } : item)); };
    if (!accountsAvailable) { update({ status: 'error', entries: [], error: '' }); return; }
    if (account?.status === 'locked') { update({ status: 'locked', entries: [], error: '' }); return; }
    if (!account || account.status !== 'ok') { update({ status: 'auth', entries: [], error: '' }); return; }
    update({ status: 'loading', error: '' });
    try {
      const result = await api.listRemote(JSON.stringify(group.location));
      if (!result.ok) { update({ status: result.code === 'locked' ? 'locked' : result.code === 'auth_required' ? 'auth' : 'error', entries: [], error: '' }); return; }
      update({ status: 'ready', entries: result.data || [], error: '' });
    } catch { update({ status: 'error', entries: [], error: '' }); }
  }, [api, accountsAvailable]);
  const refreshRemote = useCallback(() => {
    if (!api || !accountsLoaded) return;
    const generation = ++libraryGeneration.current;
    const folders = libraryFolders();
    setGroups(folders);
    folders.forEach(folder => { if (folder.status !== 'missing') void loadLibraryGroup(folder, accounts.find(a => a.id === folder.location.accountId), generation); });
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
        setVault(dataOrThrow(await api.getVaultStatus()) || { enabled: false, unlocked: false });
        setSettings(dataOrThrow(await api.getSettings()) || DEFAULT_SETTINGS);
      } catch { setBackgroundError("Couldn't load storage settings. Reload this page to try again."); }
      finally { setWorkspaceReady(true); }
    })();
  }, [api, refreshAccounts]);

  const flush = useCallback(async (explicit = false) => {
    if (timer.current) { clearTimeout(timer.current); timer.current = null; }
    const item = pending.current;
    pending.current = null;
    if (item && api) {
      saveInFlight.current++;
      const previous = saveChain.current;
      const next = previous.catch(() => {}).then(async () => {
        const meta = dataOrThrow(await api.saveSession(item.id, item.json));
        if (!meta) throw new Error('Could not confirm that this drawing was saved.');
        savedGeneration.current.set(item.id, Math.max(savedGeneration.current.get(item.id) || 0, item.generation));
        setFailedSaveGeneration(current => current === item.generation ? null : current);
        setSessions((list) => list.map((s) => s.id === meta.id ? meta : s));
        setActive((current) => current?.id === meta.id ? { ...current, ...meta, ...(latestGeneration.current.get(item.id) === item.generation ? { sceneJSON: item.json } : {}) } : current);
        setBackgroundError(current => current.startsWith("Couldn't save changes") ? '' : current);
        retryAttempt.current = 0; if (retryTimer.current) { clearTimeout(retryTimer.current); retryTimer.current = null; }
      }).catch(error => {
        if (latestGeneration.current.get(item.id) === item.generation && (savedGeneration.current.get(item.id) || 0) < item.generation && !pending.current) {
          pending.current = item;
          setFailedSaveGeneration(item.generation);
        }
        throw error;
      }).finally(() => { saveInFlight.current--; updateUnloadGuard(); });
      saveChain.current = next;
    }
    const saving = saveChain.current;
    try { await saving; return true; } catch (e) {
      if (saveChain.current === saving) saveChain.current = Promise.resolve();
      if (pending.current && !retryTimer.current) { const delays = [2000, 5000, 15000, 30000, 60000]; const delay = delays[Math.min(retryAttempt.current++, delays.length - 1)]; retryTimer.current = setTimeout(() => { retryTimer.current = null; void flushRef.current(); }, delay); }
      if (explicit) showError(e); setBackgroundError("Couldn't save changes — retrying."); return false;
    }
  }, [api, showError, updateUnloadGuard]);
  flushRef.current = flush;
  useEffect(() => () => { if (retryTimer.current) clearTimeout(retryTimer.current); }, []);

  useEffect(() => () => { if (timer.current) { clearTimeout(timer.current); void flush(); } }, [flush]);
  useEffect(() => { const visibility = () => { if (document.visibilityState === 'hidden') void flush(); }; const pagehide = () => { void flush(); }; document.addEventListener('visibilitychange', visibility); window.addEventListener('pagehide', pagehide); return () => { document.removeEventListener('visibilitychange', visibility); window.removeEventListener('pagehide', pagehide); }; }, [flush]);
  useEffect(() => () => { window.removeEventListener('beforeunload', beforeUnload); beforeUnloadInstalled.current = false; }, [beforeUnload]);
  void unsaved;
  // What the canvas currently shows, as a content signature, per mounted scene. Excalidraw
  // calls onChange on mount, on prop changes and on every scroll or selection, so a call only
  // counts as an edit when the drawing's content differs from what was last saved or loaded.
  // (Deciding by "is this the first call?" lost the first stroke whenever Excalidraw didn't
  // emit an initial onChange; re-saving unchanged scenes caused a render loop, React #185.)
  const shownScene = useRef<{ key: string; signature: string } | null>(null);
  // Whether the user has touched the canvas since the current scene was mounted. Before any
  // interaction, a change is Excalidraw normalizing what it loaded, not an edit.
  const interacted = useRef<{ key: string; value: boolean }>({ key: '', value: false });
  const scheduleSave = (id: string, mountKey: string, json: string, signature: string) => {
    if (shownScene.current?.key === mountKey && shownScene.current.signature === signature) return;
    const isEdit = interacted.current.key === mountKey && interacted.current.value;
    shownScene.current = { key: mountKey, signature };
    if (!isEdit) return;
    lastEditAt.current = Date.now(); lastEditBySession.current.set(id, lastEditAt.current); autoSyncFailures.current = 0; editGeneration.current++; setEditSerial(editGeneration.current);
    latestGeneration.current.set(id, editGeneration.current);
    pending.current = { id, json, generation: editGeneration.current }; updateUnloadGuard();
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => { void flush(); }, 800);
  };
  const markInteracted = () => { if (active) interacted.current = { key: `${active.id}-${sceneKey}`, value: true }; };
  const action = async (work: () => Promise<void>, needsFlush = false, attempted = false): Promise<boolean> => {
    if (busy || !api) return false;
    setBusy(true);
    try { if (needsFlush && !(await flush(true))) return false; await work(); return true; }
    catch (e) { const issue = e as { accountId?: string; code?: string }; const id = issue?.accountId; if (issue?.code === 'locked' && !attempted) { openUnlock(async () => { try { await work(); } catch (error) { showError(error); } }); } else if (id && !attempted) { setRetry({ accountId: id, work, attempted: false }); setNotice({ text: 'Google Drive needs your permission again.', error: true }); } else { setRetry(null); showError(e); } return false; }
    finally { setBusy(false); }
  };
  useEffect(() => { if (outsideWorkspace) return; refreshRemote(); return () => { libraryGeneration.current++; }; }, [refreshRemote, outsideWorkspace]);
  const activate = (session: Session) => { setExcalidrawAPI(null); setActive(session); setSceneKey((n) => n + 1); localStorage.setItem(ACTIVE_KEY, session.id); };
  const requestReplace = async (id: string, run: () => Promise<void>) => {
    if (!(await flush(true))) return;
    const session = dataOrThrow(await api!.loadSession(id));
    if (!session) return;
    if (session.syncStatus === 'modified' || session.syncStatus === 'conflict' || pending.current?.id === id || saveInFlight.current > 0) { setReplaceRequest({ session, run }); return; }
    await run();
  };
  const resolveReplace = async (copy: boolean) => {
    if (!replaceRequest || !api) return;
    const request = replaceRequest;
    if (!(await flush(true))) return;
    if (copy) {
      const original = dataOrThrow(await api.loadSession(request.session.id));
      if (!original) throw new Error('Drawing not found.');
      const created = dataOrThrow(await api.createSession(`${original.title} (local copy)`));
      if (!created) throw new Error('Could not create a copy.');
      dataOrThrow(await api.saveSession(created.id, original.sceneJSON));
      if (original.tags?.length) dataOrThrow(await api.setSessionTags(created.id, JSON.stringify(original.tags)));
      await refreshSessions();
    }
    setReplaceRequest(null);
    await request.run();
  };
  const queueActiveDrawing = () => {
    if (!active || !settings.autoSync) return;
    const lastEdit = lastEditBySession.current.get(active.id) || 0;
    queueDue.current.set(active.id, lastEdit + (settings.autoSyncDelaySec || 30) * 1000);
    setQueuePending(true);
  };
  const create = () => { if (wizardTargetRef.current) return; void action(async () => {
    queueActiveDrawing();
    const session = dataOrThrow(await api!.createSession('Untitled drawing'));
    if (session) { activate(session); await refreshSessions(); }
  }, true); };
  const createLocalDrawing = async (title: string, scene: string) => {
    const created = dataOrThrow(await api!.createSession(title));
    if (!created) throw new Error('Could not create the drawing.');
    try {
      dataOrThrow(await api!.saveSession(created.id, scene));
      const saved = dataOrThrow(await api!.loadSession(created.id));
      if (!saved) throw new Error('Could not open the drawing.');
      return saved;
    } catch (error) {
      // Best-effort cleanup keeps a failed seed from leaving a blank drawing behind.
      try { dataOrThrow(await api!.deleteSession(created.id)); } catch { /* Preserve the original error. */ }
      throw error;
    }
  };
  const createSample = () => void action(async () => {
    activate(await createLocalDrawing('A little idea', sampleScene()));
    await refreshSessions();
  }, true);
  const createFromTemplate = async (name: string, sceneJSON: string): Promise<boolean> => {
    if (busy || !api) return false;
    setBusy(true);
    try {
      if (!(await flush())) throw new Error('Could not save changes to your current drawing. Try again before opening a template.');
      const drawing = await createLocalDrawing(name, sceneJSON);
      queueActiveDrawing();
      activate(drawing);
      setMobileSidebar(false);
      await refreshSessions().catch(showError);
      return true;
    } finally { setBusy(false); }
  };
  const select = (id: string) => { if (wizardTargetRef.current || id === active?.id || busy || !api) return; const previousId = active?.id; localStorage.setItem(ACTIVE_KEY, id); void action(async () => { try { if (!(await flush(true))) { if (previousId) localStorage.setItem(ACTIVE_KEY, previousId); return; } queueActiveDrawing(); const session = dataOrThrow(await api!.loadSession(id)); if (session) activate(session); else if (previousId) localStorage.setItem(ACTIVE_KEY, previousId); } catch (e) { if (previousId) localStorage.setItem(ACTIVE_KEY, previousId); throw e; } }); };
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
    updatePin(id, false);
    const list = dataOrThrow(await api!.listSessions()) || [];
    setSessions(list);
    if (typeof api!.listTags === 'function') setTags(dataOrThrow(await api!.listTags()) || []);
    if (active?.id === id) {
      if (list[0]) { const session = dataOrThrow(await api!.loadSession(list[0].id)); if (session) activate(session); }
      else { setActive(null); localStorage.removeItem(ACTIVE_KEY); }
    }
  }, true);
  const renderImage = async (json: string, format: 'png' | 'svg') => {
    const scene = JSON.parse(json) as Parameters<typeof exportToBlob>[0];
    const options = { ...scene, elements: (scene.elements || []).filter((element: { isDeleted: boolean }) => !element.isDeleted), files: scene.files || null, appState: { ...scene.appState, exportBackground: true, exportWithDarkMode: exportDark, viewBackgroundColor: exportDark ? '#121212' : '#ffffff' } };
    if (format === 'png') return exportToBlob({ ...options, mimeType: 'image/png' });
    const svg = await exportToSvg(options); return new Blob([new XMLSerializer().serializeToString(svg)], { type: 'image/svg+xml' });
  };
  const sync = async (id: string, accountId: string, mode: 'push' | 'pull', quiet = false, onSuccess?: () => void, background = false) => {
    const operation = { id, mode };
    setSyncing(operation);
    let destination: string | undefined;
    const markFailed = (key: string) => setFailedSyncs(previous => ({ ...previous, [id]: key }));
    try {
      if (!navigator.onLine) throw new Error('Connect to the internet to sync this drawing.');
      const current = dataOrThrow(await api!.loadSession(id));
      const freshAccounts = dataOrThrow(await api!.listAccounts()) || [];
      if (!current || current.location.accountId !== accountId) return;
      const state = storageState(current.location, freshAccounts);
      const vaultStatus = dataOrThrow(await api!.getVaultStatus());
      if (state === 'locked' || (current.location.encrypted && vaultStatus?.enabled && !vaultStatus.unlocked)) { setAccounts(freshAccounts); if (vaultStatus) setVault(vaultStatus); if (!background) throw Object.assign(new Error('Unlock drawchi.'), { code: 'locked' }); return; }
      if (state !== 'ok') { setAccounts(freshAccounts); return; }
      const syncKey = syncDestination(current.location);
      if (mode === 'push') destination = syncKey;
      let previewScene: Session | null = null;
      if (mode === 'push' && settings.previewFormat !== 'none') previewScene = current;
      const syncResult = await api!.syncSession(id, mode);
      if (!syncResult.ok && syncResult.code === 'locked' && background) { const status = dataOrThrow(await api!.getVaultStatus()); if (status) setVault(status); await refreshAccounts(); return; }
      if (!syncResult.ok && syncResult.code === 'auth_required') { if (destination) markFailed(destination); try { await refreshAccounts(); } catch { /* Keep the existing storage state if accounts cannot be refreshed. */ } return; }
      const result = remoteResult(syncResult, accountId);
      if (result) setFailedSyncs(previous => {
        if (previous[id] !== syncKey) return previous;
        const next = { ...previous };
        delete next[id];
        return next;
      });
      destination = undefined;
      if (result?.conflict) { if (!conflictShown.current.has(id)) { const info = result.conflict; setConflict(previous => { if (previous) return previous; conflictShown.current.add(id); return { id, info, title: current.title, accountId: current.location.accountId, provider: current.location.provider }; }); } await refreshSessions(); return; }
      conflictShown.current.delete(id);
      if (result) onSuccess?.();
      if (mode === 'pull') { const session = dataOrThrow(await api!.loadSession(id)); if (session) activate(session); }
      await refreshSessions();
      if (!quiet) setNotice({ text: mode === 'push' ? 'Drawing synced.' : 'Latest version pulled.', error: false });
      if (mode === 'push' && result?.meta.location.provider !== 'browser' && !result?.meta.location.encrypted && settings.previewFormat && settings.previewFormat !== 'none') {
        try {
          if (!previewScene) throw new Error('Drawing not found.');
          const blob = await renderImage(previewScene.sceneJSON, settings.previewFormat);
          const bytes = new Uint8Array(await blob.arrayBuffer()); let binary = ''; for (let i = 0; i < bytes.length; i += 0x8000) binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
          dataOrThrow(await api!.writePreview(id, settings.previewFormat, btoa(binary)));
        } catch { setBackgroundError('Drawing synced, but the preview image could not be saved.'); }
      }
    } catch (error) {
      if (destination) markFailed(destination);
      throw error;
    } finally { setSyncing(current => current === operation ? null : current); }
  };
  const push = () => {
    if (!active) return;
    const state = storageState(active.location, accounts);
    if (state === 'browser') { startWizard({ kind: 'drawing', id: active.id, title: active.title }); return; }
    if (!accountsAvailable) return;
    if (state === 'locked' || (active.location.encrypted && vault.enabled && !vault.unlocked)) { openUnlock(async () => { try { if (await flush(true)) await sync(active.id, active.location.accountId, 'push'); } catch (error) { showError(error); } }); return; }
    if (state === 'missing') { setModal('fix'); return; }
    if (state === 'invalid') { setSettingsAccountId(active.location.accountId); setModal('settings'); return; }
    if (state === 'needs_auth') { const account = accounts.find(a => a.id === active.location.accountId); void action(async () => { const connected = await connectGoogle(api!, account?.login, true); await refreshAccounts(); if (connected.id !== active.location.accountId) throw new Error('Please reconnect the Google account linked to this drawing.'); }); return; }
    if (active.syncStatus === 'conflict') { setConflict({ id: active.id, title: active.title, accountId: active.location.accountId, provider: active.location.provider, info: { remoteRev: '', remoteModifiedAt: '', remoteWebUrl: active.location.webUrl } }); return; }
    void action(() => sync(active.id, active.location.accountId, 'push'), true);
  };
  const importEntry = (entry: RemoteEntry) => { const work = async () => { if (entry.linkedSessionId) { const linked = dataOrThrow(await api!.loadSession(entry.linkedSessionId)); if (linked) activate(linked); return; } const session = remoteResult(await api!.importRemote(JSON.stringify(entry.location)), entry.location.accountId); if (session) { activate(session); await refreshSessions(); } }; if ((entry.location.encrypted || entry.name.endsWith('.enc')) && vault.enabled && !vault.unlocked) { openUnlock(async () => { if (await flush(true)) await work(); }); return; } void action(work, true); };
  const importPickedDrive = async (location: Location) => {
    const file = await pickGoogle('file', location.accountId);
    const encrypted = file.name.toLowerCase().endsWith('.excalidraw.enc');
    const work = async () => {
      const list = dataOrThrow(await api!.listSessions()) || [];
      const linked = list.find(s => s.location.provider === 'gdrive' && s.location.accountId === location.accountId && s.location.fileId === file.id);
      if (linked) {
        const session = dataOrThrow(await api!.loadSession(linked.id)); if (session) activate(session);
        if (linked.syncStatus === 'modified' || linked.syncStatus === 'conflict') await requestReplace(linked.id, async () => { await sync(linked.id, linked.location.accountId, 'pull'); });
        return;
      }
      const session = remoteResult(await api!.importRemote(JSON.stringify({ provider: 'gdrive', accountId: location.accountId, fileId: file.id, name: file.name, encrypted })), location.accountId);
      if (session) { activate(session); await refreshSessions(); }
    };
    if (encrypted && vault.enabled && !vault.unlocked) { openUnlock(work); return; }
    await work();
  };
  const exportDrawing = (format: 'json' | 'png' | 'svg' | 'copy') => void action(async () => {
    if (!active) return;
    const session = dataOrThrow(await api!.loadSession(active.id));
    if (!session) return;
    const blob = format === 'json' ? new Blob([session.sceneJSON], { type: 'application/json' }) : await renderImage(session.sceneJSON, format === 'svg' ? 'svg' : 'png');
    if (format === 'copy') { if (!navigator.clipboard?.write || typeof ClipboardItem === 'undefined') throw new Error('Copying images is not available in this browser.'); await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]); setNotice({ text: 'PNG copied to clipboard.', error: false }); return; }
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a'); link.href = url; link.download = `${session.title.replace(/[\\/:*?"<>|]/g, '-') || 'drawing'}.${format === 'json' ? 'excalidraw' : format}`; link.click(); setTimeout(() => URL.revokeObjectURL(url), 1000);
  }, true);

  // A reconnect drains all persisted modified sessions, not just the open canvas.
  // Re-read metadata before each push so a newly resolved conflict or edit is respected.
  const drainOfflineQueue = async () => {
    if (!api || !(await flush(true))) return;
    const list = dataOrThrow(await api.listSessions()) || [];
    const freshAccounts = dataOrThrow(await api.listAccounts()) || [];
    let count = 0;
    let failed = false;
    let nextDue = Infinity;
    for (const entry of list) {
      if (outsideWorkspaceRef.current) { setQueuePending(true); break; }
      if (!onlineRef.current || !navigator.onLine) break;
      if (entry.location.provider === 'browser' || !['modified', 'local'].includes(entry.syncStatus)) continue;
      const due = queueDue.current.get(entry.id) || 0;
      if (entry.id === active?.id) { const activeDue = (lastEditBySession.current.get(entry.id) || 0) + (settings.autoSyncDelaySec || 30) * 1000; if (activeDue > Date.now()) { nextDue = Math.min(nextDue, activeDue); continue; } }
      if (due > Date.now()) { nextDue = Math.min(nextDue, due); continue; }
      try {
        const current = dataOrThrow(await api.loadSession(entry.id));
        if (!current || current.location.provider === 'browser' || !['modified', 'local'].includes(current.syncStatus)) continue;
        if (storageState(current.location, freshAccounts) !== 'ok' || (current.location.encrypted && vault.enabled && !vault.unlocked)) continue;
        if (outsideWorkspaceRef.current) { setQueuePending(true); break; }
        await sync(current.id, current.location.accountId, 'push', true, () => { count++; }, true);
        queueDue.current.delete(current.id);
      } catch { failed = true; }
    }
    if (failed) setBackgroundError('Some drawings could not be synced. They will remain modified.');
    if (count) setNotice({ text: `Synced ${count} ${count === 1 ? 'drawing' : 'drawings'}.`, error: false });
    if (Number.isFinite(nextDue)) { if (queueWake.current) clearTimeout(queueWake.current); queueWake.current = setTimeout(() => setQueuePending(true), Math.max(0, nextDue - Date.now())); }
  };
  useEffect(() => { if (api && accountsLoaded && settings.autoSync && !queueStartup.current) { queueStartup.current = true; setQueuePending(true); } }, [api, accountsLoaded, settings.autoSync]);
  useEffect(() => () => { if (queueWake.current) clearTimeout(queueWake.current); }, []);
  useEffect(() => {
    if (!previousOnline.current && online && settings.autoSync) { queueRequested.current = true; setQueuePending(true); }
    previousOnline.current = online;
  }, [online, settings.autoSync]);
  useEffect(() => {
    if (outsideWorkspace || !queuePending || queueRunning.current || !api || !accountsLoaded || busy || !online) return;
    if (!settings.autoSync) { queueRequested.current = false; setQueuePending(false); return; }
    queueRunning.current = true;
    queueRequested.current = false;
    setQueuePending(false);
    setBusy(true);
    void drainOfflineQueue().catch(showError).finally(() => { queueRunning.current = false; setBusy(false); });
  }, [outsideWorkspace, queuePending, api, accountsLoaded, busy, online, settings.autoSync]);

  useEffect(() => {
    if (outsideWorkspace || !api || !active || !settings.autoSync || !accountsAvailable || storageState(active.location, accounts) !== 'ok' || (active.location.encrypted && vault.enabled && !vault.unlocked)) return;
    if (active.syncStatus === 'conflict') { if (!conflictShown.current.has(active.id)) { conflictShown.current.add(active.id); setConflict({ id: active.id, title: active.title, accountId: active.location.accountId, provider: active.location.provider, info: { remoteRev: '', remoteModifiedAt: '', remoteWebUrl: active.location.webUrl } }); } return; }
    if (!['modified', 'local'].includes(active.syncStatus) || !online || busy || syncing || queueRequested.current || queueRunning.current) return;
    const id = active.id; const accountId = active.location.accountId;
    const delay = Math.min((settings.autoSyncDelaySec || 30) * 1000 * 2 ** autoSyncFailures.current, 600000);
    const timeout = setTimeout(() => {
      lastEditAt.current = Date.now();
      void action(() => sync(id, accountId, 'push', true, undefined, true), true).then(ok => {
        if (ok) autoSyncFailures.current = 0;
        else autoSyncFailures.current = Math.min(autoSyncFailures.current + 1, 5);
      });
    }, Math.max(0, delay - (Date.now() - lastEditAt.current)));
    return () => clearTimeout(timeout);
  }, [outsideWorkspace, api, active?.id, active?.syncStatus, active?.location.accountId, active?.location.provider, active?.location.encrypted, settings.autoSync, settings.autoSyncDelaySec, online, busy, syncing, editSerial, accounts, accountsAvailable, vault]);

  const saveSceneCopy = async (title: string, scene: string) => {
    if (!api || !workspaceReady) throw new Error('Workspace is not ready.');
    if (!(await flush(true))) throw new Error('Could not save previous changes.');
    const created = dataOrThrow(await api.createSession(title));
    if (!created) throw new Error('Could not create a copy.');
    let saved: Session;
    try {
      dataOrThrow(await api.saveSession(created.id, scene));
      const loaded = dataOrThrow(await api.loadSession(created.id));
      if (!loaded) throw new Error('Could not open the copy.');
      saved = loaded;
    } catch (error) {
      try { dataOrThrow(await api.deleteSession(created.id)); } catch { /* Preserve the original error. */ }
      throw error;
    }
    await refreshSessions().catch(showError);
    activate(saved);
    openWorkspace();
  };

  const startLiveRoom = () => {
    if (!active || !collaborationAvailable()) return;
    void action(async () => {
      const source = dataOrThrow(await api!.loadSession(active.id));
      if (!source) throw new Error('Drawing not found.');
      if (new TextEncoder().encode(source.sceneJSON).byteLength >= ROOM_MAX_BYTES) throw new Error('This drawing is too large to start a live room. Try a smaller copy.');
      setHostedRoom({ invite: createRoom(), source });
    }, true);
  };

  if (hostedRoom || isRoomHash(shareHash)) {
    const source = hostedRoom?.source;
    const apply = source && api ? async (scene: string) => {
      if (otherTabs) throw new Error('Close other drawchi tabs before applying to the original, or save a copy.');
      const current = dataOrThrow(await api.loadSession(source.id));
      if (!current || current.updatedAt !== source.updatedAt || current.sceneJSON !== source.sceneJSON
        || JSON.stringify(current.location) !== JSON.stringify(source.location)) {
        throw new Error('The original drawing changed during this room. Save the result as a copy instead.');
      }
      const meta = dataOrThrow(await api.saveSession(source.id, scene));
      if (!meta) throw new Error('Could not save the original drawing.');
      activate({ ...meta, sceneJSON: scene });
      await refreshSessions().catch(showError);
      openWorkspace();
    } : undefined;
    return <LiveRoom
      key={hostedRoom?.invite.id ?? shareHash}
      room={hostedRoom?.invite ?? guestRoom} hostScene={source?.sceneJSON}
      theme={effectiveTheme} onExit={openWorkspace} onApply={apply}
      onSaveCopy={api && workspaceReady ? scene => saveSceneCopy(source ? `${source.title} (live session)` : 'Live room copy', scene) : undefined}
    />;
  }

  if (shareHash) return <SharedView key={shareHash} hash={shareHash} theme={effectiveTheme} ready={!!api && workspaceReady && !busy} engineError={!!wasmError} onRetry={wasm.retry} onOpen={openWorkspace} onSave={scene => saveSceneCopy('Shared snapshot', scene)}/>;
  if (wasmError) return <div className="state-screen"><div className="state-mark"><BrandGlyph size={46}/></div><div className="state-card"><AlertCircle size={26}/><h1>Couldn't start your workspace</h1><p>{wasmError}</p><p>Build the Go engine first, then try again.</p><code>make wasm</code><button className="button button-dark" onClick={() => wasm.retry()}>Try again</button></div></div>;
  if (!api) return <div className="state-screen"><div className="state-mark"><BrandGlyph size={46}/></div><LoaderCircle className="spin loading-spinner" size={27}/><p>Loading the drawchi engine… {typeof progress === 'number' ? `${Math.round(Math.max(0, Math.min(1, progress)) * 100)}%` : ''}</p>{typeof progress === 'number' && <progress className="engine-progress" max={1} value={Math.max(0, Math.min(1, progress))} aria-label="Loading the drawchi engine"/>}</div>;
  let initialData: Parameters<typeof Excalidraw>[0]['initialData'] = undefined;
  if (active) { try { initialData = JSON.parse(active.sceneJSON); } catch { initialData = undefined; } }
  const activeStorage = active ? storageState(active.location, accounts) : 'browser';
  const latestEdit = active ? latestGeneration.current.get(active.id) || 0 : 0;
  const localSavePending = !!active && latestEdit > (savedGeneration.current.get(active.id) || 0);
  const localSaveFailed = localSavePending && failedSaveGeneration === latestEdit;
  const localSaveLabel = !active ? '' : localSaveFailed ? 'Could not save on this device' : localSavePending ? 'Saving on this device…' : 'Saved on this device';
  let remoteSyncLabel = '';
  let remoteSyncFailed = false;
  if (active && active.location.provider !== 'browser') {
    const provider = active.location.provider === 'github' ? 'GitHub' : 'Google Drive';
    const locked = activeStorage === 'locked' || (active.location.encrypted && vault.enabled && !vault.unlocked);
    const remotePending = localSavePending || active.syncStatus !== 'synced';
    const failed = failedSyncs[active.id] === syncDestination(active.location);
    if (syncing?.id === active.id) remoteSyncLabel = syncing.mode === 'push' ? `Syncing to ${provider}…` : `Pulling from ${provider}…`;
    else if (active.syncStatus === 'conflict') remoteSyncLabel = `${provider} has a sync conflict`;
    else if (!online && (remotePending || failed)) remoteSyncLabel = `${provider} sync paused`;
    else if (!accountsAvailable) remoteSyncLabel = `Checking ${provider} connection…`;
    else if (locked) remoteSyncLabel = `Unlock to sync to ${provider}`;
    else if (activeStorage !== 'ok') remoteSyncLabel = `${provider} connection needs attention`;
    else if (failed) {
      remoteSyncLabel = `${provider} sync failed`;
      remoteSyncFailed = true;
    } else if (remotePending) remoteSyncLabel = `Changes not synced to ${provider}`;
    else remoteSyncLabel = `Saved to ${provider}`;
  }
  return <div className="app-shell">
    <div className={`sidebar-layer ${mobileSidebar ? 'mobile-open' : ''}`}><button className="sidebar-backdrop" aria-label="Close sidebar" onClick={() => setMobileSidebar(false)}/><Sidebar
      onTemplates={() => { setPaletteOpen(false); setModal('templates'); }}
      pinnedIds={pinnedIds} onTogglePin={id => updatePin(id, !pinnedIds.has(id))} api={api} thumbnails={thumbnails} backupReminder={sessions.some(s => s.location.provider === 'browser') && (!localStorage.getItem(LAST_BACKUP) || Date.now() - Date.parse(localStorage.getItem(LAST_BACKUP) || '') > 14 * 86400000)} onBackup={() => { setSettingsAccountId(null); setModal('settings'); }} sessions={sessions} tags={tags} filter={filter} onFilter={changeFilter} onEditTags={editTags} activeId={active?.id} groups={groups} collapsed={sidebarCollapsed && !mobileSidebar} busy={busy} backgroundError={backgroundError || (otherTabs ? 'drawchi is also open in another tab. Edit in one tab at a time, or changes in one can overwrite the other.' : '')} onToggle={() => { setSidebarCollapsed(true); setMobileSidebar(false); }} onNew={() => { setMobileSidebar(false); create(); }} onSelect={select} onRename={rename} onDelete={remove} onImport={importEntry} onImportDrive={location => void action(() => importPickedDrive(location), true)} onRefresh={refreshRemote} onRetryGroup={group => void retryLibraryGroup(group)} onPrepareGoogle={() => { void prepareGoogle().catch(() => {}); }} onReconnect={group => { if (group.status === 'locked') { openUnlock(); return; } if (group.status === 'missing') { setSettingsAccountId(null); setModal('settings'); return; } const account = accounts.find(a => a.id === group.location.accountId); if (group.location.provider === 'github') { setSettingsAccountId(account?.id || group.location.accountId); setModal('settings'); return; } void action(async () => { try { const connected = await connectGoogle(api, account?.login, true); await refreshAccounts(); await loadLibraryGroup(group, connected, libraryGeneration.current); } catch (e) { setGroups(previous => previous.map(item => item.key === group.key ? { ...item, status: 'auth', error: message(e) } : item)); } }); }} onSettings={() => { setSettingsAccountId(null); setModal('settings'); }}/></div>
    <main className="workspace" ref={workspaceRef} tabIndex={-1}>
      <TopBar
        active={active} storage={activeStorage} storageLoading={!accountsAvailable} online={online} busy={busy}
        localSaveLabel={localSaveLabel} localSavePending={localSavePending} remoteSyncLabel={remoteSyncLabel} remoteSyncFailed={remoteSyncFailed}
        onStartRoom={collaborationAvailable() ? startLiveRoom : undefined}
        onRetryLocalSave={localSaveFailed ? () => { void action(async () => { await flush(true); }); } : undefined}
        vault={vault} onVault={() => { if (!vault.unlocked) openUnlock(); else void action(async () => { const status = dataOrThrow(await api.lockVault()); if (status) { setVault(status); await refreshAccounts(); } }); }}
        tags={tags} tagFocus={tagFocus} onRename={rename} onSetTags={updateTags}
        onMenu={() => { if (window.matchMedia('(max-width: 600px)').matches) setMobileSidebar(x => !x); else setSidebarCollapsed(x => !x); }}
        onPush={push} onPull={() => { if (active) void action(() => requestReplace(active.id, () => sync(active.id, active.location.accountId, 'pull'))); }}
        onExport={exportDrawing} exportDark={exportDark} onExportDark={setExportDark}
        onSnapshotScene={async () => { if (!active || !(await flush(true))) throw new Error('Could not save drawing.'); const session = dataOrThrow(await api.loadSession(active.id)); if (!session) throw new Error('Drawing not found.'); return session.sceneJSON; }}
        onHistory={() => { if (active && vault.enabled && !vault.unlocked && (active.location.encrypted || activeStorage === 'locked')) openUnlock(async () => setHistoryOpen(true)); else setHistoryOpen(true); }}
        onSettings={() => setModal('settings')}
        onChangeLocation={() => { if (active) startWizard({ kind: 'drawing', id: active.id, title: active.title }); }}
        onMoveBrowser={() => { if (active) void action(async () => { dataOrThrow(await api.setLocation(active.id, JSON.stringify({ provider: 'browser' }))); await refreshSessions(); setNotice({ text: 'Drawing moved to this browser. The remote file was not deleted.', error: false }); }, true); }}
      />
      <div className={`canvas-wrap ${busy ? 'canvas-busy' : ''}`} onPointerDownCapture={markInteracted} onKeyDownCapture={markInteracted} onPasteCapture={markInteracted} onDropCapture={markInteracted} >{active ? <Excalidraw key={`${active.id}-${sceneKey}`} autoFocus initialData={initialData} theme={effectiveTheme} excalidrawAPI={setExcalidrawAPI} libraryReturnUrl={window.location.origin + import.meta.env.BASE_URL} onChange={(elements, appState, files) => { const signature = sceneSignature(elements, appState, files); if (shownScene.current?.key === `${active.id}-${sceneKey}` && shownScene.current.signature === signature) return; scheduleSave(active.id, `${active.id}-${sceneKey}`, serializeAsJSON(elements, appState, files, 'local'), signature); }}/> : <Welcome busy={busy} onStart={create} onSample={createSample}/>}</div>
      <div className="workspace-footer"><span><span className="online-dot"/> YOUR CREATIVE SPACE</span><span>MADE FOR IDEAS, BIG &amp; SMALL <span className="footer-spark"><BrandGlyph size={18}/></span></span></div>
    </main>
    {modal === 'settings' && <StorageSettings api={api} vault={vault} encrypted={!!active?.location.encrypted} onUnlock={() => openUnlock()} onVaultChanged={async status => { setVault(status); await refreshAccounts(); }} beforeTransfer={() => flush(true)} onBackedUp={() => setBackupVersion(n => n + 1)} onRestored={async () => { await refreshAccounts(); setSettings(dataOrThrow(await api.getSettings()) || DEFAULT_SETTINGS); const list = dataOrThrow(await api.listSessions()) || []; setSessions(list); const id = list.find(item => item.id === active?.id)?.id || list[0]?.id; if (id) { const session = dataOrThrow(await api.loadSession(id)); if (session) activate(session); } else { setActive(null); localStorage.removeItem(ACTIVE_KEY); }  await refreshSessions(); }} settings={settings} onSettings={async patch => { const next = dataOrThrow(await api.setSettings(JSON.stringify(patch))); if (next) setSettings(next); }} theme={theme} onTheme={setTheme} installAvailable={installAvailable} onInstall={() => { void promptInstall(); }} accounts={accounts} location={settings.defaultLocation} focusAccountId={settingsAccountId} onClose={() => { setSettingsAccountId(null); setModal(wizardSuspended ? (wizardTargetRef.current?.kind === 'default' ? 'default' : 'wizard') : null); setWizardSuspended(false); }} onAdd={() => { setSettingsAccountId(null); startWizard({ kind: 'default' }); }} onAccountsChanged={refreshAccounts} onDisconnect={disconnectAccount} onReconnect={async a => { if (a.provider === 'gdrive') { await connectGoogle(api, a.login, true); await refreshAccounts(); } }}/>}
    {wizardTarget && (modal === 'wizard' || modal === 'default' || wizardSuspended) && <div style={{ display: wizardSuspended ? 'none' : undefined }}><StorageWizard api={api} vault={vault} onUnlock={openUnlock} onSetupEncryption={() => { setSettingsAccountId(null); setWizardSuspended(true); setModal('settings'); requestAnimationFrame(() => document.getElementById('encryption-settings')?.scrollIntoView()); }} initialProvider={wizardTarget.kind === 'drawing' ? wizardProvider : undefined} accounts={accounts} title={wizardTarget.kind === 'drawing' ? wizardTarget.title : 'Untitled drawing'} defaultLocation={settings.defaultLocation} isDefault={wizardTarget.kind === 'default'} onClose={() => closeWizard(wizardTarget)} onAccountsChanged={refreshAccounts} onDisconnect={disconnectAccount} onComplete={async location => {
      const target = wizardTarget;
      const ensureCurrent = () => { if (wizardTargetRef.current !== target) throw new Error('Save was cancelled.'); };
      ensureCurrent();
      if (target.kind === 'default') {
        const next = remoteResult(await api.setSettings(JSON.stringify({ defaultLocation: location.provider === 'browser' ? null : location })), location.accountId || '');
        ensureCurrent(); if (next) setSettings(next); closeWizard(target); return;
      }
      const exists = async () => {
        ensureCurrent();
        const list = dataOrThrow(await api.listSessions()) || [];
        ensureCurrent();
        if (!list.some(item => item.id === target.id)) { closeWizard(target); setNotice({ text: 'This drawing no longer exists. Save was cancelled.', error: true }); throw new Error('Drawing no longer exists.'); }
      };
      await exists();
      if (!(await flush(true))) throw new Error('Could not save drawing changes.');
      await exists();
      dataOrThrow(await api.loadSession(target.id));
      ensureCurrent();
      remoteResult(await api.setLocation(target.id, JSON.stringify(location)), location.accountId || '');
      await exists();
      await refreshSessions(); ensureCurrent();
      closeWizard(target);
      if (location.provider !== 'browser') void action(() => sync(target.id, location.accountId || '', 'push'));
      else setNotice({ text: 'Drawing saved in this browser.', error: false });
    }}/></div>}
    {modal === 'fix' && active && <div className="modal-backdrop"><section className="modal storage-modal" role="dialog" aria-modal="true" aria-labelledby="fix-storage-title" onKeyDown={e => { if (e.key === 'Escape') setModal(null); }}><div className="modal-top"><span className="eyebrow">STORAGE NEEDS YOUR ATTENTION</span><button className="icon-button" aria-label="Close storage dialog" onClick={() => setModal(null)}><X size={19}/></button></div><h2 id="fix-storage-title" tabIndex={-1}>Fix storage</h2><p className="modal-intro">This drawing was linked to {active.location.label || (active.location.provider === 'github' ? 'GitHub' : 'Google Drive')} but that account isn't connected anymore.</p><div className="conflict-actions"><button onClick={() => { startWizard({ kind: 'drawing', id: active.id, title: active.title }, active.location.provider === 'gdrive' ? 'gdrive' : 'github'); }}><strong>Reconnect account</strong><small>Connect an account and choose where to save.</small></button><button onClick={() => { if (active) startWizard({ kind: 'drawing', id: active.id, title: active.title }); }}><strong>Choose another location</strong><small>Save this drawing somewhere else.</small></button><button onClick={() => void action(async () => { dataOrThrow(await api.setLocation(active.id, JSON.stringify({ provider: 'browser' }))); await refreshSessions(); setModal(null); }, true)}><strong>Keep it in this browser only</strong><small>Keep your drawing on this device.</small></button></div></section></div>}
    {historyOpen && active && <HistoryDrawer
      key={active.id} api={api} onLocked={openUnlock} session={active} theme={effectiveTheme}
      getCurrentScene={() => {
        if (!excalidrawAPI) throw new Error('The current drawing is still loading. Try again in a moment.');
        return serializeAsJSON(excalidrawAPI.getSceneElements(), excalidrawAPI.getAppState(), excalidrawAPI.getFiles(), 'local');
      }}
      onClose={() => setHistoryOpen(false)}
      onRestore={async revision => { await requestReplace(active.id, async () => { const session = dataOrThrow(await api.restoreRevision(active.id, revision)); if (session) { activate(session); await refreshSessions(); setHistoryOpen(false); setNotice({ text: 'Version restored. Sync to publish it.', error: false }); } }); }}
    />}
    {modal === 'templates' && <TemplatesDialog
      sourceTitle={active?.title}
      getCurrentScene={active ? () => {
        if (!excalidrawAPI) throw new Error('The current drawing is still loading. Try again in a moment.');
        return serializeAsJSON(excalidrawAPI.getSceneElements(), excalidrawAPI.getAppState(), excalidrawAPI.getFiles(), 'local');
      } : undefined}
      onCreateDrawing={createFromTemplate}
      onClose={() => setModal(null)}
    />}
    {paletteOpen && <CommandPalette api={api} pinnedDrawings={pinnedDrawings} onClose={() => setPaletteOpen(false)} onSelect={select} commands={[{ label: 'New session', run: create }, { label: 'Drawing templates', run: () => setModal('templates'), disabled: busy }, { label: 'Save to…', run: () => { if (active) startWizard({ kind: 'drawing', id: active.id, title: active.title }); }, disabled: !active }, { label: 'Sync', run: push, disabled: !active || storageState(active.location, accounts) !== 'ok' || !online }, { label: 'History', run: () => setHistoryOpen(true), disabled: !active || storageState(active.location, accounts) !== 'ok' || !online }, { label: 'Export SVG', run: () => exportDrawing('svg'), disabled: !active }, { label: 'Export PNG', run: () => exportDrawing('png'), disabled: !active }, { label: 'Toggle theme', run: () => setTheme(effectiveTheme === 'dark' ? 'light' : 'dark') }, { label: 'Back up everything', run: () => { setSettingsAccountId(null); setModal('settings'); } }]}/>}
    {replaceRequest && <div className="modal-backdrop replace-overlay"><section className="modal storage-modal" role="dialog" aria-modal="true" aria-labelledby="replace-title" onKeyDown={e => { if (e.key === 'Escape' && !busy) { e.stopPropagation(); setReplaceRequest(null); } }}><div className="modal-top"><span className="eyebrow">UNSYNCED CHANGES</span><button className="icon-button" disabled={busy} aria-label="Close confirmation" onClick={() => setReplaceRequest(null)}><X size={19}/></button></div><h2 id="replace-title">Replace your unsynced changes?</h2><p className="modal-intro">Your local changes haven't been synced. You can keep a copy before replacing them.</p><div className="conflict-actions"><button disabled={busy} onClick={() => void action(() => resolveReplace(false))}><strong>Replace</strong></button><button disabled={busy} onClick={() => void action(() => resolveReplace(true))}><strong>Keep a copy and replace</strong></button><button disabled={busy} onClick={() => setReplaceRequest(null)}><strong>Cancel</strong></button></div></section></div>}
    {unlockOpen && <UnlockDialog api={api} onCancel={() => { unlockWork.current = undefined; setUnlockOpen(false); }} onDone={status => { setVault(status); setUnlockOpen(false); const work = unlockWork.current; unlockWork.current = undefined; void (async () => { try { await refreshAccounts(); if (work) await work(); } catch (error) { showError(error); } })(); }}/>}
    {update && <div className="update-toast" role="status">A new version of drawchi is ready <button onClick={() => { void (async () => { if (await flush(true)) update(); })(); }}>Reload</button><button onClick={() => setUpdate(null)} aria-label="Dismiss update"><X size={16}/></button></div>}
    {conflict && <div className="modal-backdrop"><section className="modal storage-modal" role="dialog" aria-modal="true" aria-labelledby="conflict-title" onKeyDown={e => { if (e.key === 'Escape') setConflict(null); }}><div className="modal-top"><span className="eyebrow">SYNC NEEDS YOUR ATTENTION</span><button className="icon-button" onClick={() => setConflict(null)} aria-label="Close conflict dialog"><X size={19}/></button></div><h2 id="conflict-title">Two versions of this drawing</h2><p className="modal-intro">“{conflict.title}” has a newer version on {conflict.provider === 'github' ? 'GitHub' : 'Google Drive'}. Nothing has been overwritten. Choose which version to keep.</p><div className="review-location"><strong>Remote version</strong><span>{conflict.info.remoteModifiedAt ? `Modified ${new Date(conflict.info.remoteModifiedAt).toLocaleString()}` : 'Modification time unavailable'}</span>{conflict.info.remoteWebUrl && <a href={conflict.info.remoteWebUrl} target="_blank" rel="noreferrer">View remote drawing ↗</a>}</div>{conflict.id !== active?.id && <button className="button button-light" onClick={() => void action(async () => { const session = dataOrThrow(await api.loadSession(conflict.id)); if (session) activate(session); setConflict(null); }, true)}>Open it</button>}<div className="conflict-actions">{([['keepMine','Keep mine','Replace the remote version with this drawing.'],['takeTheirs','Use theirs','Replace this drawing with the remote version.'],['saveCopy','Keep both','Save a local copy of yours, then use theirs.']] as const).map(([choice,label,description]) => <button key={choice} disabled={busy} onClick={() => void action(async () => { const session = remoteResult(await api.resolveConflict(conflict.id, choice), conflict.accountId); setConflict(null); if (choice === 'saveCopy' && session) activate(session); else { const updated = dataOrThrow(await api.loadSession(conflict.id)); if (updated) activate(updated); } await refreshSessions(); setNotice({ text: 'Conflict resolved.', error: false }); }, true)}><strong>{label}</strong><small>{description}</small></button>)}</div></section></div>}
    {notice && <div className={`toast ${notice.error ? 'toast-error' : ''}`} role="status"><span>{notice.text}</span>{retry && <button className="reconnect-button" disabled={!googleReady} title={googleReady ? undefined : 'Loading Google…'} onClick={() => { const pendingRetry = retry; void action(async () => { await connectGoogle(api, accounts.find(a => a.id === pendingRetry.accountId)?.login, true); await refreshAccounts(); setRetry(null); await pendingRetry.work(); }, false, true); }}>Reconnect Google Drive</button>}<button onClick={() => { setNotice(null); setRetry(null); }} aria-label="Dismiss notification"><X size={16}/></button></div>}
  </div>;
}
