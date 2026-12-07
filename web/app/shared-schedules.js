// Shared definitions contain no project credentials, notification bindings or run state.
let sharedScheduleCatalog=[];
const sharedScheduleVersionCache=new Map();
let aiScheduleTab='project';
let sharedScheduleQuery='';
let sharedScheduleCatalogRequest=0;
let sharedScheduleCatalogLoading=false;
let sharedScheduleCatalogError='';
let sharedScheduleVersionRequest=0;
let sharedScheduleEditorBaseVersion=0;
let sharedScheduleEditorContext=null;
let sharedSchedulePublishRequest=0;
let sharedSchedulePublishPreview=null;
function rememberSharedScheduleVersions(versions){
  for(const v of versions||[])sharedScheduleVersionCache.set(`${v.id}:${v.version}`,v);
}
function sharedScheduleVI(){return window.lfLang?.()==='vi'}
function sharedScheduleCopy(zh,vi){return sharedScheduleVI()?vi:zh}
function sharedScheduleDefinition(id,version){return sharedScheduleVersionCache.get(`${id}:${version}`)}
async function refreshSharedScheduleCatalog(){
  const request=++sharedScheduleCatalogRequest;
  sharedScheduleCatalogLoading=true;sharedScheduleCatalogError='';renderAISchedulePanels();
  try{
    const items=await api('/api/shared-schedule-tasks',{silent:true});
    if(request!==sharedScheduleCatalogRequest)return sharedScheduleCatalog;
    sharedScheduleCatalog=Array.isArray(items)?items:[];
    rememberSharedScheduleVersions(sharedScheduleCatalog);
    return sharedScheduleCatalog;
  }catch(err){if(request===sharedScheduleCatalogRequest)sharedScheduleCatalogError=err.message;throw err}
  finally{if(request===sharedScheduleCatalogRequest){sharedScheduleCatalogLoading=false;renderAISchedulePanels()}}
}
const aiScheduleTabs=['project','trigger','market','executions'];
async function selectAIScheduleTab(tab){
  aiScheduleTab=aiScheduleTabs.includes(tab)?tab:'project';
  renderAISchedulePanels();
  if(aiScheduleTab==='market')try{await refreshSharedScheduleCatalog()}catch{}
  if(aiScheduleTab==='executions')await refreshScheduleExecutions();
}
function renderAISchedulePanels(){
  const market=aiScheduleTab==='market';
  $$('[data-ai-schedule-tab]').forEach(b=>{const active=b.dataset.aiScheduleTab===aiScheduleTab;b.classList.toggle('active',active);b.setAttribute('aria-selected',String(active))});
  $('#aiScheduleProjectPanel').hidden=aiScheduleTab!=='project';$('#aiScheduleMarketPanel').hidden=!market;
  const trigger=$('#aiScheduleTriggerPanel');if(trigger)trigger.hidden=aiScheduleTab!=='trigger';
  const execPanel=$('#aiScheduleExecPanel');if(execPanel)execPanel.hidden=aiScheduleTab!=='executions';
  $('#sharedScheduleSearchField').hidden=!market;
  $('#aiScheduleProjectCount').textContent=scheduleJobsInView(state.data.scheduleJobs,state.projectFilter).filter(j=>j.skipDispatch&&state.projectFilter).length;
  $('#sharedScheduleMarketCount').textContent=sharedScheduleCatalog.length;
  if(market)renderSharedScheduleMarket();
  if(typeof renderScheduleExecutions==='function')renderScheduleExecutions();
}
function renderSharedScheduleMarket(){
  const host=$('#sharedScheduleLibrary'),projectId=state.projectFilter;
  const focused=document.activeElement;
  const action=host.contains(focused)?['subscribeShared','readShared'].find(key=>focused.dataset[key]):null;
  const focusId=action?focused.dataset[action]:null;
  const items=sharedScheduleCatalog.filter(v=>[v.name,v.description,v.sourceProjectName,v.sourceProjectId,...(v.parameters||[]).map(p=>p.label)].join(' ').toLowerCase().includes(sharedScheduleQuery));
  const project=currentProject();
  // The project name is user data: keep it out of the translator's fragment rules.
  const target=`<span data-i18n-skip>${escapeHTML(project?.name||projectId)}</span>`;
  $('#sharedScheduleMarketHint').innerHTML=projectId?lfT(`订阅将添加到「${target}」，参数、调度和通知由本项目独立配置。新版本发布后可手动升级。`,`Subscriptions are added to “${target}”; its parameters, schedule and notifications are configured in this project. Upgrade by hand when a new version is published.`,`Đăng ký sẽ được thêm vào dự án “${target}”. Dự án này tự cấu hình tham số, lịch chạy và thông báo. Bạn có thể nâng cấp thủ công khi có phiên bản mới.`):lfT('共享任务可跨项目浏览；请先选择项目，再添加订阅。', 'Shared tasks can be browsed across projects; select a project before subscribing.', 'Có thể duyệt tác vụ dùng chung giữa các dự án; hãy chọn dự án trước khi đăng ký.');
  const status=$('#sharedScheduleMarketStatus');
  status.innerHTML=sharedScheduleCatalogError?`<div class="shared-schedule-market-error">${lfT('读取共享任务失败：', 'Failed to load shared tasks: ', 'Không thể tải danh sách tác vụ dùng chung: ')}<span data-i18n-data>${escapeHTML(sharedScheduleCatalogError)}</span> <button type="button" class="button ghost small" data-retry-shared>${lfT('重试','Retry')}</button></div>`:'';
  status.querySelector('[data-retry-shared]')?.addEventListener('click',()=>refreshSharedScheduleCatalog().catch(()=>{}));
  host.setAttribute('aria-busy',String(sharedScheduleCatalogLoading));
  if(!sharedScheduleCatalog.length){host.innerHTML=`<div class="shared-schedule-market-empty">${sharedScheduleCatalogLoading?lfT('正在读取共享任务…','Loading shared tasks…'):sharedScheduleCatalogError?lfT('共享任务暂时无法加载，请重试。','Shared tasks could not be loaded. Try again.'):lfT('还没有共享任务。在本项目的独立 AI 定时任务旁点击「发布共享」，即可供其他项目订阅。','No shared tasks yet. Click “Publish as shared” next to a standalone AI scheduled task in this project so other projects can subscribe.')}</div>`;return}
  host.innerHTML=items.map(v=>{
    const count=(state.data.scheduleJobs||[]).filter(j=>projectId&&j.projectId===projectId&&j.sharedTaskId===v.id).length;
    return `<article class="mcp-market-card"><div class="mcp-card-head"><span class="shared-schedule-market-icon"><svg class="agent-icon harness-icon" data-icon="clock" width="22" height="22" aria-hidden="true" focusable="false"></svg></span><div><h3 data-i18n-skip>${escapeHTML(v.name)}</h3><span class="shared-schedule-market-source" data-i18n-skip>${escapeHTML(v.sourceProjectName||v.sourceProjectId)}</span></div><span class="hui-badge" data-tone="neutral" data-size="sm">v${v.version}</span></div><p${v.description?' data-i18n-skip':''}>${escapeHTML(v.description||lfT('暂无用途说明，查看详情了解提示词与业务参数。','No description yet. Open the details to see the prompt and parameters.'))}</p><div class="shared-schedule-market-meta"><span>${lfT('推荐','Recommended')} ${escapeHTML(scheduleJobTimingLabel(v))}</span><span>${sharedScheduleParameterCount((v.parameters||[]).length)}</span>${count?`<span class="shared-schedule-subscribed">${lfT(`本项目已订阅 ${count} 个`,`${count} subscribed in this project`,`Dự án này có ${count} lượt đăng ký`)}</span>`:''}</div><div class="shared-schedule-market-actions"><button type="button" class="button ghost small" data-read-shared="${escapeHTML(v.id)}">${lfT('查看详情','View details')}</button><button type="button" class="button primary small" data-subscribe-shared="${escapeHTML(v.id)}" ${projectId?'':'disabled'}>${count?lfT('继续添加','Add another'):lfT('添加订阅','Subscribe')}</button></div></article>`;
  }).join('')||`<div class="shared-schedule-market-empty">${lfT('没有匹配的共享任务，试试其他关键词。','No shared tasks match. Try other keywords.')}</div>`;
  host.querySelectorAll('[data-read-shared]').forEach(b=>b.onclick=()=>openSharedScheduleVersions(b.dataset.readShared,false));
  host.querySelectorAll('[data-subscribe-shared]').forEach(b=>b.onclick=()=>{
    if(state.projectFilter!==projectId||!projectId)return toast(lfT('请先选择项目','Select a project first'));
    const v=items.find(v=>v.id===b.dataset.subscribeShared);if(!v)return;
    openScheduleJobModal('assistant',{name:v.name,skipDispatch:true,sharedTaskId:v.id,sharedTaskVersion:v.version,parameterValues:{},assistantModel:v.model,cron:v.cron,intervalSec:v.intervalSec,timeoutMinutes:v.timeoutMinutes});
  });
  window.AgentFlowHarnessIcons?.hydrate(host);
  if(focusId)[...host.querySelectorAll('[data-read-shared],[data-subscribe-shared]')].find(el=>el.dataset[action]===focusId)?.focus();
}
function sharedScheduleRowInfo(job){
  if(!job.sharedTaskId)return '';
  const v=sharedScheduleDefinition(job.sharedTaskId,job.sharedTaskVersion);
  return `<span class="shared-schedule-origin">${lfT('订阅', 'Subscription', 'Đăng ký')} · v${Number(job.sharedTaskVersion)}${v?` · ${escapeHTML(v.sourceProjectName||v.sourceProjectId)}`:''}</span>`;
}
// Only a pending update stays on the row; publishing and browsing versions
// live in the row's ⋯ menu (sharedScheduleRowMenuItem).
function sharedScheduleAvailableUpdate(job){
  if(!job.skipDispatch||!job.sharedTaskId)return null;
  const latest=sharedScheduleCatalog.find(v=>v.id===job.sharedTaskId);
  return latest?.version>job.sharedTaskVersion?latest:null;
}
function sharedScheduleRowAction(job){
  const latest=sharedScheduleAvailableUpdate(job);
  if(!latest)return '';
  return `<button type="button" class="button hui-btn-soft small" data-shared-versions="${escapeHTML(job.id)}">${lfT(`有新版 v${latest.version}`,`New version v${latest.version}`,`Có phiên bản mới v${latest.version}`)}</button>`;
}
function sharedScheduleRowMenuItem(job,item){
  if(!job.skipDispatch)return '';
  if(!job.sharedTaskId)return item('data-publish-schedule',lfT('发布共享','Publish as shared'),'layers');
  return sharedScheduleAvailableUpdate(job)?'':item('data-shared-versions',lfT('查看版本','View versions'),'layers');
}
function bindSharedScheduleRowActions(host){
  host.querySelectorAll('[data-publish-schedule]').forEach(b=>b.onclick=()=>openSharedSchedulePublish(b.dataset.publishSchedule));
  host.querySelectorAll('[data-shared-versions]').forEach(b=>b.onclick=async()=>{
    const job=(state.data.scheduleJobs||[]).find(j=>j.id===b.dataset.sharedVersions);
    if(!job)return;
    const opening=openScheduleJobModal('assistant',job),editorVersion=scheduleModalVersion;
    await opening;
    if(editorVersion===scheduleModalVersion&&$('#scheduleModal').classList.contains('open')&&$('#scheduleJobForm').elements.id.value===job.id)openSharedScheduleVersions(job.sharedTaskId,true);
  });
}
function sharedScheduleFormPayload(f){
  const id=f.elements.sharedTaskId?.value;
  if(!id)return {};
  const parameterValues=Object.fromEntries([...f.querySelectorAll('[data-shared-param]')].map(el=>[el.dataset.sharedParam,el.value]));
  return {sharedTaskId:id,sharedTaskVersion:Number(f.elements.sharedTaskVersion.value),parameterValues,assistantPrompt:''};
}
function sharedSchedulePreview(v,values){
  return String(v.prompt||'').replace(/\{\{\s*params\.([^{}]+?)\s*\}\}/g,(_,name)=>values[name.trim()]??'');
}
function fillSharedScheduleForm(job){
  const f=$('#scheduleJobForm'),section=$('#sharedScheduleBinding');
  const bound=!!job.sharedTaskId&&f.elements.jobKind.value==='assistant';
  f.elements.sharedTaskId.value=bound?job.sharedTaskId:'';
  f.elements.sharedTaskVersion.value=bound?job.sharedTaskVersion:'';
  const enhanced=!f.querySelector('[data-schedule-reference-editor]').hidden;
  f.querySelector('[data-schedule-prompt]').hidden=bound||enhanced||f.elements.jobKind.value!=='assistant';
  f.elements.assistantPrompt.required=!bound&&!enhanced&&f.elements.jobKind.value==='assistant';
  section.hidden=!bound;
  f.querySelector('[type="submit"]').disabled=false;
  if(!bound){scheduleSharedPrompt='';section.replaceChildren();return}
  const v=sharedScheduleDefinition(job.sharedTaskId,job.sharedTaskVersion);
  const pinnedRefs=Array.isArray(v?.references)?v.references:[];
  const liveRefsMatch=Array.isArray(job.references)&&job.references.length===pinnedRefs.length&&pinnedRefs.every((ref,i)=>job.references[i]?.type===ref.type&&job.references[i]?.id===ref.id);
  const sameVersion=!sharedScheduleEditorContext||!v||v.version===sharedScheduleEditorBaseVersion;
  scheduleAssistantReferences=structuredClone(sameVersion&&liveRefsMatch?job.references:pinnedRefs);
  if(typeof renderScheduleReferenceWarning==='function')renderScheduleReferenceWarning();
  if(!v){
    section.innerHTML=`<p class="schedule-field-hint" role="status">${lfT('正在读取订阅版本…','Loading the subscribed version…')}</p>`;
    f.querySelector('[type="submit"]').disabled=true;
    return;
  }
  const values=Object.fromEntries((v.parameters||[]).map(p=>[p.name,Object.hasOwn(job.parameterValues||{},p.name)?job.parameterValues[p.name]:(p.default||'')]));
  section.innerHTML=`<div class="shared-schedule-section-head"><div><b data-i18n-skip>${escapeHTML(v.name)}</b><p class="schedule-field-hint">${lfT('来源：', 'Source: ', 'Nguồn: ')}<span data-i18n-skip>${escapeHTML(v.sourceProjectName||v.sourceProjectId)}</span> · ${sharedScheduleEditorContext&&v.version!==sharedScheduleEditorBaseVersion?lfT('待保存','Unsaved'):lfT('固定','Pinned')} v${v.version}</p></div><button type="button" class="button ghost small" data-choose-shared-version aria-expanded="false">${lfT('查看 / 切换版本','View / switch version')}</button></div><p class="schedule-field-hint"${v.description?' data-i18n-skip':''}>${escapeHTML(v.description||lfT('提示词由共享任务维护；调度、模型、参数和通知保存在当前项目。','The shared task maintains the prompt; the schedule, model, parameters and notifications are saved in this project.'))}</p><div class="shared-schedule-values">${(v.parameters||[]).map(p=>`<label><span><span data-i18n-skip>${escapeHTML(p.label)}</span>${p.required?' *':''}</span><span class="schedule-field-hint" data-i18n-skip>${escapeHTML(p.name)} · ${escapeHTML(p.type)}</span>${p.type==='boolean'?`<select class="select" data-shared-param="${escapeHTML(p.name)}" aria-label="${escapeHTML(p.label)}" data-i18n-data-attrs="aria-label" ${p.required?'required':''}><option value="">${lfT('请选择','Select')}</option><option value="true" ${values[p.name]==='true'?'selected':''}>${lfT('是','Yes','Có')}</option><option value="false" ${values[p.name]==='false'?'selected':''}>${lfT('否','No','Không')}</option></select>`:`<input class="input" data-shared-param="${escapeHTML(p.name)}" aria-label="${escapeHTML(p.label)}" data-i18n-data-attrs="aria-label" value="${escapeHTML(values[p.name])}" ${p.required?'required':''} maxlength="2000" ${['integer','number'].includes(p.type)?`type="number" step="${p.type==='integer'?'1':'any'}"`:'type="text"'}>`}</label>`).join('')||`<p class="schedule-field-hint">${lfT('此版本没有业务参数。','This version has no parameters.')}</p>`}</div><details class="shared-schedule-preview"><summary>${lfT('执行提示词预览','Prompt preview')}</summary><pre></pre></details>`;
  const preview=()=>{
    scheduleSharedPrompt=sharedSchedulePreview(v,sharedScheduleFormPayload(f).parameterValues);
    section.querySelector('pre').textContent=scheduleSharedPrompt;
    if(typeof syncSchedulePromptEditor==='function')syncSchedulePromptEditor();
  };
  section.querySelectorAll('[data-shared-param]').forEach(el=>el.addEventListener('input',preview));
  section.querySelector('[data-choose-shared-version]').onclick=()=>openSharedScheduleVersions(v.id,true);
  preview();
  paintSharedScheduleSaveLabel();
}
async function loadSharedScheduleEditor(job,version,projectId){
  if(!job.sharedTaskId)return;
  const active=()=>scheduleModalVersion===version&&state.projectFilter===projectId&&$('#scheduleModal').classList.contains('open');
  try{
    if(!sharedScheduleDefinition(job.sharedTaskId,job.sharedTaskVersion))rememberSharedScheduleVersions(await api(`/api/shared-schedule-tasks/${encodeURIComponent(job.sharedTaskId)}/versions`,{silent:true}));
    if(!active())return;
    if(!sharedScheduleDefinition(job.sharedTaskId,job.sharedTaskVersion))throw new Error(lfT('订阅版本不存在','The subscribed version does not exist'));
    fillSharedScheduleForm(job);
  }catch(err){
    if(!active())return;
    $('#sharedScheduleBinding').innerHTML=`<p role="status">${lfT('读取订阅失败：', 'Failed to load the subscription: ', 'Không thể tải thông tin đăng ký: ')}<span data-i18n-data>${escapeHTML(err.message)}</span>${lfT('。请关闭后重试。', '. Close this and try again.', '. Hãy đóng lại và thử lại.')}</p>`;
    $('#scheduleJobForm').querySelector('[type="submit"]').disabled=true;
  }
}
function sharedScheduleParameterRow(p={}){
  const row=document.createElement('div');row.className='shared-schedule-parameter-row';
  const name=lfT('参数名','Name'),label=lfT('显示名称','Display name'),fallback=lfT('默认值','Default');
  const types=[['string',lfT('文本','Text')],['integer',lfT('整数','Integer')],['number',lfT('数字','Number')],['boolean',lfT('布尔值','Boolean')]];
  row.innerHTML=`<label>${name}<input class="input" data-param-field="name" aria-label="${name}" required pattern="[a-zA-Z][a-zA-Z0-9_]{0,31}" value="${escapeHTML(p.name||'')}" placeholder="days"></label><label>${label}<input class="input" data-param-field="label" aria-label="${label}" required maxlength="120" value="${escapeHTML(p.label||'')}" placeholder="${lfT('停滞天数','Days without updates')}"></label><label>${lfT('类型','Type')}<select class="select" data-param-field="type" aria-label="${lfT('参数类型','Parameter type')}">${types.map(([value,text])=>`<option value="${value}" ${p.type===value?'selected':''}>${text}</option>`).join('')}</select></label><label>${fallback}<input class="input" data-param-field="default" aria-label="${fallback}" maxlength="2000" value="${escapeHTML(p.default||'')}"></label><label class="schedule-check"><input type="checkbox" data-param-field="required" ${p.required?'checked':''}>${lfT('必填','Required')}</label><button type="button" class="button ghost small" data-remove-parameter aria-label="${lfT('删除参数','Remove parameter')}">${lfT('删除','Delete')}</button>`;
  row.querySelector('[data-remove-parameter]').onclick=()=>row.remove();
  return row;
}
function sharedSchedulePublishAssetTypeLabel(type){
  const map={agent:lfT('角色','Role'),skill:lfT('技能','Skill'),rule:lfT('规则','Rule'),sop:'LOOP',sandbox:lfT('沙箱','Sandbox'),issue:lfT('需求','Requirement'),repository:lfT('仓库','Repository'),run:lfT('运行','Run')};
  return map[type]||type||lfT('资产','Asset');
}
function syncSharedSchedulePublishSubmit(){
  const f=$('#sharedSchedulePublishForm');
  const btn=f?.querySelector('[type="submit"]');
  if(!btn)return;
  const preview=sharedSchedulePublishPreview;
  if(!preview||!preview.canPublish||(preview.blockers&&preview.blockers.length)){
    btn.disabled=true;
    return;
  }
  const auto=Array.isArray(preview.autoShared)?preview.autoShared:[];
  if(auto.length){
    const cb=$('#sharedScheduleConfirmAutoShare');
    btn.disabled=!cb||!cb.checked;
    return;
  }
  btn.disabled=false;
}
function renderSharedSchedulePublishPreflight(preview){
  sharedSchedulePublishPreview=preview||null;
  const host=$('#sharedSchedulePublishPreflight');
  if(!host){syncSharedSchedulePublishSubmit();return}
  host.classList.remove('is-warn','is-danger');
  if(!preview){
    host.hidden=true;host.replaceChildren();
    syncSharedSchedulePublishSubmit();
    return;
  }
  const blockers=Array.isArray(preview.blockers)?preview.blockers:[];
  const autoShared=Array.isArray(preview.autoShared)?preview.autoShared:[];
  const alreadyShared=Array.isArray(preview.alreadyShared)?preview.alreadyShared:[];
  const sections=[];
  if(blockers.length){
    host.classList.add('is-danger');
    sections.push(`<b class="shared-schedule-preflight-title">${escapeHTML(lfT(`存在 ${blockers.length} 项不可共享依赖，暂无法发布`, `${blockers.length} blocking ${blockers.length===1?'dependency prevents':'dependencies prevent'} publishing`, `Có ${blockers.length} phần phụ thuộc không thể chia sẻ nên chưa thể phát hành`))}</b><ul class="shared-schedule-preflight-list">${blockers.map(b=>`<li><span class="hui-badge" data-tone="danger" data-size="sm">${escapeHTML(sharedSchedulePublishAssetTypeLabel(b.type))}</span><span data-i18n-data>${escapeHTML(b.message||b.name||b.id)}</span></li>`).join('')}</ul>`);
  }
  if(autoShared.length){
    if(!blockers.length)host.classList.add('is-warn');
    const title=lfT(`以下 ${autoShared.length} 个私有资产将随本次发布自动设为全局共享：`, `The following ${autoShared.length} private ${autoShared.length===1?'asset':'assets'} will be shared globally on publish:`, `${autoShared.length} tài sản riêng tư sau đây sẽ tự động chuyển thành chia sẻ toàn cục khi phát hành:`);
    const items=autoShared.map(a=>`<li><span class="hui-badge" data-tone="warn" data-size="sm">${escapeHTML(sharedSchedulePublishAssetTypeLabel(a.type))}</span><span data-i18n-skip>${escapeHTML(a.name||a.id)}</span>${a.via?`<span class="shared-schedule-preflight-via" data-i18n-data>（${escapeHTML(a.via)}）</span>`:''}</li>`).join('');
    const confirm=blockers.length?'':`<label class="schedule-check shared-schedule-confirm"><input type="checkbox" id="sharedScheduleConfirmAutoShare"><span>${escapeHTML(lfT(`我已知晓以上 ${autoShared.length} 个私有资产将自动设为全局共享，其他项目成员将可见并使用它们`, `I understand that these ${autoShared.length} private ${autoShared.length===1?'asset':'assets'} will become shared globally across projects`, `Tôi đã hiểu ${autoShared.length} tài sản riêng tư trên sẽ được chia sẻ toàn cục cho thành viên các dự án khác`))}</span></label>`;
    sections.push(`<b class="shared-schedule-preflight-title">${escapeHTML(title)}</b><ul class="shared-schedule-preflight-list">${items}</ul>${confirm}`);
  }else if(!blockers.length&&alreadyShared.length){
    sections.push(`<span class="shared-schedule-preflight-via">${escapeHTML(lfT(`所引用的 ${alreadyShared.length} 个资产均已共享，本次发布不会变更其他资产的共享范围。`, `All ${alreadyShared.length} referenced ${alreadyShared.length===1?'asset is':'assets are'} already shared; no additional assets will be shared.`, `Tất cả ${alreadyShared.length} tài sản được tham chiếu đều đã chia sẻ; lần phát hành này không thay đổi phạm vi chia sẻ.`))}</span>`);
  }
  if(!sections.length){
    host.hidden=true;host.replaceChildren();
  }else{
    host.hidden=false;
    host.innerHTML=sections.join('');
    const cb=$('#sharedScheduleConfirmAutoShare');
    if(cb)cb.onchange=()=>syncSharedSchedulePublishSubmit();
  }
  syncSharedSchedulePublishSubmit();
}
async function openSharedSchedulePublish(jobId){
  const job=(state.data.scheduleJobs||[]).find(j=>j.id===jobId);
  if(!job||job.sharedTaskId||!job.skipDispatch)return;
  const request=++sharedSchedulePublishRequest,projectId=state.projectFilter,f=$('#sharedSchedulePublishForm');
  sharedSchedulePublishPreview=null;
  renderSharedSchedulePublishPreflight(null);
  $('#sharedSchedulePublishModal').classList.add('open');f.inert=true;f.querySelector('[type="submit"]').disabled=true;
  $('#sharedSchedulePublishError').textContent=lfT('正在预检发布版本与依赖资产…', 'Checking published versions and shared dependencies…', 'Đang kiểm tra trước phiên bản phát hành và tài nguyên phụ thuộc…');
  try{
    const [,preview]=await Promise.all([
      refreshSharedScheduleCatalog(),
      api(`/api/schedule-jobs/${encodeURIComponent(job.id)}/publish-preview`,{silent:true}),
    ]);
    if(request!==sharedSchedulePublishRequest||!$('#sharedSchedulePublishModal').classList.contains('open'))return;
    if(state.projectFilter!==projectId)throw new Error(lfT('项目已切换，请关闭后重新发布','The project changed. Close this and publish again'));
    const prior=sharedScheduleCatalog.find(v=>v.sourceJobId===job.id&&v.sourceProjectId===job.projectId);
    f.elements.sourceJobId.value=job.id;f.elements.sourceProjectId.value=job.projectId;
    f.elements.baseVersion.value=prior?.version||0;
    f.elements.name.value=prior?.name||job.name;f.elements.description.value=prior?.description||'';
    f.elements.prompt.value=prior?.prompt||job.assistantPrompt;f.elements.changeNote.value='';
    const references=$('#sharedSchedulePublishReferences');references.setAttribute('data-i18n-data','');references.textContent=sharedScheduleReferenceSummary(job);
    $('#sharedScheduleParameterRows').replaceChildren(...(prior?.parameters||[]).map(sharedScheduleParameterRow));
    f.querySelector('[type="submit"]').textContent=lfT(`发布 v${(prior?.version||0)+1}`, `Publish v${(prior?.version||0)+1}`, `Phát hành v${(prior?.version||0)+1}`);
    $('#sharedSchedulePublishError').textContent='';f.inert=false;
    renderSharedSchedulePublishPreflight(preview);
    f.elements.name.focus();
  }catch(err){if(request===sharedSchedulePublishRequest){$('#sharedSchedulePublishError').textContent=err.message;f.querySelector('[type="submit"]').disabled=true}}
}
async function publishSharedSchedule(e){
  e.preventDefault();const f=e.currentTarget,projectId=state.projectFilter,request=sharedSchedulePublishRequest;
  if(f.elements.sourceProjectId.value!==projectId)return toast(lfT('项目已切换，请重新发布','The project changed. Publish again'));
  const preview=sharedSchedulePublishPreview;
  if(!preview||!preview.canPublish||(preview.blockers&&preview.blockers.length)){
    $('#sharedSchedulePublishError').textContent=lfT('请先解决上方不可共享依赖后再发布', 'Resolve the blocking dependencies above before publishing', 'Hãy xử lý các phụ thuộc không thể chia sẻ ở trên trước khi phát hành');
    return;
  }
  if((preview.autoShared||[]).length&&!$('#sharedScheduleConfirmAutoShare')?.checked){
    $('#sharedSchedulePublishError').textContent=lfT('请先勾选确认将自动共享的私有资产', 'Confirm the auto-shared private assets before publishing', 'Hãy tick xác nhận các tài nguyên riêng tư sẽ được chia sẻ tự động trước khi phát hành');
    return;
  }
  const parameters=[...f.querySelectorAll('.shared-schedule-parameter-row')].map(row=>Object.fromEntries([...row.querySelectorAll('[data-param-field]')].map(el=>[el.dataset.paramField,el.type==='checkbox'?el.checked:el.value.trim()])));
  const payload={name:f.elements.name.value.trim(),description:f.elements.description.value.trim(),prompt:f.elements.prompt.value.trim(),parameters,changeNote:f.elements.changeNote.value.trim(),baseVersion:Number(f.elements.baseVersion.value)};
  const button=f.querySelector('[type="submit"]');button.disabled=true;
  try{
    const v=await api(`/api/schedule-jobs/${encodeURIComponent(f.elements.sourceJobId.value)}/publish`,{method:'POST',body:JSON.stringify(payload)});
    rememberSharedScheduleVersions([v]);
    sharedScheduleCatalog=sharedScheduleCatalog.filter(item=>item.id!==v.id).concat(v);
    renderScheduleJobs();
    if(request===sharedSchedulePublishRequest){$('#sharedSchedulePublishModal').classList.remove('open');$('#newAISchedule').focus()}
    // The English toast leaves the task name out: toast text runs through i18n.js, which would rewrite parts of a Chinese name.
    toast(lfT(`已发布 ${v.name} v${v.version}，其他项目可从「共享任务市场」订阅`,`Published version ${v.version} to the Shared task market. Other projects can subscribe to it now`, `Đã phát hành ${v.name} v${v.version}; dự án khác có thể đăng ký từ chợ tác vụ chia sẻ`));
  }catch(err){if(request===sharedSchedulePublishRequest)$('#sharedSchedulePublishError').textContent=err.message}
  finally{if(request===sharedSchedulePublishRequest)syncSharedSchedulePublishSubmit()}
}
function resetSharedScheduleVersionEditor(job){
  sharedScheduleEditorBaseVersion=Number(job.sharedTaskVersion)||0;
  sharedScheduleEditorContext=null;
  const host=$('#sharedScheduleVersionEditor');host.hidden=true;host.replaceChildren();
}
function paintSharedScheduleSaveLabel(){
  const f=$('#scheduleJobForm'),selected=Number(f.elements.sharedTaskVersion.value);
  if(!sharedScheduleEditorContext)return;
  const expanded=!$('#sharedScheduleVersionEditor').hidden,choose=f.querySelector('[data-choose-shared-version]');
  if(choose){choose.textContent=expanded?lfT('收起版本对比','Hide version comparison'):lfT('查看 / 切换版本','View / switch version');choose.setAttribute('aria-expanded',String(expanded))}
  const changed=selected!==sharedScheduleEditorBaseVersion,upgrade=selected>sharedScheduleEditorBaseVersion;
  f.querySelector('[type="submit"]').textContent=changed?lfT(`保存并${upgrade?'升级':'切换'}到 v${selected}`, `Save and ${upgrade?'upgrade':'switch'} to v${selected}`, `Lưu và ${upgrade?'nâng cấp':'chuyển'} sang v${selected}`):lfT('保存 AI 定时任务','Save AI scheduled task');
  $('#scheduleModalTitle').textContent=changed?lfT('更新共享任务订阅','Update shared task subscription'):lfT('共享任务版本','Shared task version');
  $('#scheduleModalHint').textContent=lfT('在这里对比版本、调整参数并保存。保存后，后续执行使用所选版本。','Compare versions, adjust parameters and save here. Later runs use the version you choose.');
}
async function openSharedScheduleVersionEditor(id){
  const f=$('#scheduleJobForm'),host=$('#sharedScheduleVersionEditor');
  if(!$('#scheduleModal').classList.contains('open')||f.elements.sharedTaskId.value!==id)return;
  const context={id,editorVersion:scheduleModalVersion,projectId:state.projectFilter,jobId:f.elements.id.value,versions:[],valuesByVersion:new Map()};
  // Reopening the comparison keeps in-progress parameter edits.
  if(sharedScheduleEditorContext?.id===id&&sharedScheduleEditorContext.editorVersion===scheduleModalVersion){
    host.hidden=!host.hidden;paintSharedScheduleSaveLabel();
    if(!host.hidden)host.focus({preventScroll:true});
    return;
  }
  sharedScheduleEditorContext=context;
  const active=()=>sharedScheduleEditorContext===context&&context.editorVersion===scheduleModalVersion&&context.projectId===state.projectFilter&&context.jobId===f.elements.id.value&&f.elements.sharedTaskId.value===id&&$('#scheduleModal').classList.contains('open');
  host.hidden=false;host.textContent=lfT('正在读取版本…','Loading versions…');
  f.querySelector('[type="submit"]').disabled=true;
  try{
    const versions=await api(`/api/shared-schedule-tasks/${encodeURIComponent(id)}/versions`,{silent:true});
    if(!active())return;
    if(!Array.isArray(versions)||!versions.length)throw new Error(lfT('共享任务不存在','The shared task does not exist'));
    if(!versions.some(v=>v.version===sharedScheduleEditorBaseVersion))throw new Error(lfT('当前订阅版本不存在','The current subscribed version does not exist'));
    context.versions=versions;rememberSharedScheduleVersions(versions);
    const selectVersion=selected=>{
      if(!active())return;
      const old=Number(f.elements.sharedTaskVersion.value),values=sharedScheduleFormPayload(f).parameterValues;
      context.valuesByVersion.set(old,values);
      const v=versions.find(v=>v.version===selected);if(!v)return;
      const retained=context.valuesByVersion.get(selected)||values;
      const parameterValues=Object.fromEntries((v.parameters||[]).filter(p=>Object.hasOwn(retained,p.name)).map(p=>[p.name,retained[p.name]]));
      fillSharedScheduleForm({sharedTaskId:id,sharedTaskVersion:v.version,parameterValues});
      const current=versions.find(v=>v.version===sharedScheduleEditorBaseVersion);
      const latest=lfT(' · 最新', ' · Latest', ' · Mới nhất'),now=lfT('当前','Current');
      host.innerHTML=`<div class="shared-schedule-section-head"><label class="shared-schedule-version-select">${lfT('目标版本','Target version')}<select class="select" aria-label="${lfT('目标订阅版本','Target subscription version')}">${versions.map(item=>`<option value="${item.version}" ${item.version===v.version?'selected':''}>v${item.version}${item===versions[0]?latest:''}${item.version===current.version?` · ${now}`:''}</option>`).join('')}</select></label><span class="shared-schedule-version-current">${now} v${current.version}${v.version!==current.version?` → v${v.version}`:''}</span></div><p class="schedule-field-hint"${v.changeNote?' data-i18n-skip':''}>${escapeHTML(v.changeNote||lfT('暂无版本说明','No version notes'))}</p><details class="shared-schedule-comparison" open><summary>${lfT('提示词和参数对比','Prompt and parameter comparison')}</summary><div class="shared-schedule-diff"><section><b>${now} v${current.version}</b><pre>${escapeHTML(current.prompt)}</pre><small data-i18n-data>${escapeHTML(sharedScheduleParameterSummary(current))}</small><p class="schedule-field-hint" data-i18n-data>${escapeHTML(sharedScheduleReferenceSummary(current))}</p></section><section><b>${lfT('目标', 'Target', 'Mục tiêu')} v${v.version}</b><pre>${escapeHTML(v.prompt)}</pre><small data-i18n-data>${escapeHTML(sharedScheduleParameterSummary(v))}</small><p class="schedule-field-hint" data-i18n-data>${escapeHTML(sharedScheduleReferenceSummary(v))}</p></section></div></details>`;
      host.querySelector('select').onchange=e=>selectVersion(Number(e.target.value));
      paintSharedScheduleSaveLabel();
    };
    selectVersion(versions[0].version);
    host.focus({preventScroll:true});host.scrollIntoView?.({block:'nearest'});
  }catch(err){
    if(!active())return;
    host.innerHTML=`<p role="status">${lfT('读取版本失败：', 'Failed to load versions: ', 'Không thể tải danh sách phiên bản: ')}<span data-i18n-data>${escapeHTML(err.message)}</span></p><button type="button" class="button ghost small" data-retry-shared-versions>${lfT('重试','Retry')}</button>`;
    host.querySelector('button').onclick=()=>{sharedScheduleEditorContext=null;openSharedScheduleVersionEditor(id)};
  }finally{if(active())f.querySelector('[type="submit"]').disabled=false}
}
async function openSharedScheduleVersions(id,editing){
  if(editing)return openSharedScheduleVersionEditor(id);
  const request=++sharedScheduleVersionRequest,host=$('#sharedScheduleVersions');
  $('#sharedScheduleVersionTitle').textContent=lfT('共享任务详情','Shared task details');
  $('#sharedScheduleVersionModal').classList.add('open');$('#sharedScheduleVersionModal .modal-close').focus();host.textContent=lfT('正在读取版本…','Loading versions…');
  try{
    const versions=await api(`/api/shared-schedule-tasks/${encodeURIComponent(id)}/versions`,{silent:true});
    if(request!==sharedScheduleVersionRequest||!$('#sharedScheduleVersionModal').classList.contains('open'))return;
    if(!Array.isArray(versions)||!versions.length)throw new Error(lfT('共享任务不存在','The shared task does not exist'));
    rememberSharedScheduleVersions(versions);
    const paint=selected=>{
      const v=versions.find(v=>v.version===selected)||versions[0];
      host.innerHTML=`<p class="modal-hint" data-i18n-skip>${escapeHTML(v.sourceProjectName||v.sourceProjectId)}</p><label class="shared-schedule-version-select">${lfT('发布版本','Published version')}<select class="select" aria-label="${lfT('发布版本','Published version')}">${versions.map(item=>`<option value="${item.version}" ${item.version===v.version?'selected':''}>v${item.version}${item===versions[0]?lfT(' · 最新', ' · Latest', ' · Mới nhất'):''}</option>`).join('')}</select></label><p${v.changeNote?' data-i18n-skip':''}>${escapeHTML(v.changeNote||lfT('暂无版本说明','No version notes'))}</p><div class="shared-schedule-diff"><section><b><span data-i18n-skip>${escapeHTML(v.name)}</span> · v${v.version}</b><pre>${escapeHTML(v.prompt)}</pre><small data-i18n-data>${escapeHTML(sharedScheduleParameterSummary(v))}</small><p class="schedule-field-hint" data-i18n-data>${escapeHTML(sharedScheduleReferenceSummary(v))}</p></section></div>`;
      host.querySelector('select').onchange=e=>paint(Number(e.target.value));
    };
    paint(versions[0].version);
  }catch(err){if(request===sharedScheduleVersionRequest)host.textContent=lfT(`读取失败：${err.message}`, `Failed to load: ${err.message}`, `Tải thất bại: ${err.message}`)}
}
// Both summaries mix product words with labels and asset names the user typed:
// render them with data-i18n-data so only the product words follow the language.
function sharedScheduleParameterSummary(v){return (v.parameters||[]).map(p=>`${p.label} (${p.name}, ${p.type}${p.required?lfT(', 必填', ', required', ', bắt buộc'):''}${p.default?lfT(`, 默认 ${p.default}`, `, default ${p.default}`, `, mặc định ${p.default}`):''})`).join(lfT('；', '; ', '; '))||lfT('无业务参数','No parameters')}
function sharedScheduleReferenceSummary(v){return (v.references||[]).length?window.lfT('随版本共享的引用资产：','Assets shared with this version: ','Tài nguyên tham chiếu đi kèm phiên bản: ')+v.references.map(ref=>`${ref.name||ref.id} (${ref.type}${ref.missing?window.lfT(', 已失效',', missing',', không còn hiệu lực'):''})`).join(window.lfT('、',', ', ', ')):window.lfT('此版本没有引用资产','This version references no assets','Phiên bản này không có tài nguyên tham chiếu')}
function sharedScheduleParameterCount(n){return lfT(`${n} 个参数`,`${n} ${n===1?'parameter':'parameters'}`,`${n} tham số`)}
function bindSharedScheduleUI(){
  $$('[data-ai-schedule-tab]').forEach(b=>b.onclick=()=>selectAIScheduleTab(b.dataset.aiScheduleTab));
  $('#sharedScheduleSearch').oninput=e=>{sharedScheduleQuery=e.target.value.trim().toLowerCase();renderSharedScheduleMarket()};
  ['sharedSchedulePublishModal','sharedScheduleVersionModal'].forEach(id=>{
    $(`#${id} .modal-close`).onclick=()=>{
      $(`#${id}`).classList.remove('open');
      const target=$('#scheduleModal').classList.contains('open')?$('#scheduleJobForm [type="submit"]'):$('#aiScheduleMarketTab');
      target.focus();
    };
  });
  $('#sharedScheduleAddParameter').onclick=()=>{
    const host=$('#sharedScheduleParameterRows');
    if(host.children.length>=20)return toast(lfT('最多支持 20 个参数','Up to 20 parameters are supported'));
    host.append(sharedScheduleParameterRow());host.lastElementChild.querySelector('input').focus();
  };
  $('#sharedSchedulePublishForm').onsubmit=publishSharedSchedule;
}
