type TemplateSummary = { id: string; name: string };
type DrawingTemplate = TemplateSummary & { sceneJSON: string };

function openTemplates(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open('goexcali_templates', 1);
    let blocked = false;
    request.onupgradeneeded = () => {
      const store = request.result.createObjectStore('templates', { keyPath: 'id' });
      store.createIndex('name', 'name');
    };
    request.onerror = () => reject(request.error);
    request.onblocked = () => {
      blocked = true;
      reject(new Error('Close other drawchi tabs and try opening templates again.'));
    };
    request.onsuccess = () => {
      if (blocked) request.result.close();
      else resolve(request.result);
    };
  });
}

// Resolve only after the whole transaction completes, including writes made by a request callback.
async function withTemplates<T>(mode: IDBTransactionMode, work: (store: IDBObjectStore, setResult: (value: T) => void) => void): Promise<T> {
  const db = await openTemplates();
  try {
    return await new Promise<T>((resolve, reject) => {
      const transaction = db.transaction('templates', mode);
      let result: T;
      transaction.oncomplete = () => resolve(result);
      transaction.onabort = () => reject(transaction.error ?? new Error('Could not access drawing templates.'));
      work(transaction.objectStore('templates'), value => { result = value; });
    });
  } finally {
    db.close();
  }
}

function templateName(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) throw new Error('Enter a template name.');
  return trimmed;
}

export function listTemplates(): Promise<TemplateSummary[]> {
  return withTemplates('readonly', (store, setResult) => {
    const templates: TemplateSummary[] = [];
    const request = store.index('name').openKeyCursor();
    request.onsuccess = () => {
      const cursor = request.result;
      if (!cursor) { setResult(templates); return; }
      templates.push({ id: String(cursor.primaryKey), name: String(cursor.key) });
      cursor.continue();
    };
  });
}

export async function saveTemplate(name: string, sceneJSON: string): Promise<void> {
  const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('');
  const template: DrawingTemplate = { id, name: templateName(name), sceneJSON };
  return withTemplates('readwrite', store => { store.add(template); });
}

export async function loadTemplate(id: string): Promise<DrawingTemplate> {
  const template = await withTemplates<DrawingTemplate | undefined>('readonly', (store, setResult) => {
    const request = store.get(id);
    request.onsuccess = () => setResult(request.result);
  });
  if (!template) throw new Error('This template no longer exists.');
  return template;
}

export async function renameTemplate(id: string, name: string): Promise<void> {
  const nextName = templateName(name);
  const updated = await withTemplates<boolean>('readwrite', (store, setResult) => {
    const request = store.get(id);
    request.onsuccess = () => {
      const template = request.result as DrawingTemplate | undefined;
      setResult(!!template);
      if (template) store.put({ ...template, name: nextName });
    };
  });
  if (!updated) throw new Error('This template no longer exists.');
}

export function deleteTemplate(id: string): Promise<void> {
  return withTemplates('readwrite', store => { store.delete(id); });
}
