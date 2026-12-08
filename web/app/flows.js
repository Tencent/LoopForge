function workflowPreviewContract(wf){
  return wf?.preview && typeof wf.preview==='object' ? wf.preview : null;
}
const PREVIEW_BUILD_NODE_ID='af-preview-build';
const PREVIEW_BUILD_AGENT_ID='af-preview-builder';
// Whitespace is not a valid catalog ID, so the automatic option is unambiguous.
const SOP_AUTO_SANDBOX=' ';
function sopSandboxValue(wf){return wf?.autoSelectSandbox?SOP_AUTO_SANDBOX:wf?.sandboxProfileId||''}
function sopAutoSandboxLabel(){return lfT('由 Agent 选择','Let Agent choose')}
function sopSandboxLabel(sandbox){
  const name=sandbox?.name||sandbox?.id||'';
  if(sandbox?.id==='generic-docker'&&(name==='Docker 隔离沙箱'||name==='通用后端容器沙箱')){
    return lfT(name,'Docker sandbox');
  }
  return name;
}
function sopWizardStepCount(steps){return lfT(`${steps} 个节点`,`${steps} ${steps===1?'step':'steps'}`)}
function sopSandboxPendingText(workflowID){
  return (state.data?.workflows||[]).some(wf=>wf.id===workflowID&&wf.autoSelectSandbox)
    ?lfT('正在选择沙箱…','Selecting sandbox…'):'';
}
function setSOPSandboxChoice(wf,value){
  wf.sandboxProfileId=value===SOP_AUTO_SANDBOX?'':value;
  if(value===SOP_AUTO_SANDBOX)wf.autoSelectSandbox=true;
  else delete wf.autoSelectSandbox;
}
function isPreviewBuildNode(id){return id===PREVIEW_BUILD_NODE_ID}
function workflowPreviewExecutor(wf){
  const preview=workflowPreviewContract(wf);
  const model=preview?.model?.trim();
  return preview?.executorId?.trim()||(model&&!['default','default-model'].includes(model)?'codebuddy':'');
}
function workflowPreviewModel(wf){
  const model=String(workflowPreviewContract(wf)?.model||'').trim();
  return model==='default'||(model==='default-model'&&workflowPreviewExecutor(wf)==='codebuddy')?'':model;
}
function previewModelOptions(executorId){
  return (executorModelCatalogs()[executorId]?.models||[]).filter(m=>m.id!=='default'&&(executorId!=='codebuddy'||m.id!=='default-model'));
}
function defaultPreviewModel(executorId, items=previewModelOptions(executorId)){
  const prefs=state.data.assistantDefaults;
  const preferenceExecutor=prefs?.executor==='claude-code'?'claude':prefs?.executor;
  if(preferenceExecutor===executorId&&items.some(item=>item.id===prefs.model))return prefs.model;
  const preferred=executorModelCatalogs()[executorId]?.default;
  return items.find(item=>item.id===preferred)?.id||items[0]?.id||'';
}
function fillPreviewModelSelect(sel, selected, executorId){
  if(!executorId){
    sel.innerHTML='<option value="">跟随责任人默认模型</option>';
    sel.disabled=true;
    return '';
  }
  if(!executorConfigured(executorId)){
    sel.replaceChildren(new Option(selected||'暂无可选模型',selected));
    sel.disabled=true;
    return selected;
  }
  const items=previewModelOptions(executorId);
  const model=selected||defaultPreviewModel(executorId,items);
  if(model&&!items.some(m=>m.id===model))items.push({id:model,name:model});
  sel.innerHTML=items.length?items.map(m=>`<option value="${escapeHTML(m.id)}" ${m.id===model?'selected':''}>${escapeHTML(m.name||m.id)}</option>`).join(''):'<option value="">暂无可选模型</option>';
  sel.disabled=flowReadOnly()||!items.length;
  return model;
}
function ensurePreviewContract(){
  const wf=state.workflow;if(!wf)return null;
  const prev=workflowPreviewContract(wf)||{};
  wf.preview={
    ...prev,
    enabled:true,
    kind:'static',
    executorId:workflowPreviewExecutor(wf),
    model:prev.model??'',
    sourcePath:prev.sourcePath||'dist',
    indexFile:prev.indexFile||'index.html',
    spaFallback:prev.spaFallback!==false,
    retentionSec:30*24*3600
  };
  return wf.preview;
}
function updatePreviewContract(patch){
  const wf=state.workflow;if(!wf)return;
  if(!wf.preview)ensurePreviewContract();
  Object.assign(wf.preview,patch);
}
function stripPreviewBuildNode(wf){
  if(!wf)return;
  wf.nodes=(wf.nodes||[]).filter(n=>!isPreviewBuildNode(n.id));
  wf.edges=(wf.edges||[]).filter(e=>!isPreviewBuildNode(e.source)&&!isPreviewBuildNode(e.target));
}
function previewBuildPosition(nodes){
  if(!nodes||!nodes.length)return {x:110,y:120};
  let maxX=nodes[0].position?.x||0,maxY=nodes[0].position?.y||0;
  nodes.forEach(n=>{if((n.position?.x||0)>maxX)maxX=n.position.x;if((n.position?.y||0)>maxY)maxY=n.position.y});
  return {x:maxX+280,y:maxY};
}
// 兼容旧数据：契约开启但节点缺失时，按旧规则补挂在成功路径末尾。
function syncPreviewBuildGraph(){
  const wf=state.workflow;if(!wf)return;
  if(!(wf.preview?.enabled))return;
  if((wf.nodes||[]).some(n=>isPreviewBuildNode(n.id)))return;
  const sinks=(wf.nodes||[]).filter(n=>!(wf.edges||[]).some(e=>e.source===n.id));
  wf.nodes=wf.nodes||[];
  wf.edges=wf.edges||[];
  wf.nodes.push({
    id:PREVIEW_BUILD_NODE_ID,
    name:'构建静态站点',
    type:'agent',
    agentId:PREVIEW_BUILD_AGENT_ID,
    executorId:workflowPreviewExecutor(wf),
    executionScope:'run',
    joinRule:'none_failed_min_one_success',
    onFailure:'fail',
    retryStrategy:'targeted_fix',
    maxAttempts:2,
    maxReworks:1,
    position:previewBuildPosition(wf.nodes),
    artifactOutputs:[{name:'frontend-preview',path:'dist/index.html',required:true}]
  });
  sinks.forEach((n,i)=>wf.edges.push({id:'af-preview-build-edge-'+(i+1),source:n.id,target:PREVIEW_BUILD_NODE_ID,when:'success'}));
}
function flowReadOnly(wf=state.workflow){
  if(!wf||wf.status==='archived')return true;
  if(catalogGeneric(wf))return !isPlatformAdmin();
  return catalogForeign(wf.projectId)||!issueProjectWritable(wf.projectId);
}
function flowReadOnlyReason(wf=state.workflow){
  if(!wf)return lfT('先选择或新建一条 LOOP','Select or create a LOOP first','Chọn hoặc tạo một LOOP trước');
  if(wf.status==='archived')return lfT('请从已归档列表恢复此 LOOP','Restore this LOOP from the Archived list','Khôi phục LOOP này từ danh sách đã lưu trữ');
  if(catalogGeneric(wf))return lfT('通用模板为只读，请先「复制到本项目」再修改','Copy this built-in template to your project to edit it','Mẫu LOOP chung chỉ có quyền đọc; hãy sao chép vào dự án để chỉnh sửa');
  if(catalogForeign(wf.projectId))return lfT('这是其他项目的共享 LOOP，请先复制到本项目再改','Copy this shared LOOP to your project to edit it','Đây là LOOP được chia sẻ từ dự án khác; hãy sao chép vào dự án của bạn để chỉnh sửa');
  return lfT('此项目仅可查看','Read-only access to this project','Bạn chỉ có quyền xem dự án này');
}
function flowStatusPill(wf){
  if(wf.status==='archived')return {cls:'ro',label:lfT('已归档','Archived')};
  if(catalogGeneric(wf))return isPlatformAdmin()?{cls:'draft',label:'通用模板 · 可编辑'}:{cls:'ro',label:'只读'};
  if(flowReadOnly(wf))return {cls:'ro',label:lfT('只读','Read-only')};
  if(state.workflowDirty||!wf.revision)return {cls:'draft',label:lfT('未保存的工作稿','Unsaved draft')};
  if(!workflowNeedsPublish(wf))return {cls:'ok',label:lfT('已发布内容','Published content')};
  return {cls:'draft',label:lfT('已保存草稿','Saved draft')};
}
let workflowPublishing=false;
const copiedWorkflowRoleChecks=new Map();
function missingWorkflowRoles(workflow){
  return (workflow?.nodes||[]).filter(node=>node.type==='agent'&&node.agentId&&!isPreviewBuildNode(node.id)
    &&!(state.data.agents||[]).some(role=>role.id===node.agentId&&projectWorkflowAgent(role,workflow.projectId)));
}
function prepareWorkflowCopy(workflow,forceRefresh=false){
  replaceCatalogItem('workflow',workflow);
  const bindings=(workflow.nodes||[]).filter(node=>node.type==='agent'&&node.agentId&&!isPreviewBuildNode(node.id));
  if(bindings.length&&(forceRefresh||missingWorkflowRoles(workflow).length))copiedWorkflowRoleChecks.set(workflow.id,{status:'loading'});
}
// A LOOP copied outside this page (by the AI assistant, in another tab or by
// another member) binds roles created after the role catalog was loaded, and
// the catalog list refresh brings in the LOOP but not its roles. Reload the
// catalog before calling them unavailable; roles still missing afterwards are
// not fetched again until the set changes.
const workflowRoleReloads=new Map();
function missingWorkflowRoleKey(workflow){return missingWorkflowRoles(workflow).map(node=>node.agentId).sort().join(',')}
function workflowRolesLoading(workflow=state.workflow){
  return copiedWorkflowRoleChecks.get(workflow?.id)?.status==='loading'||workflowRoleReloads.get(workflow?.id)==='loading';
}
async function reloadMissingWorkflowRoles(workflow=state.workflow){
  if(!workflow?.id||catalogGeneric(workflow)||copiedWorkflowRoleChecks.has(workflow.id))return false;
  const key=missingWorkflowRoleKey(workflow),previous=workflowRoleReloads.get(workflow.id);
  if(!key||previous==='loading'||previous===key)return false;
  workflowRoleReloads.set(workflow.id,'loading');
  if(state.workflow?.id===workflow.id){renderCanvas();renderProperties()}
  const loaded=await reloadCatalogAfterAdoption();
  const current=state.workflow?.id===workflow.id?state.workflow:workflow;
  const still=loaded?missingWorkflowRoleKey(current):'';
  if(still)workflowRoleReloads.set(workflow.id,still);else workflowRoleReloads.delete(workflow.id);
  if(state.workflow?.id===workflow.id){renderCanvas();renderProperties()}
  return loaded&&!still;
}
async function reloadCopiedWorkflowRoles(workflow){
  if(!copiedWorkflowRoleChecks.has(workflow.id))return true;
  copiedWorkflowRoleChecks.set(workflow.id,{status:'loading'});
  if(state.workflow?.id===workflow.id){renderFlowHeader();renderCanvas()}
  const stored=(state.data.workflows||[]).find(item=>item.id===workflow.id)||workflow;
  const loaded=await reloadCatalogAfterAdoption(stored);
  const current=state.workflow?.id===workflow.id?state.workflow:workflow;
  const missing=missingWorkflowRoles(current);
  if(loaded&&!missing.length)copiedWorkflowRoleChecks.delete(workflow.id);
  else copiedWorkflowRoleChecks.set(workflow.id,{status:'failed',missing:missing.map(workflowStepLabel)});
  if(state.workflow?.id===workflow.id){renderWorkflowMeta();renderCanvas();renderProperties()}
  return loaded&&!missing.length;
}
function notifyWorkflowCopy(loaded,workflow){
  const project=workflow&&(state.data.projects||[]).find(item=>item.id===workflow.projectId);
  const destination=project&&(project.name||project.id);
  const saved=destination?lfT(`副本已保存到「${destination}」。`,`Copy saved to “${destination}”.`, `Đã lưu bản sao vào “${destination}”.`)
    :loaded?lfT('副本已创建。','Copy created.'):lfT('副本已保留。','The copy is saved.');
  const next=loaded?lfT('可在配置检查中查看运行依赖。','Check run requirements in Configuration check.')
    :lfT('请在设计器中重新加载角色。','Reload its roles in the designer.');
  toast(`${saved} ${next}`,loaded?'ok':'info',4200,{data:!!destination});
}
function workflowNeedsPublish(wf=state.workflow){
  return !!wf&&(state.workflowDirty||wf.status!=='published'||(wf.publishedRevision||wf.revision)!==wf.revision);
}
function renderFlowHeader(){
  const wf=state.workflow;
  const title=$('#flowCommandTitle');
  if(title){
    if(wf)title.setAttribute?.('data-i18n-skip','');else title.removeAttribute?.('data-i18n-skip');
    title.textContent=wf?(sopSeedWorkflowDisplayName(wf)||'未命名流程'):'选择或新建 LOOP';
    title.title=wf?sopSeedWorkflowDisplayName(wf):'';
  }
  const copyName=$('#copyWorkflowName');if(copyName)copyName.hidden=!wf
  const meta=$('#workflowMeta');
  if(meta){
    if(!wf)meta.innerHTML='<span>还没有打开流程</span>';
    else{
      const p=flowStatusPill(wf),version=workflowVersionLabel(wf);
      const published=version?lfT(`已发布版本 ${version}`,`Published release ${version}`, `Đã phát hành phiên bản ${version}`):'';
      meta.innerHTML=`<span class="fd-pill ${p.cls}"><span class="dot"></span>${escapeHTML(p.label)}</span>${published?`<span>${escapeHTML(published)}</span><span class="fd-dotsep"></span>`:''}<span class="v-step">${(wf.nodes||[]).length} 步</span><span class="fd-dotsep v-step-sep"></span>`;
    }
  }
  const roleNotice=$('#copyRoleNotice'),roles=copiedWorkflowRoleChecks.get(wf?.id);
  if(roleNotice){
    roleNotice.hidden=!roles;
    if(roles){
      const loading=roles.status==='loading',missing=roles.missing?.join(lfT('、',', ', ', '));
      const summary=loading?lfT('正在读取副本角色…','Loading copied roles…')
        :missing?lfT(`副本已保留，需检查或重新绑定角色的步骤：${missing}`,`Copy saved. Steps with roles to check or rebind: ${missing}`, `Đã giữ bản sao. Các bước cần kiểm tra hoặc gắn lại vai trò: ${missing}`)
          :lfT('副本已保留，角色目录加载失败','Copy saved. Could not load the role catalog.');
      roleNotice.innerHTML=`<span data-copy-role-status role="status">${escapeHTML(summary)}</span>${loading?'':`<button type="button" class="fd-btn sm ghost" data-reload-copy-roles>${lfT('重新加载角色','Reload roles')}</button>`}`;
      const retry=roleNotice.querySelector('[data-reload-copy-roles]');
      if(retry)retry.onclick=async()=>notifyWorkflowCopy(await reloadCopiedWorkflowRoles(wf));
    }
  }
  const chip=$('#sandboxChip');
  if(chip){
    chip.hidden=!wf;
    const sb=(state.data?.sandboxes||[]).find(s=>s.id===wf?.sandboxProfileId),label=$('#sandboxChipLabel');
    if(label)label.textContent=wf?.autoSelectSandbox?sopAutoSandboxLabel():(sb?sopSandboxLabel(sb):wf?.sandboxProfileId)||'未设置沙箱';
  }
  const ro=flowReadOnly(wf),pending=!!(wf&&state.workflowDirty&&!ro);
  const settingsFields=$('#flowSettingsFields');if(settingsFields)settingsFields.disabled=ro;
  const settingsHint=$('#flowSettingsStatusHint');
  if(settingsHint)settingsHint.textContent=wf&&ro?flowReadOnlyReason(wf):lfT('修改后点击右上角「保存」生效','Save your changes using the button above');
  const canWriteProject=issueProjectWritable(state.projectFilter);
  for(const selector of ['#newSOPFromFlow','#flowFromTemplate']){
    const button=$(selector);if(button)button.hidden=!canWriteProject;
  }
  const canCopy=Boolean(wf&&ro&&state.projectFilter&&canWriteProject&&wf.status!=='archived'&&(catalogGeneric(wf)||catalogForeign(wf.projectId)&&wf.shared));
  const copyToProject=$('#flowCopyToProject');
  if(copyToProject){
    const label=lfT('复制到本项目并编辑','Copy to this project and edit');
    copyToProject.hidden=!canCopy;
    copyToProject.onclick=()=>cloneWorkflow(wf.id);
    copyToProject.setAttribute('aria-label',label);
    copyToProject.querySelector('.lbl').textContent=label;
  }
  const arrangeButton=$('#canvasArrange');if(arrangeButton)arrangeButton.disabled=ro||!wf?.nodes?.length;
  const save=$('#saveWorkflow');
  if(save){
    save.disabled=!pending;save.classList.toggle('dirty',pending);
    save.dataset.tip=!wf?'先选择一条 LOOP':ro?flowReadOnlyReason(wf):pending?'有未保存的修改':'所有修改已保存';
  }
  const label=$('#saveStateLabel');if(label)label.textContent=pending?'保存':'已保存';
  const top=$('#saveState');if(top){top.textContent=state.workflowDirty?'有未保存更改':'已同步';top.style.color=state.workflowDirty?'#e59a24':''}
  const publish=$('#publishWorkflow');
  if(publish){publish.hidden=canCopy;publish.disabled=ro||workflowPublishing||!workflowNeedsPublish(wf);publish.dataset.tip=ro?flowReadOnlyReason(wf):workflowPublishing?'正在发布':!workflowNeedsPublish(wf)?'当前内容已发布，修改后可发布新版本':'发布为新版本';publish.setAttribute('aria-busy',String(workflowPublishing))}
  const quickSave=$('#flowSettingsQuickSave');if(quickSave)quickSave.disabled=ro;
  const discard=$('#discardWorkflow');if(discard)discard.hidden=!(wf&&state.workflowDirty);
  $('#flowView')?.classList.toggle('fd-readonly',!!wf&&ro);
  if(typeof flowPalette!=='undefined'&&flowPalette.isSwitcherOpen())flowPalette.renderSwitcher();
}
function renderWorkflowMeta(){
  const workflows=catalogWorkflows();
  const wf=state.workflow;
  const browserVerification=$('#workflowBrowserVerification');
  browserVerification.checked=!!wf?.browserVerification;
  browserVerification.disabled=flowReadOnly(wf);
  if(typeof renderWorkflowProjectCredentials==='function')renderWorkflowProjectCredentials(wf);
  // Generic templates and an unsaved AI draft are not in the project LOOP list.
  // Keep the open workflow selected while it is being previewed.
  const options=wf&&!workflows.some(w=>w.id===wf.id)?[wf,...workflows]:workflows;
  $('#workflowSelect').innerHTML=options.map(w=>`<option data-i18n-skip value="${escapeHTML(w.id)}" ${wf&&w.id===wf.id?'selected':''}>${escapeHTML(sopSeedWorkflowDisplayName(w))}</option>`).join('');
  if(!wf){
    $('#workflowName').value='';$('#workflowDescription').value='';$('#workflowOwner').value='';$('#workflowSandbox').innerHTML='';
    $('#workflowStatus').value='draft';$('#workflowTags').value='';$('#workflowMetricCategory').value='';$('#workflowSOPLane').value='';
    const pill=$('#flowSettingsPill');if(pill)pill.textContent='未选择流程';
    renderFlowHeader();
    if(typeof flowPalette!=='undefined')flowPalette.render();
    return;
  }
  normalizeWorkflowNotifications(wf);
 const notificationHost=$('#workflowNotificationEditor');if(notificationHost)mountNotificationEditor(notificationHost,wf.notifications,{sourceType:'run',kind:'sop',projectId:wf.projectId||state.projectFilter},()=>dirty());
 $('#workflowName').value=wf.name;$('#workflowDescription').value=wf.description||'';
  $('#workflowOwner').value=wf.owner||'';$('#workflowStatus').value=wf.status||'draft';$('#workflowTags').value=(wf.tags||[]).join(', ');$('#workflowMetricCategory').value=wf.metricCategory||'';$('#workflowSOPLane').value=wf.sopLane||'';
  const previewOn=!!wf.preview?.enabled, hasPreviewNode=(wf.nodes||[]).some(n=>isPreviewBuildNode(n.id));
  if(previewOn!==hasPreviewNode)syncPreviewBuildGraph();
  const sandboxSelect=$('#workflowSandbox');
  sandboxSelect.innerHTML=sopSandboxOptionsHTML(sopSandboxOptions());
  sandboxSelect.value=sopSandboxValue(wf);
  const pill=$('#flowSettingsPill');if(pill)pill.textContent=flowStatusPill(wf).label;
  renderFlowHeader();
  if(typeof flowPalette!=='undefined')flowPalette.render();
}
async function syncWorkflowFromServer(id,{applyIfClean=true}={}){
  if(!id)return null;
  try{
    const fresh=await api(`/api/workflows/${encodeURIComponent(id)}`,{silent:true});
    if(!fresh||fresh.id!==id)return null;
    if(Array.isArray(state.data?.workflows)){
      const i=state.data.workflows.findIndex(w=>w.id===id);
      if(i>=0)state.data.workflows[i]=clone(fresh);
      else state.data.workflows.unshift(clone(fresh));
    }
    if(applyIfClean&&state.workflow?.id===id&&!state.workflowDirty&&((fresh.revision||0)!==(state.workflow.revision||0)||fresh.updatedAt!==state.workflow.updatedAt)){
      state.workflow=clone(fresh);
      markWorkflowClean();
      renderWorkflowMeta();renderCanvas();renderProperties();
    }
    return fresh;
  }catch{return null}
}
async function switchFlowWorkflow(id){
  if(!id||id===state.workflow?.id)return false;
  const next=(state.data?.workflows||[]).find(w=>w.id===id);
  if(!next){toast('LOOP 不存在或已删除');return false}
  if(state.workflowDirty&&!(await afConfirm({title:'放弃修改并切换流程？',message:'当前流程有未保存修改。切换后将丢弃这些修改。',danger:true,confirmText:'放弃修改并切换',cancelText:'继续编辑'}))){renderWorkflowMeta();return false}
  state.workflow=clone(next);state.selectedNode=null;state.connectFrom=null;state.connectCursor=null;state.renamingNode=null;
  markWorkflowClean();flowHistory.clear();rememberOpenWorkflow();renderAll();refreshGenericWorkflowRoles();reloadMissingWorkflowRoles();
  void syncWorkflowFromServer(id);
  return true;
}
function sopWorkflowChoices(exceptId){
  return catalogWorkflows().filter(w=>w.id&&w.id!==exceptId&&w.status!=='archived');
}
function sopDeclaredArtifacts(wf){
  const seen=new Set(),out=[];
  (wf?.nodes||[]).forEach(n=>(n.artifactOutputs||[]).forEach(a=>{
    const name=String(a.name||'').trim();
    if(!name||seen.has(name))return;
    seen.add(name);
    out.push({name,path:a.path||(name+'.md'),mediaType:a.mediaType||'text/markdown',required:!!a.required});
  }));
  return out;
}
function addNode(type,opts={}){
  if(!state.workflow)return toast('流程尚未加载');
  if(flowReadOnly())return toast(flowReadOnlyReason());
  const at=opts.at?{x:Math.round(opts.at.x/10)*10,y:Math.round(opts.at.y/10)*10}:flowViewport.freeSpot();
  if(type==='preview'){
    const existing=state.workflow.nodes.find(n=>isPreviewBuildNode(n.id));
    if(existing){openNodeDrawer(existing.id);return toast('预览节点已存在，可拖拽连线调整它的位置')}
    flowHistory.record();
    ensurePreviewContract();
    state.workflow.nodes.push({id:PREVIEW_BUILD_NODE_ID,name:'构建静态站点',type:'agent',agentId:PREVIEW_BUILD_AGENT_ID,executorId:workflowPreviewExecutor(state.workflow),executionScope:'run',joinRule:'none_failed_min_one_success',onFailure:'fail',retryStrategy:'targeted_fix',maxAttempts:2,maxReworks:1,position:at,artifactOutputs:[{name:'frontend-preview',path:'dist/index.html',required:true}]});
    state.selectedNode=PREVIEW_BUILD_NODE_ID;
    dirty();openNodeDrawer(PREVIEW_BUILD_NODE_ID);
    return;
  }
  flowHistory.record();
  const labels={agent:'新 Agent 节点',script:'脚本节点',approval:'人工门禁',sop:'LOOP 节点'};
  const firstSOP=type==='sop'?sopWorkflowChoices(state.workflow.id)[0]:null;
  const agentId=type==='agent'?(opts.agentId||workflowAgents()[0]?.id||''):'';
  const agent=agentId?workflowAgent(agentId):null;
  const node={id:uid(type),name:firstSOP?.name||(opts.agentId&&agent?.name)||labels[type]||'新节点',type,agentId,sopWorkflowId:firstSOP?.id||'',scriptLanguage:type==='script'?'shell':'',script:type==='script'?"printf 'passed\\n'":'',executionScope:'run',artifactOutputs:firstSOP?sopDeclaredArtifacts(firstSOP):[],rejectTo:'',onFailure:'fail',retryStrategy:'targeted_fix',carryOver:['failed_checks','last_error','upstream_artifacts'],maxAttempts:1,maxReworks:3,position:at};
  state.workflow.nodes.push(node);
  dirty();openNodeDrawer(node.id);
}
function flowMessageNodeName(n,wf){
  return sopSeedNodeDisplayName(n,wf);
}
// A default branch needs both an unconditional target edge and a conditional sibling.
function clearInvalidDefaultTargets(wf){
  for(const node of wf.nodes){
    if(!node.defaultTarget)continue;
    const outgoing=wf.edges.filter(edge=>edge.source===node.id);
    const fallback=outgoing.find(edge=>edge.target===node.defaultTarget);
    if(!fallback||fallback.condition||!outgoing.some(edge=>edge.condition))node.defaultTarget='';
  }
}
// Removes a node with its edges and any reject routes pointing at it.
function removeNode(id){
  const wf=state.workflow,n=wf?.nodes.find(x=>x.id===id);
  if(!n)return false;
  if(flowReadOnly()){toast(flowReadOnlyReason());return false}
  const name=flowMessageNodeName(n,wf);
  flowHistory.record();
  wf.nodes=wf.nodes.filter(x=>x.id!==id);
  wf.edges=wf.edges.filter(e=>e.source!==id&&e.target!==id);
  wf.nodes.forEach(x=>{
    if(x.rejectTo===id){x.rejectTo='';x.onFailure='fail'}
  });
  clearInvalidDefaultTargets(wf);
  if(isPreviewBuildNode(id)&&wf.preview)delete wf.preview;
  if(state.selectedNode===id)state.selectedNode=null;
  if(state.renamingNode===id)state.renamingNode=null;
  dirty();renderCanvas();renderProperties();
  flowToast(window.lfT(`已删除「${name}」`,`Deleted “${name}”`,`Đã xóa “${name}”`),{undo:true,localized:true});
  return true;
}
function deleteSelected(){if(state.selectedNode)removeNode(state.selectedNode)}
function duplicateNode(id){
  const wf=state.workflow,n=wf?.nodes.find(x=>x.id===id);
  if(!n||isPreviewBuildNode(id))return null;
  if(flowReadOnly()){toast(flowReadOnlyReason());return null}
  flowHistory.record();
  const copy=clone(n);
  Object.assign(copy,{id:uid(n.type||'node'),name:`${n.name} 副本`,position:{x:(n.position?.x||0)+40,y:(n.position?.y||0)+40},rejectTo:''});
  if(copy.onFailure==='reject')copy.onFailure='fail';
  wf.nodes.push(copy);
  dirty();openNodeDrawer(copy.id);
  flowToast('已复制（不含连线）',{undo:true});
  return copy;
}
let flowNeedsFitId=null;
function arrangeWorkflowNodes(wf=state.workflow,{animate=false}={}){
  if(!wf||typeof workflowStages!=='function')return false;
  const targets=[];
  workflowStages(wf).forEach((column,x)=>column.forEach((node,y)=>{
    const pos={x:80+x*320,y:80+y*190};
    if(node.position?.x!==pos.x||node.position?.y!==pos.y)targets.push({node,pos});
  }));
  if(!targets.length)return false;
  if(typeof flowHistory!=='undefined'&&flowHistory?.record)flowHistory.record();
  targets.forEach(({node,pos})=>{
    node.position=pos;
    if(animate){
      const el=flowNodeEl(node.id);
      if(el){el.style.left=pos.x+'px';el.style.top=pos.y+'px'}
    }
  });
  return true;
}
function fitCanvasOrDefer(){
  if(typeof flowViewport==='undefined')return;
  const canvas=$('#canvas');
  if(!canvas||canvas.hidden||!canvas.clientWidth||!canvas.clientHeight){flowNeedsFitId=state.workflow?.id||null;return}
  flowNeedsFitId=null;
  flowViewport.fit();
}
function arrangeBeforeCommit(){
  if(!state.workflow||(typeof flowReadOnly==='function'&&flowReadOnly(state.workflow)))return false;
  if(!arrangeWorkflowNodes(state.workflow))return false;
  if(typeof renderCanvas==='function')renderCanvas();
  fitCanvasOrDefer();
  return true;
}
function arrange(){
  if(!state.workflow)return;
  if(flowReadOnly())return toast(flowReadOnlyReason());
  const stage=$('#canvasStage');
  const moved=arrangeWorkflowNodes(state.workflow,{animate:true});
  if(moved){
    stage?.classList.add('anim','arranging');
    dirty();
    setTimeout(()=>{stage?.classList.remove('arranging');renderCanvas();fitCanvasOrDefer()},380);
  }else{
    fitCanvasOrDefer();
  }
  flowToast('已按依赖层级整理画布',{undo:moved});
}
// Layouts saved for the narrower legacy node, or templates on a 240px column
// pitch, overlap the 244px node: the overlap hides the ports, so no reject
// route can be drawn. Rows/columns that are that crowded are widened
// proportionally in memory; a later save keeps it. Diagonal or far-off
// overlaps are left to the user (and "整理").
const FLOW_SPREAD={w:244,h:132,pitchW:280,pitchH:160,maxFactor:1.6};
function spreadCrowdedNodes(wf){
  const nodes=(wf?.nodes||[]).filter(n=>n.position&&Number.isFinite(n.position.x)&&Number.isFinite(n.position.y));
  let minDx=Infinity,minDy=Infinity;
  for(let i=0;i<nodes.length;i++)for(let j=i+1;j<nodes.length;j++){
    const dx=Math.abs(nodes[i].position.x-nodes[j].position.x),dy=Math.abs(nodes[i].position.y-nodes[j].position.y);
    if(dy<40&&dx>=1&&dx<FLOW_SPREAD.w+16)minDx=Math.min(minDx,dx);
    else if(dx<40&&dy>=1&&dy<FLOW_SPREAD.h+8)minDy=Math.min(minDy,dy);
  }
  const fx=minDx<Infinity?FLOW_SPREAD.pitchW/minDx:1,fy=minDy<Infinity?FLOW_SPREAD.pitchH/minDy:1;
  const sx=fx>1&&fx<=FLOW_SPREAD.maxFactor,sy=fy>1&&fy<=FLOW_SPREAD.maxFactor;
  if(!sx&&!sy)return false;
  const x0=Math.min(...nodes.map(n=>n.position.x)),y0=Math.min(...nodes.map(n=>n.position.y));
  nodes.forEach(n=>{n.position={x:sx?x0+Math.ceil((n.position.x-x0)*fx/10)*10:n.position.x,y:sy?y0+Math.ceil((n.position.y-y0)*fy/10)*10:n.position.y}});
  return true;
}

