function setIssueView(view, rerender=true){
  state.issueView=view==='kanban'?'kanban':'table';
  localStorage.setItem('agentflow.issueView',state.issueView);
  $$('[data-issue-view]').forEach(b=>b.classList.toggle('active',b.dataset.issueView===state.issueView));
  if(rerender&&state.data)renderIssues();
}

function enhanceIssueFilters(){
  ['#issueStatusFilter','#issueAssigneeFilter','#issueRunFilter','#sourceFilter'].forEach(sel=>window.enhanceSelect?.($(sel)));
}

const issueFilterKeys=['issueStatusFilter','issueAssigneeFilter','issueRunFilter','sourceFilter'];
function captureIssueListSettings(){
  return {
    projectId:state.projectFilter,
    filters:Object.fromEntries(issueFilterKeys.map(key=>[key,state[key]||''])),
    query:state.issueQuery,
    search:$('#issueSearch')?.value||'',
    page:state.listPages?.issues||1,
    view:state.issueView
  };
}
function restoreIssueListSettings(snapshot){
  Object.assign(state,snapshot.filters,{issueQuery:snapshot.query});
  const search=$('#issueSearch');
  if(search)search.value=snapshot.search;
  state.listPages.issues=snapshot.page;
  setIssueView(snapshot.view,false);
  for(const key of issueFilterKeys){
    const select=$('#'+key);
    if(!select)continue;
    select.value=snapshot.filters[key];
    window.enhanceSelect?.(select)?.refresh?.();
  }
  renderIssues();
}
function clearIssueListFilters(){
  restoreIssueListSettings({
    filters:Object.fromEntries(issueFilterKeys.map(key=>[key,''])),
    query:'',search:'',page:1,view:state.issueView
  });
}

// Items keep the click handlers app.js assigns; the menu only adds open/close
// and keyboard behaviour around them.
function bindIssueHeadingMenu(){
  const trigger=$('#issueHeadingMore'),menu=$('#issueHeadingMenu');
  if(!trigger||!menu||trigger.dataset.menuBound)return;
  trigger.dataset.menuBound='1';
  const items=()=>[...menu.querySelectorAll('[role="menuitem"]')].filter(el=>!el.hidden&&!el.disabled);
  let open=false;
  const close=focusTrigger=>{
    if(!open)return;
    open=false;
    window.HuiSelect?.release(close);
    menu.classList.remove('is-open');
    menu.inert=true;
    trigger.setAttribute('aria-expanded','false');
    if(focusTrigger)trigger.focus();
  };
  const show=(focusLast=false)=>{
    if(open)return;
    window.HuiSelect?.claim(close);
    open=true;
    menu.inert=false;
    menu.classList.add('is-open');
    trigger.setAttribute('aria-expanded','true');
    const list=items();
    (focusLast?list[list.length-1]:list[0])?.focus();
  };
  trigger.addEventListener('click',e=>{e.stopPropagation();open?close(true):show()});
  trigger.addEventListener('keydown',e=>{
    if(e.key==='ArrowDown'||e.key==='ArrowUp'){e.preventDefault();show(e.key==='ArrowUp')}
  });
  menu.addEventListener('keydown',e=>{
    const list=items(),at=list.indexOf(document.activeElement);
    if(e.key==='Escape'){e.preventDefault();close(true)}
    else if(e.key==='Tab')close(false);
    else if(e.key==='ArrowDown'){e.preventDefault();list[(at+1)%list.length]?.focus()}
    else if(e.key==='ArrowUp'){e.preventDefault();list[(at-1+list.length)%list.length]?.focus()}
    else if(e.key==='Home'){e.preventDefault();list[0]?.focus()}
    else if(e.key==='End'){e.preventDefault();list[list.length-1]?.focus()}
  });
  menu.addEventListener('click',e=>{if(e.target.closest('[role="menuitem"]'))close(false)});
  document.addEventListener('pointerdown',e=>{if(open&&!trigger.contains(e.target)&&!menu.contains(e.target))close(false)});
  window.addEventListener('resize',()=>close(false),{passive:true});
}

function renderIssueAssigneeFilter(projectIssues=[]){
  const sel=$('#issueAssigneeFilter');if(!sel)return;
  const current=state.issueAssigneeFilter||'';
  const members=projectMembers(state.projectFilter);
  const userMap=new Map();
  members.forEach(m=>{
    const u=userById(m.userId);
    if(u)userMap.set(String(u.id), userDisplay(u));
  });
  projectIssues.forEach(i=>{
    if(i.assigneeUserId){
      const uid=String(i.assigneeUserId);
      if(!userMap.has(uid)){
        const u=userById(i.assigneeUserId);
        userMap.set(uid, u?userDisplay(u):`用户 ${uid}`);
      }
    }else if(i.assigneeId&&i.assigneeType==='agent'){
      const aid=String(i.assigneeId);
      if(!userMap.has(aid)){
        const a=(state.data.agents||[]).find(x=>x.id===aid);
        userMap.set(aid, a?.name?`Agent: ${a.name}`:`Agent: ${aid}`);
      }
    }
    (i.sopBindings||[]).forEach(b=>{
      const uid=Number(b.assigneeUserId)||0;
      if(!uid)return;
      const key=String(uid);
      if(userMap.has(key))return;
      const u=userById(uid);
      userMap.set(key, u?userDisplay(u):lfT(`用户 ${key}`,`User ${key}`));
    });
  });
  const owns=(i,id)=>String(i.assigneeUserId)===id||String(i.assigneeId)===id||(i.sopBindings||[]).some(b=>String(b.assigneeUserId)===id);
  const meta=n=>n?` data-meta="${n} 条"`:'';
  const unassigned=projectIssues.filter(i=>!i.assigneeUserId&&!i.assigneeId&&!(i.sopBindings||[]).some(b=>b.assigneeUserId)).length;
  let html=`<option value="">全部责任人</option><option value="unassigned"${meta(unassigned)}${current==='unassigned'?' selected':''}>未指定责任人</option>`;
  for(const [id, label] of userMap.entries()){
    html+=`<option value="${escapeHTML(id)}"${meta(projectIssues.filter(i=>owns(i,id)).length)}${current===id?' selected':''} data-i18n-skip>${escapeHTML(label)}</option>`;
  }
  sel.innerHTML=html;
  sel.value=current;
}

function normalizeIssueTitleSearch(value){
  return String(value||'').normalize('NFKC').toLocaleLowerCase().replace(/[\s\p{P}\p{S}]+/gu,'');
}

// issueKeyFor is the requirement key shown everywhere (list, drawer, runs,
// approvals, search): 工蜂 and GitHub issues keep their tracker #iid, TAPD
// stories their TAPD ID, platform requirements <project key>-<number>.
// Tracker-synced issues store the tracker number in issue.number, so the
// project-key form would collide with platform requirements of the same number.
function issueKeyFor(issue,project){
  const ref=issue?.externalRef;
  if((issue?.source==='gongfeng'||issue?.source==='github')&&ref?.externalIid)return `#${ref.externalIid}`;
  if(issue?.source==='tapd'&&ref?.externalId)return String(ref.externalId);
  return `${project?.key||'ISS'}-${issue?.number||''}`;
}

function issueMatchesQuery(issue,project,query){
  const raw=String(query||'').trim().toLocaleLowerCase();
  if(!raw)return true;
  const title=String(issue?.title||''),normalizedTitle=normalizeIssueTitleSearch(title),normalizedQuery=normalizeIssueTitleSearch(raw);
  const titleTokens=raw.split(/[\s\p{P}\p{S}]+/u).map(normalizeIssueTitleSearch).filter(Boolean);
  if(normalizedQuery&&normalizedTitle.includes(normalizedQuery))return true;
  if(titleTokens.length&&titleTokens.every(token=>normalizedTitle.includes(token)))return true;
  const key=issueKeyFor(issue,project),external=issue?.externalRef?.externalId||issue?.externalRef?.externalIid||'';
  return `${key} ${title} ${issue?.description||''} ${external}`.toLocaleLowerCase().includes(raw);
}

function filteredIssues(){
  const projects=state.data.projects||[];
  const accessibleProjectIds=new Set(projects.map(p=>p.id));
  let issues=state.projectFilter
    ?(state.data.issues||[]).filter(i=>i.projectId===state.projectFilter)
    :(state.data.issues||[]).filter(i=>!i.projectId||accessibleProjectIds.has(i.projectId));
  if(state.sourceFilter)issues=issues.filter(i=>(i.source||'local')===state.sourceFilter);
  if(state.issueStatusFilter)issues=issues.filter(i=>issueMatchesStatusFilter(i,state.issueStatusFilter));
  if(state.issueAssigneeFilter){
    if(state.issueAssigneeFilter==='unassigned'){
      issues=issues.filter(i=>!i.assigneeUserId&&!i.assigneeId&&!(i.sopBindings||[]).some(b=>b.assigneeUserId));
    }else{
      issues=issues.filter(i=>String(i.assigneeUserId)===state.issueAssigneeFilter||String(i.assigneeId)===state.issueAssigneeFilter||(i.sopBindings||[]).some(b=>String(b.assigneeUserId)===state.issueAssigneeFilter));
    }
  }
  if(state.issueRunFilter==='mr')issues=issues.filter(i=>pendingDeliveryMRCount(i)>0);
  else if(state.issueRunFilter)issues=issues.filter(i=>issueMatchesRunFilter(i,state.issueRunFilter));
  if(state.issueQuery){
    issues=issues.filter(i=>issueMatchesQuery(i,projects.find(x=>x.id===i.projectId),state.issueQuery));
  }
  const priority={urgent:0,high:1,medium:2,low:3};
  return [...issues].sort((a,b)=>issueHealthRank(a)-issueHealthRank(b)||(priority[a.priority]??4)-(priority[b.priority]??4)||(b.number||0)-(a.number||0));
}
function issueListEmptyState({noProjects,filtered}){
  if(noProjects)return ['暂无已加入的项目','请先在「项目配置」中新建项目，或切换到「全部」申请加入已有项目。',''];
  if(state.issueQuery)return [lfT('没有找到匹配的需求','No requirements match your search'),lfT('检查编号或关键词，或清除筛选后再试。','Check the requirement ID or keyword, or clear filters and try again.'),'clear'];
  if(state.issueRunFilter==='attention')return ['没有需要介入的工作项','待你审批的门禁、待确认的澄清结论，以及运行失败或已中断的工作项会显示在这里。','clear'];
  if(state.issueRunFilter==='mr')return ['没有待处理 MR 的需求','已提 MR 但还没合入的需求会显示在这里。','clear'];
  if(filtered)return [lfT('没有符合筛选条件的需求','No requirements match these filters'),lfT('调整筛选条件后再试。','Change or clear the filters and try again.'),'clear'];
  return [lfT('当前项目还没有需求','No requirements yet'),lfT('写下目标和验收条件。保存后，你可以随时启动 LOOP 并在这里跟踪进度。','Describe your goal and acceptance criteria. Start a LOOP when ready and track progress here.'),'create'];
}
function issueListEmptyMarkup({noProjects,filtered,canCreate}){
  const [title,hint,action]=issueListEmptyState({noProjects,filtered});
  if(action==='clear')return `<div class="issue-table-empty">${huiIcon('search')}<b>${title}</b><p>${hint}</p><button type="button" class="button ghost small" data-issue-empty-action="clear">${lfT('清除筛选','Clear filters')}</button></div>`;
  const readonly=action==='create'&&!canCreate;
  const note=readonly?lfT('你可以查看这个项目的需求。如需新建，请联系项目管理员开通写入权限。','You can view requirements. Ask a project admin for write access to create one.'):hint;
  return `<section class="issue-start">
    <svg class="issue-start-paper" viewBox="0 0 168 114" aria-hidden="true" fill="none" stroke-linecap="round" stroke-linejoin="round">
      <ellipse cx="84" cy="99" rx="61" ry="5" fill="var(--hui-soft)"/>
      <g stroke="currentColor" stroke-width="1.6">
        <rect x="42" y="19" width="67" height="74" rx="9" transform="rotate(-12 75 56)" fill="var(--hui-accent-soft)" stroke-opacity=".32"/>
        <rect x="55" y="12" width="68" height="84" rx="10" fill="var(--hui-surface)" stroke-opacity=".56"/>
        <path d="M69 30h21" stroke-width="5"/>
        <path d="M84 47h24M84 62h18M84 77h11" stroke-width="3" stroke-opacity=".28"/>
        <rect x="68" y="43" width="8" height="8" rx="2"/><rect x="68" y="58" width="8" height="8" rx="2" stroke-opacity=".52"/><rect x="68" y="73" width="8" height="8" rx="2" stroke-opacity=".52"/>
        <circle cx="120" cy="81" r="17" fill="currentColor" stroke="var(--hui-surface)" stroke-width="3"/>
        <path d="m113 81 5 5 9-10" stroke="var(--hui-on-accent)" stroke-width="2.5"/>
        <path d="M139 23h10m-5-5v10M22 58h8m-4-4v8" stroke-opacity=".54"/>
      </g>
    </svg>
    <h2>${title}</h2><p>${note}</p>
    ${noProjects?`<button class="button ghost" type="button" data-issue-empty-action="projects">${lfT('查看项目','View projects')}</button>`:'<div class="issue-start-actions"></div>'}
  </section>`;
}
function bindIssueEmptyAction(board){
  const button=board.querySelector('[data-issue-empty-action]');
  if(!button)return;
  button.onclick=()=>{
    if(button.dataset.issueEmptyAction==='projects')return switchView('projects');
    clearIssueListFilters();
    $('#issueSearch')?.focus();
  };
}
// Until the first requirement snapshot arrives the table shows why it is empty,
// so an unread list is never presented as a project without requirements.
function issueSnapshotPendingMarkup(){
  const error=state.issueSnapshotError;
  if(error){
    const title=lfT('无法加载需求','Could not load requirements');
    const detail=error===title?lfT('请稍后重试。','Try again in a moment.'):error;
    return `<div class="issue-table-empty is-error" role="alert">${huiIcon('alert')}<b>${title}</b><p>${escapeHTML(detail)}</p><button type="button" class="button ghost small" data-issue-retry>${lfT('重试','Retry')}</button></div>`;
  }
  return `<div class="issue-table-empty is-loading" role="status"><svg class="agent-icon harness-icon" data-icon="arc-spinner" data-icon-motion="busy" width="22" height="22" aria-hidden="true" focusable="false"></svg><b>${lfT('正在加载需求…','Loading requirements…')}</b><p>${lfT('读取完成后再显示列表；等待较久可点击右上角刷新。','The list appears once loading finishes. If it takes long, use Refresh at the top right.')}</p></div>`;
}
function issueSnapshotStaleText(){
  const at=state.issueSnapshotAt?new Date(state.issueSnapshotAt).toLocaleTimeString(lfT('zh-CN','en-US'),{hour:'2-digit',minute:'2-digit'}):'';
  return at
    ?lfT(`刷新失败，显示上次加载的需求（${at}）。`,`Refresh failed. Showing the last loaded requirements (${at}).`)
    :lfT('刷新失败，显示上次加载的需求。','Refresh failed. Showing the last loaded requirements.');
}
function issueTableHead(selectable=state.issueSelectionMode){
  return `<div class="issue-table-row issue-table-head" role="row">${selectable?`<div class="issue-select-cell">${issueSelectAllCheckbox('全选本页可删除的需求')}</div>`:''}<span>编号</span><span>标题</span><span>来源</span><span>责任人</span><span>仓库</span><span>优先级</span><span>关联 LOOP</span><span>需求状态</span><span>当前环节</span><span>进度</span><span>操作</span></div>`;
}
function firstDeliveryPrepItems(project){
  const runnable=runnableWorkflowOptions();
  const defaultId=String(project?.workflowId||'').trim();
  const workflow=defaultId&&runnable.find(w=>w.id===defaultId);
  const unavailable=defaultId&&!workflow&&((state.data.workflows||[]).find(w=>w.id===defaultId)||{id:defaultId});
  const repoCount=(state.data.repositories||[]).filter(r=>r.projectId===project?.id).length;
  const items=[];
  const loopTitle=lfT('LOOP 流程','LOOP');
  if(workflow)items.push({tone:'ok',title:loopTitle,html:`${lfT('默认 LOOP：','Default LOOP: ')}<b data-i18n-skip>${escapeHTML(workflowDisplayName(workflow))}</b>${lfT('。新建需求时也可以改选其他 LOOP。','. You can pick another LOOP when creating a requirement.')}`});
  else if(!runnable.length)items.push({tone:'todo',title:loopTitle,html:lfT('当前项目还没有可运行的 LOOP。先在「流程模板」复制一套内置 LOOP，或新建一套。','This project has no runnable LOOP yet. Copy a built-in LOOP from Templates first, or create one.')});
  else if(unavailable)items.push({tone:'todo',title:loopTitle,html:`${lfT('默认 LOOP「','The default LOOP ')}<b data-i18n-skip>${escapeHTML(workflowDisplayName(unavailable))}</b>${lfT('」已归档或不可用。新建需求时请改选其他 LOOP，也可以在「项目配置」更换默认 LOOP。',' is archived or unavailable. Pick another LOOP when creating a requirement, or change the default LOOP in Project settings.')}`});
  else items.push({tone:'todo',title:loopTitle,html:lfT('项目还没有默认 LOOP。新建需求时选一套，或先在「流程模板」复制一套内置 LOOP。','This project has no default LOOP. Choose one when creating a requirement, or copy a built-in LOOP from Templates first.')});
  items.push(repoCount
    ?{tone:'ok',title:lfT('代码仓库','Repository'),html:lfT(`已绑定 ${repoCount} 个代码仓库。改代码、提 PR 的 LOOP 还需要你在「个人配置」里配好 Git 凭证。`,`${repoCount} ${repoCount===1?'repository is':'repositories are'} bound. LOOPs that change code or open PRs also need your Git credential in Personal settings.`)}
    :{tone:'optional',title:lfT('代码仓库','Repository'),html:lfT('还没有绑定代码仓库。只产出文档的 LOOP 可以跳过；要改代码或提 PR，先在「项目配置」添加仓库。','No repository is bound. LOOPs that only produce documents can skip this; to change code or open PRs, add a repository in Project settings first.')});
  items.push({tone:'info',title:lfT('模型与执行机器','Model and runner'),html:lfT('Agent 步骤需要所选 CLI 的模型凭证，在「个人配置」里填写；已有订阅账号时，选用已登录该 CLI 的执行机器。','Agent steps need a model credential for the chosen CLI, set in Personal settings. If you have a subscription, use a runner where that CLI is signed in.')});
  return items;
}
function renderFirstDeliveryGuide(project){
  const guide=$('#issueFirstDelivery'),entry=$('#firstDeliveryEntry'),prep=$('#firstDeliveryPrep');
  if(!guide)return;
  if(!guide.dataset.bound){
    guide.dataset.bound='true';
    guide.addEventListener('toggle',()=>{
      entry?.setAttribute('aria-expanded',String(guide.open));
      if(!guide.open&&guide.contains(document.activeElement))entry?.focus();
    });
    if(entry)entry.onclick=()=>{
      guide.open=!guide.open;
      entry.setAttribute('aria-expanded',String(guide.open));
      if(guide.open)guide.querySelector('summary')?.focus();
    };
  }
  entry?.setAttribute('aria-expanded',String(guide.open));
  const tags={ok:lfT('已就绪','Ready'),todo:lfT('待准备','To do'),optional:lfT('按需','If needed'),info:lfT('按需','If needed')};
  const icons={ok:'check',todo:'alert',optional:'info',info:'info'};
  if(prep)prep.innerHTML=firstDeliveryPrepItems(project).map(item=>`<li class="is-${item.tone}">${huiIcon(icons[item.tone])}<div><b>${item.title}<span class="issue-first-delivery-tag">${tags[item.tone]}</span></b><p>${item.html}</p></div></li>`).join('');
}

