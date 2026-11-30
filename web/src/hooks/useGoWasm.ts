import { useEffect, useState } from 'react';
import type { DrawvaultAPI } from '../types/drawvault';

let loading: Promise<DrawvaultAPI> | undefined;

function loadWasm(): Promise<DrawvaultAPI> {
  if (window.drawvault) return Promise.resolve(window.drawvault);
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
    const response = await fetch(url);
    if (!response.ok) throw new Error(`Could not load drawvault.wasm (${response.status}).`);
    let instance: WebAssembly.Instance;
    try {
      ({ instance } = await WebAssembly.instantiateStreaming(response.clone(), go.importObject));
    } catch {
      ({ instance } = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject));
    }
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
  const [state, setState] = useState<{ api?: DrawvaultAPI; error?: string }>({});
  useEffect(() => {
    let mounted = true;
    loadWasm().then((api) => { if (mounted) setState({ api }); }).catch((error: unknown) => {
      if (mounted) setState({ error: error instanceof Error ? error.message : String(error) });
    });
    return () => { mounted = false; };
  }, []);
  return state;
}