const FLOW_NODE_TYPES={agent:{icon:'bot',label:'Agent 步骤'},script:{icon:'terminal',label:'脚本步骤'},sop:{icon:'layers',label:'子 LOOP'},preview:{icon:'eye',label:'预览构建'},approval:{icon:'shield',label:'人工门禁'}};
function flowNodeKind(n){return isPreviewBuildNode(n.id)?'preview':(FLOW_NODE_TYPES[n.type]?n.type:'approval')}
function flowNodeTint(n){
  const kind=flowNodeKind(n);
  if(kind==='agent'&&n.agentId)return flowPalette.roleTint(n.agentId);
  return {agent:'79 107 255',script:'139 92 246',sop:'14 165 233',preview:'217 119 6',approval:'16 163 127'}[kind];
}
function flowNodeEl(id){return document.querySelector(`#nodes .flow-node[data-id="${CSS.escape(id)}"]`)}
// Keep in step with the engine's followsSOPExecutorDefault: an unpinned role, or a
// CodeBuddy role copied from a generic template, runs on the responsible user's executor.
function nodeFollowsOwnerExecutor(n,agent){
  if(!agent||n.executorId||String(agent.model||'').trim()||String(agent.effort||'').trim())return false;
  if(!agent.executorId)return true;
  if(agent.executorId!=='codebuddy'||(agent.projectId||'')!==(state.workflow?.projectId||''))return false;
  if(catalogGeneric(state.workflow))return true;
  const projectId=state.workflow?.projectId||'',source=workflowTemplateSource(state.workflow);
  if(!source)return false;
  const roleIds=state.templateSourceRoles?.source===source?state.templateSourceRoles.ids
    :((state.data.workflows||[]).find(w=>w.id===source&&catalogGeneric(w))?.nodes||[]).map(node=>node.agentId).filter(Boolean);
  return roleIds.some(id=>id===agent.id||`${id}-${projectId}`===agent.id);
}
function nodeModelLabel(n,agent){
  if(nodeFollowsOwnerExecutor(n,agent))return '跟随责任人';
  const exec=(state.data.executors||[]).find(x=>x.id===(agent?.executorId||n.executorId));
  return agent?.model||exec?.model||exec?.name||'';
}
function nodeMeta(n){
  if(isPreviewBuildNode(n.id)){
    const model=workflowPreviewModel(state.workflow);
    return {kind:'preview',subtitle:'静态站点构建',tags:model?[{text:model}]:[]};
  }
  if(n.type==='agent'){
    const a=workflowAgent(n.agentId),generic=catalogGeneric(state.workflow);
    const roleCheck=copiedWorkflowRoleChecks.get(state.workflow?.id);
    const loading=workflowRolesLoading();
    const roleMissing=roleCheck?.status==='failed'?lfT('检查角色绑定','Check role binding'):lfT('角色不可用','Role unavailable');
    const subtitle=a?.name||(n.agentId?(loading?lfT('正在读取角色…','Loading role…'):generic?n.agentId:roleMissing):'未绑定角色');
    const tags=[];
    if(!n.agentId)tags.push({text:'未绑定角色',warn:true});
    else if(!a){
      if(!loading)tags.push({text:generic?'通用模板角色':roleMissing,warn:!generic});
    }
    else{
      const model=nodeModelLabel(n,a);
      tags.push(model?{text:model}:{text:'未选模型',warn:!generic});
      tags.push({text:`${effectiveNodeArtifacts(n,a).length} 产物`});
      tags.push({text:a.loop?.enabled?`${a.loop.maxIterations||1} 轮 Loop`:'单轮'});
    }
    return {kind:'agent',subtitle,tags};
  }
  if(n.type==='script'){
    const line=(n.script||'').trim().split('\n')[0];
    return {kind:'script',subtitle:n.scriptLanguage==='python'?'Python 脚本':'Shell 脚本',tags:[line?{text:line,mono:true}:{text:'未配置脚本',warn:true}]};
  }
  if(n.type==='sop'){
    const wf=sopWorkflowChoices().find(w=>w.id===n.sopWorkflowId)||(state.data.workflows||[]).find(w=>w.id===n.sopWorkflowId);
    const arts=(n.artifactOutputs||[]).map(a=>a.name).filter(Boolean);
    const tags=!n.sopWorkflowId?[{text:'未选择流程',warn:true}]:!wf?[{text:'流程不可用',warn:true}]:[{text:arts.length?`交给下一步：${arts.join('、')}`:'产物交给下一步'}];
    return {kind:'sop',subtitle:wf?sopSeedWorkflowDisplayName(wf):(n.sopWorkflowId?window.lfT('流程不可用','SOP unavailable','SOP không khả dụng'):window.lfT('未选择流程','No SOP selected','Chưa chọn SOP')),tags};
  }
  return {kind:'approval',subtitle:'人工门禁',tags:[{text:approversDesignated(n.approvers)?`确认人：${approversText(n.approvers)}`:'等待人工确认'}]};
}
// Designation only narrows who decides, so offer the project's writers; LOOPs
// without a member list (shared or open projects) offer every user.
function flowApproverCandidates(){
  const users=state.data.users||[];
  const project=(state.data.projects||[]).find(p=>p.id===(state.workflow?.projectId||state.projectFilter));
  if(!project||(!Number(project.ownerId)&&!(project.members||[]).length))return users;
  const writers=new Set([Number(project.ownerId),...(project.members||[]).filter(m=>String(m.role||'').trim().toLowerCase()!=='viewer').map(m=>Number(m.userId))]);
  return users.filter(u=>writers.has(Number(u.id)));
}
function flowApproverPane(n){
  const ids=approverUserIds(n.approvers),roles=approverRoles(n.approvers);
  const roleChecks=approverRoleOptions().map(r=>`<label class="fd-check"><input type="checkbox" data-approver-role="${r.id}" ${roles.includes(r.id)?'checked':''}><span>${escapeHTML(r.label)}</span></label>`).join('');
  const chips=ids.map(id=>`<span class="fd-approver" data-i18n-data>${escapeHTML(userDisplay(userById(id))||`用户 ${id}`)}<button type="button" data-approver-remove="${id}" aria-label="${escapeHTML(lfT('移除确认人','Remove approver'))}">${flowPalette.icon('x',11)}</button></span>`).join('');
  const options=flowApproverCandidates().filter(u=>!ids.includes(Number(u.id))).map(u=>`<option value="${escapeHTML(String(u.id))}" data-i18n-skip>${escapeHTML(userDisplay(u))}</option>`).join('');
  const empty=!roles.length&&!ids.length?`<span class="fd-approver-empty">${lfT('未指定：项目中有编辑权限的成员都可以确认','Not set: any project member with edit access can approve')}</span>`:'';
  return `<div class="fd-field"><label>${lfT('谁来确认','Who approves')}</label><span class="fd-approver-sub">${lfT('按角色','By role')}</span><div class="fd-approver-roles">${roleChecks}</div><span class="fd-approver-sub">${lfT('指定成员','Specific members')}</span><div class="fd-approvers">${chips||empty}</div><select class="select" id="addApprover"><option value="">${lfT('添加指定确认人','Add a designated approver')}</option>${options}</select><p class="prop-hint">${lfT('角色按每次运行解析：项目 Owner、维护者、成员取运行所属项目，运行负责人是发起运行或认领需求的人。指定后，只有命中角色或成员的人和平台管理员可以通过、退回或重跑这一步，并只进入他们的「待我确认」；被指定的人仍需在项目中有编辑权限。','Roles resolve for each run: owner, maintainers and members come from the run’s project, and the run owner is whoever started the run or picked up the requirement. Once set, only matching people and platform admins can approve, send back, or rerun this step, and it appears only in their approvals. Designated people still need edit access to the project.')}</p></div>`;
}
function bindFlowApproverPane(host,n){
  const save=(ids,roles)=>{
    flowHistory.record();
    const next={...(ids.length?{userIds:ids}:{}),...(roles.length?{roles}:{})};
    if(ids.length||roles.length)n.approvers=next;else delete n.approvers;
    dirty();renderProperties();renderCanvas();
  };
  const add=host.querySelector('#addApprover');
  if(add)add.onchange=()=>{const id=Number(add.value);if(id>0)save([...approverUserIds(n.approvers),id],approverRoles(n.approvers))};
  host.querySelectorAll('[data-approver-remove]').forEach(b=>b.onclick=()=>save(approverUserIds(n.approvers).filter(id=>id!==Number(b.dataset.approverRemove)),approverRoles(n.approvers)));
  host.querySelectorAll('[data-approver-role]').forEach(box=>box.onchange=()=>{
    const picked=[...host.querySelectorAll('[data-approver-role]:checked')].map(el=>el.dataset.approverRole);
    save(approverUserIds(n.approvers),approverRoleOptions().map(r=>r.id).filter(id=>picked.includes(id)));
  });
}
function flowNodeHTML(n,run,ro){
  const m=nodeMeta(n),kind=m.kind,status=run?.nodes?.[n.id]?.status||'';
  const agent=kind==='agent'?workflowAgent(n.agentId):null;
  const tile=agent?escapeHTML(flowPalette.initial(sopSeedRoleDisplayName(agent,state.workflow))):flowPalette.icon(FLOW_NODE_TYPES[kind].icon,16);
  const displayedName=sopSeedNodeDisplayName(n,state.workflow);
  const displayedSubtitle=agent?sopSeedRoleDisplayName(agent,state.workflow):m.subtitle;
  const title=state.renamingNode===n.id?`<input class="fd-rename" value="${escapeHTML(displayedName)}" maxlength="120" aria-label="重命名步骤">`:escapeHTML(displayedName);
  const cls=['flow-node','fd-node','t-'+kind,state.selectedNode===n.id?'sel':'',state.connectFrom===n.id?'connecting':'',status?'s-'+status:'',kind==='preview'?'preview-build':''].filter(Boolean).join(' ');
  const tags=m.tags.map(t=>`<span class="fd-tag${t.warn?' warn':''}${t.mono?' mono':''}" title="${escapeHTML(t.text)}">${escapeHTML(t.text)}</span>`).join('');
  const outs=`<div class="fd-out ok">成功<span class="fd-port out" data-outlet="success" title="拖到下一步"></span></div>`+(kind==='preview'?'':`<div class="fd-out rj">失败打回<span class="fd-port out" data-outlet="reject" title="拖到失败时要打回的步骤"></span></div>`);
  return `<div class="${cls}" data-id="${escapeHTML(n.id)}" style="left:${n.position.x}px;top:${n.position.y}px;--tint:${flowNodeTint(n)}"><span class="fd-port in" title="连到这里"></span><div class="fd-nh"><span class="fd-tile">${tile}</span><div class="fd-nt"><div class="node-title" data-i18n-skip>${title}</div><div class="node-subtitle"${agent||kind==='sop'?' data-i18n-skip':''}>${escapeHTML(displayedSubtitle)}</div></div>${status?`<span class="fd-status s-${escapeHTML(status)}">${statusText(status)||escapeHTML(status)}</span>`:''}${ro?'':`<button type="button" class="fd-more" data-node-menu aria-label="更多操作">${flowPalette.icon('more')}</button>`}</div><div class="fd-nbody">${tags}</div><div class="fd-outs">${outs}</div></div>`;
}
function renderCanvas(){
  const nodes=$('#nodes');if(!nodes)return;
  const wf=state.workflow,empty=$('#canvasEmpty');
  flowNodeMetrics.cache?.clear();
  if(!wf){nodes.innerHTML='';if(empty)empty.hidden=false;renderEdges();flowViewport.afterRender();return}
  const steps=wf.nodes||[];
  if(empty)empty.hidden=steps.length>0;
  steps.forEach((node,index)=>{node.position??={x:80+index*320,y:80}});
  spreadCrowdedNodes(wf);
  const ro=flowReadOnly();
  nodes.innerHTML=steps.map(n=>flowNodeHTML(n,state.activeRun,ro)).join('');
  nodes.querySelectorAll('.flow-node').forEach(bindFlowNode);
  bindNodeRename(nodes.querySelector('.fd-rename'));
  renderEdges();
  flowViewport.afterRender();
}
function bindFlowNode(el){
  const n=state.workflow.nodes.find(x=>x.id===el.dataset.id);if(!n)return;
  el.addEventListener('pointerdown',e=>{
    if(e.button!==0||e.target.closest('.fd-port,.fd-more,input'))return;
    e.stopPropagation();closeNodeMenu();
    if(state.connectFrom&&state.connectFrom!==n.id){completeFlowConnect(n);return}
    const sx=e.clientX,sy=e.clientY,start={x:n.position.x,y:n.position.y},ro=flowReadOnly();
    let moved=false;
    el.setPointerCapture(e.pointerId);
    const move=ev=>{
      if(ro||(!moved&&Math.hypot(ev.clientX-sx,ev.clientY-sy)<4))return;
      if(!moved){flowHistory.record();moved=true;el.classList.add('dragging')}
      const z=flowViewport.zoom;
      n.position={x:Math.round((start.x+(ev.clientX-sx)/z)/10)*10,y:Math.round((start.y+(ev.clientY-sy)/z)/10)*10};
      el.style.left=n.position.x+'px';el.style.top=n.position.y+'px';
      scheduleFlowEdges();
    };
    const up=()=>{
      el.removeEventListener('pointermove',move);el.removeEventListener('pointerup',up);el.removeEventListener('pointercancel',up);
      el.classList.remove('dragging');
      if(moved){renderEdges();dirty()}else openNodeDrawer(n.id);
    };
    el.addEventListener('pointermove',move);el.addEventListener('pointerup',up);el.addEventListener('pointercancel',up);
  });
  el.addEventListener('dblclick',e=>{if(!e.target.closest('input'))openNodeDrawer(n.id)});
  el.querySelector('[data-node-menu]')?.addEventListener('click',e=>{e.stopPropagation();openNodeMenu(n.id,e.currentTarget)});
  el.querySelectorAll('.fd-port.out').forEach(port=>port.addEventListener('pointerdown',e=>startFlowConnect(e,n,port.dataset.outlet)));
  el.querySelector('.fd-port.in')?.addEventListener('pointerdown',e=>{if(state.connectFrom&&state.connectFrom!==n.id){e.stopPropagation();completeFlowConnect(n)}});
}
function startNodeRename(id){
  if(flowReadOnly()||!state.workflow?.nodes.some(n=>n.id===id))return;
  state.renamingNode=id;renderCanvas();
}
function bindNodeRename(input){
  if(!input)return;
  const id=state.renamingNode;
  input.focus();input.select();
  const done=commit=>{
    if(state.renamingNode!==id)return;
    state.renamingNode=null;
    const n=state.workflow?.nodes.find(x=>x.id===id),name=input.value.trim();
    if(commit&&n&&name&&name!==sopSeedNodeDisplayName(n,state.workflow)&&name!==n.name){flowHistory.record();n.name=name;dirty()}
    renderCanvas();if(state.selectedNode===id)renderProperties();
  };
  input.addEventListener('keydown',e=>{e.stopPropagation();if(e.isComposing||e.keyCode===229)return;if(e.key==='Enter'){e.preventDefault();done(true)}else if(e.key==='Escape'){e.preventDefault();done(false)}});
  input.addEventListener('blur',()=>done(true));
  input.addEventListener('pointerdown',e=>e.stopPropagation());
}

