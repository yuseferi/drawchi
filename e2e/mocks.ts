import type { BrowserContext, Route } from '@playwright/test';

type Revision = { sha: string; content: string; message: string; date: string; path: string };
type DriveFile = { id: string; name: string; parents: string[]; version: string; content: string; revisions: { id: string; content: string; date: string }[] };
const cors = { 'access-control-allow-origin': '*', 'access-control-allow-methods': 'GET, POST, PUT, PATCH, OPTIONS', 'access-control-allow-headers': 'authorization, content-type, accept, x-github-api-version, if-none-match', 'access-control-expose-headers': '*' };
const date = () => new Date().toISOString();

export class MockCloud {
  unexpected: string[] = [];
  files = new Map<string, Revision>();
  commits: Revision[] = [];
  drive = new Map<string, DriveFile>();
  folders: { id: string; name: string; parents: string[] }[] = [{ id: 'folder1', name: 'Diagrams', parents: ['root'] }];
  puts = 0;
  rejected = 0;
  rejectNextDriveFolderList = false;
  private serial = 0;

  changeRemote(path: string, content: string) {
    const revision = { sha: `blob${++this.serial}`, content: Buffer.from(content).toString('base64'), message: 'Remote change', date: date(), path };
    this.files.set(path, revision);
    this.commits.unshift(revision);
  }
  private content(revision: Revision) {
    return { name: revision.path.split('/').pop(), path: revision.path, sha: revision.sha, size: Buffer.from(revision.content, 'base64').length, type: 'file', encoding: 'base64', content: revision.content, html_url: `https://github.com/alice/drawings/blob/main/${revision.path}` };
  }
  private async reply(route: Route, json: unknown, status = 200) {
    await route.fulfill({ status, headers: cors, contentType: 'application/json', body: JSON.stringify(json) });
  }
  private meta(f: DriveFile) { return { id: f.id, name: f.name, parents: f.parents, version: f.version, size: String(Buffer.byteLength(f.content)), modifiedTime: f.revisions.at(-1)?.date, webViewLink: `https://drive.google.com/file/d/${f.id}/view` }; }

