function issueProjectWritable(projectId){
  const userId=Number(state.currentUser?.id);
  if(!state.authRequired||!userId||isPlatformAdmin())return true;
  const project=(state.data?.projects||[]).find(item=>item.id===projectId);
  if(!project||(!project.ownerId&&!project.members?.length))return true;
  return Number(project.ownerId)===userId||!!project.members?.some(member=>
    Number(member.userId)===userId&&projectMemberRole(member.role)!=='viewer');
}
function issueCanClose(issue){
  return issue?.closureAllowed===true&&!issueClarifying(issue.id);
}
function issueCanDelete(issue){
  return issue?.deletionAllowed===true&&issueProjectWritable(issue.projectId)&&!issueClarifying(issue.id);
}
function issueDeletionBlock(issue){
  if(!issueProjectWritable(issue?.projectId))return{code:'viewer',reason:lfT('此项目仅可查看','Read-only access to this project')};
  if(issueClarifying(issue?.id))return{code:'clarifying',reason:'正在澄清，请先停止澄清后再删除'};
  if(issueCanDelete(issue))return null;
  return issue?.deletionBlock?.reason?issue.deletionBlock:{code:'unknown',reason:'暂时无法确认删除条件，请刷新后重试'};
}
function issueDeletePath(id,force){
  return `/api/issues/${encodeURIComponent(id)}${force?'?force=true':''}`;
}
function issueDeletionWarning(force,external){
  return `需求、评论和澄清记录将被删除。${force?'关联的任务、运行记录、日志、产物和执行工作区将一并清理。':''}删除后无法恢复。${external?'外部原单会保留，后续同步可能重新导入。':''}`;
}
function issueDeletionWarningEn(force,external){
  return `The requirement, its comments and clarification records will be deleted.${force?' The related tasks, runs, logs, artifacts and execution workspaces will also be cleaned up.':''} This can't be undone.${external?' The external ticket is kept and may be re-imported by a later sync.':''}`;
}
function issueDeletionContextHTML(issue,{menu=false}={}){
  const block=issueDeletionBlock(issue);
  if(!block)return '';
  const label=block.code==='clarifying'?'查看澄清':block.runId?'查看相关运行':block.code==='active'||block.code==='succeeded'?'查看任务与记录':'查看需求详情';
  return `<button type="button" class="${menu?'issue-popover-item':'button ghost small'}" data-issue-deletion-context="${escapeHTML(issue.id)}" aria-label="${escapeHTML(`${label}：${issue.title||issue.id}，${block.reason}`)}">${menu?huiIcon('arrow-right','popover-icon'):''}${label}</button>`;
}
function issueDeleteControlHTML(issue,{menu=false}={}){
  const block=issueDeletionBlock(issue),cls=menu?'issue-popover-item':'button ghost small';
  const reasonId=`issue-delete-reason-${menu?'menu':'detail'}-${issue.id}`;
  const label=!block&&issue.deletionRequiresForce?'强制删除':'删除需求';
  const button=`<button type="button" class="${cls}${block?'':' danger'}" ${menu?'data-action="delete"':`data-delete-issue="${escapeHTML(issue.id)}"`}${block?` disabled aria-describedby="${escapeHTML(reasonId)}"`:''}>${menu?huiIcon('trash','popover-icon'):''}${label}</button>`;
  if(!block)return button;
  return `<div class="issue-delete-control">${button}<p class="issue-delete-reason" id="${escapeHTML(reasonId)}">${escapeHTML(block.reason)}</p>${issueDeletionContextHTML(issue,{menu})}</div>`;
}
function bindIssueDeletionContext(root){
  root.querySelectorAll('[data-issue-deletion-context]').forEach(button=>button.onclick=e=>{
    e.stopPropagation();
    const id=button.dataset.issueDeletionContext;
    const detailIssue=state.issueDetailData?.issue?.id===id?state.issueDetailData.issue:null;
    const issue=(root.id==='issueDetailBody'?detailIssue:null)||(state.data.issues||[]).find(i=>i.id===id)||detailIssue;
    if(!issue)return;
    const block=issueDeletionBlock(issue);
    if(!block)return;
    hideIssueActionMenu();
    if(block.runId){closeIssueDrawer();openRunFromId(block.runId,{forceRuns:true})}
    else openIssueDetail(id,block.code==='clarifying'?'clarify':block.code==='active'||block.code==='succeeded'?'activity':'overview');
  });
}
const issueStatuses=[['backlog','Backlog'],['todo','Todo'],['in_progress','In progress'],['in_review','In review'],['done','Done'],['closed','Closed'],['blocked','Blocked'],['cancelled','Cancelled']];
// Read a snapshot without touching the drawer, shared caches or live streams.
// A superseded request may complete even if a transport ignores cancellation.
async function readIssueSnapshot(id, { signal, read, findLocal, findTask, findRun }) {
  const path = '/api/issues/' + encodeURIComponent(id);
  const detail = await read(path, { signal, timeoutMs: 15000 });
  if (signal?.aborted) return null;
  if (!detail?.issue || String(detail.issue.id) !== id) {
    throw new Error(lfT('未找到该需求', 'Requirement not found'));
  }
  const server = detail.issue;
  const local = findLocal(id);
  const permissions = {
    deletionAllowed: server.deletionAllowed,
    deletionRequiresForce: server.deletionRequiresForce,
    deletionBlock: server.deletionBlock,
    closureAllowed: server.closureAllowed,
    operations: server.operations
  };
  // Only a newer live update can take precedence over a fresh detail response.
  const newer = Date.parse(local?.updatedAt) > Date.parse(server.updatedAt);
  const issue = newer ? { ...server, ...local, ...permissions } : { ...local, ...server, ...permissions };
  const task = findTask(issue);
  const runId = task?.runId || findRun(issue, task)?.id;
  const block = issue.deletionBlock;
  const failed = [];
  const related = async (name, url) => {
    if (!url) return null;
    try {
      return await read(url, { signal, silent: true, timeoutMs: 7000 });
    } catch (error) {
      // A requirement projection may not exist yet on older installations.
      if (!signal?.aborted && !(name === 'requirement' && error?.status === 404)) failed.push(name);
      return null;
    }
  };
  const [requirement, run, deletionTask] = await Promise.all([
    related('requirement', path + '/requirement'),
    related('run', runId && '/api/runs/' + encodeURIComponent(runId)),
    related('task', block?.taskId && !block.runId && '/api/tasks/' + encodeURIComponent(block.taskId))
  ]);
  if (signal?.aborted) return null;
  const linkedIssue = run?.executionContext?.issueId;
  const validRun = run?.id && String(run.id) === String(runId) && (!linkedIssue || linkedIssue === id);
  if (runId && !validRun && !failed.includes('run')) failed.push('run');
  return {
    permissions, failed,
    data: {
      issue, runUnavailable: failed.includes('run'), comments: detail.comments || [], run: validRun ? run : null, task, requirement,
      deletionTask: deletionTask?.issueId === id && deletionTask.id === block?.taskId ? deletionTask : null,
      images: detail.images || [], attachments: detail.attachments || []
    }
  };
}