function flowGateConnections(gate,nodes=state.workflow?.nodes||[],edges=state.workflow?.edges||[]){
  const nodeLabel=id=>nodes.find(node=>node.id===id)?.name||id;
  const connectionNames=(connections,key)=>connections.map(edge=>nodeLabel(edge[key])+(edge.condition?lfT('（有条件）',' (conditional)'):'')).join(lfT('、',', ', ', '));
  const upstream=connectionNames(edges.filter(edge=>edge.target===gate.id),'source');
  const downstream=connectionNames(edges.filter(edge=>edge.source===gate.id),'target');
  const connections=[
    [lfT('上游连接','Incoming connections'),upstream||lfT('无 · 门禁作为入口启动','None · this gate starts as an entry')],
    [lfT('确认后继续','Continues on approval'),downstream||lfT('无后续连线','No outgoing connections')]
  ];
  if(gate.rejectTo)connections.push([lfT('打回步骤','Reject to step'),nodeLabel(gate.rejectTo)]);
  return connections;
}
function flowGateConnectionList(connections){
  return `<dl class="flow-gate-connections">${connections.map(([label,value])=>`<div><dt>${escapeHTML(label)}</dt><dd data-i18n-skip>${escapeHTML(value)}</dd></div>`).join('')}</dl>`;
}
function flowDiagnostics(){
  if(!state.workflow)return [];
  const nodes=state.workflow.nodes||[],edges=state.workflow.edges||[],incoming=new Map(nodes.map(n=>[n.id,0])),items=[];edges.forEach(e=>incoming.has(e.target)&&incoming.set(e.target,incoming.get(e.target)+1));
  const starts=nodes.filter(n=>incoming.get(n.id)===0);
  const entryNames=starts.map(n=>flowMessageNodeName(n,state.workflow)).join(lfT('、', ', ', ', '));
  const entryDetail=!nodes.length?lfT('至少添加一个节点','Add at least one step')
    :!starts.length?lfT('没有可启动的入口，请检查循环连接','No entry found. Check for circular dependencies.')
    :starts.length===1?lfT(`从「${entryNames}」开始`,`Starts with ${entryNames}`, `Bắt đầu từ “${entryNames}”`)
    :lfT(`流程从 ${entryNames} 并行启动，共 ${starts.length} 个入口。`,`Starts in parallel from ${entryNames} (${starts.length} entries).`, `Quy trình khởi chạy song song từ ${entryNames} (${starts.length} điểm bắt đầu).`);
  items.push({level:!starts.length?'error':starts.length===1?'ok':'warn',title:lfT('流程入口','Workflow entry'),detail:entryDetail});
  const autoSandbox=state.workflow.autoSelectSandbox,sandboxID=state.workflow.sandboxProfileId;
  items.push({level:autoSandbox||state.data.sandboxes?.some(s=>s.id===sandboxID)?'ok':'error',title:lfT('运行沙箱','Execution sandbox','Sandbox thực thi'),detail:autoSandbox?lfT('运行时按项目和任务选择沙箱','Choose sandbox from project and task at run time','Chọn sandbox theo dự án và tác vụ khi chạy'):sandboxID?lfT(`整条流程使用 ${sandboxID}`,`Whole workflow uses ${sandboxID}`,`Toàn bộ quy trình dùng ${sandboxID}`):lfT('尚未选择运行沙箱','No execution sandbox selected','Chưa chọn sandbox thực thi')});
  for(const gate of nodes.filter(node=>node.type==='approval')){
    const connected=edges.some(edge=>edge.target===gate.id||edge.source===gate.id);
    items.push({level:connected?'ok':'warn',title:flowMessageNodeName(gate,state.workflow),nodeId:gate.id,connections:flowGateConnections(gate,nodes,edges),
      detail:connected?'':lfT('此门禁独立启动。若要把关某一步，请把它接入对应前后步骤。','This gate starts independently. Connect it to the steps it should control.')});
  }
  nodes.forEach(n=>{
    const title=flowMessageNodeName(n,state.workflow);
    if(isPreviewBuildNode(n.id)){
      const inDeg=edges.filter(e=>e.target===n.id).length;
      const model=workflowPreviewModel(state.workflow);
      items.push({level:inDeg?'ok':'warn',title,detail:inDeg
        ?lfT(`插在流程中间：${model} 构建静态站点，运行成功后归档预览`,`Connected in the workflow: ${model} builds the static site and archives the preview after success`,`Trong quy trình: ${model} tạo trang tĩnh và lưu bản xem trước sau khi chạy thành công`)
        :lfT('还没有前序依赖，会作为流程入口直接运行；请从上游节点连线到此','No incoming dependency; this step would run at the start. Connect an upstream step.','Chưa có bước phụ thuộc phía trước; bước này sẽ chạy từ đầu. Hãy nối từ bước trước.')});
      return;
    }
    if(n.type==='agent'){
      const missing=[],agent=workflowAgent(n.agentId),generic=catalogGeneric(state.workflow);
      if(!n.agentId)missing.push(lfT('角色','Role','Vai trò'));
      else if(!agent)missing.push(generic?lfT('通用模板角色未加载','Starter-template role not loaded','Chưa tải vai trò của mẫu chung'):lfT('角色不属于当前项目或未共享','Role is not in this project or shared','Vai trò không thuộc dự án này hoặc chưa được chia sẻ'));
      else if(!generic&&!(agent.executorId||n.executorId))missing.push(lfT('角色未选模型','Role has no model selected','Vai trò chưa chọn mô hình'));
      if(!(n.artifactOutputs||[]).length&&!(agent?.artifactOutputs||[]).length)missing.push(lfT('角色产物契约','Role artifact contract','Hợp đồng sản phẩm của vai trò'));
      items.push({level:missing.length?'warn':'ok',title,detail:missing.length
        ?lfT(`尚未配置：${missing.join('、')}`,`Not configured: ${missing.join(', ')}`,`Chưa cấu hình: ${missing.join(', ')}`)
        :generic?lfT('已绑定通用模板角色；任务书与门禁在角色定义中','Starter-template role linked; its brief and gates are in the role definition','Đã gắn vai trò mẫu chung; nhiệm vụ và cổng kiểm duyệt nằm trong định nghĩa vai trò')
          :lfT('已绑定角色；任务书与门禁在角色定义中','Role linked; its brief and gates are in the role definition','Đã gắn vai trò; nhiệm vụ và cổng kiểm duyệt nằm trong định nghĩa vai trò')});
    }
    if(n.type==='sop'){
      const missing=[],wf=sopWorkflowChoices(state.workflow.id).find(w=>w.id===n.sopWorkflowId)||(state.data.workflows||[]).find(w=>w.id===n.sopWorkflowId);
      if(!n.sopWorkflowId)missing.push(lfT('要跑的 LOOP','LOOP to run','LOOP cần chạy'));
      else if(!wf)missing.push(lfT('引用的 LOOP 不存在','Referenced LOOP does not exist','LOOP tham chiếu không tồn tại'));
      if(n.sopWorkflowId===state.workflow.id)missing.push(lfT('不能引用自己','Cannot reference itself','Không thể tự tham chiếu'));
      const refName=wf?sopSeedWorkflowDisplayName(wf):'';
      items.push({level:missing.length?'error':'ok',title,detail:missing.length
        ?lfT(`尚未配置：${missing.join('、')}`,`Not configured: ${missing.join(', ')}`,`Chưa cấu hình: ${missing.join(', ')}`)
        :lfT(`引用「${refName}」，产物交给下一步`,`References “${refName}”; artifacts pass to the next step`,`Tham chiếu “${refName}”; sản phẩm được chuyển sang bước sau`)});
    }
    if(n.rejectTo&&!nodes.some(x=>x.id===n.rejectTo))items.push({level:'error',title,detail:lfT('失败打回目标不存在','Failure return target does not exist','Không tồn tại bước nhận trả về khi thất bại')});
    else if(n.rejectTo&&!flowRejectTargetOK(n.id,n.rejectTo)){
      const target=nodes.find(x=>x.id===n.rejectTo),targetName=target?flowMessageNodeName(target,state.workflow):n.rejectTo;
      items.push({level:'error',title,detail:n.rejectTo===n.id
        ?lfT('不能打回到自己','Cannot send back to itself','Không thể trả về chính bước này')
        :lfT(`失败只能打回到上游节点，「${targetName}」不在它的上游`,`Failures can only return upstream; “${targetName}” is not upstream`,`Chỉ được trả về bước phía trước khi thất bại; “${targetName}” không ở phía trước`)});
    }
  });
  nodes.forEach(n=>{if((incoming.get(n.id)||0)>1&&(!n.joinRule||n.joinRule==='all_success')&&flowHasConditionalAncestor(n.id,edges))items.push({level:'warn',title:flowMessageNodeName(n,state.workflow),detail:lfT('此节点汇合条件分支；全部上游成功规则会在上游跳过时跳过本节点。','This step joins conditional branches; the all-success rule skips it if an upstream branch is skipped.','Bước này hợp nhất các nhánh có điều kiện; quy tắc tất cả thành công sẽ bỏ qua bước nếu một nhánh trước đó bị bỏ qua.')})});
  return items;
}
function setFlowView(mode){
  $$('.canvas-view-toggle button').forEach(b=>b.classList.toggle('active',b.dataset.flowView===mode));
  const checking=mode==='check',panel=$('#flowCheckPanel');
  $('#canvas').hidden=checking;
  panel.hidden=!checking;
  $('#flowStageWrap')?.classList.toggle('check-mode',checking);
  if(!checking){
    flowViewport.afterRender();
    if(flowNeedsFitId&&flowNeedsFitId===state.workflow?.id){flowNeedsFitId=null;flowViewport.fit({smooth:false})}
    else flowNeedsFitId=null;
    if($('#flowStageWrap')?.classList.contains('ai-open'))flowViewport.fitAfterDrawerChange();
    return;
  }
  panel.innerHTML=`<div class="page-heading flow-check-heading"><div><h1>${lfT('配置检查','Configuration check')}</h1><p>${lfT('分别核对当前责任人的运行条件和画布节点的连接。','Review execution requirements for the current user and how the canvas steps connect.')}</p></div></div><section class="flow-check-run" aria-live="polite" data-workflow-readiness></section><h2 class="flow-check-label">${lfT('画布结构','Canvas structure')}</h2><div class="flow-check-grid">${flowDiagnostics().map(x=>`<div class="flow-check-item ${x.level}"><b data-i18n-skip>${escapeHTML(x.title)}</b>${x.detail?`<p data-i18n-skip>${escapeHTML(x.detail)}</p>`:''}${x.connections?flowGateConnectionList(x.connections):''}${x.nodeId?`<button type="button" class="button ghost small" data-check-node="${escapeHTML(x.nodeId)}">${lfT('在画布中定位','Locate on canvas')}</button>`:''}</div>`).join('')}</div>`;
  panel.querySelectorAll('[data-check-node]').forEach(button=>button.onclick=()=>{
    const id=button.dataset.checkNode;
    openNodeDrawer(id);
    setFlowView('canvas');
    requestAnimationFrame(()=>flowViewport.focusNode(id,{smooth:true}));
  });
  const wf=state.workflow;
  if(wf){
    renderWorkflowStartPreflight(panel.querySelector('[data-workflow-readiness]'),wf,{
      draft:!flowReadOnly(wf)&&(state.workflowDirty||!wf.revision)
    });
  }
}
function setThemePreference(preference){if(!['light','dark','system'].includes(preference))return;try{localStorage.setItem(THEME_KEY,preference)}catch{}applyTheme(preference)}
// The profile card is visibility:hidden while closed, so callers re-run this with snap when it opens.
function renderThemeSegment({snap=false}={}){const preference=typeof activeThemePreference==='string'?activeThemePreference:readThemePreference();document.querySelectorAll('.upp-theme-seg').forEach(seg=>{seg.querySelectorAll('[data-theme-pref]').forEach(button=>{const on=button.dataset.themePref===preference;button.classList.toggle('active',on);if(button.getAttribute('aria-checked')!==String(on))button.setAttribute('aria-checked',String(on));button.tabIndex=on?0:-1});const tabs=window.AgentFlowSlidingTabs;if(!tabs)return;const indicator=seg.querySelector(':scope > [data-sliding-indicator]');if(snap&&indicator)indicator.style.transition='none';tabs.mount(seg,{activeSelector:'.active',auto:true,compact:true,cacheKey:'upp-theme-seg'}).refresh();if(snap&&indicator){indicator.getBoundingClientRect();requestAnimationFrame(()=>{indicator.style.transition=''})}})}
function renderThemeToggle(){renderThemeSegment();const light=document.documentElement.dataset.theme==='light',button=$('#themeToggle');if(!button)return;window.AgentFlowHarnessIcons?.render(button.querySelector('span'),light?'moon':'sun');button.querySelector('b').textContent=light?'深色':'亮色';button.title=light?'切换到深色主题':'切换到亮色主题'}
function toggleTheme(){const theme=document.documentElement.dataset.theme==='light'?'dark':'light';try{localStorage.setItem(THEME_KEY,theme)}catch{}applyTheme(theme)}
function statusText(s){return ({pending:'待执行',running:'运行中',succeeded:'已完成',skipped:'已跳过',failed:'失败',waiting_approval:'待确认',cancelled:'已取消'}[s]||'')}
function canvasPoint(e){return flowViewport.toWorld(e.clientX,e.clientY)}
function flowReaches(from,to){
  const seen=new Set([from]),queue=[from];
  while(queue.length){const cur=queue.shift();if(cur===to)return true;for(const e of state.workflow.edges)if(e.source===cur&&!seen.has(e.target)){seen.add(e.target);queue.push(e.target)}}
  return false;
}
// Rework goes back along the success path: a node may only reject to a strict
// ancestor. The server enforces the same rule when the LOOP is saved.
function flowRejectTargetOK(nodeId,targetId){return !!targetId&&targetId!==nodeId&&flowReaches(targetId,nodeId)}
function flowRejectTargets(n){return (state.workflow?.nodes||[]).filter(x=>flowRejectTargetOK(n.id,x.id))}
function flowConnectCheck(src,tgt,outlet){
  if(!tgt||tgt.id===src.id)return {ok:false,why:outlet==='reject'?'不能打回到自己':'不能连到自己'};
  if(outlet==='reject')return isPreviewBuildNode(src.id)?{ok:false,why:'预览构建节点没有失败出口'}:flowRejectTargetOK(src.id,tgt.id)?{ok:true}:{ok:false,why:'失败只能打回到上游节点'};
  if(state.workflow.edges.some(e=>e.source===src.id&&e.target===tgt.id))return {ok:false,why:'依赖已经存在'};
  if(flowReaches(tgt.id,src.id))return {ok:false,why:'会形成循环依赖；返工请用「失败打回」'};
  return {ok:true};
}
function startFlowConnect(e,src,outlet){
  e.stopPropagation();e.preventDefault();closeNodeMenu();
  if(flowReadOnly()){toast(flowReadOnlyReason());return}
  const port=e.currentTarget,sx=e.clientX,sy=e.clientY;
  port.setPointerCapture(e.pointerId);
  state.connectFrom=src.id;state.connectOutlet=outlet;state.connectCursor=canvasPoint(e);
  port.closest('.flow-node')?.classList.add('connecting');
  let moved=false,hover=null;
  const clearMarks=()=>$$('#nodes .drop-ok,#nodes .drop-bad').forEach(x=>x.classList.remove('drop-ok','drop-bad'));
  const move=ev=>{
    if(Math.hypot(ev.clientX-sx,ev.clientY-sy)>4)moved=true;
    state.connectCursor=canvasPoint(ev);
    const hit=document.elementFromPoint(ev.clientX,ev.clientY)?.closest('#nodes .flow-node');
    clearMarks();hover=null;
    if(hit&&hit.dataset.id!==src.id){
      hover=state.workflow.nodes.find(x=>x.id===hit.dataset.id)||null;
      if(hover){hit.classList.add(flowConnectCheck(src,hover,outlet).ok?'drop-ok':'drop-bad');state.connectCursor=flowPortPoint(hover,'in')}
    }
    scheduleFlowEdges();
  };
  const up=()=>{
    port.removeEventListener('pointermove',move);port.removeEventListener('pointerup',up);port.removeEventListener('pointercancel',up);
    clearMarks();
    if(!moved){state.connectCursor=null;renderEdges();flowToast(outlet==='reject'?'点一下失败时要打回的步骤，Esc 取消':'点一下下一步，Esc 取消');return}
    if(hover)completeFlowConnect(hover);else cancelFlowConnect();
  };
  port.addEventListener('pointermove',move);port.addEventListener('pointerup',up);port.addEventListener('pointercancel',up);
}
function completeFlowConnect(target){
  const src=state.workflow?.nodes.find(x=>x.id===state.connectFrom),outlet=state.connectOutlet||'success';
  state.connectFrom=null;state.connectCursor=null;state.connectOutlet=null;
  if(!src){renderCanvas();return false}
  const check=flowConnectCheck(src,target,outlet);
  if(!check.ok){toast(check.why);renderCanvas();return false}
  if(outlet!=='reject')return connect(src.id,target.id);
  const prev=state.workflow.nodes.find(x=>x.id===src.rejectTo);
  if(!setRejectTo(src.id,target.id)){renderCanvas();return false}
  const from=sopSeedNodeDisplayName(src,state.workflow),to=sopSeedNodeDisplayName(target,state.workflow);
  const old=sopSeedNodeDisplayName(prev,state.workflow);
  const message=prev&&prev.id!==target.id
    ?window.lfT(`「${from}」的打回目标已从「${old}」改为「${to}」`,`Changed the rework target of “${from}” from “${old}” to “${to}”`,`Đã đổi bước làm lại của “${from}” từ “${old}” sang “${to}”`)
    :window.lfT(`「${from}」失败时打回到「${to}」`,`Send “${from}” back to “${to}” on failure`,`Trả “${from}” về “${to}” khi thất bại`);
  flowToast(message,{undo:true,localized:true});
  return true;
}
function cancelFlowConnect(){
  if(!state.connectFrom&&!state.connectCursor)return false;
  state.connectFrom=null;state.connectCursor=null;state.connectOutlet=null;
  renderCanvas();return true;
}
function connect(source,target){
  if(source===target)return false;
  if(state.workflow.edges.some(e=>e.source===source&&e.target===target)){toast('依赖已经存在');renderCanvas();return false}
  if(flowReaches(target,source)){toast('不能形成循环依赖；返工请使用「失败打回」');renderCanvas();return false}
  flowHistory.record();
  state.workflow.edges.push({id:uid('edge'),source,target,when:'success'});
  dirty();renderCanvas();renderProperties();
  const a=state.workflow.nodes.find(n=>n.id===source),b=state.workflow.nodes.find(n=>n.id===target);
  const from=sopSeedNodeDisplayName(a,state.workflow)||source,to=sopSeedNodeDisplayName(b,state.workflow)||target;
  flowToast(window.lfT(`已连接「${from}」→「${to}」`,`Connected “${from}” → “${to}”`,`Đã kết nối “${from}” → “${to}”`),{undo:true,localized:true});
  return true;
}
// Sets the single reject route of a node; an empty target clears it.
function setRejectTo(nodeId,targetId){
  const wf=state.workflow,n=wf?.nodes.find(x=>x.id===nodeId);
  if(!n)return false;
  targetId=targetId||'';
  if(targetId&&isPreviewBuildNode(nodeId)){toast('预览构建节点没有失败出口');return false}
  if(targetId===nodeId){toast('不能打回到自己');return false}
  if(targetId&&!wf.nodes.some(x=>x.id===targetId))return false;
  if(targetId&&!flowRejectTargetOK(nodeId,targetId)){toast(lfT('失败只能打回到上游节点','Failures can only be routed back to an upstream node.','Chỉ có thể chuyển lỗi về bước phía trước.'));return false}
  const onFailure=targetId?'reject':'fail';
  if((n.rejectTo||'')===targetId&&n.onFailure===onFailure)return true;
  flowHistory.record();
  n.rejectTo=targetId;n.onFailure=onFailure;
  dirty();renderCanvas();renderProperties();
  return true;
}
// Node size and outlet offsets, measured once per renderCanvas so dragging
// and panning never force a layout per pointermove.
function flowNodeMetrics(id){
  const cache=flowNodeMetrics.cache||(flowNodeMetrics.cache=new Map());
  let m=cache.get(id);if(m)return m;
  const el=flowNodeEl(id);if(!el||!el.offsetWidth)return null;
  const row=sel=>{const r=el.querySelector(sel);return r?r.offsetTop+r.offsetHeight/2:el.offsetHeight/2};
  m={w:el.offsetWidth,h:el.offsetHeight,ok:row('.fd-out.ok'),rj:row('.fd-out.rj')};
  cache.set(id,m);return m;
}
function nodeBox(n){
  const m=flowNodeMetrics(n.id),w=m?.w||244,h=m?.h||132;
  return {x:n.position.x,y:n.position.y,w,h,cx:n.position.x+w/2,cy:n.position.y+h/2,right:n.position.x+w,left:n.position.x,top:n.position.y,bottom:n.position.y+h};
}
function flowPortPoint(n,kind){
  const m=flowNodeMetrics(n.id),p=n.position;
  if(!m||kind==='in')return {x:p.x,y:p.y+27};
  return {x:p.x+m.w,y:p.y+(kind==='reject'?m.rj:m.ok)};
}
function scheduleFlowEdges(){
  if(scheduleFlowEdges.raf)return;
  scheduleFlowEdges.raf=requestAnimationFrame(()=>{scheduleFlowEdges.raf=0;renderEdges()});
}
function flowCurve(a,b){const dx=Math.max(50,Math.abs(b.x-a.x)*.45);return `M ${a.x} ${a.y} C ${a.x+dx} ${a.y}, ${b.x-dx} ${b.y}, ${b.x} ${b.y}`}
// Reject routes usually point back upstream; loop them under both nodes.
function flowRejectPath(src,tgt){
  const a=flowPortPoint(src,'reject'),b=flowPortPoint(tgt,'in');
  if(b.x>a.x+60)return {d:flowCurve(a,b),mx:(a.x+b.x)/2,my:(a.y+b.y)/2};
  const y=Math.max(nodeBox(src).bottom,nodeBox(tgt).bottom)+46;
  return {d:`M ${a.x} ${a.y} C ${a.x+44} ${a.y}, ${a.x+44} ${y}, ${a.x} ${y} L ${b.x} ${y} C ${b.x-44} ${y}, ${b.x-44} ${b.y}, ${b.x} ${b.y}`,mx:(a.x+b.x)/2,my:y};
}
async function deleteEdgeById(id,source,index){
  const outgoing=state.workflow?.edges.filter(x=>x.source===source)||[];
  const edge=outgoing[Number(index)]||outgoing.find(x=>x.id===id);
  if(!edge)return;
  if(flowReadOnly())return toast(flowReadOnlyReason());
  flowHistory.record();
  state.workflow.edges=state.workflow.edges.filter(x=>x!==edge);
  clearInvalidDefaultTargets(state.workflow);
  dirty();renderCanvas();renderProperties();flowToast('已删除连线',{undo:true});
}
async function deleteRejectEdgeByNodeId(nodeId){
  const node=state.workflow?.nodes.find(n=>n.id===nodeId);
  if(!node||!node.rejectTo)return;
  if(flowReadOnly())return toast(flowReadOnlyReason());
  if(setRejectTo(nodeId,''))flowToast('已取消失败打回',{undo:true});
}
function renderEdges(){
  const svg=$('#edges');if(!svg)return;
  const wf=state.workflow,del=(x,y)=>`<g class="fd-e-del" transform="translate(${x} ${y})"><circle r="9"/><path d="M -3 -3 L 3 3 M 3 -3 L -3 3"/></g>`;
  let html='<defs><marker id="fdArrow" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path class="fd-arrow" d="M1 1.5 8.5 5 1 8.5"/></marker><marker id="fdArrowHover" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path class="fd-arrow hover" d="M1 1.5 8.5 5 1 8.5"/></marker><marker id="fdArrowReject" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path class="fd-arrow rj" d="M1 1.5 8.5 5 1 8.5"/></marker></defs>';
  if(wf){
    const byId=new Map(wf.nodes.map(n=>[n.id,n]));
    wf.edges.forEach((e,edgeIndex)=>{
      const a=byId.get(e.source),b=byId.get(e.target);if(!a||!b)return;
      const p=flowPortPoint(a,'success'),q=flowPortPoint(b,'in'),d=flowCurve(p,q);
      const from=flowMessageNodeName(a,wf),to=flowMessageNodeName(b,wf);
      const tip=window.lfT(`${from} → ${to} · 点击删除`,`${from} → ${to} · Click to delete`,`${from} → ${to} · Nhấp để xóa`);
      const label=a.defaultTarget===e.target?'默认':e.condition?.type==='route'?`route: ${(e.condition.values||[]).join(', ')}`:e.condition?.type==='artifact'?`${e.condition.artifact}${e.condition.pointer||''} = ${JSON.stringify(e.condition.equals)}`:'';
      const mx=(p.x+q.x)/2,my=(p.y+q.y)/2;
      html+=`<g class="fd-e" data-edge="${escapeHTML(e.id)}" data-edge-index="${wf.edges.slice(0,edgeIndex).filter(x=>x.source===e.source).length}" data-edge-source="${escapeHTML(e.source)}"><path class="fd-e-hit" d="${d}"/><path class="edge fd-e-path" d="${d}"/>${label?`<g class="fd-e-label" transform="translate(${mx} ${my})"><rect x="-65" y="-10" width="130" height="20" rx="10"/><text text-anchor="middle" y="3.5">${escapeHTML(label.length>24?label.slice(0,24)+'…':label)}</text></g>`:''}${del(mx+75,my)}<title data-i18n-skip>${escapeHTML(tip)}</title></g>`;
    });
    wf.nodes.forEach(n=>{
      const t=n.rejectTo&&byId.get(n.rejectTo);if(!t)return;
      const {d,mx,my}=flowRejectPath(n,t);
      const label=window.lfT('失败打回','Send back on failure','Trả về khi thất bại'),half=window.lfLang?.()==='zh'?30:66;
      const from=flowMessageNodeName(n,wf),to=flowMessageNodeName(t,wf);
      const tip=window.lfT(`${from} 失败打回到 ${to} · 点击取消`,`${from} sends back on failure to ${to} · Click to cancel`,`${from} trả về khi thất bại tới ${to} · Nhấp để hủy`);
      html+=`<g class="fd-e rj" data-reject-from="${escapeHTML(n.id)}"><path class="fd-e-hit" d="${d}"/><path class="edge fd-e-path reject-edge" d="${d}"/><g class="fd-e-label" transform="translate(${mx} ${my})"><rect x="${-half}" y="-10" width="${half*2}" height="20" rx="10"/><text text-anchor="middle" y="3.5">${escapeHTML(label)}</text></g>${del(mx+half+12,my)}<title data-i18n-skip>${escapeHTML(tip)}</title></g>`;
    });
    const src=state.connectFrom&&byId.get(state.connectFrom);
    if(src&&state.connectCursor){
      const reject=state.connectOutlet==='reject';
      html+=`<path class="fd-e-temp${reject?' rj':''}" d="${flowCurve(flowPortPoint(src,reject?'reject':'success'),state.connectCursor)}"/>`;
    }
  }
  svg.innerHTML=html;
  if(svg.dataset.bound)return;
  svg.dataset.bound='1';
  const edgeAt=e=>state.workflow&&!flowReadOnly()?e.target.closest?.('.fd-e'):null;
  svg.addEventListener('pointerdown',e=>{if(edgeAt(e))e.stopPropagation()});
  svg.addEventListener('click',e=>{
    const g=edgeAt(e);if(!g)return;
    e.stopPropagation();
    if(state.connectFrom)return;
    if(g.dataset.edgeSource){if(e.target.closest('.fd-e-del'))deleteEdgeById(g.dataset.edge,g.dataset.edgeSource,g.dataset.edgeIndex);else openNodeDrawer(g.dataset.edgeSource)}else deleteRejectEdgeByNodeId(g.dataset.rejectFrom);
  });
}

