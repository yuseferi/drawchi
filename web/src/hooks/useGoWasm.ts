import { useEffect, useState } from 'react';
import type { GoExcaliAPI } from '../types/goexcali';

let loading: Promise<GoExcaliAPI> | undefined;

function loadWasm(): Promise<GoExcaliAPI> {
  if (window.goexcali) return Promise.resolve(window.goexcali);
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
    const url = `${import.meta.env.BASE_URL}goexcali.wasm`;
    const response = await fetch(url);
    if (!response.ok) throw new Error(`Could not load goexcali.wasm (${response.status}).`);
    let instance: WebAssembly.Instance;
    try {
      ({ instance } = await WebAssembly.instantiateStreaming(response.clone(), go.importObject));
    } catch {
      ({ instance } = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject));
    }
    let runError: unknown;
    void go.run(instance).catch((error: unknown) => { runError = error; });
    for (let i = 0; i < 200; i++) {
      if (window.goexcali) return window.goexcali;
      if (runError) throw runError;
      await new Promise((resolve) => setTimeout(resolve, 50));
    }
    throw new Error('The Go engine did not become ready.');
  })();
  return loading;
}

export function useGoWasm() {
  const [state, setState] = useState<{ api?: GoExcaliAPI; error?: string }>({});
  useEffect(() => {
    let mounted = true;
    loadWasm().then((api) => { if (mounted) setState({ api }); }).catch((error: unknown) => {
      if (mounted) setState({ error: error instanceof Error ? error.message : String(error) });
    });
    return () => { mounted = false; };
  }, []);
  return state;
}
