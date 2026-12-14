const platformReleasesURL = 'https://github.com/Tencent/LoopForge';
let versionRequest, versionSubmitting = false, versionChecking = false, versionError = '';
let showAllVersions = false, versionPoll;
const pendingVersionKey = 'loopforge.pendingPlatformUpgrade';
let pendingVersion = '';
let missingVersionJobSince = 0;
try { pendingVersion = sessionStorage.getItem(pendingVersionKey) || ''; } catch {}

function rememberPendingVersion(tag) {
  pendingVersion = tag;
  missingVersionJobSince = 0;
  try {
    if (tag) sessionStorage.setItem(pendingVersionKey,tag);
    else sessionStorage.removeItem(pendingVersionKey);
  } catch {}
}

function observeVersionJob(data) {
  if (data.job?.state === 'running') {
    rememberPendingVersion(data.job.target);
  } else if (pendingVersion && data.job?.target === pendingVersion) {
    rememberPendingVersion('');
  } else if (pendingVersion && data.mode !== 'unavailable') {
    // During recreation the old API can still serve a response while its DB
    // or Compose identity is unavailable. Keep polling for the worker's exit.
    if (!missingVersionJobSince) missingVersionJobSince = Date.now();
    if (Date.now() - missingVersionJobSince >= 120000) rememberPendingVersion('');
  }
}

let announcedVersion = '';
function announcePlatformVersion(data) {
  if (!data.available || announcedVersion === data.latest || pendingVersion || state.currentView === 'updates') return;
  announcedVersion = data.latest;
  try {
    if (localStorage.getItem('loopforge.announcedRelease') === data.latest) return;
    localStorage.setItem('loopforge.announcedRelease', data.latest);
  } catch {}
  const message = lfT(`LoopForge ${data.latest} 已发布`,`LoopForge ${data.latest} is available`);
  toastActions.set(message,{label:lfT('查看更新','View update'),run:()=>switchView('updates')});
  toast(message,'info',8000);
  toastActions.delete(message);
}

function versionNotesURL(tag) {
  return platformReleasesURL + '/blob/' + encodeURIComponent(tag) + '/CHANGELOG.md';
}

function platformVersionMessage(data) {
  const {current, latest, job} = data;
  if (versionError) return versionError;
  if (versionSubmitting) return lfT('正在启动升级任务…','Starting the upgrade…');
  if (job?.state === 'running' || pendingVersion) {
    const target = pendingVersion || job.target;
    return lfT(`正在升级到 ${target}，服务重启后将自动重新连接。`,`Upgrading to ${target}. This page reconnects after the service restarts.`);
  }
  if (job?.state === 'failed' && (!latest || job.target === latest)) {
    const reason = {
      10: lfT('部署配置与官方安装不一致，请按部署说明升级。','The deployment differs from the official installation. Follow the deployment guide.'),
      11: lfT('另一个升级正在运行，请稍后重试。','Another upgrade holds the installation lock. Retry when it finishes.'),
      12: lfT('安装目录有本地修改或提交，请先处理工作区再重试。','The installation has local changes or commits. Resolve them before retrying.'),
      13: lfT('无法获取官方发布标签，请检查部署主机的 GitHub 连接。','Could not fetch the official tag. Check connectivity to GitHub.')
    }[job.code] || lfT('请在部署主机查看升级容器日志，处理错误后重试。','Check the upgrade container logs on the deployment host, resolve the error and retry.');
    return lfT(`升级 ${job.target} 失败。`,`Upgrade to ${job.target} failed. `) + reason;
  }
  if (versionChecking) return lfT('正在检查更新…','Checking for updates…');
  if (data.checkFailed) return lfT('检查失败，请检查服务器与 GitHub 的连接后重试。','Check failed. Verify the server can reach GitHub, then retry.');
  if (data.available) return lfT(`发现新版本 ${latest}`,`Update available · ${latest}`);
  if (job?.state === 'succeeded' && current.tag === job.target) return lfT(`已成功升级到 ${job.target}`,`Updated to ${job.target}`);
  if (!latest) return lfT('尚未检查更新','Updates have not been checked yet');
  if (current.tag === latest) return lfT('已是最新版本','You’re up to date');
  return lfT(`最新稳定版 ${latest}`,`Latest stable release · ${latest}`);
}