function openNodeMenu(id,anchor){
  closeNodeMenu();
  const wrap=$('#flowStageWrap');if(!wrap||flowReadOnly())return;
  const menu=document.createElement('div'),ic=name=>flowPalette.icon(name,15);
  menu.className='fd-menu';menu.id='flowNodeMenu';menu.setAttribute('role','menu');menu.dataset.node=id;
  menu.innerHTML=`<button type="button" role="menuitem" data-a="edit">${ic('pencil')}编辑属性</button><button type="button" role="menuitem" data-a="rename">${ic('type')}重命名<kbd>F2</kbd></button><button type="button" role="menuitem" data-a="dup" ${isPreviewBuildNode(id)?'disabled':''}>${ic('copy')}复制<kbd>⌘D</kbd></button><hr><button type="button" role="menuitem" data-a="del" class="danger">${ic('trash')}删除<kbd>Del</kbd></button>`;
  const r=anchor.getBoundingClientRect(),wr=wrap.getBoundingClientRect();
  menu.style.left=Math.max(8,r.right-wr.left-180)+'px';menu.style.top=(r.bottom-wr.top+6)+'px';
  wrap.appendChild(menu);
  menu.addEventListener('pointerdown',e=>e.stopPropagation());
  menu.addEventListener('click',e=>{
    const b=e.target.closest('button[data-a]');if(!b||b.disabled)return;
    closeNodeMenu();
    ({edit:()=>openNodeDrawer(id),rename:()=>startNodeRename(id),dup:()=>duplicateNode(id),del:()=>removeNode(id)})[b.dataset.a]();
  });
}
function closeNodeMenu(){const menu=$('#flowNodeMenu');if(!menu)return false;menu.remove();return true}
function flowToast(message,opts={}){
  const box=$('#flowToast');
  if(!box||!$('#flowView')?.classList.contains('active')){toast(message,'info',2600,!!opts.localized);return}
  const msg=$('#flowToastMsg');
  if(opts.localized)msg.setAttribute('data-i18n-skip','');else msg.removeAttribute('data-i18n-skip');
  msg.textContent=message;
  const withUndo=!!opts.undo&&flowHistory.canUndo(),at=flowHistory.current();
  box.classList.toggle('noact',!withUndo);
  $('#flowToastAction').onclick=()=>{box.classList.remove('on');if(flowHistory.current()!==at)return flowToast('之后又有修改，请用工具条或 ⌘Z 撤销');if(flowHistory.undo())flowToast('已撤销')};
  box.classList.add('on');
  clearTimeout(flowToast.timer);flowToast.timer=setTimeout(()=>box.classList.remove('on'),withUndo?4200:2400);
}
function openNodeDrawer(id){
  if(!state.workflow?.nodes.some(n=>n.id===id))return;
  if($('#aiOrchestrator')?.hidden===false)setAIOrchestratorOpen(false);
  if(state.selectedNode!==id)state.flowWantReject=null;
  state.selectedNode=id;renderCanvas();renderProperties();
}
function closeNodeDrawer(){
  if(!state.selectedNode)return false;
  state.selectedNode=null;state.flowWantReject=null;renderCanvas();renderProperties();
  return true;
}
// Keeps the stage wrapper's drawer flag in sync with the inspector and the AI panel.
function syncFlowDrawerLayout(){
  const wrap=$('#flowStageWrap');if(!wrap)return;
  const ai=!$('#aiOrchestrator')?.hidden,props=$('#properties')?.classList.contains('open');
  const had=wrap.classList.contains('has-drawer'),has=!!(ai||props);
  wrap.classList.toggle('has-drawer',has);wrap.classList.toggle('ai-open',ai);
  if(had!==has){flowViewport.layoutTight();flowViewport.renderMinimap()}
}
function setFlowDrawer(open,nodeId){
  const host=$('#properties');if(!host)return;
  const was=host.classList.contains('open');
  host.classList.toggle('open',open);
  syncFlowDrawerLayout();
  if(open&&(!was||host.dataset.node!==nodeId))setTimeout(()=>flowViewport.reveal(nodeId),260);
  host.dataset.node=open?nodeId:'';
}
function bindFlowDesigner(){
  if(bindFlowDesigner.done)return;bindFlowDesigner.done=true;
  flowViewport.bind({onBlankClick:()=>{closeNodeMenu();if(!cancelFlowConnect())closeNodeDrawer()}});
  flowPalette.bind();
  $('#canvasUndo')?.addEventListener('click',()=>{if(flowHistory.undo())flowToast('已撤销')});
  $('#canvasRedo')?.addEventListener('click',()=>{if(flowHistory.redo())flowToast('已重做')});
  $('#canvasArrange')?.addEventListener('click',arrange);
  document.addEventListener('pointerdown',e=>{if(!e.target.closest('#flowNodeMenu,[data-node-menu]'))closeNodeMenu()});
  document.addEventListener('keydown',e=>{
    if(!$('#flowView')?.classList.contains('active')||e.defaultPrevented)return;
    const mod=e.metaKey||e.ctrlKey,key=(e.key||'').toLowerCase(),blocked=!!$('.modal.open, dialog:modal')||$('#commandPalette')?.hidden===false;
    if(mod&&key==='s'){e.preventDefault();if(!blocked&&!$('#saveWorkflow')?.disabled)saveWorkflow().catch(()=>{});return}
    if(blocked||e.target.closest?.('input,textarea,select,[contenteditable="true"],[contenteditable=""]'))return;
    if(mod&&key==='z'){e.preventDefault();if(e.shiftKey?flowHistory.redo():flowHistory.undo())flowToast(e.shiftKey?'已重做':'已撤销');return}
    if(mod&&key==='y'){e.preventDefault();if(flowHistory.redo())flowToast('已重做');return}
    if(mod&&(key==='='||key==='+')){e.preventDefault();flowViewport.zoomBy(1.2);return}
    if(mod&&key==='-'){e.preventDefault();flowViewport.zoomBy(1/1.2);return}
    const id=state.selectedNode;
    if(!id||flowReadOnly())return;
    if(mod&&key==='d'){e.preventDefault();duplicateNode(id)}
    else if(!mod&&(e.key==='Delete'||(e.key==='Backspace'&&!e.target.closest?.('#properties,#aiOrchestrator,#flowSwitchPop,#flowSettingsPanel')))){e.preventDefault();removeNode(id)}
    else if(e.key==='F2'){e.preventDefault();startNodeRename(id)}
  });
}
// Escape order inside the designer: switcher > connecting > node menu > drawer.
function flowDesignerEscape(e){
  if(flowPalette.closeSwitcher())return true;
  if(cancelFlowConnect())return true;
  if(closeNodeMenu())return true;
  if(!$('#flowView')?.classList.contains('active'))return false;
  if(e?.target?.closest?.('#properties input,#properties textarea,#properties select')){e.target.blur();return true}
  return false;
}
function ensureNodeDefaults(n){
  n.onFailure=n.onFailure||(n.rejectTo?'reject':'fail');
  n.retryStrategy=n.retryStrategy||'targeted_fix';
  n.carryOver=n.carryOver||['failed_checks','last_error','upstream_artifacts'];
}
function artifactRowsHTML(n){
  return (n.artifactOutputs||[]).map((a,i)=>`<article class="artifact-card" data-artifact-row="${i}">
      <header><input data-ak="name" value="${escapeHTML(a.name||'')}" placeholder="产物名称，如 checkers-report"><button type="button" data-remove-artifact="${i}" title="删除产物" aria-label="删除产物">${flowPalette.icon('x',12)}</button></header>
      <label>写入路径</label>
      <input data-ak="path" value="${escapeHTML(a.path||'')}" placeholder="相对路径，如 checkers-report.md">
      <footer><select data-ak="mediaType"><option value="application/json" ${a.mediaType==='application/json'?'selected':''}>JSON</option><option value="text/markdown" ${a.mediaType!=='application/json'?'selected':''}>Markdown</option></select>
        <label class="toggle-mini"><input type="checkbox" data-ak="required" ${a.required?'checked':''}> 必需</label></footer>
    </article>`).join('')||'<p class="empty-inline">还没有产物。点下面添加一项即可。</p>';
}
function bindArtifactRows(host,n){
  const box=host.querySelector('#artifactContractRows');if(!box)return;
  box.querySelectorAll('[data-artifact-row]').forEach(row=>row.querySelectorAll('[data-ak]').forEach(el=>el.oninput=()=>{const value=el.dataset.ak==='required'?el.checked:el.value;n.artifactOutputs[Number(row.dataset.artifactRow)][el.dataset.ak]=value;dirty()}));
  box.querySelectorAll('[data-remove-artifact]').forEach(el=>el.onclick=()=>{
    n.artifactOutputs.splice(Number(el.dataset.removeArtifact),1);
    box.innerHTML=artifactRowsHTML(n);bindArtifactRows(host,n);dirty();
  });
}
function listEditorHTML(items, placeholder){
  const rows=(items&&items.length?items:['']).map((v,i)=>`<div class="list-edit-row" data-i="${i}"><textarea rows="2" placeholder="${escapeHTML(placeholder)}">${escapeHTML(v||'')}</textarea><button type="button" data-list-del="${i}" title="删除">×</button></div>`).join('');
  return `<div class="list-edit">${rows}</div>`;
}
function bindListEditor(host, selector, getItems, setItems, placeholder){
  const root=host.querySelector(selector);if(!root)return;
  const box=root.querySelector('.list-edit');if(!box)return;
  const read=()=>[...box.querySelectorAll('textarea')].map(el=>el.value);
  const persist=()=>{setItems(read().map(v=>v.trim()).filter(Boolean));dirty()};
  const remount=items=>{root.querySelector('.list-edit').outerHTML=listEditorHTML(items,placeholder);bindListEditor(host,selector,getItems,setItems,placeholder)};
  box.querySelectorAll('textarea').forEach(el=>el.oninput=persist);
  box.querySelectorAll('[data-list-del]').forEach(btn=>btn.onclick=()=>{const next=read();next.splice(Number(btn.dataset.listDel),1);setItems(next.map(v=>v.trim()).filter(Boolean));dirty();remount(next.length?next:[''])});
  const add=root.querySelector('[data-list-add]');
  if(add)add.onclick=()=>remount(read().concat(['']));
}
function ensureAgentDraft(a){
  if(!state.agentDraft||state.agentDraft.id!==a.id)state.agentDraft=JSON.parse(JSON.stringify(a||{}));
  state.agentDraft.prompt=state.agentDraft.prompt||'';
  state.agentDraft.artifactOutputs=state.agentDraft.artifactOutputs||[];
  state.agentDraft.verification=(state.agentDraft.verification||[]).filter(x=>x.mode!=='manual'&&x.mode!=='submit');
  state.agentDraft.loop=state.agentDraft.loop||{enabled:false,maxIterations:3,onExhausted:'fail'};
  state.agentDraft.interventions=state.agentDraft.interventions||[];
  state.agentDraft.hooks=state.agentDraft.hooks||[];
  return state.agentDraft;
}
function agentListEditorHTML(items,placeholder){
  const rows=(items&&items.length?items:['']).map((v,i)=>`<div class="as-list-row" data-i="${i}"><span class="as-list-idx">${i+1}</span><textarea rows="2" placeholder="${escapeHTML(placeholder)}">${escapeHTML(v||'')}</textarea><button type="button" data-list-del="${i}" title="删除">×</button></div>`).join('');
  return `<div class="as-list">${rows}</div>`;
}
function bindAgentListEditor(host, selector, getItems, setItems, placeholder, onChange){
  const root=host.querySelector(selector);if(!root)return;
  const box=root.querySelector('.as-list');if(!box)return;
  const read=()=>[...box.querySelectorAll('textarea')].map(el=>el.value);
  const persist=()=>{setItems(read().map(v=>v.trim()).filter(Boolean));onChange?.();dirty()};
  const remount=items=>{root.querySelector('.as-list').outerHTML=agentListEditorHTML(items,placeholder);bindAgentListEditor(host,selector,getItems,setItems,placeholder,onChange)};
  box.querySelectorAll('textarea').forEach(el=>el.oninput=persist);
  box.querySelectorAll('[data-list-del]').forEach(btn=>btn.onclick=()=>{const next=read();next.splice(Number(btn.dataset.listDel),1);setItems(next.map(v=>v.trim()).filter(Boolean));dirty();remount(next.length?next:['']);onChange?.()});
  const add=root.querySelector('[data-list-add]');
  if(add)add.onclick=()=>remount(read().concat(['']));
}
function renderAgentPresets(){
  const host=$('#agentPresetHost');if(!host)return;
  const isNew=state.agentModalMode==='create';
  if(!isNew){host.innerHTML='';host.dataset.ready='1';return}
  if(host.dataset.ready)return;
  host.dataset.ready='1';
  const current=state.agentCreatePreset||'blank';
  const card=(id,icon,name,desc)=>`<button type="button" class="as-preset ${id===current?'active':''}" data-agent-preset="${id}" aria-pressed="${id===current?'true':'false'}"><span class="as-preset-icon">${icon}</span><b>${name}</b><small>${desc}</small></button>`;
  const presetIcon=p=>window.lfLang?.()==='vi'?({'developer':'DEV','reviewer':'REV','tester':'QA','coordinator':'PR'})[p.id]||'—':({'developer':'码','reviewer':'审','tester':'测','coordinator':'交'})[p.id]||'角';
  host.innerHTML=`<div class="as-presets agent-start-grid">${card('blank',window.lfLang?.()==='vi'?'+':'空','空白','只填名称和模型，其余创建后再补')}${agentPresets.map(p=>card(p.id,presetIcon(p),p.name,p.desc)).join('')}</div>`;
  host.querySelectorAll('[data-agent-preset]').forEach(button=>button.onclick=()=>applyAgentPreset(button.dataset.agentPreset));
}
function insertAgentPlaceholder(host, token){
  const el=host.querySelector('[data-tp="prompt"]');
  if(!el)return;
  // Assigning el.value moves the caret to the end and scrolls the textarea to
  // the bottom; setRangeText edits in place, and the scroll offset is kept.
  const top=el.scrollTop;
  const start=el.selectionStart??el.value.length, end=el.selectionEnd??start;
  el.focus({preventScroll:true});
  el.setRangeText(token,start,end,'end');
  el.scrollTop=top;
  el.dispatchEvent(new Event('input',{bubbles:true}));
}
// Placeholders the engine replaces when it renders a node's task brief
// (internal/engine/prompt.go applyPromptPlaceholders, node_execute.go).
const AGENT_PROMPT_PLACEHOLDERS=[
  {t:'{{input}}',l:'任务输入',en:'Task input',vi:'Đầu vào tác vụ',d:'本次运行的输入；不写时自动附在末尾',de:'Input for this run; appended at the end if omitted',dv:'Đầu vào của lượt chạy này; nếu bỏ trống sẽ tự thêm vào cuối'},
  {t:'{{artifacts}}',l:'上游产物',en:'Upstream artifacts',vi:'Sản phẩm upstream',d:'上游节点交付的产物清单；不写时自动附在末尾',de:'Artifacts delivered by upstream nodes; appended at the end if omitted',dv:'Danh sách sản phẩm từ các node upstream; nếu bỏ trống sẽ tự thêm vào cuối'},
  {t:'{{upstream}}',l:'上游结论',en:'Upstream output',vi:'Kết quả upstream',d:'直接上游节点的输出；不写时自动附在末尾',de:'Output from directly upstream nodes; appended at the end if omitted',dv:'Kết quả từ các node upstream trực tiếp; nếu bỏ trống sẽ tự thêm vào cuối'},
  {t:'{{feedback}}',l:'打回反馈',en:'Rejection feedback',vi:'Phản hồi trả lại',d:'本节点上一轮被打回或门禁失败的原因，首轮为空',de:'Why this node was rejected or failed a gate in the previous round; empty on the first round',dv:'Lý do node này bị trả lại hoặc không qua kiểm tra ở lượt trước; trống ở lượt đầu'},
  {t:'{{rejectTo}}',l:'打回节点',en:'Reject target',vi:'Node nhận trả lại',d:'失败时打回的节点，未配置时为「上游实现节点」',de:'Node to return to on failure; defaults to the upstream implementation node',dv:'Node nhận trả lại khi thất bại; mặc định là node triển khai upstream'},
  {t:'{{repository}}',l:'仓库',en:'Repository',vi:'Kho mã nguồn',d:'仓库名、工蜂项目、基线与本次工作分支',de:'Repository name, Gongfeng project, baseline and current working branch',dv:'Tên kho mã nguồn, dự án Gongfeng, baseline và nhánh làm việc hiện tại'},
  {t:'{{existingMR}}',l:'已有 MR',en:'Existing MR',vi:'MR hiện có',d:'本轮是否沿用已有分支与 MR 的说明',de:'Whether this run reuses an existing branch and merge request',dv:'Lượt chạy này có dùng lại nhánh và merge request hiện có hay không'},
  {t:'{{pipelineUrl}}',l:'流水线',en:'Pipeline',vi:'Pipeline',d:'仓库绑定的流水线地址',de:'URL of the pipeline linked to the repository',dv:'Địa chỉ pipeline liên kết với kho mã nguồn'},
];
// Present the original, unchanged platform prompt in Vietnamese only when
// both the seed role identity and the complete original prompt still match.
// A translated textarea does NOT update state.agentDraft until the user edits.
const AGENT_BASELINE_PROMPT_ZH="只做基线对齐：fetch 默认分支并 merge 到当前工作分支；解决冲突时保留双方有效实现，拿不准时记录取舍。创建本地合并提交。不要自行 push 或修改默认分支，不要执行与本次基线对齐无关的测试或编写修复报告。";
const AGENT_BASELINE_PROMPT_VI="Chỉ thực hiện đồng bộ baseline: fetch nhánh mặc định và merge vào nhánh làm việc hiện tại; khi xử lý xung đột, giữ lại các phần triển khai hợp lệ của cả hai phía, nếu không chắc chắn thì ghi rõ phương án đã chọn. Tạo commit merge cục bộ. Không tự push hoặc sửa nhánh mặc định; không chạy kiểm thử không liên quan đến lần đồng bộ baseline này hoặc viết báo cáo sửa lỗi.";
function agentPublicRolePromptDisplay(a,prompt){
  return agentVI()&&!a?.projectId&&a?.id==='baseline-align-resolver'&&
    a?.name==='基线对齐执行员'&&prompt===AGENT_BASELINE_PROMPT_ZH
    ?AGENT_BASELINE_PROMPT_VI:prompt;
}
function renderAgentTaskBook(a){
  const host=$('#agentTaskBookPanel');if(!host)return;
  const d=ensureAgentDraft(a);
  const displayPrompt=agentPublicRolePromptDisplay(a,d.prompt||'');
  const translatedSeedPrompt=displayPrompt!==(d.prompt||'');
  const localeText=(zh,en,vi)=>window.lfT?.(zh,en,vi)??(window.lfLang?.()==='vi'?vi:window.lfLang?.()==='en'?en:zh);
  host.innerHTML=`<div class="as-prompt-box">
      <div class="as-ph-bar" role="toolbar" aria-label="${localeText('插入运行时变量','Insert runtime variables','Chèn biến runtime')}"><span>${localeText('插入','Insert','Chèn')}</span>${AGENT_PROMPT_PLACEHOLDERS.map(x=>`<button type="button" data-insert-ph="${x.t}" data-tip="${escapeHTML(`${x.t} · ${localeText(x.d,x.de,x.dv)}`)}">${escapeHTML(localeText(x.l,x.en,x.vi))}</button>`).join('')}</div>
      <textarea data-tp="prompt" aria-label="角色 prompt" placeholder="${globalThis.window?.lfLang?.()==='vi'?'Nêu rõ vai trò, nhiệm vụ, thứ tự thực hiện và các hành động không được phép.&#10;&#10;Ví dụ: Bạn là chuyên gia phân tích nguyên nhân gốc của issue, chỉ phân tích và không chỉnh sửa. Đọc issue cùng mã nguồn liên quan, xác định nguyên nhân đến tệp và hàm cụ thể rồi ghi vào fix-plan.md. Tái hiện trước, thu hẹp phạm vi, sau đó đề xuất các bước sửa. Không sửa mã nghiệp vụ hoặc chạy kiểm thử.':'写清它是谁、做什么、按什么顺序、哪些事不能做。&#10;&#10;例如：你是 Issue 根因分析师，只分析不修改。读 Issue 和相关源码，把根因定位到具体文件和函数，写进 fix-plan.md。先复现，再缩小范围，最后给出修复步骤。不要改业务代码，也不要跑测试。'}">${escapeHTML(displayPrompt)}</textarea>
    </div>
    ${translatedSeedPrompt?'<p class="as-prompt-note" data-i18n-skip id="agentPromptSeedNote">Đang hiển thị bản tiếng Việt của prompt hệ thống. Nếu chưa chỉnh sửa, thao tác Lưu vẫn giữ nguyên prompt gốc.</p>':''}
    <p class="as-prompt-note" id="agentPromptNote"></p>`;
  const el=host.querySelector('[data-tp="prompt"]');
  el.oninput=()=>{d.prompt=el.value;const hint=host.querySelector('#agentPromptSeedNote');if(hint)hint.textContent='Prompt đã được chỉnh sửa; khi Lưu, nội dung mới sẽ thay thế prompt gốc.';renderAgentSummary();dirty()};
  host.querySelectorAll('[data-insert-ph]').forEach(btn=>{
    // Keep focus (and the caret) in the textarea while clicking a chip.
    btn.onmousedown=e=>e.preventDefault();
    btn.onclick=()=>insertAgentPlaceholder(host,btn.dataset.insertPh);
  });
  renderAgentSummary();
}
function renderAgentGovernance(a){
  const host=$('#agentGovPanel');if(!host)return;
  const d=ensureAgentDraft(a);
  const loop=d.loop||{};
  const after=(d.interventions||[]).some(x=>x.stage==='after_execution');
  const publish=(d.interventions||[]).some(x=>x.stage==='before_publish');
  host.innerHTML=`<div class="as-section-stack">
    <section class="as-section-block as-loop-card"><div class="as-section-head"><b>做不对应再试一次</b><small>同一沙箱里重跑，适合测试失败后只修失败项</small></div><label class="as-switch-row"><span><b>启用自动重试</b><small>门禁失败后进入下一轮，直到通过或达到次数上限</small></span><input name="loopEnabled" type="checkbox" ${loop.enabled?'checked':''} role="switch"></label><div class="as-grid as-grid-tight"><label class="as-field"><span>最多试几轮</span><input name="loopMaxIterations" type="number" min="1" max="12" value="${loop.maxIterations||3}"></label><label class="as-field"><span>试完仍失败</span><select name="loopOnExhausted" class="select"><option value="fail" ${loop.onExhausted!=='human'?'selected':''}>标记失败并停下</option><option value="human" ${loop.onExhausted==='human'?'selected':''}>交给人工处理</option></select></label><label class="as-field wide"><span>下一轮怎么提醒它</span><textarea name="loopFeedbackPrompt" rows="2" placeholder="${escapeHTML(lfT('读 {{feedback}}，只修失败项，不要重做已经通过的部分','Read {{feedback}}, fix only the failed items, and keep passing parts intact'))}">${escapeHTML(loop.feedbackPrompt||'')}</textarea></label></div></section>
    <section class="as-section-block"><div class="as-section-head"><b>要交的文件</b><small>写相对工作区的路径，例如 <code>fix-plan.md</code></small></div><div id="agentArtifactPanel"></div></section>
    <section class="as-section-block"><div class="as-section-head"><b>产物通过后的门禁命令</b><small>必需产物先校验；通过后才按顺序执行这些命令</small></div><div id="agentGatePanel"></div></section>
    <section class="as-section-block"><div class="as-section-head"><b>要不要人看一眼</b><small>打开后，运行会停在「待我确认」</small></div><div class="as-toggle-grid"><label class="as-switch-row"><span><b>做完后先复核</b><small>Agent 写完结论，人批准再往下走</small></span><input name="interventionAfter" type="checkbox" ${after?'checked':''} role="switch"></label><label class="as-switch-row"><span><b>交文件前先确认</b><small>磁盘产物落盘前停一下</small></span><input name="interventionPublish" type="checkbox" ${publish?'checked':''} role="switch"></label></div></section>
  </div>`;
  // Adding or removing an artifact or gate re-renders this panel from the
  // draft, so keep the loop and review switches in the draft as they change.
  const keep=()=>syncAgentGovernanceDraft(host,d);
  host.querySelectorAll('[name="loopEnabled"],[name="loopMaxIterations"],[name="loopOnExhausted"],[name="loopFeedbackPrompt"],[name="interventionAfter"],[name="interventionPublish"]').forEach(el=>{el.addEventListener('input',keep);el.addEventListener('change',keep)});
  renderAgentArtifactEditors(d);
  renderAgentGateEditors(d);
  host.querySelectorAll('input,select,textarea').forEach(el=>{
    const prevInput=el.oninput, prevChange=el.onchange;
    el.oninput=e=>{if(typeof prevInput==='function')prevInput.call(el,e);renderAgentSummary()};
    el.onchange=e=>{if(typeof prevChange==='function')prevChange.call(el,e);renderAgentSummary()};
  });
}
function syncAgentGovernanceDraft(host,d){
  const field=name=>host.querySelector(`[name="${name}"]`);
  const max=Number(field('loopMaxIterations')?.value);
  d.loop={...(d.loop||{}),enabled:!!field('loopEnabled')?.checked,maxIterations:max>0?max:(d.loop?.maxIterations||3),onExhausted:field('loopOnExhausted')?.value==='human'?'human':'fail',feedbackPrompt:field('loopFeedbackPrompt')?.value||''};
  const others=(d.interventions||[]).filter(x=>x.stage!=='after_execution'&&x.stage!=='before_publish');
  if(field('interventionAfter')?.checked)others.push({id:'human-review',name:'人工结果复核',stage:'after_execution',required:true});
  if(field('interventionPublish')?.checked)others.push({id:'publish-approval',name:'产物发布确认',stage:'before_publish',required:true});
  d.interventions=others;
}
function renderAgentArtifactEditors(d){
  const host=$('#agentArtifactPanel');if(!host)return;
  const arts=d.artifactOutputs||[];
  host.innerHTML=arts.length?arts.map((a,i)=>`<article class="as-artifact" data-artifact-row="${i}"><div class="as-artifact-head"><span class="as-file-icon">📄</span><input data-ak="name" value="${escapeHTML(a.name||'')}" placeholder="给文件起个名字，例如 根因报告"><button type="button" data-remove-artifact="${i}" title="删除">×</button></div><label>写到哪个文件</label><input data-ak="path" type="text" value="${escapeHTML(a.path||'')}" placeholder="fix-plan.md"><div class="as-artifact-foot"><select data-ak="mediaType"><option value="application/json" ${a.mediaType==='application/json'?'selected':''}>JSON</option><option value="text/markdown" ${a.mediaType!=='application/json'?'selected':''}>Markdown</option></select><label><input type="checkbox" data-ak="required" ${a.required?'checked':''}> 必须交</label></div></article>`).join(''):'<div class="as-empty">还没有要交的文件。一般至少加一份结论，比如 <code>fix-plan.md</code>。</div>';
  host.insertAdjacentHTML('beforeend','<button type="button" class="as-add" id="agentAddArtifact">+ 添加要交的文件</button>');
  const touch=()=>renderAgentSummary();
  host.querySelectorAll('[data-artifact-row]').forEach(row=>row.querySelectorAll('[data-ak]').forEach(el=>el.oninput=el.onchange=()=>{const art=d.artifactOutputs[Number(row.dataset.artifactRow)];art[el.dataset.ak]=el.dataset.ak==='required'?el.checked:el.value;touch();dirty()}));
  host.querySelectorAll('[data-remove-artifact]').forEach(el=>el.onclick=()=>{d.artifactOutputs.splice(Number(el.dataset.removeArtifact),1);renderAgentGovernance(d);touch();dirty()});
  host.querySelector('#agentAddArtifact')?.addEventListener('click',()=>{d.artifactOutputs.push({name:'',path:'',mediaType:'text/markdown',required:true});renderAgentGovernance(d);touch();dirty()});
}
function gateFailureSelect(g,noScope){
  const v=['loop','reject','fail','human'].includes(g.onFailure)?g.onFailure:'loop',scope=g.executionScope==='repositories'?'repositories':'run';
  const failure=`<label>失败后怎么走</label><select data-gk="onFailure"><option value="loop" ${v==='loop'?'selected':''}>本节点自修正</option><option value="reject" ${v==='reject'?'selected':''}>打回上游</option><option value="fail" ${v==='fail'?'selected':''}>本节点失败</option><option value="human" ${v==='human'?'selected':''}>转人工确认</option></select>`;
  if(noScope)return failure;
  return `<label>检查范围</label><select data-gk="executionScope"><option value="run" ${scope==='run'?'selected':''}>Run工作区（校验产物等场景）</option><option value="repositories" ${scope==='repositories'?'selected':''}>每个代码仓库</option></select><label>失败后怎么走</label><select data-gk="onFailure"><option value="loop" ${v==='loop'?'selected':''}>本节点自修正</option><option value="reject" ${v==='reject'?'selected':''}>打回上游</option><option value="fail" ${v==='fail'?'selected':''}>本节点失败</option><option value="human" ${v==='human'?'selected':''}>转人工确认</option></select><p class="prop-hint">范围必须显式选择。Run 工作区适合报告和产物；每个代码仓库适合测试和 Git 检查。保存后按所选范围执行，不会再根据命令是否以 git 开头自动切换目录。</p>`;
}
function applyGateField(gate,el){
  if(el.dataset.gk==='name')gate.name=el.value;
  else if(el.dataset.gk==='onFailure')gate.onFailure=el.value;
  else if(el.dataset.gk==='executionScope')gate.executionScope=el.value;
  else gate.commands=el.value.split('\n').map(s=>s.trim()).filter(Boolean);
}
function renderAgentGateEditors(d){
  const host=$('#agentGatePanel');if(!host)return;
  const gates=d.verification||[];
  host.innerHTML=gates.length?gates.map((g,i)=>{
    if(g.mode==='mr')return `<article class="as-gate" data-gate-row="${i}"><div class="as-gate-head"><span class="as-file-icon">⌘</span><input data-gk="name" value="${escapeHTML(g.name||'')}" placeholder="例如：MR 已创建"><button type="button" data-remove-gate="${i}" title="删除">×</button></div><p class="prop-hint">由平台到代码托管平台核验，无需编写命令：本轮推送了新提交的每个仓库，都必须有从本轮工作分支到目标分支、且未关闭的 MR/PR。无法自动查询的平台会转人工确认。</p>${gateFailureSelect(g,true)}</article>`;
    const cmds=(g.commands||[]).filter(Boolean);
    const countText=cmds.length?window.lfT(`已配置 ${cmds.length} 条验收命令`,`Configured ${cmds.length} validation command(s)`,`Đã cấu hình ${cmds.length} lệnh nghiệm thu`):window.lfT('未配置 (点击编写)','Not configured (click to edit)','Chưa cấu hình (bấm để chỉnh sửa)');
    const preview=cmds.length?`<div class="script-snippet-preview" data-editor-agent-gate="${i}" title="点击在代码编辑器中修改"><code>${escapeHTML(cmds.join(' && '))}</code></div>`:'';
    return `<article class="as-gate" data-gate-row="${i}"><div class="as-gate-head"><span class="as-file-icon">⌘</span><input data-gk="name" value="${escapeHTML(g.name||'')}" placeholder="例如：文件必须存在"><button type="button" data-remove-gate="${i}" title="删除">×</button></div><div class="gate-script-trigger-wrap"><label style="font-size:11px;color:var(--muted);font-weight:600">验收命令</label><button type="button" class="script-editor-launch-btn btn-open-code-editor" data-editor-agent-gate="${i}"><span>⛶ 打开代码编辑器编写命令</span><span class="script-btn-badge">${countText}</span></button>${preview}</div>${gateFailureSelect(g)}</article>`;
  }).join(''):'<div class="as-empty">还没有验收命令。可以先加一条检查文件在不在，例如 <code>test -f fix-plan.md</code>。</div>';
  host.insertAdjacentHTML('beforeend',`<button type="button" class="as-add" id="agentAddGate">+ 添加验收命令</button>`);
  const touch=()=>renderAgentSummary();
  host.querySelectorAll('[data-gate-row]').forEach(row=>row.querySelectorAll('[data-gk]').forEach(el=>el.oninput=el.onchange=()=>{applyGateField(d.verification[Number(row.dataset.gateRow)],el);touch();dirty()}));
  host.querySelectorAll('[data-remove-gate]').forEach(el=>el.onclick=()=>{d.verification.splice(Number(el.dataset.removeGate),1);renderAgentGovernance(d);touch();dirty()});
  host.querySelector('#agentAddGate')?.addEventListener('click',()=>{d.verification.push({id:`gate-${d.verification.length+1}`,name:'',mode:'command',stage:'after_execution',commands:[''],required:true,onFailure:'loop',executionScope:'run'});renderAgentGovernance(d);touch();dirty()});
  host.querySelectorAll('[data-editor-agent-gate]').forEach(btn=>{
    btn.onclick=()=>{
      const idx=Number(btn.dataset.editorAgentGate);
      const gate=d.verification[idx];
      if(!gate)return;
      openCodeEditorModal({
        title:window.lfT(`验收命令 · ${gate.name||'门禁 '+(idx+1)}`,`Validation command · ${gate.name||'Gate '+(idx+1)}`,`Lệnh nghiệm thu · ${gate.name||'Điểm kiểm soát '+(idx+1)}`),
        subtitle:'Shell 验证脚本，支持多行控制流（if/for/函数等），整体作为一个脚本执行',
        language:'shell',
        value:(gate.commands||[]).join('\n'),
        onSave:(newVal)=>{
          gate.commands=newVal.split('\n').map(s=>s.trim()).filter(Boolean);
          renderAgentGateEditors(d);
          renderAgentSummary();
          dirty();
        }
      });
    };
  });
}
function effectiveNodeArtifacts(node,agent){
  const merged=[],index=new Map();
  [...(agent?.artifactOutputs||[]),...(node?.artifactOutputs||[])].forEach(item=>{
    const key=String(item.name||item.path||'').trim();
    if(index.has(key))merged[index.get(key)]=item;
    else{index.set(key,merged.length);merged.push(item)}
  });
  return merged;
}
function roleGates(agent){
  return [...(agent?.verification||[])].filter(g=>g.mode!=='submit');
}
function boundRoleLink(agent,validation=false){
  if(!agent)return '';
  const id=validation?'openBoundAgentValidation':'openBoundAgent';
  const label=validation?'去角色定义编辑校验清单':'角色配置';
  if(catalogGeneric(state.workflow))return `<button type="button" class="fd-btn ghost sm" id="${id}">${label}</button>`;
  const href='#/agents/'+encodeURIComponent(agent.id)+(validation?'/gov':'');
  return `<a class="fd-btn ghost sm" id="${id}" href="${escapeHTML(href)}">${label}</a>`;
}
function nodeGatePane(n){
  const agent=workflowAgent(n.agentId);
  const artifacts=effectiveNodeArtifacts(n,agent);
  const gates=roleGates(agent);
  const step=(i,title,sub,body)=>`<li class="fd-tl-step"><span class="fd-tl-n">${i}</span><div class="fd-tl-c"><div class="fd-tl-h"><b>${title}</b><small>${sub}</small></div>${body}</div></li>`;
  const artifactRows=artifacts.length?artifacts.map(a=>`<div class="fd-tl-row"><span class="fd-tl-ic">${flowPalette.icon('file',13)}</span><span class="fd-tl-main"><b>${escapeHTML(a.name||a.path||'未命名产物')}</b><code>${escapeHTML(a.path||'未设置路径')}</code></span><span class="fd-tag${a.required?'':' soft'}">${a.required?'必须交':'可选'}</span></div>`).join(''):'<div class="fd-tl-none">这个节点没有声明需要校验的产物。</div>';
  const gateRows=gates.length?gates.map(g=>{const cmds=(g.commands||[]).filter(Boolean);return `<div class="fd-tl-row"><span class="fd-tl-ic">${flowPalette.icon('terminal',13)}</span><span class="fd-tl-main"><b>${escapeHTML(g.name||g.id||'未命名门禁')}</b><code>${escapeHTML(cmds.join(' && ')||lfT('人工确认','Human approval'))}</code><small>${g.executionScope==='repositories'?'每个代码仓库':'Run 工作区'} · 失败后 ${escapeHTML({loop:'本节点自修正',reject:'打回上游',human:'转人工确认',fail:'本节点失败'}[g.onFailure]||'按节点策略')}</small></span></div>`}).join(''):'<div class="fd-tl-none">这个节点没有额外门禁命令。</div>';
  const terminal=n.type==='agent'?step(1,'先提交结构化终态','平台内建',`<div class="fd-tl-row"><span class="fd-tl-ic">${flowPalette.icon('check',13)}</span><span class="fd-tl-main"><code>pass | rework | fail | human</code><small>Agent 完成任务后必须先调用 submit_gate_result 提交终态；缺失时自动恢复同一会话重试。</small></span></div>`):'';
  const base=n.type==='agent'?1:0;
  return `<p class="prop-hint">执行时 Agent 节点先提交结构化终态，随后校验产物，最后执行可选门禁命令。</p><ol class="fd-tl">${terminal}${step(base+1,'再校验产物',`${artifacts.length} 项`,artifactRows)}${step(base+2,'最后触发额外门禁',`${gates.length} 项`,gateRows)}</ol>${boundRoleLink(agent,true)}`;
}

