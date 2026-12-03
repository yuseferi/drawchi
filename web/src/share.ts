// Read-only board snapshots encoded in the URL fragment. The fragment never reaches
// the server, so a snapshot stays between whoever has the link.
//
// Format: #scene=v1.<codec>.<base64url>, codec = "gz" (gzip) or "raw".

export const SHARE_PREFIX = 'scene=';
export const SHARE_WARN_CHARS = 30000;
export const SHARE_MAX_CHARS = 1000000;

const MAX_SCENE_BYTES = 32 * 1024 * 1024;
const MAX_ELEMENTS = 50000;
const MAX_FILES = 1000;

function base64urlEncode(bytes: Uint8Array): string {
  let binary = '';
  for (let i = 0; i < bytes.length; i += 0x8000) binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function base64urlDecode(value: string): Uint8Array<ArrayBuffer> {
  if (!/^[A-Za-z0-9_-]*$/.test(value) || value.length % 4 === 1) throw new Error('Invalid share link encoding.');
  const base64 = value.replace(/-/g, '+').replace(/_/g, '/');
  const padded = base64 + '='.repeat((4 - (base64.length % 4)) % 4);
  const binary = atob(padded);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return bytes;
}

async function gzip(data: Uint8Array<ArrayBuffer>): Promise<Uint8Array<ArrayBuffer>> {
  const stream = new Blob([data]).stream().pipeThrough(new CompressionStream('gzip'));
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

async function gunzip(data: Uint8Array<ArrayBuffer>): Promise<Uint8Array<ArrayBuffer>> {
  const stream = new Blob([data]).stream().pipeThrough(new DecompressionStream('gzip'));
  const reader = stream.getReader();
  const chunks: Uint8Array<ArrayBuffer>[] = [];
  let total = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    total += value.byteLength;
    if (total > MAX_SCENE_BYTES) {
      await reader.cancel();
      throw new Error('This share link expands to too much data.');
    }
    chunks.push(value);
  }
  const out = new Uint8Array(total);
  let offset = 0;
  for (const chunk of chunks) { out.set(chunk, offset); offset += chunk.byteLength; }
  return out;
}

function normalizeScene(scene: string): string {
  const doc = JSON.parse(scene) as {
    type?: string; version?: number; source?: string; elements?: unknown;
    appState?: { viewBackgroundColor?: string; gridSize?: number | null }; files?: unknown;
  };
  if (doc?.type !== 'excalidraw' || !Array.isArray(doc.elements)) throw new Error('The share link does not contain a drawing.');
  if (doc.elements.length > MAX_ELEMENTS) throw new Error('This drawing has too many elements to share as a link.');
  for (const element of doc.elements) {
    if (!element || typeof element !== 'object' || Array.isArray(element)) throw new Error('The share link contains an invalid drawing element.');
  }
  const files = doc.files;
  if (files !== undefined && (!files || typeof files !== 'object' || Array.isArray(files))) throw new Error('The share link contains invalid files.');
  if (files && Object.keys(files).length > MAX_FILES) throw new Error('This drawing has too many files to share as a link.');
  const appState = doc.appState && typeof doc.appState === 'object' && !Array.isArray(doc.appState) ? doc.appState : {};
  return JSON.stringify({
    type: 'excalidraw',
    version: typeof doc.version === 'number' ? doc.version : 2,
    source: typeof doc.source === 'string' ? doc.source : 'drawchi',
    elements: doc.elements,
    appState: {
      viewBackgroundColor: typeof appState.viewBackgroundColor === 'string' ? appState.viewBackgroundColor : '#ffffff',
      gridSize: typeof appState.gridSize === 'number' ? appState.gridSize : null,
    },
    files: files ?? {},
  });
}

export function isShareHash(hash: string): boolean {
  return hash.replace(/^#/, '').startsWith(SHARE_PREFIX);
}

export async function encodeScene(sceneJSON: string): Promise<string> {
  const bytes = new TextEncoder().encode(normalizeScene(sceneJSON));
  if (bytes.length > MAX_SCENE_BYTES) throw new Error('This drawing is too large to share as a link.');
  let payload: Uint8Array<ArrayBuffer> = bytes;
  let codec = 'raw';
  if (typeof CompressionStream !== 'undefined') {
    try { payload = await gzip(bytes); codec = 'gz'; } catch { /* Fall back to an uncompressed link. */ }
  }
  return `${SHARE_PREFIX}v1.${codec}.${base64urlEncode(payload)}`;
}

export async function decodeScene(hash: string): Promise<string> {
  const value = hash.replace(/^#/, '');
  if (!value.startsWith(SHARE_PREFIX)) throw new Error('Not a drawchi share link.');
  if (value.length > SHARE_MAX_CHARS + 4096) throw new Error('This share link is too large to open.');
  const parts = value.slice(SHARE_PREFIX.length).split('.');
  if (parts.length !== 3 || parts[0] !== 'v1') throw new Error('Unsupported share link format.');
  const [, codec, payload] = parts;
  let bytes = base64urlDecode(payload);
  if (codec === 'gz') {
    if (typeof DecompressionStream === 'undefined') throw new Error('This browser cannot open compressed share links.');
    bytes = await gunzip(bytes);
  } else if (codec !== 'raw') {
    throw new Error('Unsupported share link encoding.');
  }
  return normalizeScene(new TextDecoder().decode(bytes));
}

export async function shareURL(sceneJSON: string): Promise<string> {
  const hash = await encodeScene(sceneJSON);
  return `${window.location.origin}${window.location.pathname}#${hash}`;
}