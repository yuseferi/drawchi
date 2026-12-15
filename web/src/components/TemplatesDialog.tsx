import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { LoaderCircle, Pencil, Plus, Trash2, X } from 'lucide-react';
import { deleteTemplate, listTemplates, loadTemplate, renameTemplate, saveTemplate } from '../drawingTemplates';

type Template = { id: string; name: string };
const MAX_NAME = 80;
const errorText = (e: unknown, fallback: string) => (e instanceof Error && e.message ? e.message : fallback);

export default function TemplatesDialog({ sourceTitle, getCurrentScene, onCreateDrawing, onClose }: {
  sourceTitle?: string;
  getCurrentScene?: () => string;
  onCreateDrawing: (name: string, sceneJSON: string) => Promise<boolean>;
  onClose: () => void;
}) {
  const [templates, setTemplates] = useState<Template[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [status, setStatus] = useState('');
  const [name, setName] = useState(sourceTitle?.trim() || '');
  const [renaming, setRenaming] = useState<string | null>(null);
  const [draft, setDraft] = useState('');
  const [removing, setRemoving] = useState<string | null>(null);
  const keepButton = useRef<HTMLButtonElement>(null);
  const returnToRemove = useRef<string | null>(null);
  const dialog = useRef<HTMLElement>(null);
  const alive = useRef(true);
  useEffect(() => { alive.current = true; return () => { alive.current = false; }; }, []);
  useLayoutEffect(() => { if (removing) keepButton.current?.focus(); }, [removing]);

  const refresh = useCallback(async () => {
    setLoading(true); setLoadError('');
    try { const items = await listTemplates(); if (alive.current) setTemplates(items); }
    catch (e) { if (alive.current) setLoadError(errorText(e, 'Could not load your templates.')); }
    finally { if (alive.current) setLoading(false); }
  }, []);
  useEffect(() => { void refresh(); }, [refresh]);

  // One action at a time: every button is disabled while one runs, so results can't interleave.
  const run = async (task: () => Promise<void>, fallback: string) => {
    if (busy) return;
    // Keep focus inside the modal while the action buttons are disabled.
    dialog.current?.focus();
    setBusy(true); setError(''); setStatus('');
    try { await task(); } catch (e) { if (alive.current) setError(errorText(e, fallback)); }
    finally { if (alive.current) setBusy(false); }
  };

  const save = (event: React.FormEvent) => {
    event.preventDefault();
    const trimmed = name.trim();
    if (!trimmed || !getCurrentScene) return;
    void run(async () => {
      await saveTemplate(trimmed, getCurrentScene());
      await refresh();
      if (alive.current) setStatus(`Saved “${trimmed}” as a template.`);
    }, 'Could not save the template.');
  };
  const use = (template: Template) => void run(async () => {
    const loaded = await loadTemplate(template.id);
    const created = await onCreateDrawing(loaded.name || template.name, loaded.sceneJSON);
    if (created) { onClose(); return; }
    if (alive.current) setError('The workspace is busy. Try opening the template again.');
  }, 'Could not open this template.');
  const commitRename = (template: Template) => {
    const next = draft.trim();
    if (!next || next === template.name) { setRenaming(null); return; }
    void run(async () => {
      await renameTemplate(template.id, next);
      await refresh();
      if (alive.current) { setRenaming(null); setStatus(`Renamed to “${next}”.`); }
    }, 'Could not rename the template.');
  };
  const remove = (template: Template) => void run(async () => {
    await deleteTemplate(template.id);
    await refresh();
    if (alive.current) { setRemoving(null); setStatus(`Removed “${template.name}”.`); }
  }, 'Could not remove the template.');
  const cancelRemoval = () => {
    returnToRemove.current = removing;
    setRemoving(null);
  };

  return <div className="modal-backdrop"><section ref={dialog} tabIndex={-1} className="modal storage-modal templates-modal" role="dialog" aria-modal="true" aria-labelledby="templates-title" onKeyDown={e => {
    if (e.key !== 'Escape' || busy) return;
    e.stopPropagation();
    if (removing) cancelRemoval();
    else onClose();
  }}>
    <div className="modal-top"><span className="eyebrow">DRAWING TEMPLATES</span><button className="icon-button" aria-label="Close templates" disabled={busy} onClick={onClose}><X size={19}/></button></div>
    <h2 id="templates-title">Start from a template</h2>
    <p className="modal-intro">Templates stay in this browser and aren’t included in workspace backups. Using one creates a separate drawing.</p>
    {getCurrentScene && <form className="wizard-field template-save" onSubmit={save}>
      <label htmlFor="template-name">Save current drawing as a template</label>
      <div className="template-save-row"><input id="template-name" autoComplete="off" maxLength={MAX_NAME} value={name} disabled={busy} onChange={e => setName(e.target.value)} placeholder="Template name"/><button className="button button-dark" disabled={busy || !name.trim()}><Plus size={15}/> Save template</button></div>
    </form>}
    <h3 className="settings-label">YOUR TEMPLATES</h3>
    <div className="template-list" aria-busy={loading || busy}>
      {loading ? <p className="settings-empty"><LoaderCircle className="spin" size={14}/> Loading templates…</p>
        : loadError ? <div className="form-feedback error" role="alert"><span>{loadError}</span><button className="text-button" disabled={busy} onClick={() => void refresh()}>Retry</button></div>
        : templates.length === 0 ? <p className="settings-empty">No templates yet. {getCurrentScene ? 'Save the current drawing above to reuse it later.' : 'Start or open a drawing to save it as a template.'}</p>
        : templates.map(template => <div className="account-row template-row" key={template.id}>
          {renaming === template.id
            ? <input className="template-rename" aria-label={`New name for ${template.name}`} autoFocus maxLength={MAX_NAME} value={draft} disabled={busy} onChange={e => setDraft(e.target.value)} onKeyDown={e => { if (e.key === 'Enter') { e.preventDefault(); commitRename(template); } if (e.key === 'Escape') { e.stopPropagation(); if (!busy) setRenaming(null); } }}/>
            : <div className="template-title"><strong>{template.name}</strong></div>}
          <div className="account-actions">
            {renaming === template.id ? <>
              <button disabled={busy || !draft.trim()} onClick={() => commitRename(template)}>Save name</button>
              <button disabled={busy} onClick={() => setRenaming(null)}>Cancel</button>
            </> : removing === template.id ? <>
              <button className="danger" disabled={busy} onClick={() => remove(template)} aria-label={`Confirm remove ${template.name}`}>Confirm remove</button>
               <button ref={keepButton} disabled={busy} onClick={cancelRemoval}>Keep</button>
            </> : <>
              <button className="template-use" disabled={busy} onClick={() => use(template)} aria-label={`Use ${template.name}`}>Use</button>
              <button disabled={busy} onClick={() => { setRemoving(null); setDraft(template.name); setRenaming(template.id); }} aria-label={`Rename ${template.name}`}><Pencil size={12}/></button>
               <button className="danger" disabled={busy} onClick={() => { setRenaming(null); setRemoving(template.id); }} aria-label={`Remove ${template.name}`} ref={button => {
                 if (button && returnToRemove.current === template.id) {
                   returnToRemove.current = null;
                   button.focus();
                 }
               }}><Trash2 size={12}/></button>
            </>}
          </div>
        </div>)}
    </div>
    <div aria-live="polite">{busy && <p className="form-feedback success"><LoaderCircle className="spin" size={14}/> Working…</p>}{!busy && status && <p className="form-feedback success" role="status">{status}</p>}</div>
    {error && <p className="form-feedback error" role="alert">{error}</p>}
    <div className="modal-actions"><button className="button button-light" disabled={busy} onClick={onClose}>Close</button></div>
  </section></div>;
}