function renderAgentAssetsPanel(a){
  const host=$('#agentAssetsPanel');if(!host)return;
  const d=ensureAgentDraft(a);
  const generic=catalogGeneric(state.workflow);
  const col=(title,sub,name,items,selected)=>{const vis=name==='mcpServers'?(generic?(items||[]):visibleMCPAssets(items)):(name==='rules'||name==='skills'?(items||[]).filter(item=>catalogVisible(item.projectId,item.shared)):visibleAssets(items));const picked=vis.filter(item=>name==='mcpServers'&&generic?genericMCPChecked(item.id,selected):(selected||[]).includes(item.id)).length;const empty=name==='mcpServers'?(generic?'通用模板绑定市场别名（如 github），运行时落到当前项目已安装的 MCP':'这个项目或你的个人范围还没有 MCP，先到「MCP 管理」里添加'):name==='rules'?'这个项目还没有可用规则，先到「规则管理」里添加或共享':name==='skills'?'这个项目还没有可用技能，先到「技能管理」里添加或共享':'这个项目还没有此类配置，先到「沙箱管理」里添加';return `<div class="as-asset-col"><div class="as-asset-col-head"><b>${title}</b><span>${sub}${picked?` · ${window.lfT(`已选 ${picked}`,`Selected ${picked}`,`Đã chọn ${picked}`)}`:''}</span></div><div class="as-asset-search"><span>⌕</span><input type="search" data-asset-filter="${name}" placeholder="搜索名称…"></div><div class="as-asset-list" data-asset-list="${name}">${vis.map(x=>`<label class="as-asset-item"><input type="checkbox" name="${name}" value="${escapeHTML(x.id)}" ${(name==='mcpServers'&&generic?genericMCPChecked(x.id,selected):(selected||[]).includes(x.id))?'checked':''}><div><b data-i18n-skip>${escapeHTML(name==='rules'&&typeof assetDisplayName==='function'?assetDisplayName(x,'rules'):x.name)}</b><small><span data-i18n-skip>${escapeHTML(x.description||x.id)}</span>${x.shared&&x.projectId!==state.projectFilter?agentCopy(' · 共享',' · Dùng chung'):''}</small></div></label>`).join('')||`<div class="as-empty">${empty}</div>`}</div></div>`};
  host.innerHTML=`<section class="as-section-block as-platform-mcp-section"><div class="as-section-head"><b>平台能力</b><small>独立开关，不占用 MCP 列表</small></div><label class="as-switch-row"><span><b>接入平台 MCP（LoopForge）</b><small>开启后，这个角色运行时通过平台 MCP（agentflow-platform）直接调用平台侧功能：需求、任务、运行、项目等平台操作。</small></span><input type="checkbox" name="platformMcp" ${d.platformMcp?'checked':''} role="switch"></label><label class="as-switch-row"><span><b>${escapeHTML(window.lfT("接入我的知识库", "Connect my knowledge base", "Kết nối kho tri thức của tôi"))}</b><small>开启后，在 SOP 节点运行或对话 @角色 时自动挂载当前执行人已启用的个人知识库连接器作为默认保底（只读检索并标注引用来源），若节点同时关联了知识库则自动取并集。</small></span><input type="checkbox" name="knowledgeBase" ${d.knowledgeBase?'checked':''} role="switch"></label></section><div class="as-assets">${col('必须遵守','规则','rules',state.data.rules,d.rules)}${col('怎么干活','技能','skills',state.data.skills,d.skills)}${col('外部工具','MCP','mcpServers',generic?genericTemplateMCPOptions(d.mcpServers):state.data.mcpServers,d.mcpServers)}</div><section class="as-section-block as-hook-section"><div class="as-section-head"><b>运行时 Hook</b><small>在工具调用前后插一段脚本，比如拦危险命令。一般可以先不配。</small></div><div id="agentHookPanel"></div></section>`;
  host.querySelectorAll('[data-asset-filter]').forEach(input=>input.oninput=()=>{const q=input.value.trim().toLowerCase();input.closest('.as-asset-col').querySelectorAll('.as-asset-item').forEach(row=>row.hidden=!!q&&!row.textContent.toLowerCase().includes(q))});
  const mcpHead=host.querySelector('[data-asset-list="mcpServers"]')?.closest('.as-asset-col')?.querySelector('.as-asset-col-head');
  const projectQuery=state.projectFilter?`?projectId=${encodeURIComponent(state.projectFilter)}`:'';
  mcpHead?.insertAdjacentHTML('afterend',`<p class="as-empty"><a href="/${projectQuery}#/mcp" target="_blank" rel="noopener noreferrer">${lfT('在能力资产中配置 MCP 令牌','Configure MCP credentials in Agent assets')}</a></p>`);
  host.querySelectorAll('input[type=checkbox]').forEach(el=>el.onchange=()=>{renderAgentSummary();dirty()});
  const platformToggle=host.querySelector('input[name="platformMcp"]');
  if(platformToggle)platformToggle.onchange=()=>{d.platformMcp=platformToggle.checked;renderAgentSummary();dirty()};
  const knowledgeToggle=host.querySelector('input[name="knowledgeBase"]');
  if(knowledgeToggle)knowledgeToggle.onchange=()=>{d.knowledgeBase=knowledgeToggle.checked;renderAgentSummary();dirty()};
  renderAgentHookEditors(d);
}
function renderAgentHookEditors(d){
  const host=$('#agentHookPanel');if(!host)return;
  const hooks=d.hooks||[];
  const events=['SessionStart','UserPromptSubmit','PreToolUse','PostToolUse','Stop'];
  host.innerHTML=hooks.length?hooks.map((h,i)=>{
    const sc=(h.script||'').trim();
    const lineCount=sc?sc.split('\n').length:0;
    const countText=lineCount?window.lfT(`已编写 ${lineCount} 行 (${h.language==='python'?'Python':'Shell'})`,`Written ${lineCount} line(s) (${h.language==='python'?'Python':'Shell'})`,`Đã viết ${lineCount} dòng (${h.language==='python'?'Python':'Shell'})`):window.lfT('未配置 (点击编写)','Not configured (click to edit)','Chưa cấu hình (bấm để chỉnh sửa)');
    const preview=lineCount?`<div class="script-snippet-preview" data-editor-hook="${i}" title="点击在代码编辑器中修改"><code>${escapeHTML(sc.slice(0, 120))}${sc.length>120?'…':''}</code></div>`:'';
    return `<article class="as-hook" data-hook-row="${i}"><div class="as-hook-head"><input data-hk="name" value="${escapeHTML(h.name||'')}" placeholder="Hook 名称"><input data-hk="id" value="${escapeHTML(h.id||'')}" placeholder="hook-id"><button type="button" data-remove-hook="${i}" title="删除">×</button></div><div class="as-hook-grid"><label>触发事件<select data-hk="event">${events.map(v=>`<option value="${v}" ${h.event===v?'selected':''}>${v}</option>`).join('')}</select></label><label>执行范围<select data-hk="executionScope"><option value="run" ${h.executionScope!=='repositories'?'selected':''}>Run工作区（校验产物等场景）</option><option value="repositories" ${h.executionScope==='repositories'?'selected':''}>每个代码仓库</option></select></label><label>语言<select data-hk="language"><option value="shell" ${h.language!=='python'?'selected':''}>Shell</option><option value="python" ${h.language==='python'?'selected':''}>Python</option></select></label><label>超时（秒）<input type="number" min="1" max="600" data-hk="timeoutSec" value="${Number(h.timeoutSec)||10}"></label><label>Matcher（可选）<input data-hk="matcher" value="${escapeHTML(h.matcher||'')}" placeholder="Bash|Edit"></label></div><div class="gate-script-trigger-wrap"><label style="font-size:11px;color:var(--muted);font-weight:600">Hook 脚本</label><button type="button" class="script-editor-launch-btn btn-open-code-editor" data-editor-hook="${i}"><span>⛶ 打开代码编辑器编写脚本</span><span class="script-btn-badge">${countText}</span></button>${preview}</div></article>`;
  }).join(''):'<div class="as-empty">没有自定义 Hook。系统观测 Hook 不受这里影响。</div>';
  host.insertAdjacentHTML('beforeend','<button type="button" class="as-add" id="agentAddHook">+ 添加 Hook</button>');
  host.querySelectorAll('[data-hook-row]').forEach(row=>row.querySelectorAll('[data-hk]').forEach(el=>el.oninput=el.onchange=()=>{const hook=d.hooks[Number(row.dataset.hookRow)];hook[el.dataset.hk]=el.type==='number'?Number(el.value):el.value;renderAgentSummary()}));
  host.querySelectorAll('[data-remove-hook]').forEach(el=>el.onclick=()=>{d.hooks.splice(Number(el.dataset.removeHook),1);renderAgentAssetsPanel(d);renderAgentSummary()});
  host.querySelector('#agentAddHook')?.addEventListener('click',()=>{const index=d.hooks.length+1;d.hooks.push({id:`hook-${index}`,name:`Hook ${index}`,event:'PreToolUse',matcher:'',language:'shell',script:'',timeoutSec:10,executionScope:'run'});renderAgentAssetsPanel(d);renderAgentSummary()});
  host.querySelectorAll('[data-editor-hook]').forEach(btn=>{
    btn.onclick=()=>{
      const idx=Number(btn.dataset.editorHook);
      const hook=d.hooks[idx];
      if(!hook)return;
      const lang=hook.language==='python'?'python':'shell';
      openCodeEditorModal({
        title:window.lfT(`Hook 脚本 · ${hook.name||'Hook '+(idx+1)}`,`Hook script · ${hook.name||'Hook '+(idx+1)}`,`Script hook · ${hook.name||'Hook '+(idx+1)}`),
        subtitle:`触发事件: ${hook.event} · 语言: ${lang}`,
        language:lang,
        value:hook.script||'',
        onSave:(newVal, newLang)=>{
          hook.script=newVal;
          if(newLang==='python'||newLang==='shell'){
            hook.language=newLang;
          }
          renderAgentHookEditors(d);
          renderAgentSummary();
          dirty();
        }
      });
    };
  });
}
function renderAgentSummary(){
  const f=$('#agentForm'),d=state.agentDraft||{};
  const exec=(state.data.executors||[]).find(x=>x.id===(f?.elements?.executorId?.value||d.executorId));
  const chosen=agentEffectiveModel(f),model=chosen||(exec?.model?agentCopy(`${exec.model}（默认）`,`${exec.model} (mặc định)`):agentCopy('默认模型','Mô hình mặc định'));
  const effort=(f?.elements?.effort?.value||'').trim();
  const meta=$('#agentRuntimeMeta');
  if(meta)meta.textContent=[exec?.name,effort?`${model} · ${agentEffortLabel(effort,effort)}`:model].filter(Boolean).join(' · ');
  const arts=(d.artifactOutputs||[]).filter(x=>x.name||x.path).length;
  const gates=(d.verification||[]).filter(x=>x.name||(x.commands||[]).length).length;
  const loopOn=f?.elements?.loopEnabled?.checked??d.loop?.enabled;
  const note=$('#agentPromptNote');
  const localeText=(zh,en,vi)=>window.lfT?.(zh,en,vi)??(window.lfLang?.()==='vi'?vi:window.lfLang?.()==='en'?en:zh);
  if(note){
    const partsZh=['角色名'],partsEn=['role name'],partsVi=['Tên vai trò'];
    const tries=f?.elements?.loopMaxIterations?.value||d.loop?.maxIterations||3;
    if(arts){partsZh.push(`${arts} 个产物`);partsEn.push(`${arts} artifact${arts===1?'':'s'}`);partsVi.push(`${arts} sản phẩm đầu ra`)}
    if(gates){partsZh.push(`${gates} 条门禁`);partsEn.push(`${gates} gate${gates===1?'':'s'}`);partsVi.push(`${gates} bước kiểm tra`)}
    partsZh.push(loopOn?`最多 ${tries} 轮重试`:'重试策略');
    partsEn.push(loopOn?`up to ${tries} retries`:'retry policy');
    partsVi.push(loopOn?`Tối đa ${tries} lượt thử lại`:'Chính sách thử lại');
    note.textContent=localeText(`运行时自动附上：${partsZh.join('、')}`,`Added at run time: ${partsEn.join(', ')}`,`Tự động đính kèm khi chạy: ${partsVi.join(', ')}`);
  }
  const desc=f?.elements?.description,count=$('#agentDescCount');
  if(desc&&count)count.textContent=`${desc.value.length}/${desc.maxLength>0?desc.maxLength:160}`;
  const picked=name=>f?f.querySelectorAll(`input[name="${name}"]:checked`).length:0;
  const setCount=(sel,n)=>{const el=$(sel);if(el&&el.textContent!==String(n)){el.textContent=String(n);el.hidden=!n;syncTabIndicator(el.closest('.agent-tabs'))}else if(el)el.hidden=!n};
  setCount('#agentGovCount',arts+gates);
  setCount('#agentAssetsCount',picked('rules')+picked('skills')+picked('mcpServers')+(d.hooks||[]).length);
}
function renderAgentPreview(a){
  renderAgentSummary();
}
function readAgentDraft(f){
  const d=state.agentDraft||{};
  return {prompt:String(d.prompt||'').trim()?d.prompt:'',artifactOutputs:d.artifactOutputs||[],verification:d.verification||[],hooks:d.hooks||[]};
}
function sectionHead(title,hint,count,unit){
  const label=count==null?'':`${count} ${unit||'条'}`;
  return `<div class="prop-section-head"><div><b>${title}</b>${hint?`<small>${hint}</small>`:''}</div>${count!=null?`<em>${label}</em>`:''}</div>`;
}
function agentBindCard(n){
  const agent=workflowAgent(n.agentId);
  const roleLabel=window.lfT('这个步骤用哪个角色','Role for this step','Vai trò cho bước này');
  const exec=(state.data.executors||[]).find(x=>x.id===(agent?.executorId||n.executorId));
  const generic=catalogGeneric(state.workflow);
  const projectId=state.workflow?.projectId||state.projectFilter||'',projects=state.data.projects||[];
  const invalid=n.agentId&&!agent?`<option value="" selected disabled>${workflowRolesLoading()?lfT('正在读取角色…','Loading role…','Đang tải vai trò…'):'当前绑定角色不可用，请重新选择'}</option>`:'';
  const available=workflowAgents(),owned=available.filter(x=>!generic&&x.projectId===projectId),shared=available.filter(x=>!generic&&x.projectId!==projectId);
  // Same-named roles from different LOOPs read alike in a <select>; name the owner when names collide.
  const owners=agentOwnerLabels(available);
  const ownerSuffix=x=>owners.has(x.id)?` · ${owners.get(x.id)}`:'';
  const options=items=>items.map(x=>{const owner=projects.find(p=>p.id===x.projectId)?.name||x.projectId;return `<option value="${escapeHTML(x.id)}" ${x.id===n.agentId?'selected':''} data-i18n-skip>${escapeHTML(x.name)}${escapeHTML(ownerSuffix(x))}${!generic&&x.projectId!==projectId?` · ${window.lfT('来自','from','từ')} ${escapeHTML(owner)}`:''}</option>`}).join('');
  const grouped=generic
    ?(available.length?`<optgroup label="${window.lfT('通用模板角色','Starter-template roles','Vai trò của mẫu chung')} · ${available.length} ${window.lfT('个角色','roles','vai trò')}">${options(available)}</optgroup>`:'')
    :(owned.length?`<optgroup label="${window.lfT('本项目角色','Project roles','Vai trò của dự án')} · ${owned.length} ${window.lfT('个角色','roles','vai trò')}">${options(owned)}</optgroup>`:'')+(shared.length?`<optgroup label="${window.lfT('共享角色','Shared roles','Vai trò dùng chung')} · ${shared.length} ${window.lfT('个角色','roles','vai trò')}">${options(shared)}</optgroup>`:'');
  const opts=(invalid+grouped)||(generic?'<option value="">该模板还没有打包角色</option>':'<option value="">当前项目暂无可用角色</option>');
  const hint=generic
    ?window.lfT(
      '这些角色打包在通用模板里，和当前项目目录无关。改任务书只影响平台模板，所有项目下次运行生效。',
      'These roles are bundled with the public template, not the current project. Editing a role affects the shared template for future runs in every project.',
      'Những vai trò này thuộc mẫu chung, không thuộc dự án hiện tại. Chỉnh sửa vai trò trong mẫu sẽ ảnh hưởng đến các lượt chạy sau này của mọi dự án.')
    :window.lfT(
      `本项目 ${owned.length} 个 · 共享 ${shared.length} 个；其他项目私有角色已隐藏。`,
      `This project: ${owned.length} · Shared: ${shared.length}; private roles in other projects are hidden.`,
      `Dự án này: ${owned.length} · Dùng chung: ${shared.length}; đã ẩn vai trò riêng của dự án khác.`);
  if(!agent)return `<div class="fd-field"><label for="flowAgentSelect">${roleLabel}</label><select id="flowAgentSelect" aria-label="${roleLabel}" class="select" data-p="agentId">${opts}</select><p class="prop-hint">${hint}</p><p class="prop-hint">先选一个已定义的角色。画布只编排顺序和打回，不改编排角色内部的任务。</p></div>`;
  const arts=effectiveNodeArtifacts(n,agent),gates=roleGates(agent);
  const duty=String(agent.description||'').trim(),taskHint=duty?(duty.length>48?`${duty.slice(0,48)}…`:duty):'还没写职责，可在角色定义里补';
  const model=nodeModelLabel(n,agent)||'未选模型';
  return `<div class="fd-field"><label for="flowAgentSelect">${roleLabel}</label><select id="flowAgentSelect" aria-label="${roleLabel}" class="select" data-p="agentId">${opts}</select><p class="prop-hint">${hint}</p></div>
    <div class="fd-role"><div class="fd-role-h"><span class="fd-tile" style="--tint:${flowPalette.roleTint(agent.id)}">${escapeHTML(flowPalette.initial(sopSeedRoleDisplayName(agent,state.workflow)))}</span><span class="fd-role-t"><b data-i18n-skip>${escapeHTML(sopSeedRoleDisplayName(agent,state.workflow))}</b><small${duty?' data-i18n-skip':''}>${escapeHTML(taskHint)}</small></span>${boundRoleLink(agent)}</div><div class="fd-stats"><div title="${escapeHTML(model)}"><b class="txt">${escapeHTML(model)}</b><small>模型</small></div><div><b>${arts.length}</b><small>产物</small></div><div><b>${gates.length}</b><small>门禁</small></div><div><b>${agent.loop?.enabled?`${agent.loop.maxIterations||1} 轮`:'单轮'}</b><small>Loop</small></div></div></div>`;
}
function flowDrawerHead(n,kind,label){
  const agent=kind==='agent'?workflowAgent(n.agentId):null;
  const tile=agent?escapeHTML(flowPalette.initial(sopSeedRoleDisplayName(agent,state.workflow))):flowPalette.icon(FLOW_NODE_TYPES[kind].icon,16);
  const title=kind==='preview'?`<h3 data-i18n-skip>${escapeHTML(sopSeedNodeDisplayName(n,state.workflow))}</h3>`:`<input class="fd-dh-name" data-p="name" value="${escapeHTML(sopSeedNodeDisplayName(n,state.workflow))}" maxlength="120" aria-label="步骤名称" spellcheck="false">`;
  return `<div class="fd-dh"><span class="fd-tile" style="--tint:${flowNodeTint(n)}">${tile}</span><div class="fd-dh-t">${title}<small title="${escapeHTML(n.id)}">${label} · ${escapeHTML(n.id)}</small></div><button type="button" class="fd-icon-btn danger" id="deletePropertyNode" aria-label="删除步骤" data-tip="${kind==='preview'?'移除预览节点':'删除 Del'}">${flowPalette.icon('trash')}</button><button type="button" class="fd-icon-btn" id="closeNodeDrawer" aria-label="关闭" data-tip="关闭 Esc">${flowPalette.icon('x')}</button></div>`;
}
function flowFold(id,title,sub,body,defaultOpen){
  const folds=state.flowFolds||(state.flowFolds={});
  const open=folds[id]===undefined?defaultOpen:folds[id];
  return `<details class="fd-sec fd-fold" data-fold="${id}" ${open?'open':''}><summary><span class="fd-sec-t">${title}</span>${sub?`<small>${sub}</small>`:''}<span class="fd-chev">${flowPalette.icon('chev',14)}</span></summary><div class="fd-sec-b">${body}</div></details>`;
}
function renderPreviewBuildProperties(host,n){
  const spa=state.workflow.preview?.spaFallback!==false;
  const refreshModels=loadExecutorModelCatalogs();
  const modelUser=state.currentUser?.id;
  host.innerHTML=`${flowDrawerHead(n,'preview','系统步骤 · 前端预览')}
    <div class="fd-db">
      <section class="fd-sec"><div class="fd-sec-h"><span class="fd-sec-t">主配置</span></div><div class="fd-sec-b">
        <p class="prop-hint">使用所选模型构建各前端仓库的静态站点。构建通过后归档，多个绑定仓库可在运行详情中按站点打开。</p>
        <div class="fd-field">
          <label for="previewNodeExecutor">执行器</label>
          <select class="select" id="previewNodeExecutor" aria-describedby="previewNodeExecutorStatus"></select>
          <p class="prop-hint" id="previewNodeExecutorStatus" hidden></p>
        </div>
        <div class="fd-field"><label for="previewNodeModel">模型</label><select class="select" id="previewNodeModel"></select></div>
        <label class="fd-check"><input type="checkbox" id="previewNodeSpa" ${spa?'checked':''}><span>单页应用回退（找不到路径时返回入口 HTML）</span></label>
      </div></section>
    </div>
    <div class="fd-df"><span class="fd-df-hint">从左侧「成功」出口连到下一步；预览节点没有失败出口</span></div>`;
  const executor=$('#previewNodeExecutor'),sel=$('#previewNodeModel');
  paintExecutorSelect(executor,workflowPreviewExecutor(state.workflow),flowReadOnly());
  const fill=()=>{
    const model=fillPreviewModelSelect(sel,workflowPreviewModel(state.workflow),executor.value);
    if(!sel.disabled&&model&&state.workflow.preview?.model===''){
      updatePreviewContract({model});
      renderCanvas();
    }
  };
  fill();
  refreshModels.then(()=>{
    if(!executor.isConnected||modelUser!==state.currentUser?.id)return;
    paintExecutorSelect(executor,workflowPreviewExecutor(state.workflow),flowReadOnly());
    fill();
  });
  executor.onchange=()=>{
    flowHistory.record();
    updatePreviewContract({executorId:executor.value,model:''});
    n.executorId=executor.value;
    fill();
    dirty();
    renderCanvas();
  };
  sel.onchange=()=>{flowHistory.record();updatePreviewContract({model:sel.value});dirty();renderCanvas();};
  const spaBox=$('#previewNodeSpa');
  if(spaBox)spaBox.onchange=()=>{flowHistory.record();updatePreviewContract({spaFallback:spaBox.checked});dirty();};
}
function flowHasConditionalAncestor(id,edges,seen=new Set()){
  if(seen.has(id))return false;
  seen.add(id);
  const byId=new Map((state.workflow?.nodes||[]).map(n=>[n.id,n]));
  return edges.some(e=>{
    if(e.target!==id)return false;
    const source=byId.get(e.source);
    return !!e.condition||source?.defaultTarget===e.target||flowHasConditionalAncestor(e.source,edges,seen);
  });
}
function flowRouteOptionAllowed(n,type){
  if(type==='route')return n.type==='agent'||((n.type==='script'||n.type==='command')&&n.executionScope!=='repositories');
  if(type==='artifact')return (n.type==='agent'||n.type==='script'||n.type==='command')&&n.executionScope!=='repositories';
  return true;
}
function clearedRoutingSummary(n,conditioned){
  const t=(zh,en,vi)=>typeof lfT==='function'?lfT(zh,en,vi):zh;
  const parts=[];
  if(conditioned.length)parts.push(t(`${conditioned.length} 条分支条件`,`${conditioned.length} branch condition${conditioned.length===1?'':'s'}`,`${conditioned.length} điều kiện nhánh`));
  if(n.defaultTarget)parts.push(t('默认分支','the default route','nhánh mặc định'));
  return parts.join(t('和',' and ',' và '));
}
function confirmRepositoryScopeSwitch(n,conditioned){
  const t=(zh,en,vi)=>typeof lfT==='function'?lfT(zh,en,vi):zh;
  const summary=clearedRoutingSummary(n,conditioned);
  return afConfirm({title:t('切换到每个代码仓库？','Switch to every repository?','Chuyển sang từng repo?'),message:t(`仓库级脚本不能按路由标签或 JSON 产物选路，切换后会清除该节点的${summary}。`,`Repository scripts can't route on labels or JSON artifacts. Switching clears ${summary}.`,`Tập lệnh theo từng repo không thể định tuyến bằng nhãn hoặc sản phẩm JSON. Khi chuyển sẽ xóa ${summary} của bước này.`),danger:true,confirmText:t('清除并切换','Clear and switch','Xóa và chuyển'),cancelText:t('保持当前范围','Keep the current scope','Giữ phạm vi hiện tại')});
}
function clearRoutingForRepositoryScope(n,conditioned){
  conditioned.forEach(edge=>{delete edge.condition});
  n.defaultTarget='';
  clearInvalidDefaultTargets(state.workflow);
}
function flowRoutingPane(n){
  const approval=n.type==='approval';
  const outgoing=approval?[]:(state.workflow.edges||[]).filter(e=>e.source===n.id);
  const incoming=(state.workflow.edges||[]).filter(e=>e.target===n.id);
  const hasRouting=outgoing.length>1||incoming.length>1||outgoing.some(e=>e.condition)||!!n.defaultTarget||
    (!!n.joinRule&&n.joinRule!=='all_success');
  if(!hasRouting)return '';
  const warning=incoming.length>1&&(!n.joinRule||n.joinRule==='all_success')&&flowHasConditionalAncestor(n.id,state.workflow.edges||[])?'<p class="prop-hint">此节点汇合条件分支；默认规则会在任一上游跳过时跳过本节点。</p>':'';
  const byId=new Map(state.workflow.nodes.map(x=>[x.id,x]));
  const options=outgoing.map(e=>`<option data-i18n-skip value="${escapeHTML(e.target)}" ${n.defaultTarget===e.target?'selected':''}>${escapeHTML(byId.get(e.target)?.name||e.target)}</option>`).join('');
  const rows=outgoing.map((e,edgeIndex)=>{
    const c=e.condition||{},isDefault=n.defaultTarget===e.target;
    const routeAllowed=flowRouteOptionAllowed(n,'route'),artifactAllowed=flowRouteOptionAllowed(n,'artifact');
    return `<div class="fd-field" data-route-edge="${escapeHTML(e.id)}" data-route-edge-index="${edgeIndex}"><label>→ <span data-i18n-skip>${escapeHTML(byId.get(e.target)?.name||e.target)}</span></label><select class="select" data-route-field="type" ${isDefault?'disabled':''}><option value="" ${!c.type?'selected':''}>无条件</option><option value="route" ${c.type==='route'?'selected':''} ${routeAllowed?'':'disabled'}>路由标签${routeAllowed?'':'（仅支持 Run 级 Agent/脚本节点）'}</option><option value="artifact" ${c.type==='artifact'?'selected':''} ${artifactAllowed?'':'disabled'}>JSON 产物字段${artifactAllowed?'':'（仅支持 Run 级 Agent/脚本节点）'}</option></select>${c.type==='route'?`<input class="input" data-route-field="values" value="${escapeHTML((c.values||[]).join(', '))}" placeholder="标签，多个用逗号分隔">`:''}${c.type==='artifact'?`<input class="input" data-route-field="artifact" value="${escapeHTML(c.artifact||'')}" placeholder="已声明的产物名称"><input class="input" data-route-field="pointer" value="${escapeHTML(c.pointer||'')}" placeholder="JSON Pointer，例如 /size"><input class="input" data-route-field="equals" value="${escapeHTML(JSON.stringify(c.equals===undefined?'':c.equals))}" placeholder='JSON 值，例如 "small"'>`:''}${isDefault?'<p class="prop-hint">所有条件均未命中时走此分支。</p>':''}</div>`;
  }).join('');
  return `<section class="fd-sec"><div class="fd-sec-h"><span class="fd-sec-t">分支与汇合</span></div><div class="fd-sec-b"><div class="fd-field"><label>汇合规则</label><select class="select" data-p="joinRule"><option value="" ${!n.joinRule||n.joinRule==='all_success'?'selected':''}>全部上游成功</option><option value="none_failed_min_one_success" ${n.joinRule==='none_failed_min_one_success'?'selected':''}>至少一个成功，允许其他分支跳过</option></select>${warning}</div>${rows}${outgoing.length?`<div class="fd-field"><label>默认分支</label><select class="select" data-p="defaultTarget"><option value="">不设置</option>${options}</select><p class="prop-hint">默认分支应选择无条件连线；没有命中且未设置默认分支时节点失败。</p></div>`:''}${n.type==='script'?`<p class="prop-hint">${lfT('脚本通过环境变量 LOOPFORGE_ROUTE_FILE 指定的文件提交 JSON，例如 {"route":"small"}。','Scripts write routing JSON to the file in env var LOOPFORGE_ROUTE_FILE, e.g. {"route":"small"}.')}</p>`:''}</div></section>`;
}
function renderProperties(){
  const host=$('#properties');if(!host)return;
  const n=state.workflow?.nodes.find(node=>node.id===state.selectedNode);
  if(!n){setFlowDrawer(false);return}
  const kind=flowNodeKind(n),ro=flowReadOnly();
  const same=host.dataset.node===n.id,scroll=same?host.querySelector('.fd-db')?.scrollTop||0:0;
  const active=same&&host.contains(document.activeElement)?document.activeElement:null;
  const focusKey=active?.dataset?.p||'',caret=focusKey&&typeof active.selectionStart==='number'?[active.selectionStart,active.selectionEnd]:null;
  if(kind==='preview')renderPreviewBuildProperties(host,n);
  else{
    ensureNodeDefaults(n);
    const sopChoices=sopWorkflowChoices(state.workflow.id);
    const selectedSOP=sopChoices.find(w=>w.id===n.sopWorkflowId);
    const sopSelect=n.type==='sop'?`<div class="fd-field"><label>要跑的 LOOP</label><select class="select" data-p="sopWorkflowId"><option value="">选择一条已有流程</option>${sopChoices.map(w=>`<option data-i18n-skip value="${escapeHTML(w.id)}" ${w.id===n.sopWorkflowId?'selected':''}>${escapeHTML(sopSeedWorkflowDisplayName(w))}</option>`).join('')}</select><p class="prop-hint"${selectedSOP?.description?' data-i18n-skip':''}>${escapeHTML(selectedSOP?.description?sopCatalogDescription(selectedSOP):'这条 LOOP 会作为子流程跑完，声明的产物交给下一步。')}</p></div><div class="fd-field"><label>交给下一步的产物</label><p class="prop-hint">子 LOOP 成功后，下列文件会出现在本节点，供下一步读取。留空则收下子流程交出的全部产物。</p><div id="artifactContractRows">${artifactRowsHTML(n)}</div><button type="button" class="fd-btn ghost sm" id="addSOPHandoff">${flowPalette.icon('plus',13)}<span>增加下游产物</span></button></div>`:'';
    const scriptLines=(n.script||'').trim()?n.script.trim().split('\n').length:0;
    const scriptCountText=scriptLines?`已编写 ${scriptLines} 行 (${n.scriptLanguage==='python'?'Python':'Shell'})`:'未配置 (点击编写)';
    const scriptPreview=scriptLines?`<div class="script-snippet-preview" id="previewScriptNodeEditor" title="点击在代码编辑器中修改"><code>${escapeHTML(n.script.slice(0, 120))}${n.script.length>120?'…':''}</code></div>`:'';
    const scriptPane=n.type==='script'?`<div class="fd-row2"><div class="fd-field"><label>脚本语言</label><select class="select" data-p="scriptLanguage"><option value="shell" ${n.scriptLanguage!=='python'?'selected':''}>Shell</option><option value="python" ${n.scriptLanguage==='python'?'selected':''}>Python</option></select></div><div class="fd-field"><label>执行范围</label><select class="select" data-p="executionScope"><option value="run" ${n.executionScope!=='repositories'?'selected':''}>Run 工作区</option><option value="repositories" ${n.executionScope==='repositories'?'selected':''}>每个代码仓库</option></select></div></div><div class="fd-field"><label>脚本内容</label><button type="button" class="script-editor-launch-btn btn-open-code-editor" id="openScriptNodeEditor"><span>${flowPalette.icon('code',14)} 打开代码编辑器编写脚本</span><span class="script-btn-badge">${scriptCountText}</span></button>${scriptPreview}<p class="prop-hint">逐仓库执行时会自动进入每个仓库根目录，无需手写 cd。</p></div>`:'';
    const approvalPane=n.type==='approval'?`${flowApproverPane(n)}<div class="fd-field"><label>需要确认什么（可选）</label><textarea class="input" rows="4" data-p="taskPrompt" placeholder="例如：检查 MR 的改动范围和测试结果，确认可以上线">${escapeHTML(n.taskPrompt||'')}</textarea><p class="prop-hint">确认步骤会停在「待我确认」，批准后才继续；这段说明会和上下游一起展示给确认人。</p></div><div class="fd-field"><label>${lfT('当前连接','Current connections')}</label>${flowGateConnectionList(flowGateConnections(n))}<p class="prop-hint">${lfT('若希望门禁控制某一步，请在画布上把门禁连到对应的前后步骤。','Connect the gate to the appropriate steps to control when they run.')}</p></div>`:'';
    const nodePromptPane=n.type==='agent'?flowFold('nodePrompt','节点提示词','本节点额外要求',`<div class="fd-field"><label>${lfT('本节点补充提示词（可选）','Additional prompt for this step (optional)')}</label><textarea class="input" rows="4" data-p="nodePrompt" placeholder="${escapeHTML(lfT('例如：只检查登录限流相关代码，并补充边界测试','Example: Only check login rate-limiting code and add boundary tests'))}">${escapeHTML(n.nodePrompt||'')}</textarea><p class="prop-hint">${lfT('执行时会追加到角色 Prompt 后面；同一个角色可以在不同节点使用不同要求。','Appended after the role prompt at runtime; the same role can use different instructions on different steps.')}</p></div>`,false):'';
    const scriptArtifacts=n.type==='script'?`<div class="fd-field"><label>本节点产物契约</label><div id="artifactContractRows">${artifactRowsHTML(n)}</div><button type="button" class="fd-btn ghost sm" id="addSOPHandoff">${flowPalette.icon('plus',13)}<span>增加产物</span></button></div>`:'';
    const knowledgeBtn=n.type==='agent'?`<div class="fd-field"><button type="button" id="nodeKnowledgeRefs" class="fd-btn ghost sm">${flowPalette.icon('layers',13)}<span>关联知识库 · ${(n.knowledgeRefs||[]).length}</span></button><p class="prop-hint">为当前节点指定要检索的个人知识库连接器（若角色开启了「接入我的知识库」则自动取并集，同一连接器以节点指定的子知识库范围为准），引用会标记在产物里。</p></div>`:'';
    const main=`<section class="fd-sec"><div class="fd-sec-h"><span class="fd-sec-t">主配置</span></div><div class="fd-sec-b">${n.type==='agent'?agentBindCard(n)+knowledgeBtn:''}${sopSelect}${scriptPane}${approvalPane}${nodePromptPane}${scriptArtifacts}</div></section>`;
    const gates=n.type==='agent'?flowFold('gates','校验顺序',`${effectiveNodeArtifacts(n,workflowAgent(n.agentId)).length} 产物 · ${roleGates(workflowAgent(n.agentId)).length} 门禁`,nodeGatePane(n),false):'';
    const wantReject=state.flowWantReject??(n.onFailure==='reject');
    const stale=n.rejectTo&&!flowRejectTargetOK(n.id,n.rejectTo)?state.workflow.nodes.find(x=>x.id===n.rejectTo):null;
    const targets=flowRejectTargets(n).map(x=>`<option data-i18n-skip value="${escapeHTML(x.id)}" ${x.id===n.rejectTo?'selected':''}>${escapeHTML(sopSeedNodeDisplayName(x,state.workflow))}</option>`).join('')+(stale?`<option data-i18n-skip value="${escapeHTML(stale.id)}" selected disabled>${escapeHTML(sopSeedNodeDisplayName(stale,state.workflow))}${lfT('（不在上游，请改选）',' (not upstream; select another step)',' (không ở phía trước, hãy chọn bước khác)')}</option>`:'');
    const fail=`<section class="fd-sec"><div class="fd-sec-h"><span class="fd-sec-t">失败后</span></div><div class="fd-sec-b"><div class="fd-seg fd-seg-full" role="radiogroup" aria-label="失败后"><button type="button" role="radio" data-fail="fail" class="${wantReject?'':'active'}" aria-checked="${!wantReject}">${flowPalette.icon('stop',13)}<span>停下来</span></button><button type="button" role="radio" data-fail="reject" class="${wantReject?'active':''}" aria-checked="${wantReject}">${flowPalette.icon('rotate',13)}<span>打回重做</span></button></div>${wantReject?`<div class="fd-field"><label>打回到</label><select id="rejectTarget" class="select"><option value="">${flowRejectTargets(n).length?'请选择上游步骤':'没有可打回的上游步骤'}</option>${targets}</select><p class="prop-hint">只能打回到上游步骤：重置目标步骤及其下游后重跑。也可以从节点的「失败打回」出口直接拖线。</p></div>`:'<p class="prop-hint">重试用尽后标记失败；运行页可以人工通过该节点继续下游。</p>'}</div></section>`;
    const metric=n.type==='sop'?'<p class="prop-hint">子 LOOP 容器不重复计入阶段耗时；请在子流程的实际执行节点上标注统计阶段。</p>':`<div class="fd-field"><label>效能统计阶段</label><select class="select" data-p="metricStage"><option value="" ${!n.metricStage?'selected':''}>未标注（旧流程兼容推断）</option><option value="clarification" ${n.metricStage==='clarification'?'selected':''}>需求澄清</option><option value="development" ${n.metricStage==='development'?'selected':''}>研发</option><option value="testing" ${n.metricStage==='testing'?'selected':''}>测试</option><option value="none" ${n.metricStage==='none'?'selected':''}>不计入阶段耗时</option></select><p class="prop-hint">保存后的新 Run 会冻结此标记；历史 Run 不会被新配置改写。</p></div>`;
    const adv=flowFold('adv','高级','重试 · 返工 · 统计',`<div class="fd-row2"><div class="fd-field"><label>单轮最多试几次</label><input class="input" type="number" min="1" max="9" data-p="maxAttempts" value="${n.maxAttempts||1}"></div><div class="fd-field"><label>最多返工几轮</label><input class="input" type="number" min="1" max="20" data-p="maxReworks" value="${n.maxReworks||3}"></div></div><div class="fd-field"><label>返工策略</label><select class="select" data-p="retryStrategy"><option value="targeted_fix" ${n.retryStrategy!=='full_redo'?'selected':''}>只修失败项</option><option value="full_redo" ${n.retryStrategy==='full_redo'?'selected':''}>整步重做</option></select></div>${n.type==='script'?`<label class="fd-check"><input type="checkbox" data-p="runOnWorkspaceRebuild" ${n.runOnWorkspaceRebuild?'checked':''}><span>工作区重建时先执行（脚本需可重复执行）</span></label>`:''}${metric}`,false);
    host.innerHTML=`${flowDrawerHead(n,kind,FLOW_NODE_TYPES[kind].label)}<div class="fd-db">${main}${gates}${fail}${flowRoutingPane(n)}${adv}</div><div class="fd-df"><span class="fd-df-hint"><kbd>F2</kbd> 重命名 · <kbd>⌘D</kbd> 复制 · <kbd>Del</kbd> 删除 · <kbd>⌘Z</kbd> 撤销</span></div>`;
    bindNodeProperties(host,n);
    if(n.type==='approval')bindFlowApproverPane(host,n);
    host.querySelector('#nodeKnowledgeRefs')?.addEventListener('click',()=>window.editKnowledgeRefs(state.workflow.projectId||state.projectFilter,n.knowledgeRefs||[],refs=>{
      if(flowReadOnly() || !state.workflow?.nodes.includes(n))throw new Error('流程版本已切换，请重新选择知识库');
      flowHistory.record();n.knowledgeRefs=refs;dirty();renderProperties();
    }));
  }
  host.querySelector('#closeNodeDrawer')?.addEventListener('click',closeNodeDrawer);
  const del=host.querySelector('#deletePropertyNode');if(del)del.onclick=()=>removeNode(n.id);
  host.querySelectorAll('[data-fold]').forEach(d=>d.addEventListener('toggle',()=>{(state.flowFolds||(state.flowFolds={}))[d.dataset.fold]=d.open}));
  if(ro)host.querySelectorAll('.fd-db input,.fd-db select,.fd-db textarea,.fd-db button:not(#openBoundAgent):not(#openBoundAgentValidation),.fd-dh-name,#deletePropertyNode').forEach(el=>el.disabled=true);
  flowPalette.paint(host);
  const body=host.querySelector('.fd-db');if(body&&scroll)body.scrollTop=scroll;
  const refocus=focusKey&&host.querySelector(`[data-p="${focusKey}"]`);
  if(refocus){refocus.focus({preventScroll:true});if(caret)try{refocus.setSelectionRange(caret[0],caret[1])}catch{}}
  setFlowDrawer(true,n.id);
}
function bindNodeProperties(host,n){
  host.querySelectorAll('[data-route-edge]').forEach(row=>{
    const edge=state.workflow.edges.filter(e=>e.source===n.id)[Number(row.dataset.routeEdgeIndex)];if(!edge)return;
    row.querySelectorAll('[data-route-field]').forEach(el=>el.onchange=()=>{
      const key=el.dataset.routeField;flowHistory.record();
      if(key==='type'){
        if(el.value==='route'&&!flowRouteOptionAllowed(n,'route')){toast(lfT('子 SOP 或仓库级脚本不能配置路由标签','Sub-SOPs and repository-scoped scripts cannot set route labels.','SOP con hoặc script chạy theo từng kho mã không thể cấu hình nhãn định tuyến.'));renderProperties();return}
        if(el.value==='artifact'&&!flowRouteOptionAllowed(n,'artifact')){toast(lfT('子 SOP 或仓库级脚本不能配置 JSON 产物选路','Sub-SOPs and repository-scoped scripts cannot route by JSON artifacts.','SOP con hoặc script chạy theo từng kho mã không thể định tuyến theo kết quả JSON.'));renderProperties();return}
        edge.condition=el.value?{type:el.value,...(el.value==='route'?{values:[]}:{artifact:'',pointer:'',equals:''})}:undefined;clearInvalidDefaultTargets(state.workflow);renderProperties()
      }
      else if(key==='values')edge.condition.values=el.value.split(',').map(x=>x.trim()).filter(Boolean);
      else if(key==='equals'){try{edge.condition.equals=JSON.parse(el.value)}catch{toast(lfT('比较值需要是有效 JSON，例如 "small"','Comparison value must be valid JSON, for example "small".','Giá trị so sánh phải là JSON hợp lệ, ví dụ "small".'));return}}
      else edge.condition[key]=el.value;
      dirty();renderCanvas();
    });
  });
  host.querySelectorAll('[data-p]').forEach(el=>el.oninput=async()=>{
    const key=el.dataset.p;
    // A repository-scoped script cannot select a branch, so keeping the old
    // conditions would only fail at save time. Offer to clear them instead of
    // leaving a greyed-out option next to a condition nothing can evaluate.
    if(key==='executionScope'&&el.value==='repositories'){
      const conditioned=(state.workflow.edges||[]).filter(edge=>edge.source===n.id&&edge.condition);
      if(conditioned.length||n.defaultTarget){
        if(!await confirmRepositoryScopeSwitch(n,conditioned)){renderProperties();return}
        flowHistory.record({merge:`p:${n.id}:${key}`});
        clearRoutingForRepositoryScope(n,conditioned);
        n[key]=el.value;
        toast(lfT('已清除该节点的分支条件：仓库级脚本不能选路',"Cleared this node's branch conditions: repository-scoped scripts cannot route.",'Đã xóa điều kiện nhánh của bước này: script theo từng kho mã không hỗ trợ định tuyến.'));
        dirty();renderProperties();renderCanvas();return;
      }
    }
    if(key!=='sopWorkflowId')flowHistory.record({merge:`p:${n.id}:${key}`});
    n[key]=el.type==='checkbox'?el.checked:el.type==='number'?Number(el.value):el.value;
    if(key==='defaultTarget'){
      if(n.defaultTarget){const edge=state.workflow.edges.find(e=>e.source===n.id&&e.target===n.defaultTarget);if(edge)delete edge.condition}
      clearInvalidDefaultTargets(state.workflow);
    }
    dirty();
    if(['agentId','executionScope','defaultTarget','joinRule'].includes(key))renderProperties();
    renderCanvas();
  });
  const sopSel=host.querySelector('[data-p="sopWorkflowId"]');
  const renderedSOPId=n.sopWorkflowId;
  if(sopSel)sopSel.onchange=()=>{
    flowHistory.record();
    const choices=sopWorkflowChoices(state.workflow.id);
    const prev=choices.find(w=>w.id===renderedSOPId);
    const artifactKey=list=>JSON.stringify((list||[]).map(a=>[a.name||'',a.path||'']));
    n.sopWorkflowId=sopSel.value;
    const wf=choices.find(w=>w.id===n.sopWorkflowId);
    if(wf&&(!(n.artifactOutputs||[]).length||(prev&&artifactKey(n.artifactOutputs)===artifactKey(sopDeclaredArtifacts(prev)))))n.artifactOutputs=sopDeclaredArtifacts(wf);
    if(wf&&(!n.name||n.name==='LOOP 节点'||n.name==='SOP 节点'||n.name===prev?.name))n.name=wf.name;
    dirty();renderProperties();renderCanvas();
  };
  host.querySelector('#addSOPHandoff')?.addEventListener('click',()=>{flowHistory.record();n.artifactOutputs=n.artifactOutputs||[];n.artifactOutputs.push({name:'',path:'',mediaType:'text/markdown',required:true});renderProperties();dirty()});
  if(['sop','script'].includes(n.type))bindArtifactRows(host,n);
  const openBound=$('#openBoundAgent');if(openBound)openBound.onclick=()=>{const agent=workflowAgent(n.agentId);if(!agent)return;if(!catalogGeneric(state.workflow))switchView('agents');openAgentWizard(agent,2)};
  const openBoundValidation=$('#openBoundAgentValidation');if(openBoundValidation)openBoundValidation.onclick=()=>{const agent=workflowAgent(n.agentId);if(!agent)return;if(!catalogGeneric(state.workflow))switchView('agents');openAgentWizard(agent,3)};

  host.querySelectorAll('[data-fail]').forEach(b=>b.onclick=()=>{
    if(b.dataset.fail==='fail'){state.flowWantReject=false;if(!setRejectTo(n.id,'')&&n.onFailure==='reject'){n.onFailure='fail';dirty()}renderProperties();return}
    state.flowWantReject=true;renderProperties();host.querySelector('#rejectTarget')?.focus();
  });
  const reject=$('#rejectTarget');if(reject)reject.onchange=e=>{state.flowWantReject=null;setRejectTo(n.id,e.target.value)};
  const openScriptBtn=$('#openScriptNodeEditor');
  const previewScriptBtn=$('#previewScriptNodeEditor');
  const triggerScriptEditor=()=>{
    const lang=n.scriptLanguage==='python'?'python':'shell';
    openCodeEditorModal({
      title:`步骤脚本 · ${n.name||'脚本节点'}`,
      subtitle:`节点执行脚本 (${lang==='python'?'Python 3':'Shell'})`,
      language:lang,
      value:n.script||'',
      onSave:(newVal, newLang)=>{
        flowHistory.record();
        n.script=newVal;
        if(newLang==='python'||newLang==='shell')n.scriptLanguage=newLang;
        renderProperties();renderCanvas();
        dirty();
      }
    });
  };
  if(openScriptBtn) openScriptBtn.onclick=triggerScriptEditor;
  if(previewScriptBtn) previewScriptBtn.onclick=triggerScriptEditor;
}
function dirty(){
  state.workflowDirty=true;renderFlowHeader();flowViewport.renderMinimap();
  if($('#flowCheckPanel')?.hidden===false)setFlowView('check');
}
function markWorkflowClean(){state.workflowDirty=false;state.workflowSaved=clone(state.workflow);renderFlowHeader();rememberOpenWorkflow()}
async function discardWorkflow(){
  if(!state.workflowDirty||!state.workflowSaved)return;
  if(!(await afConfirm({title:'放弃修改',message:'放弃未保存的修改，恢复到上次保存？',danger:true,confirmText:'放弃修改'})))return;
  state.workflow=clone(state.workflowSaved);state.selectedNode=null;state.connectFrom=null;state.connectCursor=null;state.renamingNode=null;markWorkflowClean();flowHistory.clear();renderAll();toast('已取消修改');
}
async function saveWorkflow(){
  if(catalogGeneric(state.workflow)&&!isPlatformAdmin()){toast(flowReadOnlyReason());throw new Error('generic LOOP is read-only')}
  if(catalogForeign(state.workflow?.projectId)){toast(flowReadOnlyReason());throw new Error('shared LOOP is read-only')}
  if(state.workflow?.status==='archived'){toast(flowReadOnlyReason());throw new Error('archived LOOP is read-only')}
  if(!issueProjectWritable(state.workflow?.projectId)){
    const message=flowReadOnlyReason();
    toast(message);
    throw new Error(message);
  }
  if(state.workflow?.preview?.enabled&&workflowPreviewExecutor(state.workflow)&&state.workflow.preview.model===''){
    const workflow=state.workflow;
    await loadExecutorModelCatalogs();
    if(state.workflow!==workflow)throw new Error('LOOP 已切换，请重新保存');
    const executorId=workflowPreviewExecutor(workflow);
    if(executorConfigured(executorId)&&!workflow.preview.model){
      const model=defaultPreviewModel(executorId);
      if(!model){
        const message='请选择构建静态站点的模型';
        toast(message);
        throw new Error(message);
      }
      workflow.preview.model=model;
    }
  }
  const arranged=typeof arrangeBeforeCommit==='function'&&arrangeBeforeCommit();
  try{const saved=await api('/api/workflows',{method:'PUT',body:JSON.stringify(state.workflow)});state.workflow=clone(saved);const i=state.data.workflows.findIndex(w=>w.id===saved.id);if(i>=0)state.data.workflows[i]=clone(saved);else state.data.workflows.unshift(clone(saved));markWorkflowClean();renderWorkflowMeta();renderSOPCatalog();renderCanvas();renderProperties();toast('LOOP 草稿已保存');return saved}catch(e){if(arranged&&typeof dirty==='function')dirty();if(e.message.includes('revision conflict')){if(state.workflow?.id)void syncWorkflowFromServer(state.workflow.id,{applyIfClean:false});toast('保存冲突：其他人已更新该 LOOP，请重新选择后合并')}else toast(e.message);throw e}}
