import { useEffect, useMemo, useRef, useState } from 'react';
import { CaptureUpdateAction, Excalidraw, reconcileElements, restoreElements, serializeAsJSON } from '@excalidraw/excalidraw';
import type { BinaryFiles, Collaborator, ExcalidrawImperativeAPI, SocketId } from '@excalidraw/excalidraw/types';
import type { OrderedExcalidrawElement } from '@excalidraw/excalidraw/element/types';
import BrandGlyph from './BrandGlyph';
import { importRoomKey, openRoomMessage, roomInviteURL, roomSocketURL, ROOM_MAX_BYTES, sealRoomMessage, type RoomInvite, type RoomMessage } from '../liveCollaboration';

type PointerMessage = Extract<RoomMessage, { type: 'cursor' }>;
type SceneMessage = Exclude<RoomMessage, PointerMessage | Extract<RoomMessage, { type: 'presence' }>>;
type RoomColor = { background: string; stroke: string };
type Participant = { peer: string; name: string; role: 'host' | 'guest'; color: RoomColor };
const NAME_KEY = 'goexcali_live_name';
const NAME_MAX = 40;
const CURSOR_COLORS: RoomColor[] = [
  { background: '#ffd8a8', stroke: '#d9480f' },
  { background: '#b2f2bb', stroke: '#2b8a3e' },
  { background: '#a5d8ff', stroke: '#1971c2' },
  { background: '#d0bfff', stroke: '#6741d9' },
  { background: '#ffc9c9', stroke: '#c92a2a' },
  { background: '#99e9f2', stroke: '#0c8599' },
  { background: '#ffec99', stroke: '#e67700' },
  { background: '#eebefa', stroke: '#9c36b5' },
];
const NAME_ADJECTIVES = ['Amber', 'Bold', 'Coral', 'Dusty', 'Eager', 'Fuzzy', 'Gentle', 'Happy', 'Indigo', 'Jolly', 'Kind', 'Lucky', 'Mellow', 'Nova', 'Quiet', 'Sunny', 'Tidy', 'Violet', 'Witty', 'Zesty'];
const NAME_ANIMALS = ['Badger', 'Crane', 'Dolphin', 'Eagle', 'Finch', 'Fox', 'Gecko', 'Heron', 'Koala', 'Lynx', 'Otter', 'Panda', 'Quail', 'Robin', 'Seal', 'Tiger', 'Wren', 'Yak'];
const fingerprint = (element: OrderedExcalidrawElement) => `${element.version}:${element.versionNonce}:${element.index}`;
const errorText = (error: unknown) => error instanceof Error ? error.message : 'The room connection failed.';

function randomPeerId(): string {
  return crypto.randomUUID();
}
function peerColor(peer: string): RoomColor {
  let hash = 0;
  for (const char of peer) hash = (hash * 31 + char.charCodeAt(0)) >>> 0;
  return CURSOR_COLORS[hash % CURSOR_COLORS.length];
}
function generatedName(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(2));
  return `${NAME_ADJECTIVES[bytes[0] % NAME_ADJECTIVES.length]} ${NAME_ANIMALS[bytes[1] % NAME_ANIMALS.length]}`;
}
function cleanName(value: string, fallback: string): string {
  return value.replace(/[\u0000-\u001f\u007f]/g, '').slice(0, NAME_MAX).trim() || fallback;
}
function storedName(): string {
  try {
    const saved = localStorage.getItem(NAME_KEY);
    if (saved) return cleanName(saved, generatedName());
  } catch { /* localStorage can be unavailable in private contexts. */ }
  const name = generatedName();
  try { localStorage.setItem(NAME_KEY, name); } catch { /* Best-effort persistence. */ }
  return name;
}

