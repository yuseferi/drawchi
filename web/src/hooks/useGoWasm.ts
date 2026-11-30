import { useEffect, useState } from 'react';
import type { DrawvaultAPI } from '../types/drawvault';

declare const __DRAWVAULT_WASM_SIZE__: number;

let loading: Promise<DrawvaultAPI> | undefined;
let downloadProgress = 0;
const progressListeners = new Set<(progress: number) => void>();

function updateProgress(progress: number) {
  downloadProgress = progress;
  for (const listener of progressListeners) listener(progress);
}

function trackDownload(response: Response): Response {
  // Fetch exposes decoded bytes, so use the built Wasm's uncompressed size.
  // With a stale service worker this may differ; clamp until the stream ends.
  const length = __DRAWVAULT_WASM_SIZE__ || (response.headers.has('content-encoding') ? 0 : Number(response.headers.get('content-length')));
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

function loadWasm(): Promise<DrawvaultAPI> {
  if (window.drawvault) { updateProgress(1); return Promise.resolve(window.drawvault); }
  if (loading) return loading;
  loading = (async () => {
    if (!window.Go) {
      await new Promise<void>((resolve, reject) => {
        const script = document.createElement('script');
        script.src = `${import.meta.env.BASE_URL}wasm_exec.js`;
        script.onload = () => resolve();
        script.onerror = () => reject(new Error('Could not load wasm_exec.js.'));
        document.head.appendChild(script);
      });
    }
    const go = new window.Go();
    const url = `${import.meta.env.BASE_URL}drawvault.wasm`;
    const response = await fetch(url, { credentials: 'same-origin' });
    if (!response.ok) throw new Error(`Could not load drawvault.wasm (${response.status}).`);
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
      if (window.drawvault) return window.drawvault;
      if (runError) throw runError;
      await new Promise((resolve) => setTimeout(resolve, 50));
    }
    throw new Error('The Go engine did not become ready.');
  })();
  return loading;
}

export function useGoWasm() {
  const [state, setState] = useState<{ api?: DrawvaultAPI; error?: string; progress: number }>({ progress: downloadProgress });
  useEffect(() => {
    let mounted = true;
    const onProgress = (progress: number) => { if (mounted) setState((state) => ({ ...state, progress })); };
    progressListeners.add(onProgress);
    onProgress(downloadProgress);
    loadWasm().then((api) => { if (mounted) setState((state) => ({ ...state, api })); }).catch((error: unknown) => {
      if (mounted) setState((state) => ({ ...state, error: error instanceof Error ? error.message : String(error) }));
    });
    return () => { mounted = false; progressListeners.delete(onProgress); };
  }, []);
  return state;
}