function renderIssues(){
  const canCreate=issueProjectWritable(state.projectFilter);
  const newIssue=$('#newIssue');
  if(newIssue)newIssue.disabled=!canCreate;
  for(const item of document.querySelectorAll('#jiraImportBtn,#gitlabImportBtn'))item.hidden=!canCreate||!state.projectFilter||!state.currentUser?.id;
  const tapdImport=document.querySelector("#importTAPDIssue");if(tapdImport)tapdImport.hidden=!currentProject()?.tapdWorkspaceId;
  watchClarifyingIssues();
  const accessibleProjectIds=new Set((state.data.projects||[]).map(p=>p.id));
  const projectIssues=state.projectFilter
    ?(state.data.issues||[]).filter(i=>i.projectId===state.projectFilter)
    :(state.data.issues||[]).filter(i=>!i.projectId||accessibleProjectIds.has(i.projectId));
  renderProjectContext(projectIssues, state.issueSnapshotReady);
  renderFirstDeliveryGuide((state.data.projects||[]).find(p=>p.id===state.projectFilter));
  renderIssueAssigneeFilter(projectIssues);
  const loadStatus=$('#issueLoadStatus');
  const board=$('#issueBoard');
  if(loadStatus){
    const error=Boolean(state.issueSnapshotError);
    loadStatus.hidden=!state.issueSnapshotReady||(!error&&!refreshIssuesPending);
    loadStatus.querySelector('[data-issue-load-message]').textContent=error?issueSnapshotStaleText():lfT('正在刷新需求…','Refreshing requirements…');
    const retry=loadStatus.querySelector('[data-issue-retry]');
    retry.hidden=!error;
    retry.onclick=()=>refreshIssues();
  }
  const filtered=!!(state.sourceFilter||state.issueAssigneeFilter||state.issueStatusFilter||state.issueRunFilter||state.issueQuery);
  const fresh=state.issueSnapshotReady&&!projectIssues.length&&!filtered;
  $('#issuesView')?.classList.toggle('is-issue-start',fresh);
  // Keep the same button (including the wizard handler) when the list changes.
  if(newIssue?.dataset?.issueEmptyAction){
    $('#issuesView .issue-heading-actions').append(newIssue);
    delete newIssue.dataset.issueEmptyAction;
  }
  board.setAttribute('aria-busy',String(!state.issueSnapshotReady&&!state.issueSnapshotError));
  if(!state.issueSnapshotReady){
    board.classList.remove('kanban-mode');
    const pending=issueSnapshotPendingMarkup();
    board.innerHTML=state.issueView==='kanban'
      ?`<div class="issue-table-card">${pending}</div>`
      :`<div class="issue-table-card"><div class="issue-table-scroll"><div class="issue-table" style="--issue-col-key:76px">${issueTableHead(false)}<div class="issue-table-body">${pending}</div></div></div></div>`;
    const retry=board.querySelector('[data-issue-retry]');
    if(retry)retry.onclick=()=>refreshIssues();
    renderIssueBulkActions([]);
    return;
  }
  const statusSel=$('#issueStatusFilter');if(statusSel&&statusSel.value!==state.issueStatusFilter)statusSel.value=state.issueStatusFilter||'';
  const issues=filteredIssues();
  syncIssueSelection(issues);
  const paged=state.issueView==='kanban'?null:paginateList('issues',issues);
  const visibleIssues=paged?paged.items:issues;
  renderIssueBulkActions(visibleIssues);
  $$('[data-issue-view]').forEach(b=>{
    const active=b.dataset.issueView===state.issueView;
    b.classList.toggle('active',active);
    b.setAttribute('aria-pressed',String(active));
  });
  board.classList.toggle('kanban-mode',state.issueView==='kanban'&&!!issues.length);
  if(!issues.length){
    const noProjects=!(state.data.projects||[]).length;
    const empty=issueListEmptyMarkup({noProjects,filtered,canCreate});
    board.innerHTML=fresh?empty:`<div class="issue-table-card">${empty}</div>`;
    bindIssueEmptyAction(board);
    if(fresh&&!noProjects&&canCreate&&newIssue){
      newIssue.dataset.issueEmptyAction='create';
      board.querySelector('.issue-start-actions').append(newIssue);
    }
    return;
  }
  if(state.issueView==='kanban'){
    board.innerHTML=renderIssueKanban(issues);
    bindIssueKanban();
    bindIssueSelection(visibleIssues);
    return;
  }
  const keyWidth=issueKeyColumnWidth(paged.items);
  // Changing a manual status alone must not expand empty execution columns.
  const planningOnly=issues.every(i=>{
    if(!issueWithoutSOP(i)||i.repositoryId||i.repositoryIds?.length||i.referenceRepositoryIds?.length||i.latestTaskId||i.deliveryState||i.workflowId||i.sopBindings?.length)return false;
    const {task,run}=issueExecution(i);
    return !run&&!task&&issueCurrentStage(i).key==='manual';
  });
  const pager=pagerHTML('issues',paged)||(paged.total?`<nav class="pager pager-summary" aria-label="分页"><span class="pager-meta">共 ${paged.total} 条</span></nav>`:'');
  board.innerHTML=`<div class="issue-table-card"><div class="issue-table-scroll"><div class="issue-table${planningOnly?' issue-planning-queue':''}${state.issueSelectionMode?' issue-table-selectable':''}" data-page-anchor="issues" style="--issue-col-key:${keyWidth}">${issueTableHead()}<div class="issue-table-body">${paged.items.map(issueRow).join('')}</div></div></div>${pager}</div>`;
  $$('.issue-table-row[data-id]').forEach(el=>{
    el.onclick=()=>openIssueDetail(el.dataset.id);
    const title=el.querySelector('.issue-title-cell > b');
    if(!title)return;
    title.tabIndex=0;
    title.setAttribute('role','button');
    title.onkeydown=e=>{
      if(e.key==='Enter'||e.key===' '){e.preventDefault();title.click()}
    };
  });
  bindIssueRowActions(board);
  bindPager(board);
  bindIssueSelection(visibleIssues);
}

let clarifyPoll=null;
function watchClarifyingIssues(){
  const busy=(state.data.issues||[]).some(i=>i.clarification?.status==='analyzing')||issueClarifyJobs.size>0;
  if(busy&&!clarifyPoll)clarifyPoll=setInterval(()=>{if(!document.hidden&&!refreshIssuesPending)refreshIssues()},4000);
  if(!busy&&clarifyPoll){clearInterval(clarifyPoll);clarifyPoll=null}
}

function issueKanbanCard(i){
  const {project:p,run,workflow:w}=issueExecution(i);
  const stage=issueCurrentStage(i);
  const progress=issueListProgress(i,run,w);
  const key=issueKeyLabel(i);
  const convo=conversationIssueProgress(i,run);
  // 对话工作区在会话删除后会被取消，那不是失败。
  const isFailed=!conversationWorkspaceIssue(i,run)&&Boolean(run&&(['failed','cancelled'].includes(run.status)||issueHasFailedNode(run)));
  const needsConfirm=clarificationNeedsConfirm(i);
  const cardTone=needsConfirm?' needs-confirm':(isFailed?' needs-attention':'');
  return `<article class="kanban-card${cardTone}" draggable="${issueProjectWritable(i.projectId)}" data-id="${escapeHTML(i.id)}">
    <div class="kanban-card-top"><b>${escapeHTML(key)}</b>${issueSelectionCheckbox(i)}</div>
    <h4 title="${escapeHTML(i.title)}" data-i18n-data>${issueTitleMarkup(i.title)}</h4>
    <div class="kanban-card-meta">
      ${issuePriorityMarkup(i.priority)}
      <span class="kanban-stage ${stage.key}" title="${escapeHTML(stage.hint||'')}">${issueStageBadge(stage)}</span>
    </div>
    ${convo?`<div class="kanban-card-progress${convo.done?' done':convo.ended?' ended':''}" title="${escapeHTML(convo.title)}"><span>${escapeHTML(convo.text)}</span><div class="issue-progress-track"><i style="width:${convo.width}%"></i></div></div>`:run&&progress.total?`<div class="kanban-card-progress${progress.pct>=100&&!isFailed?' done':''}"><span>${progress.done}/${progress.total} · ${progress.pct}%</span><div class="issue-progress-track"><i style="width:${progress.pct}%"></i></div></div>`:''}
    <div class="kanban-card-actions">${issueActionButtons(i)}</div>
  </article>`;
}

function renderIssueKanban(issues){
  return `<div class="kanban-board">${issueStatuses.map(([status])=>{
    const col=issues.filter(i=>(i.status||'backlog')===status);
    return `<section class="kanban-column" data-status="${status}">
      <header>${huiIcon(issueStatusIcon(status))}<b>${issueStatusLabel(status)}</b><span>${col.length}</span></header>
      <div class="kanban-column-body">${col.map(issueKanbanCard).join('')||`<div class="kanban-empty">${huiIcon('check')}暂无卡片</div>`}</div>
    </section>`;
  }).join('')}</div>`;
}