export default function LiveRoom({ room, hostScene, theme, onExit, onSaveCopy, onApply }: {
  room: RoomInvite | null;
  hostScene?: string;
  theme: 'light' | 'dark';
  onExit: () => void;
  onSaveCopy?: (scene: string) => Promise<void>;
  onApply?: (scene: string) => Promise<void>;
}) {
  const host = hostScene !== undefined;
  const initialData = useMemo(() => {
    if (!hostScene) return undefined;
    try {
      const scene = JSON.parse(hostScene);
      return scene?.type === 'excalidraw' && Array.isArray(scene.elements) ? { ...scene, scrollToContent: true } : undefined;
    } catch { return undefined; }
  }, [hostScene]);
  const canOpen = !!room && (!host || !!initialData);
  const [editor, setEditor] = useState<ExcalidrawImperativeAPI | null>(null);
  const [phase, setPhase] = useState<'connecting' | 'waiting' | 'live' | 'ending' | 'ended'>('connecting');
  const [hasDraft, setHasDraft] = useState(host && canOpen);
  const [error, setError] = useState(!room ? 'This live-room invite is invalid.' : canOpen ? '' : 'Could not read the original drawing.');
  const [saving, setSaving] = useState(false);
  const [copyStatus, setCopyStatus] = useState('');
  const [showLink, setShowLink] = useState(false);
  const peer = useRef(randomPeerId()).current;
  const selfColor = peerColor(peer);
  const [displayName, setDisplayName] = useState(storedName);
  const nameRef = useRef(displayName);
  const [participants, setParticipants] = useState<Participant[]>([]);
  const controls = useRef<{ end: () => void; pointer: (message: Omit<PointerMessage, 'type' | 'peer'>) => void; rename: (name: string) => void } | null>(null);

  const updateName = (value: string) => {
    const next = value.replace(/[\u0000-\u001f\u007f]/g, '').slice(0, NAME_MAX);
    setDisplayName(next);
    try { localStorage.setItem(NAME_KEY, next); } catch { /* Best-effort persistence. */ }
    const cleaned = cleanName(next, host ? 'Host' : 'Participant');
    if (nameRef.current !== cleaned) {
      nameRef.current = cleaned;
      controls.current?.rename(cleaned);
    }
  };
  const finishNameEdit = () => {
    const cleaned = cleanName(displayName, host ? 'Host' : 'Participant');
    if (cleaned !== displayName) {
      setDisplayName(cleaned);
      try { localStorage.setItem(NAME_KEY, cleaned); } catch { /* Best-effort persistence. */ }
    }
    nameRef.current = cleaned;
    controls.current?.rename(cleaned);
  };

  useEffect(() => {
    if (!room || !editor) return;
    let available = true;
    let ready = false;
    let initialized = host;
    let ending = false;
    let socket: WebSocket | undefined;
    let key: CryptoKey;
    let tick: ReturnType<typeof setTimeout> | undefined;
    let timeout: ReturnType<typeof setTimeout> | undefined;
    let finishTimer: ReturnType<typeof setTimeout> | undefined;
    let sending = Promise.resolve();
    let receiving = Promise.resolve();
    let outgoingCount = 0;
    let queuedBytes = 0;
    let pendingBytes = 0;
    let pending: SceneMessage[] = [];
    let snapshots = 0;
    let lastPointer = 0;
    const sent = new Map<string, string>();
    const filesSent = new Set<string>();
    const collaborators = new Map<SocketId, Collaborator>();
    const cursorTimers = new Map<SocketId, ReturnType<typeof setTimeout>>();
    const participantMap = new Map<string, Participant>();
    let background: string | undefined;
    setParticipants([]);

    const fail = (message: string) => {
      if (!available) return;
      setError(message);
      if (socket && socket.readyState < WebSocket.CLOSING) socket.close();
      else if (!socket) setPhase('ended');
    };
    const send = (message: RoomMessage) => {
      if (!ready || socket?.readyState !== WebSocket.OPEN) return;
      if (message.type === 'cursor' && outgoingCount > 0) return;
      if (outgoingCount >= 16) { fail('The connection could not keep up. You can save the current canvas as a copy.'); return; }
      outgoingCount++;
      sending = sending.then(async () => {
        const frame = await sealRoomMessage(room, key, message);
        if (!available) return;
        if (socket?.readyState !== WebSocket.OPEN) throw new Error('The room closed before all changes could be shared.');
        if (socket.bufferedAmount + frame.byteLength > ROOM_MAX_BYTES * 2) throw new Error('The connection could not keep up.');
        socket.send(frame);
      }).catch(error => fail(errorText(error))).finally(() => { outgoingCount--; });
    };
    const publishParticipants = () => setParticipants([...participantMap.values()].sort((left, right) => left.name.localeCompare(right.name)));
    const sendPresence = () => send({ type: 'presence', peer, name: nameRef.current, role: host ? 'host' : 'guest' });

    const sendScene = (snapshot = false) => {
      if (!ready || !initialized || socket?.readyState !== WebSocket.OPEN || editor.getAppState().isLoading) return;
      const elements = editor.getSceneElementsIncludingDeleted() as readonly OrderedExcalidrawElement[];
      const changed = snapshot ? elements : elements.filter(element => sent.get(element.id) !== fingerprint(element));
      const files = Object.fromEntries(Object.entries(editor.getFiles()).filter(([id]) => snapshot || !filesSent.has(id))) as BinaryFiles;
      const color = host ? editor.getAppState().viewBackgroundColor : undefined;
      if (!snapshot && !changed.length && !Object.keys(files).length && background === color) return;
      for (const element of changed) sent.set(element.id, fingerprint(element));
      for (const id of Object.keys(files)) filesSent.add(id);
      background = color;
      send({ type: snapshot ? 'snapshot' : 'scene', elements: structuredClone(changed), files, background: color });
    };

    const editing = () => {
      const state = editor.getAppState();
      return state.editingTextElement || state.resizingElement || state.newElement || state.selectedElementsAreBeingDragged;
    };

    const applyPending = (final = false) => {
      if (editor.getAppState().isLoading || (!final && editing())) return;
      if (!initialized && !pending.some(message => message.type === 'snapshot')) return;
      if (!pending.length) return;
      if (initialized && !ending) sendScene(); // Publish any unsent local edit before acknowledging the merge.
      let elements = editor.getSceneElementsIncludingDeleted() as readonly OrderedExcalidrawElement[];
      let color: string | undefined;
      const newFiles: BinaryFiles = {};
      for (const message of pending) {
        // Excalidraw brands received elements for reconciliation; restoration normalizes their shape.
        const restored = restoreElements(message.elements, null) as unknown as Parameters<typeof reconcileElements>[1];
        elements = reconcileElements(elements, restored, editor.getAppState());
        if (!host && message.background) color = message.background;
        Object.assign(newFiles, message.files);
      }
      pending = [];
      pendingBytes = 0;
      for (const element of elements) sent.set(element.id, fingerprint(element));
      for (const id of Object.keys(newFiles)) filesSent.add(id);
      editor.addFiles(Object.values(newFiles));
      editor.updateScene({ elements, appState: color ? { viewBackgroundColor: color } : undefined, captureUpdate: CaptureUpdateAction.NEVER });
      if (!initialized) {
        initialized = true;
        clearTimeout(timeout);
        editor.scrollToContent();
        setHasDraft(true);
        if (!ending) setPhase('live');
      }
    };

    const schedule = () => {
      if (tick || ending || !available) return;
      tick = setTimeout(() => {
        tick = undefined;
        try {
          applyPending();
          if (!ready) return;
          sendScene();
          if (snapshots && !editor.getAppState().isLoading) { snapshots = 0; sendScene(true); }
          else if (snapshots || pending.length) schedule();
        } catch (error) { fail(errorText(error)); }
      }, 100);
    };
    const unsubscribe = editor.onChange(schedule);
    timeout = setTimeout(() => {
      if (!ready || !initialized) fail('Could not open this room. The invite may be invalid or the host may have left.');
    }, 15_000);

    const receive = (event: MessageEvent) => {
      if (typeof event.data === 'string') {
        let type: string | undefined;
        try { type = JSON.parse(event.data)?.type; } catch { return; }
        if (type === 'ready') { ready = true; if (initialized) clearTimeout(timeout); setPhase(host ? 'live' : 'waiting'); sendPresence(); schedule(); }
        if (type === 'peer-joined' && host) { snapshots++; sendPresence(); schedule(); }
        return;
      }
      if (!(event.data instanceof ArrayBuffer)) return;
      const frame = event.data;
      if (queuedBytes + pendingBytes + frame.byteLength > ROOM_MAX_BYTES * 3) {
        fail('The room received more changes than this browser could keep up with. Review your copy before saving.');
        return;
      }
      queuedBytes += frame.byteLength;
      receiving = receiving.then(async () => {
        const message = await openRoomMessage(room, key, frame);
        if (!available) return;
        if (message.type === 'presence') {
          if (ending || message.peer === peer) return;
          const seen = participantMap.has(message.peer);
          const participant: Participant = { peer: message.peer, name: message.name, role: message.role, color: peerColor(message.peer) };
          participantMap.set(message.peer, participant);
          publishParticipants();
          const id = message.peer as SocketId;
          const collaborator = collaborators.get(id);
          if (collaborator) {
            collaborators.set(id, { ...collaborator, username: participant.name, color: participant.color });
            editor.updateScene({ collaborators, captureUpdate: CaptureUpdateAction.NEVER });
          }
          if (!seen) sendPresence();
          return;
        }
        if (message.type !== 'cursor') {
          pending.push(message);
          pendingBytes += frame.byteLength;
          schedule();
          return;
        }
        if (ending || !initialized) return;
        const id = message.peer as SocketId;
        if (!collaborators.has(id) && collaborators.size >= 8) return;
        const participant = participantMap.get(message.peer);
        collaborators.set(id, { pointer: message.pointer, button: message.button, username: participant?.name ?? 'Participant', color: participant?.color ?? peerColor(message.peer), id, socketId: id });
        editor.updateScene({ collaborators, captureUpdate: CaptureUpdateAction.NEVER });
        clearTimeout(cursorTimers.get(id));
        cursorTimers.set(id, setTimeout(() => {
          collaborators.delete(id);
          cursorTimers.delete(id);
          if (available) editor.updateScene({ collaborators, captureUpdate: CaptureUpdateAction.NEVER });
        }, 5000));
      }).catch(() => {
        if (available) setError(current => current || 'Ignored an invalid message from another participant.');
      }).finally(() => { queuedBytes -= frame.byteLength; });
    };

    const finish = () => {
      ending = true;
      ready = false;
      clearTimeout(tick);
      clearTimeout(timeout);
      void receiving.then(() => {
        if (!available) return;
        const complete = () => {
          if (!available) return;
          if (editor.getAppState().isLoading) { finishTimer = setTimeout(complete, 100); return; }
          try { applyPending(true); } catch (error) { setError(errorText(error)); }
          collaborators.clear();
          editor.updateScene({ collaborators, captureUpdate: CaptureUpdateAction.NEVER });
          setPhase('ended');
        };
        complete();
      });
    };
    controls.current = {
      end: () => {
        if (ending) return;
        sendScene();
        ending = true;
        setPhase('ending');
        void sending.then(() => socket?.close(1000));
      },
      pointer: ({ pointer, button }) => {
        const now = performance.now();
        if (!initialized || ending || now - lastPointer < 50) return;
        lastPointer = now;
        send({ type: 'cursor', peer, pointer, button });
      },
      rename: name => {
        nameRef.current = name;
        sendPresence();
      },
    };

    void (async () => {
      try {
        key = await importRoomKey(room);
        if (!available) return;
        socket = new WebSocket(roomSocketURL(room, host ? 'host' : 'guest'));
        socket.binaryType = 'arraybuffer';
        socket.onmessage = receive;
        socket.onerror = () => { if (available) setError('The room connection failed. The room may no longer be available.'); };
        socket.onclose = event => {
          if (available && event.code !== 1000 && event.code !== 4001) {
            setError(current => current || 'The room connection closed unexpectedly. Review your copy before saving.');
          }
          finish();
        };
      } catch (error) { fail(errorText(error)); }
    })();
    return () => {
      available = false;
      clearTimeout(timeout);
      clearTimeout(tick);
      clearTimeout(finishTimer);
      for (const timer of cursorTimers.values()) clearTimeout(timer);
      unsubscribe();
      controls.current = null;
      socket?.close();
    };
  }, [editor, host, room]);

  useEffect(() => {
    if (!hasDraft) return;
    const protect = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = ''; };
    window.addEventListener('beforeunload', protect);
    return () => window.removeEventListener('beforeunload', protect);
  }, [hasDraft]);

  const copyInvite = async () => {
    if (!room) return;
    try {
      await navigator.clipboard.writeText(roomInviteURL(room));
      setCopyStatus('Invite link copied.');
    } catch { setShowLink(true); }
  };
  const keep = async (save: (scene: string) => Promise<void>) => {
    if (!editor || saving) return;
    setSaving(true);
    setError('');
    try { await save(serializeAsJSON(editor.getSceneElements(), editor.getAppState(), editor.getFiles(), 'local')); }
    catch (error) { setError(errorText(error)); }
    finally { setSaving(false); }
  };
  const status = phase === 'live' ? 'Live room connected' : phase === 'ended' ? 'Room ended' : phase === 'ending' ? 'Ending room…' : phase === 'waiting' ? 'Waiting for the host’s drawing…' : 'Connecting to the room…';
  return <div className="shared-view live-room">
    <header className="shared-header">
      <div className="shared-identity"><span className="shared-brand" aria-hidden="true"><BrandGlyph size={22}/></span><div><span className="eyebrow">DRAWCHI / COLLABORATION</span><h1>Live room</h1></div></div>
      <div className="shared-actions">
        {phase !== 'live' && phase !== 'ending' && <button className="button button-light" disabled={saving} onClick={() => { if (!hasDraft || window.confirm('Leave without saving this room’s canvas?')) onExit(); }}>Back to workspace</button>}
        {host && phase === 'live' && <button className="button button-light" onClick={() => void copyInvite()}>Copy invite link</button>}
        {phase === 'live' && <button className="button button-dark" onClick={() => controls.current?.end()}>{host ? 'End live session' : 'Leave live session'}</button>}
        {hasDraft && phase === 'ended' && <>
          <button className="button button-light" disabled={!onSaveCopy || saving} onClick={() => onSaveCopy && void keep(onSaveCopy)}>Save a copy</button>
          {onApply && <button className="button button-dark" disabled={saving} onClick={() => void keep(onApply)}>Apply to original</button>}
        </>}
      </div>
    </header>
    {canOpen && <div className="shared-caption live-room-caption">
      <span role="status">{status} {copyStatus}</span>
      <div className="live-room-people" aria-label="People in this room">
        <label className="live-room-chip live-room-you" title="Change how your name appears to others">
          <i style={{ background: selfColor.stroke }} aria-hidden="true"/>
          <span className="sr-only">Your display name</span>
          <input aria-label="Your display name" maxLength={NAME_MAX} value={displayName} disabled={phase === 'ended' || phase === 'ending'} onChange={event => updateName(event.target.value)} onBlur={finishNameEdit}/>
        </label>
        {participants.map(participant => <span className="live-room-chip" key={participant.peer} title={participant.role === 'host' ? 'Host' : 'Guest'}><i style={{ background: participant.color.stroke }} aria-hidden="true"/>{participant.name}{participant.role === 'host' ? ' · host' : ''}</span>)}
      </div>
      <span>{phase === 'ended' ? 'Review the final canvas before keeping it.' : 'Anyone with an invite can edit. Room edits stay separate from saved drawings.'}</span>
    </div>}
    {showLink && room && phase === 'live' && <label className="live-room-link">Invite link <input autoFocus readOnly value={roomInviteURL(room)} onFocus={event => event.currentTarget.select()}/></label>}
    {error && <div className="shared-save-error" role="alert">{error}</div>}
    {canOpen && <main className="shared-canvas" aria-label="Live room canvas">
      <Excalidraw initialData={initialData} theme={theme} viewModeEnabled={phase !== 'live'} excalidrawAPI={setEditor}
        onPointerUpdate={event => controls.current?.pointer(event)} validateEmbeddable={() => false} />
    </main>}
  </div>;
}
