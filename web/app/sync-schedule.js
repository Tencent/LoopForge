let scheduleNotificationBindings=[];
let scheduleEditorKind='dispatch';
let scheduleModalVersion=0;
let scheduleModalOpener=null;
let scheduleAssistantReferences=[];
let schedulePromptEditor=null;
let scheduleSharedPrompt='';
// --- Sync Panel (embedded in Issues view) ---
function sourceBadge(issue){if(!issue.source||issue.source==='local')return '<span class="sync-badge local">本地</span>';if(issue.source==='github')return '<span class="sync-badge local">GitHub</span>';if(issue.source==='gongfeng')return '<span class="sync-badge gongfeng">工蜂</span>';if(issue.source==='tapd')return '<span class="sync-badge tapd">TAPD</span>';return ''}
function externalLink(issue){if(!issue.externalRef)return '';return `<a href="${escapeHTML(safeURL(issue.externalRef.externalUrl))}" target="_blank" rel="noopener noreferrer" class="ext-link" title="${escapeHTML(issue.externalRef.externalUrl)}">↗</a>`}
function renderSync(){
  const logs=state.data.syncLogs||[];
  const syncing=state.data.syncing;
  const projectIssues=(state.data.issues||[]).filter(i=>!state.projectFilter||i.projectId===state.projectFilter);
  const gfCount=projectIssues.filter(i=>i.source==='gongfeng').length;
  const tapdCount=projectIssues.filter(i=>i.source==='tapd').length;
  const githubCount=projectIssues.filter(i=>i.source==='github').length;
  // Scope logs to the current project (legacy entries without projectId stay
  // visible everywhere); diagnostics only reflect what the user can act on.
  const scopedLogs=logs.filter(l=>!state.projectFilter||!l.projectId||l.projectId===state.projectFilter);
  const latestLog=scopedLogs[0];
  const lastSync=knownTime(latestLog?.startedAt||latestLog?.createdAt)?.toLocaleString()||lfT('从未同步','Never synced');
  // Only the most recent sync round counts for status: stale failures from
  // older rounds (or legacy unscoped entries) must not keep the badge red.
  const latestAt=knownTime(latestLog?.startedAt||latestLog?.createdAt);
  const recentLogs=scopedLogs.filter(l=>!latestAt||new Date(l.startedAt).getTime()>=latestAt.getTime()-15*60*1000);
  const recentBySource=['github','gongfeng','tapd'].map(source=>recentLogs.find(l=>l.source===source)).filter(Boolean);
  const scopedFails=recentBySource.filter(l=>l.status==='failed');
  const badge=$('#syncBadge');
  if(syncing){badge.className='sync-badge live';badge.textContent=lfT('同步中','Syncing')}
  else if(scopedFails.length){badge.className='sync-badge failed';badge.textContent=lfT('同步失败','Sync failed')}
  else if(scopedLogs.some(l=>l.status==='success')){badge.className='sync-badge success';badge.textContent=lfT('已同步','Synced')}
  else{badge.className='sync-badge live';badge.textContent=lfT('未配置','Not configured')}
  const more=$('#issueHeadingMore');
  if(more){const failed=!syncing&&scopedFails.length>0;more.classList.toggle('has-alert',failed);more.title=failed?lfT('外部同步失败','External sync failed'):''}
  const latestBySource=['github','gongfeng','tapd'].map(source=>scopedLogs.find(l=>l.source===source)).filter(Boolean);
  const diag=[...new Set(scopedFails.flatMap(l=>String(l.message||'').split(/[；;]/)).map(s=>s.trim()).filter(Boolean))];
  const diagText=diag.join('；');
  $('#syncPanelSummary').innerHTML=`<span class="sync-stat"><b>${githubCount}</b>GitHub</span>${gfCount?`<span class="sync-stat"><b>${gfCount}</b>工蜂</span>`:''}${tapdCount?`<span class="sync-stat"><b>${tapdCount}</b>TAPD</span>`:''}<span class="sync-stat">最近：${lastSync}</span>${latestBySource.map(l=>`<span class="sync-stat ${l.status==='failed'?'danger':'success'}"><b>${l.status==='failed'?'!':'✓'}</b>${l.source==='github'?'GitHub':l.source==='gongfeng'?'工蜂':'TAPD'} ${l.status==='failed'?'异常':'正常'}</span>`).join('')}${diagText?`<span class="sync-stat danger sync-error-detail" title="${escapeHTML(diagText)}"><b>诊断</b>${escapeHTML(diagText)}</span>`:''}`;
  const project=currentProject();
  const canManageProject=!state.authRequired||isPlatformAdmin()||(project&&Number(project.ownerId)>0&&Number(project.ownerId)===Number(state.currentUser?.id));
  const canSyncProject=!state.authRequired||issueProjectWritable(state.projectFilter);
  const manageHint=canManageProject?'':lfT('只有项目 Owner 或平台管理员可以修改本项目同步配置',"Only the project owner or a platform administrator can change this project's sync settings");
  const syncHint=canSyncProject?'':lfT('只有项目成员或平台管理员可以同步当前项目','Only project members or platform administrators can sync this project');
  const githubButton=document.querySelector("#importGitHubIssues");if(githubButton){githubButton.disabled=!!syncing||!canSyncProject;githubButton.title=syncHint}
  for(const id of ['#syncAutoEnabledInline','#syncAutoEnabled','#syncTAPDWorkspace','#syncTAPDIteration','#saveSyncConfig']){const el=$(id);if(el){el.disabled=!canManageProject;el.title=manageHint}}
  const repos=(state.data.repositories||[]).filter(r=>r.projectId===state.projectFilter&&r.provider==='github');
  const repoHost=$('#syncGongfengRepos');
  if(repoHost){
    repoHost.innerHTML=repos.length
      ? `<div class="sync-repo-head">当前项目 GitHub 仓库（${escapeHTML(project?.name||state.projectFilter||'—')}）</div>`+repos.map(r=>`<div class="sync-repo-item"><b>${escapeHTML(r.name)}</b><code>${escapeHTML(r.gongfengProjectId||'—')}</code>${project?.defaultRepositoryId===r.id?'<em>默认</em>':''}</div>`).join('')
      : `<div class="sync-empty">当前项目还没有绑定 GitHub 仓库，去「项目配置」添加。</div>`;
  }
  const configPanel=$('#syncPanelConfig'),editing=configPanel&&configPanel.contains(document.activeElement);
  if(!editing){
    const workspaceInput=$('#syncTAPDWorkspace'),iterationInput=$('#syncTAPDIteration');
    if(workspaceInput)workspaceInput.value=project?.tapdWorkspaceId||'';
    if(iterationInput)iterationInput.value=project?.tapdIterationId||'';
    const autoInput=$('#syncAutoEnabled');
    if(autoInput)autoInput.checked=!!project?.autoSyncEnabled;
  }
  const inlineAuto=$('#syncAutoEnabledInline');
  if(inlineAuto)inlineAuto.checked=!!project?.autoSyncEnabled;
  const repoNameOf=id=>{const r=(state.data.repositories||[]).find(x=>x.id===id);return r?r.name:''};
  const pushIssue=$('#syncPushIssue');
  if(pushIssue)pushIssue.innerHTML=projectIssues.filter(i=>!i.externalRef||i.source==='local').map(i=>{const rn=repoNameOf(i.repositoryId||(i.repositoryIds||[])[0]);return `<option value="${i.id}">${rn?escapeHTML(rn)+' · ':''}${escapeHTML((i.title||'').slice(0,40))}</option>`}).join('')||'<option value="">当前项目暂无可推送项</option>';
  if(syncing){$('#syncNowBtn').textContent='⟳ 同步中…';$('#syncNowBtn').disabled=true}else{$('#syncNowBtn').textContent=lfT('⟳ 立即同步','⟳ Sync now');$('#syncNowBtn').disabled=!canSyncProject}
  $('#syncNowBtn').title=syncHint;
  $('#syncLogList').innerHTML=scopedLogs.length?scopedLogs.slice(0,20).map(l=>`<div class="sync-log-item"><span class="sync-log-direction ${l.direction}">${l.direction==='pull'?'拉取':'推送'}</span><span class="sync-log-source">${l.source}</span><span class="sync-log-message">${escapeHTML(l.message||l.action)}</span><span class="sync-log-status ${l.status}">${l.status==='success'?'成功':'失败'}</span><span class="sync-log-time">${new Date(l.startedAt).toLocaleTimeString()}</span></div>`).join(''):'<div class="sync-empty">暂无同步记录</div>';
  renderScheduleJobs();
}
function scheduleJobRunning(job){return job?.lastStatus==='running'}
const SCHEDULE_OPEN_AFTER_RUN_KEY='agentflow.scheduleOpenAfterRun';
function readScheduleOpenAfterRun(){
  try{return localStorage.getItem(SCHEDULE_OPEN_AFTER_RUN_KEY)==='1'}catch{return false}
}
function writeScheduleOpenAfterRun(on){
  try{localStorage.setItem(SCHEDULE_OPEN_AFTER_RUN_KEY,on?'1':'0')}catch{}
}
function scheduleLatestExecutionAction(job){
  if(!job?.skipDispatch)return null;
  const running=scheduleJobRunning(job);
  const sessionId=String(job.lastSessionId||'').trim();
  if(running&&sessionId){
    return {kind:'session',sessionId,projectId:job.projectId,label:'查看实时执行 ↗',tone:'info'};
  }
  if(sessionId&&!job.lastSessionGone){
    const failed=job.lastStatus==='failed';
    return {kind:'session',sessionId,projectId:job.projectId,label:failed?'查看失败会话 ↗':'查看最近执行 ↗',tone:failed?'error':'success'};
  }
  if(knownTime(job.lastRunAt)||running){
    return {kind:'executions',jobId:job.id,label:running?'查看执行记录':job.lastSessionGone?'执行记录（会话已清理）':'查看执行记录',tone:'neutral'};
  }
  return null;
}
function openScheduleLatestExecution(job){
  const action=scheduleLatestExecutionAction(job);
  if(!action)return;
  if($('#scheduleModal')?.classList.contains('open'))closeScheduleJobModal();
  if(action.kind==='session'){
    if(typeof openChatSessionInWorkbench==='function'){
      openChatSessionInWorkbench(action.sessionId,action.projectId);
      return;
    }
    if(typeof scheduleExecConversationURL==='function'){
      window.open(scheduleExecConversationURL({projectId:action.projectId,sessionId:action.sessionId}),'_blank','noopener');
      return;
    }
  }
  if(typeof openScheduleExecutions==='function')openScheduleExecutions(action.jobId||job.id);
}
function renderScheduleLatestExecBar(job){
  const host=$('#scheduleLatestExecBar');
  if(!host)return;
  const f=$('#scheduleJobForm');
  const isAssistant=f?.elements?.jobKind?.value==='assistant';
  if(!isAssistant){host.hidden=true;host.innerHTML='';return}
  host.hidden=false;
  const canRun=state.data.schedulerEnabled!==false;
  if(!job?.id){
    host.innerHTML=`<div class="schedule-latest-exec-head"><div class="schedule-latest-exec-meta"><b>最近一次执行</b><span class="hui-badge" data-size="sm" data-tone="neutral"><span class="hui-badge-label">尚未执行</span></span><span>仅保存不会马上执行，首次按所选周期计时；要马上试跑请点底部「保存并立即执行」</span></div></div>`;
    return;
  }
  const running=scheduleJobRunning(job);
  const badge=typeof scheduleExecBadgeHTML==='function'
    ?(job.lastStatus?scheduleExecBadgeHTML({status:job.lastStatus}):'<span class="hui-badge" data-size="sm" data-tone="neutral"><span class="hui-badge-label">尚未运行</span></span>')
    :`<span class="hui-badge" data-size="sm" data-tone="neutral"><span class="hui-badge-label">${escapeHTML(job.lastStatus||'尚未运行')}</span></span>`;
  const lastRunAt=knownTime(job.lastRunAt);
  const when=lastRunAt?lastRunAt.toLocaleString():'';
  const summary=running?lfT('正在服务端执行，会话就绪后可直接点击跳转实时观看。','Running on the server. Once the conversation is ready, click to watch it live.'):(job.lastError||job.lastAssistantMessage||'');
  const action=scheduleLatestExecutionAction(job);
  const jumpBtn=action
    ?`<button type="button" class="button ghost small schedule-latest-btn" data-tone="${escapeHTML(action.tone)}" data-modal-jump-latest="${escapeHTML(job.id)}">${escapeHTML(action.label)}</button>`
    :'';
  const runBtn=`<button type="button" class="button ghost small" data-modal-run-schedule="${escapeHTML(job.id)}" ${running||!canRun?'disabled':''}>${running?'运行中…':'立即执行一次'}</button>`;
  host.innerHTML=`<div class="schedule-latest-exec-head"><div class="schedule-latest-exec-meta"><b>最近一次执行</b>${badge}${when?`<span>${escapeHTML(when)}</span>`:''}${scheduleNextRunHTML(job)}</div><div class="schedule-latest-exec-actions">${runBtn}${jumpBtn}</div></div>${summary?`<p class="schedule-latest-exec-summary${job.lastStatus==='failed'?' is-error':''}"${running?'':(job.lastError?' data-i18n-data':' data-i18n-skip')}>${escapeHTML(String(summary).slice(0,220))}</p>`:''}`;
  window.AgentFlowHarnessIcons?.hydrate(host);
  const runEl=host.querySelector('[data-modal-run-schedule]');
  if(runEl)runEl.onclick=()=>{
    const openNow=!!f?.elements?.openAfterRun?.checked;
    writeScheduleOpenAfterRun(openNow);
    runScheduleJob(job.id,{openAfterRun:openNow,stayInModal:!openNow});
  };
  const jumpEl=host.querySelector('[data-modal-jump-latest]');
  if(jumpEl)jumpEl.onclick=()=>{
    const latest=(state.data.scheduleJobs||[]).find(item=>item.id===job.id)||job;
    openScheduleLatestExecution(latest);
  };
}
function scheduleJobStatusText(job){
  if(scheduleJobRunning(job))return '正在运行… 关闭页面不会中断';
  if(job?.lastStatus==='waiting')return `待对齐基线：${job.lastError||''}`;
  if(job?.lastStatus==='failed')return `失败：${job.lastError||''}`;
  return '';
}
// A task name is pure user data: data-i18n-skip never translates it, so a name
// that happens to equal product copy ("执行记录") keeps showing as typed.
function scheduleUserTextHTML(text){return `<span data-i18n-skip>${escapeHTML(text)}</span>`}
// Errors come from the server and are product copy: data-i18n-data lets i18n.js
// swap a whole-string dictionary hit but never rewrites fragments of it.
function scheduleErrorTextHTML(text){return `<span data-i18n-data>${escapeHTML(text)}</span>`}
function scheduleJobStatusHTML(job){
  if(scheduleJobRunning(job))return escapeHTML(scheduleJobStatusText(job));
  if(job?.lastStatus==='waiting')return `${lfT('待对齐基线：','Waiting for baseline alignment: ')}${scheduleErrorTextHTML(job.lastError||'')}`;
  if(job?.lastStatus==='failed')return `${lfT('失败：','Failed: ')}${scheduleErrorTextHTML(job.lastError||'')}`;
  return '';
}
function scheduleJobsInView(jobs, projectId){
  return (jobs||[]).filter(j=>!projectId||j.projectId===projectId);
}
function scheduleRunningCount(jobs, projectId){
  return scheduleJobsInView(jobs, projectId).filter(scheduleJobRunning).length;
}
function scheduleIntervalLabel(sec){
  const n=Number(sec)||0;
  if(n>=86400&&n%86400===0)return n===86400?lfT('每天','Daily'):lfT(`每 ${n/86400} 天`,`Every ${n/86400} days`);
  if(n>=3600&&n%3600===0)return n===3600?lfT('每小时','Hourly'):lfT(`每 ${n/3600} 小时`,`Every ${n/3600} hours`);
  if(n>=60&&n%60===0)return lfT(`每 ${n/60} 分钟`,n===60?'Every minute':`Every ${n/60} minutes`);
  return n?lfT(`每 ${n} 秒`,n===1?'Every second':`Every ${n} seconds`):'';
}
function scheduleJobKind(job){
  return job?.skipDispatch?'assistant':'dispatch';
}
function scheduleJobTimingLabel(job){
  if(job?.cron)return job.cron;
  return scheduleIntervalLabel(job?.intervalSec||3600);
}
// nextRunAt is computed by the server (cron runs in Asia/Shanghai). A saved job
// waits one period before its first run, so show when that is, in the
// viewer's time zone with a readable UTC offset.
function scheduleTimeZoneLabel(date){
  const mins=-date.getTimezoneOffset();
  if(mins===0)return 'UTC';
  const sign=mins>0?'+':'-';
  const abs=Math.abs(mins);
  const h=Math.floor(abs/60),m=abs%60;
  return m?`UTC${sign}${h}:${String(m).padStart(2,'0')}`:`UTC${sign}${h}`;
}
function scheduleNextRunHTML(job,now=new Date()){
  if(!job?.enabled||scheduleJobRunning(job))return '';
  const at=knownTime(job.nextRunAt);
  if(!at)return '';
  const p=n=>String(n).padStart(2,'0');
  const tz=scheduleTimeZoneLabel(at);
  const datePart=`${at.getFullYear()}-${p(at.getMonth()+1)}-${p(at.getDate())}`;
  const hm=`${p(at.getHours())}:${p(at.getMinutes())}`;
  const full=`${datePart} ${hm}:${p(at.getSeconds())} (${tz})`;
  let when;
  if(at<=now){
    when=lfT('即将执行','Due now');
  }else{
    const sameDay=(a,b)=>a.getFullYear()===b.getFullYear()&&a.getMonth()===b.getMonth()&&a.getDate()===b.getDate();
    const tomorrow=new Date(now.getFullYear(),now.getMonth(),now.getDate()+1);
    const day=sameDay(at,now)?lfT('今天','Today')
      :sameDay(at,tomorrow)?lfT('明天','Tomorrow')
      :at.getFullYear()===now.getFullYear()?`${p(at.getMonth()+1)}-${p(at.getDate())}`
      :datePart;
    when=`${day} ${hm} (${tz})`;
  }
  return `<span class="schedule-next-run" data-i18n-skip title="${escapeHTML(full)}">${escapeHTML(lfT('下次执行：','Next run: ')+when)}</span>`;
}
function scheduleNextRunSuffix(job){const next=scheduleNextRunHTML(job);return next?` · ${next}`:''}
function scheduleSourceLabel(job){
  const source=String(job?.source||'').toLowerCase();
  if(source==='github')return '只同步 GitHub';
  if(source==='gongfeng')return '只同步工蜂';
  if(source==='tapd')return '只同步 TAPD';
  return '所有已配置来源';
}
function scheduleIssueStatusValues(job){
  const raw=(Array.isArray(job?.issueStatuses)?job.issueStatuses:[]).map(v=>String(v||'').trim()).filter(Boolean);
  if(raw.length)return raw;
  if(job?.id&&!job.skipDispatch)return ['backlog','todo','in_progress','in_review','blocked'];
  return ['backlog','todo'];
}
function scheduleModelAPI(){return window.AgentFlowAssistantModels}
function scheduleReferenceIdentity(ref){
  const type=String(ref?.type||'').trim(),id=String(ref?.id||'').trim();
  return {type,id};
}
function scheduleReferenceIdentities(refs){
  const seen=new Set(),out=[];
  for(const ref of Array.isArray(refs)?refs:[]){
    const identity=scheduleReferenceIdentity(ref);
    const key=`${identity.type}:${identity.id}`;if(seen.has(key))continue;
    seen.add(key);out.push(identity);
  }
  return out;
}
function scheduleMissingReferences(job){
  return (Array.isArray(job?.references)?job.references:[]).filter(ref=>ref&&ref.missing);
}
function scheduleReferenceTypeLabel(type){
  const map={agent:lfT('角色','Role'),skill:lfT('技能','Skill'),sop:'LOOP',issue:lfT('需求','Requirement'),run:lfT('运行','Run'),repository:lfT('仓库','Repository')};
  return map[type]||type||lfT('资产','Asset');
}
function scheduleReferenceDisplayName(ref){
  const label=scheduleReferenceTypeLabel(ref?.type);
  const name=String(ref?.name||'').trim(),id=String(ref?.id||'').trim();
  return name&&name!==id?`${label}「${name}」(${id})`:`${label} ${id||name}`;
}
function scheduleMissingReferencesBadgeHTML(job){
  const missing=scheduleMissingReferences(job);
  if(!missing.length)return '';
  const detail=missing.map(scheduleReferenceDisplayName).join(lfT('、',', '));
  const title=lfT(`引用资产已删除或不可用：${detail}`,`Missing or unavailable references: ${detail}`);
  const text=lfT(`引用失效 (${missing.length})`,`Missing refs (${missing.length})`);
  return `<span class="hui-badge schedule-ref-warning-badge" data-tone="warn" data-size="sm" data-i18n-data title="${escapeHTML(title)}">${escapeHTML(text)}</span>`;
}
function renderScheduleReferenceWarning(){
  const host=$('#scheduleReferenceWarning'),f=$('#scheduleJobForm');
  if(!host||!f)return;
  if(f.elements.jobKind.value!=='assistant'){host.hidden=true;host.replaceChildren();return}
  const missing=scheduleMissingReferences({references:scheduleAssistantReferences});
  if(!missing.length){host.hidden=true;host.replaceChildren();return}
  const isShared=!!f.elements.sharedTaskId.value;
  const items=missing.map(scheduleReferenceDisplayName).join(lfT('、',', '));
  const title=isShared
    ?lfT('订阅版本的共享引用已失效','Shared references in this subscription are unavailable')
    :lfT('部分引用资产已失效','Some referenced assets are unavailable');
  const desc=isShared
    ?lfT(`以下共享资产已被删除或取消共享：${items}。请由来源项目恢复共享或发布新版本后再执行。`,`The following shared assets were deleted or unshared: ${items}. Ask the source project to restore sharing or publish a new version.`)
    :lfT(`以下引用资产已删除或不可用：${items}。其余有效引用不受影响；保存前请移除或重新选择失效引用。`,`The following referenced assets are missing or unavailable: ${items}. Other valid references remain intact; remove or replace invalid references before saving.`);
  const action=isShared?'':`<button type="button" class="button ghost small" data-remove-missing-schedule-refs>${lfT('移除已失效引用','Remove invalid references')}</button>`;
  host.hidden=false;
  host.innerHTML=`<div><b>${escapeHTML(title)}</b><span data-i18n-data>${escapeHTML(desc)}</span></div>${action}`;
  const btn=host.querySelector('[data-remove-missing-schedule-refs]');
  if(btn)btn.onclick=()=>{
    scheduleAssistantReferences=scheduleAssistantReferences.filter(ref=>!ref?.missing);
    syncSchedulePromptEditor();
    renderScheduleReferenceWarning();
  };
}
function syncSchedulePromptEditor(){
  const f=$('#scheduleJobForm'),host=$('#schedulePromptEditor');
  if(!f||!host||f.elements.jobKind.value!=='assistant'){renderScheduleReferenceWarning();return}
  renderScheduleReferenceWarning();
  const mount=window.LoopForgePromptEditor?.mount;
  if(!mount){
    if(!document.getElementById('schedulePromptEditorModule')){
      const script=document.createElement('script');script.id='schedulePromptEditorModule';
      script.type='module';script.src='/chatbot/prompt-editor.js';
      script.onerror=()=>{script.remove();if($('#scheduleModal').classList.contains('open'))toast('项目资产输入组件加载失败，提示词仍可编辑；请重新打开任务重试','err')};
      document.head.append(script);
    }
    return;
  }
  const version=scheduleModalVersion,projectId=state.projectFilter;
  const value={scope:version,projectId,text:f.elements.sharedTaskId.value?scheduleSharedPrompt:f.elements.assistantPrompt.value,references:structuredClone(scheduleAssistantReferences),readOnly:!!f.elements.sharedTaskId.value};
  if(schedulePromptEditor)schedulePromptEditor.setValue(value);
  else schedulePromptEditor=mount(host,{value,onChange:draft=>{
    if(version!==scheduleModalVersion||projectId!==state.projectFilter||f.elements.jobKind.value!=='assistant')return;
    scheduleAssistantReferences=structuredClone(draft.references||[]);
    if(!f.elements.sharedTaskId.value)f.elements.assistantPrompt.value=draft.text;
    renderScheduleReferenceWarning();
  },onError:message=>toast(message,'err')});
  f.querySelector('[data-schedule-prompt]').hidden=true;
  f.querySelector('[data-schedule-reference-editor]').hidden=false;
  f.elements.assistantPrompt.required=false;
}
window.addEventListener('loopforge-prompt-editor-ready',()=>{if($('#scheduleModal')?.classList.contains('open'))syncSchedulePromptEditor()});
function clarifyModelPickerHTML(disabled){
  return `<div class="feature-model-picker clarify-model-picker" data-clarify-model ${disabled?'data-picker-readonly':''}>${scheduleModelAPI()?.featurePickerHTML()||''}</div>`;
}
let clarifyModelChoice;
function bindClarifyModelPicker(host, issue){
  const models=scheduleModelAPI();
  return models?.bindFeaturePicker(host,{
    model:clarifyModelChoice?.issueId===issue.id?clarifyModelChoice.model:'',
    legacyModel:localStorage.getItem('agentflow.clarifyModel'),
    readOnly:host.hasAttribute('data-picker-readonly'),
    onChange:model=>{clarifyModelChoice={issueId:issue.id,model}},
    loadCatalog:()=>models.fetchCatalog(`/api/issues/${encodeURIComponent(issue.id)}/clarify-models`)
  });
}
// The AI 定时任务 model picker: a CLI select narrows the model list to that
// CLI, like the chat composer's CLI switch. The menu is fixed-positioned so the
// modal's scroll area cannot clip it, and opens toward the side with room.
let scheduleCatalog=null;
function scheduleModelCatalog(){
  return scheduleCatalog||{};
}
function scheduleEngineModels(engine){
  return (scheduleModelCatalog().models||[]).filter(m=>(m.engine||'codebuddy')===engine);
}
// A CLI with several connections lists each connection's models under its own
// name, the same way the chat composer and the role editor do.
function scheduleEngineItems(engine){
  const catalog=scheduleModelCatalog();
  const entry=(catalog.engines||[]).find(item=>item.id===engine),connections=entry?.connections||[];
  if(connections.length<2)return scheduleEngineModels(engine).map(model=>({...model,connection:connections[0]?.name||connections[0]?.id||''}));
  const items=[];
  for(const conn of connections){
    const name=conn.name||conn.id;
    for(const model of (conn.models||[]))items.push({...model,engine,group:name,connection:name});
  }
  return items;
}
function scheduleDefaultModel(engine){
  const models=scheduleEngineModels(engine);
  const prefs=scheduleModelCatalog().preferences;
  const saved=prefs?.executor===engine&&models.find(item=>item.id===prefs.model||item.id===engine+':'+prefs.model);
  const preferred=engine==='codebuddy'&&models.find(item=>item.id===scheduleModelCatalog().default);
  return saved?.id||preferred?.id||models[0]?.id||'';
}
function scheduleModelEngine(id){
  return scheduleModelAPI()?.engineOf?.(id,scheduleModelCatalog())||'codebuddy';
}
function paintScheduleEngines(selected){
  const select=$('#scheduleEngine');
  if(!select)return;
  const current=scheduleModelEngine(selected);
  const engines=scheduleModelCatalog().engines||[];
  const list=engines.filter(engine=>engine.configured);
  if(!list.some(e=>e.id===current)&&$('#scheduleJobForm')?.elements.id.value){
    list.push(engines.find(e=>e.id===current)||{id:current,name:current});
  }
  select.replaceChildren(...list.map(e=>{
    const hasModel=e.id==='codebuddy'||scheduleEngineModels(e.id).length>0;
    const label=!e.configured
      ?lfT(`${e.name}（缺少凭据）`,`${e.name} (credentials missing)`)
      :hasModel?e.name:lfT(`${e.name}（暂无可选模型）`,`${e.name} (no models available)`);
    const option=new Option(label,e.id);
    option.setAttribute('data-i18n-skip','');
    option.disabled=!e.configured||!hasModel;
    return option;
  }));
  if(!list.length)select.add(new Option('暂无可用执行器',''));
  select.value=list.some(item=>item.id===current)?current:list[0]?.id||'';
  select.disabled=![...select.options].some(option=>option.value&&!option.disabled);
}
function closeScheduleModelMenu(){
  const host=$('#scheduleModelPicker');
  if(!host)return;
  host.querySelector('.ai-model-menu').hidden=true;
  host.querySelector('[data-model-toggle]').setAttribute('aria-expanded','false');
}
// Call with the menu shown: a short list must sit against its toggle, so the
// placement uses the rendered height, not the maximum.
function placeScheduleModelMenu(toggle,menu){
  const rect=toggle.getBoundingClientRect();
  const width=Math.min(Math.max(rect.width,320),window.innerWidth-24);
  menu.style.width=width+'px';
  menu.style.left=Math.max(12,Math.min(rect.left,window.innerWidth-width-12))+'px';
  menu.style.maxHeight='none';
  const need=Math.min(320,menu.scrollHeight,window.innerHeight-24);
  const below=window.innerHeight-rect.bottom-12,above=rect.top-12;
  const down=below>=need||below>=above;
  const room=Math.min(need,down?below:above);
  menu.style.maxHeight=room+'px';
  menu.style.top=(down?rect.bottom+6:Math.max(12,rect.top-room-6))+'px';
}
function bindScheduleModelPicker(){
  const host=$('#scheduleModelPicker');
  if(!host||host.dataset.bound)return;
  const toggle=host.querySelector('[data-model-toggle]');
  const menu=host.querySelector('.ai-model-menu');
  if(!toggle||!menu)return;
  host.dataset.bound='1';
  const form=$('#scheduleJobForm');
  toggle.onclick=e=>{
    e.stopPropagation();
    const api=scheduleModelAPI();
    if(!api)return;
    const open=menu.hidden;
    closeScheduleModelMenu();
    if(!open)return;
    const selected=form.elements.assistantModel.value||api.DEFAULT;
    api.renderOptions(menu, scheduleEngineItems(scheduleModelEngine(selected)), selected, (id,item)=>{
      const connection=form.elements.assistantConnection;
      if(connection)connection.value=item?.connection||'';
      paintScheduleModel(id);
      closeScheduleModelMenu();
    }, form.elements.assistantConnection?.value||'');
    menu.hidden=false;
    placeScheduleModelMenu(toggle,menu);
    toggle.setAttribute('aria-expanded','true');
  };
  const engine=$('#scheduleEngine');
  if(engine)engine.onchange=()=>{
    const api=scheduleModelAPI();
    // Another CLI means another account: the previous connection cannot carry.
    const connection=$('#scheduleJobForm')?.elements.assistantConnection;
    if(connection)connection.value='';
    const next=scheduleDefaultModel(engine.value)||(engine.value==='codebuddy'?(scheduleModelCatalog().default||api?.DEFAULT):'');
    if(next)paintScheduleModel(next);
  };
  document.addEventListener('click',e=>{if(!host.contains(e.target))closeScheduleModelMenu()});
  // Esc closes only the open menu. Capture runs before the page-level Esc
  // handler that would otherwise close the whole editor and drop the draft.
  // A confirm dialog or the command palette above the editor keeps its Esc:
  // the confirm binds its capture handler lazily, so it may run after this one.
  document.addEventListener('keydown',e=>{
    if(e.key!=='Escape'||menu.hidden||e.defaultPrevented)return;
    if($('#confirmModal')?.classList.contains('open')||$('#commandPalette')?.hidden===false)return;
    e.preventDefault();e.stopImmediatePropagation();
    closeScheduleModelMenu();
    toggle.focus({preventScroll:true});
  },true);
  // A fixed menu would drift from its toggle; close it when anything else scrolls.
  document.addEventListener('scroll',e=>{if(!menu.contains(e.target))closeScheduleModelMenu()},true);
  window.addEventListener('resize',closeScheduleModelMenu);
}
async function loadScheduleModels(){
  const picker=scheduleModelAPI();
  if(!picker)return;
  const version=scheduleModalVersion,projectId=state.projectFilter;
  const projectQuery=projectId?`&projectId=${encodeURIComponent(projectId)}`:'';
  let catalog;
  try{
    catalog=await api('/api/assistant/models?schedule=1'+projectQuery,{silent:true});
  }catch{
    catalog={};
  }
  if(version!==scheduleModalVersion||projectId!==state.projectFilter)return;
  scheduleCatalog=catalog;
  const form=$('#scheduleJobForm');
  const selected=form.elements.assistantModel.value;
  const configured=(catalog?.engines||[]).filter(engine=>engine.configured);
  const preferred=configured.find(engine=>engine.id===catalog.preferences?.executor);
  const fallback=!form.elements.id.value&&!picker.concreteModelId(selected)
    ?(preferred&&scheduleDefaultModel(preferred.id))||configured.map(engine=>scheduleDefaultModel(engine.id)).find(Boolean)
    :'';
  paintScheduleModel(fallback||selected||picker.DEFAULT);
}
function paintScheduleModel(selected){
  const api=scheduleModelAPI();
  const host=$('#scheduleModelPicker');
  const f=$('#scheduleJobForm');
  if(!api||!host||!f)return;
  const catalog=scheduleModelCatalog();
  const keep=selected||f.elements.assistantModel.value||catalog.default||api.DEFAULT;
  f.elements.assistantModel.value=keep;
  const toggle=host.querySelector('[data-model-toggle]');
  const engine=scheduleModelEngine(keep);
  const items=scheduleEngineItems(engine);
  const item=items.find(model=>model.id===keep&&(model.connection||'')===(f.elements.assistantConnection?.value||''))||items.find(model=>model.id===keep)||catalog.models?.find(model=>model.id===keep);
  if(item)api.paintItem(toggle,item);
  else api.paint(toggle,keep);
  // Keep only a connection that still owns the model; a stale name would fail
  // the run instead of falling back, which is right for a person and wrong for
  // a job saved long ago.
  const connection=f.elements.assistantConnection;
  if(connection&&connection.value&&!items.some(model=>model.id===keep&&(model.connection||'')===connection.value))connection.value='';
  toggle.disabled=!catalog.engines?.some(item=>item.id===engine&&item.configured)||!scheduleEngineModels(engine).length;
  if(toggle.disabled)closeScheduleModelMenu();
  paintScheduleEngines(keep);
}
function syncScheduleJobTiming(){
  const f=$('#scheduleJobForm');if(!f)return;
  const cron=f.elements.scheduleMode.value==='cron';
  f.elements.intervalSec.hidden=cron;
  f.elements.cron.hidden=!cron;
  f.querySelectorAll('[data-schedule-tab]').forEach(b=>{
    const on=b.dataset.scheduleTab===(cron?'cron':'interval');
    b.classList.toggle('is-active',on);
    b.setAttribute('aria-selected',on?'true':'false');
  });
  const hint=f.querySelector('[data-schedule-hint]');
  if(hint)hint.textContent=cron?lfT('输入 5 段（分、时、日、月、周），例如 0 9 * * 1-5 表示工作日 9:00。','Enter five fields (minute, hour, day, month, weekday). For example, 0 9 * * 1-5 means 9:00 on weekdays.'):lfT('按所选间隔循环执行，首次启用后等待一个完整间隔。','Runs on this interval, starting one full interval after activation.');
  refreshScheduleTimingPreview();
}
let scheduleTimingTimer=0,scheduleTimingRequest;
function finishScheduleTimingPreview(host,times,zone){
  const options={dateStyle:'medium',timeStyle:'short',hourCycle:'h23',timeZone:zone};
  const formatter=new Intl.DateTimeFormat(document.documentElement.lang||undefined,options);
  const dated=times.map(at=>formatter.format(new Date(at)));
  host.textContent=dated.length
    ?lfT(`预计执行时间（${zone||scheduleTimeZoneLabel(new Date(times[0]))}）`, `Estimated runs (${zone||scheduleTimeZoneLabel(new Date(times[0]))})`)+` · ${dated.join(' · ')}`
    :lfT('一年内没有符合此表达式的执行时间。','This expression has no matching time within the next year.');
}
function scheduleCronMeaning(expression){
  const [minute,hour,day,month,weekday]=expression.split(/\s+/);
  if([hour,day,month,weekday].every(v=>v==='*')&&/^\d+$/.test(minute)){
    return lfT(`每小时第 ${Number(minute)} 分钟执行。`,`Runs at minute ${Number(minute)} of every hour.`);
  }
  if(day==='*'&&month==='*'&&['*','1-5'].includes(weekday)&&[minute,hour].every(v=>/^\d+$/.test(v))){
    const time=`${String(Number(hour)).padStart(2,'0')}:${String(Number(minute)).padStart(2,'0')}`;
    return weekday==='*'?lfT(`每天 ${time} 执行。`,`Runs daily at ${time}.`):lfT(`周一至周五 ${time} 执行。`,`Runs Monday to Friday at ${time}.`);
  }
  const bothRestricted=!day.startsWith('*')&&!weekday.startsWith('*');
  return lfT(`分钟 ${minute} · 小时 ${hour} · 日期 ${day} · 月份 ${month} · 星期 ${weekday}。`,`Minute ${minute} · Hour ${hour} · Day ${day} · Month ${month} · Weekday ${weekday}.`)
    +(bothRestricted?lfT('日期和星期满足任一即可。',' Either the day or the weekday can match.'):'');
}
function refreshScheduleTimingPreview(){
  clearTimeout(scheduleTimingTimer);
  scheduleTimingRequest?.abort();
  const form=$('#scheduleJobForm'),host=form?.querySelector('#scheduleTimingPreview'),meaning=form?.querySelector('#scheduleCronMeaning');
  if(!host||!meaning)return;
  host.textContent='';meaning.textContent='';
  if(form.elements.scheduleMode.value!=='cron'){
    const seconds=Math.max(30,Number(form.elements.intervalSec.value)||3600);
    const saved=(state.data.scheduleJobs||[]).find(job=>job.id===form.elements.id.value);
    const now=Date.now(),next=knownTime(saved?.nextRunAt);
    const first=saved?.enabled&&!saved.cron&&Number(saved.intervalSec)===seconds&&next&&next.getTime()>now?next.getTime():now+seconds*1000;
    finishScheduleTimingPreview(host,[first,first+seconds*1000,first+2*seconds*1000]);
    return;
  }
  const expression=form.elements.cron.value.trim();
  if(!expression)return;
  const version=scheduleModalVersion;
  scheduleTimingTimer=setTimeout(async()=>{
    const controller=new AbortController();scheduleTimingRequest=controller;
    try{
      const preview=await api(`/api/schedule-jobs/cron-preview?cron=${encodeURIComponent(expression)}`,{silent:true,signal:controller.signal});
      if(controller.signal.aborted||version!==scheduleModalVersion||!Array.isArray(preview?.next))return;
      meaning.textContent=scheduleCronMeaning(expression);
      finishScheduleTimingPreview(host,preview.next,preview.timezone);
    }catch(error){
      if(controller.signal.aborted||version!==scheduleModalVersion)return;
      host.textContent=lfT(`无法预览：${error.message}`,'Preview unavailable. Check the Cron expression and try again.');
    }
  },250);
}
function syncScheduleJobKind(){
  const f=$('#scheduleJobForm');if(!f)return;
  const kind=f.elements.jobKind.value==='assistant'?'assistant':'dispatch';
  f.elements.jobKind.value=kind;
  f.querySelectorAll('[data-schedule-kind]').forEach(el=>{el.hidden=el.dataset.scheduleKind!==kind});
  f.querySelector('[data-schedule-reference-editor]').hidden=true;
  f.elements.workflowId.required=kind==='dispatch';
  f.elements.maxDispatch.disabled=kind==='assistant';
  f.elements.assistantPrompt.required=kind==='assistant'&&!f.elements.sharedTaskId?.value;
  f.elements.name.required=kind==='assistant';
  const assistant=kind==='assistant';
  f.elements.timeoutMinutes.disabled=!assistant;
  $('#scheduleModalTitle').textContent=assistant?'AI 定时任务':'触发配置';
  $('#scheduleModalHint').textContent=assistant
    ?'按计划以保存人的身份和完全权限执行提示词，可调用 LOOP、平台工具、工作区及浏览器。'
    :lfT(
      '按计划扫描本项目选定状态、尚未跑过 LOOP 的需求，通过基线门禁后派发 LOOP。基线冲突会先由对齐 Agent 解决并合入，期间暂停派发。',
      'On schedule, scans this project for requirements in the selected statuses that have never run a LOOP. Dispatch starts after the baseline check passes. If the baseline conflicts, dispatch pauses while an alignment agent resolves and merges the conflict.'
    );
  $('#scheduleModal').querySelector('.schedule-head').hidden=assistant;
  $('#scheduleJobList').hidden=assistant||!projectTriggerJob();
  f.querySelector('[type="submit"]').textContent=assistant?'仅保存':'保存触发配置';
  const saveRun=$('#scheduleSaveAndRun');
  if(saveRun){saveRun.hidden=!assistant;saveRun.disabled=state.data.schedulerEnabled===false}
  const enabledField=f.elements.enabled?.closest('label');if(enabledField)enabledField.hidden=assistant;
  if(assistant)paintScheduleModel(f.elements.assistantModel.value);
  const currentJob=f.elements.id.value?(state.data.scheduleJobs||[]).find(j=>j.id===f.elements.id.value):null;
  renderScheduleLatestExecBar(currentJob||(f.elements.id.value?{id:f.elements.id.value,skipDispatch:true}:null));
}
// The pinned conversation is chosen by the server on the first fixed run.
// Only jobs that open a conversation per execution choose how many to keep.
const SCHEDULE_SESSION_KEEP_CHOICES=['10','50','100','-1'];
function fillScheduleSessionMode(f,job){
  const select=f.elements.sessionMode;if(!select)return;
  select.value=job.sessionMode==='fixed'?'fixed':'';
  const keep=f.elements.sessionKeep;
  if(keep){const v=String(job.sessionKeep||50);keep.value=SCHEDULE_SESSION_KEEP_CHOICES.includes(v)?v:'50'}
  scheduleSessionModeHint(job);
  select.onchange=()=>scheduleSessionModeHint(job);
}
function scheduleSessionModeHint(job){
  const f=$('#scheduleJobForm'),hint=$('#scheduleSessionHint');if(!f||!hint)return;
  const fixed=f.elements.sessionMode.value==='fixed';
  const keepField=$('#scheduleSessionKeepField');if(keepField)keepField.hidden=fixed;
  const pinned=fixed&&job.sessionMode==='fixed'&&job.fixedSessionId&&job.projectId===state.projectFilter?job.fixedSessionId:'';
  if(!fixed){hint.textContent='每次执行各开一个会话，可在执行记录里打开。';return}
  hint.innerHTML=pinned
    ?`每次执行都接着同一个会话，带上之前的上下文。<a href="${escapeHTML(scheduleExecConversationURL({projectId:job.projectId,sessionId:pinned}))}" target="_blank" rel="noopener" data-open-fixed-session>打开当前会话 ↗</a>`
    :'每次执行都接着同一个会话，带上之前的上下文。首次执行时创建这个会话；会话被删除后会重新创建。';
}
function fillScheduleJobForm(job={}){
 resetSharedScheduleVersionEditor(job);
 scheduleNotificationBindings=structuredClone(job.notifications||[]);
 mountNotificationEditor($('#scheduleNotificationEditor'),scheduleNotificationBindings,{sourceType:'schedule_job',projectId:job.projectId||state.projectFilter});
  const f=$('#scheduleJobForm');
  f.elements.id.value=job.id||'';
  f.elements.name.value=job.name||((job.id?scheduleJobKind(job):scheduleEditorKind)==='assistant'?'':lfT('触发配置','LOOP trigger'));
  const cron=String(job.cron||'').trim();
  f.elements.scheduleMode.value=cron?'cron':'interval';
  f.elements.cron.value=cron;
  const interval=String(job.intervalSec||3600);
  if(!cron&&![...f.elements.intervalSec.options].some(o=>o.value===interval)){
    const opt=document.createElement('option');opt.value=interval;opt.textContent=scheduleIntervalLabel(interval);f.elements.intervalSec.append(opt);
  }
  if(!cron)f.elements.intervalSec.value=interval;
  f.elements.jobKind.value=job.id?scheduleJobKind(job):scheduleEditorKind;
  scheduleAssistantReferences=Array.isArray(job.references)?structuredClone(job.references):[];
  scheduleSharedPrompt='';
  f.elements.assistantPrompt.value=job.assistantPrompt||'';
  f.elements.assistantModel.value=job.assistantModel||scheduleModelAPI()?.DEFAULT||'default';
  if(f.elements.assistantConnection)f.elements.assistantConnection.value=job.assistantConnection||'';
  f.elements.timeoutMinutes.value=job.timeoutMinutes||'';
  fillScheduleSessionMode(f,job);
  f.elements.useIssueWorkflow.checked=job.id?!!job.useIssueWorkflow:true;
  f.elements.maxDispatch.value=job.maxDispatch||'';
  f.elements.enabled.checked=job.id?!!job.enabled:true;
  if(f.elements.openAfterRun)f.elements.openAfterRun.checked=readScheduleOpenAfterRun();
  const source=String(job.source||'').toLowerCase();
  if(f.elements.source)f.elements.source.value=(source==='github'||source==='gongfeng'||source==='tapd')?source:'';
  const selected=new Set(scheduleIssueStatusValues(job.id?job:{}));
  f.querySelectorAll('[name="issueStatus"]').forEach(cb=>{cb.checked=selected.has(cb.value)});
  const sops=runnableWorkflowOptions();
  const preferred=job.workflowId||defaultSOPForIssue({source:'tapd',projectId:state.projectFilter})||'';
  const chosen=sops.some(w=>w.id===preferred)?preferred:(sops[0]&&sops[0].id)||'';
  f.elements.workflowId.innerHTML=(sops.length?'':`<option value="">请选择默认 LOOP</option>`)+sops.map(w=>`<option value="${escapeHTML(w.id)}"${w.id===chosen?' selected':''} data-i18n-skip>${escapeHTML(w.name)}</option>`).join('');
  f.elements.workflowId.value=chosen;
  syncScheduleJobTiming();
  syncScheduleJobKind();
  fillSharedScheduleForm(job);
  syncSchedulePromptEditor();
}
function projectTriggerJob(){return scheduleJobsInView(state.data.scheduleJobs,state.projectFilter).find(job=>!job.skipDispatch)}
function resetScheduleJobForm(){fillScheduleJobForm(scheduleEditorKind==='dispatch'?(projectTriggerJob()||{}):{})}
function closeScheduleJobModal(){
  scheduleModalVersion++;
  clearTimeout(scheduleTimingTimer);
  scheduleTimingRequest?.abort();
  const modal=$('#scheduleModal');
  if(!modal.classList.contains('open'))return;
  // A menu left open behind a closed editor would swallow the next Esc.
  closeScheduleModelMenu();
  modal.classList.remove('open');
  schedulePromptEditor?.destroy();schedulePromptEditor=null;
  const editId=scheduleModalOpener?.dataset?.editSchedule;
  const replacement=editId?[...$$('#aiScheduleJobList [data-edit-schedule]')].find(el=>el.dataset.editSchedule===editId):null;
  const versionId=scheduleModalOpener?.dataset?.sharedVersions;
  const versionButton=versionId?[...$$('[data-shared-versions]')].find(el=>el.dataset.sharedVersions===versionId):null;
  const sharedId=scheduleModalOpener?.dataset?.subscribeShared;
  const marketButton=sharedId?[...$$('[data-subscribe-shared]')].find(el=>el.dataset.subscribeShared===sharedId):null;
  (replacement||versionButton||marketButton||(scheduleModalOpener?.isConnected?scheduleModalOpener:null)||$('#newAISchedule'))?.focus();
}
async function openScheduleJobModal(kind='dispatch',job){
  if(!state.projectFilter)return toast('请先选择项目');
  const version=++scheduleModalVersion,projectId=state.projectFilter;
  schedulePromptEditor?.destroy();schedulePromptEditor=null;
  scheduleEditorKind=kind==='assistant'?'assistant':'dispatch';
  scheduleModalOpener=document.activeElement;
  if(scheduleModalOpener?.closest('#issueHeadingMenu'))scheduleModalOpener=$('#issueHeadingMore');
  const f=$('#scheduleJobForm');
  f.modelPickerReady=null;
  scheduleCatalog=null;
  f.inert=false;
  f.querySelector('[type="submit"]').disabled=false;
  if(scheduleEditorKind==='assistant')fillScheduleJobForm(job||{});
  else resetScheduleJobForm();
  $('#scheduleModal').classList.add('open');
  if(scheduleEditorKind==='assistant'){
    f.elements.name.focus();
    f.modelPickerReady=loadScheduleModels();
    await Promise.all([refreshAISchedules(),f.modelPickerReady,loadSharedScheduleEditor(job||{},version,projectId)]);
  }else{
    // Load the saved project config before allowing edits or a first save.
    f.inert=true;
    f.querySelector('[type="submit"]').disabled=true;
    try{
      const jobs=await api('/api/schedule-jobs');
      if(version!==scheduleModalVersion||projectId!==state.projectFilter)return;
      state.data.scheduleJobs=jobs||[];
      resetScheduleJobForm();
      renderScheduleJobs();
    }catch(err){
      if(version===scheduleModalVersion){toast(err.message,'err');closeScheduleJobModal()}
    }finally{
      if(version===scheduleModalVersion){
        f.inert=false;f.querySelector('[type="submit"]').disabled=false;
        (f.elements.scheduleMode.value==='cron'?f.elements.cron:f.elements.intervalSec).focus();
      }
    }
  }
}
async function refreshAISchedules(){
  try{
    const jobs=await api('/api/schedule-jobs',{silent:true});
    state.data.scheduleJobs=jobs||[];
    await refreshSharedScheduleCatalog().catch(()=>{});
    renderScheduleJobs();
    refreshScheduleExecutions().catch(()=>{});
  }catch(err){
    $('#aiScheduleRuntimeHint').textContent=`读取 AI 定时任务失败：${err.message}`;
    toast(err.message,'err');
  }
}
function findAlignRun(runId){return (state.data.runs||[]).find(r=>r.id===runId)}
function findAlignBlocks(runId){for(const j of state.data.scheduleJobs||[]){for(const b of j.blockers||[]){if(b.alignRunId===runId&&(b.conflictBlocks||[]).length)return b.conflictBlocks}}return []}
function conflictBlockHTML(b,idx){
  const ours=(b.ours||'').trim(),theirs=(b.theirs||'').trim();
  return `<div class="align-conflict-block"><div class="align-conflict-file">冲突块 ${idx+1} · <code>${escapeHTML(b.file)}</code></div><div class="align-conflict-sides"><div class="align-conflict-side ours"><b>集成分支侧（ours）</b><pre>${escapeHTML(ours||'（空）')}</pre></div><div class="align-conflict-side theirs"><b>默认分支侧（theirs）</b><pre>${escapeHTML(theirs||'（空）')}</pre></div></div></div>`;
}
function alignConflictPanelHTML(r){
  const blocks=findAlignBlocks(r.id);
  const resolveOut=r.nodes?.resolve?.output;
  const action=r.status==='waiting'?`<button class="button primary small" data-realign-run="${escapeHTML(r.id)}">让 Agent 重新对齐</button>`:r.status==='running'?'<span class="align-hint">Agent 执行中…</span>':'';
  if(!blocks.length&&!resolveOut)return '';
  return `<section class="align-conflicts"><div class="section-heading"><div><h3>基线冲突详情</h3><span>守卫提取的冲突块（左右对照）。Agent 解完并校验通过后会自动合入基线，不用人工确认</span></div>${action}</div>${blocks.map(conflictBlockHTML).join('')||''}${resolveOut?`<details class="align-resolve-out"><summary>Agent 的冲突处理说明（resolve 节点输出）</summary><pre>${escapeHTML(resolveOut)}</pre></details>`:''}</section>`;
}
async function realignBaseline(runId){
  if(!await afConfirm({title:'基线对齐确认',message:'让 Agent 重新执行基线对齐？会重新合并默认分支并解决全部冲突（verify 校验不通过会自动打回重做），通过后自动合入基线。',confirmText:'开始对齐'}))return;
  try{
    const run=findAlignRun(runId)||{};
    const waitingConfirm=run.nodes?.confirm?.status==='waiting_approval';
    if(waitingConfirm){
      await api(`/api/runs/${encodeURIComponent(runId)}/reject`,{method:'POST',body:JSON.stringify({nodeId:'confirm',targetId:'resolve',reason:'人工触发重新对齐',context:'请直接执行 git merge origin/master 并逐块解决全部冲突后提交；verify 节点会校验 HEAD 必须是合并提交，只输出计划会被再次打回'})});
    }else{
      await api(`/api/runs/${encodeURIComponent(runId)}/retry`,{method:'POST',body:JSON.stringify({nodeId:'resolve',reason:'人工触发重新对齐',context:'请直接执行 git merge origin/master 并逐块解决全部冲突后提交；verify 节点会校验 HEAD 必须是合并提交，只输出计划会被再次打回'})});
    }
    toast('已触发重新对齐，Agent 开始执行','ok');
    startLiveRun(runId);
    await refreshRuns();
  }catch(e){toast(e.message,'err')}
}
function scheduleBlockerHTML(j){
  const blockers=Array.isArray(j.blockers)?j.blockers:[];
  if(j.lastStatus!=='waiting'||!blockers.length)return '';
  const rows=blockers.map(b=>{
    const since=b.since?` · 已暂停 ${relativeTime(b.since)}`:'';
    const files=Array.isArray(b.conflictFiles)?b.conflictFiles:[];
    const branches=`${escapeHTML(b.defaultBranch||'默认分支')} → ${escapeHTML(b.integrateBranch||'集成分支')}`;
    const blocks=Array.isArray(b.conflictBlocks)?b.conflictBlocks:[];
    const run=blockers&&b.alignRunId?findAlignRun(b.alignRunId):null;
    const detail=blocks.length?`<details class="schedule-blocker-detail"><summary>展开 ${blocks.length} 个冲突块</summary>${blocks.map(conflictBlockHTML).join('')}</details>`:(files.length?`<small>冲突文件：${escapeHTML(files.slice(0,5).join('、'))}${files.length>5?' 等':''}</small>`:'');
    let action='';
    if(b.alignRunId){
      if(run&&run.status==='waiting')action=`<button type="button" class="button primary small" data-realign-run="${escapeHTML(b.alignRunId)}">一键重新对齐</button>`;
      else if(run&&run.status==='running')action='<span class="align-hint">Agent 执行中…</span>';
    }
    return `<div class="schedule-blocker-row"><div class="schedule-blocker-text"><b>自动派发已暂停</b><span>${escapeHTML(b.repositoryName||b.repositoryId||'仓库')}（${branches}）${since}</span>${detail}</div><div class="schedule-blocker-actions">${action}${b.alignRunId?`<button type="button" class="button ghost small" data-open-align-run="${escapeHTML(b.alignRunId)}">查看对齐 Run</button>`:''}</div></div>`;
  }).join('');
  return `<div class="schedule-blocker-card">${rows}</div>`;
}
function renderScheduleJobs(){
  const scoped=scheduleJobsInView(state.data.scheduleJobs,state.projectFilter);
  const dispatch=scoped.filter(j=>!j.skipDispatch),assistant=state.projectFilter?scoped.filter(j=>j.skipDispatch):[];
  const canRun=state.data.schedulerEnabled!==false,count=$('#scheduleJobCount');
  if(count){count.textContent=!dispatch.length?'未配置':scheduleJobRunning(dispatch[0])?'运行中':dispatch[0].enabled?'已启用':'未启用';count.classList.toggle('is-running',dispatch.some(scheduleJobRunning))}
  const disabled='本实例不执行定时任务；任务可在主实例自动运行。';
  $('#scheduleRuntimeHint').textContent=canRun?'每个项目使用一份触发配置，修改后保存即可生效。立即运行在服务端执行，关闭页面不会中断。':disabled;
  const triggerHint=$('#aiScheduleTriggerHint');if(triggerHint)triggerHint.textContent=canRun?'按计划扫描本项目选定状态、尚未跑过 LOOP 的需求，通过基线门禁后派发 LOOP。每个项目使用一份触发配置。':disabled;
  $('#aiScheduleRuntimeHint').textContent=!state.projectFilter?'请先在顶栏选择项目，再管理 AI 定时任务。':canRun?'任务以最后保存人的身份和完全权限执行。关闭页面后，任务会继续运行。':disabled;
  $('#aiScheduleProjectName').textContent=currentProject()?.name||'当前项目';
  $('#aiScheduleCount').textContent=lfT(`${assistant.length} 个任务`,`${assistant.length} ${assistant.length===1?'task':'tasks'}`);
  $('#newAISchedule').disabled=!state.projectFilter;
  const editTrigger=$('#editScheduleTrigger');if(editTrigger){editTrigger.disabled=!state.projectFilter;editTrigger.lastChild.textContent=dispatch.length?'编辑触发配置':'配置触发'}
  const triggerList=$('#aiScheduleTriggerList');
  $('#scheduleJobList').hidden=$('#scheduleJobForm').elements.jobKind.value==='assistant'||!dispatch.length;
  renderScheduleJobList($('#scheduleJobList'),dispatch,'dispatch',canRun);
  renderScheduleJobList(triggerList,dispatch,'dispatch',canRun);
  if(triggerList&&!dispatch.length)triggerList.innerHTML=`<div class="sync-empty">${state.projectFilter?lfT('当前项目还没有触发配置，点击「配置触发」设置自动派发。','This project has no trigger settings yet. Click “Set up trigger” to dispatch LOOPs automatically.'):lfT('请先在顶栏选择项目，再配置 LOOP 触发。','Select a project in the top bar first, then set up the LOOP trigger.')}</div>`;
  renderScheduleJobList($('#aiScheduleJobList'),assistant,'assistant',canRun);
  renderAISchedulePanels();
  if($('#scheduleModal')?.classList.contains('open')&&$('#scheduleJobForm')?.elements?.jobKind?.value==='assistant'){
    const editingId=$('#scheduleJobForm').elements.id.value;
    const liveJob=editingId?(state.data.scheduleJobs||[]).find(j=>j.id===editingId):null;
    renderScheduleLatestExecBar(liveJob||null);
  }
  startScheduleJobPoll();
}
// The schedule is started and stopped on the row, not in the editor.
function scheduleEnabledSwitchHTML(j){
  const on=!!j.enabled,label=on?'已启用':'已停用';
  return `<label class="schedule-enabled" title="${on?lfT('点击停用：不再按计划执行，正在运行的这次不受影响','Click to disable: stop future scheduled runs without affecting the current run'):lfT('点击启用：按计划执行','Click to enable scheduled runs')}"><input type="checkbox" class="hui-switch" role="switch" data-toggle-schedule="${escapeHTML(j.id)}" aria-label="${escapeHTML(lfT(`启用 ${j.name}`,`Enable ${j.name}`))}" data-i18n-data ${on?'checked':''}><span data-schedule-enabled-label>${label}</span></label>`;
}
async function toggleScheduleJobEnabled(input){
  const id=input.dataset.toggleSchedule,enabled=input.checked;
  const jobs=state.data.scheduleJobs||[],idx=jobs.findIndex(j=>j.id===id);
  if(idx<0)return;
  const before=jobs[idx].enabled;
  input.disabled=true;
  try{
    const saved=await api(`/api/schedule-jobs/${encodeURIComponent(id)}/enabled`,{method:'POST',body:JSON.stringify({enabled})});
    const at=(state.data.scheduleJobs||[]).findIndex(j=>j.id===id);
    if(at>=0)state.data.scheduleJobs[at]=saved;
    const name=saved.name||jobs[idx].name;
    const message=enabled
      ?lfT(`已启用「${name}」`,`Enabled "${name}"`)
      :lfT(`已停用「${name}」，正在运行的这次不受影响`,`Disabled "${name}". Any run in progress will continue.`);
    toast(message,'info',2600,{data:true});
  }catch(err){
    const at=(state.data.scheduleJobs||[]).findIndex(j=>j.id===id);
    if(at>=0)state.data.scheduleJobs[at]={...state.data.scheduleJobs[at],enabled:before};
    toast(err.message,'err');
  }
  renderScheduleJobs();
}
// AI job rows keep 立即运行 on the row; the rest sits in a ⋯ menu. Items keep
// the data-* hooks the row buttons used, so the list binds them as before.
function scheduleRowMenuHTML(j){
  const id=escapeHTML(j.id);
  const item=(attr,label,icon,cls='')=>`<button type="button" role="menuitem" tabindex="-1" class="schedule-row-menu-item${cls}" ${attr}="${id}"><svg class="agent-icon harness-icon" data-icon="${icon}" width="16" height="16" aria-hidden="true" focusable="false"></svg><span>${label}</span></button>`;
  return `<span class="schedule-row-more"><button type="button" class="button ghost small schedule-row-more-btn" data-schedule-menu="${id}" aria-label="${escapeHTML(lfT(`更多操作：${j.name}`,`More actions: ${j.name}`))}" data-i18n-data aria-haspopup="menu" aria-expanded="false"><svg class="agent-icon harness-icon" data-icon="more-horizontal" width="16" height="16" aria-hidden="true" focusable="false"></svg></button><span class="schedule-row-menu" role="menu" data-menu-for="${id}" hidden>${item('data-edit-schedule','编辑','edit')}${item('data-schedule-history','执行记录','history')}${sharedScheduleRowMenuItem(j,item)}<span class="schedule-row-menu-sep" role="separator"></span>${item('data-delete-schedule','删除','trash',' is-danger')}</span></span>`;
}
function closeScheduleRowMenus({restore=false}={}){
  document.querySelectorAll('.schedule-row-menu:not([hidden])').forEach(menu=>{
    menu.hidden=true;
    const trigger=menu.previousElementSibling;
    trigger?.setAttribute('aria-expanded','false');
    if(restore&&menu.contains(document.activeElement))trigger?.focus();
  });
}
function openScheduleRowMenu(trigger,{focus=true}={}){
  const menu=trigger?.nextElementSibling;if(!menu)return;
  closeScheduleRowMenus();
  menu.hidden=false;trigger.setAttribute('aria-expanded','true');
  window.AgentFlowHarnessIcons?.hydrate(menu);
  const r=trigger.getBoundingClientRect(),h=menu.offsetHeight,w=menu.offsetWidth;
  let top=r.bottom+6;if(top+h>window.innerHeight-8)top=r.top-h-6;
  menu.style.top=`${Math.max(8,top)}px`;
  menu.style.left=`${Math.max(8,Math.min(r.right-w,window.innerWidth-w-8))}px`;
  if(focus)menu.querySelector('[role="menuitem"]:not([disabled])')?.focus({preventScroll:true});
}
function bindScheduleRowMenus(list){
  list.querySelectorAll('[data-schedule-menu]').forEach(b=>b.onclick=e=>{
    e.stopPropagation();
    if(b.getAttribute('aria-expanded')==='true')closeScheduleRowMenus();
    else openScheduleRowMenu(b);
  });
  list.querySelectorAll('.schedule-row-menu').forEach(menu=>{
    menu.addEventListener('click',e=>{if(e.target.closest('[role="menuitem"]'))closeScheduleRowMenus()});
    menu.addEventListener('keydown',e=>{
      const items=[...menu.querySelectorAll('[role="menuitem"]:not([disabled])')];
      const i=items.indexOf(document.activeElement);
      const next={ArrowDown:i+1,ArrowUp:i-1,Home:0,End:items.length-1}[e.key];
      if(next===undefined||!items.length)return;
      e.preventDefault();items[(next+items.length)%items.length].focus();
    });
  });
  if(document.body.dataset.scheduleMenuBound)return;
  document.body.dataset.scheduleMenuBound='1';
  document.addEventListener('click',e=>{if(!e.target.closest?.('.schedule-row-more'))closeScheduleRowMenus()});
  document.addEventListener('keydown',e=>{if(e.key==='Escape'||e.key==='Tab')closeScheduleRowMenus({restore:e.key==='Escape'})});
  document.addEventListener('scroll',e=>{if(!e.target.closest?.('.schedule-row-menu'))closeScheduleRowMenus()},true);
  window.addEventListener('resize',()=>closeScheduleRowMenus());
}
// AI jobs sharing a name fold into one collapsed group, placed where the first
// of them sits; expanded groups stay open across poll re-renders.
const scheduleGroupExpanded=new Set();
function scheduleJobGroups(jobs){
  const groups=new Map();
  for(const j of jobs){
    const name=String(j.name||'').trim(),key=JSON.stringify([j.projectId||'',name]);
    if(!groups.has(key))groups.set(key,{key,name,jobs:[]});
    groups.get(key).jobs.push(j);
  }
  return [...groups.values()];
}
function scheduleJobGroupHTML(g,rowHTML){
  const open=scheduleGroupExpanded.has(g.key);
  const running=g.jobs.filter(scheduleJobRunning).length,failed=g.jobs.filter(j=>j.lastStatus==='failed').length,enabled=g.jobs.filter(j=>j.enabled).length;
  const updates=g.jobs.filter(sharedScheduleAvailableUpdate).length;
  const brokenRefs=g.jobs.filter(j=>scheduleMissingReferences(j).length>0).length;
  const timings=[...new Set(g.jobs.map(scheduleJobTimingLabel))];
  const last=g.jobs.map(j=>knownTime(j.lastRunAt)).filter(Boolean).sort((a,b)=>b-a)[0];
  const summary=[timings.slice(0,3).join(lfT('、',', '))+(timings.length>3?lfT(` 等 ${timings.length} 种`,` and ${timings.length} schedules`):''),lfT(`已启用 ${enabled}/${g.jobs.length}`,`Enabled ${enabled}/${g.jobs.length}`),running?lfT(`${running} 个运行中`,`${running} running`):'',failed?lfT(`${failed} 个失败`,`${failed} failed`):'',brokenRefs?lfT(`${brokenRefs} 个引用失效`,`${brokenRefs} broken refs`):'',updates?lfT(`${updates} 个待升级`,`${updates} updates`):''].filter(Boolean).join(' · ');
  const key=escapeHTML(g.key),id=`schedule-group-${g.jobs[0].id}`;
  return `<div class="schedule-job-group${open?' is-open':''}${running?' is-running':''}${enabled?'':' is-paused'}" data-group-for="${key}"><button type="button" class="schedule-job-group-head" data-schedule-group="${key}" aria-expanded="${open}" aria-controls="${escapeHTML(id)}"><svg class="agent-icon harness-icon schedule-job-group-chevron" data-icon="chevron-right" width="16" height="16" aria-hidden="true" focusable="false"></svg><span class="schedule-job-group-text"><b><span class="schedule-kind-tag is-assistant">AI</span><span class="schedule-job-group-name" data-i18n-skip>${escapeHTML(g.name)}</span><span class="hui-badge" data-tone="neutral" data-size="sm">${lfT(`${g.jobs.length} 个`,`${g.jobs.length}`)}</span></b><span class="${running?'schedule-run-live':''}">${escapeHTML(summary)}</span><small>${last?lfT(`最近：${last.toLocaleString()}`,`Last: ${last.toLocaleString()}`):'尚未运行'}</small></span></button><div class="schedule-job-group-body" id="${escapeHTML(id)}" ${open?'':'hidden'}>${g.jobs.map(rowHTML).join('')}</div></div>`;
}
function renderScheduleJobList(list,jobs,kind,canRun){
  if(!list)return;
  const focused=document.activeElement;
  const focusAction=['editSchedule','runSchedule','deleteSchedule','scheduleMenu','toggleSchedule','scheduleGroup'].find(key=>focused?.dataset?.[key]);
  const focusId=list.contains(focused)&&focusAction&&!focused.closest('.schedule-row-menu')?focused.dataset[focusAction]:null;
  // A poll re-render keeps an open ⋯ menu open (and focused) on its job.
  const openMenu=list.querySelector('.schedule-row-menu:not([hidden])');
  const reopenId=openMenu?.dataset.menuFor||'',reopenFocus=!!openMenu?.contains(focused);
  if(kind==='dispatch'){
    const job=jobs[0];
    list.innerHTML=job?`<div class="schedule-config-runtime"><div><b>${job.enabled?'已启用':'未启用'} · ${escapeHTML(scheduleJobTimingLabel(job))}</b><span>${escapeHTML(scheduleSourceLabel(job))} · ${scheduleIssueStatusValues(job).map(issueStatusLabel).join('、')}</span><small>${knownTime(job.lastRunAt)?`最近：${knownTime(job.lastRunAt).toLocaleString()} · 候选 ${job.lastPulled||0}，启动 ${job.lastDispatched||0}`:'尚未运行'}${scheduleJobStatusText(job)?` · ${scheduleJobStatusHTML(job)}`:''}${scheduleNextRunSuffix(job)}</small></div>${scheduleJobTraceActionsHTML(job)}<button type="button" class="button ghost small" data-run-schedule="${escapeHTML(job.id)}" ${scheduleJobRunning(job)||!canRun?'disabled':''}>${scheduleJobRunning(job)?'运行中…':'立即运行'}</button></div>${scheduleBlockerHTML(job)}`:'';
  }else{
  const rowHTML=j=>{
    const assistant=!!j.skipDispatch;
    const kind=assistant?'AI':'触发';
    const running=scheduleJobRunning(j);
    const extra=running?'':assistant?(j.lastAssistantMessage?`${lfT('，',', ')}${scheduleUserTextHTML(String(j.lastAssistantMessage).slice(0,80))}`:''):`，${scheduleSourceLabel(j)}，${scheduleIssueStatusValues(j).map(issueStatusLabel).join('、')}，候选 ${j.lastPulled||0}，启动 ${j.lastDispatched||0}`;
    const status=scheduleJobStatusText(j)?`，${scheduleJobStatusHTML(j)}`:'';
    const runDisabled=running||!canRun;
    const runTitle=running?lfT('任务正在服务端运行，关闭页面不会中断','Running on the server; closing this page will not interrupt it'):(canRun?'':lfT('本实例未启用 scheduler','Scheduler is disabled on this instance'));
    const session=assistant&&j.sessionMode==='fixed'?' · 同一会话':'';
    const latestAction=assistant?scheduleLatestExecutionAction(j):null;
    const latestBtn=latestAction?`<button type="button" class="button ghost small schedule-latest-btn" data-tone="${escapeHTML(latestAction.tone)}" data-open-latest-schedule="${escapeHTML(j.id)}">${escapeHTML(latestAction.label)}</button>`:'';
    return `<div class="schedule-job-item${running?' is-running':''}${assistant&&!j.enabled?' is-paused':''}"><div class="schedule-job-row"><button type="button" class="schedule-job-main" data-edit-schedule="${escapeHTML(j.id)}" title="${assistant?'编辑 AI 定时任务':'编辑触发配置'}"><b><span class="schedule-kind-tag ${assistant?'is-assistant':'is-dispatch'}">${kind}</span>${scheduleUserTextHTML(j.name)}${assistant?scheduleMissingReferencesBadgeHTML(j):''}</b>${sharedScheduleRowInfo(j)}<span>${escapeHTML(scheduleJobTimingLabel(j))}${assistant?'':` · ${j.enabled?'已启用':'已停用'}`}${assistant?session:` · 单次最多 ${escapeHTML(j.maxDispatch||10)} 个需求`}${running?' · 正在运行':''}</span><small class="${running?'schedule-run-live':''}">${(j.lastRunAt&&!String(j.lastRunAt).startsWith('0001-'))||running?`最近：${new Date(j.lastRunAt||Date.now()).toLocaleString()}${extra}${status}`:'尚未运行'}${scheduleNextRunSuffix(j)}</small></button>${sharedScheduleRowAction(j)}${latestBtn}${assistant?scheduleEnabledSwitchHTML(j):''}<button type="button" class="button ghost small" data-run-schedule="${escapeHTML(j.id)}" ${runDisabled?'disabled':''} ${runTitle?`title="${escapeHTML(runTitle)}"`:''}>${running?'运行中…':'立即运行'}</button>${scheduleRowMenuHTML(j)}</div>${assistant?'':scheduleBlockerHTML(j)}</div>`;
  };
  list.innerHTML=scheduleJobGroups(jobs).map(g=>g.jobs.length>1?scheduleJobGroupHTML(g,rowHTML):rowHTML(g.jobs[0])).join('')||'<div class="sync-empty">当前项目还没有 AI 定时任务，点击右上角「新建 AI 定时任务」。</div>';
  list.querySelectorAll('[data-schedule-group]').forEach(b=>b.onclick=()=>{
    const key=b.dataset.scheduleGroup;
    if(scheduleGroupExpanded.has(key))scheduleGroupExpanded.delete(key);else scheduleGroupExpanded.add(key);
    renderScheduleJobs();
  });
  window.AgentFlowHarnessIcons?.hydrate(list);
  }
  list.querySelectorAll('[data-edit-schedule]').forEach(b=>b.onclick=()=>{
    const job=(state.data.scheduleJobs||[]).find(j=>j.id===b.dataset.editSchedule);
    if(!job)return;
    if(job.skipDispatch)openScheduleJobModal('assistant',job);
    else fillScheduleJobForm(job);
  });
  bindSharedScheduleRowActions(list);
  bindScheduleJobTraceActions(list);
  list.querySelectorAll('[data-open-latest-schedule]').forEach(b=>b.onclick=()=>{
    const job=(state.data.scheduleJobs||[]).find(j=>j.id===b.dataset.openLatestSchedule);
    if(job)openScheduleLatestExecution(job);
  });
  list.querySelectorAll('[data-run-schedule]').forEach(b=>b.onclick=()=>runScheduleJob(b.dataset.runSchedule));
  list.querySelectorAll('[data-toggle-schedule]').forEach(b=>b.onchange=()=>toggleScheduleJobEnabled(b));
  list.querySelectorAll('[data-delete-schedule]').forEach(b=>b.onclick=()=>deleteScheduleJob(b.dataset.deleteSchedule));
  list.querySelectorAll('[data-open-align-run]').forEach(b=>b.onclick=()=>openRunFromId(b.dataset.openAlignRun,{forceRuns:true}));
  list.querySelectorAll('[data-realign-run]').forEach(b=>b.onclick=()=>realignBaseline(b.dataset.realignRun));
  bindScheduleRowMenus(list);
  if(reopenId){const trigger=[...list.querySelectorAll('[data-schedule-menu]')].find(b=>b.dataset.scheduleMenu===reopenId);if(trigger)openScheduleRowMenu(trigger,{focus:reopenFocus})}
  if(focusId){const next=[...list.querySelectorAll('[data-edit-schedule],[data-run-schedule],[data-delete-schedule],[data-schedule-menu],[data-toggle-schedule],[data-schedule-group]')].find(el=>el.dataset[focusAction]===focusId&&!el.closest('.schedule-row-menu'));next?.focus()}

}
async function saveScheduleJob(e,{runNow=false}={}){
  e.preventDefault();
  const f=e.currentTarget,cron=f.elements.scheduleMode.value==='cron',assistant=f.elements.jobKind.value==='assistant';
  const version=scheduleModalVersion;
  if(assistant&&f.modelPickerReady){
    await f.modelPickerReady;
    if(version!==scheduleModalVersion)return;
  }
  const payload={
    id:f.elements.id.value,
    name:f.elements.name.value.trim()||(assistant?'':lfT('触发配置','LOOP trigger')),
    projectId:state.projectFilter||'platform',
    skipDispatch:assistant,
    notifications:assistant?notificationPayload(scheduleNotificationBindings):[],
    workflowId:assistant?'':f.elements.workflowId.value,
    useIssueWorkflow:assistant?false:!!f.elements.useIssueWorkflow.checked,
    source:assistant?'':(f.elements.source?f.elements.source.value:''),
    issueStatuses:assistant?[]:[...f.querySelectorAll('[name="issueStatus"]:checked')].map(cb=>cb.value),
    maxDispatch:assistant||f.elements.maxDispatch.value.trim()===''?undefined:Number(f.elements.maxDispatch.value),
    intervalSec:cron?0:Number(f.elements.intervalSec.value)||3600,
    cron:cron?f.elements.cron.value.trim():'',
    assistantPrompt:assistant?f.elements.assistantPrompt.value.trim():'',
    assistantModel:assistant?f.elements.assistantModel.value.trim():'',
    assistantConnection:assistant?(f.elements.assistantConnection?.value||''):'',
    references:assistant?scheduleReferenceIdentities(scheduleAssistantReferences):[],
    timeoutMinutes:assistant&&f.elements.timeoutMinutes.value!==''?Number(f.elements.timeoutMinutes.value):undefined,
    sessionMode:assistant&&f.elements.sessionMode?f.elements.sessionMode.value:'',
    sessionKeep:assistant&&f.elements.sessionKeep?Number(f.elements.sessionKeep.value)||50:0,
    enabled:assistant?scheduleSavedEnabled(f.elements.id.value):f.elements.enabled.checked
  };
  if(assistant&&typeof sharedScheduleFormPayload==='function')Object.assign(payload,sharedScheduleFormPayload(f));
  if(!payload.name)return toast('请填写任务名称');
  if(assistant&&!payload.assistantPrompt&&!payload.sharedTaskId){schedulePromptEditor?.focus();return toast('请填写 AI 定时任务的提示词')}
  if(assistant&&payload.references.some(ref=>!['agent','skill','sop','issue','run','repository'].includes(ref.type)||!ref.id))return toast('AI 定时任务引用的项目资产无效，请重新选择后保存');
  if(assistant&&payload.references.length>12)return toast('AI 定时任务最多引用 12 个项目资产');
  if(assistant&&!payload.assistantPrompt&&!payload.sharedTaskId)return toast('请填写 AI 定时任务的提示词');
  if(assistant&&!f.elements.timeoutMinutes.validity.valid)return toast('执行超时必须为 1–240 分钟');
  if(!assistant&&!payload.workflowId)return toast('请选择默认 LOOP');
  if(!assistant&&!payload.issueStatuses.length)return toast('请至少选择一个触发状态');
  if(!assistant&&payload.maxDispatch!==undefined&&(!Number.isInteger(payload.maxDispatch)||payload.maxDispatch<1||payload.maxDispatch>10))return toast('单次最多触发需求数必须为 1–10，或留空使用默认值 10');
  if(cron&&!payload.cron)return toast('请填写 Cron 表达式');
  const projectId=state.projectFilter,button=f.querySelector?.('[type="submit"]'),runButton=f.querySelector?.('#scheduleSaveAndRun'),label=button?.textContent,runLabel=runButton?.textContent;
  const openAfterRun=assistant&&!!f.elements?.openAfterRun?.checked;
  if(assistant&&typeof writeScheduleOpenAfterRun==='function')writeScheduleOpenAfterRun(openAfterRun);
  if(button?.disabled||runButton?.disabled)return;
  if(button){button.disabled=true;if(!runNow)button.textContent='保存中…'}
  if(runButton){runButton.disabled=true;if(runNow)runButton.textContent='保存并启动中…'}
  try{
    const saved=await api('/api/schedule-jobs',{method:payload.id?'PUT':'POST',body:JSON.stringify(payload)}),jobs=state.data.scheduleJobs||(state.data.scheduleJobs=[]),idx=jobs.findIndex(j=>j.id===saved.id);
    if(idx>=0)jobs[idx]=saved;else jobs.push(saved);
    renderScheduleJobs();
    if(runNow&&assistant&&typeof runScheduleJob==='function'){
      if(version===scheduleModalVersion&&projectId===state.projectFilter){
        fillScheduleJobForm(saved);
        if(openAfterRun)closeScheduleJobModal();
      }
      await runScheduleJob(saved.id,{openAfterRun,stayInModal:!openAfterRun});
      return;
    }
    if(version===scheduleModalVersion&&projectId===state.projectFilter){fillScheduleJobForm(saved);closeScheduleJobModal()}
    toast(assistant?'AI 定时任务已保存':'触发配置已保存');
  }catch(err){toast(err.message,'err')}
  finally{
    if(version===scheduleModalVersion){
      if(button){button.disabled=false;button.textContent=label}
      if(runButton){runButton.disabled=state.data.schedulerEnabled===false;runButton.textContent=runLabel}
    }
  }
}
// Saving an AI job keeps whatever the row switch last set; new jobs start enabled.
function scheduleSavedEnabled(id){
  const job=id?(state.data.scheduleJobs||[]).find(j=>j.id===id):null;
  return job?!!job.enabled:true;
}
function scheduleJobOutcomeToast(job){
  if(!job)return;
  if(job.skipDispatch){
    toast(job.lastStatus==='failed'?`失败：${job.lastError||''}`:'AI 定时任务已执行', job.lastStatus==='failed'?'err':'ok', 4200);
    return;
  }
  if(job.lastStatus==='waiting'){
    toast(`待对齐基线：${job.lastError||'请先把默认分支合入集成分支'}`, 'info', 4200);
    return;
  }
  if(job.lastStatus==='failed'){
    toast(`失败：${job.lastError||''}`, 'err', 4200);
    return;
  }
  toast(`完成：候选 ${job.lastPulled||0}，启动 ${job.lastDispatched||0}`, 'ok', 4200);
}
function noteScheduleJobOutcomes(prev, next){
  const prevMap=Object.fromEntries((prev||[]).map(j=>[j.id,j]));
  let finished=false;
  for(const job of next||[]){
    const was=prevMap[job.id];
    if(was&&scheduleJobRunning(was)&&!scheduleJobRunning(job)){
      scheduleJobOutcomeToast(job);
      finished=true;
    }
  }
  if(finished){refreshIssues();refreshScheduleExecutions().catch(()=>{})}
}
let scheduleJobPollTimer=null;
const pendingScheduleAutoOpen=new Set();
function scheduleJobPollSignature(jobs, projectId){
  return scheduleJobsInView(jobs, projectId).map(j=>[j.id,j.lastStatus,j.lastSessionId||'',j.lastSessionGone?1:0,j.lastError||'',j.lastAssistantMessage||'',j.lastPulled||0,j.lastDispatched||0].join(':')).join('|');
}
function flushPendingScheduleAutoOpen(jobs){
  if(!pendingScheduleAutoOpen.size)return;
  if(state.currentView&&state.currentView!=='aiSchedules'){
    pendingScheduleAutoOpen.clear();
    return;
  }
  for(const job of jobs||[]){
    if(!pendingScheduleAutoOpen.has(job.id))continue;
    if(job.lastSessionId&&!job.lastSessionGone){
      pendingScheduleAutoOpen.delete(job.id);
      openScheduleLatestExecution(job);
      continue;
    }
    if(!scheduleJobRunning(job)){
      pendingScheduleAutoOpen.delete(job.id);
    }
  }
}
function startScheduleJobPoll(){
  const running=scheduleRunningCount(state.data.scheduleJobs, state.projectFilter)>0;
  if(!running){
    if(scheduleJobPollTimer){clearInterval(scheduleJobPollTimer);scheduleJobPollTimer=null}
    return;
  }
  if(scheduleJobPollTimer)return;
  scheduleJobPollTimer=setInterval(async()=>{
    if(startScheduleJobPoll.checking)return;
    startScheduleJobPoll.checking=true;
    try{
      const prev=state.data.scheduleJobs||[];
      const jobs=await api('/api/schedule-jobs',{silent:true});
      const next=jobs||[];
      state.data.scheduleJobs=next;
      noteScheduleJobOutcomes(prev, next);
      flushPendingScheduleAutoOpen(next);
      if(scheduleRunningCount(next, state.projectFilter)===0){
        if(scheduleJobPollTimer){clearInterval(scheduleJobPollTimer);scheduleJobPollTimer=null}
      }
      if(scheduleJobPollSignature(prev, state.projectFilter)!==scheduleJobPollSignature(next, state.projectFilter)){
        renderScheduleJobs();
      }
    }catch(e){}
    finally{startScheduleJobPoll.checking=false}
  },2000);
}
const scheduleRunPreviews=new Set();
async function confirmScheduleDispatch(job){
  if(scheduleRunPreviews.has(job.id))return false;
  scheduleRunPreviews.add(job.id);
  try{
    const preview=await api(`/api/schedule-jobs/${encodeURIComponent(job.id)}/preflight`);
    return await afOpenDialog(modal=>{
      $('#confirmTitle').textContent=lfT('定时派发预览','Scheduled dispatch preview');
      const message=$('#confirmMessage');
      message.textContent=job.name;
      message.setAttribute('data-i18n-data','');
      const start=$('#confirmOkBtn'),cancel=$('#confirmCancelBtn');
      start.className='button primary';
      start.textContent=lfT('确认运行','Run now');
      cancel.textContent=lfT('取消','Cancel');
      setConfirmIcon('info','workflow');
      const host=document.createElement('section');
      host.setAttribute('data-workflow-readiness','');
      host.innerHTML=preview.issues.length
        ?`<p>${escapeHTML(lfT(`本次最多启动 ${preview.dispatchLimit} 条需求，候选以执行时为准。`,`Starts up to ${preview.dispatchLimit} issues. Candidates are reevaluated when the job runs.`))}</p>
          <dl>${preview.issues.map(issue=>`<div><dt data-i18n-data>${escapeHTML(issue.issueTitle||issue.issueId)}</dt><dd data-i18n-data>${issue.blocker
            ?escapeHTML(issue.blocker)
            :issue.repositories.map(repo=>escapeHTML(`${repo.name} · ${sopRepositoryBranchLabel(repo)}`)).join('<br>')}${(issue.warnings||[]).map(warning=>`<br><small>${escapeHTML(warning)}</small>`).join('')}</dd></div>`).join('')}</dl>`
        :`<p>${lfT('当前没有可派发的需求。','No eligible issues right now.')}</p>`;
      modal.querySelector('.confirm-modal-footer').before(host);
      return {focus:cancel,value:confirmed=>{host.remove();return confirmed}};
    });
  }catch(err){
    toast(err.message,'err');
    return false;
  }finally{
    scheduleRunPreviews.delete(job.id);
  }
}