let kanbanDragMoved=false;
function bindIssueKanban(){
  $$('.kanban-card').forEach(card=>{
    card.ondragstart=e=>{
      kanbanDragMoved=false;
      e.dataTransfer.setData('text/plain',card.dataset.id);
      e.dataTransfer.effectAllowed='move';
      card.classList.add('dragging');
    };
    card.ondrag=()=>{kanbanDragMoved=true};
    card.ondragend=()=>card.classList.remove('dragging');
    card.onclick=()=>{if(kanbanDragMoved){kanbanDragMoved=false;return}openIssueDetail(card.dataset.id)};
  });
  bindIssueRowActions($('#issueBoard'));
  $$('.kanban-column').forEach(col=>{
    col.ondragover=e=>{e.preventDefault();e.dataTransfer.dropEffect='move';col.classList.add('drop-target')};
    col.ondragleave=e=>{if(!col.contains(e.relatedTarget))col.classList.remove('drop-target')};
    col.ondrop=async e=>{
      e.preventDefault();
      col.classList.remove('drop-target');
      const id=e.dataTransfer.getData('text/plain');
      const issue=(state.data.issues||[]).find(i=>i.id===id);
      const next=col.dataset.status;
      if(!issue||(issue.status||'backlog')===next)return;
      const prev=issue.status;
      issue.status=next;
      renderIssues();
      try{
        await persistIssue(issue);
        toast('状态已更新','ok');
      }catch(err){
        issue.status=prev;
        renderIssues();
        toast(err.message,'err');
      }
    };
  });
}
function issueStatusLabel(value){return ({backlog:'待规划',todo:'待处理',in_progress:'进行中',in_review:'评审中',done:'已完成',blocked:'已阻塞',cancelled:'已取消',closed:'已关闭'}[value]||value||'—')}
function issueStatusIcon(value){return ({backlog:'circle',todo:'clock',in_progress:'user-hold',in_review:'pending-review',done:'check',closed:'close',blocked:'alert',cancelled:'close'}[value]||'circle')}
function huiIcon(name,cls=''){return `<svg class="agent-icon harness-icon${cls?` ${cls}`:''}" data-icon="${escapeHTML(name)}" width="14" height="14" aria-hidden="true" focusable="false"></svg>`}
// stage.key alone is not enough: 「已关闭」 shares closed with merged deliveries.
function issueStageTone(stage){
  const key=stage?.key||'',label=String(stage?.label||'');
  if(key==='active')return /排队/.test(label)?{tone:'info',icon:'clock'}:{tone:'info',icon:'lamp'};
  if(key==='waiting')return {tone:'warn',icon:'user-hold'};
  if(key==='confirm')return {tone:'warn',icon:'pending-review'};
  if(key==='clarifying')return {tone:'warn',icon:'user-hold'};
  if(key==='prerequisites')return {tone:'warn',icon:'clock'};
  if(key==='attention')return {tone:'error',icon:'alert'};
  if(key==='closed')return ['已完成','交付闭环','MR 已合入','已合入基线'].includes(label)?{tone:'success',icon:'check'}:{tone:'neutral',icon:'close'};
  return {tone:'neutral',icon:'circle'};
}
function issueStageBadge(stage){
  const {tone,icon}=issueStageTone(stage);
  const mark=icon==='lamp'?'<span class="hui-lamp" aria-hidden="true"><i></i></span>':huiIcon(icon);
  return `<span class="hui-badge" data-tone="${tone}" data-stage-icon="${icon}">${mark}<span class="hui-badge-label">${escapeHTML(stage?.label||'')}</span></span>`;
}
function issuePriorityMarkup(value){
  const pri=value||'medium';
  const icon={urgent:'priority-bolt',high:'priority-high',medium:'priority-medium',low:'priority-low'}[pri]||'priority-medium';
  return `<span class="issue-priority ${escapeHTML(pri)}">${huiIcon(icon)}<span>${issuePriorityLabel(pri)}</span></span>`;
}
// 来源：Jira、GitHub、工蜂与 TAPD 由外部同步，其余都算平台新建；取值与来源筛选器保持一致。
function issueSourceLabel(i){
  const s=metricsIssueSource(i);
  if(s==='gitlab')return 'GitLab';
  if(s==='jira')return 'Jira';
  if(s==='github')return 'GitHub';
  if(s==='gongfeng')return '工蜂';
  if(s==='tapd')return 'TAPD';
  return '平台新建';
}
function issueSourceMarkup(i){
  const s=metricsIssueSource(i)||'local';
  const tone=s==='github'?'github':s==='gongfeng'?'gongfeng':s==='tapd'?'tapd':'local';
  const label=issueSourceLabel(i);
  if(s==='jira'||s==='gitlab'){
    const key=escapeHTML(String(i.externalRef?.externalIid||i.externalRef?.externalId||''));
    return `<span class="issue-source-chip tone-jira">${escapeHTML(label)}</span>${key?`<span class="issue-jira-key" data-i18n-skip title="${key}">${key}</span>`:''}`;
  }
  return `<span class="issue-source-chip tone-${tone}" title="需求来源：${escapeHTML(label)}">${escapeHTML(label)}</span>`;
}
// 与顶栏、项目成员保持一致：复用统一头像组件（真实头像 + 首字回退），不再自绘姓氏。
function issueOwnerAvatar(i){
  if(!i.assigneeUserId&&i.assigneeId&&i.assigneeType==='agent')return `<span class="hui-avatar is-agent" aria-hidden="true">${huiIcon('robot')}</span>`;
  // 未指定责任人时只留「未指定」文字，不再额外画一个占位头像框。
  if(!i.assigneeUserId&&!i.assigneeId)return '';
  const user=i.assigneeUserId?userById(i.assigneeUserId):null;
  if(!user)return `<span class="hui-avatar is-empty" aria-hidden="true">${huiIcon('user')}</span>`;
  return `<span class="issue-assignee-avatar">${userAvatarHTML(user,48)}</span>`;
}
function issueStatusText(issue){
  return issueStatusLabel(issueStatusBucket(issue));
}
function issueWaitingToExecute(i){
  if(!i||issueManuallyClosed(i)||issueTrackerClosed(i)||deliveryLocked(i)||issueInPlanning(i)||issueFinished(i))return false;
  const status=i.status||'backlog';
  if(status==='done'||status==='cancelled')return false;
  if(status==='todo')return true;
  // “待执行”只补充尚未进入业务流转的 backlog；进行中、评审中和
  // 已阻塞必须留在各自的状态筛选中，即使它们暂时没有 Run。
  if(status!=='backlog')return false;
  const stage=issueCurrentStage(i);
  return stage.key==='not_started'||stage.key==='clarifying'||stage.label==='等待执行';
}
function issueFinished(i){
  if(!i)return false;
  if(issueMergedDelivery(i))return true;
  if(issueManuallyClosed(i)||issueTrackerClosed(i))return false;
  if(deliveryLocked(i))return deliveryLockedLabel(i)!=='关闭';
  if(issueExternallyDone(i))return true;
  const {run}=issueExecution(i);
  if(run?.status==='succeeded')return true;
  return !run&&(i.status||'')==='done';
}
function issueStatusBucket(issue){
  if(!issue)return 'backlog';
  if((issue.status==='closed'||issueTrackerClosed(issue))&&!issueMergedDelivery(issue))return 'closed';
  const stage=issueCurrentStage(issue);
  if(stage.key==='closed'){
    const label=stage.label||'';
    if(label==='已关闭'||label==='关闭'||label==='MR 已关闭'||label==='工蜂已关闭')return 'closed';
    if(label==='已完成'||label==='交付闭环'||label==='MR 已合入'||label==='已合入基线')return 'done';
  }
  return issue.status||'backlog';
}
function issueMatchesStatusFilter(issue,filter){
  return !filter||issueStatusBucket(issue)===filter;
}
function issuePriorityLabel(value){return ({urgent:'紧急',high:'高',medium:'中',low:'低'}[value]||value||'—')}
function taskStatusLabel(value){return ({queued:'排队中',dispatched:'已调度',running:'运行中',completed:'已完成',failed:'失败',cancelled:'已取消'}[value]||value||'—')}
function issueKeyLabel(i){
  return issueKeyFor(i,(state.data.projects||[]).find(x=>x.id===i?.projectId));
}
function issueKeyMarkup(i){
  const raw=String(issueKeyLabel(i)||'');
  const m=raw.match(/^(.*?)(\d+)$/);
  if(!m) return `<span class="issue-key-num">${escapeHTML(raw)}</span>`;
  return `<span class="issue-key-prefix">${escapeHTML(m[1])}</span><span class="issue-key-num">${escapeHTML(m[2])}</span>`;
}
function issueKeyColumnWidth(issues){
  let maxLen=0;
  for(const i of (issues||[])){
    const len=String(issueKeyLabel(i)||'').length;
    if(len>maxLen)maxLen=len;
  }
  if(maxLen>=10)return '120px';
  if(maxLen>=7)return '96px';
  return '76px';
}
function issueTagTone(tag){
  const t=String(tag||'').toLowerCase();
  if(/bug|缺陷|故障/.test(t)) return 'danger';
  if(/巡检|监控|告警/.test(t)) return 'warn';
  if(/mr|审查|review/.test(t)) return 'accent';
  if(/前端|ui|交互/.test(t)) return 'cyan';
  return 'neutral';
}
function issueTitleMarkup(title){
  const tags=[];
  let rest=String(title||'');
  const re=/^\s*(?:\[([^[\]【】]{1,24})\]|【([^[\]【】]{1,24})】)\s*/;
  let m;
  while((m=rest.match(re))){tags.push(m[1]||m[2]);rest=rest.slice(m[0].length)}
  rest=rest.trim()||title||'';
  const pills=tags.map(t=>`<span class="issue-title-tag tone-${issueTagTone(t)}" title="${escapeHTML(t)}" data-i18n-skip>${escapeHTML(t)}</span>`).join('');
  return `${pills}<b title="${escapeHTML(title||'')}">${escapeHTML(rest)}</b>`;
}
function issueRelationChips(i){
  const chips=[],children=issueChildren(i);
  if(children.length){
    const done=children.filter(c=>issueStatusCompleted(c)||c.status==='cancelled').length;
    chips.push(`<span class="issue-title-tag issue-relation-tag tone-accent" title="${escapeHTML(lfT('父需求：子需求全部完成后才能做集成验收','Parent: integration acceptance starts once every child finishes'))}">${escapeHTML(lfT(`子需求 ${done}/${children.length}`,`Children ${done}/${children.length}`))}</span>`);
  }
  const parent=i.parentId&&(state.data.issues||[]).find(x=>x.id===i.parentId&&x.projectId===i.projectId);
  if(parent)chips.push(`<span class="issue-title-tag issue-relation-tag tone-neutral" title="${escapeHTML(lfT('父需求：','Parent: ')+(parent.title||''))}">${escapeHTML(lfT(`属于 ${issueKeyLabel(parent)}`,`Part of ${issueKeyLabel(parent)}`))}</span>`);
  const deps=(i.dependsOn||[]).filter(id=>(state.data.issues||[]).some(x=>x.id===id));
  if(deps.length){
    const unmet=issueUnmetPrerequisites(i).filter(p=>p.relation==='dependency').length;
    chips.push(`<span class="issue-title-tag issue-relation-tag tone-${unmet?'warn':'neutral'}" title="${escapeHTML(unmet?issuePrerequisiteBlockReason(i):lfT('前置需求均已完成','All prerequisites finished'))}">${escapeHTML(lfT(`前置 ${deps.length-unmet}/${deps.length}`,`Prerequisites ${deps.length-unmet}/${deps.length}`))}</span>`);
  }
  return chips.length?`<span class="issue-relation-tags">${chips.join('')}</span>`:'';
}
function issueListProgress(i,run,w){
  const raw=run?runProgress(run):{done:0,total:w?.nodes?.length||0,pct:0};
  const forgedClose=deliveryLocked(i)&&String(i?.deliveryMrState||'').toLowerCase()==='closed'&&!deliveryMRLinked(i);
  if((deliveryLocked(i)&&!forgedClose)||gongfengIssueClosed(i)||run?.status==='succeeded'){
    const total=raw.total||w?.nodes?.length||Object.keys(run?.nodes||{}).length||raw.done||0;
    return {done:total||raw.done,total:total||raw.done,pct:100};
  }
  return raw;
}
function issueRow(i){
  const {project:p,run,workflow:w}=issueExecution(i),boundRepos=(state.data.repositories||[]).filter(x=>(i.repositoryIds||[]).includes(x.id)||(i.referenceRepositoryIds||[]).includes(x.id)||x.id===i.repositoryId||(!i.skipDefaultRepository&&!((i.repositoryIds||[]).length||i.repositoryId)&&x.id===p?.defaultRepositoryId)),issueRepos=[boundRepos.find(x=>x.id===i.repositoryId),...boundRepos.filter(x=>x.id!==i.repositoryId)].filter(Boolean),repo=issueRepos[0],repoLabel=issueRepos.length>1?lfT(`${repo?.name||'未绑定'} 等${issueRepos.length}个`,`${repo?.name||'Unbound'} +${issueRepos.length-1}`):repo?.name||'未绑定',health=issueRunHealth(i),stage=issueCurrentStage(i),progress=issueListProgress(i,run,w);
  const sop=issueSOPLabel(i);
  const laneDots=issueLaneDots(i);
  const convo=conversationIssueProgress(i,run);
  const isFailed=!conversationWorkspaceIssue(i,run)&&Boolean(run&&(['failed','cancelled'].includes(run.status)||issueHasFailedNode(run)));
  const needsConfirm=clarificationNeedsConfirm(i);
  let progressText=`${progress.pct}%`;
  let progressCls='';
  let progressTitle=`${progress.done}/${progress.total||0} 节点`;
  let trackWidth=progress.pct;
  if(convo){
    progressText=convo.text;
    progressCls=convo.done?' done':convo.ended?' ended':'';
    trackWidth=convo.width;
    progressTitle=convo.title;
  }else if(isFailed){
    progressText='失败';
    progressCls=' fail';
    trackWidth=0;
    progressTitle=`门禁或脚本执行失败（${progress.done}/${progress.total||0} 节点）`;
  }else if(needsConfirm){
    progressText='需要确认结论';
    progressCls=' confirm';
    trackWidth=100;
    progressTitle='澄清已完成，需要确认结论后再触发 LOOP';
  }else if(progress.pct>=100){
    progressCls=' done';
  }
  // Templates define possible steps. A progress bar requires actual execution.
  const showProgress=convo||isFailed||needsConfirm||progress.pct===100||(run&&progress.total);
  const progressContent=showProgress
    ?`<b>${escapeHTML(progressText)}</b><span class="issue-progress-track"><i style="width:${trackWidth}%"></i></span>`
    :'—';
  const rowTone=needsConfirm?' needs-confirm':(isFailed?' needs-attention':'');
  const owner=issueOwnerSummary(i);
  const pri=i.priority||'medium',status=issueStatusText(i);
  return `<div class="issue-table-row${rowTone}" role="row" data-id="${escapeHTML(i.id)}">${state.issueSelectionMode?`<div class="issue-select-cell">${issueSelectionCheckbox(i)}</div>`:''}<div class="issue-key-cell" title="${escapeHTML(String(issueKeyLabel(i)||''))}">${issueKeyMarkup(i)}</div><div class="issue-title-cell">${issueTitleMarkup(i.title)}${issueRelationChips(i)}</div><div class="issue-source-cell">${issueSourceMarkup(i)}</div><div class="issue-assignee-cell" title="${escapeHTML(owner)}">${issueOwnerAvatar(i)}<span class="issue-assignee-name">${escapeHTML(owner)}</span></div><div class="issue-repository-cell" title="${escapeHTML(issueRepos.map(r=>r.name).join('、')||'未绑定')} · ${escapeHTML(i.baseBranch||repo?.defaultBranch||'')}">${escapeHTML(repoLabel)}</div><div class="issue-priority-cell">${issuePriorityMarkup(pri)}</div><div class="issue-workflow-cell" title="${escapeHTML(sop)}">${escapeHTML(sop)}${laneDots}</div><div class="issue-status-cell" title="${escapeHTML(status)}">${escapeHTML(status)}</div><div class="issue-stage-cell ${stage.key}" title="${escapeHTML(stage.hint)}">${issueStageBadge(stage)}</div><div class="issue-progress-cell${progressCls}" title="${escapeHTML(showProgress?progressTitle:stage.hint)}">${progressContent}</div><div class="issue-actions-cell">${issueActionButtons(i)}</div></div>`;
}

