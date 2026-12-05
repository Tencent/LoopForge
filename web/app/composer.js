function reqUIVI(){return typeof window!=='undefined'&&window.lfLang?.()==='vi'}
function reqUICopy(zh,vi){return reqUIVI()?vi:zh}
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
const reqImageTypes=new Set(['image/png','image/jpeg','image/webp','image/gif']);
const reqImages=[];

function setReqPreview(show){
  const preview=$('#reqMarkdownPreview');
  preview.hidden=!show;
  $('#chatInput').hidden=show;
  $('#reqPreviewToggle').setAttribute('aria-pressed',String(show));
  if(show)preview.innerHTML=renderRequirementMarkdown(reqDescription())||('<p class="req-preview-empty">' + escapeHTML(lfT('暂无文字描述','Nothing to preview yet','Chưa có mô tả bằng văn bản')) + '</p>');
  else preview.replaceChildren();
}
function renderReqImages(){
  const list=$('#reqImages');
  list.hidden=!reqImages.length;
  list.innerHTML=reqImages.map(({file,url},index)=>{
    const label=file.name||(typeof lfT==='function'?lfT('图片','Image','Ảnh'):'图片');
    const name=escapeHTML(label);
    const remove=escapeHTML(typeof lfT==='function'?lfT(`移除图片 ${file.name||'图片'}`,`Remove image ${file.name||'Image'}`,`Xóa ảnh ${file.name||'Ảnh'}`):`移除图片 ${file.name||'图片'}`);
    return `<li><img src="${escapeHTML(url)}" alt="${name}"><button type="button" data-remove-req-image="${index}" aria-label="${remove}" data-i18n-skip-attrs="aria-label">${reqIcon('close',12)}</button></li>`;
  }).join('');
  const buttons=list.querySelectorAll('[data-remove-req-image]');
  buttons.forEach((button,index)=>button.onclick=()=>{
    if(requirementComposerBusy())return;
    URL.revokeObjectURL(reqImages.splice(index,1)[0].url);
    renderReqImages();
    renderReqFooter();
    const next=list.querySelectorAll('[data-remove-req-image]');
    (next[index]||next[index-1]||($('#chatInput').hidden?$('#reqPreviewToggle'):$('#chatInput'))).focus();
  });
  hydrateReqIcons(list);
}
function onReqDescriptionPaste(event){
  const clipboard=event.clipboardData;
  if(!clipboard||requirementComposerBusy())return;
  const files=Array.from(clipboard.files||[]);
  const images=(files.length?files:Array.from(clipboard.items||[]).filter(item=>item.kind==='file').map(item=>item.getAsFile()))
    .filter(file=>file?.type.startsWith('image/'));
  if(!images.length)return;
  event.preventDefault();
  const text=clipboard.getData('text/plain');
  const input=event.currentTarget;
  if(text)input.setRangeText(text,input.selectionStart,input.selectionEnd,'end');
  let error='';
  let bytes=reqImages.reduce((total,{file})=>total+file.size,0);
  for(const file of images){
    if(!reqImageTypes.has(file.type)){error='图片格式须为 PNG、JPEG、WebP 或 GIF';continue}
    if(reqImages.length>=8){error='每条需求最多添加 8 张图片';break}
    if(!file.size||file.size>10*1024*1024||bytes+file.size>20*1024*1024){error='单张图片最多 10 MB，合计最多 20 MB';continue}
    reqImages.push({file,url:URL.createObjectURL(file)});
    bytes+=file.size;
  }
  renderReqImages();
  onReqDescriptionInput();
  if(error)toast(error,'err');
}
function projectTAPDReady(project){
  project=project||currentProject();
  if(!project)return false;
  if(!(project.tapdWorkspaceId||'').trim()||!(project.tapdIterationId||'').trim())return false;
  const cfg=state.data.syncConfig||{};
  if((cfg.tapdMcpUrl||'').trim())return true;
  return (state.data.mcpServers||[]).some(s=>{
    if(s.scope==='project'&&s.projectId&&s.projectId!==project.id)return false;
    const market=String(s.marketId||'');
    if(market==='70'||market==='tapd')return true;
    return /tapd/i.test(`${s.id||''} ${s.name||''} ${s.url||''}`);
  });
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
    <h3>${lfT('已声明产物','Declared artifacts', 'Sản phẩm đã khai báo')}</h3>
    ${artifacts.length?`<ul>${artifacts.map(({name})=>`<li>${escapeHTML(name)}</li>`).join('')}</ul>`:`<p>${lfT('所选流程没有显式声明产物。','This workflow has no declared artifacts.', 'Quy trình đã chọn chưa khai báo sản phẩm cụ thể.')}</p>`}
    ${checks.map(()=>'<div class="sop-readiness req-workflow-check" data-req-workflow-check></div>').join('')}`;
  host.querySelectorAll('[data-req-workflow-check]').forEach((check,index)=>{
    const repositoryId=checks[index];
    const repo=repositories.find(item=>item.id===repositoryId);
    const heading=checks.length>1?lfT(`运行条件 · ${repo?.name||repositoryId}`,`Run requirements · ${repo?.name||repositoryId}`, `Điều kiện chạy · ${repo?.name||repositoryId}`):undefined;
    void renderWorkflowStartPreflight(check,workflow,{projectId:state.projectFilter,repositoryId,hideSteps:true,heading});
  });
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
  hint.textContent=input.disabled?reqUICopy('只选一个仓库时可指定分支，否则从各自主分支新建','Chỉ một kho mã mới có thể chỉ định nhánh; nếu chọn nhiều, tạo nhánh mới từ nhánh chính của từng kho mã'):'';
  hint.hidden=!hint.textContent;
}
function selectedReqBaseBranch(){
  return selectedReqRepositoryIds().length===1?($('#reqBaseBranch')?.value.trim()||''):'';
}
function reqRepoNames(ids){
  const repos=reqProjectRepositories();
  const names=(ids||[]).map(id=>repos.find(r=>r.id===id)?.name||id);
  if(!names.length)return reqUICopy('未选择','Chưa chọn');
  return names.length===1?names[0]:reqUICopy(`${names[0]} 等 ${names.length} 个`,`${names[0]} và ${names.length-1} kho mã khác`);
}
function renderReqRepoChip(){
  const chip=$('#reqRepoChip');
  if(!chip)return;
  chip.hidden=!reqProjectRepositories().length;
  const label=$('#reqRepoChipLabel');
  if(!label)return;
  const branch=selectedReqBaseBranch();
  label.innerHTML=`${reqUICopy('仓库','Kho mã')} <b data-i18n-skip>${escapeHTML(reqRepoNames(selectedReqRepositoryIds()))}</b>${branch?` · <span data-i18n-skip>${escapeHTML(branch)}</span>`:''}`;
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
  const reason=reqTitle()||reqDescription()||reqImages.length?'':'请填写标题或描述';
  $('#reqTitle').readOnly=creating;
  $('#chatInput').readOnly=creating;
  $$('#reqImages button').forEach(button=>{button.disabled=creating});
  const create=$('#reqCreate'),chat=$('#reqCreateChat');
  if(create){
    create.disabled=creating||!!reason;
    create.title=reason;
    create.innerHTML=creating==='issue'?'<span class="req-spin" aria-hidden="true"></span>正在创建…':'创建需求';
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
  if(count)count.textContent=len?reqUICopy(`${len} 字`,`${len} ký tự`):'';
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
  return requirementComposerBusy()||!!(reqTitle()||reqDescription()||reqImages.length);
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
  };
  try{sessionStorage.setItem('agentflow.requirementComposer',JSON.stringify(draft))}catch{}
}
function clearRequirementComposer(){
  try{sessionStorage.removeItem('agentflow.requirementComposer')}catch{}
}
function resetRequirementComposer(){
  Object.assign(state,{reqCreating:'',reqTarget:'local',reqDelivery:'sop'});
  const preview=$('#reqWorkflowPreview');if(preview)preview.open=false;
  ['#reqBaseBranch','#reqTitle','#chatInput'].forEach(id=>{const el=$(id);if(el)el.value=''});
  reqImages.splice(0).forEach(({url})=>URL.revokeObjectURL(url));
  renderReqImages();
  setReqPreview(false);
  renderReqContext();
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
  const title=$('#reqTitle');if(title)title.value=typeof raw.title==='string'?raw.title:'';
  const input=$('#chatInput');if(input)input.value=raw.input||'';
  renderReqTarget();
  updateReqCharCount();
  renderReqFooter();
}
function restoreRequirementComposer(){
  const raw=readRequirementComposerDraft();
  if(!raw?.open)return false;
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
function openRequirementWizard(){
  if(!(state.data.projects||[]).length){switchView('projects');return toast('请先创建项目')}
  if(requirementComposerOpen()){
    setTimeout(()=>$('#chatInput')?.focus(),0);
    return;
  }
  resetRequirementComposer();
  clearRequirementComposer();
  $('#requirementModal').classList.add('open');
  persistRequirementComposer();
  setTimeout(()=>$('#reqTitle').focus(),0);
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
  const first=(description.split('\n').map(l=>l.trim()).find(Boolean)||'').replace(/^#{1,6}\s+/,'');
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
    const externalId=updated.externalRef?.externalId||'';
    toast(lfT(`已在 TAPD 创建需求 ${externalId}`,`Created TAPD requirement ${externalId}`,`Đã tạo yêu cầu TAPD ${externalId}`),'ok',2600,{data:true});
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
  if(!draft.title&&!draft.description&&!reqImages.length){$('#reqTitle')?.focus();return toast('请填写标题或描述')}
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
      title:draft.title||'新工作项',
      description:draft.description,
      priority:'medium',
    });
    if(reqImages.length){
      const form=new FormData();
      form.append('issue',body);
      for(const {file} of reqImages)form.append('images',file,file.name||'image');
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
    else if(target==='tapd')toast(window.lfLang?.()==='vi'?`Đã tạo yêu cầu và đồng bộ TAPD ${issue.externalRef?.externalId||''}`:`已创建需求并同步 TAPD ${issue.externalRef?.externalId||''}`,'ok',2600,window.lfLang?.()==='vi');
    else toast(toChat?'已创建需求，在对话里继续澄清':(useSOP?'已在平台创建需求，可在详情里触发 LOOP':'已创建需求（不使用 LOOP）'),'ok');
    if(toChat)openIssueInChat(issue,{intent:'clarify'});
    else openIssueDetail(issue.id);
  }catch(err){toast(err.message,'err')}
  finally{state.reqCreating='';renderReqFooter()}
}
