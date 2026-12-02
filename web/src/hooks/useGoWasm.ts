import { useCallback, useEffect, useState } from 'react';
import type { DrawchiAPI } from '../types/drawchi';

declare const __DRAWCHI_WASM_SIZE__: number;

let loading: Promise<DrawchiAPI> | undefined;
let downloadProgress = 0;
const progressListeners = new Set<(progress: number) => void>();

function updateProgress(progress: number) {
  downloadProgress = progress;
  for (const listener of progressListeners) listener(progress);
}

function trackDownload(response: Response): Response {
  // Fetch exposes decoded bytes, so use the built Wasm's uncompressed size.
  // With a stale service worker this may differ; clamp until the stream ends.
  const length = __DRAWCHI_WASM_SIZE__ || (response.headers.has('content-encoding') ? 0 : Number(response.headers.get('content-length')));
  if (!response.body) return response;
  const reader = response.body.getReader();
  let received = 0;
  const body = new ReadableStream<Uint8Array>({
    async pull(controller) {
      try {
        const { done, value } = await reader.read();
        if (done) {
          updateProgress(1);
          controller.close();
        } else {
          received += value.byteLength;
          if (length > 0) updateProgress(Math.min(received / length, 0.999));
          controller.enqueue(value);
        }
      } catch (error) {
        controller.error(error);
      }
    },
    cancel(reason) { return reader.cancel(reason); },
  });
  return new Response(body, { status: response.status, statusText: response.statusText, headers: response.headers });
}

function loadWasm(): Promise<DrawchiAPI> {
  if (window.drawchi) { updateProgress(1); return Promise.resolve(window.drawchi); }
  if (loading) return loading;
  const attempt = (async () => {
    if (!window.Go) {
      await new Promise<void>((resolve, reject) => {
        const script = document.createElement('script');
        script.src = `${import.meta.env.BASE_URL}wasm_exec.js`;
        script.onload = () => resolve();
        script.onerror = () => { script.remove(); reject(new Error('Could not load wasm_exec.js.')); };
        document.head.appendChild(script);
      });
    }
    const go = new window.Go();
    const url = `${import.meta.env.BASE_URL}drawchi.wasm`;
    const response = await fetch(url, { credentials: 'same-origin' });
    if (!response.ok) throw new Error(`Could not load drawchi.wasm (${response.status}).`);
    const trackedResponse = trackDownload(response);
    let instance: WebAssembly.Instance;
    if (typeof WebAssembly.instantiateStreaming === 'function' && /^application\/wasm(?:\s*;|$)/i.test(response.headers.get('content-type') ?? '')) {
      ({ instance } = await WebAssembly.instantiateStreaming(trackedResponse, go.importObject));
    } else {
      ({ instance } = await WebAssembly.instantiate(await trackedResponse.arrayBuffer(), go.importObject));
    }
    updateProgress(1);
    let runError: unknown;
    void go.run(instance).catch((error: unknown) => { runError = error; });
    for (let i = 0; i < 200; i++) {
      if (window.drawchi) return window.drawchi;
      if (runError) throw runError;
      await new Promise((resolve) => setTimeout(resolve, 50));
    }
    throw new Error('The Go engine did not become ready.');
  })();
  loading = attempt;
  // A transient failure (offline, stale service worker) must not poison later
  // retries in this tab; the error screen can offer a retry without a reload.
  attempt.catch(() => { if (loading === attempt) loading = undefined; });
  return attempt;
}

export function useGoWasm() {
  const [attempt, setAttempt] = useState(0);
  const [state, setState] = useState<{ api?: DrawchiAPI; error?: string; progress: number }>({ progress: downloadProgress });
  useEffect(() => {
    let mounted = true;
    const onProgress = (progress: number) => { if (mounted) setState((state) => ({ ...state, progress })); };
    progressListeners.add(onProgress);
    onProgress(downloadProgress);
    setState((state) => ({ ...state, error: undefined }));
    loadWasm().then((api) => { if (mounted) setState((state) => ({ ...state, api })); }).catch((error: unknown) => {
      if (mounted) setState((state) => ({ ...state, error: error instanceof Error ? error.message : String(error) }));
    });
    return () => { mounted = false; progressListeners.delete(onProgress); };
  }, [attempt]);
  // The loader clears its cached promise on failure, so a retry can run in place
  // instead of forcing a full page reload.
  const retry = useCallback(() => {
    setState((state) => ({ ...state, error: undefined, progress: downloadProgress }));
    setAttempt((n) => n + 1);
  }, []);
  return { ...state, retry };
}
