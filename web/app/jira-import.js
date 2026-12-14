// The shell supplies navigation and invalidation. React owns the dialog.
let trackerOpening = false;
async function openTrackerUI(provider, issue) {
  if (trackerOpening || document.querySelector('dialog.jira-import[open]')) return;
  const projectId = state.projectFilter;
  const actor = state.currentUser?.id;
  const current = () => state.projectFilter === projectId && state.currentUser?.id === actor;
  if (!projectId || (issue && issue.projectId !== projectId) || !actor || !issueProjectWritable(projectId)) {
    toast(lfT('请用有编辑权限的账号打开项目','Sign in to a project you can edit'), 'err');
    return;
  }
  trackerOpening = true;
  try {
    const { openTracker } = await import('/chatbot/integrations.js');
    if (current()) openTracker({
      t: lfT, request: api, projectId, provider, issueId: issue?.id, current,
      onSaved(message) {
        invalidateIssueSnapshots();
        if (state.currentView === 'issues') refreshIssues();
        if (current()) toast(message);
      }
    });
  } catch {
    toast(lfT('连接组件加载失败，请刷新页面重试','Could not load connections. Refresh to retry.'),'err');
  } finally { trackerOpening = false; }
}
for (const provider of ['jira','gitlab']) {
  document.getElementById(provider+'ImportBtn')?.addEventListener('click', () => openTrackerUI(provider));
}