function platformUpgradeHelp(data) {
  const guide = `<a target="_blank" rel="noopener noreferrer" href="${platformReleasesURL}/blob/${encodeURIComponent(data.latest || 'main')}/docs/deployment.md#container-installation">${lfT('部署说明','Deployment guide')} ↗</a>`;
  if (pendingVersion || data.job?.state === 'running') {
    return versionError ? lfT('若长时间无法重连，可在部署主机查看升级容器日志。','If reconnecting takes longer than expected, check the upgrade container logs on the host.') + ' ' + guide : '';
  }
  if (data.job?.state === 'failed' && data.job.code === 10) {
    return lfT('请核对安装目录的 .env 和当前容器配置，也可按部署说明手动升级。','Check the installation’s .env against the running container settings, or follow the manual upgrade instructions.') + ' ' + guide;
  }
  if (data.canUpgrade) return lfT('升级会重启平台服务，请在进行中的任务结束后操作。','Upgrading restarts the platform. Wait for active work to finish.');
  if (data.mode === 'source') return lfT('源码构建。更新部署目录中的源码后运行','Source build. Update the deployment checkout, then run') + ' <code>./start.sh dev</code> · ' + guide;
  if (data.mode === 'custom') return lfT('自定义镜像或 Compose 配置。请按发布说明更新镜像固定版本和部署配置。','Custom image or Compose configuration. Update the image pin and deployment configuration using the release notes.') + ' ' + guide;
  if (data.mode === 'unavailable') return lfT('暂时无法读取升级任务，请检查 Docker 服务。','Upgrade status is unavailable. Check the Docker service.') + ' ' + guide;
  if (data.mode === 'manual') return lfT('此部署由宿主机管理，请按部署说明更新。','This installation is managed on the host. Follow its deployment instructions.') + ' ' + guide;
  if (!data.available) return '';
  if (!isPlatformAdmin()) return lfT('请联系平台管理员安排升级。','Contact a platform administrator to schedule the upgrade.');
  if (data.notesUnavailable) return lfT('已找到新版本，暂时无法确认能否直接升级。请重试检查或查看部署说明。','A release is available. Retry the check to verify upgrade compatibility, or use the deployment guide.') + ' ' + guide;
  const tag = escapeHTML(data.latest);
  const notes = `<a target="_blank" rel="noopener noreferrer" href="${versionNotesURL(data.latest)}">${lfT('升级说明','Upgrade notes')} ↗</a>`;
  return lfT('此版本需要手动升级。请先按发布说明完成迁移，再在安装目录执行命令。','This version requires a manual upgrade. Complete the migrations in the release notes before refreshing the containers.') +
    ' ' + notes + `<pre><code>git fetch --tags &amp;&amp; git checkout ${tag}\n./start.sh pull</code></pre>`;
}

function renderPlatformUpdates() {
  const data = state.platformVersion;
  $('#railVersionNotice').hidden = !data?.available;
  $('#versionNavBadge').hidden = !data?.available;
  $('#viewPlatformUpdates').hidden = !!data?.available;
  const profile = $('[data-profile-version]');
  if (profile && data?.current) profile.textContent = data.current.version;
  if (state.currentView !== 'updates') return;
  $('#checkVersion').disabled = !!versionRequest || versionSubmitting || !!pendingVersion;
  $('#versionStatus').textContent = data ? platformVersionMessage(data) : versionError || lfT('正在读取版本…','Loading version…');
  if (!data) return;
  const {current, job} = data;
  $('#installedVersion').textContent = current.version;
  const dateLabel = current.tag ? lfT('发布日期','Release date') : lfT('构建日期','Build date');
  $('#installedMeta').textContent = [current.date && dateLabel + ' ' + current.date, current.commit && current.commit.slice(0,7)].filter(Boolean).join(' · ');
  $('#versionChecked').textContent = data.checkedAt ? lfT('上次成功检查','Last successful check') + ' ' + new Date(data.checkedAt).toLocaleString(lfT('zh-CN','en-US')) : '';
  const install = $('#installVersion');
  install.hidden = !!pendingVersion || !data.canUpgrade || !isPlatformAdmin();
  install.disabled = versionSubmitting || !!versionRequest;
  install.textContent = job?.state === 'failed' && job.target === data.latest ? lfT('重试升级','Retry upgrade') : lfT(`升级到 ${data.latest}`,`Upgrade to ${data.latest}`);
  const help = $('#versionHelp'), guidance = platformUpgradeHelp(data);
  help.hidden = !guidance;
  help.innerHTML = guidance;
  const rows = showAllVersions ? data.history : data.history.slice(0,4);
  $('#versionHistory').innerHTML = rows.map(r => {
    const installed = r.tag === current.tag ? `<span class="hui-badge" data-tone="neutral" data-size="sm">${lfT('已安装','Installed')}</span>` : '';
    const notes = window.lfLang?.() === 'en' ? r.notesEn : r.notes;
    return `<li><div class="release-heading"><strong>${escapeHTML(r.tag)}</strong>${installed}<time datetime="${escapeHTML(r.date)}">${escapeHTML(r.date)}</time><a href="${versionNotesURL(r.tag)}" target="_blank" rel="noopener noreferrer">${lfT('完整说明','Full notes')} ↗</a></div><p>${escapeHTML(notes)}</p></li>`;
  }).join('');
  $('#moreVersions').hidden = rows.length >= data.history.length;
}

