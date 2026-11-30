import { useEffect, useRef, useState } from 'react';
import { Cloud, Folder, GitBranch, HardDrive, X } from 'lucide-react';
import { connectGoogle, googleConfigured, pickGoogle, prepareGoogle } from '../google';
import type { Account, ConnectionReport, DrawvaultAPI, FolderOption, Location, RepoOption, Result } from '../types/drawvault';

function value<T>(r: Result<T>): T { if (!r.ok || r.data === null) throw Object.assign(new Error(r.error || 'Something went wrong.'), { code: r.code }); return r.data; }
const slug = (title: string) => (title.toLowerCase().trim().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'drawing') + '.excalidraw';
const tokenUrl = 'https://github.com/settings/personal-access-tokens/new?name=drawvault&description=Sync%20diagrams%20from%20drawvault&contents=write&expires_in=90';

export default function StorageWizard({ api, accounts, title, defaultLocation, onClose, onComplete, onAccountsChanged, isDefault = false, initialProvider }: { api: DrawvaultAPI; accounts: Account[]; title: string; defaultLocation: Location | null; onClose: () => void; onComplete: (location: Partial<Location>) => Promise<void>; onAccountsChanged: () => Promise<void>; isDefault?: boolean; initialProvider?: 'github' | 'gdrive' }) {
  const [provider, setProvider] = useState<'browser'|'github'|'gdrive'>(initialProvider || 'browser');
  const [step, setStep] = useState(initialProvider ? 'account' : 'provider');
  const [accountId, setAccountId] = useState('');
  const [token, setToken] = useState('');
  const [repos, setRepos] = useState<RepoOption[]>([]);
  const [repo, setRepo] = useState('');
  const [branches, setBranches] = useState<string[]>([]);
  const [skipBranch, setSkipBranch] = useState(false);
  const [editingSkippedBranch, setEditingSkippedBranch] = useState(false);
  const [branch, setBranch] = useState('');
  const [folders, setFolders] = useState<FolderOption[]>([]);
  const [folder, setFolder] = useState('');
  const [driveFolder, setDriveFolder] = useState({ id: 'root', name: 'My Drive' });
  const [name, setName] = useState(slug(title));
  const [search, setSearch] = useState('');
  const [report, setReport] = useState<ConnectionReport | null>(null);
  const [error, setError] = useState('');
  const [reconnect, setReconnect] = useState<{ accountId: string; retry: () => Promise<void> } | null>(null);
  const [busy, setBusy] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const previousFocus = useRef(document.activeElement as HTMLElement | null);
  const authenticated = useRef(new Set<string>());
  const folderContext = useRef('');
  const account = accounts.find(a => a.id === accountId);
  const providerAccounts = accounts.filter(a => a.provider === provider);
  const steps = provider === 'browser' ? ['provider', 'review'] : provider === 'github' ? ['provider', 'account', 'repo', ...(skipBranch ? [] : ['branch']), 'folder', ...(isDefault ? [] : ['name']), 'review'] : ['provider', 'account', 'folder', ...(isDefault ? [] : ['name']), 'review'];
  const index = step === 'branch' && skipBranch ? steps.indexOf('repo') : steps.indexOf(step);
  useEffect(() => { heading.current?.focus(); }, [step]);
  useEffect(() => () => previousFocus.current?.focus(), []);
  const run = async (fn: () => Promise<void>, retried = false) => { setBusy(true); setError(''); setReconnect(null); try { await fn(); } catch (e) { const issue = e as { code?: string; accountId?: string; message?: string }; if (provider === 'gdrive' && !retried && (issue.code === 'auth_required' || issue.accountId)) { setError('Your Google Drive connection needs to be renewed.'); setReconnect({ accountId: issue.accountId || accountId, retry: fn }); } else setError(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); } };
  const go = (next: string) => { setError(''); setReconnect(null); setReport(null); setStep(next); };
  const loadFolders = async (owner: string, repository: string, selectedBranch: string) => {
    const list = value(await api.listFolders(accountId, owner, repository, selectedBranch));
    setFolders(list);
    const context = JSON.stringify([accountId, owner.toLowerCase(), repository.toLowerCase(), selectedBranch]);
    if (folderContext.current !== context) {
      const matchesDefault = defaultLocation?.provider === 'github' && defaultLocation.owner.toLowerCase() === owner.toLowerCase() && defaultLocation.repo.toLowerCase() === repository.toLowerCase();
      const mostUsed = list.filter(f => f.path && f.excalidrawCount > 0).reduce<FolderOption | null>((best, f) => !best || f.excalidrawCount > best.excalidrawCount ? f : best, null);
      setFolder(matchesDefault ? defaultLocation.path.replace(/^\/+|\/+$/g, '') : mostUsed?.path || 'diagrams');
      folderContext.current = context;
    }
  };
  const back = () => { if (step === 'branch' && editingSkippedBranch) { setEditingSkippedBranch(false); go('review'); } else if (index > 0) go(steps[index - 1]); else onClose(); };
  const next = () => void run(async () => {
    if (step === 'provider') { if (provider === 'browser') go('review'); else { setAccountId(accounts.find(a => a.provider === provider)?.id || ''); setSkipBranch(false); setEditingSkippedBranch(false); go('account'); } return; }
    if (step === 'account') {
      let id = accountId;
      if (provider === 'github' && !id) { if (!token.trim()) throw new Error('Paste your GitHub token to continue.'); const connected = value(await api.connectGithub(token.trim())); id = connected.id; setToken(''); setAccountId(id); await onAccountsChanged(); }
      if (provider === 'gdrive' && !id) throw new Error('Continue with Google to connect your account.');
      if (provider === 'gdrive' && account?.status !== 'ok' && !authenticated.current.has(id)) throw Object.assign(new Error('Reconnect Google Drive.'), { code: 'auth_required' });
      if (provider === 'github' && account && account.status !== 'ok') throw new Error('Reconnect this GitHub account in Storage settings first.');
      if (provider === 'github') { const items = value(await api.listRepos(id)); setRepos(items); if (!repo && items[0]) setRepo(items[0].fullName); go('repo'); } else go('folder');
      return;
    }
    if (step === 'repo') { const parts = repo.replace(/^https?:\/\/github\.com\//, '').replace(/\.git$/, '').split('/'); if (parts.length !== 2 || !parts[0] || !parts[1]) throw new Error('Choose a repository or enter owner/repository.'); const list = value(await api.listBranches(accountId, parts[0], parts[1])); setBranches(list); const selected = list.length === 1 ? list[0] : repos.find(r => r.fullName === repo)?.defaultBranch || list[0] || ''; setBranch(selected); if (list.length === 1) { await loadFolders(parts[0], parts[1], selected); setSkipBranch(true); go('folder'); } else { setSkipBranch(false); go('branch'); } return; }
    if (step === 'branch') { const [owner, repository] = repo.replace(/^https?:\/\/github\.com\//, '').replace(/\.git$/, '').split('/'); if (!branch.trim()) throw new Error('Choose a branch.'); await loadFolders(owner, repository, branch); if (editingSkippedBranch) { setEditingSkippedBranch(false); go('review'); } else go('folder'); return; }
    if (step === 'folder') { go(isDefault ? 'review' : 'name'); return; }
    if (step === 'name') { if (!name.trim() || /[\\/]/.test(name)) throw new Error('Enter a file name without slashes.'); if (!name.toLowerCase().endsWith('.excalidraw')) setName(name.trim() + '.excalidraw'); go('review'); return; }
    if (step === 'review') {
      if (provider === 'browser') { await onComplete({ provider }); return; }
      if (provider === 'gdrive') { await onComplete({ provider, accountId, folderId: driveFolder.id, folderName: driveFolder.name, ...(isDefault ? {} : { name: name.trim().endsWith('.excalidraw') ? name.trim() : name.trim() + '.excalidraw' }) }); return; }
      const [owner, repository] = repo.replace(/^https?:\/\/github\.com\//, '').replace(/\.git$/, '').split('/');
      const checked = value(await api.checkGithubLocation(accountId, owner, repository, branch)); setReport(checked); if (!checked.ok) return;
      await onComplete({ provider, accountId, owner, repo: repository, branch, path: [folder.replace(/^\/+|\/+$/g, ''), isDefault ? '' : name.trim().endsWith('.excalidraw') ? name.trim() : name.trim() + '.excalidraw'].filter(Boolean).join('/') });
    }
  });
  const headings: Record<string, string> = { provider: 'Where should this drawing live?', account: provider === 'github' ? 'Connect to GitHub' : 'Connect to Google Drive', repo: 'Choose a repository', branch: 'Choose a branch', folder: 'Choose a folder', name: 'Name your drawing', review: 'Ready to save?' };
  return <div className="modal-backdrop" onMouseDown={e => { if (e.target === e.currentTarget && !busy) onClose(); }}><section className="modal storage-modal" role="dialog" aria-modal="true" aria-labelledby="wizard-title" onKeyDown={e => { if (e.key === 'Escape' && !busy) { e.stopPropagation(); back(); } }}>
    <div className="modal-top"><span className="eyebrow">{isDefault ? 'DEFAULT LOCATION' : 'SAVE TO'} · {step === 'branch' && skipBranch ? 'CHANGE BRANCH' : <>STEP {index + 1}{step !== 'provider' && ` OF ${steps.length}`}</>}</span><button className="icon-button" onClick={onClose} aria-label="Close wizard"><X size={19}/></button></div>
    <div className="wizard-progress" aria-hidden="true">{steps.map((s, i) => <span key={s} className={i <= index ? 'filled' : ''}/>)}</div>
    <h2 id="wizard-title" tabIndex={-1} ref={heading}>{headings[step]}</h2>
    {step === 'provider' && <><p className="modal-intro">Choose a home for your ideas. You can change this later.</p><div className="provider-cards">{([['browser','This browser',HardDrive],['github','GitHub',GitBranch],['gdrive','Google Drive',Cloud]] as const).map(([kind,label,Icon]) => <button key={kind} className={`provider-card ${provider === kind ? 'selected' : ''}`} disabled={kind === 'gdrive' && !googleConfigured} aria-pressed={provider === kind} onClick={() => { setProvider(kind); if (kind === 'gdrive') void run(prepareGoogle); }}><Icon size={21}/><span><strong>{label}</strong><small>{kind === 'browser' ? 'Stored on this device' : kind === 'gdrive' && !googleConfigured ? 'Not configured in this build' : accounts.filter(a => a.provider === kind).map(a => a.login || a.displayName).filter(Boolean).join(', ') || 'Connect an account'}</small></span><i/></button>)}</div></>}
    {step === 'account' && <><p className="modal-intro">{provider === 'github' ? providerAccounts.length ? 'Choose an account or connect a new one with a fine-grained token.' : 'Connect with a fine-grained token. You only need to do this once.' : 'Connect your Google account to choose a folder.'}</p>{providerAccounts.length > 0 && <div className="choice-list">{providerAccounts.map(a => <button key={a.id} className={accountId === a.id ? 'selected' : ''} onClick={() => setAccountId(a.id)}><span>{a.displayName || a.login || (a.provider === 'github' ? 'GitHub account' : 'Google account')}{a.login && a.login !== a.displayName && <small className="wizard-account-login">{a.login}</small>}</span><span className={`account-status ${a.status !== 'ok' ? 'account-status-attention' : ''}`}>{a.status === 'ok' ? 'Connected' : a.provider === 'github' ? 'Needs new token' : 'Sign in again'}</span></button>)}</div>}{provider === 'github' ? <div className="github-guide">{providerAccounts.length > 0 && accountId && <button className="text-button" onClick={() => setAccountId('')}>+ Connect another account</button>}{!accountId && <ol className="github-guide-steps"><li><div><a href={tokenUrl} target="_blank" rel="noreferrer">Create a token for drawvault ↗</a><p>On GitHub, under <strong>Repository access</strong>, select the repository you want to use. Set Contents to read and write.</p></div></li><li><div><a className="guide-secondary" href="https://github.com/new?name=my-drawings&visibility=private" target="_blank" rel="noreferrer">Need a new repo? ↗</a><p>Optional: create a private repository first.</p></div></li><li><div><label htmlFor="wizard-token">Paste your token</label><input id="wizard-token" type="password" autoComplete="off" value={token} onChange={e => setToken(e.target.value)} placeholder="github_pat_…"/></div></li></ol>}</div> : <div className="wizard-field">{accountId && <button className="text-button" onClick={() => setAccountId('')}>+ Connect another account</button>}<button className="button button-light" disabled={busy} onClick={() => void run(async () => { const a = await connectGoogle(api, account?.login); authenticated.current.add(a.id); setAccountId(a.id); await onAccountsChanged(); })}>Continue with Google</button></div>}</>}
    {step === 'repo' && <><p className="modal-intro">Select where your drawings will be saved.</p><input className="wizard-input" aria-label="Search repositories" placeholder="Search repositories" value={search} onChange={e => setSearch(e.target.value)}/><div className="choice-list scroll-list">{repos.filter(r => r.fullName.toLowerCase().includes(search.toLowerCase())).map(r => <button key={r.fullName} className={repo === r.fullName ? 'selected' : ''} onClick={() => setRepo(r.fullName)}>{r.private ? '🔒 ' : ''}{r.fullName}<small>{r.canPush ? 'Can write' : 'Read-only'}</small></button>)}</div><label className="wizard-field">Or paste a repository URL<input value={repo} onChange={e => setRepo(e.target.value)} placeholder="owner/repository"/></label></>}
    {step === 'branch' && <><p className="modal-intro">The default branch is selected for you.</p><div className="choice-list scroll-list">{branches.map(b => <button key={b} className={branch === b ? 'selected' : ''} onClick={() => setBranch(b)}>{b}{b === repos.find(r => r.fullName === repo)?.defaultBranch && <small>Default</small>}</button>)}</div><label className="wizard-field">Or enter a branch<input value={branch} onChange={e => setBranch(e.target.value)}/></label></>}
    {step === 'folder' && (provider === 'github' ? <><p className="modal-intro">Pick a folder, or create one when you save.</p><div className="choice-list scroll-list">{[{ path: '', excalidrawCount: folders.find(f => !f.path)?.excalidrawCount || 0 }, ...folders.filter(f => f.path)].map(f => <button key={f.path} className={folder === f.path ? 'selected' : ''} onClick={() => setFolder(f.path)}><Folder size={16}/> {f.path || 'Repository root'}<small>{f.excalidrawCount} {f.excalidrawCount === 1 ? "drawing" : "drawings"}</small></button>)}</div><label className="wizard-field">New folder or path<input value={folder} onChange={e => setFolder(e.target.value)} placeholder="Folder path (optional)"/></label></> : <><p className="modal-intro">Choose a folder using Google Drive's picker.</p><div className="folder-preview"><Folder size={20}/><span>{driveFolder.name}</span></div><button className="button button-light" onClick={() => void run(async () => setDriveFolder(await pickGoogle('folder', accountId)))}>Choose folder in Drive ↗</button></>)}
    {step === 'name' && <><p className="modal-intro">Give this file a name. Existing files will never be overwritten without asking.</p><label className="wizard-field">File name<input value={name} onChange={e => setName(e.target.value)}/></label></>}
    {step === 'review' && <><p className="modal-intro">{isDefault ? 'New sessions will start here.' : 'Your drawing will be saved to this location.'}</p><div className="review-location review-details"><strong>{provider === 'browser' ? 'This browser' : provider === 'github' ? 'GitHub' : 'Google Drive'}</strong>{provider === 'browser' ? <span>Only on this device</span> : <div className="review-rows">{(provider === 'github' ? [{ label: 'Repository', text: repo, target: 'repo' }, { label: 'Branch', text: branch, target: 'branch' }, { label: 'Folder', text: folder || 'Repository root', target: 'folder' }] : [{ label: 'Folder', text: driveFolder.name, target: 'folder' }]).concat(isDefault ? [] : [{ label: 'File', text: name, target: 'name' }]).map(row => <div className="review-row" key={row.label}><span className="review-label">{row.label}</span><span className="review-value">{row.text}</span><button className="text-button" aria-label={`Change ${row.label.toLowerCase()}`} onClick={() => { if (row.target === 'branch' && skipBranch) setEditingSkippedBranch(true); go(row.target); }}>Change</button></div>)}</div>}</div>{report && <div className="connection-report"><strong>Connection checks</strong><ul className="check-list">{report.checks.map(c => <li className={`check-item check-${c.status}`} key={c.id}><div><strong>{c.id}: {c.status}</strong><p>{c.message}</p>{c.hint && <p>{c.hint}</p>}</div></li>)}</ul>{report.suggestedBranch && <button className="apply-fix" onClick={() => { setBranch(report.suggestedBranch); setReport(null); }}>Use branch {report.suggestedBranch}</button>}</div>}</>}
    <div aria-live="polite">{error && <div className="form-feedback error">{error}</div>}{reconnect && <button className="apply-fix" disabled={busy} onClick={() => { const pending = reconnect; void run(async () => { const connected = await connectGoogle(api, accounts.find(a => a.id === pending.accountId)?.login, true); authenticated.current.add(connected.id); await onAccountsChanged(); await pending.retry(); }, true); }}>Reconnect Google</button>}</div><div className="modal-actions"><button className="button button-light" disabled={busy} onClick={step === 'branch' && editingSkippedBranch ? () => { setEditingSkippedBranch(false); go('review'); } : back}>{step === 'provider' ? 'Cancel' : 'Back'}</button><button className="button button-dark" disabled={busy} onClick={next}>{busy ? 'Please wait…' : step === 'review' ? isDefault ? 'Use this location' : 'Save here' : 'Next'}</button></div>
  </section></div>;
}