function sopSandboxChoices(){
  return (state.data.sandboxes||[]).filter(s=>s.id&&catalogVisible(s.projectId,s.shared));
}
function sopSandboxOptions(choices=sopSandboxChoices()){
  return [{id:SOP_AUTO_SANDBOX,name:sopAutoSandboxLabel()},...choices];
}
function sopSandboxOptionsHTML(options){
  return options.map(s=>`<option value="${escapeHTML(s.id)}" data-i18n-skip>${escapeHTML(sopSandboxLabel(s))}${catalogForeign(s.projectId)?lfT(' · 共享',' · Shared'):''}</option>`).join('');
}
function defaultSOPSandbox(choices=sopSandboxChoices(),preferredId){
  return choices.find(s=>s.id===preferredId)||choices.find(s=>catalogOwned(s.projectId))||choices[0];
}
function syncSOPSandboxSelection(){
  const select=$('#sopCreateSandbox'),template=(state.data.workflows||[]).find(w=>w.id===state.sopTemplate);
  const choices=sopSandboxChoices(),sameSource=select.dataset.source===state.sopTemplate&&select.dataset.project===state.projectFilter;
  const options=choices.length?sopSandboxOptions(choices):[];
  const missingTemplateSandbox=!template?.autoSelectSandbox&&template?.sandboxProfileId&&!catalogGeneric(template)&&!choices.some(s=>s.id===template.sandboxProfileId);
  let selected;
  if(sameSource||template?.autoSelectSandbox)selected=options.find(s=>s.id===(sameSource?select.value:SOP_AUTO_SANDBOX));
  else if(!missingTemplateSandbox)selected=defaultSOPSandbox(choices,template?.sandboxProfileId);
  select.innerHTML=`<option value="">${escapeHTML(lfT('请选择运行沙箱','Select a sandbox','Chọn sandbox thực thi'))}</option>`+sopSandboxOptionsHTML(options);
  select.value=selected?.id||'';
  select.dataset.source=state.sopTemplate;select.dataset.project=state.projectFilter;
  select.disabled=!choices.length;
  select.onchange=()=>syncSOPSandboxSelection();
  $('#sopFinish').disabled=!selected;
  $('#sopSandboxHint').textContent=!choices.length
    ?lfT('当前项目没有可用的运行沙箱，请先配置或请管理员共享一个沙箱，再点击「刷新沙箱」。','No sandbox is available for this project. Configure one or ask an administrator to share one, then refresh sandboxes.','Dự án chưa có sandbox thực thi khả dụng. Hãy cấu hình hoặc nhờ quản trị viên chia sẻ sandbox, rồi chọn Làm mới sandbox.')
    :!selected&&missingTemplateSandbox?lfT('模板原有沙箱不可用，请重新选择运行沙箱。','The template sandbox is unavailable. Select a replacement sandbox.','Sandbox của mẫu không khả dụng. Hãy chọn sandbox thực thi khác.')
    :!selected?lfT('请选择运行沙箱。','Select a sandbox.')
    :selected.id===SOP_AUTO_SANDBOX?lfT('每次运行时按项目和任务选择沙箱。','Choose a sandbox for the project and task at run time.','Chọn sandbox thực thi. Chỉ chọn thực thi cục bộ khi bạn tin cậy tất cả tác vụ trong SOP này.')
    :lfT('选择此 LOOP 使用的运行环境，创建后仍可在流程设置中修改。','Choose the execution environment for this LOOP. You can change it in LOOP settings later.','Chọn môi trường thực thi cho SOP này. Có thể thay đổi trong cài đặt quy trình sau khi tạo.');
}
async function refreshSOPSandboxes(){
  const button=$('#sopRefreshSandboxes');button.disabled=true;
  try{
    state.data.sandboxes=await api('/api/sandboxes');
    // Empty installations can acquire a first sandbox without losing form input.
    const select=$('#sopCreateSandbox');
    if(!select.value)delete select.dataset.source;
    syncSOPSandboxSelection();
  }catch(err){toast(err.message)}finally{button.disabled=false}
}
function workflowDraftCreatedNotice(missing){
  const vi=window.lfLang?.()==='vi';
  const labels=(missing||[]).map(r=>vi?(window.LF_I18N_VI?.[r.label]||r.label):r.label);
  if(vi)return missing.length
    ?`Đã tạo bản nháp SOP; chưa cấu hình ${missing.length} điều kiện thực thi (${labels.join(', ')})`
    :'Đã tạo bản nháp SOP. Hãy tiếp tục thiết kế các bước.';
  return missing.length?`SOP 草稿已创建；${missing.length} 项运行依赖未配置（${labels.join('、')}）`:'SOP 草稿已创建，请继续设计节点';
}
function newWorkflow(){
  const sandbox=defaultSOPSandbox();
  if(!sandbox)return openSOPWizard();
  state.workflow={id:uid('sop'),name:'未命名 LOOP',version:1,revision:0,status:'draft',projectId:state.projectFilter||'',shared:false,owner:'',tags:[],description:'',sandboxProfileId:sandbox.id,nodes:[],edges:[]};state.selectedNode=null;rememberOpenWorkflow();renderAll();dirty();
}
function openSOPWizard(){
  if(!issueProjectWritable(state.projectFilter))return toast(lfT('此项目仅可查看','Read-only access to this project','Bạn chỉ có quyền xem dự án này'));
  const f=$('#sopCreateForm');f.reset();delete $('#sopCreateSandbox').dataset.source;
  const importFromChat=$('#sopImportFromChat');
  importFromChat.textContent=lfT('从对话导入 SOP','Import a SOP from a conversation');
  $('#sopImportFromChatHint').textContent=lfT('打开项目对话，在 SOP 附件旁选择「存为流程草稿」。','Open a project conversation and select “Save as workflow draft” next to the SOP attachment.');
  importFromChat.onclick=async()=>{
    if(['name','owner','description','tags'].some(field=>f.elements[field]?.value.trim())&&!await afConfirm({
      message:lfT('搜索会话会退出新建向导，并放弃当前填写的内容。','Searching conversations will discard the information entered in this wizard.'),
      confirmText:lfT('搜索会话','Search conversations'),
    }))return;
    $('#sopCreateModal').classList.remove('open');
    openNativeChatSearch();
  };
  $('#sopRefreshSandboxes').onclick=refreshSOPSandboxes;
  const generic=(state.data.workflows||[]).filter(w=>catalogGeneric(w));
  const recommended=(state.data.workflows||[]).filter(w=>!catalogGeneric(w)&&w.status!=='archived'&&['issue-fix-production','requirement-development-production'].includes(w.id));
  const fallback=(state.data.workflows||[]).find(w=>!catalogGeneric(w)&&w.status==='published');
  const choices=[...generic,...recommended,...(fallback&&!recommended.some(w=>w.id===fallback.id)?[fallback]:[])];
  state.sopTemplate=choices[0]?.id||'blank';
  $('#sopTemplateChoices').innerHTML=choices.map((w,index)=>`<label class="template-choice ${index===0?'active':''}">
    <input type="radio" name="template" value="${escapeHTML(w.id)}" ${index===0?'checked':''}>
    <span class="template-icon">${catalogGeneric(w)?'通':w.id.includes('issue')?'修':w.id.includes('requirement')?'需':'▤'}</span>
    <div>
      <b ${catalogGeneric(w)?'data-i18n-data':'data-i18n-skip'}>${escapeHTML(w.name)}</b>
      <p ${catalogGeneric(w)?'data-i18n-data':'data-i18n-skip'}>${escapeHTML(w.description||lfT('复制生产模板','Copy the production template'))}</p>
      <small>${catalogGeneric(w)?lfT('通用 · 所有项目可用 · ','General · Available to all projects · '):''}${lfT('推荐','Recommended')} · ${sopWizardStepCount(w.nodes?.length||0)}</small>
    </div>
  </label>`).join('')+`<label class="template-choice ${choices.length?'':'active'}"><input type="radio" name="template" value="blank" ${choices.length?'':'checked'}><span class="template-icon blank">＋</span><div><b>从空白开始</b><p>仅适合需要完全自定义的流程</p><small>高级方式 · 0 个节点</small></div></label>`;
  $('#sopTemplateChoices').querySelectorAll('input').forEach(input=>input.onchange=()=>{$$('#sopTemplateChoices .template-choice').forEach(x=>x.classList.toggle('active',x.contains(input)));state.sopTemplate=input.value;syncSOPSandboxSelection()});
  setSOPWizardStep(1);$('#sopCreateModal').classList.add('open');setTimeout(()=>f.elements.name.focus(),0)}