  async install(context: BrowserContext) {
    await context.addInitScript(() => {
      const w = window as any;
      class DocsView {
        parent?: string;
        sharedDrives = false;
        foldersSelectable = false;
        setIncludeFolders() { return this; }
        setSelectFolderEnabled(enabled: boolean) { this.foldersSelectable = enabled; return this; }
        setMimeTypes() { return this; }
        setMode() { return this; }
        setEnableDrives(enabled: boolean) { this.sharedDrives = enabled; return this; }
        setParent(parent: string) { this.parent = parent; return this; }
      }
      class PickerBuilder {
        views: DocsView[] = [];
        callback: (data: unknown) => void = () => {};
        addView(view: DocsView) { this.views.push(view); return this; }
        setOAuthToken() { return this; } setDeveloperKey() { return this; } setAppId() { return this; }
        setCallback(cb: (data: unknown) => void) { this.callback = cb; return this; }
        build() { return { setVisible: () => {
          w.pickerViews = this.views;
          if (w.cancelPicker) {
            w.cancelPicker = false;
            this.callback({ action: 'cancel' });
            return;
          }
          this.callback({ action: 'picked', docs: [{ id: 'folder1', name: 'Diagrams' }] });
        } }; }
      }
      w.google = { accounts: { oauth2: { initTokenClient: (opts: any) => ({ requestAccessToken: () => {
        if (w.cancelGoogleSignIn) {
          w.cancelGoogleSignIn = false;
          opts.error_callback();
          return;
        }
        opts.callback({ access_token: 'tok', expires_in: 3600, scope: w.googleScope || 'https://www.googleapis.com/auth/drive' });
      } }) } }, picker: { DocsView, DocsViewMode: { LIST: 'list' }, PickerBuilder, ViewId: { FOLDERS: 'folders', DOCS: 'docs' }, Action: { PICKED: 'picked', CANCEL: 'cancel' } } };
      w.gapi = { load: (_: string, opts: any) => opts.callback() };
    });
    await context.route('**/*', async route => {
      const req = route.request(); const url = new URL(req.url()); const method = req.method();
      if (url.origin === 'http://localhost:4300') return route.continue();
      if (['https://accounts.google.com/gsi/client', 'https://apis.google.com/js/api.js'].includes(url.href)) return route.fulfill({ status: 200, headers: cors, contentType: 'application/javascript', body: '' });
      if (!['api.github.com', 'www.googleapis.com'].includes(url.hostname)) { this.unexpected.push(`${method} ${req.url()}`); return route.abort(); }
      if (method === 'OPTIONS') return route.fulfill({ status: 204, headers: cors, body: '' });
      if (url.hostname === 'api.github.com') {
        if (req.headers().authorization === 'Bearer old-token') { this.rejected++; return this.reply(route, { message: 'Bad credentials' }, 401); }
        const p = decodeURIComponent(url.pathname);
        const repo = { full_name: 'alice/drawings', owner: { login: 'alice' }, name: 'drawings', private: true, default_branch: 'main', permissions: { push: true }, pushed_at: date() };
        if (p === '/user') return this.reply(route, { login: 'alice', name: 'Alice' });
        if (p === '/user/repos') return this.reply(route, [repo]);
        const suffix = p.replace(/^\/repos\/[^/]+\/[^/]+/, '');
        if (suffix === '') return this.reply(route, repo);
        if (suffix === '/branches') return this.reply(route, [{ name: 'main' }]);
        if (suffix.startsWith('/branches/')) return this.reply(route, { name: 'main' });
        if (suffix.startsWith('/git/trees/')) return this.reply(route, { tree: [{ path: 'diagrams', type: 'tree' }, ...[...this.files.keys()].map(path => ({ path, type: 'blob' }))] });
        if (suffix === '/git/blobs' && method === 'POST') return this.reply(route, { sha: 'test-blob' }, 201);
        if (suffix.startsWith('/git/blobs/')) { const file = [...this.files.values()].find(f => f.sha === suffix.split('/').pop()); return this.reply(route, file ? this.content(file) : { message: 'Not Found' }, file ? 200 : 404); }
        if (suffix === '/commits') return this.reply(route, this.commits.filter(c => !url.searchParams.get('path') || c.path === url.searchParams.get('path')).map(c => ({ sha: c.sha, author: { login: 'alice' }, commit: { message: c.message, author: { name: 'Alice', date: c.date }, committer: { date: c.date } } })));
        if (suffix.startsWith('/contents/')) {
          const path = suffix.slice('/contents/'.length);
          if (method === 'PUT') {
            const body = req.postDataJSON(); const current = this.files.get(path); this.puts++;
            if ((current?.sha || '') !== (body.sha || '')) return this.reply(route, { message: 'sha does not match' }, 409);
            const rev = { sha: `blob${++this.serial}`, content: body.content, message: body.message, date: date(), path }; this.files.set(path, rev); this.commits.unshift(rev);
            return this.reply(route, { content: this.content(rev), commit: { html_url: 'https://github.com/alice/drawings/commit/example' } }, 201);
          }
          const ref = url.searchParams.get('ref');
          const file = ref && ref !== 'main' ? this.commits.find(c => c.sha === ref && c.path === path) : this.files.get(path);
          if (file) return this.reply(route, this.content(file));
          const children = [...this.files.values()].filter(f => f.path.startsWith(path ? `${path}/` : '') && !f.path.slice(path ? path.length + 1 : 0).includes('/'));
          if (children.length || path === 'diagrams' || path === '') return this.reply(route, children.map(f => this.content(f)));
          return this.reply(route, { message: 'Not Found' }, 404);
        }
      } else {
        const p = url.pathname;
        if (p === '/drive/v3/about') return this.reply(route, { user: { emailAddress: 'alice@example.test', displayName: 'Alice' } });
        if (p === '/drive/v3/drives') return this.reply(route, { drives: [{ id: 'shared1', name: 'Team drive' }] });
        if (p === '/drive/v3/files' && method === 'GET') {
          const q = url.searchParams.get('q') || ''; const name = q.match(/name = '([^']+)'/)?.[1]; const parent = q.match(/'([^']+)' in parents/)?.[1];
          if (q.includes('application/vnd.google-apps.folder') && this.rejectNextDriveFolderList) {
            this.rejectNextDriveFolderList = false;
            return this.reply(route, { error: { message: 'Expired token' } }, 401);
          }
          if (q.includes('application/vnd.google-apps.folder')) return this.reply(route, { files: this.folders.filter(f => !parent || f.parents.includes(parent)).map(f => ({ ...f, capabilities: { canTrash: true, canAddChildren: true } })) });
          return this.reply(route, { files: [...this.drive.values()].filter(f => (!name || f.name === name) && (!parent || f.parents.includes(parent)) && (!q.includes("name contains '.excalidraw'") || f.name.includes('.excalidraw'))).map(f => this.meta(f)) });
        }
        if (p === '/drive/v3/files' && method === 'POST') {
          const body = JSON.parse(req.postData() || '{}');
          if (body.mimeType !== 'application/vnd.google-apps.folder') return this.reply(route, { error: { message: 'Only folders can be created here' } }, 400);
          const folder = { id: `folder-new${++this.serial}`, name: body.name, parents: body.parents || ['root'] }; this.folders.push(folder);
          return this.reply(route, { id: folder.id, name: folder.name });
        }
        if (p === '/upload/drive/v3/files' && method === 'POST') {
          const boundary = req.headers()['content-type'].match(/boundary=(.+)/)?.[1]; const parts = (req.postData() || '').split(`--${boundary}`); const metadata = JSON.parse(parts[1].split('\r\n\r\n')[1]); const content = parts[2].split('\r\n\r\n').slice(1).join('\r\n\r\n').replace(/\r\n$/, '');
          const f: DriveFile = { id: `file${++this.serial}`, name: metadata.name, parents: metadata.parents, version: '1', content, revisions: [{ id: '1', content, date: date() }] }; this.drive.set(f.id, f); return this.reply(route, this.meta(f));
        }
        const match = p.match(/^\/(?:upload\/)?drive\/v3\/files\/([^/]+)(?:\/revisions(?:\/([^/]+))?)?$/);
        if (match) {
          if (method === 'PATCH' && this.folders.some(folder => folder.id === match[1]) && req.postDataJSON()?.trashed) {
            this.folders = this.folders.filter(folder => folder.id !== match[1]);
            return this.reply(route, { id: match[1], trashed: true });
          }
          const f = this.drive.get(match[1]); if (!f) return this.reply(route, { error: { message: 'Not found' } }, 404);
          if (method === 'PATCH') { f.content = req.postData() || ''; f.version = String(Number(f.version) + 1); f.revisions.push({ id: f.version, content: f.content, date: date() }); return this.reply(route, this.meta(f)); }
          if (p.includes('/revisions')) {
            if (match[2]) { const rev = f.revisions.find(r => r.id === match[2]); if (!rev) return this.reply(route, {}, 404); return route.fulfill({ status: 200, headers: cors, body: rev.content }); }
            return this.reply(route, { revisions: f.revisions.map(r => ({ id: r.id, modifiedTime: r.date, size: String(Buffer.byteLength(r.content)), lastModifyingUser: { displayName: 'Alice' } })) });
          }
          if (url.searchParams.get('alt') === 'media') return route.fulfill({ status: 200, headers: cors, body: f.content });
          return this.reply(route, this.meta(f));
        }
      }
      this.unexpected.push(`${method} ${req.url()}`); return this.reply(route, { message: 'Unmocked endpoint' }, 500);
    });
  }
}