// The list, runs, approvals and dashboard each reload requirements. Responses
// can finish out of order, so a snapshot requested earlier than the one already
// shown is dropped instead of bringing back an older (often empty) list.
let issueSnapshotIssued=0,issueSnapshotApplied=0;
function issueSnapshotTicket(){return ++issueSnapshotIssued}
function applyIssueSnapshot(ticket,data){
  if(ticket<issueSnapshotApplied)return false;
  issueSnapshotApplied=ticket;
  for(const [key,value] of Object.entries(data))state.data[key]=value??[];
  state.issueSnapshotReady=true;
  state.issueSnapshotError='';
  state.issueSnapshotAt=Date.now();
  return true;
}
// A successful local write is newer than every snapshot requested before it,
// so none of those may roll it back. A read still in flight is followed by a
// fresh one, so the list still catches up with the server.
function invalidateIssueSnapshots(){
  issueSnapshotApplied=++issueSnapshotIssued;
  if(refreshIssuesPending)refreshIssues();
}
let refreshIssuesPending=null,refreshIssuesQueued=null;
function refreshIssues(){
  // Callers refresh right after changing requirements; a read already in
  // flight may predate that change, so one more read follows it.
  if(refreshIssuesPending)return refreshIssuesQueued||=refreshIssuesPending.then(()=>{refreshIssuesQueued=null;return refreshIssues()});
  const opt={silent:true};
  state.issueSnapshotError='';
  const ticket=issueSnapshotTicket();
  refreshIssuesPending=Promise.all([api('/api/issues',opt),api('/api/tasks',opt),api('/api/runs',opt)])
    .then(results=>{
      const [issues,tasks,runs]=results.map(result=>result===null?[]:result);
      if(![issues,tasks,runs].every(Array.isArray))throw new Error(lfT('需求数据格式无效','Invalid requirement data'));
      if(!applyIssueSnapshot(ticket,{issues,tasks,runs}))return;
      updateApprovalBadge();
      refreshOpenIssue(issues,runs,opt);
    })
    .catch(error=>{
      if(ticket<issueSnapshotApplied)return;
      state.issueSnapshotError=error.message||lfT('无法加载需求','Could not load requirements');
      if(activeViewName()!=='issues')toast(state.issueSnapshotError,'err');
    })
    .finally(()=>{refreshIssuesPending=null;renderIssues()});
  if(activeViewName()==='issues')renderIssues();
  return refreshIssuesPending;
}
async function refreshOpenIssue(issues,runs,opt){
  const detail=state.issueDetailData;
  if(!state.drawerOpen||!detail?.issue?.id)return;
  const id=detail.issue.id,item=issues.find(entry=>entry.id===id);
  if(!item)return;
  const previousChanges=new Map((detail.issue.operations||[]).filter(op=>op.changes?.length).map(op=>[issueOperationKey(op),op.changes]));
  const operations=item.operations?.map(op=>({...op,changes:op.changes||previousChanges.get(issueOperationKey(op))}))??detail.issue.operations;
  const issue={...item,operations};
  const task=latestIssueTask(issue);
  const runId=task?.runId||latestIssueRun(issue,task)?.id;
  const run=runId?runs.find(item=>item.id===runId):null;
  const keepClarifyStream=state.issueDetailTab==='clarify'&&detail.issue.clarification?.status==='analyzing'&&issue.clarification?.status==='analyzing';
  detail.issue=issue;
  detail.task=task;
  if(run){
    const previous=detail.run;
    detail.run=previous?.id===run.id&&previous.workflowSnapshot?.nodes?.length?{...previous,...run,workflowSnapshot:previous.workflowSnapshot}:run;
  }
  try{
    const snapshot=await api(`/api/issues/${encodeURIComponent(id)}/requirement`,opt);
    if(snapshot&&detail.issue===issue)detail.requirement=snapshot;
  }catch{}
  if(!keepClarifyStream&&state.drawerOpen&&state.issueDetailData===detail&&detail.issue===issue)renderIssueDetailTab();
}
// A project catalog is not a checkout list. Only a new requirement can
// infer the sole repository. Editing a legacy requirement follows the server.
function initialIssueRepositoryIds(project,repos,issue){
  const ids=[...new Set([...(issue?.repositoryIds||[]),issue?.repositoryId,...(issue?.referenceRepositoryIds||[])].filter(Boolean))];
  if(ids.length||issue?.skipDefaultRepository)return ids;
  const def=project?.defaultRepositoryId;
  if(def)return repos.some(r=>r.id===def)?[def]:[];
  return !issue&&repos.length===1?[repos[0].id]:[];
}
function renderRepositoryScopeActions(host,selected,repos,apply){
  if(!host)return;
  const t=(zh,en)=>typeof lfT==='function'?lfT(zh,en):zh;
  host.hidden=!repos.length;
  if(!repos.length)return;
  const total=repos.length,n=selected.length;
  host.innerHTML=`<span aria-live="polite">${escapeHTML(t(`已选 ${n} / ${total}`,`${n} of ${total} selected`))}</span>
    <button type="button" class="button quiet small" data-scope-all ${n===total?'disabled':''}>${t('全选','Select all')}</button>
    <button type="button" class="button quiet small" data-scope-clear ${!n?'disabled':''}>${t('清空','Clear')}</button>`;
  host.querySelector('[data-scope-all]').onclick=e=>{e.stopPropagation();apply([...new Set([...selected,...repos.map(r=>r.id)])])};
  host.querySelector('[data-scope-clear]').onclick=e=>{e.stopPropagation();apply([])};
}
function repositoryPickerIds(host,mode='all'){
  try{
    const ids=JSON.parse(host?.dataset.ids||'[]');
    const refs=new Set(JSON.parse(host?.dataset.referenceIds||'[]'));
    if(Array.isArray(ids))return mode==='all'?ids:ids.filter(id=>refs.has(id)===(mode==='reference'));
  }catch{}
  return [];
}
function setRepositoryPickerScope(host,repos,ids,refs){
  const known=new Set(repos.map(r=>r.id));
  const all=[...new Set((ids||[]).filter(id=>known.has(id)))];
  host.dataset.ids=JSON.stringify(all);
  host.dataset.referenceIds=JSON.stringify((refs||[]).filter(id=>all.includes(id)));
}
function bindRepositoryAccess(host,selected,refs,apply){
  host.querySelectorAll('[data-repo-mode]').forEach((button,index)=>button.onclick=e=>{
    e.stopPropagation();
    if(button.getAttribute('aria-pressed')==='true')return;
    const id=button.closest('[data-repo-access]').dataset.repoAccess;
    apply(selected,button.dataset.repoMode==='reference'?[...refs,id]:refs.filter(v=>v!==id));
    host.querySelectorAll('[data-repo-mode]')[index]?.focus();
  });
}
function repositoryAccessControl(id,name,reference){
  const t=(zh,en)=>typeof lfT==='function'?lfT(zh,en):zh;
  const label=t(`${name} 的用途`,`Access for ${name}`);
  const modes=[['develop',t('开发','Develop')],['reference',t('仅参考','Reference')]];
  return `<span class="repo-access" role="group" aria-label="${escapeHTML(label)}" data-repo-access="${escapeHTML(id)}">${modes.map(([mode,text])=>`<button type="button" data-repo-mode="${mode}" aria-pressed="${(mode==='reference')===reference}">${text}</button>`).join('')}</span>`;
}
function repositoryAccessHint(){
  const zh='仅参考的仓库用于查阅代码，不建工作分支，不参与交付。';
  return typeof lfT==='function'?lfT(zh,'Reference repositories provide context only. No work branch or delivery.'):zh;
}
function fillIssueRepositories(projectId,issue){
  const project=(state.data.projects||[]).find(p=>p.id===projectId),repos=(state.data.repositories||[]).filter(r=>r.projectId===projectId),box=$('#issueRepoChecks');
  if(!box)return;
  const def=project?.defaultRepositoryId;
  const selected=initialIssueRepositoryIds(project,repos,issue);
  // Keep a saved primary repository first when the catalog order changes.
  const byId=new Map(repos.map(r=>[r.id,r]));
  const ordered=[...new Set([...selected,...byId.keys()])].map(id=>byId.get(id)).filter(Boolean);
  const chosen=new Set(selected);
  box.innerHTML=ordered.map(r=>{
    const reference=issue?.referenceRepositoryIds?.includes(r.id)||false;
    const checked=chosen.has(r.id)?' checked':'';
    return `<div class="repo-scope-row"><label class="repo-check"><input type="checkbox" value="${escapeHTML(r.id)}"${checked}><span data-i18n-skip>${escapeHTML(r.name)} · ${escapeHTML(r.defaultBranch||'') }${r.id===def?lfT('（默认）',' (default)'):''}</span></label>${repositoryAccessControl(r.id,r.name,reference)}</div>`;
  }).join('');
  box.querySelectorAll('[data-repo-mode]').forEach(button=>button.onclick=()=>{
    const group=button.closest('[data-repo-access]');
    group.querySelectorAll('button').forEach(el=>el.setAttribute('aria-pressed',String(el===button)));
    box.onchange();
  });
  const refresh=()=>renderRepositoryScopeActions($('#issueRepoScope'),selectedIssueRepositoryIds('all'),repos,ids=>{
    const selection=new Set(ids);
    box.querySelectorAll('input[type="checkbox"]').forEach(el=>{el.checked=selection.has(el.value)});
    box.onchange();
  });
  box.onchange=()=>{refresh();refreshIssueBaseBranchInput()};
  refresh();
}
function selectedIssueRepositoryIds(mode='develop'){
  return [...document.querySelectorAll('#issueRepoChecks input[type="checkbox"]:checked')].filter(el=>
    mode==='all'||el.closest('.repo-scope-row').querySelector('[data-repo-mode][aria-pressed="true"]')?.dataset.repoMode===mode
  ).map(i=>i.value).filter(Boolean);
}
// Older records stored the configured main branch in baseBranch automatically.
// Apply compatibility only when reading saved issues, never to new form input.
function storedIssueWorkBranch(issue){
  const project=(state.data.projects||[]).find(p=>p.id===issue.projectId);
  const ids=[...new Set([...(issue.repositoryIds||[]),issue.repositoryId].filter(Boolean))];
  if(!ids.length&&!issue.skipDefaultRepository&&project?.defaultRepositoryId)ids.push(project.defaultRepositoryId);
  if(ids.length!==1)return '';
  const repo=(state.data.repositories||[]).find(r=>r.id===ids[0]);
  if(issue.repositoryBranches)return String(issue.repositoryBranches[ids[0]]||'').trim();
  const branch=String(issue.baseBranch||'').trim();
  return branch===String(repo?.defaultBranch||'').trim()?'':branch;
}
function updateIssueBaseBranchInput(input,hint,repositoryIds){
  if(!input)return;
  const repos=(state.data.repositories||[]).filter(r=>(repositoryIds||[]).includes(r.id));
  const ids=JSON.stringify(repos.map(r=>r.id).sort());
  if(repos.length!==1||(input.dataset.repositoryIds&&input.dataset.repositoryIds!==ids))input.value='';
  input.dataset.repositoryIds=ids;
  input.disabled=repos.length!==1;
  const mainBranch=repos.length===1?repos[0].defaultBranch:'';
  const t=(zh,en)=>typeof lfT==='function'?lfT(zh,en):zh;
  input.placeholder=!repos.length?t('请先选择仓库','Select a repository first'):mainBranch?t(`留空从主分支 ${mainBranch} 新建`,`Leave blank to branch from ${mainBranch}`):t('留空从各仓库配置的主分支新建','Leave blank to branch from each repo’s default branch');
  if(hint)hint.textContent=!repos.length?t('本次不检出仓库，也不创建分支。','No repositories will be checked out or branches created.'):repos.length!==1?'指定继续开发分支时请选择一个仓库；留空从各仓库配置的主分支分别新建工作分支。':'留空从配置主分支新建工作分支；填写时直接继续该已有分支，不新建。';
}
function refreshIssueBaseBranchInput(){
  renderIssueRepositoryBranchInputs($('#issueForm')?.elements.baseBranch,$('#issueBaseBranchHint'),$('#issueRepositoryBranches'),selectedIssueRepositoryIds());
}
function selectedIssueRepositoryBranches(input,host){
  const branches={};
  let ids=[];try{ids=JSON.parse(input?.dataset.repositoryIds||'[]')}catch{}
  if(ids.length===1)branches[ids[0]]=input.value.trim();
  host?.querySelectorAll('[data-repository-branch]').forEach(el=>{branches[el.dataset.repositoryBranch]=el.value.trim()});
  return branches;
}
function renderIssueRepositoryBranchInputs(input,hint,host,repositoryIds,branches){
  if(!input||!host)return;
  branches=branches||selectedIssueRepositoryBranches(input,host);
  const repos=repositoryIds.map(id=>(state.data.repositories||[]).find(r=>r.id===id)).filter(Boolean);
  updateIssueBaseBranchInput(input,hint,repositoryIds);
  input.hidden=repos.length>1;
  if(repos.length===1)input.value=branches[repos[0].id]||'';
  if(!repos.length&&((host.id==='issueRepositoryBranches'&&selectedIssueRepositoryIds('reference').length)||(host.id==='importTAPDRepositoryBranches'&&selectedImportTAPDRepositoryIds('reference').length))){
    input.hidden=true;
    if(hint)hint.textContent=repositoryAccessHint();
  }
  host.hidden=repos.length<2;
  const t=(zh,en)=>typeof lfT==='function'?lfT(zh,en):zh;
  host.innerHTML=repos.length<2?'':repos.map(repo=>`<label class="repository-branch-row"><span>${escapeHTML(repo.name)}</span><input class="input" data-repository-branch="${escapeHTML(repo.id)}" aria-label="${escapeHTML(t(`${repo.name} 的继续开发分支`,`Development branch for ${repo.name}`))}" value="${escapeHTML(branches[repo.id]||'')}" placeholder="${escapeHTML(repo.defaultBranch?t(`留空从主分支 ${repo.defaultBranch} 新建`,`Leave blank to branch from ${repo.defaultBranch}`):t('留空从配置主分支新建','Leave blank to branch from default'))}" autocomplete="off"></label>`).join('');
  if(repos.length>1&&hint)hint.textContent='分别填写各仓库的已有功能分支，直接继续开发；留空的仓库从各自配置的主分支新建工作分支。';
}
// The parent picker leaves out the requirement and everything under it, so
// the form cannot offer a loop the server would reject.
function fillIssueRelations(projectId,issue={}){
  const host=$('#issueRelationFields');if(!host)return;
  host.innerHTML=`<div class="form-grid"><div><label>${escapeHTML(lfT('父需求（可选）','Parent requirement (optional)'))}</label><select name="parentId" class="select"></select><small>${escapeHTML(lfT('子需求全部完成后，父需求才能启动集成验收 LOOP。','The parent can start its integration acceptance LOOP only after every child finishes.'))}</small></div><div><label>${escapeHTML(lfT('前置需求（必须先完成）','Prerequisites (must finish first)'))}</label><div id="issueDependsOnChecks" class="repo-checks issue-dependency-checks"></div><small>${escapeHTML(lfT('前置需求完成前不能启动 LOOP，定时 LOOP 也会跳过。','The LOOP cannot start until the prerequisites finish; scheduled LOOPs skip it too.'))}</small></div></div><label class="toggle-row"><input name="autoDispatch" type="checkbox"> ${escapeHTML(lfT('前置需求和子需求全部完成后自动启动 LOOP','Start the LOOP automatically once all prerequisites and children finish'))}</label>`;
  const f=$('#issueForm'),box=$('#issueDependsOnChecks');if(!f?.elements.parentId||!box)return;
  const all=(state.data.issues||[]).filter(x=>x.projectId===projectId&&x.id!==issue.id).sort((a,b)=>(a.number||0)-(b.number||0));
  const below=new Set();
  if(issue.id){
    const queue=[issue.id];
    while(queue.length){const id=queue.shift();for(const x of all)if(x.parentId===id&&!below.has(x.id)){below.add(x.id);queue.push(x.id)}}
  }
  const label=x=>`${issueKeyLabel(x)} ${x.title||''}`;
  const parentId=all.some(x=>x.id===issue.parentId)?issue.parentId:'';
  f.elements.parentId.innerHTML=`<option value="">${escapeHTML(lfT('无（独立需求）','None (standalone)'))}</option>`+all.filter(x=>!below.has(x.id)).map(x=>`<option value="${escapeHTML(x.id)}" data-i18n-skip>${escapeHTML(label(x))}</option>`).join('');
  f.elements.parentId.value=parentId;
  const deps=new Set(issue.dependsOn||[]),above=new Set();
  for(let up=all.find(x=>x.id===issue.parentId);up&&!above.has(up.id);up=all.find(x=>x.id===up.parentId))above.add(up.id);
  const candidates=all.filter(x=>!above.has(x.id)||deps.has(x.id));
  box.innerHTML=candidates.length?candidates.map(x=>`<label class="repo-check"><input type="checkbox" value="${escapeHTML(x.id)}"${deps.has(x.id)?' checked':''}><span data-i18n-skip>${escapeHTML(label(x))}</span><small>${escapeHTML(issueStatusLabel(x.status||'backlog'))}</small></label>`).join(''):`<p class="muted">${escapeHTML(lfT('当前项目还没有其他需求','This project has no other requirements yet'))}</p>`;
  f.elements.autoDispatch.checked=!!issue.autoDispatch;
}
function selectedIssueDependencies(){return [...document.querySelectorAll('#issueDependsOnChecks input[type="checkbox"]:checked')].map(input=>input.value)}
// The relation controls as the editor opened them. A save sends a relation
// field only when it differs from this snapshot, so an editor that did not
// touch the links cannot overwrite a link saved after it read the issue:
// the omitted field keeps whatever the server holds under its save lock.
let issueRelationsBaseline=null;
function snapshotIssueRelations(){
  const f=$('#issueForm');
  if(!f?.elements.parentId&&!$('#issueDependsOnChecks')&&!f?.elements.autoDispatch)return null;
  return{
    parentId:String(f.elements.parentId?.value||''),
    deps:selectedIssueDependencies().sort().join('\n'),
    autoDispatch:!!f.elements.autoDispatch?.checked
  };
}
function issueRelationPayload(f){
  const base=issueRelationsBaseline;
  const parentId=f.elements.parentId?String(f.elements.parentId.value):'';
  const deps=$('#issueDependsOnChecks')?selectedIssueDependencies().sort().join('\n'):'';
  const autoDispatch=f.elements.autoDispatch?!!f.elements.autoDispatch.checked:false;
  if(!base)return{parentId,dependsOn:deps?deps.split('\n'):[],autoDispatch};
  const out={parentId:undefined,dependsOn:undefined,autoDispatch:undefined};
  if(parentId!==base.parentId)out.parentId=parentId;
  if(deps!==base.deps)out.dependsOn=deps?deps.split('\n'):[];
  if(autoDispatch!==base.autoDispatch)out.autoDispatch=autoDispatch;
  return out;
}
function fillIssueAssignees(projectId,value=''){
  const f=$('#issueForm'),picker=$('#issueAssigneePicker');if(!f||!picker)return;
  const project=(state.data.projects||[]).find(p=>p.id===projectId),selected=Number(value)||Number(state.currentUser?.id)||Number(project?.ownerId)||0;
  picker.innerHTML=userCombobox('assigneeUserId',selected,'使用项目 Owner');
  bindUserSearches(f);
}
function fillIssueRunners(projectId,value=''){
  const select=$('#issueForm')?.elements?.executionRunnerId;if(!select)return;
  const hint=$('#issueExecutionRunnerHint');
  if(hint)hint.textContent=lfT('指定后，这个需求启动的整条 LOOP（含子 LOOP）都在这台机器上运行，优先于 LOOP 步骤和角色上绑定的机器。','When set, every LOOP this requirement starts, including nested LOOPs, runs on this machine instead of the machines bound on LOOP steps and roles.');
  void loadProjectRunnerOptions(select,projectId,value,lfT('跟随 LOOP 绑定（默认）','Follow the LOOP binding (default)'));
}
// Editing from the detail drawer goes back to it, on the tab it came from,
// after save or cancel; editing from the list stays on the list.
function rememberIssueEditReturn(issueId,scrollTop){state.issueEditReturn={id:String(issueId),tab:state.issueDetailTab||'',scrollTop}}
function takeIssueEditReturn(id){const back=state.issueEditReturn;state.issueEditReturn=null;return back&&(!id||back.id===String(id))?back:null}
function returnFromIssueEdit(id,saved=false){
  const back=takeIssueEditReturn(id);
  if(back)openIssueDetail(back.id,back.tab||undefined,{scrollTop:back.scrollTop,saved});
  return !!back;
}
// The close button, Escape and the backdrop all cancel the editor the same way.
function cancelIssueEdit(){
  resetIssueEditAttachments();
  $('#issueModal').classList.remove('open');
  returnFromIssueEdit();
}
// The editor lists the LOOPs of the project the requirement is saved to:
// another project's private LOOP cannot run it (the server refuses it too).
function fillIssueWorkflowOptions(projectId,noLoop){
  const select=$('#issueForm').elements.workflowId;
  const defaultWorkflow=noLoop?lfT('不使用 LOOP','No LOOP'):lfT('使用来源默认流程',"Use source's default LOOP");
  select.innerHTML=`<option value="">${escapeHTML(defaultWorkflow)}</option>`+runnableWorkflowOptions(projectId).map(w=>`<option value="${escapeHTML(w.id)}" data-i18n-skip>${escapeHTML(workflowDisplayName(w))}</option>`).join('');
}
function openIssue(issue=null){
  if(issue&&issueManuallyClosed(issue))return toast(lfT('请先重新打开需求再编辑','Reopen the requirement before editing'),'warn');
  state.issueEditReturn=null;
  state.selectedIssue=issue?.id||null;
  const f=$('#issueForm'),projects=state.data.projects||[];
  const v=issue||{id:'',projectId:state.projectFilter||projects[0]?.id||'',title:'',description:'',priority:'medium',status:'backlog',workflowId:'',repositoryId:'',repositoryIds:[],baseBranch:''};
  f.elements.projectId.innerHTML=projects.map(p=>`<option value="${escapeHTML(p.id)}" data-i18n-skip>${escapeHTML(projectDisplayName(p))}</option>`).join('');
  // A requirement delivered without a LOOP runs no default flow, so the empty
  // choice says so; picking a LOOP here switches it to LOOP delivery.
  fillIssueWorkflowOptions(v.projectId,issueWithoutSOP(v));
  ['id','projectId','title','description','priority','status','workflowId','baseBranch','tapdId'].forEach(k=>f.elements[k].value=v[k]||'');
  f.elements.baseBranch.value=storedIssueWorkBranch(v);
  f.elements.automationIgnored.checked=v.automationState==='ignored';
  fillIssueRepositories(v.projectId,issue);
  fillIssueAssignees(v.projectId,v.assigneeUserId||'');
  fillIssueRunners(v.projectId,v.executionRunnerId||'');
  fillIssueRelations(v.projectId,v);
  // Snapshot after the controls render: the baseline the editor opened with,
  // kept as-is across a project switch so a move still clears the links.
  issueRelationsBaseline=v.id?snapshotIssueRelations():null;
  f.elements.workflowId.disabled=false;
  if(!f.elements.workflowId.value)f.elements.workflowId.value=defaultSOPForIssue(v);
  let workflowTouched=Boolean(v.workflowId);
  f.elements.workflowId.onchange=()=>{workflowTouched=true};
  delete f.elements.baseBranch.dataset.repositoryIds;
  renderIssueRepositoryBranchInputs(f.elements.baseBranch,$('#issueBaseBranchHint'),$('#issueRepositoryBranches'),selectedIssueRepositoryIds(),v.repositoryBranches||{[v.repositoryId]:storedIssueWorkBranch(v)});
  f.elements.projectId.onchange=()=>{const projectId=f.elements.projectId.value,picked=f.elements.workflowId.value;fillIssueWorkflowOptions(projectId,issueWithoutSOP(v));if(workflowTouched&&picked&&[...f.elements.workflowId.options].some(o=>o.value===picked))f.elements.workflowId.value=picked;else f.elements.workflowId.value=defaultSOPForIssue({...v,projectId});fillIssueRepositories(projectId);fillIssueAssignees(f.elements.projectId.value,'');fillIssueRunners(f.elements.projectId.value,'');fillIssueRelations(projectId,{id:v.id});renderIssueRepositoryBranchInputs(f.elements.baseBranch,$('#issueBaseBranchHint'),$('#issueRepositoryBranches'),selectedIssueRepositoryIds(),{})};
  $('#issueModalTitle').textContent=issue?`${issueKeyFor(v,projects.find(p=>p.id===v.projectId))} ${v.title}`:'新建工作项';
  const task=(state.data.tasks||[]).find(t=>t.id===v.latestTaskId);
  let stateHtml=task?`最近任务 ${escapeHTML(task.id)} · ${taskStatusLabel(task.status)} · Run ${escapeHTML(task.runId)}`:'';
  if(v.automationState==='ignored')stateHtml+=`${stateHtml?'<br>':''}定时 LOOP：<b>已忽略</b>`;
  const waitingFor=issue?issuePrerequisiteBlockReason(v):'';
  if(waitingFor)stateHtml+=`${stateHtml?'<br>':''}${escapeHTML(lfT('暂不能启动 LOOP','Cannot start the LOOP yet'))}：<b>${escapeHTML(waitingFor)}</b>`;
  if(v.deliveryState==='merged')stateHtml+=`${stateHtml?'<br>':''}交付状态：<b>${escapeHTML(deliveryLockedLabel(v))}，需要重新打开后才能触发</b>`;
  if(v.externalRef){stateHtml+=`<br>外部来源: <b>${escapeHTML(v.externalRef.source)}</b> · <a href="${escapeHTML(safeURL(v.externalRef.externalUrl))}" target="_blank" rel="noopener noreferrer">${escapeHTML(v.externalRef.externalId)}</a> · 状态: ${escapeHTML(v.externalRef.externalState||'—')}`}
  $('#issueTaskState').innerHTML=stateHtml;
  const reopenBtn=$('#reopenDeliveredIssue'),dispatchBtn=$('#dispatchIssue');
  if(reopenBtn){
    const locked=issue&&issueCanReopen(v);
    reopenBtn.hidden=!locked;
    reopenBtn.onclick=locked?()=>reopenDeliveredIssue(issue.id):null;
  }
  if(dispatchBtn)dispatchBtn.style.display=issue&&!issueExecutionBlocked(v)&&!issuePrerequisiteBlockReason(v)?'':'none';
  const isNew=!issue?.id,box=$('#issueSyncTargetBox'),note=$('#issueBoundNote');
  const manualBinding=$('#issueManualTapdBinding');
  const showManualBinding=()=>{if(manualBinding)manualBinding.hidden=true};
  if(box){
    box.hidden=true;
    box.querySelectorAll('input[name="syncTarget"]').forEach(el=>{
      el.checked=isNew&&el.value==='local';
      el.required=isNew;
      el.onchange=()=>{showManualBinding();if(!workflowTouched)f.elements.workflowId.value=defaultSOPForIssue({source:el.value,kind:el.value==='gongfeng'?'issue':'requirement',projectId:f.elements.projectId.value})};
    });
  }
  showManualBinding();
  if(note){note.hidden=isNew||!v.externalRef;const text=$('#issueBoundNoteText');if(text&&v.externalRef){const src=v.externalRef.source==='gitlab'?'GitLab':v.externalRef.source==='jira'?'Jira':v.externalRef.source==='github'?'GitHub Issue':v.externalRef.source==='tapd'?'TAPD':v.externalRef.source==='gongfeng'?'工蜂 Issue':'外部';const id=v.externalRef.externalIid||v.externalRef.externalId||'';text.innerHTML=`已关联 ${src} <b>${escapeHTML(String(id))}</b>。保存只改本平台记录，不会回写外部单据。`}}
  const submit=document.querySelector('#issueForm button[type="submit"]');
  if(submit)submit.textContent=isNew?'创建需求':'保存';
  setupIssueEditRichInput(issue);
  $('#issueModal').classList.add('open');
}
let issueEditAttachmentsState={issueId:'',items:[]};
function resetIssueEditAttachments(issueId=''){
  issueEditAttachmentsState.items.forEach(item=>{if(item.isPending&&item.url)URL.revokeObjectURL(item.url)});
  issueEditAttachmentsState={issueId,items:[]};
  return issueEditAttachmentsState;
}
// Attachment uploads to existing requirements, from the editor or the detail
// drawer. A run freezes attachments when it is created, so starting one waits
// for these first.
const issueAttachmentUploads=new Map();
function issueAttachmentUploadState(issueId){
  let uploads=issueAttachmentUploads.get(issueId);
  if(!uploads)issueAttachmentUploads.set(issueId,uploads={pending:new Set(),failed:0});
  return uploads;
}
function issueAttachmentUploadFailures(issueId){return issueAttachmentUploadState(issueId).failed}
// upload resolves to false on failure.
async function trackIssueAttachmentUpload(issueId,upload){
  const uploads=issueAttachmentUploadState(issueId);
  uploads.pending.add(upload);
  try{
    const ok=await upload;
    if(!ok)uploads.failed++;
    return ok;
  }finally{uploads.pending.delete(upload)}
}
// Waits until no upload is in flight, including ones started while waiting.
// False when any upload failed after failedBefore was read.
async function settleIssueAttachmentUploads(issueId,failedBefore,onWait){
  const uploads=issueAttachmentUploadState(issueId);
  while(uploads.pending.size){
    onWait?.();
    await Promise.all([...uploads.pending]);
  }
  return uploads.failed===failedBefore;
}
async function updateIssueEditAttachments(issueId, update, message){
  if(state.issueDetailData?.issue?.id===issueId){
    state.issueDetailData.attachments=update(state.issueDetailData.attachments||[]);
  }
  const edit=issueEditAttachmentsState;
  if(edit.issueId!==issueId)return;
  await edit.loading;
  if(edit!==issueEditAttachmentsState)return;
  edit.items=update(edit.items).map(att=>mapServerIssueAttachment(issueId,att));
  renderIssueEditAttachments();
  toast(message,'ok');
}
function renderIssueEditAttachments(){
  const list=$('#issueEditAttachments');
  if(!list||typeof renderReqAttachmentTray!=='function')return;
  const edit=issueEditAttachmentsState;
  renderReqAttachmentTray(list,edit.items,{
    onRemove:async index=>{
      const item=edit.items[index];
      if(!item)return;
      if(item.isPending){
        if(item.url)URL.revokeObjectURL(item.url);
        edit.items.splice(index,1);
        renderIssueEditAttachments();
        return;
      }
      try{
        await api(`/api/issues/${encodeURIComponent(edit.issueId)}/attachments/${encodeURIComponent(item.id)}`,{method:'DELETE'});
        await updateIssueEditAttachments(edit.issueId,items=>items.filter(a=>a.id!==item.id),'已移除附件');
      }catch(err){if(edit===issueEditAttachmentsState)toast(err.message,'err')}
    },
    onInsertMarkdown:async item=>{
      try{
        const text=(await resolveReqAssetText(item)).trim();
        if(edit!==issueEditAttachmentsState)return;
        if(!text)return toast('该 Markdown 文件没有文字内容');
        const ta=$('#issueForm')?.elements?.description;
        if(!ta)return;
        const cur=ta.value.trim();
        ta.value=cur?`${cur}\n\n${text}`:text;
        const prev=$('#issueEditMarkdownPreview');
        if(prev&&!prev.hidden){
          prev.innerHTML=renderRequirementMarkdown(ta.value)||'<p class="req-preview-empty">暂无文字描述</p>';
          enhanceMarkdownHtmlBlocks(prev);
        }
        toast(`已将 ${item.name} 填入说明`,'ok');
      }catch(err){if(edit===issueEditAttachmentsState)toast('读取 Markdown 失败：'+(err?.message||''),'err')}
    },
  });
}
function mapServerIssueAttachment(issueId,att){
  return {
    id:att.id,
    name:att.name,
    kind:att.kind||'file',
    mediaType:att.mediaType||'',
    size:Number(att.size)||0,
    url:att.kind==='image'?issueAttachmentURL(issueId,att.id):'',
    previewUrl:att.kind==='html'?issueAttachmentURL(issueId,att.id,{preview:'1'}):'',
    textUrl:(att.kind==='markdown'||att.kind==='html'||isTextPreviewableAttachment(att.name,att.kind))?issueAttachmentURL(issueId,att.id,{preview:'1'}):'',
    downloadUrl:issueAttachmentURL(issueId,att.id,{download:'1'}),
    isPending:false,
  };
}
async function addIssueEditFiles(files){
  const edit=issueEditAttachmentsState;
  const {accepted,error}=validateReqAttachmentAddition(edit.items,files);
  if(error)toast(error,'err');
  if(!accepted.length)return;
  const issueId=edit.issueId;
  if(issueId){
    const form=new FormData();
    accepted.forEach(item=>form.append('attachments',item.file,item.name||item.file.name||'attachment'));
    await trackIssueAttachmentUpload(issueId,(async()=>{
      try{
        const added=await api(`/api/issues/${encodeURIComponent(issueId)}/attachments`,{method:'POST',body:form})||[];
        const addedIDs=new Set(added.map(a=>a.id));
        await updateIssueEditAttachments(issueId,items=>[...items.filter(a=>!addedIDs.has(a.id)),...added],`已上传 ${added.length} 个附件`);
        return true;
      }catch(err){
        if(edit===issueEditAttachmentsState)toast(err.message,'err');
        return false;
      }finally{
        accepted.forEach(item=>{if(item.url)URL.revokeObjectURL(item.url)});
      }
    })());
    return;
  }
  accepted.forEach(item=>{item.isPending=true});
  edit.items.push(...accepted);
  renderIssueEditAttachments();
}
function setupIssueEditRichInput(issue){
  const issueId=issue?.id||'';
  const edit=resetIssueEditAttachments(issueId);
  const f=$('#issueForm');
  const ta=f?.elements?.description;
  const prev=$('#issueEditMarkdownPreview');
  const toggle=$('#issueEditPreviewToggle');
  if(prev&&ta&&toggle){
    prev.hidden=true;
    ta.hidden=false;
    toggle.setAttribute('aria-pressed','false');
    toggle.textContent='预览 Markdown';
    toggle.onclick=()=>{
      const show=prev.hidden;
      prev.hidden=!show;
      ta.hidden=show;
      toggle.setAttribute('aria-pressed',String(show));
      toggle.textContent=show?'继续编辑':'预览 Markdown';
      if(show){
        prev.innerHTML=renderRequirementMarkdown(ta.value.trim())||'<p class="req-preview-empty">暂无文字说明</p>';
        enhanceMarkdownHtmlBlocks(prev);
      }else prev.replaceChildren();
    };
    if(!ta.dataset.richBound){
      ta.dataset.richBound='1';
      ta.addEventListener('paste',e=>{
        const cb=e.clipboardData;if(!cb)return;
        const files=Array.from(cb.files||[]);
        const picked=(files.length?files:Array.from(cb.items||[]).filter(i=>i.kind==='file').map(i=>i.getAsFile())).filter(Boolean);
        if(!picked.length)return;
        e.preventDefault();
        const text=cb.getData('text/plain');
        if(text)ta.setRangeText(text,ta.selectionStart,ta.selectionEnd,'end');
        void addIssueEditFiles(picked);
      });
      ta.addEventListener('dragover',e=>{if(Array.from(e.dataTransfer?.types||[]).includes('Files'))e.preventDefault()});
      ta.addEventListener('drop',e=>{
        const files=Array.from(e.dataTransfer?.files||[]);
        if(!files.length)return;
        e.preventDefault();
        void addIssueEditFiles(files);
      });
    }
  }
  const attachBtn=$('#issueEditAttachBtn');
  const fileInput=$('#issueEditFileInput');
  const htmlBtn=$('#issueEditHtmlBtn');
  if(attachBtn&&fileInput){
    attachBtn.onclick=()=>fileInput.click();
    fileInput.onchange=e=>{
      const files=Array.from(e.target.files||[]);
      e.target.value='';
      if(files.length)void addIssueEditFiles(files);
    };
  }
  if(htmlBtn){
    htmlBtn.onclick=()=>openHtmlPrototypeComposer(file=>{
      if(edit===issueEditAttachmentsState)void addIssueEditFiles([file]);
    });
  }
  renderIssueEditAttachments();
  if(issueId){
    edit.loading=api(`/api/issues/${encodeURIComponent(issueId)}/attachments`,{silent:true}).then(items=>{
      if(edit!==issueEditAttachmentsState)return;
      edit.items=(items||[]).map(a=>mapServerIssueAttachment(issueId,a));
      renderIssueEditAttachments();
    }).catch(()=>{});
  }
}
function issueFromForm(){
  const f=$('#issueForm'),id=f.elements.id.value,old=canonicalIssue(id);
  const assigneeUserId=Number(f.elements.assigneeUserId?.value)||0;
  const syncTarget=document.querySelector('#issueForm [name="syncTarget"]:checked')?.value||'';
  const source=old.source||(id?'local':syncTarget);
  const selectedWorkflow=f.elements.workflowId.value;
  const workflowId=selectedWorkflow||defaultSOPForIssue({...old,source,projectId:f.elements.projectId.value});
  const sopMode=selectedWorkflow&&issueWithoutSOP(old)?'sop':old.sopMode;
  const repositoryIds=selectedIssueRepositoryIds(),status=f.elements.status.value;
  const closeSource=status==='closed'?(old.status==='closed'?old.closeSource||'manual':'manual'):'';
  return {...old,id,projectId:f.elements.projectId.value,title:f.elements.title.value.trim(),description:f.elements.description.value,priority:f.elements.priority.value,status,closeSource,automationState:f.elements.automationIgnored.checked?'ignored':'eligible',source,workflowId,sopMode,repositoryId:repositoryIds[0]||'',repositoryIds,referenceRepositoryIds:selectedIssueRepositoryIds('reference'),skipDefaultRepository:!repositoryIds.length,baseBranch:f.elements.baseBranch.value.trim(),repositoryBranches:selectedIssueRepositoryBranches(f.elements.baseBranch,$('#issueRepositoryBranches')),executionRunnerId:f.elements.executionRunnerId?.value||'',assigneeUserId,tapdId:source==='local'?f.elements.tapdId.value.trim():'',externalRef:trackerRefOf(old)||old.externalRef||undefined,...issueRelationPayload(f)};
}

