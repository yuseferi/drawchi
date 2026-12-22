import type { OrderedExcalidrawElement } from '@excalidraw/excalidraw/element/types';
import type { BinaryFiles, CollaboratorPointer } from '@excalidraw/excalidraw/types';

const PREFIX = '#room=';
const INVITE = /^#room=v1\.([a-f0-9]{32})\.([a-f0-9]{64})$/;
const RELAY_URL = import.meta.env?.VITE_COLLAB_RELAY_URL?.trim();
const IV_BYTES = 12;
const TAG_BYTES = 16;
const IMAGE_DATA_URL = /^data:image\/(?:svg\+xml|png|jpeg|gif|webp|bmp|x-icon|avif|jfif)(?:;[^,]*)?,/;
export const ROOM_MAX_BYTES = 5 * 1024 * 1024;

export type RoomInvite = { id: string; secret: string };
export type RoomMessage =
  | { type: 'scene' | 'snapshot'; elements: readonly OrderedExcalidrawElement[]; files: BinaryFiles; background?: string }
  | { type: 'cursor'; peer: string; pointer: CollaboratorPointer; button: 'up' | 'down' }
  | { type: 'presence'; peer: string; name: string; role: 'host' | 'guest' };

const PEER_ID = /^[a-f0-9-]{16,64}$/;
function validPeer(peer: unknown): peer is string {
  return typeof peer === 'string' && PEER_ID.test(peer);
}
function validName(name: unknown): name is string {
  return typeof name === 'string' && name.trim().length > 0 && name.length <= 40 && !/[\u0000-\u001f\u007f]/.test(name);
}

function relayURL(): URL {
  if (!RELAY_URL) throw new Error('Live rooms are not configured on this site.');
  const url = new URL(RELAY_URL);
  const loopback = ['localhost', '127.0.0.1', '[::1]'].includes(url.hostname);
  if ((url.protocol !== 'wss:' && !(url.protocol === 'ws:' && loopback && location.protocol === 'http:')) || url.username || url.password || url.search || url.hash) {
    throw new Error('Live rooms require a secure relay URL.');
  }
  return url;
}

export function collaborationAvailable(): boolean {
  try { return !!globalThis.crypto?.subtle && !!relayURL(); } catch { return false; }
}

export function isRoomHash(hash: string): boolean {
  return hash.startsWith(PREFIX);
}

export function roomFromHash(hash: string): RoomInvite | null {
  const match = INVITE.exec(hash);
  return match ? { id: match[1], secret: match[2] } : null;
}

function randomHex(bytes: number): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(bytes)), byte => byte.toString(16).padStart(2, '0')).join('');
}

export function createRoom(): RoomInvite {
  return { id: randomHex(16), secret: randomHex(32) };
}

export function roomInviteURL(room: RoomInvite): string {
  const url = new URL(import.meta.env.BASE_URL, window.location.origin);
  url.hash = `${PREFIX}v1.${room.id}.${room.secret}`;
  return url.href;
}

export function roomSocketURL(room: RoomInvite, role: 'host' | 'guest'): string {
  const url = relayURL();
  url.pathname = `${url.pathname.replace(/\/$/, '')}/rooms/${room.id}/${role}`;
  return url.href;
}

export function importRoomKey(room: RoomInvite): Promise<CryptoKey> {
  if (!globalThis.crypto?.subtle) throw new Error('Live rooms need a secure browser context.');
  const secret = Uint8Array.from(room.secret.match(/../g) ?? [], pair => Number.parseInt(pair, 16));
  return crypto.subtle.importKey('raw', secret, 'AES-GCM', false, ['encrypt', 'decrypt']);
}

function cipherParams(room: RoomInvite, iv: Uint8Array<ArrayBuffer>): AesGcmParams {
  return { name: 'AES-GCM', iv, additionalData: new TextEncoder().encode(`drawchi-room-v1:${room.id}`) };
}

export async function sealRoomMessage(room: RoomInvite, key: CryptoKey, message: RoomMessage): Promise<ArrayBuffer> {
  const plain = new TextEncoder().encode(JSON.stringify(message));
  if (plain.byteLength + IV_BYTES + TAG_BYTES > ROOM_MAX_BYTES) throw new Error('This room update is too large to send. Save a local copy to keep your changes.');
  const iv = crypto.getRandomValues(new Uint8Array(IV_BYTES));
  const encrypted = await crypto.subtle.encrypt(cipherParams(room, iv), key, plain);
  const frame = new Uint8Array(iv.byteLength + encrypted.byteLength);
  frame.set(iv);
  frame.set(new Uint8Array(encrypted), iv.byteLength);
  return frame.buffer;
}

export async function openRoomMessage(room: RoomInvite, key: CryptoKey, frame: ArrayBuffer): Promise<RoomMessage> {
  if (frame.byteLength <= IV_BYTES + TAG_BYTES || frame.byteLength > ROOM_MAX_BYTES) throw new Error('Invalid live room frame size.');
  const iv = new Uint8Array(frame.slice(0, IV_BYTES));
  const plain = await crypto.subtle.decrypt(cipherParams(room, iv), key, frame.slice(IV_BYTES));
  const data = JSON.parse(new TextDecoder().decode(plain)) as RoomMessage | null;
  if (data?.type === 'presence') {
    if (!validPeer(data.peer) || !validName(data.name) || (data.role !== 'host' && data.role !== 'guest')) throw new Error('Invalid live room presence.');
    return { type: 'presence', peer: data.peer, name: data.name.trim(), role: data.role };
  }
  if (data?.type === 'cursor') {
    if (!validPeer(data.peer) || !Number.isFinite(data.pointer?.x) || !Number.isFinite(data.pointer?.y)
      || (data.pointer.tool !== 'pointer' && data.pointer.tool !== 'laser') || (data.button !== 'up' && data.button !== 'down')) throw new Error('Invalid live room cursor.');
    return data;
  }
  if ((data?.type !== 'scene' && data?.type !== 'snapshot') || !Array.isArray(data.elements) || data.elements.length > 50_000
    || !data.files || typeof data.files !== 'object' || Array.isArray(data.files)
    || (data.background !== undefined && typeof data.background !== 'string')) throw new Error('Invalid live room scene.');
  for (const element of data.elements) {
    if (!element || typeof element.id !== 'string' || typeof element.type !== 'string'
      || !Number.isSafeInteger(element.version) || !Number.isSafeInteger(element.versionNonce)) throw new Error('Invalid live room element.');
  }
  const files = Object.entries(data.files);
  if (files.length > 1_000) throw new Error('This live room has too many images.');
  for (const [id, file] of files) {
    if (id === '__proto__' || id === 'constructor' || id === 'prototype' || file?.id !== id || typeof file.dataURL !== 'string'
      || !IMAGE_DATA_URL.test(file.dataURL)) throw new Error('Invalid live room image.');
  }
  return data;
}
