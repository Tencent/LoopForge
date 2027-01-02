(() => {
  const params = new URLSearchParams(location.search);
  const runId = String(params.get('run') || '').trim();
  const embedded = params.get('embed') === '1';
  const host = document.getElementById('workbench') || document.body;
  const english = document.documentElement.dataset.lang === 'en';
  document.documentElement.lang = english ? 'en' : 'zh-CN';
  if (english) document.addEventListener('DOMContentLoaded', () => {
    const build = document.querySelector('.loopforge-build');
    if (build) build.title = build.title.replace(/^镜像版本 /, 'Build commit ');
  });
  const t = (zh, en) => english ? en : zh;
  const workspaceURL = `/api/runs/${encodeURIComponent(runId)}/workspace`;
  const workspaceTimeLimit = 18000;
  const workbenchTimeLimit = 30000;
  const workbenchSlowNotice = 12000;
  if (embedded) document.body.classList.add('embed');
  const toolbar=document.createElement('header');toolbar.className='vscode-toolbar';
  // Like an AI IDE, the workspace is editable whenever the server allows it,
  // also while LOOP agents run; there is no separate "enable edit" step.
  // The toolbar reads as VS Code chrome (Dark Modern title bar, ghost action
  // buttons). Codicon glyphs only exist after the workbench boots, so the
  // icons are inline SVGs drawn in the same 16px style.
  const svg=d=>`<svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.1" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`;
  const ICONS={
    terminal:svg('<rect x="1.5" y="2.5" width="13" height="11" rx="1.5"/><path d="M4.5 6l2 2-2 2M8 10.5h3.5"/>'),
    copy:svg('<rect x="5.5" y="5.5" width="8" height="8" rx="1.5"/><path d="M3 10.5v-6A1.5 1.5 0 0 1 4.5 3h6"/>'),
    popout:svg('<path d="M9 2.5h4.5V7M13.5 2.5L7.5 8.5M11.5 9.5v3a1 1 0 0 1-1 1h-7a1 1 0 0 1-1-1v-7a1 1 0 0 1 1-1h3"/>')
  };
  function toolbarAction(icon,label,title){const b=document.createElement('button');b.type='button';b.className='vscode-action';b.title=title;b.setAttribute('aria-label',title);b.innerHTML=ICONS[icon]+'<span>'+label+'</span>';return b}
  const status=document.createElement('span');status.className='vscode-toolbar-status';status.textContent=t('任务 IDE','Task IDE');status.setAttribute('aria-live','polite');
  const actions=document.createElement('div');actions.className='vscode-toolbar-actions';
  const terminal=toolbarAction('terminal',t('终端','Terminal'),t('新建终端','New terminal'));terminal.disabled=true;actions.append(terminal);
  // Opening the IDE in its own window used to hide behind the status bar
  // corner; embedded views now offer it right in the toolbar.
  if(embedded){const popout=toolbarAction('popout',t('新窗口打开','Open in new window'),t('在新窗口打开 VS Code','Open VS Code in a new window'));popout.onclick=()=>postParent('popout');actions.append(popout)}
  toolbar.append(status,actions);host.before(toolbar);
  const locationBar = document.createElement('div');
  locationBar.className = 'vscode-location';
  locationBar.hidden = true;
  const machineName = document.createElement('span');
  machineName.className = 'vscode-location-machine';
  const hostPath = document.createElement('code');
  const copyLabel = english ? 'Copy workspace path' : '复制工作区路径';
  const copyPath = toolbarAction('copy', '', copyLabel);
  const copyStatus = document.createElement('span');
  copyStatus.className = 'vscode-location-copy-status';
  copyStatus.setAttribute('role', 'status');
  locationBar.append(machineName, hostPath, copyPath, copyStatus);
  toolbar.after(locationBar);

  function paintWorkspaceLocation(info) {
    const name = info.location?.machineName || '';
    const path = info.available ? info.location?.hostPath || '' : '';
    machineName.textContent = info.location?.kind === 'platform' || name === '平台执行机器（云端）'
      ? t('平台执行机器（云端）','Platform runner (cloud)') : name;
    machineName.title = machineName.textContent;
    hostPath.textContent = hostPath.title = path;
    hostPath.hidden = copyPath.hidden = !path;
    copyStatus.textContent = '';
    locationBar.hidden = !name;
  }

  copyPath.onclick = async () => {
    let copied = false;
    try {
      await navigator.clipboard.writeText(hostPath.textContent);
      copied = true;
    } catch {
      const selection = window.getSelection();
      if (selection) {
        const range = document.createRange();
        range.selectNodeContents(hostPath);
        selection.removeAllRanges();
        selection.addRange(range);
        try { copied = document.execCommand('copy'); } catch { /* Keep the path selected for manual copying. */ }
        if (copied) selection.removeAllRanges();
      }
    }
    copyStatus.textContent = copied ? (english ? 'Copied' : '已复制') : (english ? 'Copy the selected path' : '请手动复制路径');
  };

  const environment=document.createElement('section');environment.className='vscode-environment';environment.setAttribute('aria-live','polite');environment.hidden=true;locationBar.after(environment);
  let environmentState=null,preparingEnvironment=false,environmentPoll=0,environmentEpoch=0,environmentRetry=0;
  function paintEnvironment(info){
    environmentState=info;environment.hidden=info.status!=='failed';environment.replaceChildren();
    paintToolbar();
    if(environment.hidden)return;
    const copy=document.createElement('div'),heading=document.createElement('b'),detail=document.createElement('span');
    heading.textContent=t('工作区准备失败','Workspace preparation failed');detail.textContent=info.error||t('可以继续查看已有文件，或重试准备终端。','Browse the existing files or retry terminal setup.');
    copy.append(heading,detail);environment.append(copy);
    const retry=workspaceButton(t('重试','Retry'),prepareEnvironment);
    retry.disabled=!editing||preparingEnvironment;environment.append(retry);
  }
  async function refreshEnvironment(){
    const epoch=environmentEpoch;
    const data=await workspaceRequest('/preparation');
    if(epoch===environmentEpoch)paintEnvironment(data);
    return data;
  }
  async function prepareEnvironment(){
    if(preparingEnvironment||!editing)return;
    clearTimeout(environmentRetry);environmentRetry=0;preparingEnvironment=true;environmentEpoch++;paintEnvironment({status:'preparing'});
    environmentPoll=setInterval(()=>refreshEnvironment().catch(()=>{}),1500);
    try {
      const result = await action('preparation', {}, 10 * 60 * 1000);
      environmentEpoch++;
      paintEnvironment(result);
    } catch (err) {
      environmentEpoch++;
      if (err.code === 'workspace_busy') {
        paintEnvironment({status:'busy'});
        environmentRetry = setTimeout(prepareEnvironment, Math.min(5000, Math.max(1000, Number(err.retryAfterMs) || 2000)));
      } else {
        paintEnvironment({status:'failed',error:err.message});
      }
    } finally {
      preparingEnvironment = false;
      clearInterval(environmentPoll);
      if (environmentState) paintEnvironment(environmentState);
    }
  }
  let currentInfo=null,editing=false;
  // What the IDE area shows: connecting, restoring, starting, stalled,
  // files (read-only fallback), error or ready (VS Code visible).
  let view='connecting';
  async function action(name,body={},timeout=workspaceTimeLimit){
    return workspaceRequest('/'+name,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)},timeout);
  }
  function paintToolbar() {
    const busy = environmentState?.status === 'busy';
    const preparing = preparingEnvironment || environmentState?.status === 'preparing';
    terminal.disabled = !editing || !window.agentflowIDEWorkbench || busy || preparing;
    const details = [t('任务 IDE','Task IDE')];
    // Only claim Editable once the files are actually on screen.
    if (view === 'ready' && currentInfo?.available) details.push(editing ? t('可编辑','Editable') : t('只读','Read-only'));
    else if (view === 'files') details.push(t('只读','Read-only'));
    else details.push({
      connecting: t('正在连接…','Connecting…'),
      restoring: t('正在恢复…','Restoring…'),
      starting: t('正在加载内容…','Loading content…')
    }[view] || t('内容未显示','Content not shown'));
    if (globalThis.navigator?.onLine === false) details.push(t('浏览器已离线','Browser offline'));
    if (editing && busy) details.push(t('等待工作区空闲…','Waiting for the workspace…'));
    else if (editing && preparing) details.push(t('正在准备终端环境…','Preparing the terminal…'));
    const seconds = Number(currentInfo?.idleTimeoutSeconds);
    if (seconds > 0) {
      const [amount, unit] = seconds % 3600 === 0 ? [seconds / 3600, 'hour']
        : seconds % 60 === 0 ? [seconds / 60, 'minute'] : [seconds, 'second'];
      const idle = new Intl.NumberFormat(english ? 'en' : 'zh', { style: 'unit', unit, unitDisplay: 'long' }).format(amount);
      details.push(english ? `Reclaimed after ${idle} idle` : `空闲 ${idle}后回收`);
    }
    if (currentInfo?.checkpointWarning) details.push(currentInfo.checkpointWarning);
    const summary = details.join(' · ');
    if (status.textContent !== summary) status.textContent = summary;
  }
  async function releaseEdit(keepalive=false){
    if(!editing)return;
    const opts={method:'POST',credentials:'same-origin',headers:{'Content-Type':'application/json'},body:'{}'};
    if(keepalive)opts.keepalive=true;
    try{await fetch('/api/runs/'+encodeURIComponent(runId)+'/workspace/release',opts)}catch(_){/* page is closing */}
    editing=false;
  }
  terminal.onclick=()=>window.agentflowIDEWorkbench?.commands.executeCommand('agentflow.newTerminal');
  window.addEventListener('pagehide',()=>{clearInterval(environmentPoll);clearTimeout(environmentRetry);releaseEdit(true)});
  window.addEventListener('online',paintToolbar);
  window.addEventListener('offline',paintToolbar);


  function vscodeWorkbenchURL(id, options = {}) {
    const next = new URLSearchParams();
    if (id) next.set('run', id);
    if (options.embed) next.set('embed', '1');
    return `/vscode.html?${next.toString()}`;
  }
  function vscodeWindowName(id) {
    return 'agentflow-vscode-' + String(id || '').replace(/[^A-Za-z0-9_-]/g, '');
  }
  function openVSCodeWindow(id) {
    const win = window.open(vscodeWorkbenchURL(id), vscodeWindowName(id), 'popup=yes,width=1440,height=900');
    if (!win) return false;
    try { win.focus(); } catch (e) {}
    return true;
  }
  function postParent(action, extra = {}) {
    if (!embedded || !window.parent || window.parent === window) return;
    window.parent.postMessage({ type: 'agentflow-vscode', runId, action, ...extra }, location.origin);
  }
  const editor = document.createElement('div');
  editor.className = 'vscode-editor';
  const screen = document.createElement('section');
  host.replaceChildren(editor,screen);

  function workspaceButton(label, onClick) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'vscode-action';
    button.textContent = label;
    button.onclick = onClick;
    return button;
  }
  function showStatus(title,message='',loading=false,buttons=[]) {
    screen.className = loading ? 'vscode-boot' : 'vscode-error';
    screen.setAttribute('role',loading ? 'status' : 'alert');
    screen.hidden = false;
    const heading = document.createElement('b');
    heading.textContent = title;
    screen.replaceChildren(heading);
    if (loading) {
      const icon = document.createElement('span');
      icon.className = 'vscode-spinner';
      icon.setAttribute('aria-hidden','true');
      screen.insertBefore(icon,heading);
    }
    if (message) {
      const detail = document.createElement('p');
      detail.textContent = message;
      screen.append(detail);
    }
    if (buttons.length) {
      const group = document.createElement('div');
      group.className = 'vscode-status-actions';
      group.append(...buttons);
      screen.append(group);
    }
  }
  function retryButton() {
    return workspaceButton(t('重试','Retry'),()=>location.reload());
  }
  function browseButton() {
    return workspaceButton(t('只读浏览文件','Browse files read-only'),()=>void browseFiles());
  }
  function showError(title, message) {
    clearTimeout(slowStart);
    editor.hidden = true;
    // Keep a read-only view the user is already working in; report the failed
    // start as a notice inside it so their file list and open file survive.
    if (fileViewRendered) {
      startFailure = {title,message};
      paintFileViewNotice(startFailure);
      paintToolbar();
      return;
    }
    view = 'error';
    const buttons = runId ? [retryButton()] : [];
    if (currentInfo?.available) buttons.push(browseButton());
    showStatus(title,message,false,buttons);
    paintToolbar();
  }
  let slowStart = 0;
  function showSlowStart() {
    if (view !== 'starting') return;
    view = 'stalled';
    const detail = t('编辑器仍在加载，可以重试加载，或先只读浏览文件。','The editor is still loading. Retry, or browse the files read-only for now.');
    const popout = embedded ? ' '+t('也可以用右上角「新窗口打开」在独立窗口查看。','You can also use Open in new window at the top right.') : '';
    showStatus(t('工作区内容尚未显示','Workspace content is not shown yet'),detail+popout,true,
      [workspaceButton(t('重试加载','Retry loading'),()=>location.reload()),browseButton()]);
    paintToolbar();
  }
  async function workspaceRequest(path='', options={}, timeout=workspaceTimeLimit) {
    const signal = globalThis.AbortSignal?.timeout?.(timeout);
    try {
      const res = await fetch(workspaceURL+path,{
        ...options, signal, credentials:'same-origin',
        headers:{Accept:'application/json',...options.headers}
      });
      const body = await res.json().catch(err => {
        if (res.ok || signal?.aborted) throw err;
        return {};
      });
      if (res.status === 401) throw new Error(t('请先登录平台后再打开工作区','Sign in to open the workspace.'));
      if (!res.ok) {
        const err = new Error(body.error || `HTTP ${res.status}`);
        err.code = body.code;
        err.retryAfterMs = body.retryAfterMs;
        throw err;
      }
      return body;
    } catch (err) {
      if (signal?.aborted) throw new Error(t('等待工作区响应超时，请重试。','The workspace timed out. Please retry.'));
      throw err;
    }
  }

  let browserRequest = 0;
  // Set once the read-only file list is actually on screen. A failed IDE start
  // then reports inside that view instead of replacing the files the user opened.
  let fileViewRendered = false, startFailure = null;
  function paintFileViewNotice({title,message}) {
    const nav = screen.querySelector('nav');
    if (!nav) return;
    let banner = nav.querySelector('.vscode-file-notice');
    if (!banner) {
      banner = document.createElement('p');
      banner.className = 'vscode-file-notice';
      nav.insertBefore(banner, nav.querySelector('ul'));
    }
    const heading = document.createElement('b');
    heading.textContent = title;
    const detail = document.createElement('span');
    detail.textContent = message ? ' · '+message : '';
    banner.replaceChildren(heading,detail);
  }
  async function browseFiles(dir='') {
    const request = ++browserRequest;
    view = 'files';
    paintToolbar();
    const back = workspaceButton(t('重试打开 IDE','Retry IDE'),()=>location.reload());
    showStatus(t('正在加载文件…','Loading files…'),'',true,[back]);
    try {
      const {entries,truncated} = await workspaceRequest('/tree?path='+encodeURIComponent(dir));
      if (request !== browserRequest) return;
      screen.className = 'vscode-files';
      screen.removeAttribute('role');
      const sidebar = document.createElement('nav');
      sidebar.setAttribute('aria-label',t('工作区文件','Workspace files'));
      const heading = document.createElement('b');
      heading.textContent = dir || t('工作区文件','Workspace files');
      sidebar.append(heading,back);
      if (dir) sidebar.append(workspaceButton(t('上一级','Parent folder'),()=>void browseFiles(dir.split('/').slice(0,-1).join('/'))));
      const list = document.createElement('ul');
      const prefix = dir ? dir+'/' : '';
      const preview = document.createElement('pre');
      preview.setAttribute('aria-live','polite');
      preview.textContent = t('选择文件查看内容。','Select a file to read its contents.');
      for (const entry of Array.isArray(entries) ? entries : []) {
        const path = String(entry.path || '');
        const relative = path.startsWith(prefix) ? path.slice(prefix.length) : '';
        if (!relative || relative.includes('/')) continue;
        const item = document.createElement('li');
        const directory = entry.type === 'directory';
        item.append(workspaceButton(directory ? relative+'/' : relative,
          directory ? ()=>void browseFiles(path) : ()=>void previewFile(path,preview)));
        list.append(item);
      }
      sidebar.append(list);
      if (truncated || !list.children.length) {
        const tip = document.createElement('p');
        tip.textContent = truncated ? t('部分文件未列出，可打开子目录查看。','Some files are omitted. Open a folder to browse its contents.')
          : t('没有可浏览的文件。','No files to browse.');
        sidebar.append(tip);
      }
      screen.replaceChildren(sidebar,preview);
      fileViewRendered = true;
      if (startFailure) paintFileViewNotice(startFailure);
    } catch (err) {
      if (request !== browserRequest) return;
      const retry = workspaceButton(t('重试加载文件','Retry loading files'),()=>void browseFiles(dir));
      showStatus(t('无法加载文件','Could not load files'),err.message,false,[retry,back]);
    }
  }
  const mediaFile = /\.(png|jpe?g|jpe|gif|webp|bmp|ico|avif|mp4|webm)$/i;
  function showMedia(path, parent) {
    const area = document.createElement('div');
    area.className = 'vscode-media';
    area.setAttribute('role', 'status');
    area.textContent = t('正在读取文件…','Reading the file…');
    parent.append(area);
    const video = /\.(webm|mp4)$/i.test(path);
    const media = document.createElement(video ? 'video' : 'img');
    if (video) {
      media.controls = true;
      media.playsInline = true;
      media.setAttribute('aria-label',path);
    } else media.alt = path;
    const ready = () => area.replaceChildren(media);
    if (video) media.onloadedmetadata = ready;
    else media.onload = ready;
    media.onerror = () => {
      area.textContent = t('无法预览此文件。请检查文件格式和执行机版本，预览上限为 1 MiB。','Cannot preview this file. Check its format and runner version. The preview limit is 1 MiB.');
    };
    media.src = workspaceURL+'/file?media=1&path='+encodeURIComponent(path);
    return area;
  }
  let mediaArea;
  function showWorkspaceMedia(path) {
    mediaArea?.querySelector('video')?.pause();
    mediaArea?.remove();
    mediaArea = null;
    const pane = editor.querySelector('.editor-group-container.active .editor-container');
    if (pane && mediaFile.test(path)) mediaArea = showMedia(path, pane);
  }

  async function previewFile(path,preview) {
    const request = ++browserRequest;
    if (mediaFile.test(path)) {
      preview.replaceChildren();
      showMedia(path, preview);
      return;
    }
    preview.textContent=t('正在读取文件…','Reading the file…');
    try {
      const file = await workspaceRequest('/file?path='+encodeURIComponent(path));
      if (request === browserRequest) preview.textContent = file.content || '';
    } catch (err) {
      if (request === browserRequest) preview.textContent = err.message;
    }
  }
  function loadAsset(path, style=false) {
    return new Promise((resolve,reject)=>{
      const el = document.createElement(style ? 'link' : 'script');
      if (style) {
        el.rel = 'stylesheet';
        el.href = path;
      } else {
        el.src = path;
      }
      const failure = () => {
        clearTimeout(timer);
        el.remove();
        reject(new Error(t('无法加载编辑器资源','Could not load editor assets')+' · '+path.split('/').pop()));
      };
      const timer = setTimeout(failure,workbenchTimeLimit);
      el.onload = () => { clearTimeout(timer); resolve(); };
      el.onerror = failure;
      document.head.append(el);
    });
  }

  async function restoreWorkspace() {
    view = 'restoring';
    paintToolbar();
    showStatus(t('正在恢复工作区…','Restoring the workspace…'),'',true);
    const response = await workspaceRequest('/restore',{
      method:'POST',headers:{'Content-Type':'application/json',Prefer:'respond-async'},body:'{}'
    });
    let state = response.workspaceRestore;
    const deadline = Date.now() + 2 * 60 * 1000;
    while (state?.status === 'restoring' && Date.now() < deadline) {
      await new Promise(resolve=>setTimeout(resolve,1000));
      state = await workspaceRequest('/restore');
    }
    if (state?.status === 'failed') throw new Error(state.error || t('工作区恢复失败。','Workspace restore failed.'));
    if (state?.status === 'restoring') throw new Error(t('仍在后台恢复，请稍后重试。','Restore is still running. Retry in a moment.'));
  }

  window.vscodeWorkbenchURL = vscodeWorkbenchURL;
  window.vscodeWindowName = vscodeWindowName;
  window.openVSCodeWindow = openVSCodeWindow;

  if (!runId) {
    showError(t('缺少 Run ID','Run ID missing'),t('请从 LOOP 运行详情打开工作区。','Open the workspace from the LOOP run details.'));
    return;
  }

  showStatus(t('正在连接工作区…','Connecting to the workspace…'),'',true);
  paintToolbar();

  const baseUrl = `${location.origin}/vscode-web`;

  (async () => {
    let repositories = [];
    let workspaceChanges = [];
    let workspaceReadOnly = true;
    try {
      let info = await workspaceRequest();
      paintWorkspaceLocation(info);
      if (!info.available && info.restorable) {
        await restoreWorkspace();
        info = await workspaceRequest();
        paintWorkspaceLocation(info);
      }
      if (!info.available) {
        showError(t('当前无法浏览工作区','Workspace unavailable'),info.reason || '');
        return;
      }
      currentInfo = info;
      workspaceReadOnly = info.readOnly !== false;
      editing = !workspaceReadOnly;
      view = 'starting';
      slowStart = setTimeout(showSlowStart, workbenchSlowNotice);
      paintToolbar();
      void action('use').catch(()=>{});
      if (editing) {
        refreshEnvironment().then(state => {
          if (state.status !== 'ready') return prepareEnvironment();
        }).catch(err => paintEnvironment({ status: 'failed', error: err.message }));
      }
      // No edit lease to renew; writable whenever the server says so.
      workspaceChanges = Array.isArray(info.changes) ? info.changes : [];
      const names = new Set();
      for (const name of info.repositories || []) {
        const repo = String(name || '').trim();
        if (repo) names.add(repo === '.' ? 'workspace' : repo);
      }
      if (!names.size) {
        for (const change of info.changes || []) {
          const repo = String(change.repository || '').trim();
          names.add(!repo || repo === '.' ? 'workspace' : repo);
        }
      }
      repositories = [...names];
    } catch (err) {
      showError(t('无法连接工作区','Could not connect to the workspace'),err.message);
      return;
    }
    showStatus(t('正在启动 VS Code…','Starting VS Code…'),'',true);
    // Keep the loading layer above the editor until its file system provider
    // has listed the workspace. The editor shell can render before that.
    await Promise.all([
      loadAsset(`${baseUrl}/out/vs/workbench/workbench.web.main.css`,true),
      loadAsset(`${baseUrl}/out/vs/loader.js`)
    ]);
    await loadAsset(`${baseUrl}/out/vs/webPackagePaths.js`);
    const paths = {};
    Object.keys(self.webPackagePaths || {}).forEach(key => {
      paths[key] = `${baseUrl}/node_modules/${key}/${self.webPackagePaths[key]}`;
    });
    window.require.config({
      baseUrl: `${baseUrl}/out`,
      recordStats: true,
      urlArgs: 'v=native-scm-47',
      trustedTypesPolicy: window.trustedTypes?.createPolicy('amdLoader', {
        createScriptURL(value) {
          if (value.startsWith(location.origin) || value.startsWith('/')) return value;
          throw new Error('Invalid script url: ' + value);
        }
      }),
      paths
    });
    await loadAsset(`${baseUrl}/out/vs/workbench/workbench.web.main.nls.js?v=native-scm-47`);
    await loadAsset(`${baseUrl}/out/vs/workbench/workbench.web.main.js?v=native-scm-47`);
    const workbench = await new Promise((resolve,reject)=>{
      let pending = true;
      let disposable;
      const fail = err => {
        if (!pending) return;
        pending = false;
        clearTimeout(timer);
        reject(err);
        disposable?.dispose?.();
      };
      const timer = setTimeout(()=>fail(new Error(t('编辑器启动超时。','The editor did not start in time.'))),workbenchTimeLimit);
      window.require(['vs/workbench/workbench.web.main','vs/base/common/uri'],async (workbench,uriMod)=>{
        if (!pending) return;
        try {
          disposable = createWorkbench(workbench,uriMod,workspaceReadOnly,repositories,workspaceChanges);
          await workbench.commands.executeCommand('agentflow.workspaceReady');
          if (!pending) return;
          pending = false;
          clearTimeout(timer);
          resolve(workbench);
        } catch (err) { fail(err); }
      },fail);
    });
    window.agentflowIDEWorkbench = workbench;
    clearTimeout(slowStart);
    // Late read-only browser responses must not cover the editor.
    browserRequest++;
    startFailure = null;
    view = 'ready';
    screen.hidden = true;
    screen.querySelector('.vscode-media')?.remove();
    paintToolbar();
  })().catch(err => {
    showError(t('VS Code 启动失败','Could not start VS Code'),err?.message || String(err));
  });

  function createWorkbench(workbench,uriMod,workspaceReadOnly,repositories,workspaceChanges) {
      const URI = uriMod.URI;
      const folderUri = URI.from({
        scheme: 'agentflow',
        authority: runId,
        path: '/',
        query: (() => {
          const params = new URLSearchParams();
          params.set('writable',workspaceReadOnly?'0':'1');
          params.set('lang',english?'en':'zh-CN');
          if (repositories.length) params.set('repos', JSON.stringify(repositories));
          if (workspaceChanges.length) params.set('changes', JSON.stringify(workspaceChanges));
          const encoded = params.toString();
          return encoded || undefined;
        })()
      });
      const extensionUri = URI.parse(`${location.origin}/extensions/agentflow-workspace`);
      return workbench.create(editor, {
        additionalBuiltinExtensions: [extensionUri],
        folderUri,
        workspaceProvider: {
          workspace: { folderUri },
          trusted: true,
          open: async () => true
        },
        configurationDefaults: {
          'workbench.colorTheme': 'Default Dark Modern',
          'workbench.startupEditor': 'none',
          'window.commandCenter': true,
          'workbench.layoutControl.enabled': true,
          'workbench.tips.enabled': false,
          'files.autoSave': 'off',
          'editor.readOnly': workspaceReadOnly,
          'git.enabled': false,
          'scm.alwaysShowRepositories': true,
          'scm.defaultViewMode': 'list',
          'scm.experimental.showHistoryGraph': false,
          'scm.showIncomingChanges': 'never',
          'scm.showOutgoingChanges': 'auto',
          'scm.showChangesSummary': false,
          'scm.repositories.visible': 10,
          'agentflow.repositories': repositories
        },
        productConfiguration: {
          nameShort: 'LoopForge VS Code',
          nameLong: 'LoopForge VS Code',
          applicationName: 'agentflow-vscode',
          dataFolderName: '.agentflow-vscode',
          version: '1.91.1',
          quality: 'stable',
          enableTelemetry: false,
          extensionEnabledApiProposals: {
            'agentflow.workspace': ['fileSearchProvider', 'textSearchProvider', 'scmHistoryProvider']
          }
        },
        windowIndicator: {
          label: `$(remote) LOOP ${runId.slice(-12)}`,
          tooltip: workspaceReadOnly ? t('任务工作区 · 只读','Task workspace · Read-only') : t('任务工作区 · 可读写及交互式终端','Task workspace · Editable with interactive terminals'),
          command: embedded ? 'agentflow.popout' : undefined
        },
        commands: [
          { id: 'agentflow.showWorkspaceMedia', handler: showWorkspaceMedia },
          {
            id: 'agentflow.popout',
            label: t('在新窗口打开 VS Code','Open VS Code in a new window'),
            menu: 1,
            handler: () => {
              if (embedded) postParent('popout');
              else openVSCodeWindow(runId);
            }
          },
          {
            id: 'agentflow.maximize',
            label: t('沉浸模式','Focus mode'),
            menu: 1,
            handler: () => postParent('maximize')
          }
        ]
      });
  }
})();