// ParseGongfengRepoURL 与后端 domain.ParseGongfengRepoURL 保持一致：把粘贴的
// 将完整的仓库链接和克隆地址解析成统一的仓库信息。
// repoDisplayPath shows host/path for a parsed repository, e.g. github.com/owner/name.
function repoDisplayPath(info,fallback=''){return info?.provider==='ssh'?(info.project||info.cloneUrl||fallback):info?.webUrl?String(info.webUrl).replace(/^https?:\/\//,''):String(fallback||'')}
function repoProviderLabel(info){
  const labels={ssh:'Git SSH',http:'Git HTTP',https:'Git HTTPS',github:'GitHub',gongfeng:'工蜂'};
  return labels[info?.provider]||'Git';
}
function parseGongfengRepoURL(raw){
  const sshInfo=globalThis.LoopForgeGitSSH?.(raw);if(sshInfo)return sshInfo;
  if(globalThis.LoopForgeExplicitHTTPClone(raw))return globalThis.LoopForgeGitHTTPRepository(raw);
  const managed=globalThis.LoopForgeGongfengRepository?.(raw,state.data?.gongfengHost);if(managed)return managed;
  let publicURL=String(raw||'').trim().replace(/^git clone /,'').replace(/^github:/,'https://github.com/').replace(/^(?:git@github\.com:|ssh:\/\/git@github\.com(?::22)?\/)/,'https://github.com/');
  if(publicURL.startsWith('github.com/'))publicURL='https://'+publicURL;
  try{const u=new URL(publicURL);if(u.hostname==='github.com'&&!u.username&&!u.password&&['http:','https:'].includes(u.protocol)){const parts=u.pathname.split('/').filter(Boolean),owner=parts[0],name=(parts[1]||'').replace(/\.git$/,'');if(parts.length>=2&&/^[A-Za-z0-9_.-]+$/.test(owner)&&/^[A-Za-z0-9_.-]+$/.test(name)&&!['.','..'].includes(owner)&&!['.','..'].includes(name))return {project:'github:'+owner+'/'+name,name,webUrl:'https://github.com/'+owner+'/'+name,cloneUrl:'https://github.com/'+owner+'/'+name+'.git',provider:'github'}}}catch(_){}

  return globalThis.LoopForgeGitHTTPRepository(raw);
}
// fillRepositoryFromLink 把解析结果填进空缺字段；显式填过的字段不覆盖。
function fillRepositoryFromLink(url,fill){
  const info=parseGongfengRepoURL(url);
  if(!info)return false;
  fill.gongfengProjectId=['ssh','http','https'].includes(info.provider)?'':info.project;
  if(!String(fill.name||'').trim())fill.name=info.name;
  fill.webUrl=info.provider==='ssh'&&fill.cloneUrl===info.cloneUrl?fill.webUrl:info.webUrl;
  fill.cloneUrl=info.cloneUrl;
  return true;
}
function renderRepositoryCredentialHint(){
  const host=$('#repositoryCredentialHint');if(!host)return;
  const remote=parseGongfengRepoURL($('#repositoryForm')?.elements.repoUrl?.value),ssh=remote?.provider==='ssh',user=userById(state.currentUser?.id)||{};
  host.classList.toggle('git-ssh-missing',ssh);
  host.classList.toggle('repository-credential-hint',!ssh);
  if(ssh){host.setAttribute('role','alert');return renderGitSSHMissingHint(host,remote)}
  host.sshHintVersion=(host.sshHintVersion||0)+1;
  host.hidden=false;
  host.removeAttribute('role');
  const configured=!!user.gitHttpCredentialsConfigured;
  const title=configured?'已配置 Git 访问令牌':'仓库可以先保存，代码任务还需要 Token';
  const message=configured?'请确认 Token 已获得目标仓库的访问和写入权限。LOOP 使用需求责任人的 Token，未指定时使用项目 Owner 的 Token。':'使用仓库进行需求分析、访问私有代码或提交 PR 前，请先配置 Git 访问令牌。LOOP 使用需求责任人的 Token，未指定时使用项目 Owner 的 Token。';
  host.dataset.configured=String(configured);
  host.innerHTML=`<div><b>${escapeHTML(title)}</b><p>${escapeHTML(message)}</p></div><button type="button" class="button ghost small" data-repository-configure-token>${configured?'个人设置':'配置 Git 访问令牌'}</button>`;
  host.querySelector('[data-repository-configure-token]').onclick=()=>{
    $('#repositoryModal').classList.remove('open');gotoCredential('gitHttpCredentials');
  };
}
function renderRepositoryList(){renderRepositoryCredentialHint();const project=(state.data.projects||[]).find(p=>p.id===state.projectFilter),repos=(state.data.repositories||[]).filter(r=>r.projectId===state.projectFilter);$('#repositoryProjectHint').textContent=lfT(`当前项目：${project?.name||'—'}。粘贴 GitHub 链接或 Git SSH 地址；集成分支用于检查多个 LOOP 执行后是否存在合并冲突，可留空。`,`Project: ${project?.name||'—'}. Paste a GitHub URL or Git SSH address; integration branch checks merge conflicts across LOOP runs (optional).`);$('#repositoryList').innerHTML=repos.map(r=>`<button type="button" data-edit-repo="${escapeHTML(r.id)}"><b data-i18n-skip>${escapeHTML(r.name)}</b><span>${escapeHTML(r.gongfengProjectId||r.cloneUrl)} · 主分支 ${escapeHTML(r.defaultBranch||'master')} · 集成分支 ${escapeHTML(r.integrateBranch||'未配置')}</span><em>${project?.defaultRepositoryId===r.id?'默认仓库':'编辑'}</em></button>`).join('')||'<p>当前项目还没有绑定代码仓库。</p>';$('#repositoryList').querySelectorAll('[data-edit-repo]').forEach(b=>b.onclick=()=>fillRepositoryForm((state.data.repositories||[]).find(r=>r.id===b.dataset.editRepo)))}
function fillRepositoryForm(repo={}){const f=$('#repositoryForm');['id','name','gongfengProjectId','webUrl','cloneUrl','localPath'].forEach(k=>{if(f.elements[k])f.elements[k].value=repo[k]||''});if(f.elements.repoUrl)f.elements.repoUrl.value=globalThis.LoopForgeGitRepositoryReference(repo);
  const nameField=$('#repositoryNameField');if(nameField)nameField.hidden=!repo.id;f.elements.defaultBranch.value=repo.defaultBranch||'master';f.elements.integrateBranch.value=repo.integrateBranch||'';const project=(state.data.projects||[]).find(p=>p.id===state.projectFilter);f.elements.makeDefault.checked=!project?.defaultRepositoryId||project.defaultRepositoryId===repo.id;if(f.elements.repoUrl){f.elements.repoUrl.oninput=renderRepositoryCredentialHint;f.elements.repoUrl.onchange=()=>{renderRepositoryCredentialHint();const form=f.elements,fill={name:form.name.value,gongfengProjectId:form.gongfengProjectId.value,webUrl:form.webUrl.value,cloneUrl:form.cloneUrl.value};if(fillRepositoryFromLink(form.repoUrl.value,fill)){form.name.value=fill.name;form.gongfengProjectId.value=fill.gongfengProjectId;form.webUrl.value=fill.webUrl;form.cloneUrl.value=fill.cloneUrl}}};renderRepositoryCredentialHint()}
function openRepositoryModal(){if(!state.projectFilter)return toast('请先选择项目');gitSSHKeyCache=null;fillRepositoryForm();renderRepositoryList();$('#repositoryModal').classList.add('open')}
async function saveRepository(e){e.preventDefault();const f=e.currentTarget,project=(state.data.projects||[]).find(p=>p.id===state.projectFilter);if(f.elements.repoUrl){const fill={name:f.elements.name.value,gongfengProjectId:f.elements.gongfengProjectId.value,webUrl:f.elements.webUrl.value,cloneUrl:f.elements.cloneUrl.value};if(fillRepositoryFromLink(f.elements.repoUrl.value,fill)){f.elements.name.value=fill.name;f.elements.gongfengProjectId.value=fill.gongfengProjectId;f.elements.webUrl.value=fill.webUrl;f.elements.cloneUrl.value=fill.cloneUrl}}const payload={id:f.elements.id.value,projectId:state.projectFilter,provider:(parseGongfengRepoURL(f.elements.repoUrl?.value)?.provider||'gongfeng'),name:f.elements.name.value.trim(),gongfengProjectId:f.elements.gongfengProjectId.value.trim(),webUrl:f.elements.webUrl.value.trim(),cloneUrl:f.elements.cloneUrl.value.trim(),defaultBranch:f.elements.defaultBranch.value.trim(),integrateBranch:f.elements.integrateBranch.value.trim(),localPath:f.elements.localPath.value.trim(),repoUrl:f.elements.repoUrl?f.elements.repoUrl.value.trim():''};try{const repo=await api('/api/repositories',{method:payload.id?'PUT':'POST',body:JSON.stringify(payload)}),idx=(state.data.repositories||[]).findIndex(r=>r.id===repo.id);if(idx>=0)state.data.repositories[idx]=repo;else(state.data.repositories||(state.data.repositories=[])).push(repo);if(f.elements.makeDefault.checked&&project){const saved=await api('/api/projects',{method:'PUT',body:JSON.stringify({...project,defaultRepositoryId:repo.id})});if(saved&&saved.id){const pi=(state.data.projects||[]).findIndex(p=>p.id===saved.id);if(pi>=0)state.data.projects[pi]=saved;project.defaultRepositoryId=repo.id}else project.defaultRepositoryId=repo.id}fillRepositoryForm(repo);renderRepositoryList();renderIssues();toast(repo.provider==='ssh'?'仓库已保存；检出和推送使用 Git SSH 密钥。':(userById(state.currentUser?.id)||{}).gitHubCredentialConfigured?'Git 仓库绑定已保存':'仓库已保存；配置 Git 访问令牌 后才能进行代码交付。')}catch(err){toast(err.message)}}
function fillImportTAPDWorkflow(){
  const select=$('#importTAPDWorkflow');
  if(!select)return;
  const opts=runnableWorkflowOptions();
  const selected=defaultSOPForIssue({projectId:state.projectFilter,source:'tapd',kind:'requirement'});
  const chosen=opts.some(w=>w.id===selected)?selected:(opts[0]?.id||'');
  select.innerHTML=opts.map(w=>`<option value="${escapeHTML(w.id)}" ${w.id===chosen?'selected':''} data-i18n-skip>${escapeHTML(w.name)}</option>`).join('')||'<option value="">暂无可选 LOOP</option>';
}
function fillImportTAPDRepository(){
  const host=$('#importTAPDRepository');
  if(!host)return;
  host.dataset.ids='[]';
  host.dataset.referenceIds='[]';
  const branches=$('#importTAPDRepositoryBranches');if(branches)branches.innerHTML='';
  renderImportTAPDRepositoryPicker();
}
function selectedImportTAPDRepositoryIds(mode='all'){
  return repositoryPickerIds($('#importTAPDRepository'),mode);
}
function setImportTAPDRepositoryIds(ids,refs=selectedImportTAPDRepositoryIds('reference')){
  const host=$('#importTAPDRepository');
  if(!host)return;
  const repos=(state.data.repositories||[]).filter(r=>r.projectId===state.projectFilter);
  setRepositoryPickerScope(host,repos,ids,refs);
  renderImportTAPDRepositoryPicker();
}
function renderImportTAPDRepositoryPicker(){
  const host=$('#importTAPDRepository');
  if(!host)return;
  const repos=(state.data.repositories||[]).filter(r=>r.projectId===state.projectFilter);
  const selected=selectedImportTAPDRepositoryIds(),refs=selectedImportTAPDRepositoryIds('reference');
  const chosen=new Set(selected);
  const leftover=repos.filter(r=>!chosen.has(r.id));
  const tags=selected.map(id=>{
    const name=repos.find(r=>r.id===id)?.name||id;
    return `<span class="repo-picker-tag"><span class="repo-picker-name" data-i18n-skip>${escapeHTML(name)}</span>${repositoryAccessControl(id,name,refs.includes(id))}<button type="button" data-remove-repo="${escapeHTML(id)}" aria-label="${escapeHTML('移除 '+name)}">×</button></span>`;
  }).join('');
  const options=leftover.map(r=>`<option value="${escapeHTML(r.id)}" data-i18n-skip>${escapeHTML(r.name)}</option>`).join('');
  const placeholder=!repos.length?'暂无可选仓库':(!leftover.length?'已全部选择':'选择仓库');
  host.innerHTML=`<div class="repo-picker-field">${tags}<select class="repo-picker-select"${leftover.length?'':' disabled'}><option value="">${placeholder}</option>${options}</select></div>`;
  bindRepositoryAccess(host,selected,refs,setImportTAPDRepositoryIds);
  host.querySelectorAll('[data-remove-repo]').forEach(b=>b.onclick=()=>setImportTAPDRepositoryIds(selected.filter(id=>id!==b.dataset.removeRepo)));
  const sel=host.querySelector('select');
  if(sel)sel.onchange=()=>{if(!sel.value)return;setImportTAPDRepositoryIds([...selected,sel.value])};
  renderIssueRepositoryBranchInputs($('#importTAPDBaseBranch'),$('#importTAPDBaseBranchHint'),$('#importTAPDRepositoryBranches'),selectedImportTAPDRepositoryIds('develop'));
}
function openImportTAPDModal(){
  if(!state.projectFilter)return toast('请先在顶部选择一个项目');
  const input=$('#importTAPDURL');if(input)input.value='';
  const baseBranch=$('#importTAPDBaseBranch');if(baseBranch)baseBranch.value='';
  fillImportTAPDWorkflow();
  fillImportTAPDRepository();
  $('#importTAPDModal').classList.add('open');
  setTimeout(()=>input?.focus(),0);
}
async function importTAPDStory(e){
  e.preventDefault();
  const url=$('#importTAPDURL')?.value.trim();
  if(!url)return toast('请粘贴 TAPD 工作项链接或分享文本');
  if(!state.projectFilter)return toast('请先选择项目');
  const repositoryIds=selectedImportTAPDRepositoryIds('develop'),referenceRepositoryIds=selectedImportTAPDRepositoryIds('reference');
  if(!repositoryIds.length&&!referenceRepositoryIds.length)return toast('请至少选择一个代码仓库');
  const button=$('#confirmImportTAPD');
  try{
    if(button){button.disabled=true;button.textContent='正在导入…'}
    const workflowId=$('#importTAPDWorkflow')?.value.trim();
    const baseBranch=$('#importTAPDBaseBranch')?.value.trim()||'';
    const repositoryBranches=selectedIssueRepositoryBranches($('#importTAPDBaseBranch'),$('#importTAPDRepositoryBranches'));
    const issue=await api('/api/issues/import-tapd',{method:'POST',body:JSON.stringify({projectId:state.projectFilter,url,workflowId:workflowId||undefined,repositoryIds,referenceRepositoryIds,repositoryId:repositoryIds[0],baseBranch,repositoryBranches})});
    const idx=(state.data.issues||[]).findIndex(i=>i.id===issue.id);
    if(idx>=0)state.data.issues[idx]=issue;else (state.data.issues||(state.data.issues=[])).unshift(issue);
    invalidateIssueSnapshots();
    $('#importTAPDModal').classList.remove('open');
    renderIssues();
    toast(`已导入 TAPD 工作项：${issue.title||issue.id}`,'ok');
    if(issue.id)openIssueDetail(issue.id);
  }catch(err){toast(err.message)}
  finally{if(button){button.disabled=false;button.textContent='导入'}}
}
function canonicalIssue(id){
  id=String(id||'').trim();
  if(!id)return {};
  return (state.data.issues||[]).find(i=>i.id===id)||(state.issueDetailData?.issue?.id===id?state.issueDetailData.issue:{})||{};
}
function trackerRefOf(issue){
  const ref=issue?.externalRef;
  if(ref&&(ref.externalId||ref.externalIid))return ref;
  return undefined;
}
async function persistIssue(issue){
  const id=String(issue.id||'').trim();
  const prior=canonicalIssue(id);
  const payload={...prior,...issue,id};
  if(prior.source)payload.source=prior.source;
  const bound=trackerRefOf(prior)||trackerRefOf(payload);
  if(bound)payload.externalRef=bound;
  else if(payload.externalRef&&!(payload.externalRef.externalId||payload.externalRef.externalIid))delete payload.externalRef;
  delete payload.syncTarget;
  delete payload.operations;
  const isNew=!id;
  if(isNew){
    const target=issue.syncTarget||document.querySelector('#issueForm [name="syncTarget"]:checked')?.value;
    if(!target)throw new Error('新建必须选择创建方式');
    payload.syncTarget=target;
  }
  const edit=issueEditAttachmentsState;
  const pending=isNew?edit.items.filter(i=>i.isPending&&i.file):[];
  let reqBody=JSON.stringify(payload);
  if(pending.length){
    const form=new FormData();
    form.append('issue',reqBody);
    pending.forEach(item=>form.append('attachments',item.file,item.name||item.file.name||'attachment'));
    reqBody=form;
  }
  const saved=await api('/api/issues',{method:isNew?'POST':'PUT',body:reqBody});
  if(pending.length&&edit===issueEditAttachmentsState){
    pending.forEach(item=>{if(item.url)URL.revokeObjectURL(item.url)});
    edit.items=edit.items.filter(item=>!pending.includes(item));
  }
  rememberIssue(saved, id);
  return saved;
}
function legacyIssueDispatchConfirmation(task){
  if(!task||String(task.workflowId||'').trim())return null;
  const active=['queued','dispatched','running'].includes(task.status);
  return {
    title:lfT('启动所选 LOOP','Start the selected LOOP'),
    message:active
      ?lfT('此需求有一条进行中的旧任务，未记录 LOOP。仍要启动所选 LOOP 吗？','An older task is still in progress and its LOOP was not recorded. Start the selected LOOP?')
      :lfT('此需求的旧任务未记录 LOOP。要启动所选 LOOP 吗？','An older task does not identify its LOOP. Start the selected LOOP?'),
    confirmText:lfT('确认启动','Start LOOP'),
  };
}
// 提示文案按调用点分支给出：重跑/重新打开的主提示不能被旧任务提示整体替换，
// 否则会把「将重新打开需求」「已完成步骤会重新执行」等告示吞掉；旧任务提示改为追加在末尾。
function dispatchConfirmationMessage(primary,legacy){
  if(legacy&&primary)return `${primary} ${legacy.message}`;
  return legacy?legacy.message:(primary||'');
}
async function saveIssue(e){
  e.preventDefault();
  const button=e.currentTarget.querySelector('button[type="submit"]');
  const edit=issueEditAttachmentsState;
  try{
    button.disabled=true;
    button.textContent='正在保存…';
    const saved=await persistIssue(issueFromForm());
    if(edit!==issueEditAttachmentsState)return;
    resetIssueEditAttachments();
    state.selectedIssue=saved.id;
    $('#issueModal').classList.remove('open');
    renderIssues();
    if(!returnFromIssueEdit(saved.id,true))toast('需求已保存');
  }catch(err){toast(err.message)}
  finally{button.disabled=false;button.textContent='保存'}
}
async function dispatchIssue(){
  const button=$('#dispatchIssue'),form=$('#issueForm');
  if(button.disabled)return;
  button.disabled=true;
  try{
    const draft=issueFromForm(),blocked=issueExecutionBlocked(draft);
    if(blocked)return toast(blocked);
    if(issueWithoutSOP(draft)&&!String(draft.workflowId||'').trim())return toast(lfT('这条需求不使用 LOOP，请先选择要运行的 LOOP','Choose a LOOP for this requirement before starting a run.'));
    const uploadIssueId=issueEditAttachmentsState.issueId,failedBefore=issueAttachmentUploadFailures(uploadIssueId);
    const onWait=()=>{button.textContent=lfT('正在上传附件…','Uploading attachments…')};
    if(!await settleIssueAttachmentUploads(uploadIssueId,failedBefore,onWait))return;
    button.textContent=lfT('正在保存…','Saving…');
    const issue=await persistIssue(draft);
    form.elements.id.value=issue.id;
    const workflowId=issue.workflowId||defaultSOPForIssue(issue);
    const laneTask=issueTaskForWorkflow(issue,workflowId),rerun=!!laneTask;
    const message=rerun?lfT('需求已保存，确认后将从头开始一条新运行。','The requirement is saved. Confirm to start a new run from the first step.'):
      lfT('需求已保存，确认后启动运行。','The requirement is saved. Confirm to start the run.');
    if(!await confirmIssueDispatch(issue,{workflowId,rerun,message:dispatchConfirmationMessage(message,legacyIssueDispatchConfirmation(laneTask))}))return;
    if(await dispatchIssueById(issue.id,rerun,workflowId,{failedBefore,onWait}))$('#issueModal').classList.remove('open');
  }catch(error){toast(error.message)}
  finally{
    button.disabled=false;
    button.textContent=lfT('启动 LOOP','Start LOOP');
  }
}
const issueDispatchInFlight=new Set();
async function dispatchIssueById(issueId,rerun=false,workflowId='',{failedBefore=issueAttachmentUploadFailures(issueId),onWait,plan}={}){
  if(issueDispatchInFlight.has(issueId))return null;
  const issue=(state.data.issues||[]).find(i=>i.id===issueId);
  const blocked=issueExecutionBlocked(issue);
  if(blocked){toast(blocked);return null}
  if(clarificationNeedsConfirm(issue)){
    openIssueDetail(issueId,'clarify');
    toast('请先确认澄清结论后再触发 LOOP');
    return null;
  }
  issueDispatchInFlight.add(issueId);
  const uploads=issueAttachmentUploadState(issueId);
  if(uploads.pending.size||uploads.failed!==failedBefore){
    let dismissUploading=null;
    const uploaded=await settleIssueAttachmentUploads(issueId,failedBefore,onWait||(()=>{
      dismissUploading??=toast(lfT('正在等待附件上传完成…','Waiting for attachment uploads to finish…'),'info',0);
    }));
    dismissUploading?.();
    if(!uploaded){issueDispatchInFlight.delete(issueId);return null}
  }
  const sandboxStatus=sopSandboxPendingText(workflowId||issue?.workflowId||defaultSOPForIssue(issue));
  const dismiss=sandboxStatus?toast(sandboxStatus,'info',0):null;
  try{
    const task=await api(`/api/issues/${encodeURIComponent(issueId)}/dispatch`,{method:'POST',body:JSON.stringify({rerun,workflowId,...(plan?{plan}:{})})});
    if(plan?.generate)await syncWorkflowFromServer(workflowId,{applyIfClean:false});
    if(issue){
      issue.latestTaskId=task.id;
      issue.status='in_progress';
      if(issueWithoutSOP(issue)&&workflowId){issue.sopMode='';issue.workflowId=workflowId}
    }
    if(!state.data.tasks)state.data.tasks=[];
    const existingTaskIdx=state.data.tasks.findIndex(t=>t.id===task.id);
    if(existingTaskIdx>=0)state.data.tasks[existingTaskIdx]=task;
    else state.data.tasks.unshift(task);
    if(task.runId){
      startLiveRun(task.runId);
      try{
        const run=await api(`/api/runs/${encodeURIComponent(task.runId)}`,{silent:true});
        if(run?.id){
          if(!state.data.runs)state.data.runs=[];
          const index=state.data.runs.findIndex(r=>r.id===run.id);
          if(index>=0)state.data.runs[index]={...state.data.runs[index],...run};
          else state.data.runs=sortRunsDescending([run,...state.data.runs]);
        }
      }catch{}
    }
    renderIssues();
    await openIssueDetail(issueId,'sop');
    toast(rerun?'已创建重新运行':'已启动 LOOP','ok');
    Promise.all([refreshIssues(),refreshRuns(true)]).catch(()=>{});
    setTimeout(()=>refreshIssues(),2000);
    setTimeout(()=>refreshIssues(),10000);
    return task;
  }catch(err){
    if(/澄清/.test(err.message||'')){state.issueDetailTab='clarify';openIssueDetail(issueId,'clarify')}
    toast(err.message,'err');
    return null;
  }finally{
    dismiss?.();
    issueDispatchInFlight.delete(issueId);
  }
}
function defaultSOPForIssue(issue){
  if(issueWithoutSOP(issue))return '';
  const projectId=issue?.projectId||state.projectFilter;
  const project=(state.data.projects||[]).find(p=>p.id===projectId);
  const projectSOP=(project?.workflowId||'').trim();
  const runnable=runnableWorkflowOptions(projectId);
  const inRunnable=id=>id&&runnable.some(w=>w.id===id);
  const knownSOP=id=>id&&(state.data.workflows||[]).some(w=>w.id===id);
  const projectFix=projectId?`${projectId}-issue-fix`:'';
  // 项目默认 LOOP 是平台通用模板（如新建项目自带的通用后端交付 LOOP）时，
  // 工蜂缺陷也默认走它；绑定生产 LOOP 的旧项目保持原默认不变。
  const projectSOPDef=(state.data.workflows||[]).find(w=>w.id===projectSOP);
  const genericSOP=!!projectSOPDef&&!!projectSOPDef.generic;
  if(issue?.source==='gongfeng'||issue?.kind==='issue'){
    if(projectFix&&knownSOP(projectFix))return projectFix;
    if(genericSOP)return projectSOP;
    return inRunnable('issue-fix-production')?'issue-fix-production':(runnable[0]?.id||'issue-fix-production');
  }
  const playbook=projectPlaybook(project);
  if(playbook?.bindings?.[0]&&(inRunnable(playbook.bindings[0].workflowId)||knownSOP(playbook.bindings[0].workflowId)))return playbook.bindings[0].workflowId;
  if(inRunnable(projectSOP))return projectSOP;
  if(projectSOP&&knownSOP(projectSOP))return projectSOP;
  return inRunnable('requirement-development-production')?'requirement-development-production':(runnable[0]?.id||'requirement-development-production');
}
function bindIssueTriggers(root=document){root.querySelectorAll('[data-trigger-issue]').forEach(button=>{button.onclick=e=>{e.stopPropagation();e.preventDefault();triggerIssue(button.dataset.triggerIssue,button.dataset.triggerWorkflow)}})}
async function resumeRun(runId,fromEl){
  if(!runId)return toast('没有可继续的运行');
  const issue=(state.data.issues||[]).find(i=>i.id===issueIdForRun(runId));
  const blocked=issueExecutionBlocked(issue);if(blocked)return toast(blocked);
  const run=cachedRun(runId);
  if(queuedRunActionBlocked(runId))return;
  if(run?.status==='cancelled')return toast('已取消的运行不能重试');
  let context=readHumanContext(fromEl);
  if(!context && !fromEl?.closest?.('[data-human-context-root]') && runRetryNeedsContext(run)){
    const typed=await afPrompt({title:'补充执行上下文',message:'可补充上下文后再从失败节点继续（例如单测失败用例名）。留空则直接重试，取消则中止。',placeholder:'例如：修复某用例或调整依赖',defaultValue:''});
    if(typed===null)return;
    context=typed.trim();
  }
  try{
    await requestRunActivation(runId,'retry',withHumanContext({reason:'从中断处继续',context}));
    const current=await syncRunControlState(runId);
    toast(runControlToast(current,'已从失败节点继续，已完成的步骤不会重跑'));
    Promise.all([refreshIssues(),refreshRuns(true)]).catch(()=>{});
    const issueId=issueIdForRun(runId);
    if(state.drawerOpen&&issueId)openIssueDetail(issueId,'sop');
  }catch(err){toast(err.message)}
}
async function triggerIssue(issueId,workflowId){
  const issue=(state.data.issues||[]).find(i=>i.id===issueId);
  if(!issue)return toast('未找到工作项');
  const blocked=issueExecutionBlocked(issue);if(blocked)return toast(blocked);
  if(clarificationNeedsConfirm(issue)){openIssueDetail(issueId,'clarify');return toast('请先确认澄清结论后再触发 LOOP')}
  if(issueWithoutSOP(issue)&&!String(workflowId||'').trim()){openIssueDetail(issueId,'sop');return toast('这条需求不使用 LOOP，请先选择要运行的 LOOP')}
  const failedBefore=issueAttachmentUploadFailures(issue.id);
  const targetWorkflow=String(workflowId||'').trim()||issue.workflowId||defaultSOPForIssue(issue);
  const laneTask=issueTaskForWorkflow(issue,targetWorkflow);
  const active=laneTask&&['queued','dispatched','running'].includes(laneTask.status);
  // 目标 LOOP 没跑过、但它跑过别的 LOOP 时，服务端同样会新建一条运行，确认框要说明这一点。
  // 只统计其它 LOOP 的任务：同一 LOOP 更早的任务不是「别的 LOOP」，空 workflowId 的
  // 旧任务由 legacyIssueDispatchConfirmation 说明。
  const otherLane=(state.data.tasks||[]).some(t=>{
    const taskWF=String(t.workflowId||'').trim();
    return t.issueId===issue.id&&taskWF&&taskWF!==targetWorkflow;
  });
  // 重跑提示按「这条 LOOP 是否跑出过运行」判定：最新一条任务可能因引擎启动失败
  // 落成 runId=""，此时它之前带 runId 的旧任务仍说明这条 LOOP 跑过。
  const ran=issueLaneRan(issue,targetWorkflow);
  const message=active?lfT('这条 LOOP 已有进行中的任务。确认后会另外启动一条运行。','This LOOP already has an active task. Confirm to start another run.'):
    ran?lfT('从头开始一条新运行。要从失败节点继续，请使用「重试」。','Start a new run from the first step. To continue from a failed step, use Retry.'):
    otherLane?lfT('这条 LOOP 尚未运行过，确认后会启动一条新的运行。','This LOOP has not run yet. Confirm to start a new run.'):'';
  if(!await confirmIssueDispatch(issue,{workflowId:targetWorkflow,rerun:!!laneTask,message:dispatchConfirmationMessage(message,legacyIssueDispatchConfirmation(laneTask))}))return;
  try{
    await dispatchIssueById(issue.id,!!laneTask,targetWorkflow,{failedBefore});
  }catch(err){toast(err.message)}
}
const issueDispatchPreflights=new Set();
async function confirmIssueDispatch(issue,{workflowId,rerun=false,reopen=false,message=''}){
  if(issueDispatchPreflights.has(issue.id)||issueDispatchInFlight.has(issue.id))return false;
  issueDispatchPreflights.add(issue.id);
  try{
    return await afOpenDialog(modal=>{
      const workflow=(state.data?.workflows||[]).find(w=>w.id===workflowId);
      const start=$('#confirmOkBtn'),cancel=$('#confirmCancelBtn');
      $('#confirmTitle').textContent=rerun?lfT('重新运行 LOOP','Run LOOP again'):lfT('启动 LOOP','Start LOOP');
      $('#confirmMessage').setAttribute('data-i18n-data','');
      $('#confirmMessage').textContent=[workflow?.name,message].filter(Boolean).join(' · ')||issue.title;
      setConfirmIcon('info','workflow');
      start.className='button primary';
      start.textContent=lfT('确认启动','Start run');
      start.disabled=true;
      cancel.textContent=lfT('取消','Cancel');
      const host=document.createElement('section');
      host.setAttribute('data-workflow-readiness','');
      host.setAttribute('aria-live','polite');
      modal.querySelector('.confirm-modal-footer').before(host);
      renderWorkflowStartPreflight(host,workflow,{
        showSteps:true,
        projectId:issue.projectId,
        loadCheck:async()=>{
          const result=await api(`/api/issues/${encodeURIComponent(issue.id)}/dispatch-preflight`,{method:'POST',silent:true,body:JSON.stringify({workflowId,rerun,reopen})});
          return {...result,issueDispatch:true};
        },
        onResult:ready=>{start.disabled=!ready}
      });
      return {focus:cancel,value:confirmed=>{
        const ready=!start.disabled;
        host.remove();
        start.disabled=false;
        return confirmed&&ready;
      }};
    });
  }finally{issueDispatchPreflights.delete(issue.id)}
}
async function saveIssueSOPS(issueId,bindings){
  const issue=await api(`/api/issues/${encodeURIComponent(issueId)}/sops`,{method:'PUT',body:JSON.stringify({bindings})});
  const idx=(state.data.issues||[]).findIndex(i=>i.id===issue.id);
  if(idx>=0)state.data.issues[idx]=issue;
  invalidateIssueSnapshots();
  if(state.issueDetailData?.issue?.id===issue.id){
    state.issueDetailData.issue=issue;
    try{const snap=await api(`/api/issues/${encodeURIComponent(issue.id)}/requirement`,{silent:true});if(snap)state.issueDetailData.requirement=snap}catch(e){}
    renderIssueDetailTab();
  }
  renderIssues();
  return issue;
}
function currentIssueSOPBindings(issueId){
  const issue=(state.data.issues||[]).find(i=>i.id===issueId)||state.issueDetailData?.issue;
  return effectiveIssueSOPBindings(issue).map((b,i)=>({id:b.id||('sop-'+b.workflowId),workflowId:b.workflowId,order:i+1,assigneeUserId:Number(b.assigneeUserId)||0,handoff:b.handoff||[],dependsOn:b.dependsOn||[]}));
}
async function addIssueSOP(issueId,workflowId){
  workflowId=String(workflowId||'').trim();
  if(!workflowId)return toast('请选择要绑定的 LOOP');
  const bindings=currentIssueSOPBindings(issueId);
  if(bindings.some(b=>b.workflowId===workflowId))return toast('这条 LOOP 已经绑定');
  bindings.push({workflowId,order:bindings.length+1,assigneeUserId:0,handoff:[]});
  try{await saveIssueSOPS(issueId,bindings);toast('已加上','ok')}catch(err){toast(err.message)}
}
async function removeIssueSOP(issueId,workflowId){
  const bindings=currentIssueSOPBindings(issueId).filter(b=>b.workflowId!==workflowId);
  try{await saveIssueSOPS(issueId,bindings)}catch(err){toast(err.message)}
}
async function moveIssueSOP(issueId,workflowId,dir){
  const bindings=currentIssueSOPBindings(issueId);
  const idx=bindings.findIndex(b=>b.workflowId===workflowId);
  const next=idx+dir;
  if(idx<0||next<0||next>=bindings.length)return;
  const swap=bindings[idx];bindings[idx]=bindings[next];bindings[next]=swap;
  try{await saveIssueSOPS(issueId,bindings)}catch(err){toast(err.message)}
}
async function setIssueSOPOwner(issueId,workflowId,userId){
  const bindings=currentIssueSOPBindings(issueId).map(b=>b.workflowId===workflowId?{...b,assigneeUserId:Number(userId)||0}:b);
  try{await saveIssueSOPS(issueId,bindings)}catch(err){toast(err.message)}
}
async function setIssueSOPHandoff(issueId,workflowId,raw){
  const handoff=String(raw||'').split(/[,，]/).map(s=>s.trim()).filter(Boolean);
  const bindings=currentIssueSOPBindings(issueId).map(b=>b.workflowId===workflowId?{...b,handoff}:b);
  try{await saveIssueSOPS(issueId,bindings)}catch(err){toast(err.message)}
}
async function retriggerIssue(issueId,workflowId){
  const issue=(state.data.issues||[]).find(i=>i.id===issueId)||state.issueDetailData?.issue;
  if(!issue)return toast('未找到工作项');
  if(issueTrackerClosed(issue))return toast(issueExecutionBlocked(issue));
  if(issueManuallyClosed(issue))return toast('请先重新打开该需求，再触发 LOOP');
  if(clarificationNeedsConfirm(issue)){
    openIssueDetail(issue.id,'clarify');
    return toast('请先确认澄清结论再重新触发');
  }
  const wf=String(workflowId||'').trim()||issue.workflowId||defaultSOPForIssue(issue);
  const laneTask=issueTaskForWorkflow(issue,wf),ran=!!laneTask;
  const reopen=deliveryLocked(issue);
  const message=reopen?lfT('将重新打开需求，并从头启动一条新的 LOOP 运行。','Reopen the requirement and start a new LOOP run from the first step.'):
    lfT('已完成的步骤会重新执行，原运行记录会保留。','Completed steps run again. Existing run history is retained.');
  const failedBefore=issueAttachmentUploadFailures(issue.id);
  if(!await confirmIssueDispatch(issue,{workflowId:wf,rerun:ran,reopen,message:dispatchConfirmationMessage(message,legacyIssueDispatchConfirmation(laneTask))}))return;
  try{
    let target=issue;
    if(reopen)target=await reopenDeliveredIssueSilent(target.id);
    if(!String(target.workflowId||'').trim())target=await persistIssue({...target,workflowId:wf});
    await dispatchIssueById(target.id,ran,wf,{failedBefore});
  }catch(err){toast(err.message)}
}
async function reopenDeliveredIssueSilent(issueId){
  const issue=await api(`/api/issues/${encodeURIComponent(issueId)}/reopen`,{method:'POST',body:'{}'});
  const idx=(state.data.issues||[]).findIndex(i=>i.id===issue.id);
  if(idx>=0)state.data.issues[idx]=issue;
  invalidateIssueSnapshots();
  return issue;
}
async function reopenDeliveredIssue(issueId){
  if(!await afConfirm({title:'重新打开确认',message:'重新打开后，该工作项可以再次触发 LOOP。确定继续？',confirmText:'确认重新打开'}))return;
  try{
    const issue=await reopenDeliveredIssueSilent(issueId);
    renderIssues();
    $('#issueModal')?.classList.remove('open');
    if(state.drawerOpen&&state.selectedIssue===issue.id)openIssueDetail(issue.id);
    toast('工作项已重新打开，可以再次触发 LOOP');
  }catch(err){toast(err.message)}
}
function canRerunFromNode(r){
  if(!r||gongfengIssueClosed(runContext(r).issue))return false;
  return ['waiting','failed','cancelled','succeeded'].includes(r.status)&&
    !Object.values(r.nodes||{}).some(n=>['running','pending_input'].includes(n?.status))&&
    runNodeChoices(r).some(n=>r.nodes?.[n.id]);
}
function canRerunFromHere(r,nodeId){
  return !!nodeId&&canRerunFromNode(r)&&runNodeChoices(r).some(node=>node.id===nodeId);
}
function runNodeChoices(r){
  const wf=r.workflowSnapshot?.id?r.workflowSnapshot:((state.data.workflows||[]).find(w=>w.id===r.workflowId)||{});
  const defs=wf.nodes||[];
  const seen=new Set();
  const out=[];
  const upstreamReady=id=>{
    const node=defs.find(n=>n.id===id),incoming=(wf.edges||[]).map((edge,index)=>({...edge,index})).filter(e=>e.target===id);
    let selected=0,skipped=0;
    for(const edge of incoming){
      const upstream=r.nodes?.[edge.source];
      if(upstream?.status==='skipped'){skipped++;continue}
      if(upstream?.status!=='succeeded')return false;
      const source=defs.find(n=>n.id===edge.source);
      if(edge.condition||source?.defaultTarget===id){
        const decision=upstream.routeDecision;
        if(!decision)return false;
        const key=decision.edgeKeyVersion? (edge.id?'id:'+edge.id:'index:'+edge.index):String(edge.index);
        if(!decision?.selectedEdges?.[key]){skipped++;continue}
      }
      selected++;
    }
    if(incoming.length&&(node?.joinRule==='none_failed_min_one_success'?selected===0:skipped>0))return false;
    const visited=new Set([id]);
    const queue=[id];
    while(queue.length){
      const target=queue.shift();
      for(const edge of wf.edges||[]){
        if(edge.target!==target||visited.has(edge.source))continue;
        if(!['succeeded','skipped'].includes(r.nodes?.[edge.source]?.status))return false;
        visited.add(edge.source);
        queue.push(edge.source);
      }
    }
    return true;
  };
  for(const n of defs){
    if(!r.nodes?.[n.id]||!upstreamReady(n.id))continue;
    seen.add(n.id);
    out.push({id:n.id,name:n.name||n.id,type:n.type||'',status:r.nodes?.[n.id]?.status||'pending'});
  }
  if(!defs.length){
    for(const [id,nr] of Object.entries(r.nodes||{})){
      if(seen.has(id))continue;
      out.push({id,name:id,type:'',status:nr?.status||'pending'});
    }
  }
  return out;
}
function runNodeAllowsContext(node){return !!node?.type&&!isScriptWorkflowNode(node)}
function afRerunFromNode(run,nodeId){
  const fields=$('#rerunFromNodeFields');
  const context=$('#rerunFromNodeContext');
  const contextFields=$('#rerunFromNodeContextFields');
  const hint=$('#rerunFromNodeHint');
  if(!$('#confirmModal')||!fields||!context||!contextFields||!hint)return Promise.resolve(null);
  const node=runNodeChoices(run).find(n=>n.id===nodeId);
  if(!node){toast('这个节点现在不能从这里重跑');return Promise.resolve(null)}
  return afOpenDialog(()=>{
    $('#confirmTitle').textContent='从这里重跑';
    $('#confirmMessage').textContent=`从「${node.name}」及其下游重跑，上游已完成的步骤会保留。${run.workspaceCleanedAt&&!String(run.workspaceCleanedAt).startsWith('0001-')?'工作区已回收：优先恢复已有快照；没有快照时重新准备仓库和已归档的上游产物，未保存的历史文件无法恢复。':''}`;
    fields.hidden=false;
    context.value='';
    const allowsContext=runNodeAllowsContext(node);
    contextFields.hidden=!allowsContext;
    hint.textContent=allowsContext?'补充说明会写进这次执行的上下文。':'脚本节点不接收补充上下文。';
    const okBtn=$('#confirmOkBtn');
    okBtn.textContent='开始重跑';
    okBtn.className='button primary';
    $('#confirmCancelBtn').textContent='取消';
    setConfirmIcon('info','refresh');
    return {
      focus:allowsContext?context:okBtn,
      value:isOk=>{
        fields.hidden=true;
        return isOk?{nodeId,context:allowsContext?context.value.trim():''}:null;
      },
    };
  });
}
async function openRerunFromNode(run,nodeId){
  if(!run?.id)return;
  if(!canRerunFromHere(run,nodeId))return toast('这个节点现在不能从这里重跑');
  const choice=await afRerunFromNode(run,nodeId);
  if(!choice?.nodeId)return;
  const issueId=run.executionContext?.issueId||issueIdForRun(run.id);
  const issue=(state.data.issues||[]).find(i=>i.id===issueId);
  if(issueTrackerClosed(issue))return toast(issueExecutionBlocked(issue));
  if(issueManuallyClosed(issue))return toast('请先重新打开该需求，再从这里重跑');
  try{
    if(deliveryLocked(issue))await reopenDeliveredIssueSilent(issue.id);
    await requestRunActivation(run.id,'retry',{nodeId:choice.nodeId,reason:'从指定节点重跑',context:choice.context||''});
    const next=await syncRunControlState(run.id);
    toast(runControlToast(next,'已从该节点重跑，上游完成步骤会保留'));
    Promise.all([refreshIssues(),refreshRuns(true)]).catch(()=>{});

  }catch(err){toast(err.message,'err')}
}