function refreshPlatformVersions(check = '') {
  if (versionRequest || versionSubmitting) return versionRequest;
  clearTimeout(versionPoll);
  versionChecking = !!check;
  versionError = '';
  versionRequest = api('/api/platform/updates' + (check ? '?check=' + check : ''), {silent:true})
    .then(data => {
      if (!data?.current || !Array.isArray(data.history)) throw new Error('Invalid version response');
      observeVersionJob(data);
      state.platformVersion = data;
      announcePlatformVersion(data);
      const loaded = document.querySelector('meta[name="loopforge-release-version"]')?.content;
      if (state.currentView === 'updates' && loaded && loaded !== data.current.tag &&
          data.job?.state === 'succeeded' && data.job.target === data.current.tag) location.reload();
    })
    .catch(() => {
      versionError = pendingVersion
        ? lfT('正在等待平台重新连接…','Waiting for the platform to reconnect…')
        : lfT('无法读取版本，请稍后重试。','Could not load version information. Try again.');
    })
    .finally(() => {
      versionRequest = null;
      versionChecking = false;
      renderPlatformUpdates();
      if (pendingVersion) versionPoll = setTimeout(refreshPlatformVersions,3000);
    });
  renderPlatformUpdates();
  return versionRequest;
}

async function installPlatformVersion() {
  const data = state.platformVersion;
  if (pendingVersion || versionSubmitting || versionRequest || !data?.canUpgrade || !isPlatformAdmin()) return;
  const target = data.latest, actor = state.currentUser?.id;
  versionSubmitting = true;
  try {
    const confirmed = await afConfirm({
      title:lfT('升级平台至 ', 'Upgrade platform to ') + target,
      message:lfT('升级期间服务将短暂中断。请确认已安排维护时间，没有正在执行的任务。',
        'Service will be briefly interrupted. Confirm your maintenance window and check there are no active tasks.'),
      confirmText:lfT('确认升级', 'Start upgrade')
    });
    if (!confirmed || state.currentView !== 'updates' || state.platformVersion !== data ||
        data.latest !== target || !data.canUpgrade || actor !== state.currentUser?.id || !isPlatformAdmin()) return;
    versionError = '';
    renderPlatformUpdates();
    data.job = await api('/api/platform/updates',{method:'POST',body:JSON.stringify({target}),silent:true});
    data.canUpgrade = false;
    rememberPendingVersion(data.job.target);
  } catch (err) {
    versionError = err.message;
    if (err instanceof TypeError) versionPoll = setTimeout(refreshPlatformVersions,1000);
  } finally {
    versionSubmitting = false;
    renderPlatformUpdates();
    if (data.job?.state === 'running') versionPoll = setTimeout(refreshPlatformVersions,1000);
  }
}

// A full page refresh during recreation can interrupt the shell bootstrap
// itself. Reopen the normal page when the same installation is serving again.
function recoverVersionBoot() {
  if (!pendingVersion || routePart(0) !== 'updates') return false;
  document.body.innerHTML = `<main class="update-card"><h1>${lfT('版本与更新','Version and updates')}</h1><p role="status">${lfT('正在等待平台重新连接…','Waiting for the platform to reconnect…')}</p></main>`;
  const reconnect = async () => {
    try {
      const res = await fetch('/api/platform/updates',{cache:'no-store'});
      if (res.status === 401) { rememberPendingVersion(''); location.reload(); return; }
      if (res.ok) {
        const data = await res.json();
        if (data.current) {
          observeVersionJob(data);
          if (!pendingVersion) { location.reload(); return; }
        }
      }
    } catch {}
    setTimeout(reconnect,3000);
  };
  setTimeout(reconnect,1500);
  return true;
}

async function openPlatformUpdates() {
  $('#checkVersion').onclick = () => refreshPlatformVersions('1');
  $('#installVersion').onclick = installPlatformVersion;
  $('#moreVersions').onclick = () => { showAllVersions = true; renderPlatformUpdates(); };
  await refreshPlatformVersions();
  if (state.currentView === 'updates' && state.platformVersion?.job?.state !== 'running') refreshPlatformVersions('auto');
}

function startVersionChecks() {
  // The first check runs outside the workbench startup path.
  if (state.currentView !== 'updates') refreshPlatformVersions('auto');
  const checkVisible = () => { if (!document.hidden) refreshPlatformVersions('auto'); };
  document.addEventListener('visibilitychange',checkVisible);
  setInterval(checkVisible,6*60*60*1000);
}