function setSOPWizardStep(step){
  const f=$('#sopCreateForm');
  syncSOPSandboxSelection();
  if(step>1&&state.sopWizardStep===1&&!f.elements.name.value.trim())return toast('先填写一个便于团队识别的流程名称');
  state.sopWizardStep=Math.max(1,Math.min(3,step));
  f.querySelectorAll('.wizard-pane').forEach(p=>p.classList.toggle('active',Number(p.dataset.step)===state.sopWizardStep));
  f.querySelectorAll('[data-step-target]').forEach(b=>b.classList.toggle('active',Number(b.dataset.stepTarget)<=state.sopWizardStep));
  $('#sopPrev').disabled=state.sopWizardStep===1;
  $('#sopNext').hidden=state.sopWizardStep===3;
  $('#sopNext').textContent=state.sopWizardStep===1?'选择流程模板':'查看创建摘要';
  $('#sopFinish').hidden=state.sopWizardStep===1;
  $('#sopFinish').textContent=state.sopWizardStep===2?'使用此模板创建':'创建并进入设计器';
  $('#sopStepHint').textContent=state.sopWizardStep===1?'填写基本信息即可开始':state.sopWizardStep===2?'选择最接近的模板，后续仍可修改':'确认后进入可视化设计器';
  if(state.sopWizardStep!==3)return;
  const template=state.data.workflows.find(w=>w.id===state.sopTemplate);
  const sandbox=sopSandboxOptions().find(s=>s.id===f.elements.sandboxProfileId.value);
  const templateName=catalogGeneric(template)?window.lfTranslateExact?.(template.name)??template.name:template?.name;
  const source=template
    ?lfT(`基于「${template.name}」`,`Based on “${templateName}”`)
    :lfT('空白流程','Blank LOOP');
  const dependencyCount=template?.edges?.length||0;
  const dependencies=lfT(`${dependencyCount} 条依赖`,`${dependencyCount} ${dependencyCount===1?'dependency':'dependencies'}`);
  $('#sopCreateSummary').innerHTML=`
    <div><span>流程名称</span><b data-i18n-skip>${escapeHTML(f.elements.name.value)}</b></div>
    <div><span>负责人</span><b data-i18n-skip>${escapeHTML(f.elements.owner.value||lfT('暂未指定','Not specified'))}</b></div>
    <div><span>创建方式</span><b data-i18n-skip>${escapeHTML(source)}</b></div>
    <div><span>${lfT('运行沙箱','Run sandbox')}</span><b data-i18n-skip>${escapeHTML(sopSandboxLabel(sandbox)||lfT('未选择','Not selected'))}</b></div>
    <div><span>初始结构</span><b>${sopWizardStepCount(template?.nodes?.length||0)} · ${dependencies}</b></div>`;
}
async function createSOPFromWizard(e){
  e.preventDefault();
  const f=e.currentTarget,template=(state.data.workflows||[]).find(w=>w.id===state.sopTemplate);
  const name=f.elements.name.value.trim(),description=f.elements.description.value.trim(),owner=f.elements.owner.value.trim(),tags=f.elements.tags.value.split(',').map(x=>x.trim()).filter(Boolean);
  const sandboxId=f.elements.sandboxProfileId.value;
  if(!sopSandboxOptions().some(s=>s.id===sandboxId)){
    syncSOPSandboxSelection();
    return toast($('#sopSandboxHint').textContent);
  }
  try{
    let saved;
    if(catalogGeneric(template)){
      // A generic template brings its own roles, so it must be adopted through
      // the clone endpoint instead of being written as a bare workflow.
      if(!state.projectFilter)return toast('请先在顶部选择一个项目');
      const request={id:uid('sop'),name,owner,projectId:state.projectFilter};
      setSOPSandboxChoice(request,sandboxId);
      saved=await api(`/api/workflows/${encodeURIComponent(template.id)}/clone`,{method:'POST',body:JSON.stringify(request)});
      if(description||owner||tags.length){
        const inherited=(saved.tags||[]).filter(tag=>tag.startsWith('generic-source:'));
        saved=await api('/api/workflows',{method:'PUT',body:JSON.stringify({...saved,name,description:description||saved.description,owner:owner||saved.owner,tags:tags.length?[...tags,...inherited]:saved.tags})});
      }
    }else{
      const workflow=template?clone(template):{nodes:[],edges:[]};
      Object.assign(workflow,{id:uid('sop'),name,description,owner,tags,status:'draft',version:1,revision:0,projectId:state.projectFilter||'',shared:false});
      setSOPSandboxChoice(workflow,sandboxId);
      delete workflow.createdAt;delete workflow.updatedAt;
      saved=await api('/api/workflows',{method:'PUT',body:JSON.stringify(workflow)});
    }
    const generic=catalogGeneric(template);
    if(generic)prepareWorkflowCopy(saved,true);
    else state.data.workflows.unshift(saved);
    state.workflow=clone(saved);state.selectedNode=null;markWorkflowClean();
    $('#sopCreateModal').classList.remove('open');renderAll();switchView('flow');
    if(generic)notifyWorkflowCopy(await reloadCopiedWorkflowRoles(saved),saved);
    else toast('LOOP 草稿已创建，请继续设计节点','ok');
  }catch(err){
    toast(/sandbox profile.*not found/i.test(err.message)
      ?lfT('所选运行沙箱已不可用，请点击「刷新沙箱」后重新选择。','The selected sandbox is no longer available. Refresh sandboxes and select another one.','Sandbox đã chọn không còn khả dụng. Hãy làm mới danh sách sandbox rồi chọn lại.')
      :err.message);
  }}