function isConnectedTracker(issue){return ['jira','gitlab','github'].includes(issue.source)}
function latestIssueTask(i){
  const tasks=(state.data.tasks||[]).filter(t=>t.issueId===i.id);
  if(tasks.length){
    tasks.sort((a,b)=>new Date(b.createdAt||0)-new Date(a.createdAt||0)||String(b.id).localeCompare(String(a.id)));
    return tasks[0];
  }
  return (state.data.tasks||[]).find(x=>x.id===i.latestTaskId)||null;
}
// 「重新运行」是按 LOOP 判定的：只有目标 LOOP 自己跑过，才谈得上重跑；
// 同一条需求跑过的其他 LOOP（失败或成功）不能替它做这个决定。
// 没有绑定 LOOP 时退回最新任务，保持原有行为。
// 与服务端 IssueHasTaskForWorkflow 同一口径：旧 Task 可能没有 workflowId，
// 服务端把它当作「这条需求已经跑过」处理；前端若按精确匹配漏掉它，会发 rerun:false
// 被服务端 409「该需求的这条 LOOP 已经跑过」拒绝，抽屉又卡死。
function issueTaskForWorkflow(i, workflowId){
  const want=String(workflowId||'').trim();
  if(!want)return latestIssueTask(i);
  const tasks=(state.data.tasks||[]).filter(t=>{
    if(t.issueId!==i.id)return false;
    const taskWF=String(t.workflowId||'').trim();
    return taskWF===''||taskWF===want;
  });
  if(!tasks.length)return null;
  tasks.sort((a,b)=>new Date(b.createdAt||0)-new Date(a.createdAt||0)||String(b.id).localeCompare(String(a.id)));
  return tasks[0];
}
// 重跑提示按「这条 LOOP 是否真的跑出过一条运行」判定，而不是只看最新一条任务：
// 目标 LOOP 最新一条任务可能在引擎启动失败时落成 runId=""（internal/httpapi/dispatch.go
// 的失败路径），而它之前有带 runId 的旧任务；若只看最新一条，会误报「尚未运行过」，
// 还会丢掉「要从失败节点继续，请使用「重试」」的指引。口径与 issueTaskForWorkflow
// 相同：空 workflowId 的旧任务按这条需求自己处理。
function issueLaneRan(i, workflowId){
  const want=String(workflowId||'').trim();
  return (state.data.tasks||[]).some(t=>{
    if(t.issueId!==i.id||!t.runId)return false;
    if(!want)return true;
    const taskWF=String(t.workflowId||'').trim();
    return taskWF===''||taskWF===want;
  });
}
function latestIssueRun(i, task){
  const runs=state.data.runs||[];
  if(task){
    const hit=runs.find(x=>x.id===task.runId);
    if(hit)return hit;
  }
  // issueNumber is not unique: Gongfeng uses IID, TAPD uses per-project local numbers.
  // Matching on number steals another issue's succeeded run (e.g. gf #23 vs TAPD #23).
  const linked=runs.filter(r=>r.executionContext?.issueId===i.id&&!r.executionContext?.parentRunId);
  if(!linked.length)return null;
  linked.sort((a,b)=>new Date(b.createdAt||0)-new Date(a.createdAt||0));
  return linked[0];
}
function issueExecution(i){
  const p=(state.data.projects||[]).find(x=>x.id===i.projectId),task=latestIssueTask(i),run=latestIssueRun(i,task)||(state.issueDetailData?.run?.id&&state.issueDetailData.issue?.id===i.id?state.issueDetailData.run:null),workflowId=i.workflowId||defaultSOPForIssue(i),w=(state.data.workflows||[]).find(x=>x.id===workflowId);
  return {project:p,task,run,workflow:w}
}
const SOP_LANES=[{id:'product',label:'产品'},{id:'frontend',label:'前端'},{id:'backend',label:'后端'},{id:'design',label:'设计'},{id:'repair',label:'修复'}];
function normalizeSOPLane(raw){
  const v=String(raw||'').trim().toLowerCase();
  if(['product','产品','prd'].includes(v))return 'product';
  if(['frontend','front','前端'].includes(v))return 'frontend';
  if(['backend','back','后端'].includes(v))return 'backend';
  if(['design','设计','uiux'].includes(v))return 'design';
  if(['repair','fix','issue','bugfix','修复','缺陷'].includes(v))return 'repair';
  return 'other';
}
function inferSOPLane(wf){
  if(!wf)return 'other';
  if(wf.sopLane)return normalizeSOPLane(wf.sopLane);
  const hay=`${wf.id||''} ${wf.name||''} ${(wf.tags||[]).join(' ')}`.toLowerCase();
  if(/generic-product|产品交付|(product.+(delivery|prd))/.test(hay))return 'product';
  if(/generic-frontend|前端交付|(frontend.+delivery)/.test(hay))return 'frontend';
  if(/generic-design|设计交付/.test(hay))return 'design';
  if(/generic-backend|后端交付|requirement-development|loopforge|需求开发/.test(hay))return 'backend';
  if(/issue-fix|缺陷修复/.test(hay))return 'repair';
  return 'other';
}
function sopLaneLabel(lane){return ({product:'产品',frontend:'前端',backend:'后端',design:'设计',repair:'修复',other:'其他'})[lane]||'其他'}
function laneStatusLabel(status){return ({not_started:'未开始',active:'进行中',waiting:'待确认',attention:'需要介入',succeeded:'已完成',closed:'已闭环'})[status]||status||'未开始'}
function isRequirementWorkItem(issue){
  const kind=String(issue?.kind||'').toLowerCase();
  const source=String(issue?.source||'').toLowerCase();
  if(source==='gongfeng'||kind==='issue')return false;
  return kind==='requirement'||source==='tapd'||source==='local'||source==='';
}
function projectSOPBindings(project){
  const listed=(project?.sopBindings||[]).filter(b=>String(b.workflowId||'').trim());
  if(listed.length)return listed.slice().sort((a,b)=>(Number(a.order)||0)-(Number(b.order)||0));
  const wf=String(project?.workflowId||'').trim();
  return wf?[{id:'sop-default',workflowId:wf,order:1}]:[];
}
function normalizePlaybookList(books){
  const seen=new Set();
  const out=[];
  (books||[]).forEach((b,i)=>{
    const id=String(b.id||'').trim()||('pb-'+(i+1));
    if(seen.has(id))return;
    seen.add(id);
    const bindings=(b.bindings||[]).filter(x=>String(x.workflowId||'').trim()).map((x,j)=>({workflowId:x.workflowId,order:j+1,assigneeUserId:Number(x.assigneeUserId)||0,handoff:x.handoff||[],dependsOn:x.dependsOn||[]}));
    out.push({id,name:String(b.name||'').trim()||'未命名套餐',default:!!b.default,bindings});
  });
  if(out.length&&!out.some(b=>b.default))out[0].default=true;
  let found=false;
  return out.map(b=>{
    if(b.default&&!found){found=true;return b}
    return {...b,default:false};
  });
}
function projectPlaybooks(project){
  const named=normalizePlaybookList(project?.sopPlaybooks);
  if(named.length)return named;
  const legacy=projectSOPBindings(project);
  if(!legacy.length)return [];
  return [{id:'default',name:'默认流程',default:true,bindings:legacy}];
}
function projectPlaybook(project,id){
  const books=projectPlaybooks(project);
  const want=String(id||'').trim();
  return books.find(b=>b.id===want)||books.find(b=>b.default)||books[0]||null;
}
function playbookNames(project,id){
  const book=arguments.length>1?projectPlaybook(project,id):projectPlaybook(project,projectPlaybooks(project).find(b=>b.default)?.id);
  return (book?.bindings||[]).map(b=>{
    const wf=(state.data.workflows||[]).find(w=>w.id===b.workflowId);
    return wf?.name||b.workflowId;
  }).filter(Boolean);
}
function materializePlaybook(draft){
  const bindings=projectSOPBindings(draft).map((b,i)=>({workflowId:b.workflowId,order:i+1,assigneeUserId:Number(b.assigneeUserId)||0}));
  draft.sopBindings=bindings;
  if(bindings.length)draft.workflowId=bindings[0].workflowId;
  return bindings;
}
// 不使用 LOOP 的需求在对话里澄清和改代码；选一个 LOOP 触发后服务端会清掉这个标记。
function issueWithoutSOP(issue){
  return String(issue?.sopMode||'').trim().toLowerCase()==='none';
}
function openIssueInChatById(issueId){
  const issue=(state.data.issues||[]).find(i=>i.id===issueId)||(state.issueDetailData?.issue?.id===issueId?state.issueDetailData.issue:null);
  if(!issue)return toast('未找到工作项');
  openIssueInChat(issue);
}
function effectiveIssueSOPBindings(issue){
  const listed=(issue?.sopBindings||[]).filter(b=>String(b.workflowId||'').trim());
  if(listed.length)return listed.slice().sort((a,b)=>(Number(a.order)||0)-(Number(b.order)||0));
  const wf=String(issue?.workflowId||'').trim();
  return wf?[{id:'sop-default',workflowId:wf,order:1,assigneeUserId:issue.assigneeUserId||0}]:[];
}
function clientIssueLanes(issue){
  if(state.issueDetailData?.requirement?.issue?.id===issue.id&&Array.isArray(state.issueDetailData.requirement.lanes)){
    return state.issueDetailData.requirement.lanes;
  }
  const bindings=effectiveIssueSOPBindings(issue);
  const tasks=(state.data.tasks||[]).filter(t=>t.issueId===issue.id);
  const runs=(state.data.runs||[]).filter(r=>r.executionContext?.issueId===issue.id&&!r.executionContext?.parentRunId);
  const by={};
  const ensure=(wfId,meta)=>{
    if(!by[wfId])by[wfId]={lane:meta.lane||'other',label:meta.label||wfId,workflowId:wfId,workflowName:meta.label||wfId,status:'not_started',started:false,runCount:0,tokens:0,assigneeUserId:meta.assigneeUserId||0,bindingId:meta.bindingId||'',handoff:meta.handoff||[],order:meta.order||0,dependsOn:meta.dependsOn||[]};
    return by[wfId];
  };
  bindings.forEach((b,i)=>{
    const wf=(state.data.workflows||[]).find(w=>w.id===b.workflowId)||{id:b.workflowId,name:b.workflowId};
    const lane=ensure(b.workflowId,{lane:inferSOPLane(wf),label:wf.name||b.workflowId,assigneeUserId:b.assigneeUserId,bindingId:b.id,handoff:b.handoff,order:b.order||i+1,dependsOn:b.dependsOn});
    if(!lane.stages?.length)lane.stages=plannedSOPNodes(null,wf);
  });
  runs.forEach(run=>{
    const wf=run.workflowSnapshot?.id?run.workflowSnapshot:(state.data.workflows||[]).find(w=>w.id===run.workflowId)||{id:run.workflowId,name:run.workflowId};
    const lane=ensure(run.workflowId,{lane:inferSOPLane(wf),label:wf.name||run.workflowId});
    lane.started=true;
    lane.runCount+=1;
    lane.tokens+=(run.usage?.totalTokens||0);
    lane.workflowId=run.workflowId;
    lane.workflowName=wf.name||run.workflowId;
    lane.latestRunId=run.id;
    const nodeFailed=Object.values(run.nodes||{}).some(n=>n?.status==='failed');
    const nodeWait=Object.values(run.nodes||{}).some(n=>n?.status==='waiting_approval');
    lane.status=run.status==='queued'?'active':nodeFailed||run.status==='failed'||normalizeRunStatus(run.status)==='cancelled'?'attention':nodeWait||run.status==='waiting'?'waiting':run.status==='succeeded'?'succeeded':['running','queued'].includes(run.status)?'active':'active';
  });
  tasks.forEach(task=>{
    if(!task.workflowId)return;
    const wf=(state.data.workflows||[]).find(w=>w.id===task.workflowId)||{id:task.workflowId};
    const lane=ensure(task.workflowId,{lane:inferSOPLane(wf),label:wf.name||task.workflowId});
    if(!lane.workflowName)lane.workflowName=wf.name||task.workflowId;
    if(!lane.started&&['queued','dispatched','running'].includes(task.status)){lane.started=true;lane.status='active'}
  });
  const out=bindings.map(b=>by[b.workflowId]).filter(Boolean);
  Object.values(by).forEach(lane=>{
    if(out.some(x=>x.workflowId===lane.workflowId))return;
    if(lane.started){lane.orphan=true;out.push(lane)}
  });
  return collapseSingleSOPLane(bindings, by, runs, out);
}
function collapseSingleSOPLane(bindings, by, runs, out){
  if(bindings.length!==1)return out;
  const startedLanes=Object.values(by).filter(l=>l.started);
  if(startedLanes.length>1)return out;
  const started=runs.filter(r=>by[r.workflowId]?.started).slice().sort((a,b)=>String(b.createdAt||'').localeCompare(String(a.createdAt||''))||String(b.id||'').localeCompare(String(a.id||'')));
  const latest=started.length?by[started[0].workflowId]:Object.values(by).find(l=>l.started);
  if(!latest)return out;
  const run=started[0];
  if(run?.workflowSnapshot?.name){
    latest.workflowName=run.workflowSnapshot.name;
    latest.label=run.workflowSnapshot.name;
  }
  latest.orphan=false;
  latest.bindingId=latest.bindingId||bindings[0].id||'';
  latest.assigneeUserId=latest.assigneeUserId||bindings[0].assigneeUserId||0;
  latest.order=bindings[0].order||latest.order||1;
  if(run)latest.latestRunId=run.id;
  return [latest];
}
function issueSOPLabel(issue){
  // 对话需求没有 LOOP；工作区记录清理后也不回落到建单时记下的默认 LOOP。
  if(conversationWorkspaceIssue(issue))return '对话工作区';
  if(issueWithoutSOP(issue))return '不使用 LOOP';
  const lanes=clientIssueLanes(issue).filter(l=>!l.orphan);
  if(lanes.length===1){
    const name=String(lanes[0].workflowName||lanes[0].label||'').trim();
    if(name&&name!==lanes[0].workflowId)return name;
  }
  const w=(state.data.workflows||[]).find(x=>x.id===issue?.workflowId);
  return w?.name||'未关联';
}
function suggestedWorkflowForLane(lane,issue){
  const projectId=issue?.projectId||state.projectFilter;
  const workflows=state.data.workflows||[];
  const match=workflows.find(w=>!w.generic&&inferSOPLane(w)===lane&&(!w.projectId||w.projectId===projectId))||workflows.find(w=>w.generic&&inferSOPLane(w)===lane);
  return match?.id||'';
}
function issueSOPQuickAdds(issue,boundIds){
  return SOP_LANES.map(lane=>{
    const workflowId=suggestedWorkflowForLane(lane.id,issue);
    if(!workflowId||boundIds.has(workflowId))return null;
    const wf=(state.data.workflows||[]).find(w=>w.id===workflowId);
    return {lane:lane.id,label:lane.label,workflowId,name:wf?.name||lane.label};
  }).filter(Boolean);
}
function playbookStepNames(book){
  return (book?.bindings||[]).map(b=>{
    const wf=(state.data.workflows||[]).find(w=>w.id===b.workflowId);
    return wf?.name||b.workflowId;
  }).filter(Boolean);
}
function issueLaneDots(issue){
  const lanes=clientIssueLanes(issue).filter(l=>!l.orphan);
  if(lanes.length<2)return '';
  return `<span class="issue-lane-dots">${lanes.map(l=>`<i class="lane-dot ${escapeHTML(l.status||'not_started')}" title="${escapeHTML(l.label||l.workflowName||l.lane)} · ${escapeHTML(laneStatusLabel(l.status))}"></i>`).join('')}</span>`;
}
function issueOwnerSummary(i){
  const primary=issueAssigneeName(i)||'未指定';
  const extra=[...new Set((i.sopBindings||[]).map(b=>Number(b.assigneeUserId)||0).filter(id=>id&&id!==Number(i.assigneeUserId)))];
  return extra.length?`${primary} · +${extra.length}`:primary;
}
function issueHasFailedNode(run){
  return Object.values(run?.nodes||{}).some(n=>n?.status==='failed');
}
function issueRunHealth(i){
  const {task,run}=issueExecution(i);
  if(issueExecutionBlocked(i))return'closed';
  if(issueTrackerClosed(i))return'closed';
  if(conversationWorkspaceIssue(i,run))return deliveryLocked(i)||conversationIssueStage(i).key==='closed'?'closed':'active';
  if(run&&['queued','running','waiting'].includes(run.status))return'active';
  if(isGhostRun(run))return'active';
  if(run?.status==='succeeded')return'closed';
  // A run the user cancelled ended on purpose: it can be triggered again but is not a to-do.
  if(normalizeRunStatus(run?.status)==='cancelled')return'not_started';
  if(run?.status==='failed'||issueHasFailedNode(run))return'attention';
  if(issueClarifying(i.id))return'active';
  if(clarificationNeedsConfirm(i))return'attention';
  if(task&&['queued','dispatched','running'].includes(task.status))return'active';
  if(!task||!run)return'not_started';
  return'not_started';
}
// 需要介入 has one meaning everywhere (dashboard card, its list, project metric and
// the issue filter): a person has to act — approve a gate, confirm a
// clarification, or recover a failed or interrupted run.
function issueNeedsMe(i){
  const key=issueCurrentStage(i).key;
  return key==='waiting'||key==='confirm'||issueRunHealth(i)==='attention'||key!=='closed'&&issueAwaitsApproval(i);
}
// Same rule as 待我确认 (approvalItems): a waiting run holds a gate even when
// a parallel node failed and the stage shows the failure instead.
function issueAwaitsApproval(i){
  const {run}=issueExecution(i);
  return run?.status==='waiting'&&run.kind!=='workspace'&&run.workflowSnapshot?.collaborationMode!=='group';
}
function issueMatchesRunFilter(i,filter){
  if(filter==='attention')return issueNeedsMe(i);
  if(filter==='active')return issueRunHealth(i)==='active'&&!issueNeedsMe(i);
  return issueRunHealth(i)===filter;
}
function issueHealthRank(i){if(issueNeedsMe(i))return 0;return ({attention:0,active:1,not_started:2,closed:3}[issueRunHealth(i)]??4)}
function currentRunNode(i){
  const {run,workflow}=issueExecution(i);if(!run||run.status==='queued'||normalizeRunStatus(run.status)==='cancelled')return null;
  const defs=run.workflowSnapshot?.nodes||workflow?.nodes||[];
  const entries=Object.entries(run.nodes||{});
  const hit=entries.find(([,n])=>n.status==='failed')||entries.find(([,n])=>n.status==='waiting_approval')||entries.find(([,n])=>n.status==='running');
  if(!hit)return null;
  const node=defs.find(n=>n.id===hit[0]);
  const agent=(state.data.agents||[]).find(x=>x.id===node?.agentId);
  return {id:hit[0], nodeRun:hit[1], def:node, agent};
}
function issueActor(i){
  if(issueExecution(i).run?.status==='queued')return{kind:'active',title:'排队中',sub:'获得项目名额后自动启动'};
  const live=currentRunNode(i);
  const bound=(state.data.agents||[]).find(x=>x.id===i.assigneeId);
  if(live?.nodeRun?.status==='waiting_approval')return{kind:'waiting',title:'待你审批',sub:live.def?.name||'人工门禁'};
  if(live?.nodeRun?.status==='failed')return{kind:'attention',title:'需要介入',sub:`${live.def?.name||'当前节点'} · 门禁失败`};
  if(live?.nodeRun?.status==='running')return{kind:'active',title:live.agent?.name||'Agent 执行中',sub:live.def?.name||'运行中'};
  if(issueClarifying(i.id))return{kind:'active',title:'澄清分析中',sub:'关闭网页也不会中断'};
  const task=latestIssueTask(i);
  if(task&&['queued','dispatched','running'].includes(task.status))return{kind:'active',title:'正在启动',sub:task.status==='queued'?'排队中':'调度中'};
  if(issueRunHealth(i)==='attention')return{kind:'attention',title:'需要介入',sub:issueCurrentStage(i).hint||'运行失败或已中断'};
  if(bound)return{kind:'bound',title:bound.name,sub:'已绑定 Agent'};
  if(issueWithoutSOP(i))return{kind:'idle',title:issueCurrentStage(i).label,sub:lfT('可在对话里处理','Continue in chat')};
  return{kind:'idle',title:'尚未执行',sub:'触发后由 LOOP 节点 Agent 接手'};
}
function issueOutcome(i){
  const health=issueRunHealth(i),stage=issueCurrentStage(i);
  if(issueManuallyClosed(i))return{key:'closed',short:'已关闭',title:'需求已关闭',body:'该需求已在 LoopForge 中手动关闭。如需继续修改或执行，请先重新打开。'};
  if(issueExternalReopened(i))return{key:'closed',short:'已关闭',title:'需求已关闭',body:issueExecutionBlocked(i)};
  if(issueTrackerClosed(i)&&!issueMergedDelivery(i))return{key:'closed',short:'已关闭',title:gongfengIssueClosed(i)?'工蜂已关闭':'外部工作项已关闭',body:'请先在外部系统重新打开工作项，等待状态同步后再执行。'};
  if(deliveryLocked(i)){const label=deliveryLockedLabel(i);const short=label==='MR 已合入'?'已合入':label==='已合入基线'?'已合入基线':label==='关闭'?'关闭':'已交付';return{key:'closed',short,title:label,body:label==='MR 已合入'?'关联 MR 已合入默认分支。如需继续修改，请用重新触发再开一条 LOOP。':label==='已合入基线'?'关联 MR 已合入集成分支，尚未进默认分支。如需继续修改，请用重新触发再开一条 LOOP。':label==='关闭'?'需求已关闭。如需继续修改或执行，请用重新触发再开一条 LOOP。':'LOOP 已全部通过。如需继续修改，请用重新触发再开一条 LOOP。'};}
  if((i.status||'')==='done')return{key:'closed',short:stage.label==='交付闭环'?'已交付':'已完成',title:stage.label==='交付闭环'?'交付闭环':'需求已完成',body:stage.label==='交付闭环'?'LOOP 已全部通过。如需继续修改，请先重新打开后再触发新的 LOOP。':'需求已完成。'};
  if(clarificationNeedsConfirm(i)){
    return{key:'confirm',short:'待确认',title:'请确认澄清结论并写回原单',body:'结论已追加到平台说明。确认写回原单（追加评论）后，即可开始触发需求执行 LOOP。'};
  }
  if(conversationWorkspaceIssue(i)){const c=conversationIssueStage(i);return{key:c.ended?'idle':c.key==='closed'?'closed':'active',short:c.short,title:`对话交付 · ${c.label}`,body:c.hint};}
  if(normalizeRunStatus(latestIssueRun(i)?.status)==='cancelled')return{key:'idle',short:'已取消',title:'运行已取消',body:'这次运行已结束且工作区已清理，不能接着原记录重试。可以重新触发整条 LOOP。'};
  if(health==='attention')return{key:'attention',short:'失败',title:'运行失败',body:`停在「${stage.label}」。可从失败节点重试，或整条重新触发。`};
  if(stage.key==='waiting')return{key:'waiting',short:'待确认',title:'等待确认',body:`「${stage.label}」需要批准后才会继续。`};
  if(health==='active')return{key:'active',short:'进行中',title:'进行中',body:`当前在「${stage.label}」。`};
  if(health==='closed')return{key:'closed',short:'已完成',title:'已完成',body:'全部节点已通过。结果不对可以重新触发整条，或点某个节点从那里重跑。'};
  if(stage.key==='manual')return{key:'idle',short:stage.label,title:stage.label,body:stage.hint};
  if(issueWithoutSOP(i))return{key:'idle',short:'未开始',title:'尚未开始',body:'这条需求不使用 LOOP，在对话里澄清需求、直接改代码；定时任务不会自动认领它。'};
  return{key:'idle',short:'未开始',title:'尚未执行',body:'触发后会按 LOOP 执行。未绑定仓库时会先确认绑定。'};
}
function issueIdForRun(runId){
  const run=(state.data.runs||[]).find(r=>r.id===runId)||(state.activeRun?.id===runId?state.activeRun:null);
  return run?.executionContext?.issueId||(state.data.tasks||[]).find(t=>t.runId===runId)?.issueId||null
}
function gongfengIssueClosed(i){
  return String(i?.source||'').toLowerCase()==='gongfeng' && String(i?.externalRef?.externalState||'').toLowerCase()==='closed';
}
function deliveryLocked(i){return String(i?.deliveryState||'').toLowerCase()==='merged'}
function issueManuallyClosed(i){return String(i?.status||'').toLowerCase()==='closed'&&String(i?.closeSource||'').toLowerCase()!=='external'}
function issueExternalState(i){return String(i?.externalRef?.externalState||'').trim().toLowerCase()}
function issueExternalReopened(i){
  // Trackers reopen into their own states (TAPD: progressing/new/status_N),
  // so anything that is not closed counts, matching ReopenDeliveredIssue.
  const s=issueExternalState(i);
  return i?.closeSource==='external'&&!!i.externalRef&&!['closed','已关闭'].includes(s);
}
function issueCanReopen(i){
  return issueExternalReopened(i)||(!issueTrackerClosed(i)&&(issueManuallyClosed(i)||deliveryLocked(i)));
}
function issueTrackerClosed(i){
  if(String(i?.status||'').toLowerCase()==='closed'&&String(i?.closeSource||'').toLowerCase()==='external')return true;
  if(gongfengIssueClosed(i))return true;
  const s=issueExternalState(i);
  return s==='closed'||s==='已关闭';
}
function issueInPlanning(i){
  const s=issueExternalState(i);
  return s==='planned'||s==='规划中'||s==='planning';
}
function issueExternallyDone(i){
  return ['done','已完成','完成','合入','已合入'].includes(issueExternalState(i));
}
function deliveryMRLinked(i){return deliveryMRList(i).length>0}
// 待处理 MR：已创建但还没合入的 MR（opened/reopened）。状态未知的历史 MR 不计入，避免数字虚高。
function pendingDeliveryMRCount(i){return deliveryMRList(i).filter(m=>['opened','reopened'].includes(String(m.state||'').toLowerCase())).length}
// 需求绑定的仓库，主仓库在前；一个都没绑时按项目默认仓库算。需求列表和详情概览共用。
function issueBoundRepositories(i,project){
  const ids=[...(i?.repositoryIds||[]),...(i?.referenceRepositoryIds||[])],main=i?.repositoryId;
  const bound=(state.data.repositories||[]).filter(x=>ids.includes(x.id)||x.id===main||(!i.skipDefaultRepository&&!(ids.length||main)&&x.id===project?.defaultRepositoryId));
  return [bound.find(x=>x.id===main),...bound.filter(x=>x.id!==main)].filter(Boolean);
}
// 多仓库交付每个仓库一个 MR；旧数据只有 deliveryMrUrl。
function deliveryMRList(i){
  // GitHub PR 的仓库键与后端一致写成 github:owner/repo（domain.ParseGongfengMRs）。
  const withRef=m=>{
    let url;
    try{url=new URL(m.url)}catch{return {...m,project:m.project||'',iid:m.iid||0}}
    if(!['http:','https:'].includes(url.protocol))return {...m,project:m.project||'',iid:m.iid||0};
    const mr=url.pathname.match(/^\/(.+?)(?:\/-)?\/merge_requests\/(\d+)(?:\/|$)/);
    const pr=url.pathname.match(/^\/(.+?)\/pull\/(\d+)(?:\/|$)/i);
    const project=mr?.[1]||(pr&&url.hostname==='github.com'?`github:${pr[1]}`:'');
    return {...m,project:m.project||project,iid:m.iid||Number(mr?.[2]||pr?.[2])||0};
  };
  const list=(i?.deliveryMrs||[]).filter(m=>String(m?.url||'').trim());
  if(list.length)return list.map(withRef);
  const url=String(i?.deliveryMrUrl||'').trim();
  return url?[withRef({url,state:i?.deliveryMrState||''})]:[];
}
const deliveryMRStateText={merged:'已合入',integrated:'已合入基线',opened:'待合入',reopened:'待合入',closed:'已关闭'};
// GitHub 的合并请求叫 PR、编号写 #3；工蜂叫 MR、编号写 !3。GitHub 仓库在平台里存成 github:owner/repo。
// 只看 URL 路径，与 deliveryMRList 的解析一致：查询串里的 /pull/N 不算 PR。
function deliveryMRIsPR(mr){
  if(String(mr?.project||'').startsWith('github:'))return true;
  let url;try{url=new URL(String(mr?.url||''))}catch{return false}
  if(!['http:','https:'].includes(url.protocol)||/\/merge_requests\/\d+(?:\/|$)/.test(url.pathname))return false;
  return /^\/.+?\/pull\/\d+(?:\/|$)/i.test(url.pathname);
}
function deliveryMRWord(mr){return deliveryMRIsPR(mr)?'PR':'MR'}
function deliveryMRRef(mr){const iid=Number(mr?.iid)||0;return iid?`${deliveryMRIsPR(mr)?'#':'!'}${iid}`:''}
// 仓库路径给人看时去掉平台内部的 github: 前缀。
function repoPathLabel(project){return String(project||'').replace(/^github:/,'')}
function deliveryMRButtons(issue,{cls='button ghost small'}={}){
  const list=deliveryMRList(issue);
  return list.map(mr=>{
    const ref=deliveryMRRef(mr),word=deliveryMRWord(mr);
    const repo=mr.repository||repoPathLabel(mr.project).split('/').pop();
    const label=list.length>1?`打开 ${word} · ${repo||'仓库'}${ref?` ${ref}`:''}`:`打开 ${word}`;
    const st=deliveryMRStateText[String(mr.state||'').toLowerCase()];
    return `<a class="${cls}" href="${escapeHTML(safeURL(mr.url))}" target="_blank" rel="noopener noreferrer" title="${escapeHTML([repoPathLabel(mr.project),st].filter(Boolean).join(' · ')||mr.url)}">${escapeHTML(label)} ↗</a>`;
  }).join('');
}
function deliveryLockedLabel(i){
  if(issueManuallyClosed(i))return '关闭';
  const state=String(i?.deliveryMrState||'').toLowerCase();
  // 旧版手动关闭会写入 deliveryState=merged、deliveryMrState=closed，但没有 MR 链接。
  if(!deliveryMRLinked(i))return state==='closed'?'已关闭':'交付闭环';
  switch(state){
    case 'merged':return 'MR 已合入';
    case 'integrated':return '已合入基线';
    case 'closed':return 'MR 已关闭';
    default:return '交付闭环';
  }
}
// 工蜂合入 MR 后会把工单关掉。有真实合入结果时，展示以 MR 为准。
function issueMergedDelivery(i){
  if(!deliveryLocked(i))return false;
  const label=deliveryLockedLabel(i);
  return label==='MR 已合入'||label==='已合入基线';
}
// 对话里直接改代码的需求：只在对话工作区里做，没有派发过 LOOP。对话工作区没有节点，
// 状态按 MR 交付推进；会话删除后工作区记录可能已经不在，所以也认需求上记的来源会话。
function conversationWorkspaceIssue(i,run=issueExecution(i).run){
  if(!i||latestIssueTask(i))return false;
  if(run&&run.kind!=='workspace')return false;
  const runs=(state.data.runs||[]).filter(r=>r.executionContext?.issueId===i.id&&!r.executionContext?.parentRunId);
  if(runs.some(r=>r.kind!=='workspace'))return false;
  return run?.kind==='workspace'||runs.length>0||!!String(i.conversationSessionId||'').trim();
}
function conversationIssueStage(i){
  const states=deliveryMRList(i).map(m=>String(m.state||'').toLowerCase());
  if(states.length){
    if(states.every(s=>s==='merged'))return{key:'closed',label:'MR 已合入',short:'已合入',width:100,hint:'对话提交的 MR 已合入默认分支'};
    if(states.every(s=>s==='merged'||s==='integrated'))return{key:'closed',label:'已合入基线',short:'已合入基线',width:100,hint:'对话提交的 MR 已合入集成分支，尚未进默认分支'};
    if(states.every(s=>s==='closed'))return{key:'closed',ended:true,label:'MR 已关闭',short:'MR 已关闭',width:100,hint:'MR 没有合入就关闭了，需要继续时在对话里重新提交'};
    return{key:'active',label:'MR 待合入',short:'待合入',width:60,hint:'对话已提交 MR，合入默认分支后需求自动完成'};
  }
  const status=String(i?.status||'').toLowerCase();
  if(status==='done')return{key:'closed',label:'已完成',short:'已完成',width:100,hint:'需求已完成'};
  if(status==='in_review')return{key:'active',label:'已直推 · 待验收',short:'待验收',width:60,hint:'改动已直接推送到共享分支，没有 MR，验收后可关闭需求'};
  return{key:'active',label:'对话开发中',short:'开发中',width:15,hint:'在对话工作区里直接改代码，提交 MR 后进入待合入'};
}
// 对话需求没有 LOOP 节点，进度列按交付阶段显示文字；合入或关闭后沿用原来的显示。
// MR 没合入就关闭（ended）不算交付完成，进度条置灰而不是绿色。
function conversationIssueProgress(i,run){
  if(issueManuallyClosed(i)||issueTrackerClosed(i)||deliveryLocked(i)||!conversationWorkspaceIssue(i,run))return null;
  const stage=conversationIssueStage(i);
  return{text:stage.short,width:stage.width,title:stage.hint,done:stage.key==='closed'&&!stage.ended,ended:!!stage.ended};
}
// 打开需求关联的会话；项目成员看到的是只读会话，私人会话仍只对本人可见。
function issueConversationURL(issue,session){
  const url=new URL('/',location.origin);
  url.searchParams.set('projectId',issue.projectId);
  if(session)url.searchParams.set('chatSession',session);else url.searchParams.set('chatIssue',issue.id);
  url.hash='/collaboration';
  return url.href;
}
function deliveryBlockReason(i){
  if(issueManuallyClosed(i))return'工作项已关闭，请先重新打开工作项再触发 LOOP';
  if(!deliveryLocked(i))return'';
  const label=deliveryLockedLabel(i);
  if(label==='已关闭'||label==='关闭')return'工作项已关闭，请先重新打开工作项再触发 LOOP';
  return label==='交付闭环'?'工作项已交付闭环，请先重新打开后再触发 LOOP':`${label}，请先重新打开工作项再触发 LOOP`;
}
function issueExecutionBlocked(i){
  if(issueExternalReopened(i))return lfT('外部状态已变化，工作项在平台仍为关闭状态。请确认后在平台重新打开，再触发 LOOP','The external status changed. This issue is still closed in LoopForge. Check its status and reopen it here before starting a LOOP.');
  if(issueTrackerClosed(i)&&!issueManuallyClosed(i))return'外部工作项已关闭，请先在外部系统重新打开';
  const blocked=deliveryBlockReason(i);
  if(blocked)return blocked;
  return'';
}
// Mirrors domain.UnmetIssuePrerequisites: a requirement waits for the
// requirements it lists in dependsOn, and a parent for its children. A
// cancelled child left the parent's scope; a deleted prerequisite no longer blocks.
function issueStatusCompleted(i){return ['done','closed','completed'].includes(String(i?.status||'').trim().toLowerCase())}
function issueChildren(issue){
  if(!issue?.id)return[];
  return (state.data.issues||[]).filter(x=>x.id!==issue.id&&x.projectId===issue.projectId&&x.parentId===issue.id).sort((a,b)=>(a.number||0)-(b.number||0));
}
function issueUnmetPrerequisites(issue){
  if(!issue?.id)return[];
  const byId=new Map((state.data.issues||[]).filter(x=>x.projectId===issue.projectId).map(x=>[x.id,x]));
  const deps=(issue.dependsOn||[]).map(id=>byId.get(id)).filter(dep=>dep&&dep.id!==issue.id&&!issueStatusCompleted(dep)).map(dep=>({issue:dep,relation:'dependency'}));
  const children=issueChildren(issue).filter(child=>!issueStatusCompleted(child)&&child.status!=='cancelled').map(child=>({issue:child,relation:'child'}));
  return [...deps,...children];
}
function issuePrerequisiteLabel(issue){return `${issueKeyLabel(issue)} ${issue.title||''}（${issueStatusLabel(issue.status||'backlog')}）`}
function issuePrerequisiteBlockReason(issue){
  const unmet=issueUnmetPrerequisites(issue);
  if(!unmet.length)return'';
  const deps=unmet.filter(p=>p.relation==='dependency').map(p=>issuePrerequisiteLabel(p.issue));
  const children=unmet.filter(p=>p.relation==='child').map(p=>issuePrerequisiteLabel(p.issue));
  return [deps.length?lfT('前置需求未完成：','Prerequisites not completed: ')+deps.join(lfT('、',', ')):'',children.length?lfT('子需求未完成：','Child requirements not completed: ')+children.join(lfT('、',', ')):''].filter(Boolean).join(lfT('；','; '));
}
function prerequisiteWaitHint(issue){
  const reason=issuePrerequisiteBlockReason(issue);
  return `<span class="muted" title="${escapeHTML(reason)}">${escapeHTML(issue.autoDispatch?lfT('前置完成后自动启动','Starts once prerequisites finish'):lfT('等待前置需求完成','Waiting for prerequisites'))}</span>`;
}
function closedTrackerHint(issue){if(issueExternalReopened(issue))return `<span class="muted">${escapeHTML(issueExecutionBlocked(issue))}</span>`;const label=issue?.source==='gongfeng'?'工蜂':'外部工作项';return `<span class="muted" title="${label}已关闭，不能触发 LOOP">${label}已关闭，不能触发</span>`}
function deliveredHint(issue){const label=deliveryLockedLabel(issue);return `<span class="muted" title="${escapeHTML(label)}，请在详情中重新打开后才可触发">${escapeHTML(label)}</span>`}
function reopenDeliveredButton(issue,{cls='button primary small'}={}){if(!issueCanReopen(issue))return'';return `<button type="button" class="${cls}" data-reopen-issue="${escapeHTML(issue.id)}">重新打开</button>`}
function canRetriggerIssue(issue,run){
  if(!issue||issueManuallyClosed(issue)||issueTrackerClosed(issue))return false;
  if(clarificationNeedsConfirm(issue))return false;
  const current=run||latestIssueRun(issue);
  if(current&&['queued','running','waiting'].includes(current.status))return false;
  if(deliveryLocked(issue))return true;
  return ['succeeded','failed','cancelled'].includes(normalizeRunStatus(current?.status));
}
function retriggerButton(issue,run,{ghost=false,cls}={}){
  if(!canRetriggerIssue(issue,run))return'';
  const klass=cls||(ghost?'button ghost small':'button primary small');
  return `<button type="button" class="${klass}" data-retrigger-issue="${escapeHTML(issue.id)}" title="整条 LOOP 从头再开一条新运行，旧记录保留">重新触发</button>`;
}
function triggerSOPButton(issue,{ghost=false,cls='button primary small',text='触发'}={}){
  if(!issueProjectWritable(issue.projectId))return '';
  if(issueWithoutSOP(issue))return `<button class="${ghost?'button ghost small':cls}" data-chat-issue="${escapeHTML(issue.id)}" title="这条需求不使用 LOOP">去对话处理</button>`;
  if(issueExecutionBlocked(issue))return issueTrackerClosed(issue)&&!issueManuallyClosed(issue)?closedTrackerHint(issue):deliveredHint(issue);
  if(clarificationNeedsConfirm(issue))return `<button class="${ghost?'button ghost small':cls}" data-start-clarify title="请先确认澄清结论并写回原单">去确认结论</button>`;
  if(issuePrerequisiteBlockReason(issue))return prerequisiteWaitHint(issue);
  return `<button class="${ghost?'button ghost small':cls}" data-dispatch-issue="${escapeHTML(issue.id)}">${text}</button>`;
}
function issueActionButtons(i){
  if(!issueProjectWritable(i.projectId))return `<button type="button" class="issue-act" data-open-issue="${escapeHTML(i.id)}">查看</button>`;
  const {task,run}=issueExecution(i),stage=issueCurrentStage(i),health=issueRunHealth(i);
  const more=`<button type="button" class="issue-act-more" data-issue-menu="${escapeHTML(i.id)}" title="更多操作" aria-label="更多操作"><svg class="agent-icon harness-icon" data-icon="more-horizontal" width="16" height="16" aria-hidden="true" focusable="false"></svg></button>`;
  // 对话工作区没有节点，查看打开需求详情里的对话交付，而不是空的运行页。
  if(conversationWorkspaceIssue(i,run))return `<button type="button" class="issue-act" data-open-issue="${escapeHTML(i.id)}" data-dtab="sop">查看</button>${more}`;
  if(issueManuallyClosed(i)||deliveryLocked(i)||issueTrackerClosed(i))return `${run?`<button type="button" class="issue-act" data-view-run="${escapeHTML(run.id)}">查看</button>`:''}${more}`;
  if(issueClarifying(i.id))return `<button type="button" class="issue-act" data-open-issue="${escapeHTML(i.id)}" data-dtab="clarify">查看分析</button>${more}`;
  if(clarificationNeedsConfirm(i))return `<button type="button" class="issue-act primary" data-open-issue="${escapeHTML(i.id)}" data-dtab="clarify">确认结论</button>${more}`;
  if(stage.key==='waiting')return `<button type="button" class="issue-act primary" data-open-issue="${escapeHTML(i.id)}" data-dtab="sop">${run?.pauseRequested?'继续流程':'去确认'}</button>${more}`;
  if(normalizeRunStatus(run?.status)==='cancelled')return `${run?`<button type="button" class="issue-act" data-view-run="${escapeHTML(run.id)}">查看</button>`:''}${more}`;
  if(run?.status==='failed'){
    return `<button type="button" class="issue-act danger" data-open-issue="${escapeHTML(i.id)}" data-dtab="sop" title="查看失败原因并选择恢复方式">处理失败</button>${more}`;
  }
  if(health==='active'||health==='attention')return `<button type="button" class="issue-act" data-view-run="${escapeHTML(run?.id||'')}">查看</button>${more}`;
  if(health==='closed')return `${run?`<button type="button" class="issue-act" data-view-run="${escapeHTML(run.id)}">查看</button>`:''}${more}`;
  if(isConnectedTracker(i)&&issueWithoutSOP(i)&&!run&&!task&&typeof issuePlannerEntry==='function'&&issuePlannerEntry(i,{run,task})){
    return `<button type="button" class="issue-act primary" data-plan-row="${escapeHTML(i.id)}" title="${lfT('预览 LOOP 或组建小队','Preview a LOOP or assemble a squad')}">${lfT('规划交付','Plan')}</button>${more}`;
  }
  if(issueWithoutSOP(i))return `<button type="button" class="issue-act primary" data-chat-issue="${escapeHTML(i.id)}" title="这条需求不使用 LOOP，在对话里澄清和改代码">去对话</button>${more}`;
  const waitingFor=!run&&issuePrerequisiteBlockReason(i);
  if(waitingFor)return `<button type="button" class="issue-act" data-open-issue="${escapeHTML(i.id)}" data-dtab="overview" title="${escapeHTML(waitingFor)}">${lfT('查看前置','View prerequisites')}</button>${more}`;
  return `<button type="button" class="issue-act primary" data-trigger-issue="${escapeHTML(i.id)}" data-trigger-workflow="${escapeHTML(i.workflowId||'')}" title="${i.workflowId?'按已关联的 LOOP 从头执行；遇到人工确认会停下等你，失败后可在需求详情查看原因并重试':'尚未绑定 LOOP，触发时会先确认绑定'}">触发</button>${more}`;
}
function setIssueRunFilter(value,toggle=true){
  const next=toggle&&state.issueRunFilter===value?'':(value||'');
  state.issueRunFilter=next;
  resetListPage('issues');
  const sel=$('#issueRunFilter');if(sel)sel.value=next;
  if(next==='attention'&&state.issueView==='kanban')setIssueView('table',false);
  if(!$('#issuesView')?.classList.contains('active'))switchView('issues');
  else renderIssues();
}
let issueMenuPopover=null,issueMenuTrigger=null;
function ensureIssueMenuPopover(){
  if(issueMenuPopover)return issueMenuPopover;
  issueMenuPopover=document.createElement('div');
  issueMenuPopover.id='issueActionPopover';
  issueMenuPopover.className='issue-action-popover';
  issueMenuPopover.hidden=true;
  document.body.appendChild(issueMenuPopover);
  document.addEventListener('click',e=>{
    if(issueMenuPopover.hidden)return;
    if(issueMenuPopover.contains(e.target)||e.target.closest('[data-issue-menu]'))return;
    hideIssueActionMenu();
  });
  window.addEventListener('resize',hideIssueActionMenu,{passive:true});
  window.addEventListener('scroll',hideIssueActionMenu,{passive:true});
  document.addEventListener('keydown',e=>{
    if(issueMenuPopover.hidden)return;
    if(e.key==='Escape'){
      e.preventDefault();
      hideIssueActionMenu();
      issueMenuTrigger?.focus({preventScroll:true});
    }else if(['ArrowDown','ArrowUp','Home','End'].includes(e.key)){
      e.preventDefault();
      const items=[...issueMenuPopover.querySelectorAll('button:not(:disabled)')];
      const current=items.indexOf(document.activeElement);
      const next=e.key==='Home'?0:e.key==='End'?items.length-1:(current+(e.key==='ArrowUp'?-1:1)+items.length)%items.length;
      items[next]?.focus();
    }else if(e.key==='Tab'){
      hideIssueActionMenu();
      issueMenuTrigger?.focus({preventScroll:true});
    }
  });
  return issueMenuPopover;
}
function hideIssueActionMenu(){
  issueMenuTrigger?.setAttribute('aria-expanded','false');
  if(issueMenuPopover&&!issueMenuPopover.hidden){
    issueMenuPopover.hidden=true;
    issueMenuPopover.innerHTML='';
  }
}
function showIssueActionMenu(e,issueId){
  e.preventDefault();
  e.stopPropagation();
  const issue=(state.data?.issues||[]).find(i=>i.id===issueId);
  if(!issue)return;
  issueMenuTrigger?.setAttribute('aria-expanded','false');
  issueMenuTrigger=e.currentTarget;
  issueMenuTrigger.setAttribute('aria-expanded','true');
  issueMenuTrigger.setAttribute('aria-controls','issueActionPopover');
  const menu=ensureIssueMenuPopover();
  const isClosed=issue.status==='done'||issueCanReopen(issue);
  const mayPlan=!isClosed&&typeof issuePlannerEntry==='function'&&issuePlannerEntry(issue,issueExecution(issue));
  menu.innerHTML=`
    ${mayPlan?`<button type="button" class="issue-popover-item" data-action="plan">${huiIcon('sparkles','popover-icon')}${lfT('规划交付与组队','Plan & assemble')}</button>`:''}
    ${mayPlan&&isConnectedTracker(issue)&&issueWithoutSOP(issue)?`<button type="button" class="issue-popover-item" data-action="discuss">${huiIcon('message-square','popover-icon')}${lfT('去对话','Discuss')}</button>`:''}
    ${issueManuallyClosed(issue)?'':`<button type="button" class="issue-popover-item" data-action="edit">${huiIcon('edit','popover-icon')}编辑需求</button>`}
    ${(issueTrackerClosed(issue)&&!issueExternalReopened(issue))||(!isClosed&&!issueCanClose(issue))?'':!isClosed?`<button type="button" class="issue-popover-item danger" data-action="close">${huiIcon('close','popover-icon')}关闭需求</button>`:`<button type="button" class="issue-popover-item" data-action="reopen">${huiIcon('undo','popover-icon')}重新打开</button>`}
    ${issueDeleteControlHTML(issue,{menu:true})}
  `;
  window.AgentFlowHarnessIcons?.hydrate?.(menu);
  menu.querySelector('[data-action="plan"]')?.addEventListener('click',ev=>{
    ev.stopPropagation();hideIssueActionMenu();openIssuePlanner(issue);
  });
  menu.querySelector('[data-action="discuss"]')?.addEventListener('click',ev=>{
    ev.stopPropagation();hideIssueActionMenu();openIssueInChatById(issue.id);
  });
  const edit=menu.querySelector('[data-action="edit"]');
  if(edit)edit.onclick=ev=>{
    ev.stopPropagation();
    hideIssueActionMenu();
    openIssue(issue);
  };
  const deleteBtn=menu.querySelector('[data-action="delete"]');
  if(deleteBtn&&!deleteBtn.disabled)deleteBtn.onclick=ev=>{
    ev.stopPropagation();
    hideIssueActionMenu();
    deleteIssueById(issue.id);
  };
  bindIssueDeletionContext(menu);
  const closeBtn=menu.querySelector('[data-action="close"]');
  if(closeBtn){
    closeBtn.onclick=ev=>{
      ev.stopPropagation();
      hideIssueActionMenu();
      closeIssueById(issue.id);
    };
  }
  const reopenBtn=menu.querySelector('[data-action="reopen"]');
  if(reopenBtn){
    reopenBtn.onclick=ev=>{
      ev.stopPropagation();
      hideIssueActionMenu();
      reopenDeliveredIssue(issue.id);
    };
  }
  menu.hidden=false;
  menu.querySelector('button:not(:disabled)')?.focus();
  const btn=e.currentTarget;
  const rect=btn.getBoundingClientRect();
  const menuWidth=menu.offsetWidth||136;
  const menuHeight=menu.offsetHeight||72;
  let left=rect.right-menuWidth;
  left=Math.max(8,Math.min(left,window.innerWidth-menuWidth-8));
  let top=rect.bottom+4;
  if(top+menuHeight>window.innerHeight-8){
    top=rect.top-menuHeight-4;
  }
  menu.style.position='fixed';
  menu.style.left=`${Math.round(left)}px`;
  menu.style.top=`${Math.round(Math.max(8,top))}px`;
}
function bindIssueRowActions(root=document){
  bindIssueTriggers(root);
  root.querySelectorAll('[data-plan-row]').forEach(button=>button.onclick=e=>{
    e.stopPropagation();
    const issue=state.data.issues.find(i=>i.id===button.dataset.planRow);
    if(issue)openIssuePlanner(issue);
  });
  root.querySelectorAll('[data-issue-menu]').forEach(button=>button.onclick=e=>showIssueActionMenu(e,button.dataset.issueMenu));
  root.querySelectorAll('[data-edit-issue]').forEach(button=>button.onclick=e=>{e.stopPropagation();const id=button.dataset.editIssue;openIssue((state.data.issues||[]).find(i=>i.id===id)||(id?{id}:null))});
  root.querySelectorAll('[data-open-issue]').forEach(button=>button.onclick=e=>{e.stopPropagation();openIssueDetail(button.dataset.openIssue,button.dataset.dtab||'sop')});
  root.querySelectorAll('[data-open-logs]').forEach(button=>button.onclick=e=>{e.stopPropagation();openRunFromId(button.dataset.openLogs,{forceRuns:true})});
  root.querySelectorAll('[data-open-run]').forEach(button=>button.onclick=e=>{e.stopPropagation();openRunFromId(button.dataset.openRun)});
  root.querySelectorAll('[data-view-run]').forEach(button=>button.onclick=e=>{e.stopPropagation();if(button.dataset.viewRun){switchView('runs');showRunDetail(button.dataset.viewRun)}});
  root.querySelectorAll('[data-resume-run]').forEach(button=>button.onclick=e=>{e.stopPropagation();resumeRun(button.dataset.resumeRun,button)});
  root.querySelectorAll('[data-pass-node]').forEach(button=>button.onclick=e=>{e.stopPropagation();passFailedNode(button.dataset.passNode,button.dataset.node,button)});
  root.querySelectorAll('[data-reopen-issue]').forEach(button=>button.onclick=e=>{e.stopPropagation();reopenDeliveredIssue(button.dataset.reopenIssue)});
  root.querySelectorAll('[data-retrigger-issue]').forEach(button=>button.onclick=e=>{e.stopPropagation();retriggerIssue(button.dataset.retriggerIssue)});
  root.querySelectorAll('[data-chat-issue]').forEach(button=>button.onclick=e=>{e.stopPropagation();openIssueInChatById(button.dataset.chatIssue)});
  root.querySelectorAll('[data-rerun-from-here]').forEach(button=>button.onclick=e=>{e.stopPropagation();openRerunFromNode(state.issueDetailData?.run,button.dataset.rerunFromHere)});
  root.querySelectorAll('[data-close-issue]').forEach(button=>button.onclick=e=>{e.stopPropagation();closeIssueById(button.dataset.closeIssue)});
}
// Lanes that decide a requirement's current stage. A LOOP the requirement no
// longer binds (orphan) is history once it has finished: the drawer lists it
// under 「还跑过」, and it must not override the bound LOOP that ran after it.
// Orphans still running or waiting are live work and keep counting. Mirrors
// requirementStatusLanes on the server: a bound lane only counts once it has a
// run, so a dispatch that never produced one cannot hide the orphan lane.
function issueStatusLanes(i){
  const lanes=clientIssueLanes(i).filter(l=>l.started);
  if(!lanes.some(l=>!l.orphan&&l.latestRunId))return lanes;
  return lanes.filter(l=>!l.orphan||l.status==='active'||l.status==='waiting');
}
function issueLaneStage(i){
  const lanes=issueStatusLanes(i);
  if(lanes.length<2)return null;
  const attn=lanes.find(l=>l.status==='attention');
  if(attn)return{key:'attention',label:lfT(`失败 · ${attn.label}`,`Failed · ${attn.label}`),hint:lfT(`${attn.label}需要介入`,`${attn.label} needs attention`)};
  const wait=lanes.find(l=>l.status==='waiting');
  if(wait)return{key:'waiting',label:lfT(`${wait.label}待确认`,`${wait.label} waiting`),hint:lfT(`${wait.label}等待人工判断`,`${wait.label} awaiting approval`)};
  const active=lanes.find(l=>l.status==='active');
  if(active)return{key:'active',label:lfT(`${active.label}进行中`,`${active.label} running`),hint:lfT(`${active.label}正在执行`,`${active.label} is running`)};
  if(lanes.every(l=>l.status==='succeeded'||l.status==='closed'))return{key:'closed',label:'交付闭环',hint:'已跑过的泳道均已通过'};
  return{key:'active',label:lanes.map(l=>l.label).join(' / '),hint:'多条 LOOP 并行'};
}
// Nested LOOP approval must surface on the requirement banner too: the top run
// only shows its LOOP node as "running", the waiting_approval lives in the
// child run, which the server snapshot already reports (overall.status).
function issueNestedWaitingStage(i){
  const snap=state.issueDetailData?.requirement;
  if(snap?.issue?.id!==i.id||snap.overall?.status!=='waiting')return null;
  const findWait=stages=>{
    for(const st of stages||[]){
      if(st.status==='waiting_approval')return st;
      const deep=findWait(st.children);
      if(deep)return deep;
    }
    return null;
  };
  for(const lane of snap.lanes||[]){
    if(!lane.started||lane.status!=='waiting')continue;
    const hit=findWait(lane.stages);
    if(hit)return{key:'waiting',label:hit.name&&hit.name!==hit.nodeId?hit.name:'待确认',hint:'等待人工判断'};
  }
  return null;
}
function issueCurrentStage(i){
  const {task,run,workflow}=issueExecution(i);
  if(issueManuallyClosed(i))return{key:'closed',label:'已关闭',hint:'需求已手动关闭，重新打开后才可再次触发 LOOP'};
  if(issueExternalReopened(i))return{key:'closed',label:'已关闭',hint:issueExecutionBlocked(i)};
  if(issueTrackerClosed(i)&&!issueMergedDelivery(i))return{key:'closed',label:gongfengIssueClosed(i)?'工蜂已关闭':'已关闭',hint:'外部工作项已关闭'};
  if(deliveryLocked(i))return{key:'closed',label:deliveryLockedLabel(i),hint:'重新打开后才可再次触发 LOOP'};
  if(conversationWorkspaceIssue(i,run))return conversationIssueStage(i);
  if(!run){
    if(issueClarifying(i.id))return{key:'active',label:'澄清分析中',hint:'关闭网页也不会中断，完成后可回来查看'};
    if(clarificationNeedsConfirm(i)){
      return{key:'confirm',label:'待确认结论',hint:'确认写回原单（追加评论）后即可开始触发需求'};
    }
    if(task&&['queued','dispatched','running'].includes(task.status)){
      return{key:'active',label:task.status==='queued'?'排队中':'运行中',hint:lfT('任务已调度，正在准备执行工作区与 Agent 环境','Task scheduled; preparing workspace and Agent environment')};
    }
    if((i.status||'')==='done')return{key:'closed',label:'已完成',hint:'需求已完成'};
    const waitingFor=issuePrerequisiteBlockReason(i);
    if(waitingFor)return{key:'prerequisites',label:lfT('等待前置需求','Waiting for prerequisites'),hint:i.autoDispatch?`${waitingFor}${lfT('。全部完成后自动启动 LOOP','. The LOOP starts automatically once they finish')}`:waitingFor};
    // Questions are waiting for answers. Informational only: it neither
    // counts as 需要介入 nor blocks triggering the LOOP.
    if(i.clarification?.status==='in_progress'&&(i.clarification.questions||[]).length){
      return{key:'clarifying',label:'待澄清',hint:'澄清问题等待回答，不影响直接触发 LOOP'};
    }
    // A manual status change does not start a task, conversation or LOOP.
    if(!task&&!i.latestTaskId&&issueWithoutSOP(i)&&i.clarification?.status!=='ready'){
      return{key:'manual',label:lfT('手动跟进','Manual'),hint:lfT('这条需求不使用 LOOP。可以手动更新需求状态，或在对话里处理。','No LOOP selected. Update the status manually or work in chat.')};
    }
    if(i.kind==='requirement'){
      const ready=i.clarification?.status==='ready';
      const multi=issueLaneStage(i);
      if(multi)return multi;
      return{key:'not_started',label:ready?'澄清已完成':'等待执行',hint:ready?'可以进入研发 LOOP':'尚未创建运行'};
    }
    return{key:'not_started',label:'等待执行',hint:'尚未创建运行'};
  }
  if(run.status==='queued')return{key:'active',label:'排队中',hint:'获得项目名额后自动启动'};
  const multi=issueLaneStage(i);
  if(multi)return multi;
  if(run.status==='succeeded'){
    if(String(i.deliveryState||'').toLowerCase()==='reopened')return{key:'active',label:issueStatusLabel(i.status),hint:'已重新打开，当前状态以需求状态为准'};
    return{key:'closed',label:'交付闭环',hint:'全部节点已通过'};
  }
  const nestedWait=normalizeRunStatus(run.status)==='cancelled'?null:issueNestedWaitingStage(i);
  if(nestedWait)return nestedWait;
  const definitions=run.workflowSnapshot?.nodes||workflow?.nodes||[],byID=new Map(definitions.map(n=>[n.id,n]));
  const entries=Object.entries(run.nodes||{}).map(([id,node])=>[id,runNodeForDisplay(run,node)]);
  const ghost=isGhostRun(run);
  const findStatus=status=>entries.find(([,n])=>n.status===status);
  const current=normalizeRunStatus(run.status)==='cancelled'?findStatus('cancelled'):
    findStatus('failed')||findStatus('waiting_approval')||findStatus('running')||findStatus('pending_input')||findStatus('cancelled');
  if(current){
    const [id,node]=current,name=byID.get(id)?.name||id;
    if(node.status==='failed')return{key:'attention',label:`失败 · ${name}`,hint:String(node.error||'门禁失败').slice(0,120)};
    if(node.status==='waiting_approval')return{key:'waiting',label:name===id?'待确认':name,hint:'等待人工判断'};
    if(node.status==='cancelled')return{key:'attention',label:`已取消 · ${name}`,hint:'可重新触发整条 LOOP，不能接着这次运行重试'};
    if(node.status==='running'||node.status==='pending_input'){
      const hint=ghost?'运行状态已失效，但节点仍在执行，建议取消':String(node.activity||'Agent 正在执行');
      return{key:'active',label:name,hint};
    }
    return{key:'active',label:name,hint:'Agent 正在执行'};
  }
  if(run.status==='failed')return{key:'attention',label:'运行失败',hint:'打开查看失败原因'};
  if(normalizeRunStatus(run.status)==='cancelled')return{key:'attention',label:'运行已取消',hint:'可重新触发整条 LOOP，不能接着这次运行重试'};
  const last=[...entries].reverse().find(([,n])=>n.status==='succeeded');return{key:'not_started',label:last?(byID.get(last[0])?.name||last[0]):'等待调度',hint:last?'等待下一节点':'尚未开始'}
}
