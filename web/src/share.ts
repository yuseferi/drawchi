// Read-only board snapshots encoded in the URL fragment. The fragment never reaches
// the server, so a snapshot stays between whoever has the link.
//
// Format: #scene=v1.<codec>.<base64url>, codec = "gz" (gzip) or "raw".

export const SHARE_PREFIX = 'scene=';
export const SHARE_WARN_CHARS = 30000;
export const SHARE_MAX_CHARS = 1000000;

function base64urlEncode(bytes: Uint8Array): string {
  let binary = '';
  for (let i = 0; i < bytes.length; i += 0x8000) binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function base64urlDecode(value: string): Uint8Array<ArrayBuffer> {
  const base64 = value.replace(/-/g, '+').replace(/_/g, '/');
  const padded = base64 + '==='.slice((base64.length + 3) % 4);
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
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

export function isShareHash(hash: string): boolean {
  return hash.replace(/^#/, '').startsWith(SHARE_PREFIX);
}

export async function encodeScene(sceneJSON: string): Promise<string> {
  // Keep the drawing and its files, but drop local editor state (selection,
  // collaborators, scroll) so a snapshot doesn't leak or depend on it.
  const doc = JSON.parse(sceneJSON) as { type?: string; version?: number; source?: string; elements?: unknown; appState?: { viewBackgroundColor?: string; gridSize?: number | null }; files?: unknown };
  if (doc?.type !== 'excalidraw' || !Array.isArray(doc.elements)) throw new Error('Not a drawchi drawing.');
  const snapshot = {
    type: 'excalidraw',
    version: doc.version ?? 2,
    source: doc.source ?? 'drawchi',
    elements: doc.elements,
    appState: { viewBackgroundColor: doc.appState?.viewBackgroundColor ?? '#ffffff', gridSize: doc.appState?.gridSize ?? null },
    files: doc.files ?? {},
  };
  const bytes = new TextEncoder().encode(JSON.stringify(snapshot));
  const canGzip = typeof CompressionStream !== 'undefined';
  const payload = canGzip ? await gzip(bytes) : bytes;
  return `${SHARE_PREFIX}v1.${canGzip ? 'gz' : 'raw'}.${base64urlEncode(payload)}`;
}

export async function decodeScene(hash: string): Promise<string> {
  const value = hash.replace(/^#/, '');
  if (!value.startsWith(SHARE_PREFIX)) throw new Error('Not a drawchi share link.');
  if (value.length > SHARE_MAX_CHARS * 2) throw new Error('This share link is too large to open.');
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
  const scene = new TextDecoder().decode(bytes);
  const doc = JSON.parse(scene) as { type?: string; elements?: unknown };
  if (doc?.type !== 'excalidraw' || !Array.isArray(doc.elements)) throw new Error('The share link does not contain a drawing.');
  return scene;
}

export async function shareURL(sceneJSON: string): Promise<string> {
  const hash = await encodeScene(sceneJSON);
  return `${window.location.origin}${window.location.pathname}${window.location.search}#${hash}`;
}