async function cloneWorkflow(id){
  const src=id?(state.data.workflows||[]).find(w=>w.id===id):state.workflow;
  if(!src?.id)return toast('先选择一条 LOOP');
  const projectId=state.projectFilter;
  if(!projectId)return toast(lfT('请先在顶部选择目标项目','Select the destination project at the top of the page first'));
  if(!issueProjectWritable(projectId))return toast(lfT('此项目仅可查看','Read-only access to this project','Bạn chỉ có quyền xem dự án này'));
  const project=(state.data.projects||[]).find(item=>item.id===projectId);
  const destination=project?.name||projectId;
  const name=await afPrompt({
    title:lfT('复制 LOOP','Copy LOOP'),
    message:lfT(`副本将保存到「${destination}」，仅该项目可见，可以独立编辑。请输入副本名称。`,`This creates an independently editable copy visible to the “${destination}” project. Enter a name for the copy.`, `Bản sao sẽ được lưu vào “${destination}”, chỉ hiển thị trong dự án này và có thể chỉnh sửa độc lập. Nhập tên bản sao.`),
    messageData:true,
    defaultValue:`${src.name} - ${lfT('副本','copy')}`
  });
  if(!name)return;
  const owner=await afPrompt({title:lfT('LOOP 负责人','LOOP maintainer'),message:lfT('请输入负责人（可留空）','Enter a maintainer (optional)'),defaultValue:src.owner||''});
  if(owner===null)return;
  try{
    const copied=await api(`/api/workflows/${encodeURIComponent(src.id)}/clone`,{method:'POST',body:JSON.stringify({id:uid('sop'),name,owner:owner||'',projectId})});
    prepareWorkflowCopy(copied,catalogGeneric(src));
    state.workflow=clone(copied);state.selectedNode=null;state.sopScope='project';markWorkflowClean();renderAll();
    switchView('flow');
    notifyWorkflowCopy(await reloadCopiedWorkflowRoles(copied),copied);
  }catch(e){toast(e.message)}
}

async function deleteWorkflow(id){
  const w=(state.data.workflows||[]).find(x=>x.id===id);
  if(!w)return toast('LOOP 不存在或已删除');
  if(!await afConfirm({title:'删除 LOOP 确认',messageLocalized:globalThis.window?.lfLang?.()==='vi',message:globalThis.window?.lfLang?.()==='vi'?`Xóa LOOP “${w.name}”? Không thể hoàn tác. Hồ sơ lượt chạy liên quan vẫn được giữ nhưng định nghĩa quy trình sẽ bị xóa.`:`确认删除 LOOP「${w.name}」？此操作不可恢复，关联的运行记录会保留但流程定义将移除。`,confirmText:'确认删除',isDanger:true}))return;
  try{
    await api(`/api/workflows/${encodeURIComponent(id)}`,{method:'DELETE'});
    state.data.workflows=state.data.workflows.filter(x=>x.id!==id);
    if(state.workflow?.id===id){state.workflow=null;state.selectedNode=null;markWorkflowClean()}
    renderSOPCatalog();renderWorkflowMeta();
    toast('LOOP 已删除')
  }catch(e){toast(e.message||'删除失败')}}
async function publishWorkflow(){
  if(workflowPublishing||!workflowNeedsPublish())return;
  if(flowReadOnly())return toast(flowReadOnlyReason());
  workflowPublishing=true;renderFlowHeader();
  let arranged=false;
  const id=state.workflow.id;
  try{
    arranged=typeof arrangeBeforeCommit==='function'&&arrangeBeforeCommit();
    if(state.workflowDirty||!state.workflow.revision||arranged)await saveWorkflow();
    const published=await api(`/api/workflows/${encodeURIComponent(id)}/publish`,{method:'POST',body:'{}'});
    const i=state.data.workflows.findIndex(w=>w.id===published.id);if(i>=0)state.data.workflows[i]=clone(published);
    if(state.workflow?.id===id){state.workflow=clone(published);markWorkflowClean();renderWorkflowMeta();renderCanvas()}
    renderSOPCatalog();toast(`已发布 v${published.version}`);
  }catch(e){if(arranged&&state.workflow?.id===id&&!state.workflowDirty&&typeof dirty==='function')dirty();if(!e.message.includes('revision conflict'))toast(e.message)}
  finally{workflowPublishing=false;renderFlowHeader()}
}
