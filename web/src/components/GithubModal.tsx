import { useEffect, useState } from 'react';
import { CheckCircle2, GitBranch, LoaderCircle, X } from 'lucide-react';
import type { GithubConfig, GoExcaliAPI } from '../types/goexcali';

const blankConfig: GithubConfig = { token: '', owner: '', repo: '', branch: 'main', directory: 'diagrams' };

export default function GithubModal({ api, config, onClose, onSaved }: { api: GoExcaliAPI; config: GithubConfig | null; onClose: () => void; onSaved: (config: GithubConfig) => void }) {
  const [form, setForm] = useState<GithubConfig>(config || blankConfig);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose(); };
    window.addEventListener('keydown', onKey); return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);
  const update = (key: keyof GithubConfig, value: string) => { setForm((previous) => ({ ...previous, [key]: value })); setFeedback(null); };
  const normalized = () => ({ ...form, owner: form.owner.trim(), repo: form.repo.trim(), branch: form.branch.trim() || 'main', directory: form.directory.trim().replace(/^\/+|\/+$/g, '') });
  const perform = async (action: 'test' | 'save') => {
    const next = normalized();
    if (!next.token.trim() || !next.owner || !next.repo) { setFeedback({ ok: false, text: 'Add your token, owner, and repository to continue.' }); return; }
    setBusy(true); setFeedback(null);
    try {
      if (action === 'test') {
        const result = await api.testConnection(JSON.stringify(next));
        if (!result.ok) throw new Error(result.error || 'Connection failed.');
        if (!result.data) throw new Error('Connection failed. Check your repository details.');
        setFeedback({ ok: true, text: 'Connection successful. Your repository is ready.' });
      } else {
        const result = await api.setGithubConfig(JSON.stringify(next));
        if (!result.ok) throw new Error(result.error || 'Could not save settings.');
        onSaved(next);
      }
    } catch (error) { setFeedback({ ok: false, text: error instanceof Error ? error.message : String(error) }); }
    finally { setBusy(false); }
  };
  return <div className="modal-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}><section className="modal" role="dialog" aria-modal="true" aria-labelledby="modal-title">
    <div className="modal-top"><div className="modal-icon"><GitBranch size={22}/></div><button className="icon-button" onClick={onClose} aria-label="Close settings"><X size={19}/></button></div>
    <span className="eyebrow">YOUR REPOSITORY</span><h2 id="modal-title">Connect to GitHub</h2><p className="modal-intro">Keep your drawings close, and your ideas in sync.</p>
    <div className="form-grid">
      <label className="full-field">Personal access token<input type="password" autoComplete="off" value={form.token} onChange={(e) => update('token', e.target.value)} placeholder="github_pat_..."/><span className="field-hint">Create a <a href="https://github.com/settings/personal-access-tokens/new" target="_blank" rel="noreferrer">fine-grained token ↗</a> with Contents: Read &amp; Write access.</span></label>
      <label>Owner<input value={form.owner} onChange={(e) => update('owner', e.target.value)} placeholder="username or org"/></label>
      <label>Repository<input value={form.repo} onChange={(e) => update('repo', e.target.value)} placeholder="my-drawings"/></label>
      <label>Branch<input value={form.branch} onChange={(e) => update('branch', e.target.value)} placeholder="main"/></label>
      <label>Folder<input value={form.directory} onChange={(e) => update('directory', e.target.value)} placeholder="diagrams"/></label>
    </div>
    {feedback && <div className={`form-feedback ${feedback.ok ? 'success' : 'error'}`} role="status">{feedback.ok && <CheckCircle2 size={16}/>} {feedback.text}</div>}
    <div className="modal-actions"><button className="button button-light" disabled={busy} onClick={() => void perform('test')}>{busy && <LoaderCircle className="spin" size={15}/>} Test connection</button><button className="button button-dark" disabled={busy} onClick={() => void perform('save')}>Save settings</button></div>
  </section></div>;
}
