import { useEffect, useRef, useState } from 'react';
import { AlertCircle, AlertTriangle, CheckCircle2, CircleMinus, Eye, EyeOff, GitBranch, LoaderCircle, LockKeyhole, X } from 'lucide-react';
import Combobox from './Combobox';
import type { ConnectionCheck, ConnectionReport, FolderOption, GithubConfig, DrawvaultAPI, RepoOption } from '../types/drawvault';

const blankConfig: GithubConfig = { token: '', owner: '', repo: '', branch: '', directory: 'diagrams' };

function repositoryValue(config: GithubConfig) {
  return config.repo ? `${config.owner}/${config.repo}` : config.owner;
}

function parseRepository(value: string): { owner: string; repo: string } | null {
  const input = value.trim();
  let parts: string[];
  if (/^(?:https?:\/\/)?github\.com(?:\/|$)/i.test(input)) {
    try {
      const url = new URL(/^https?:\/\//i.test(input) ? input : `https://${input}`);
      if (url.hostname.toLowerCase() !== 'github.com') return null;
      parts = url.pathname.split('/').filter(Boolean).slice(0, 2);
    } catch { return null; }
  } else {
    parts = input.replace(/^\/+|\/+$/g, '').split('/');
  }
  if (parts.length !== 2) return null;
  const [owner, rawRepo] = parts;
  const repo = rawRepo.replace(/\.git$/i, '');
  if (!owner || !repo || !/^[\w.-]+$/.test(owner) || !/^[\w.-]+$/.test(repo) || owner === '.' || owner === '..' || repo === '.' || repo === '..') return null;
  return { owner, repo };
}

const checkLabels: Record<ConnectionCheck['id'], string> = { token: 'Token', repo: 'Repository', branch: 'Branch', write: 'Write access' };
const checkIcons = { pass: CheckCircle2, fail: AlertCircle, warn: AlertTriangle, skip: CircleMinus };
const checkStatus = { pass: 'Passed', fail: 'Failed', warn: 'Warning', skip: 'Skipped' };

export default function GithubModal({ api, config, onClose, onSaved }: { api: DrawvaultAPI; config: GithubConfig | null; onClose: () => void; onSaved: (config: GithubConfig) => void }) {
  const [form, setForm] = useState<GithubConfig>(config || blankConfig);
  const [repository, setRepository] = useState(() => repositoryValue(config || blankConfig));
  const [report, setReport] = useState<ConnectionReport | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [showToken, setShowToken] = useState(false);
  const [repos, setRepos] = useState<RepoOption[]>([]);
  const [branches, setBranches] = useState<string[]>([]);
  const [folders, setFolders] = useState<FolderOption[]>([]);
  const [reposLoading, setReposLoading] = useState(false);
  const [branchesLoading, setBranchesLoading] = useState(false);
  const [foldersLoading, setFoldersLoading] = useState(false);
  const [reposError, setReposError] = useState('');
  const [branchesError, setBranchesError] = useState('');
  const [foldersError, setFoldersError] = useState('');
  const [foldersLoaded, setFoldersLoaded] = useState(false);
  const savedToken = useRef(config?.token.trim() || '');
  const parsed = parseRepository(repository);
  const hasFailure = report?.checks.some((check) => check.status === 'fail') ?? false;
  const unfamiliarToken = form.token !== '' && !/^(github_pat_|ghp_|gho_)/.test(form.token);
  const token = form.token.trim();
  const tokenReady = !!token && (token === savedToken.current || /^(github_pat_|ghp_|gho_).+/.test(token) || (unfamiliarToken && token.length >= 10));
  const owner = parsed?.owner ?? '';
  const repo = parsed?.repo ?? '';
  const selectedRepo = repos.find((item) => item.fullName.toLowerCase() === `${owner}/${repo}`.toLowerCase());
  const defaultBranch = selectedRepo?.defaultBranch || branches[0] || '';

  useEffect(() => {
    let current = true;
    setRepos([]); setReposError(''); setReposLoading(false);
    if (!tokenReady) return () => { current = false; };
    setReposLoading(true);
    const timer = window.setTimeout(() => {
      void (async () => {
        try {
          const result = await api.listRepos(token);
          if (!result.ok) throw new Error(result.error || 'Could not load repositories.');
          if (current) setRepos(result.data || []);
        } catch (caught) { if (current) setReposError(caught instanceof Error ? caught.message : 'Could not load repositories.'); }
        finally { if (current) setReposLoading(false); }
      })();
    }, 500);
    return () => { current = false; window.clearTimeout(timer); };
  }, [api, token, tokenReady]);

  useEffect(() => {
    let current = true;
    setBranches([]); setBranchesError(''); setBranchesLoading(false);
    if (!tokenReady || !owner || !repo) return () => { current = false; };
    setBranchesLoading(true);
    const timer = window.setTimeout(() => {
      void (async () => {
        try {
          const result = await api.listBranches(JSON.stringify({ token, owner, repo, branch: '', directory: '' }));
          if (!result.ok) throw new Error(result.error || 'Could not load branches.');
          if (current) setBranches(result.data || []);
        } catch (caught) { if (current) setBranchesError(caught instanceof Error ? caught.message : 'Could not load branches.'); }
        finally { if (current) setBranchesLoading(false); }
      })();
    }, 500);
    return () => { current = false; window.clearTimeout(timer); };
  }, [api, token, tokenReady, owner, repo]);

  useEffect(() => {
    let current = true;
    setFolders([]); setFoldersError(''); setFoldersLoading(false); setFoldersLoaded(false);
    if (!tokenReady || !owner || !repo) return () => { current = false; };
    setFoldersLoading(true);
    const timer = window.setTimeout(() => {
      void (async () => {
        try {
          const result = await api.listFolders(JSON.stringify({ token, owner, repo, branch: form.branch.trim(), directory: '' }));
          if (!result.ok) throw new Error(result.error || 'Could not load folders.');
          if (current) { setFolders(result.data || []); setFoldersLoaded(true); }
        } catch (caught) { if (current) setFoldersError(caught instanceof Error ? caught.message : 'Could not load folders.'); }
        finally { if (current) setFoldersLoading(false); }
      })();
    }, 500);
    return () => { current = false; window.clearTimeout(timer); };
  }, [api, token, tokenReady, owner, repo, form.branch]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose(); };
    window.addEventListener('keydown', onKey); return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const clearResults = () => { setReport(null); setError(null); };
  const update = (key: keyof GithubConfig, value: string) => { setForm((previous) => ({ ...previous, [key]: value })); clearResults(); };
  const normalized = (): GithubConfig | null => {
    if (!form.token.trim()) { setError('Add your personal access token to continue.'); return null; }
    if (!parsed) { setError('Enter a repository as owner/repo or a GitHub URL.'); return null; }
    return { ...form, ...parsed, token: form.token.trim(), branch: form.branch.trim(), directory: form.directory.trim().replace(/^\/+|\/+$/g, '') };
  };

  const perform = async (action: 'test' | 'save') => {
    const next = normalized();
    if (!next) return;
    setBusy(true); setError(null);
    if (action === 'test') setReport(null);
    try {
      let currentReport = report;
      if (action === 'test' || !currentReport) {
        const result = await api.testConnection(JSON.stringify(next));
        if (!result.ok) throw new Error(result.error || 'Could not test the connection.');
        if (!result.data) throw new Error('Could not test the connection. Please try again.');
        currentReport = result.data;
        setReport(currentReport);
      }
      if (action === 'save') {
        // A newly discovered failure needs an explicit second click to save anyway.
        const failed = currentReport.checks.some((check) => check.status === 'fail');
        if (failed && !report) return;
        const toSave = failed ? next : currentReport.suggestedConfig ?? next;
        const result = await api.setGithubConfig(JSON.stringify(toSave));
        if (!result.ok) throw new Error(result.error || 'Could not save settings.');
        onSaved(toSave);
      }
    } catch (caught) { setError(caught instanceof Error ? caught.message : String(caught)); }
    finally { setBusy(false); }
  };

  const applyFix = () => {
    if (!report?.suggestedConfig) return;
    setForm(report.suggestedConfig);
    setRepository(repositoryValue(report.suggestedConfig));
    clearResults();
  };
  const fixLabel = report?.suggestedConfig?.branch && report.suggestedConfig.branch !== form.branch.trim()
    ? `Use branch ${report.suggestedConfig.branch}` : 'Apply fix';

  return <div className="modal-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}><section className="modal" role="dialog" aria-modal="true" aria-labelledby="modal-title">
    <div className="modal-top"><div className="modal-icon"><GitBranch size={22}/></div><button className="icon-button" onClick={onClose} aria-label="Close settings"><X size={19}/></button></div>
    <span className="eyebrow">YOUR REPOSITORY</span><h2 id="modal-title">Connect to GitHub</h2><p className="modal-intro">Keep your drawings close, and your ideas in sync.</p>
    <fieldset className="form-grid github-fields" disabled={busy}>
      <div className="full-field github-field"><label htmlFor="github-token">Personal access token</label><div className="token-input"><input id="github-token" type={showToken ? 'text' : 'password'} autoComplete="off" value={form.token} onChange={(e) => update('token', e.target.value.trim())} placeholder="github_pat_..." aria-describedby="token-help token-prefix"/><button type="button" className="token-toggle" onClick={() => setShowToken((visible) => !visible)} aria-label={showToken ? 'Hide token' : 'Show token'} aria-pressed={showToken}>{showToken ? <EyeOff size={16}/> : <Eye size={16}/>}</button></div><span className="field-hint" id="token-help">Create a <a href="https://github.com/settings/personal-access-tokens/new" target="_blank" rel="noreferrer">fine-grained token ↗</a>. Repository access → Only select repositories → pick this repo; Permissions → Contents: Read and write.</span><span className="field-hint token-prefix" id="token-prefix">{unfamiliarToken ? 'This token has an unfamiliar prefix. Check that you copied it in full.' : ''}</span></div>
      <div className="full-field github-field"><label htmlFor="github-repository">Repository</label><Combobox id="github-repository" value={repository} placeholder="owner/repo or GitHub URL" loading={reposLoading} describedBy="repository-preview repository-error" onChange={(value) => { setRepository(value); clearResults(); }} onSelect={(value) => { setRepository(value); setForm((previous) => ({ ...previous, branch: '' })); clearResults(); }} options={repos.map((item) => ({ value: item.fullName, label: item.fullName, content: <><span className="combo-name">{item.private && <LockKeyhole size={13} aria-label="Private"/>}{item.fullName}</span>{!item.canPush && <span className="combo-tag">read-only</span>}</> }))}/><span className="field-hint repository-preview" id="repository-preview">{parsed ? <>{parsed.owner} <span>/</span> {parsed.repo}</> : 'Paste a repository link or enter owner/repo.'}</span><span className="field-hint list-error" id="repository-error" role="status">{reposError && `Suggestions unavailable: ${reposError}`}</span></div>
      <div className="github-field"><label htmlFor="github-branch">Branch</label><Combobox id="github-branch" value={form.branch} placeholder={defaultBranch ? `Default (${defaultBranch})` : 'Default branch'} loading={branchesLoading} describedBy="branch-error" onChange={(value) => update('branch', value)} onSelect={(value) => update('branch', value)} options={branches.map((branch) => ({ value: branch, label: branch, content: <><span className="combo-name">{branch}</span>{branch === defaultBranch && <span className="combo-tag">default</span>}</> }))}/><span className="field-hint list-error" id="branch-error" role="status">{branchesError && `Suggestions unavailable: ${branchesError}`}</span></div>
      <div className="github-field"><label htmlFor="github-folder">Folder</label><Combobox id="github-folder" value={form.directory} placeholder={form.directory === '' ? '/ (repository root)' : 'diagrams'} loading={foldersLoading} describedBy="folder-hint folder-error" onChange={(value) => update('directory', value)} onSelect={(value) => update('directory', value)} options={folders.map((folder) => ({ value: folder.path, label: folder.path || '/ (repository root)', content: <><span className="combo-name">{folder.path || '/ (repository root)'}</span><span className="combo-tag">{folder.excalidrawCount} {folder.excalidrawCount === 1 ? 'drawing' : 'drawings'}</span></> }))}/><span className="field-hint" id="folder-hint">{foldersLoaded && form.directory.trim() !== '' && !folders.some((folder) => folder.path === form.directory.trim().replace(/^\/+|\/+$/g, '')) ? 'New folder — created on first push' : ''}</span><span className="field-hint list-error" id="folder-error" role="status">{foldersError && `Suggestions unavailable: ${foldersError}`}</span></div>
    </fieldset>
    <div aria-live="polite" aria-atomic="true">
      {error && <div className="form-feedback error"><AlertCircle size={16} aria-hidden="true"/> {error}</div>}
      {report && <div className="connection-report"><div className="report-heading"><span>CONNECTION CHECK</span><strong>{hasFailure ? 'Needs attention' : 'Ready to connect'}</strong></div><ul className="check-list">{report.checks.map((check) => { const Icon = checkIcons[check.status]; return <li className={`check-item check-${check.status}`} key={check.id}><Icon size={16} aria-hidden="true"/><div><div className="check-title">{checkLabels[check.id]} <span className="sr-only">{checkStatus[check.status]}</span></div><p>{check.message}</p>{check.hint && <p className="check-hint">{check.hint}</p>}</div></li>; })}</ul>{report.suggestedConfig && <button type="button" className="apply-fix" disabled={busy} onClick={applyFix}>{fixLabel} <span aria-hidden="true">↗</span></button>}</div>}
    </div>
    <div className="modal-actions"><button className="button button-light" disabled={busy} onClick={() => void perform('test')}>{busy && <LoaderCircle className="spin" size={15}/>} Test connection</button><button className="button button-dark" disabled={busy} onClick={() => void perform('save')}>{hasFailure ? 'Save anyway' : 'Save settings'}</button></div>
  </section></div>;
}
