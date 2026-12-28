function reqIcon(name,size=13){
  return `<svg class="agent-icon harness-icon" data-icon="${name}" width="${size}" height="${size}" aria-hidden="true"></svg>`;
}
function hydrateReqIcons(root){
  if(root)window.AgentFlowHarnessIcons?.hydrate?.(root);
}
function reqDescription(){
  return ($('#chatInput')?.value||'').trim();
}
function reqTitle(){
  return ($('#reqTitle')?.value||'').trim();
}
const reqAttachments=[];

function setReqPreview(show){
  const preview=$('#reqMarkdownPreview');
  if(!preview)return;
  preview.hidden=!show;
  $('#chatInput').hidden=show;
  $('#reqPreviewToggle').setAttribute('aria-pressed',String(show));
  if(show){
    preview.innerHTML=renderRequirementMarkdown(reqDescription())||`<p class="req-preview-empty">${typeof lfT==='function'?lfT('暂无文字描述','Nothing to preview yet'):'暂无文字描述'}</p>`;
    if(typeof enhanceMarkdownHtmlBlocks==='function')enhanceMarkdownHtmlBlocks(preview);
  }else preview.replaceChildren();
}
function renderReqAttachments(){
  const list=$('#reqImages');
  if(!list)return;
  if(typeof renderReqAttachmentTray==='function'){
    renderReqAttachmentTray(list,reqAttachments,{
      disabled:requirementComposerBusy(),
      onRemove:index=>{
        if(requirementComposerBusy())return;
        const removed=reqAttachments.splice(index,1)[0];
        if(removed?.url)URL.revokeObjectURL(removed.url);
        renderReqAttachments();
        renderReqFooter();
        const next=list.querySelectorAll('[data-remove-att]');
        (next[index]||next[index-1]||($('#chatInput').hidden?$('#reqPreviewToggle'):$('#chatInput'))).focus();
      },
      onInsertMarkdown:async item=>{
        if(requirementComposerBusy())return;
        try{
          const text=(await resolveReqAssetText(item)).trim();
          if(!text)return toast('该 Markdown 文件没有文字内容');
          const input=$('#chatInput');
          if(!input)return;
          const cur=input.value.trim();
          input.value=cur?`${cur}\n\n${text}`:text;
          if(!$('#reqMarkdownPreview')?.hidden)setReqPreview(true);
          onReqDescriptionInput();
          toast(`已将 ${item.name} 填入需求描述`,'ok');
        }catch(err){toast('读取 Markdown 失败：'+(err?.message||''),'err')}
      },
    });
    return;
  }
  list.hidden=!reqAttachments.length;
}
function addReqAttachments(files){
  if(requirementComposerBusy())return;
  const {accepted,error}=validateReqAttachmentAddition(reqAttachments,files);
  if(accepted.length){
    reqAttachments.push(...accepted);
    renderReqAttachments();
    onReqDescriptionInput();
  }
  if(error)toast(error,'err');
}
function bindReqComposerDropzone(){
  const box=$('#reqChatComposer');
  if(!box||box.dataset.dropBound==='1')return;
  box.dataset.dropBound='1';
  let dragDepth=0;
  const hasFiles=e=>Array.from(e.dataTransfer?.types||[]).includes('Files');
  box.addEventListener('dragenter',e=>{
    if(!hasFiles(e)||requirementComposerBusy())return;
    e.preventDefault();
    dragDepth++;
    box.classList.add('is-dragover');
  });
  box.addEventListener('dragover',e=>{
    if(!hasFiles(e)||requirementComposerBusy())return;
    e.preventDefault();
    if(e.dataTransfer)e.dataTransfer.dropEffect='copy';
  });
  box.addEventListener('dragleave',e=>{
    if(!hasFiles(e))return;
    dragDepth=Math.max(0,dragDepth-1);
    if(dragDepth===0)box.classList.remove('is-dragover');
  });
  box.addEventListener('drop',e=>{
    if(!hasFiles(e))return;
    e.preventDefault();
    dragDepth=0;
    box.classList.remove('is-dragover');
    if(requirementComposerBusy())return;
    const files=Array.from(e.dataTransfer?.files||[]);
    if(files.length)addReqAttachments(files);
  });
}
function onReqDescriptionPaste(event){
  const clipboard=event.clipboardData;
  if(!clipboard||requirementComposerBusy())return;
  const files=Array.from(clipboard.files||[]);
  const picked=(files.length?files:Array.from(clipboard.items||[]).filter(item=>item.kind==='file').map(item=>item.getAsFile())).filter(Boolean);
  if(!picked.length)return;
  event.preventDefault();
  const text=clipboard.getData('text/plain');
  const input=event.currentTarget;
  if(text)input.setRangeText(text,input.selectionStart,input.selectionEnd,'end');
  addReqAttachments(picked);
}
function trackerMCPMatchesKind(server,kind){
  const market=String(server?.marketId||'').toLowerCase();
  if(kind==='tapd')return market==='70'||market==='tapd'||market==='tapd-delivery'||/tapd/i.test(`${server?.id||''} ${server?.name||''} ${server?.url||''}`);
  if(kind==='gongfeng')return market==='gongfeng'||market==='gongfeng-delivery'||/gongfeng/i.test(`${server?.id||''} ${server?.name||''} ${server?.url||''}`);
  return false;
}
function projectTrackerMCP(project,kind){
  if(!project?.id)return null;
  return (state.data.mcpServers||[]).find(server=>server.scope==='project'&&server.projectId===project.id&&trackerMCPMatchesKind(server,kind))||null;
}
function mcpHasAuthorization(server){
  return Object.keys(server?.headers||{}).some(key=>key.toLowerCase()==='authorization'&&String(server.headers[key]||'').trim());
}
function projectTAPDReady(project){
  project=project||currentProject();
  if(!project)return false;
  if(!(project.tapdWorkspaceId||'').trim()||!(project.tapdIterationId||'').trim())return false;
  // Tracker sync resolves a project-scoped MCP asset and requires its
  // Authorization header. A platform URL alone (or another project's MCP) is
  // not enough, so do not present the project as ready in that case.
  const server=projectTrackerMCP(project,'tapd');
  if(!server||!mcpHasAuthorization(server))return false;
  const url=(server.url||'').trim()||String(state.data.syncConfig?.tapdMcpUrl||'').trim();
  return !!url;
}
function issueCanPushTAPD(issue){
  if(!issue||trackerRefOf(issue)||(issue.tapdId||'').trim())return false;
  return projectTAPDReady((state.data.projects||[]).find(p=>p.id===issue.projectId)||currentProject());
}
function reqProjectRepositories(){
  const project=currentProject();
  return (state.data.repositories||[]).filter(r=>r.projectId===project?.id);
}
function fillReqRepository(){
  const host=$('#reqRepository');
  if(!host)return;
  // 默认全选项目下所有仓库
  host.dataset.ids=JSON.stringify(reqProjectRepositories().map(r=>r.id));
  renderReqRepositoryPicker();
}
function selectedReqRepositoryIds(){
  const host=$('#reqRepository');
  if(host){
    try{
      const ids=JSON.parse(host.dataset.ids||'[]');
      if(Array.isArray(ids))return ids;
    }catch{}
  }
  const def=currentProject()?.defaultRepositoryId;
  return def?[def]:[];
}
function selectedReqRepositoryId(){
  return selectedReqRepositoryIds()[0]||'';
}
function fillReqWorkflow(preferred){
  const select=$('#reqWorkflow');
  if(!select)return;
  const opts=runnableWorkflowOptions();
  const preferredId=String(preferred||select.value||'').trim();
  const fallback=defaultSOPForIssue({projectId:state.projectFilter,kind:'requirement'});
  const selected=opts.some(w=>w.id===preferredId)?preferredId:(opts.some(w=>w.id===fallback)?fallback:(opts[0]?.id||''));
  select.innerHTML=opts.map(w=>`<option value="${escapeHTML(w.id)}" ${w.id===selected?'selected':''} data-i18n-skip>${escapeHTML(w.name)}</option>`).join('')||'<option value="">暂无可选 LOOP</option>';
  if(selected)select.value=selected;
  window.enhanceSelect?.(select)?.refresh?.();
}
function renderReqWorkflowPreview(){
  const preview=$('#reqWorkflowPreview');
  if(!preview)return;
  const id=selectedReqWorkflowId();
  const workflow=(state.data?.workflows||[]).find(item=>item.id===id);
  preview.hidden=!workflow;
  const host=preview.querySelector('[data-req-workflow-content]');
  if(!workflow||!preview.open){
    host.replaceChildren();
    return;
  }
  const repositories=reqProjectRepositories(),selected=selectedReqRepositoryIds();
  const checks=selected.length?selected:[''];
  const artifacts=sopDeclaredArtifacts(workflow);
  host.innerHTML=`<h3>${lfT('流程步骤','Workflow steps')}</h3>${workflowStepsHTML(workflow)}
    <h3>${lfT('已声明产物','Declared artifacts')}</h3>
    ${artifacts.length?`<ul>${artifacts.map(({name})=>`<li>${escapeHTML(name)}</li>`).join('')}</ul>`:`<p>${lfT('所选流程没有显式声明产物。','This workflow has no declared artifacts.')}</p>`}
    ${checks.map(()=>'<div class="sop-readiness req-workflow-check" data-req-workflow-check></div>').join('')}`;
  host.querySelectorAll('[data-req-workflow-check]').forEach((check,index)=>{
    const repositoryId=checks[index];
    const repo=repositories.find(item=>item.id===repositoryId);
    const heading=checks.length>1?lfT(`运行条件 · ${repo?.name||repositoryId}`,`Run requirements · ${repo?.name||repositoryId}`):undefined;
    void renderWorkflowStartPreflight(check,workflow,{projectId:state.projectFilter,repositoryId,hideSteps:true,heading});
  });
}
// Parent and prerequisites of the new requirement. Nothing sits below a new
// requirement yet, so only the chosen parent and its ancestors leave the
// prerequisites: waiting on one of them always forms a cycle.
// Requirements the wizard knows apart from the list: a parent opened from
// its own link before the list loaded.
let reqParentDetail=null;
function reqProjectIssues(){
  const projectId=currentProject()?.id;
  const list=(state.data.issues||[]).filter(x=>x.projectId===projectId);
  if(reqParentDetail?.projectId===projectId&&!list.some(issue=>issue.id===reqParentDetail.id))list.push(reqParentDetail);
  return list.sort((a,b)=>(a.number||0)-(b.number||0));
}
function selectedReqParentId(){
  return $('#reqParent')?.value||'';
}
function selectedReqDependsOn(){
  const box=$('#reqDependsOn');
  return box?[...box.querySelectorAll('input[type="checkbox"]:checked')].map(input=>input.value):[];
}
function selectedReqAutoDispatch(){
  return reqUsesSOP()&&!!$('#reqAutoDispatch')?.checked;
}
function renderReqBreakdown({parentId,dependsOn,autoDispatch}={}){
  const select=$('#reqParent'),box=$('#reqDependsOn');
  if(!select||!box)return;
  const parent=parentId===undefined?select.value:parentId;
  const deps=new Set(dependsOn===undefined?selectedReqDependsOn():dependsOn);
  // A chosen ID that is not in the list yet (a restored draft before the
  // list loads) stays chosen under a placeholder; the list re-renders it.
  const listed=reqProjectIssues(),known=new Set(listed.map(x=>x.id));
  const missing=id=>({id,missing:true});
  const all=[...listed,...[parent,...deps].filter(id=>id&&!known.has(id)).filter((id,i,a)=>a.indexOf(id)===i).map(missing)];
  const label=x=>x.missing?lfT(`需求 ${x.id}（列表加载中或已删除）`,`Requirement ${x.id} (loading or deleted)`):`${issueKeyLabel(x)} ${x.title||''}`;
  select.innerHTML=`<option value="">${escapeHTML(lfT('无（独立需求）','None (standalone)'))}</option>`+all.filter(x=>!x.missing||x.id===parent).map(x=>`<option value="${escapeHTML(x.id)}" data-i18n-skip>${escapeHTML(label(x))}</option>`).join('');
  select.value=all.some(x=>x.id===parent)?parent:'';
  window.enhanceSelect?.(select)?.refresh?.();
  const above=new Set();
  for(let up=all.find(x=>x.id===select.value);up&&!above.has(up.id);up=all.find(x=>x.id===up.parentId))above.add(up.id);
  const candidates=all.filter(x=>!above.has(x.id)&&(!x.missing||deps.has(x.id)));
  box.innerHTML=candidates.length?candidates.map(x=>`<label class="repo-check" title="${escapeHTML(label(x))}"><input type="checkbox" value="${escapeHTML(x.id)}"${deps.has(x.id)?' checked':''}><span data-i18n-skip>${escapeHTML(label(x))}</span><small>${escapeHTML(x.missing?'':issueStatusLabel(x.status||'backlog'))}</small></label>`).join(''):`<p class="muted">${escapeHTML(lfT('当前项目还没有其他需求','This project has no other requirements yet'))}</p>`;
  const auto=$('#reqAutoDispatch');
  if(auto&&autoDispatch!==undefined)auto.checked=!!autoDispatch;
  select.onchange=()=>{renderReqBreakdown();persistRequirementComposer()};
  box.onchange=()=>{renderReqBreakdownSummary();persistRequirementComposer()};
  if(auto)auto.onchange=()=>{renderReqBreakdownSummary();persistRequirementComposer()};
  renderReqBreakdownSummary();
}
// The collapsed section still says what is set, so a parent chosen from the
// parent's detail page stays visible.
function renderReqBreakdownSummary(){
  const row=$('#reqAutoDispatchRow');
  if(row)row.hidden=!reqUsesSOP();
  const summary=$('#reqBreakdownSummary');
  if(!summary)return;
  const parentId=selectedReqParentId(),parent=reqProjectIssues().find(x=>x.id===parentId);
  const deps=selectedReqDependsOn().length;
  const parts=[];
  if(parentId)parts.push(lfT(`父需求 ${parent?issueKeyLabel(parent):parentId}`,`Parent ${parent?issueKeyLabel(parent):parentId}`));
  if(deps)parts.push(lfT(`前置 ${deps} 个`,`${deps} prerequisite${deps>1?'s':''}`));
  // The start waits on this requirement's own prerequisites and children,
  // never on its parent.
  if(selectedReqAutoDispatch())parts.push(deps?lfT('前置和子需求完成后自动启动','Starts once its prerequisites and children finish'):lfT('子需求完成后自动启动','Starts once its children finish'));
  summary.textContent=parts.join(' · ');
}
// Only set fields are sent, so a standalone requirement posts what it did
// before the breakdown section existed.
// The issue list arrived or changed while the wizard is open: re-render the
// choices, keeping what is chosen (placeholders resolve to their titles).
function refreshReqBreakdown(){
  if(!requirementComposerOpen())return;
  renderReqBreakdown();
}
function reqBreakdownPayload(){
  const out={},parentId=selectedReqParentId(),dependsOn=selectedReqDependsOn();
  if(parentId)out.parentId=parentId;
  if(dependsOn.length)out.dependsOn=dependsOn;
  if(selectedReqAutoDispatch())out.autoDispatch=true;
  return out;
}
function reqUsesSOP(){
  return state.reqDelivery!=='none'&&runnableWorkflowOptions().length>0;
}
function renderReqDelivery(){
  const hasSOP=runnableWorkflowOptions().length>0;
  const delivery=reqUsesSOP()?'sop':'none';
  $$('#reqDelivery [data-req-delivery]').forEach(btn=>{
    const on=btn.dataset.reqDelivery===delivery;
    btn.classList.toggle('is-on',on);
    btn.setAttribute('aria-checked',String(on));
    const ind=btn.querySelector('.req-choice-ind');
    if(ind)ind.innerHTML=on?reqIcon('check',11):'';
    if(btn.dataset.reqDelivery==='sop'){
      btn.disabled=!hasSOP;
      btn.classList.toggle('is-unavailable',!hasSOP);
    }
  });
  const hint=$('#reqDeliverySOPHint');
  if(hint)hint.textContent=hasSOP?'按选定的 LOOP 流程跑，可手动或定时触发':'当前项目还没有可运行的 LOOP';
  const field=$('#reqWorkflowField');
  if(field)field.hidden=delivery!=='sop';
  renderReqWorkflowPreview();
  renderReqBreakdownSummary();
  hydrateReqIcons($('#reqDelivery'));
}
function setReqDelivery(delivery){
  if(delivery==='sop'&&!runnableWorkflowOptions().length)return;
  state.reqDelivery=delivery==='none'?'none':'sop';
  renderReqDelivery();
  renderReqFooter();
  persistRequirementComposer();
}
function selectedReqWorkflowId(){
  return reqUsesSOP()?($('#reqWorkflow')?.value.trim()||''):'';
}
function selectedReqPlaybookId(){
  const wf=selectedReqWorkflowId();
  const books=projectPlaybooks(currentProject());
  const hit=books.find(b=>(b.bindings||[]).some(x=>x.workflowId===wf));
  return hit?.id||'';
}
function setReqRepositoryIds(ids){
  const host=$('#reqRepository');
  if(!host)return;
  const known=new Set(reqProjectRepositories().map(r=>r.id));
  host.dataset.ids=JSON.stringify([...new Set((ids||[]).filter(id=>known.has(id)))]);
  renderReqRepositoryPicker();
  renderReqWorkflowPreview();
  persistRequirementComposer();
}
function renderReqRepositoryPicker(){
  const host=$('#reqRepository');
  if(!host)return;
  const project=currentProject();
  const repos=reqProjectRepositories();
  let selected=[];
  try{selected=JSON.parse(host.dataset.ids||'[]')}catch{selected=[]}
  const chosen=new Set(selected);
  const leftover=repos.filter(r=>!chosen.has(r.id));
  const removable=selected.length>1;
  const tags=selected.map(id=>{
    const name=escapeHTML(repos.find(item=>item.id===id)?.name||id);
    const def=id===project?.defaultRepositoryId?'<span class="req-chip-def">默认</span>':'';
    if(!removable)return `<span class="repo-picker-tag is-single">${name}${def}</span>`;
    return `<span class="repo-picker-tag">${name}${def}<button type="button" data-remove-req-repo="${escapeHTML(id)}" aria-label="移除 ${name}">×</button></span>`;
  }).join('');
  const empty=!repos.length?'<span class="req-help">未绑定仓库</span>':(!selected.length?'<span class="req-help">未选择仓库</span>':'');
  const add=leftover.length?`<select class="repo-picker-select" aria-label="添加仓库"><option value="">＋ 添加仓库</option>${leftover.map(r=>`<option value="${escapeHTML(r.id)}" data-i18n-skip>${escapeHTML(r.name)}</option>`).join('')}</select>`:'';
  host.innerHTML=`<div class="repo-picker-field">${tags}${empty}${add}</div>`;
  host.querySelectorAll('[data-remove-req-repo]').forEach(b=>b.onclick=e=>{
    e.stopPropagation?.();
    setReqRepositoryIds(selected.filter(id=>id!==b.dataset.removeReqRepo));
  });
  const sel=host.querySelector('select');
  if(sel)sel.onchange=()=>{
    if(!sel.value)return;
    setReqRepositoryIds([...selected,sel.value]);
  };
  syncReqBaseBranch();
  renderReqRepoChip();
}
// 分支规则沿用 updateIssueBaseBranchInput；弹窗里把长说明收进悬浮提示，只在多仓时留一行短提示。
function syncReqBaseBranch(){
  const input=$('#reqBaseBranch'),hint=$('#reqBaseBranchHint');
  updateIssueBaseBranchInput(input,hint,selectedReqRepositoryIds());
  if(!input||!hint)return;
  input.title=hint.textContent||'';
  hint.textContent=input.disabled?'只选一个仓库时可指定分支，否则从各自主分支新建':'';
  hint.hidden=!hint.textContent;
}
function selectedReqBaseBranch(){
  return selectedReqRepositoryIds().length===1?($('#reqBaseBranch')?.value.trim()||''):'';
}
function reqRepoNames(ids){
  const repos=reqProjectRepositories();
  const names=(ids||[]).map(id=>repos.find(r=>r.id===id)?.name||id);
  if(!names.length)return '未选择';
  const t=(zh,en)=>typeof lfT==='function'?lfT(zh,en):zh;
  return names.length===1?names[0]:t(`${names[0]} 等 ${names.length} 个`,`${names[0]} +${names.length-1}`);
}
function renderReqRepoChip(){
  const chip=$('#reqRepoChip');
  if(!chip)return;
  chip.hidden=!reqProjectRepositories().length;
  const label=$('#reqRepoChipLabel');
  if(!label)return;
  const branch=selectedReqBaseBranch();
  label.innerHTML=`仓库 <b>${escapeHTML(reqRepoNames(selectedReqRepositoryIds()))}</b>${branch?` · ${escapeHTML(branch)}`:''}`;
}
function toggleReqRepoPopover(open){
  const pop=$('#reqRepoPopover');
  if(!pop)return;
  const next=open===undefined?pop.hidden:!!open;
  pop.hidden=!next;
  $('#reqRepoChip')?.classList.toggle('is-open',next);
  $('#reqRepoChipToggle')?.setAttribute('aria-expanded',String(next));
}
function renderReqContext(){
  const host=$('#reqRepository');
  if(host){
    if(reqProjectRepositories().length)fillReqRepository();
    else{host.dataset.ids='[]';renderReqRepositoryPicker()}
  }
  renderReqRepoChip();
  fillReqWorkflow();
  renderReqDelivery();
}
function reqFooterNote(){
  return reqUsesSOP()?'建单后可在详情里触发 LOOP，也可以先去对话里把需求聊清楚':'不绑定 LOOP，定时任务也不会自动认领；以后想跑 LOOP 可在详情里选择';
}
function renderReqFooter(){
  const creating=!!state.reqCreating;
  const reason=reqTitle()||reqDescription()||reqAttachments.length?'':'请填写标题或描述';
  $('#reqTitle').readOnly=creating;
  $('#chatInput').readOnly=creating;
  if($('#reqAttachBtn'))$('#reqAttachBtn').disabled=creating;
  if($('#reqAddHtmlBtn'))$('#reqAddHtmlBtn').disabled=creating;
  $$('#reqImages button').forEach(button=>{button.disabled=creating});
  const create=$('#reqCreate'),chat=$('#reqCreateChat');
  if(create){
    create.disabled=creating||!!reason;
    create.title=reason;
    create.innerHTML=creating==='issue'
      ? `<span class="req-spin" aria-hidden="true"></span>${lfT('正在创建…','Creating…')}`
      : lfT('创建需求','Create requirement');
  }
  if(chat){
    chat.disabled=creating||!!reason;
    chat.title=reason||'建单后打开 AI 工作台，新对话里已 @ 这个需求';
    chat.innerHTML=creating==='chat'?'<span class="req-spin" aria-hidden="true"></span>正在创建…':`${reqIcon('chat')}创建并去对话澄清`;
  }
  const note=$('#reqComposerHint');
  if(note)note.textContent=reqFooterNote();
  hydrateReqIcons($('#reqFooter'));
}
function renderReqTarget(){
  const tapdReady=projectTAPDReady();
  if(state.reqTarget==='tapd'&&!tapdReady)state.reqTarget='local';
  const target=state.reqTarget||'local';
  $$('#reqTarget [data-req-target]').forEach(btn=>{
    const on=btn.dataset.reqTarget===target;
    btn.classList.toggle('is-on',on);
    btn.setAttribute('aria-checked',String(on));
    const ind=btn.querySelector('.req-choice-ind');
    if(ind)ind.innerHTML=on?reqIcon('check',11):'';
    if(btn.dataset.reqTarget==='tapd'){
      btn.disabled=!tapdReady;
      btn.hidden=!tapdReady;
      btn.classList.toggle('is-unavailable',!tapdReady);
    }
  });
  const field=$('#reqTarget')?.closest('.req-field');
  if(field)field.hidden=!tapdReady;
  const hint=$('#reqTargetTAPDHint');
  if(hint)hint.textContent=tapdReady?'先在平台建单，再同步到 TAPD':'未配置';
  hydrateReqIcons($('#reqTarget'));
}
function setReqTarget(target){
  if(target==='tapd'&&!projectTAPDReady())return;
  state.reqTarget=target==='tapd'?'tapd':'local';
  renderReqTarget();
  persistRequirementComposer();
}
function updateReqCharCount(){
  const count=$('#reqCharCount'),len=($('#chatInput')?.value||'').length;
  if(count)count.textContent=len?lfT(`${len} 字`,`${len} chars`):'';
}
function onReqDescriptionInput(){
  updateReqCharCount();
  renderReqFooter();
  persistRequirementComposer();
}
function onReqTitleInput(){
  renderReqFooter();
  persistRequirementComposer();
}
function onReqBaseBranchInput(){
  renderReqRepoChip();
  persistRequirementComposer();
}
function requirementComposerOpen(){
  return !!$('#requirementModal')?.classList.contains('open');
}
function requirementComposerBusy(){
  return !!state.reqCreating;
}
function requirementComposerDirty(){
  return requirementComposerBusy()||!!(reqTitle()||reqDescription()||reqAttachments.length);
}
function persistRequirementComposer(){
  const modal=$('#requirementModal');
  if(!modal)return;
  if(!requirementComposerOpen()&&!requirementComposerDirty()){
    try{sessionStorage.removeItem('agentflow.requirementComposer')}catch{}
    return;
  }
  const draft={
    open:requirementComposerOpen(),
    projectId:currentProject()?.id||'',
    title:$('#reqTitle')?.value||'',
    input:$('#chatInput')?.value||'',
    target:state.reqTarget||'local',
    delivery:reqUsesSOP()?'sop':'none',
    repoIds:selectedReqRepositoryIds(),
    baseBranch:selectedReqBaseBranch(),
    workflowId:selectedReqWorkflowId(),
    playbookId:selectedReqPlaybookId(),
    parentId:selectedReqParentId(),
    dependsOn:selectedReqDependsOn(),
    autoDispatch:!!$('#reqAutoDispatch')?.checked,
  };
  try{sessionStorage.setItem('agentflow.requirementComposer',JSON.stringify(draft))}catch{}
}
function clearRequirementComposer(){
  try{sessionStorage.removeItem('agentflow.requirementComposer')}catch{}
}
function resetRequirementComposer(){
  reqParentDetail=null;
  Object.assign(state,{reqCreating:'',reqTarget:'local',reqDelivery:'sop'});
  const preview=$('#reqWorkflowPreview');if(preview)preview.open=false;
  const breakdown=$('#reqBreakdown');if(breakdown)breakdown.open=false;
  ['#reqBaseBranch','#reqTitle','#chatInput'].forEach(id=>{const el=$(id);if(el)el.value=''});
  reqAttachments.splice(0).forEach(({url})=>{if(url)URL.revokeObjectURL(url)});
  renderReqAttachments();
  setReqPreview(false);
  renderReqContext();
  renderReqBreakdown({parentId:'',dependsOn:[],autoDispatch:false});
  renderReqTarget();
  updateReqCharCount();
  renderReqFooter();
}
function readRequirementComposerDraft(){
  try{
    const raw=JSON.parse(sessionStorage.getItem('agentflow.requirementComposer')||'');
    return raw&&typeof raw==='object'?raw:null;
  }catch{return null}
}
function applyRequirementComposerDraft(raw){
  state.reqTarget=raw.target==='tapd'?'tapd':'local';
  state.reqDelivery=raw.delivery==='none'?'none':'sop';
  renderReqContext();
  if(Array.isArray(raw.repoIds))setReqRepositoryIds(raw.repoIds);
  const baseBranch=$('#reqBaseBranch');if(baseBranch)baseBranch.value=baseBranch.disabled?'':(raw.baseBranch||'');
  renderReqRepoChip();
  fillReqWorkflow(raw.workflowId||raw.playbookId);
  renderReqDelivery();
  renderReqBreakdown({parentId:raw.parentId||'',dependsOn:Array.isArray(raw.dependsOn)?raw.dependsOn:[],autoDispatch:!!raw.autoDispatch});
  const breakdown=$('#reqBreakdown');if(breakdown&&(raw.parentId||raw.dependsOn?.length))breakdown.open=true;
  const title=$('#reqTitle');if(title)title.value=typeof raw.title==='string'?raw.title:'';
  const input=$('#chatInput');if(input)input.value=raw.input||'';
  renderReqTarget();
  updateReqCharCount();
  renderReqFooter();
}
function restoreRequirementComposer(){
  const raw=readRequirementComposerDraft();
  if(!raw?.open || (raw.projectId&&raw.projectId!==currentProject()?.id))return false;
  applyRequirementComposerDraft(raw);
  $('#requirementModal').classList.add('open');
  persistRequirementComposer();
  return true;
}
async function closeRequirementComposer(){
  if(requirementComposerBusy())return toast('正在建单，请稍候');
  $('#requirementModal').classList.remove('open');
  resetRequirementComposer();
  clearRequirementComposer();
}
// parentId (from a requirement's detail page) starts a child requirement:
// the breakdown section opens with that parent chosen. Click handlers pass an
// event, which carries no parentId.
function openRequirementWizard(options){
  if(!(state.data.projects||[]).length){switchView('projects');return toast('请先创建项目')}
  const parentId=typeof options?.parentId==='string'?options.parentId:'';
  if(requirementComposerOpen()){
    if(options?.parent)reqParentDetail=options.parent;
    if(parentId){renderReqBreakdown({parentId});$('#reqBreakdown').open=true;persistRequirementComposer()}
    setTimeout(()=>$('#chatInput')?.focus(),0);
    return;
  }
  resetRequirementComposer();
  clearRequirementComposer();
  reqParentDetail=options?.parent||null;
  if(parentId){
    renderReqBreakdown({parentId});
    const breakdown=$('#reqBreakdown');if(breakdown)breakdown.open=true;
  }
  $('#requirementModal').classList.add('open');
  persistRequirementComposer();
  setTimeout(()=>$('#reqTitle').focus(),0);
}
async function openChildRequirementWizard(parentId){
  // A detail opened from a link can arrive before the list.
  const detail=state.issueDetailData?.issue;
  const parent=(state.data.issues||[]).find(x=>x.id===parentId)||(detail?.id===parentId?detail:null);
  if(!parent)return toast(lfT('需求还在加载，请稍后再试','The requirement is still loading. Try again in a moment.'));
  if(parent.projectId&&parent.projectId!==currentProject()?.id&&!await selectProject(parent.projectId))return;
  closeIssueDrawer();
  openRequirementWizard({parentId,parent});
}
function parseClarifyPayload(data){
  if(data?.parsed && typeof data.parsed==='object') return normalizeClarifyParsed(data.parsed);
  const raw=typeof data?.result==='string'?data.result:(typeof data==='string'?data:JSON.stringify(data||{}));
  try{return normalizeClarifyParsed(JSON.parse(raw))}catch{}
  const start=raw.indexOf('{'), end=raw.lastIndexOf('}');
  if(start>=0&&end>start){try{return normalizeClarifyParsed(JSON.parse(raw.slice(start,end+1)))}catch{}}
  return {summary:'',questions:[],ready:false};
}
function normalizeClarifyParsed(parsed){
  const src=parsed&&typeof parsed==='object'?parsed:{};
  const questions=(Array.isArray(src.questions)?src.questions:[]).map((q,i)=>{
    if(typeof q==='string')return {id:`q${i+1}`,question:q,options:[]};
    const raw=Array.isArray(q?.options)?q.options:[];
    const recommended=raw.filter(o=>o&&typeof o==='object'&&o.recommended).map(clarifyOptionLabel).filter(Boolean);
    return {...q,question:String(q?.question||q?.prompt||''),options:clarifyQuestionOptions(q||{}),recommendedOptions:recommended.length?recommended:(q?.recommendedOptions||[])};
  }).filter(q=>q.question||(q.options||[]).length);
  return {...src, questions};
}
function clarifyToolLabel(tool){
  const name=String(tool||'').replace(/^mcp__agentflow_session__/,'');
  return ({Read:'读取',Grep:'搜索',Glob:'查找',MCP:'MCP',submit_clarification:'提交结论',submit_assistant_reply:'提交回复'})[name]||name||'操作';
}
function collectRequirementDraft(){
  const description=reqDescription();
  let first=(description.split('\n').map(l=>l.trim()).find(Boolean)||'').replace(/^#{1,6}\s+/,'');
  if(!first&&!reqTitle()&&reqAttachments.length){
    first=String(reqAttachments[0].name||'').replace(/\.[^.]+$/,'').trim();
  }
  return {title:Array.from(reqTitle()||first).slice(0,80).join(''),description};
}
function rememberIssue(saved, prevId){
  if(!saved||!saved.id)return saved;
  if(!state.data.issues)state.data.issues=[];
  const prev=String(prevId||'').trim();
  if(prev&&saved.id!==prev){
    const oldIdx=state.data.issues.findIndex(i=>i.id===prev);
    if(oldIdx>=0)state.data.issues.splice(oldIdx,1);
  }
  const idx=state.data.issues.findIndex(i=>i.id===saved.id);
  if(idx>=0)state.data.issues[idx]=saved;else state.data.issues.unshift(saved);
  invalidateIssueSnapshots();
  return saved;
}
async function pushExistingIssueToTAPD(issue){
  const updated=await api('/api/sync/create',{method:'POST',body:JSON.stringify({issueId:issue.id,target:'tapd'})});
  return rememberIssue(updated, issue.id);
}
async function pushIssueToTAPDFromDetail(issueId){
  if(!issueId)return;
  try{
    const current=(state.data.issues||[]).find(i=>i.id===issueId)||state.issueDetailData?.issue;
    if(!current)return toast('未找到工作项');
    if(!projectTAPDReady((state.data.projects||[]).find(p=>p.id===current.projectId)))return toast('当前项目未配置 TAPD，无法同步');
    const updated=await pushExistingIssueToTAPD(current);
    renderIssues();
    toast(lfT(`已在 TAPD 创建需求 ${updated.externalRef?.externalId||''}`,`Created requirement ${updated.externalRef?.externalId||''} in TAPD`),'ok');
    if(state.drawerOpen)openIssueDetail(updated.id);
  }catch(e){toast(e.message,'err')}
}
// createIssueFromChat 直接建单，不再在弹窗里澄清。mode 为 'chat' 时建单后打开
// AI 工作台的新对话，并 @ 这个需求，在对话里把需求聊清楚。
async function createIssueFromChat(target,mode){
  target=target||state.reqTarget||'local';
  const toChat=mode==='chat';
  if(target!=='local'&&target!=='tapd')return toast('请选择平台或 TAPD');
  const draft=collectRequirementDraft();
  if(!draft.title&&!draft.description&&!reqAttachments.length){$('#reqTitle')?.focus();return toast('请填写标题或描述')}
  if(target==='tapd'&&!projectTAPDReady())return toast('当前项目未配置 TAPD');
  if(state.reqCreating)return toast('正在建单，请勿重复点击');
  const useSOP=reqUsesSOP();
  const workflowId=selectedReqWorkflowId();
  if(useSOP&&!workflowId)return toast('请选择 LOOP，或改为不使用 LOOP');
  state.reqCreating=toChat?'chat':'issue';
  renderReqFooter();
  const project=currentProject();
  try{
    let body=JSON.stringify({
      projectId:project?.id,
      status:'backlog',
      kind:'requirement',
      sopMode:useSOP?'':'none',
      workflowId,
      playbookId:selectedReqPlaybookId(),
      repositoryId:selectedReqRepositoryId(),
      repositoryIds:selectedReqRepositoryIds(),
      baseBranch:selectedReqBaseBranch(),
      assigneeUserId:Number(state.currentUser?.id)||0,
      ...reqBreakdownPayload(),
      title:draft.title||'新工作项',
      description:draft.description,
      priority:'medium',
    });
    if(reqAttachments.length){
      const form=new FormData();
      form.append('issue',body);
      for(const {file,name} of reqAttachments)form.append('attachments',file,name||file.name||'attachment');
      body=form;
    }
    let issue=await api('/api/issues',{method:'POST',body});
    rememberIssue(issue);
    let syncError='';
    if(target==='tapd'){
      try{issue=await pushExistingIssueToTAPD(issue)}catch(err){syncError=err.message}
    }
    state.reqCreating='';
    clearRequirementComposer();
    $('#requirementModal').classList.remove('open');
    resetRequirementComposer();
    renderIssues();
    if(syncError)toast('已在平台建单，TAPD 同步失败：'+syncError,'err');
    else if(target==='tapd')toast(lfT(`已创建需求并同步 TAPD ${issue.externalRef?.externalId||''}`,`Requirement created and synced to TAPD ${issue.externalRef?.externalId||''}`),'ok');
    else toast(toChat?'已创建需求，在对话里继续澄清':(useSOP?'已在平台创建需求，可在详情里触发 LOOP':'已创建需求（不使用 LOOP）'),'ok');
    if(toChat)openIssueInChat(issue,{intent:'clarify'});
    else openIssueDetail(issue.id);
  }catch(err){toast(err.message,'err')}
  finally{state.reqCreating='';renderReqFooter()}
}