async function runScheduleJob(id,{openAfterRun=false,stayInModal=false}={}){
  const jobs=state.data.scheduleJobs||[];
  const job=jobs.find(j=>j.id===id);
  if(job&&!job.skipDispatch&&!await confirmScheduleDispatch(job))return;
  const currentJobs=state.data.scheduleJobs||[];
  const idx=currentJobs.findIndex(j=>j.id===id);
  if(idx>=0){
    currentJobs[idx]={...currentJobs[idx], lastStatus:'running', lastError:'', lastRunAt:new Date().toISOString()};
    renderScheduleJobs();
  }
  startScheduleJobPoll();
  try{
    const saved=await api(`/api/schedule-jobs/${encodeURIComponent(id)}/run`,{method:'POST',body:'{}'});
    const at=(state.data.scheduleJobs||[]).findIndex(j=>j.id===saved.id);
    if(at>=0)state.data.scheduleJobs[at]=saved;else (state.data.scheduleJobs||[]).push(saved);
    renderScheduleJobs();
    startScheduleJobPoll();
    refreshScheduleExecutions().catch(()=>{});
    if(openAfterRun){
      if(saved?.lastSessionId){
        pendingScheduleAutoOpen.delete(saved.id);
        openScheduleLatestExecution(saved);
        return;
      }
      if(saved?.id&&scheduleJobRunning(saved)){
        pendingScheduleAutoOpen.add(saved.id);
        toast('已启动执行，会话就绪后将自动打开…');
        return;
      }
    }
    toast(stayInModal&&saved?.lastSessionId?'已启动执行，可点击上方「查看实时执行 ↗」跳转':'已在服务端启动，关闭页面不会中断');
  }catch(err){
    pendingScheduleAutoOpen.delete(id);
    toast(err.message,'err');
    await refreshSyncStatus();
  }
}
async function deleteScheduleJob(id){
  const job=(state.data.scheduleJobs||[]).find(j=>j.id===id);
  const assistant=job?.skipDispatch;
  const title=assistant?lfT('删除 AI 定时任务','Delete scheduled AI task'):lfT('删除触发配置','Delete trigger configuration');
  const message=assistant?lfT('确定删除这条 AI 定时任务吗？此操作不可恢复。','Permanently delete this scheduled AI task?'):lfT('确定删除此触发配置吗？此操作不可恢复。','Permanently delete this trigger configuration?');
  if(!await afConfirm({title,message,confirmText:'确认删除',danger:true}))return;
  try{
    await api(`/api/schedule-jobs/${encodeURIComponent(id)}`,{method:'DELETE'});
    state.data.scheduleJobs=(state.data.scheduleJobs||[]).filter(j=>j.id!==id);
    resetScheduleJobForm();renderScheduleJobs();toast(assistant?lfT('AI 定时任务已删除','Scheduled AI task deleted'):lfT('触发配置已删除','Trigger configuration deleted'));
  }catch(err){toast(err.message)}
}
function syncStatusPath(projectId){return projectId?`/api/sync/status?projectId=${encodeURIComponent(projectId)}`:'/api/sync/status'}
async function refreshSyncStatus(){const path=syncStatusPath(state.projectFilter||'');try{const wasSyncing=!!state.data.syncing,[status,jobs]=await Promise.all([api(path,{silent:true}),api('/api/schedule-jobs',{silent:true})]);state.data.syncLogs=status.logs||[];state.data.syncing=status.syncing||false;state.data.syncConfig=status.config||state.data.syncConfig;state.data.scheduleJobs=jobs||[];renderSync();if(wasSyncing&&!state.data.syncing)await refreshIssues()}catch(e){if(!state.data.syncing)$('#syncBadge').textContent=lfT('连接异常','Connection failed')}}
async function syncNow(){const projectId=state.projectFilter||'';if(!projectId)return toast(lfT('请先选择项目','Select a project first'));const statusPath=syncStatusPath(projectId);try{$('#syncNowBtn').textContent='⟳ 同步中…';$('#syncNowBtn').disabled=true;state.data.syncing=true;renderSync();await api(`/api/sync/now?projectId=${encodeURIComponent(projectId)}`,{method:'POST',body:'{}'});toast(lfT('同步已启动…','Sync started…'));let attempts=0,checking=false;const poll=setInterval(async()=>{if(checking)return;checking=true;attempts++;try{const status=await api(statusPath);state.data.syncLogs=status.logs||[];state.data.syncing=status.syncing||false;state.data.syncConfig=status.config||state.data.syncConfig;if(!state.data.syncing){clearInterval(poll);await refreshIssues();renderSync();const listError=state.issueSnapshotError;const scoped=state.data.syncLogs.filter(l=>!state.projectFilter||!l.projectId||l.projectId===state.projectFilter);const failed=['github','gongfeng','tapd'].map(source=>scoped.find(l=>l.source===source)).filter(l=>l&&l.status==='failed');if(failed.length)toast(lfT(`同步未完全成功：${failed.map(l=>l.source==='github'?'GitHub':l.source==='gongfeng'?'工蜂':'TAPD').join('、')}，详见诊断`,`Sync completed with errors: ${failed.map(l=>l.source==='github'?'GitHub':l.source==='gongfeng'?'Gongfeng':'TAPD').join(', ')}. See diagnostics.`));if(listError)toast(lfT(`同步已结束，但需求列表刷新失败：${listError}`,`Sync finished, but the requirement list could not be refreshed: ${listError}`),'err');else if(!failed.length)toast(lfT('同步完成：已刷新外部工作项','Sync complete: external work items refreshed'))}else if(attempts>=80){clearInterval(poll);renderSync();toast(lfT('同步仍在后台执行，可稍后查看结果','Sync is still running in the background; check back later.'))}}catch(e){if(attempts>=80){clearInterval(poll);state.data.syncing=false;renderSync();toast(lfT(`同步状态检查失败：${e.message}`,`Sync status check failed: ${e.message}`))}}finally{checking=false}},1500)}catch(e){toast(e.message);state.data.syncing=false;renderSync()}}
async function saveSyncConfig(){
  const project=currentProject();
  if(!project||!state.projectFilter)return toast(lfT('请先选择项目','Select a project first'));
  const tapdWs=($('#syncTAPDWorkspace')?.value??project.tapdWorkspaceId??'').trim();
  const tapdIt=($('#syncTAPDIteration')?.value??project.tapdIterationId??'').trim();
  const autoSyncEnabled=$('#syncAutoEnabled')?.checked??!!project.autoSyncEnabled;
  try{
    const updated=await api('/api/projects',{method:'PUT',body:JSON.stringify({...project,tapdWorkspaceId:tapdWs,tapdIterationId:tapdIt,autoSyncEnabled})});
    const idx=(state.data.projects||[]).findIndex(p=>p.id===updated.id);
    if(idx>=0)state.data.projects[idx]=updated;
    const inlineAuto=$('#syncAutoEnabledInline');
    if(inlineAuto)inlineAuto.checked=!!updated.autoSyncEnabled;
    renderSync();
    toast(lfT('项目同步配置已保存','Project sync settings saved'));
  }catch(e){toast(e.message)}
}
async function pushIssue(target){const issueId=$('#syncPushIssue').value;if(!issueId)return toast('请先选择一个本地工作项');try{const updated=await api('/api/sync/create',{method:'POST',body:JSON.stringify({issueId,target})});const idx=state.data.issues.findIndex(i=>i.id===issueId);if(idx>=0)state.data.issues[idx]=updated;renderIssues();toast(target==='gongfeng'?lfT(`已在工蜂创建 Issue #${updated.externalRef?.externalIid}`,`Created Gongfeng issue #${updated.externalRef?.externalIid}`):lfT(`已在 TAPD 创建需求 ${updated.externalRef?.externalId}`,`Created TAPD requirement ${updated.externalRef?.externalId}`))}catch(e){toast(e.message)}}
