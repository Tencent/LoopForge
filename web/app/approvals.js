// ================= 待办验收 =================
function waitingNodeId(run){return run.status==='queued'?undefined:Object.keys(run.nodes||{}).find(id=>run.nodes[id]?.status==='waiting_approval')}
function turnsExhausted(nr){
  if(nr?.recoveryState)return nr.recoveryState==='retry_decision_required';
  return /max turns|轮次用尽|是否重试/i.test(`${nr?.error||''} ${nr?.activity||''}`);
}
function humanContextFieldHTML(question=false){
  const label=question?lfT('你的答复（可选）','Your answer (optional)'):lfT('给后续步骤的说明（可选）','Notes for the next steps (optional)');
  const placeholder=question?lfT('逐项回答上面的问题，可附约束或验收标准','Answer the items above and include any constraints or acceptance criteria'):lfT('例如：补齐性能数据后再继续','Example: add the performance data before continuing');
  return `<label class="human-context-field"><span class="human-context-label" data-i18n-data>${escapeHTML(label)}</span><textarea data-human-context rows="3" data-i18n-data-attrs="placeholder" placeholder="${escapeHTML(placeholder)}"></textarea></label>`;
}
function readHumanContext(fromEl){
  const root=fromEl?.closest?.('[data-human-context-root], .approval-callout, .ap-card, .issue-outcome, .node-inspector, .human-decision');
  return String(root?.querySelector?.('[data-human-context]')?.value||'').trim();
}
// The server composes reason + context into the node feedback (and caps the
// context); sending them pre-merged would repeat the context in the prompt.
function withHumanContext(payload){
  const context=String(payload?.context||'').trim();
  if(!context)return payload;
  return {...payload, context};
}
function reworkTarget(node,nodes,workflow){
  // Accept either the run or its workflow snapshot; a squad node without an
  // explicit rejectTo falls back to its upstream edge.
  const wf=workflow?.workflowSnapshot||workflow;
  const previous=wf?.squad?(wf.edges||[]).find(edge=>edge.target===node?.id)?.source:'';
  const id=String(node?.rejectTo||previous||'').trim();
  if(!id)return null;
  return {id,name:workflowStepDisplayName(wf,(nodes||[]).find(n=>n.id===id))||id};
}
function queuedRunActionBlocked(runId){if(cachedRun(runId)?.status!=='queued')return false;toast(lfT('运行正在排队，请先取消排队','This run is queued — cancel the queue first'),'err');return true}
function waitingActionButtons(runId,nodeId,nr,node,nodes,run=cachedRun(runId),small=true){
  if(!runAcceptsApproval(run,nr)||nr?.status!=='waiting_approval'||runRecoveryKind(nr))return '';
  const size=small?' small':'';
  if(turnsExhausted(nr))return `<button class="button primary${size}" data-retry-node="${escapeHTML(runId)}" data-node="${escapeHTML(nodeId)}">重试本节点</button><button class="button danger-outline${size}" data-decline-retry="${escapeHTML(runId)}" data-node="${escapeHTML(nodeId)}">不重试</button>`;
  const target=reworkTarget(node,nodes,run?.workflowSnapshot);
  const rework=target?`<button class="button ghost${size}" data-reject="${escapeHTML(runId)}" data-node="${escapeHTML(nodeId)}" data-target="${escapeHTML(target.id)}" data-target-name="${escapeHTML(target.name)}" data-i18n-data>${lfT('退回上游「'+escapeHTML(target.name)+'」并重跑后续','Send back to “'+escapeHTML(target.name)+'” and rerun downstream')}</button>`:'';
  const retryLabel=isScriptWorkflowNode(node)?'重试当前节点':'补充信息，重跑当前节点';
  return `<button class="button primary${size}" data-approve="${escapeHTML(runId)}" data-node="${escapeHTML(nodeId)}">确认通过，继续下游</button><button class="button ghost${size}" data-retry-node="${escapeHTML(runId)}" data-node="${escapeHTML(nodeId)}">${retryLabel}</button>${rework}`;
}
// approvalWaitReason 说明人工门禁为什么停下：哪些上一步已完成待检查、确认后继续哪一步、
// 不通过打回到哪一步，以及节点配置的「确认要求」。中文与 internal/domain/approval_reason.go、
// chatbot/src/runs.js 同规则同文案；英文界面直接生成英文句子。句子里嵌着 LOOP 名、步骤名
// 和确认要求这些用户数据，渲染时要标 data-i18n-data，不能交给片段翻译拼成中英混排。
function approvalWaitReason(run,nodeId){
  const wf=run?.workflowSnapshot||{},nodes=wf.nodes||[],edges=wf.edges||[];
  const index=nodes.findIndex(n=>n.id===nodeId);
  if(index<0)return '';
  const node=nodes[index],label=id=>workflowStepDisplayName(wf,nodes.find(n=>n.id===id))||id;
  let up=edges.filter(e=>e.target===nodeId&&e.source).map(e=>e.source);
  let down=edges.filter(e=>e.source===nodeId&&e.target).map(e=>e.target);
  if(!edges.length){up=index>0?[nodes[index-1].id]:[];down=index+1<nodes.length?[nodes[index+1].id]:[]}
  up=up.filter(id=>run?.nodes?.[id]?.status==='succeeded');
  const wfName=String(wf.name?workflowDisplayName(wf):'').trim(),instructions=String(node.taskPrompt||'').trim();
  const zhName=id=>`「${label(id)}」`,enName=id=>`“${label(id)}”`;
  let zh=`${wfName?`LOOP「${wfName}」`:'该 LOOP'}在这一步设置了人工门禁`;
  zh+=up.length?`：${up.map(zhName).join('、')}已完成，需要有权限的成员检查结果后确认`:'，需要有权限的成员确认';
  zh+=down.length?`，确认后继续${down.map(zhName).join('、')}`:'，确认后运行结束';
  if(node.rejectTo)zh+=`；不通过可打回到${zhName(node.rejectTo)}重做`;
  zh+='。';
  if(instructions)zh+=`确认要求：${instructions}`;
  let en=`${wfName?`The LOOP “${wfName}”`:'This LOOP'} has a human approval gate at this step`;
  en+=up.length?`: ${up.map(enName).join(', ')} ${up.length>1?'are':'is'} done, and a member with access needs to check the results and approve`:', and a member with access needs to approve';
  en+=down.length?`. Approving continues to ${down.map(enName).join(', ')}`:'. Approving ends the run';
  if(node.rejectTo)en+=`; if it does not pass, send it back to ${enName(node.rejectTo)} to redo`;
  en+='.';
  if(instructions)en+=` Approval requirements: ${instructions}`;
  return lfT(zh,en);
}
function approvalUpstream(run,node) {
  if(!run||!node?.id)return new Set();
  const snapshot = run.workflowSnapshot || {};
  const incoming = new Map();
  for (const edge of snapshot.edges || []) {
    if (!incoming.has(edge.target)) incoming.set(edge.target, []);
    incoming.get(edge.target).push(edge.source);
  }
  const upstream = new Set([node.id]);
  for (const id of upstream) {
    for (const source of incoming.get(id) || []) upstream.add(source);
  }
  // Old linear snapshots may omit edges. The immediately preceding step is
  // also used by the approval explanation for those snapshots.
  if (!incoming.size) {
    const steps = snapshot.nodes || [];
    const index = steps.findIndex(step => step.id === node.id);
    if (index > 0) upstream.add(steps[index-1].id);
  }
  return upstream;
}
function approvalArtifactLinksHTML(run,node) {
  if (!node?.id || !run?.artifacts?.length) return '';
  const upstream=approvalUpstream(run,node);
  const links = run.artifacts.filter(artifact => {
    if (!upstream.has(artifact.nodeId)||artifact.stale||isRunRetrospectiveArtifact(artifact)) return false;
    const step = run.nodes?.[artifact.nodeId];
    return (artifact.nodeId === node.id || step?.status === 'succeeded') &&
      (!step?.attempt || !artifact.attempt || step.attempt === artifact.attempt);
  });
  if (!links.length) return '';
  const isHtml = artifact => typeof isHTMLArtifact === 'function' && isHTMLArtifact(artifact);
  const htmlLinks = links.filter(isHtml);
  const inlineProtos = htmlLinks.slice(0, 3).map(artifact => {
    const previewUrl = `/api/runs/${encodeURIComponent(run.id)}/artifacts/${encodeURIComponent(artifact.id)}`;
    return `<details class="approval-proto-details" data-approval-proto-url="${escapeHTML(previewUrl)}" data-approval-proto-title="${escapeHTML(artifactDeliveryName(artifact)||artifact.path||'HTML 原型预览')}">
      <summary>
        <span class="req-asset-kind-pill" data-kind="html">HTML 原型</span>
        <span>${escapeHTML(artifactDeliveryName(artifact))}</span>
        <span class="approval-proto-hint">展开交互预览</span>
      </summary>
      <div class="approval-proto-body"></div>
    </details>`;
  }).join('');
  return `<div class="callout-section"><strong class="callout-label">待审交付物</strong><div class="approval-artifacts">
    ${links.map(artifact => `<button type="button" class="button ghost small" data-review-run="${escapeHTML(run.id)}" data-review-artifact="${escapeHTML(artifact.id)}" title="${escapeHTML(artifact.path||artifact.name)}">${huiIcon(isHtml(artifact)?'globe':'doc')}<span data-i18n-data>${escapeHTML(artifactDeliveryName(artifact))}</span>${isHtml(artifact)?'<span class="req-asset-kind-pill" data-kind="html">HTML 原型</span>':''}</button>`).join('')}
  </div>${inlineProtos}</div>`;
}
// A passing Agent decision is not evidence that a test was executed.
function approvalTestEvidenceHTML(run,node){
  if(!run||!node?.id)return '';
  const upstream=approvalUpstream(run,node);
  const rows=[];
  const namedTest=/(?:测试|验证|验收|回归|单测|(?:^|[^a-z])(?:tests?|test[-_: ]?suite|e2e|pytest|jest|vitest|check|verify|verification|lint|ci)(?:$|[^a-z]))/i;
  for(const step of run.workflowSnapshot?.nodes||[]){
    if(!upstream.has(step.id))continue;
    const nr=run.nodes?.[step.id];
    if(!nr)continue;
    if(['script','command'].includes(step.type)&&namedTest.test([step.name,step.id,step.script,step.command].join(' '))&&['succeeded','failed'].includes(nr.status)){
      rows.push({label:step.name||step.id,passed:nr.status==='succeeded',detail:nr.error||nr.outputTail||nr.output});
    }
  }
  // Verification telemetry is optional on the compact approval listing.
  // Never reuse a previous retry as evidence for the current attempt.
  for(const event of run.telemetry||[]){
    if(!upstream.has(event.nodeId)||event.category!=='verification'||event.name!=='process.finished')continue;
    const a=event.attributes||{},nr=run.nodes?.[event.nodeId];
    const attempt=Number(event.attempt||a.attempt||0);
    if(!nr||!a.gateName||(nr.attempt>1&&!attempt)||(attempt&&nr.attempt&&attempt!==nr.attempt))continue;
    if(a.exitCode==null&&!['info','error'].includes(event.level))continue;
    const passed=event.level!=='error'&&Number(a.exitCode??0)===0;
    rows.push({label:a.gateName,passed,detail:event.message});
  }
  const reports=(run.artifacts||[]).filter(a=>{
    const nr=run.nodes?.[a.nodeId];
    return upstream.has(a.nodeId)&&nr&&!a.stale&&(!nr.attempt||(!a.attempt&&nr.attempt===1)||nr.attempt===a.attempt)&&/(?:测试报告|验收报告|junit|test[-_. ]?(?:report|results?|summary)|coverage\.)/i.test([a.name,a.path].join(' '));
  });
  const reportLinks=reports.map(a=>`<button type="button" class="button ghost small" data-review-run="${escapeHTML(run.id)}" data-review-artifact="${escapeHTML(a.id)}">${escapeHTML(a.name||a.path)}</button>`).join('');
  const checks=rows.map(row=>{
    const result=row.passed?lfT('通过','Passed'):lfT('未通过','Failed');
    const label=`<b class="review-check-status ${row.passed?'passed':'failed'}">${result}</b><span>${escapeHTML(row.label)}</span>`;
    const note=String(row.detail||'').trim();
    return note?`<details><summary>${label}</summary><pre>${escapeHTML(note.length>1800?'…'+note.slice(-1800):note)}</pre></details>`:`<div>${label}</div>`;
  }).join('');
  const empty=rows.length||reports.length?'':`<small>${lfT('暂无本轮测试记录，请核对运行详情或补充测试报告。','No test evidence for this attempt. Check run details or request a report.')}</small>`;
  return `<section class="review-checks" data-i18n-data><strong class="callout-label">${lfT('测试与验证','Tests and checks')}</strong>${checks}${reportLinks}${empty}</section>`;
}
function approvalReviewLinksHTML(run,node){
  const tests=approvalTestEvidenceHTML(run,node);
  const artifacts=approvalArtifactLinksHTML(run,node);
  const hasRepositories=(run?.repositories||[]).length||run?.repository?.repositoryId||run?.repository?.name;
  const diff=hasRepositories?`<button type="button" class="button ghost small" data-review-diff="${escapeHTML(run.id)}" data-i18n-data>${huiIcon('doc')}${lfT('查看已提交的代码变更','Review committed code changes')}</button>`:'';
  return tests||artifacts||diff?`<div class="approval-review-links">${tests}${artifacts}${diff}</div>`:'';
}
function bindReviewArtifactActions(root,run) {
  root.querySelectorAll('[data-review-diff]').forEach(button=>{
    button.onclick=()=>previewReviewDiff(button.dataset.reviewDiff,button);
  });
  root.querySelectorAll('[data-review-artifact]').forEach(button => {
    button.onclick = async () => {
      const {reviewRun,reviewArtifact} = button.dataset;
      let current = [run,cachedRun(reviewRun),...(state.approvalItems || [])].find(item =>
        item?.id === reviewRun && item.artifacts?.some(artifact => artifact.id === reviewArtifact));
      try {
        if (!current) current = await api(`/api/runs/${encodeURIComponent(reviewRun)}`,{silent:true});
        if (!current?.artifacts?.some(artifact => artifact.id === reviewArtifact)) throw new Error('待审交付物已更新，请刷新后重试');
        await previewArtifact(current,reviewArtifact,button);
      } catch(error) { toast(error.message,'err'); }
    };
  });
  root.querySelectorAll('.approval-proto-details').forEach(details => {
    details.addEventListener('toggle', () => {
      const hint = details.querySelector('.approval-proto-hint');
      if (hint) hint.textContent = details.open ? '收起预览' : '展开交互预览';
      if (!details.open) return;
      const body = details.querySelector('.approval-proto-body');
      if (!body || body.querySelector('iframe')) return;
      const frame = document.createElement('iframe');
      frame.title = details.dataset.approvalProtoTitle || 'HTML 原型预览';
      frame.setAttribute('sandbox', 'allow-scripts allow-forms');
      frame.setAttribute('referrerpolicy', 'no-referrer');
      frame.src = details.dataset.approvalProtoUrl || '';
      body.appendChild(frame);
    });
  });
}
function humanGateSectionsHTML(nr){
  const gate=nr?.gateResult;
  const sections=[];
  const reason=String(gate?.reason||nr?.error||nr?.feedback||'').trim();
  if(reason&&reason!==String(gate?.summary||'').trim()){
    const label=gate?.reason?lfT('Agent 判断依据','Agent assessment'):lfT('执行信息','Execution details');
    sections.push(`<div class="callout-section"><strong class="callout-label" data-i18n-data>${label}</strong><p class="callout-text" data-i18n-data>${escapeHTML(reason)}</p></div>`);
  }
  const findings=(gate?.findings||[]).filter(f=>String(f.evidence||'').trim());
  if(findings.length){
    const items=findings.map(f=>`<li><b>${escapeHTML(f.title||lfT('待确认项','Item to review'))}</b><p>${escapeHTML(f.evidence)}</p></li>`).join('');
    sections.push(`<div class="callout-section"><strong class="callout-label" data-i18n-data>${lfT('逐项证据','Evidence by item')}</strong><ul class="callout-findings" data-i18n-data>${items}</ul></div>`);
  }
  return sections.length?`<details class="approval-evidence"><summary data-i18n-data>${lfT('查看判断依据','Review the evidence')}</summary><div class="approval-evidence-content">${sections.join('')}</div></details>`:'';
}
function clarificationEvidenceHTML(run,kind='approval'){
  const clarification=run?.executionContext?.clarificationInput;
  const label=clarification?.status==='included'&&clarification.source==='conversation'
    ?lfT('本次运行已携带对话中确认的澄清结论与答复','This run included the clarification agreed in the conversation')
    :{
    included:lfT('本次运行已携带澄清结论','This run included the clarification summary'),
    not_ready:lfT('派发时澄清还未完成','Clarification was unfinished when dispatched'),
    missing:lfT('本次运行无可用的澄清结论','No clarification summary was available for this run')
  }[clarification?.status];
  if(!label)return '';
  const cls=kind==='run'?'run-meta-chip run-clarification-evidence':'approval-clarification';
  return `<span class="${cls}" data-i18n-data>${label}${clarification.revision?` · <code>${escapeHTML(clarification.revision)}</code>`:''}</span>`;
}
function approvalQuestionHTML(nr,run,node,nodeId=node?.id){
  const gate=nr?.gateResult;
  const requested=String(gate?.actionRequired||'').trim();
  const exhausted=turnsExhausted(nr);
  const question=exhausted?lfT('是否重试当前节点？','Retry this step?'):requested;
  const summary=String(gate?.summary||'').trim();
  const items=(gate?.findings||[]).map(f=>String(f.title||'').trim()).filter(Boolean);
  const why=!question&&!summary&&!items.length&&node?.type==='approval'?approvalWaitReason(run,node.id):'';
  return `<div class="approval-question">
    ${question?`<b data-i18n-data>${lfT('需要你确认','Your decision is needed')}</b><p data-i18n-data>${escapeHTML(question)}</p>`:''}
    ${summary&&summary!==question?`<div class="approval-summary"><b data-i18n-data>${lfT('结果摘要','Result summary')}</b><p data-i18n-data>${escapeHTML(summary)}</p></div>`:''}
    ${items.length?`<div><b data-i18n-data>${lfT('待答事项','Items to answer')}</b><ul class="callout-findings" data-i18n-data>${items.map(item=>`<li>${escapeHTML(item)}</li>`).join('')}</ul></div>`:''}
    ${why?`<div class="callout-section"><strong class="callout-label" data-i18n-data>${lfT('为什么需要人工确认','Why approval is needed')}</strong><p class="callout-text" data-i18n-data>${escapeHTML(why)}</p></div>`:''}
    ${!question&&!summary&&!items.length&&!why?`<p data-i18n-data>${lfT('请核对交付物和依据，再决定下一步。','Review the deliverables and evidence before deciding how to continue.')}</p>`:''}
    ${nodeApproversHTML(run,nodeId)}
    ${clarificationEvidenceHTML(run)}
  </div>`;
}
function approvalActionScopeHTML(nr,node){
  const note=turnsExhausted(nr)
    ? lfT('重试会重新执行此步骤。选择不重试会将其标记为失败。','Retry runs this step again. Declining marks it as failed.')
    : isScriptWorkflowNode(node)
      ? lfT('通过后继续后续步骤。重试会重新执行当前脚本。','Approving continues the workflow. Retrying runs the current script again.')
      : lfT('通过后继续后续步骤。重试会把答复附到当前步骤并重新执行。','Approving continues the workflow. Retrying includes your answer and runs the current step again.');
  return `<p class="approval-action-scope" data-i18n-data>${note}</p>`;
}
// The server rejects write actions from readers; hide the controls so a
// viewer does not have to click through a 403 to find out. Mirrors
// runWriteGuard/projectMemberWrites: the run's project is its execution
// context project, else its requirement's project; runs without a project,
// projects this client cannot see, and projects with neither an owner nor
// members are writable by any signed-in user.
function runWriteProjectId(run){
  const ctx=run?.executionContext||{};
  const own=String(ctx.projectId||'').trim();
  if(own)return own;
  const issue=ctx.issueId?(state.data?.issues||[]).find(i=>i.id===ctx.issueId):null;
  return String(issue?.projectId||'').trim();
}
function runDecisionBlock(run){
  if(!state.authRequired)return '';
  const user=state.currentUser;
  if(!user)return '';
  if(user.isGuest)return 'guest';
  if(user.isPlatformAdmin)return '';
  const projectId=runWriteProjectId(run);
  if(!projectId)return '';
  const project=(state.data?.projects||[]).find(p=>p.id===projectId);
  if(!project||(!Number(project.ownerId)&&!(project.members||[]).length))return '';
  const uid=Number(user.id);
  if(uid>0&&Number(project.ownerId)===uid)return '';
  const member=(project.members||[]).find(m=>Number(m.userId)===uid);
  if(!member)return 'outsider';
  return String(member.role||'').trim().toLowerCase()==='viewer'?'viewer':'';
}
function canDecideRun(run){return !runDecisionBlock(run)}
// An approval node may name its approvers, by user or by role (node.approvers
// in a LOOP, nodes[id].approvers in run views); the server
// (requireNodeApprover) then refuses everyone else except platform admins.
function approverRoleOptions(){
  return [
    {id:'owner',label:lfT('项目 Owner','Project owner')},
    {id:'maintainer',label:lfT('项目维护者','Project maintainers')},
    {id:'member',label:lfT('项目成员','Project members')},
    {id:'responsible',label:lfT('运行负责人','Run owner')},
  ];
}
function approverUserIds(approvers){return (approvers?.userIds||[]).map(Number).filter(id=>id>0)}
function approverRoles(approvers){const known=approverRoleOptions().map(r=>r.id);return (approvers?.roles||[]).filter(role=>known.includes(role))}
function approversDesignated(approvers){return approverUserIds(approvers).length>0||approverRoles(approvers).length>0}
// With a run, the run owner role also names who that is for this run.
function approversText(approvers,run){
  const responsible=userDisplay(userById(Number(run?.executionContext?.responsibleUserId)));
  const roles=approverRoles(approvers).map(role=>{
    const label=approverRoleOptions().find(r=>r.id===role).label;
    return role==='responsible'&&responsible?lfT(`${label}（${responsible}）`,`${label} (${responsible})`):label;
  });
  const users=approverUserIds(approvers).map(id=>userDisplay(userById(id))||`用户 ${id}`);
  return [...roles,...users].join(lfT('、',', '));
}
// Mirrors domain.NodeApprovers.Allows: roles resolve against the run's project
// and its responsible user.
function approversAllow(approvers,run,uid){
  if(!(uid>0))return false;
  if(approverUserIds(approvers).includes(uid))return true;
  const project=(state.data?.projects||[]).find(p=>p.id===runWriteProjectId(run));
  const memberRole=(project?.members||[]).filter(m=>Number(m.userId)===uid).map(m=>String(m.role||'').trim().toLowerCase()||'member')[0]||'';
  return approverRoles(approvers).some(role=>role==='owner'?Number(project?.ownerId)===uid
    :role==='responsible'?Number(run?.executionContext?.responsibleUserId)===uid
    :memberRole===role);
}
function nodeApprovers(run,nodeId){
  const node=(run?.workflowSnapshot?.nodes||[]).find(n=>n.id===nodeId);
  return run?.nodes?.[nodeId]?.approvers||(node?.type==='approval'?node.approvers:null)||null;
}
function nodeDecisionBlock(run,nodeId){
  const block=runDecisionBlock(run);
  if(block||!state.authRequired||state.currentUser?.isPlatformAdmin)return block;
  const approvers=nodeApprovers(run,nodeId);
  return approversDesignated(approvers)&&!approversAllow(approvers,run,Number(state.currentUser?.id))?'approver':'';
}
function nodeApproversHTML(run,nodeId){
  const approvers=nodeApprovers(run,nodeId);
  if(!approversDesignated(approvers))return '';
  return `<div class="callout-section approval-assignees"><strong class="callout-label" data-i18n-data>${lfT('指定确认人','Designated approvers')}</strong><p class="callout-text" data-i18n-data>${escapeHTML(approversText(approvers,run))}</p></div>`;
}
function runReadOnlyHTML(run,nodeId){
  const block=nodeId?nodeDecisionBlock(run,nodeId):runDecisionBlock(run);
  const shown=nodeApprovers(run,nodeId);
  const names=block==='approver'&&approversDesignated(shown)?approversText(shown,run):'';
  const text={
    guest:lfT('登录后才能审批或取消这次运行。','Sign in to approve or cancel this run.'),
    outsider:lfT('你不是该项目的成员，不能审批或取消这次运行。','You are not a member of this project, so you cannot approve or cancel this run.'),
    viewer:lfT('你是该项目的只读成员，不能审批或取消这次运行。','You are a read-only member of this project, so you cannot approve or cancel this run.'),
    approver:lfT(`这一步只能由指定确认人处理：${names}。`,`Only the designated approvers can decide this step: ${names}.`),
  }[block]||'';
  return `<div class="human-decision"><div class="human-gate-brief"><div class="callout-section"><strong class="callout-label">只读</strong><p class="callout-text" data-i18n-data>${text}</p></div></div></div>`;
}
// Waiting starts when the gate asked a human, not when the run started.
function waitingSince(run,nodeId){
  const event=(run?.events||[]).findLast(e=>['gate.waiting','approval.waiting','agent.turns.exhausted','agent.loop.exhausted','node.paused'].includes(e.type)&&(!nodeId||e.nodeId===nodeId)&&Date.parse(e.timestamp)>0);
  if(event)return event.timestamp;
  const node=run?.nodes?.[nodeId];
  return [node?.finishedAt,run?.updatedAt,node?.startedAt,run?.createdAt].find(at=>Date.parse(at)>0)||'';
}
function waitingForText(run,nodeId){
  const since=Date.parse(waitingSince(run,nodeId));
  if(!(since>0))return lfT('未记录等待开始时间','Waiting start time unavailable');
  const seconds=Math.max(0,Math.floor((Date.now()-since)/1000));
  if(seconds<60)return lfT('刚刚进入等待','Just started waiting');
  const plural=(n,one,many)=>`${n} ${n===1?one:many}`;
  if(seconds<3600){const n=Math.floor(seconds/60);return lfT(`已等待 ${n} 分钟`,`Waiting ${n} min`)}
  if(seconds<86400){const n=Math.floor(seconds/3600);return lfT(`已等待 ${n} 小时`,`Waiting ${plural(n,'hour','hours')}`)}
  const n=Math.floor(seconds/86400);
  return lfT(`已等待 ${n} 天`,`Waiting ${plural(n,'day','days')}`);
}
// 卡在 / 暂停于 后面是 LOOP 里用户起的步骤名：整句按语言生成，标 data-i18n-data 防止步骤名被片段翻译。
function approvalStepMetaHTML(paused,stepName){
  const name=escapeHTML(stepName||lfT('确认','Approval'));
  return `<span data-i18n-data>${paused?lfT(`暂停于「${name}」`,`Paused at “${name}”`):lfT(`卡在「${name}」`,`Stuck at “${name}”`)}</span>`;
}
const APPROVAL_REMINDER_DELAY_MS=60*60*1000;
function approvalOverdue(run,nodeId=waitingNodeId(run)){
  const start=Date.parse(waitingSince(run,nodeId));
  return Boolean(nodeId)&&!run.pauseRequested&&start>0&&Date.now()-start>=APPROVAL_REMINDER_DELAY_MS;
}

function approvalReminderPreferenceKey(){
  const user=state.currentUser;
  return user?.id&&!user.isGuest?`agentflow.approvalReminders.v1.${user.id}`:'';
}
function approvalRemindersEnabled(key=approvalReminderPreferenceKey()){
  try{return Boolean(key&&localStorage.getItem(key)==='on'&&window.Notification?.permission==='granted')}
  catch{return false}
}
let approvalReminderInFlight=false;
async function checkApprovalReminders(){
  const key=approvalReminderPreferenceKey();
  if(!approvalRemindersEnabled(key)||approvalReminderInFlight)return;
  approvalReminderInFlight=true;
  try{
    const runs=await api('/api/runs?responsible=me',{silent:true});
    if(key!==approvalReminderPreferenceKey()||!approvalRemindersEnabled(key))return;
    const seen=new Map(JSON.parse(localStorage.getItem(key+'.seen')||'[]'));
    const waiting=new Map();
    let newlyPending=0,overdue=0;
    for(const run of runs||[]){
      const nodeId=waitingNodeId(run);
      if(run.status!=='waiting'||run.kind==='workspace'||run.workflowSnapshot?.collaborationMode==='group'||
        run.workflowId==='scheduled-baseline-align'||Number(run.executionContext?.responsibleUserId)!==Number(state.currentUser.id)||
        !nodeId||run.pauseRequested||nodeDecisionBlock(run,nodeId))continue;
      const node=run.nodes[nodeId];
      const marker=JSON.stringify([run.id,nodeId,node.attempt,node.reworkCount]);
      const late=approvalOverdue(run,nodeId);
      if(late&&seen.get(marker)!=='overdue')overdue++;
      if(!late&&!seen.has(marker))newlyPending++;
      waiting.set(marker,late||seen.get(marker)==='overdue'?'overdue':'pending');
    }
    if(newlyPending||overdue){
      const lines=[
        newlyPending?lfT(`${newlyPending} 条运行需要你确认。`,`${newlyPending} runs need your decision.`):'',
        overdue?lfT(`${overdue} 条运行已等待至少 1 小时。`,`${overdue} runs have been waiting for at least an hour.`):'',
      ];
      const notification=new window.Notification(lfT('LOOP 等待确认','LOOP awaiting approval'),{body:lines.filter(Boolean).join(' '),tag:key});
      notification.onclick=()=>{
        window.focus();
        switchView('approvals');
        notification.close();
      };
    }
    localStorage.setItem(key+'.seen',JSON.stringify([...waiting]));
  }catch{}finally{approvalReminderInFlight=false}
}
function paintApprovalReminderButton(){
  const button=$('#approvalReminderToggle');
  if(!button)return;
  let channel=$('#approvalChannelSetup');
  if(!channel){
    channel=document.createElement('button');
    channel.id='approvalChannelSetup';
    channel.type='button';
    channel.className='button ghost';
    channel.setAttribute('data-i18n-data','');
    channel.setAttribute('data-i18n-data-attrs','title');
    channel.onclick=()=>switchView('bots');
    button.after(channel);
  }
  channel.hidden=!approvalReminderPreferenceKey();
  channel.textContent=lfT('配置通道提醒','Set up channel reminders');
  channel.title=lfT('为 LOOP 选择已绑定会话的 Bot。节点待确认满 1 小时，关闭页面也会收到再次提醒。','Select a Bot with a linked chat for the LOOP. If the step is still waiting after one hour, the chat gets another reminder even with this page closed.');
  button.hidden=typeof window.Notification?.requestPermission!=='function'||!approvalReminderPreferenceKey();
  if(button.hidden)return;
  const enabled=approvalRemindersEnabled();
  button.textContent=enabled?lfT('关闭浏览器提醒','Turn off browser reminders'):lfT('开启浏览器提醒','Enable browser reminders');
  button.title=lfT('页面开启时，提醒分派给我的待确认运行，并在等待 1 小时后再次提醒。','While this page is open, get notified of assigned approvals and reminded after one hour.');
  button.setAttribute('aria-pressed',String(enabled));
}
function bindApprovalReminders(){
  const button=$('#approvalReminderToggle');
  if(!button||typeof window.Notification?.requestPermission!=='function'||button.dataset.bound)return;
  button.dataset.bound='true';
  button.onclick=async()=>{
    const key=approvalReminderPreferenceKey();
    if(!key)return;
    try{
      if(approvalRemindersEnabled(key)){
        localStorage.removeItem(key);
        paintApprovalReminderButton();
        return;
      }
      if(await window.Notification.requestPermission()!=='granted'){
        toast(lfT('请在浏览器的网站权限中允许通知。','Allow notifications in your browser’s site permissions.'));
        return;
      }
      if(key!==approvalReminderPreferenceKey())return;
      localStorage.setItem(key,'on');
      paintApprovalReminderButton();
      void checkApprovalReminders();
    }catch{
      toast(lfT('浏览器无法保存提醒设置。','Could not save the browser reminder preference.'),'err');
    }
  };
  window.addEventListener('focus',()=>void checkApprovalReminders());
  setInterval(()=>void checkApprovalReminders(),60000);
}
function humanDecisionPanelHTML(runId,nodeId,nr,node,nodes,run=cachedRun(runId)){
  if(run?.status==='queued')return '';
  if(run&&!pausedPanelApplies(run)&&runRecoveryKind(nr))return failedNodeRecoveryCalloutHTML(runId,node||{id:nodeId},nr,{run});
  const field=isScriptWorkflowNode(node)?'':humanContextFieldHTML(nr?.gateResult?.actionRequired||nr?.gateResult?.findings?.length||node?.taskPrompt);
  const buttons=waitingActionButtons(runId,nodeId,nr,node,nodes,run);
  const actions=!nodeDecisionBlock(run,nodeId)?(buttons?`${field}<div class="ap-buttons">${buttons}</div>${approvalActionScopeHTML(nr,node)}`:''):runReadOnlyHTML(run,nodeId);
  return `<div class="human-decision" data-human-context-root>${approvalQuestionHTML(nr,run,node,nodeId)}${approvalReviewLinksHTML(run,node)}${actions}${humanGateSectionsHTML(nr)}</div>`;
}
function failedNodeId(run){
  const nodes=run?.workflowSnapshot?.nodes||[];
  for(const n of nodes){if(run?.nodes?.[n.id]?.status==='failed')return n.id}
  for(const [id,nr] of Object.entries(run?.nodes||{})){if(nr?.status==='failed')return id}
  return '';
}
function isScriptWorkflowNode(node){return node?.type==='script'||node?.type==='command'}
function cachedRun(runId){
  const id=String(runId||'');
  const candidates=[state.activeRun,state.issueDetailData?.run,(state.data.runs||[]).find(r=>r.id===id)].filter(r=>r?.id===id);
  return candidates.find(r=>r?.workflowSnapshot?.nodes?.length)||candidates[0]||null;
}
function failedNodeDef(run){
  const id=failedNodeId(run);
  if(!id)return null;
  return (run?.workflowSnapshot?.nodes||[]).find(n=>n.id===id)||(state.data.workflows||[]).find(w=>w.id===run?.workflowId)?.nodes?.find(n=>n.id===id)||null;
}
function runRetryNeedsContext(run){
  if(!run||run.status==='cancelled')return false;
  const node=failedNodeDef(run);
  if(node)return !isScriptWorkflowNode(node);
  const nodes=(run?.workflowSnapshot?.nodes||[]).length?(run.workflowSnapshot.nodes):((state.data.workflows||[]).find(w=>w.id===run?.workflowId)?.nodes||[]);
  if(nodes.length&&nodes.every(isScriptWorkflowNode))return false;
  return true;
}
function nodeHasRoutingEdges(run,node){
  const edges=run?.workflowSnapshot?.edges||[];
  return edges.some(edge=>edge.source===node?.id&&edge.condition);
}
function nodeNeedsRoutingDecision(run,node){
  return nodeHasRoutingEdges(run,node)&&!run?.nodes?.[node?.id]?.routeDecision;
}
function canRecoverScript(run,node){
  const result=run?.nodes?.[node?.id];
  const failed=run?.status==='failed'&&result?.status==='failed';
  const paused=run?.status==='waiting'&&run.pauseRequested&&result?.status==='waiting_approval';
  return (failed||paused)&&!run.cancelRequested&&isScriptWorkflowNode(node)&&!nodeNeedsRoutingDecision(run,node)&&canDecideRun(run);
}
function advancedScriptRecoveryHTML(run,node){
  if(!canRecoverScript(run,node))return '';
  const label=run.pauseRequested?lfT('跳过已暂停的脚本','Skip paused script'):lfT('跳过失败脚本','Skip failed script');
  return `<details class="run-advanced-recovery"><summary data-i18n-data>${lfT('高级恢复','Advanced recovery')}</summary><p data-i18n-data>${lfT('仅在你已独立核对脚本要求的结果时使用。此操作会记录一次人工跳过，并立即继续下游步骤。','Use this only after independently verifying the script’s required results. The override is recorded and downstream steps continue immediately.')}</p><button type="button" class="button danger-outline small" data-pass-node="${escapeHTML(run.id)}" data-node="${escapeHTML(node.id)}" data-i18n-data>${label}</button></details>`;
}
function pausedGateExpectation(run,node){
  if(!run?.pauseRequested||!node)return undefined;
  return {status:node.status,attempt:node.attempt||0,reworkCount:node.reworkCount||0};
}
function approvalDecision(run,nodeId){
  const node=run?.nodes?.[nodeId];
  return {run,node,expected:pausedGateExpectation(run,node)};
}
function runAcceptsApproval(run,node){
  if(!run)return true;
  if(run.cancelRequested||!['running','waiting'].includes(run.status))return false;
  if(!run.pauseRequested)return true;
  return run.status==='waiting'&&run.kind!=='workspace'&&run.workflowSnapshot?.collaborationMode!=='group'&&
    node?.status==='waiting_approval'&&!runRecoveryKind(node)&&!turnsExhausted(node)&&
    !Object.values(run.nodes||{}).some(n=>['running','pending_input'].includes(n?.status))&&!pausedPanelApplies(run);
}
function runRecoveryKind(result){
  if(!['waiting_approval','failed'].includes(result?.status))return '';
  if(result.recoveryState)return ['missing_node_result','repository_snapshot_mismatch'].includes(result.recoveryState)?result.recoveryState:'';
  if(result.failureKind)return result.failureKind;
  const detail=String(result.error||'');
  if(/origin differs from the frozen clone url/i.test(detail))return 'repository_snapshot_mismatch';
  if(!result.gateResult&&/(未收到 |未调用 |clear |^)submit_gate_result|without a terminal result/i.test(detail))return 'missing_node_result';
  return '';
}
function runRecoveryGuidance(result){
  switch(runRecoveryKind(result)){
    case 'missing_node_result':
      return {
        reason:lfT('执行器退出前没有提交可验证的节点结果，流程停在这里。','The executor exited before submitting a result that this step could verify.'),
        next:lfT('先核对本次产物和 Worker 日志，再重试当前节点。反复发生时请检查角色与门禁配置。','Check this attempt’s deliverables and Worker logs, then retry the step. If it happens again, check the role and gate configuration.')
      };
    case 'repository_snapshot_mismatch':
      return {
        reason:lfT('工作区连接的仓库地址与本次运行发起时保存的地址不同。','The repository in the workspace points to a different remote than the address saved when this run started.'),
        next:lfT('如果项目已更换仓库或地址，请按当前绑定新发起一次运行。原运行重试或更新 LOOP 定义仍沿用发起时保存的仓库。若绑定没变，请修复工作区后再重试原运行。','If the project changed repositories or remotes, start a new run with the current binding. Retrying or updating the LOOP definition keeps the repository saved with this run. If the binding is still correct, repair the workspace before retrying this run.'),
        newRun:true
      };
    default:
      return null;
  }
}
function failureDiagnosticsHTML(reason){
  return reason?`<details class="run-failure-diagnostics"><summary data-i18n-data>${lfT('技术诊断','Technical diagnostics')}</summary><pre class="callout-error-pre" data-i18n-data>${escapeHTML(reason)}</pre></details>`:'';
}
function restartWithCurrentConfigButtonHTML(run){
  const issueId=run.executionContext?.issueId||issueIdForRun(run.id);
  const inIssue=issueId&&state.drawerOpen&&state.issueDetailData?.issue?.id===issueId;
  const text=issueId?(inIssue?lfT('按当前配置重新派发','Dispatch again with current settings'):lfT('打开需求并重新派发','Open requirement and dispatch again')):lfT('按当前配置发起新运行','Start a new run with current settings');
  return `<button type="button" class="button primary small" data-run-recovery-new="${escapeHTML(run.id)}" data-i18n-data>${text}</button>`;
}
function restartWithCurrentConfig(runId){
  const run=cachedRun(runId);
  if(!run)return toast(lfT('请刷新运行详情后重试','Refresh the run details and try again'),'err');
  const issueId=run.executionContext?.issueId||issueIdForRun(run.id);
  if(issueId){
    if(state.drawerOpen&&state.issueDetailData?.issue?.id===issueId)return triggerIssue(issueId);
    return openIssueDetail(issueId,'sop');
  }
  const projectId=run.executionContext?.projectId||state.projectFilter||'';
  if(!runnableWorkflowOptions().some(workflow=>workflow.id===run.workflowId))return toast(lfT('当前项目无法运行原 LOOP。请先在流程列表选择可用流程。','The original LOOP is unavailable in this project. Choose an available workflow first.'),'err');
  return openRunModal(run.workflowId,{projectId});
}
function failedResumePanelHTML(run){
  const runId=run?.id||run;
  const node=run&&typeof run==='object'?failedNodeDef(run):null;
  const result=run?.nodes?.[node?.id];
  if(runRecoveryKind(result))return failedNodeRecoveryCalloutHTML(runId,node,result,{run});
  // Keep the label one whole string: English mode translates whole text nodes,
  // and concatenating 补充信息并重试 + 失败节点 leaves "retryFailed step".
  const retry=isScriptWorkflowNode(node)?'重试失败节点':'补充信息并重试失败节点';
  const field=isScriptWorkflowNode(node)?'':humanContextFieldHTML();
  return `<div class="human-decision" data-human-context-root>${field}<div class="ap-buttons"><button type="button" class="button primary small" data-resume-run="${escapeHTML(runId)}">${retry}</button></div></div>`;
}
function failedNodeRecoveryCalloutHTML(runId,node,nr,{run=cachedRun(runId),advanced=false}={}){
  const nodeTitle=escapeHTML(workflowStepDisplayName(run?.workflowSnapshot,node)||lfT('当前节点','Current step'));
  const gate=nr?.gateResult;
  const recovery=runRecoveryGuidance(nr);
  const sections=[];
  if(recovery){
    sections.push(`<div class="callout-section"><strong class="callout-label" data-i18n-data>${lfT('失败原因','Failure cause')}</strong><p class="callout-text" data-i18n-data>${recovery.reason}</p></div><p class="callout-hint" data-i18n-data>${recovery.next}</p>`);
  }else if(gate){
    const agentOwnsFailure=gate.decision==='fail'||gate.decision==='rework';
    const reason=agentOwnsFailure?(gate.reason||nr?.error||'未提供'):(nr?.error||'未提供');
    sections.push(`<div class="callout-section"><strong class="callout-label">失败原因</strong><p class="callout-text">${escapeHTML(reason)}</p>${credentialActionHTML(reason)}</div>`);
    if(!agentOwnsFailure){
      const terminalNote=gate.decision==='pass'?'pass：Agent 认为任务已完成，但节点客观校验未通过':('Agent 提交了 '+escapeHTML(gate.decision||'未知终态')+'，节点随后失败');
      sections.push(`<div class="callout-section"><strong class="callout-label">Agent 终态</strong><p class="callout-text">${terminalNote}</p></div>`);
    }
    if(gate.summary){
      sections.push(`<div class="callout-section"><strong class="callout-label">摘要</strong><p class="callout-text">${escapeHTML(gate.summary)}</p></div>`);
    }
    if(gate.findings&&gate.findings.length){
      const items=gate.findings.map(f=>`<li><b>${escapeHTML(f.title||'失败项')}</b>${f.evidence?`<p>${escapeHTML(f.evidence)}</p>`:''}</li>`).join('');
      sections.push(`<div class="callout-section"><strong class="callout-label">失败证据</strong><ul class="callout-findings">${items}</ul></div>`);
    }
  }else if(nr?.error){
    sections.push(`<div class="callout-section"><strong class="callout-label">失败原因</strong><p class="callout-text" data-i18n-data>${escapeHTML(String(nr.error).split(/\r?\n/)[0])}</p>${credentialActionHTML(nr.error)}</div>`);
  }
  const isScript=isScriptWorkflowNode(node),waiting=nr?.status==='waiting_approval';
  if(!recovery){
    const hint=nodeNeedsRoutingDecision(run,node)?lfT('该步骤负责选择下游分支，重试后才能生成有效路由。','This step selects a downstream branch. Retry it to generate a valid route.')
      :lfT('重试从当前节点开始，已完成的上游步骤会保留。','Retry starts with this step and keeps completed upstream steps.');
    sections.push(`<p class="callout-hint" data-i18n-data>${hint}</p>`);
  }
  const field=isScript?'':humanContextFieldHTML();
  const retryAction=`data-retry-node="${escapeHTML(runId)}" data-node="${escapeHTML(node?.id||'')}"`;
  const retryLabel=recovery?.newRun?lfT('修复后重试原运行','Retry this run after repair'):lfT('重试当前节点','Retry this step');
  const retry=`<button type="button" class="button ${recovery?.newRun?'ghost':'primary'} small" ${retryAction} data-i18n-data>${retryLabel}</button>`;
  const issue=(state.data.issues||[]).find(item=>item.id===(run?.executionContext?.issueId||issueIdForRun(runId)));
  const allowed=canDecideRun(run)&&!run?.cancelRequested&&!issueExecutionBlocked(issue);
  const actions=allowed?`${field}<div class="ap-buttons">${recovery?.newRun&&run?restartWithCurrentConfigButtonHTML(run):''}${retry}</div>${advanced?advancedScriptRecoveryHTML(run,node):''}`:'';
  return `<div class="approval-callout failed" data-human-context-root><div class="callout-head"><div class="callout-title-row"><span class="callout-badge failed">${lfT('执行异常','Execution problem')}</span><b class="callout-title" data-i18n-data>${waiting?lfT('需要恢复执行','Execution recovery needed'):lfT('节点已失败','Step failed')}</b><span class="callout-node-name">${lfT('步骤：','Step: ')}<b data-i18n-data>${nodeTitle}</b></span></div></div><div class="callout-content">${sections.join('')}</div>${actions}${failureDiagnosticsHTML(nr?.error)}</div>`;
}
async function passFailedNode(runId,nodeId,fromEl){
  if(!runId||!nodeId||fromEl?.disabled)return;
  if(queuedRunActionBlocked(runId))return;
  const issue=(state.data.issues||[]).find(i=>i.id===issueIdForRun(runId))||state.issueDetailData?.issue;
  const blocked=issueExecutionBlocked(issue);if(blocked)return toast(blocked,'err');
  // /api/runs (list) responses are summaries with an empty workflowSnapshot
  // (see publicRun(run, summary=true) server-side), and failed runs never
  // start the live SSE stream that would otherwise backfill state.data.runs
  // with the full snapshot. So prefer whichever cached copy of this run
  // actually carries workflowSnapshot.nodes instead of trusting list order.
  const run=cachedRun(runId);
  const node=run?.workflowSnapshot?.nodes?.find(n=>n.id===nodeId);
  if(!canRecoverScript(run,node))return toast(lfT('此节点当前无法跳过，请刷新后检查恢复选项。','This step cannot be skipped in its current state. Refresh to check recovery options.'),'err');
  const result=run.nodes[nodeId];
  const expected={status:result.status,attempt:result.attempt||0,reworkCount:result.reworkCount||0};
  const name=node.name||nodeId;
  if(fromEl)fromEl.disabled=true;
  try{
    if(!await afConfirm({title:lfT('确认跳过脚本','Confirm script override'),
      message:lfT(`请先确认「${name}」要求的结果已独立核对。继续会把脚本记为人工跳过，并立即执行下游步骤。`,`Verify the required results for “${name}” before proceeding. This records an override and immediately continues downstream.`),
      messageData:true,confirmText:lfT('跳过脚本并继续','Skip script and continue'),isDanger:true}))return;
    await api(`/api/runs/${encodeURIComponent(runId)}/pass`,{method:'POST',body:JSON.stringify(withHumanContext({nodeId,expected,context:readHumanContext(fromEl)}))});
    toast(lfT('已记录人工跳过，流程继续','Override recorded. The run continues.'),'ok');
    startLiveRun(runId);
    Promise.all([refreshIssues(),refreshRuns(true)]).catch(()=>{});
    renderApprovals(true);
    if(state.drawerOpen&&state.issueDetailData?.issue)openIssueDetail(state.issueDetailData.issue.id,'sop');
  }catch(e){toast(e.message,'err')}
  finally{if(fromEl)fromEl.disabled=false}
}
function restoredSOPResumeNode(run){
  if(!run?.pauseRequested||run.workflowSnapshot?.collaborationMode==='group')return null;
  const event=[...(run.events||[])].reverse().find(e=>e.type==='group.sop_restored');
  const nr=run.nodes?.[event?.nodeId];
  if(nr?.status!=='pending'||nr.activity!=='切回 SOP，等待继续')return null;
  return run.workflowSnapshot?.nodes?.find(n=>n.id===event.nodeId)||null;
}
function pausedWorkflowNodes(run){
  const current=run?.workflowSnapshot?.nodes?.length?run.workflowSnapshot:((state.data.workflows||[]).find(w=>w.id===run?.workflowId)||state.workflow||run?.workflowSnapshot||{});
  const nodes=current.nodes||[];
  let paused=nodes.filter(node=>{const nr=run?.nodes?.[node.id];return nr?.status==='waiting_approval'&&String(nr.activity||'').includes('用户暂停')});
  const restored=restoredSOPResumeNode(run);
  if(!paused.length&&restored)paused=[restored];
  return paused;
}
function isRunPausedForAgent(run){
  return pausedWorkflowNodes(run).some(node=>!isScriptWorkflowNode(node));
}
// A pause is actionable as a pause only when resume can continue it: a node
// the user paused mid-execution, a restored group checkpoint, or a settled
// graph with nothing waiting at a gate. A run paused while an ordinary human
// gate waits is decided by approving or rejecting that gate — the server
// clears the pause flag with the decision, and resume deliberately refuses
// to approve a gate ("paused node not found"), so the paused panel's
// 直接继续 button must not render for that state.
function pausedPanelApplies(run){
  if(!run?.pauseRequested)return false;
  if(pausedWorkflowNodes(run).length)return true;
  const waiting=waitingNodeId(run);
  if(!waiting)return true;
  // A retry-decision gate (turns exhausted) cannot be decided while the run
  // is paused — runAcceptsApproval keeps returning false for it — so without
  // the paused panel there would be no way forward except cancelling. The
  // panel's 直接继续 resumes the run parked back at the gate, and the retry
  // / no-retry buttons return once the pause flag clears.
  return turnsExhausted(run.nodes?.[waiting]);
}
function refreshRunSOPButtonHTML(run){
  if(!run||!['waiting','failed','cancelled','succeeded'].includes(run.status)||
    Object.values(run.nodes||{}).some(n=>['running','pending_input'].includes(n?.status)))return '';
  const latest=(state.data.workflows||[]).find(w=>w.id===run.workflowId);
  if(!latest)return '';
  const snapshot=run.workflowSnapshot?.id?run.workflowSnapshot:cachedRun(run.id)?.workflowSnapshot;
  const current=snapshot?.id?snapshot:null;
  if(!current)return '';
  const same=
    (Number(latest.version||0)===Number(current.version||0)&&Number(latest.revision||0)===Number(current.revision||0));
  if(same)return '';
  const version=`v${latest.version||1} #${latest.revision||0}`;
  return `<button class="button ghost small" data-refresh-run-sop="${escapeHTML(run.id)}">更新为最新 LOOP（${escapeHTML(version)}）</button>`;
}
function pausedRunPanelHTML(run,{advanced=false}={}){
  const paused=pausedWorkflowNodes(run);
  const agentPaused=paused.some(node=>!isScriptWorkflowNode(node));
  const scriptPaused=paused.some(node=>isScriptWorkflowNode(node));
  const pausedScriptNode=paused.find(node=>isScriptWorkflowNode(node));
  const restored=restoredSOPResumeNode(run);
  const idlePause=!paused.length&&!restored;
  const detail=restored
    ? lfT(`将从「${escapeHTML(restored.name||restored.id)}」重新启动 LOOP，保留已完成的上游结果。已有文件和平台变更不会回退，后续节点将重新检查当前工作区。`,
        `The LOOP restarts from “${escapeHTML(restored.name||restored.id)}” and keeps the finished upstream results. Existing files and platform changes are not rolled back; later steps re-check the current workspace.`)
    : idlePause
    ? lfT('当前没有被打断的步骤。继续后会接着执行尚未完成的节点；如果流程已经走完，运行会正常结束。',
        'No step was interrupted. Resuming continues with the steps that have not finished; if the LOOP already ran to the end, the run just completes.')
    : agentPaused
    ? lfT(`Agent 将优先接续原有 CLI 对话；若暂停前尚未建立会话，则在原工作区重新启动${scriptPaused?'；脚本会保留工作区并从头重新执行':''}。补充信息只会提供给 Agent。`,
        `The agent resumes its existing CLI conversation when possible; if there was none before the pause, it starts again in the same workspace${scriptPaused?', while scripts keep the workspace and rerun from the start':''}. Extra context is only given to the agent.`)
    : lfT('继续时会在当前工作区从头执行已暂停的脚本。','Resuming runs the paused script from the beginning in the current workspace.');
  const recovery=advanced&&pausedScriptNode&&!restored?advancedScriptRecoveryHTML(run,pausedScriptNode):'';
  const resumeLabel='直接继续';
  return `<div class="approval-callout paused-run-callout" data-human-context-root><div class="callout-head"><div class="callout-title-row"><span class="callout-badge human">运行已暂停</span><b class="callout-title">流程已暂停执行</b></div></div><div class="callout-content"><p class="callout-text" data-i18n-data>${detail}</p></div>${agentPaused?humanContextFieldHTML():''}<div class="ap-buttons"><button class="button primary" data-resume-paused="${escapeHTML(run.id)}">${resumeLabel}</button>${refreshRunSOPButtonHTML(run)}</div>${recovery}</div>`;
}
function approvalCalloutHTML(node,nr,nodes,run=state.activeRun){
  nodes=nodes||state.activeRun?.workflowSnapshot?.nodes||[];
  if(run&&!pausedPanelApplies(run)&&runRecoveryKind(nr))return failedNodeRecoveryCalloutHTML(run.id,node,nr,{run});
  const field=isScriptWorkflowNode(node)?'':humanContextFieldHTML(nr?.gateResult?.actionRequired||nr?.gateResult?.findings?.length||node?.taskPrompt);
  const nodeTitle=escapeHTML(node?.name||node?.id||'当前节点');
  const gate=nr?.gateResult;
  const buttons=waitingActionButtons(run?.id||'',node?.id||'',nr,node,nodes,run,false);
  const title=turnsExhausted(nr)?'对话轮次已用尽':(gate?.decision==='human'?'等待人工确认':'需要人工判断');
  const actions=!nodeDecisionBlock(run,node?.id)?(buttons?`${field}<div class="ap-buttons">${buttons}</div>${approvalActionScopeHTML(nr,node)}`:''):runReadOnlyHTML(run,node?.id);
  const approvalKey=JSON.stringify([node?.id,nr?.attempt||0,nr?.reworkCount||0,gate?.decision||'']);
  return `<div class="approval-callout human" data-human-context-root data-run-approval="${escapeHTML(approvalKey)}"><div class="callout-head"><div class="callout-title-row"><span class="callout-badge human">待确认</span><b class="callout-title">${title}</b><span class="callout-node-name">${lfT('步骤：','Step: ')}<b data-i18n-data>${nodeTitle}</b></span></div></div>${approvalQuestionHTML(nr,run,node,node?.id)}${approvalReviewLinksHTML(run,node)}${actions}${humanGateSectionsHTML(nr)}</div>`;
}
async function retryWaitingNode(runId,nodeId,fromEl){
  if(queuedRunActionBlocked(runId))return;
  const issue=(state.data.issues||[]).find(i=>i.id===issueIdForRun(runId))||state.issueDetailData?.issue;
  const blocked=issueExecutionBlocked(issue);if(blocked)return toast(blocked,'err');
  const nr=cachedRun(runId)?.nodes?.[nodeId];
  const reason=turnsExhausted(nr)?'对话轮次用尽后人工确认重试':(nr?.status==='failed'||runRecoveryKind(nr)?'恢复执行，重试当前节点':'人工确认重试本节点');
  const context=readHumanContext(fromEl);
  try{await requestRunActivation(runId,'retry',withHumanContext({nodeId,reason,context}));const run=await syncRunControlState(runId);toast(runControlToast(run,'已确认重试本节点'),'ok');renderApprovals(true);if(state.drawerOpen&&state.issueDetailData?.issue)openIssueDetail(state.issueDetailData.issue.id,'sop')}catch(e){toast(e.message,'err')}
}
async function declineRetry(runId,nodeId){if(queuedRunActionBlocked(runId))return;if(!await afConfirm({title:'放弃重试确认',message:'确定不重试？本节点将失败，整条 LOOP 停止。',confirmText:'确认不重试',isDanger:true}))return;try{await api(`/api/runs/${runId}/decline-retry`,{method:'POST',body:JSON.stringify({nodeId})});toast('已选择不重试，节点失败','ok');renderApprovals(true);if(state.drawerOpen&&state.issueDetailData?.issue)openIssueDetail(state.issueDetailData.issue.id,'sop')}catch(e){toast(e.message,'err')}}
async function pauseRun(runId){
  if(queuedRunActionBlocked(runId))return;
  if(!await afConfirm({title:lfT('暂停运行确认','Pause run'),message:lfT('确定暂停当前运行？正在执行的节点会安全中断，工作区会保留，稍后可补充信息后继续。','Pause this run? Running steps will be safely interrupted and the workspace will be preserved so you can add context and resume later.'),confirmText:lfT('确认暂停','Pause')}))return;
  try{
    await api(`/api/runs/${encodeURIComponent(runId)}/pause`,{method:'POST'});
    patchCachedRun(runId,{pauseRequested:true});
    toast('已暂停','ok');
    startLiveRun(runId);
    paintRunControl(runId);
    Promise.all([refreshIssues(),refreshRuns(true)]).catch(()=>{});
  }catch(e){toast(e.message,'err')}
}
async function resumePausedRun(runId,fromEl){
  if(queuedRunActionBlocked(runId))return;
  const context=readHumanContext(fromEl);
  try{
    await requestRunActivation(runId,'resume',{context});
    const run=await syncRunControlState(runId);
    toast(runControlToast(run,'已继续运行'),'ok');
    Promise.all([refreshIssues(),refreshRuns(true)]).catch(()=>{});
    if(state.drawerOpen&&state.issueDetailData?.issue)openIssueDetail(state.issueDetailData.issue.id,'sop');
  }catch(e){toast(e.message,'err')}
}
function patchCachedRun(runId,patch){
  if(!runId||!patch)return;
  if(state.activeRun?.id===runId)state.activeRun={...state.activeRun,...patch};
  if(state.issueDetailData?.run?.id===runId)state.issueDetailData.run={...state.issueDetailData.run,...patch};
  const i=(state.data.runs||[]).findIndex(r=>r.id===runId);
  if(i>=0)state.data.runs[i]={...state.data.runs[i],...patch};
}
function paintRunControl(runId){
  const run=state.activeRun?.id===runId?state.activeRun:(state.data.runs||[]).find(r=>r.id===runId);
  if(run&&state.selectedRun===runId)renderRunDetail(run);
  renderRuns();
  if(state.drawerOpen&&state.issueDetailData?.run?.id===runId)renderIssueDetailTab();
}
function bindPausedResumeActions(root){
  root.querySelectorAll('[data-resume-paused]').forEach(button=>{
    const field=button.closest('[data-human-context-root]')?.querySelector('[data-human-context]');
    const update=()=>{button.textContent=String(field?.value||'').trim()?'补充信息并继续':'直接继续'};
    field?.addEventListener('input',update);update();
    button.onclick=()=>resumePausedRun(button.dataset.resumePaused,button);
  });
}
async function refreshRunSOP(runId){
  let current;
  try{current=await api(`/api/runs/${encodeURIComponent(runId)}`,{silent:true})}catch(e){return toast(e.message,'err')}
  const latest=(state.data.workflows||[]).find(w=>w.id===current?.workflowId);
  if(!latest)return toast('未找到最新 LOOP','err');
  if(Number(latest.version||0)===Number(current.workflowSnapshot?.version||0)&&Number(latest.revision||0)===Number(current.workflowSnapshot?.revision||0))return toast('当前运行已使用最新 LOOP');
  if(!await afConfirm({title:'更新 LOOP 确认',message:'确定把当前运行更新为最新 LOOP？已完成的同名节点和产物会保留，新节点会加入待执行；当前运行环境保持不变。',confirmText:'确认更新'}))return;
  try{
    await api(`/api/runs/${encodeURIComponent(runId)}/refresh-sop`,{method:'POST'});
    const [run]=await Promise.all([api(`/api/runs/${encodeURIComponent(runId)}`),refreshIssues(),refreshRuns(true)]);
    if(run?.id){
      const index=(state.data.runs||[]).findIndex(r=>r.id===run.id);
      if(index>=0)state.data.runs[index]=run;
      if(state.selectedRun===runId){state.activeRun=run;renderRunDetail(run)}
    }
    if($('#approvalsView')?.classList.contains('active'))await renderApprovals(true);
    if(state.drawerOpen&&state.issueDetailData?.issue)openIssueDetail(state.issueDetailData.issue.id,'sop');
    toast('已更新为最新 LOOP','ok');
  }catch(e){toast(e.message,'err')}
}
function bindWaitingActions(root, renderedRuns=[]){
  if(!root)return;
  bindReviewArtifactActions(root);
  root.querySelectorAll('[data-approve],[data-reject]').forEach(button=>{
    const runId=button.dataset.approve||button.dataset.reject, nodeId=button.dataset.node;
    const run=renderedRuns.find(item=>item.id===runId)||cachedRun(runId);
    const snapshot=approvalDecision(run,nodeId);
    const decide=button.dataset.approve?approveRun:rejectRun;
    button.onclick=()=>decide(runId,nodeId,button,snapshot);
  });
  root.querySelectorAll('[data-retry-node]').forEach(b=>b.onclick=()=>retryWaitingNode(b.dataset.retryNode,b.dataset.node,b));
  root.querySelectorAll('[data-pass-node]').forEach(b=>b.onclick=()=>passFailedNode(b.dataset.passNode,b.dataset.node,b));
  root.querySelectorAll('[data-run-recovery-new]').forEach(b=>b.onclick=()=>restartWithCurrentConfig(b.dataset.runRecoveryNew));
  root.querySelectorAll('[data-decline-retry]').forEach(b=>b.onclick=()=>declineRetry(b.dataset.declineRetry,b.dataset.node));
  bindPausedResumeActions(root);
  root.querySelectorAll('[data-refresh-run-sop]').forEach(b=>b.onclick=()=>refreshRunSOP(b.dataset.refreshRunSop));
}
function approvalItems(){
  // A delayed preload cannot replace a real list or feed partial rows to
  // the action cards. Re-evaluate the badge when the project filter changes.
  const badge=state.data.approvalPreload;
  const source=badge && state.currentView!=='approvals' &&
    badge.base===state.data.runs && badge.user===state.currentUser?.id && !state.data.runs?.length
    ? badge.rows : state.data.runs;
  const waiting=scopedRuns((source||[]).filter(r=>{
    if(r.status!=='waiting')return false;
    // Workspaces and retired groups never request LOOP approval.
    if(r.kind==='workspace'||r.workflowSnapshot?.collaborationMode==='group')return false;
    // 基线对齐不再等人确认：不进「待我确认」，由引擎自动合入。
    return r.workflowId!=='scheduled-baseline-align'&&r.workflowSnapshot?.id!=='scheduled-baseline-align';
  }));
  const uid=state.currentUser&&!state.currentUser.isGuest?Number(state.currentUser.id):0;
  // 登录用户只看分派给自己的流程；responsibleUserId 为 0 的历史/无主流程对所有人可见，
  // 避免升级后旧数据被藏没（可用新增的「取消流程」清理）。
  if(!uid)return waiting;
  // 指定了确认人的人工门禁只进被指定人的「待我确认」，不再按运行责任人分派。
  return waiting.filter(r=>{
    const approvers=Object.values(r.nodes||{}).find(n=>n?.status==='waiting_approval')?.approvers;
    if(approvers?.userIds?.length||approvers?.roles?.length)return approversAllow(approvers,r,uid);
    const rid=Number(r.executionContext?.responsibleUserId||0);return rid===0||rid===uid;
  });
}
// Bootstrap deliberately excludes run history. Keep badge data separate
// from the complete run list used by the task, workflow and approval views.
async function preloadApprovalBadge(){
  const data=state.data,base=data.runs,user=state.currentUser?.id;
  if(base?.length)return;
  try{
    const rows=await api('/api/approvals/badge',{silent:true});
    if(!Array.isArray(rows)||data!==state.data||base!==data.runs||user!==state.currentUser?.id||base?.length)return;
    data.approvalPreload={base,user,rows};
    updateApprovalBadge();
  }catch{}
}
async function cancelRunFlow(runId){
  if(!await afConfirm({title:'取消流程确认',message:'确定取消该流程？取消后将不再出现在待我确认列表，对应需求可重新派发。',confirmText:'确认取消',isDanger:true}))return;
  try{await api(`/api/runs/${encodeURIComponent(runId)}/cancel`,{method:'POST'});toast('流程已取消','ok');await renderApprovals()}catch(e){toast(e.message,'err')}
}
async function approveRun(runId,nodeId,fromEl,snapshot){
  if(queuedRunActionBlocked(runId))return;
  const {run,node,expected}=snapshot||approvalDecision(cachedRun(runId),nodeId);
  if(!runAcceptsApproval(run,node)||(node&&(node.status!=='waiting_approval'||runRecoveryKind(node)||turnsExhausted(node))))return toast(lfT('当前节点需要恢复或已经处理。请刷新运行。','This step needs recovery or has already been handled. Refresh the run.'),'err');try{await api(`/api/runs/${encodeURIComponent(runId)}/approve`,{method:'POST',body:JSON.stringify(withHumanContext({nodeId,context:readHumanContext(fromEl),expected}))});toast('已批准，流程继续','ok');await renderApprovals();if(state.drawerOpen&&state.issueDetailData?.issue)openIssueDetail(state.issueDetailData.issue.id,'sop')}catch(e){toast(e.message,'err')}}
async function rejectRun(runId,nodeId,fromEl,snapshot){
  if(queuedRunActionBlocked(runId))return;
  const {expected}=snapshot||approvalDecision(cachedRun(runId),nodeId);
  const context=readHumanContext(fromEl);
  const target=String(fromEl?.dataset?.target||'').trim(),targetName=String(fromEl?.dataset?.targetName||target).trim();if(!target)return toast(lfT('当前节点没有配置上游返工目标','This step has no upstream step to send work back to'),'err');const reason=await afPrompt({title:lfT(`退回上游「${targetName}」重做`,`Send work back to “${targetName}”`),titleData:true,message:lfT(`将重置「${targetName}」及其全部下游节点。请输入返工原因：`,`This resets “${targetName}” and everything after it. Enter the reason:`),messageData:true,defaultValue:lfT('验证未通过，请上游修复后重新提交','Verification failed — fix it upstream and resubmit')});if(reason===null||reason===undefined)return;try{await api(`/api/runs/${runId}/reject`,{method:'POST',body:JSON.stringify(withHumanContext({nodeId,targetId:target,reason,context,expected}))});toast(lfT(`已退回「${targetName}」，开始重跑后续流程`,`Sent back to “${targetName}”. Rerunning downstream`),'ok',undefined,{data:true});await renderApprovals();if(state.drawerOpen&&state.issueDetailData?.issue)openIssueDetail(state.issueDetailData.issue.id,'sop')}catch(e){toast(e.message,'err')}}
function approvalStatusBadgeHTML(paused){
  const [tone,icon,label]=paused?['neutral','pause','已暂停']:['warn','pending-review','待确认'];
  return `<span class="hui-badge" data-tone="${tone}" data-stage-icon="${icon}">${huiIcon(icon)}<span class="hui-badge-label">${label}</span></span>`;
}
// ---------- 批量处理 ----------
// 审批动作仍然是「每次运行 × 节点」一次判定；批量只是在页面上把同一组
// /approve、/reject 接口串行调用一遍，逐条收集结果，不合并、不跳过校验。
function approvalKey(runId,nodeId){return `${runId}::${nodeId||''}`}
function approvalSelection(){
  if(!(state.approvalSelection instanceof Set))state.approvalSelection=new Set();
  return state.approvalSelection;
}
function approvalNodeDef(r){
  const nodeId=waitingNodeId(r);
  if(!nodeId)return null;
  return (r?.workflowSnapshot?.nodes||[]).find(n=>n.id===nodeId)||null;
}
function approvalSelectable(r){
  if(!r||r.pauseRequested||r.status!=='waiting'||!canDecideRun(r))return false;
  const nodeId=waitingNodeId(r),nr=r.nodes?.[nodeId];
  if(nodeDecisionBlock(r,nodeId))return false;
  return !!nodeId&&runAcceptsApproval(r,nr)&&nr?.status==='waiting_approval'&&!turnsExhausted(nr)&&!runRecoveryKind(nr);
}
function approvalSelectedRuns(items){
  const selection=approvalSelection();
  return (items||[]).filter(r=>approvalSelectable(r)&&selection.has(approvalKey(r.id,waitingNodeId(r))));
}
function pruneApprovalSelection(items){
  const selection=approvalSelection(),valid=new Set((items||[]).filter(approvalSelectable).map(r=>approvalKey(r.id,waitingNodeId(r))));
  for(const key of [...selection])if(!valid.has(key))selection.delete(key);
  if(valid.size<2)selection.clear();
  return selection;
}
function approvalBatchEnabled(){return (state.approvalItems||[]).filter(approvalSelectable).length>=2}
function approvalSelectBoxHTML(r){
  if(!approvalSelectable(r)||!approvalBatchEnabled())return '';
  const key=approvalKey(r.id,waitingNodeId(r)),checked=approvalSelection().has(key)?' checked':'';
  return `<label class="ap-batch-check" title="选中后可批量处理"><input type="checkbox" data-ap-select="${escapeHTML(r.id)}" data-ap-node="${escapeHTML(waitingNodeId(r))}"${checked} aria-label="选中这条待确认"></label>`;
}
function approvalBatchBarHTML(items){
  const selectable=(items||[]).filter(approvalSelectable);
  if(selectable.length<2)return '';
  const chosen=approvalSelectedRuns(items),all=chosen.length===selectable.length,disabled=chosen.length?'':' disabled';
  return `<label class="ap-batch-check ap-batch-all"><input type="checkbox" data-ap-select-all${all?' checked':''}>${lfT(`全选可审批的 ${selectable.length} 条`,`Select all ${selectable.length} approvable`)}</label><span class="ap-batch-count" data-ap-batch-count>${approvalBatchCountText(chosen.length)}</span><span class="ap-batch-tip">${lfT('逐条执行原有审批，结果会汇总','Each run is approved in turn; results are summed up')}</span><span class="ap-batch-actions"><button type="button" class="button ghost small" data-ap-batch-reject${disabled}>${lfT('批量退回上游','Send back upstream')}</button><button type="button" class="button primary small" data-ap-batch-approve${disabled}>${lfT('批量通过','Approve selected')}</button></span>`;
}
function approvalBatchCountText(n){return lfT(`已选 ${n} 条`,`${n} selected`)}
// A bulk failure line pairs the LOOP name (user data, kept as typed) with the server error. The
// summary toast is marked as user data, so in English the error is translated here on its own.
function approvalFailureLine(run,err){
  const name=run?.workflowSnapshot?.name||run?.id||'',msg=String(err?.message||err||'');
  return lfT(`${name}：${msg}`,`${name}: ${typeof window.lfTranslate==='function'?window.lfTranslate(msg):msg}`);
}
function refreshApprovalBatchUI(){
  const items=state.approvalItems||[],chosen=approvalSelectedRuns(items),selectable=items.filter(approvalSelectable);
  document.querySelectorAll('#approvalList [data-ap-select]').forEach(box=>{
    const on=approvalSelection().has(approvalKey(box.dataset.apSelect,box.dataset.apNode));
    box.checked=on;box.closest('.ap-card')?.classList.toggle('is-selected',on);
  });
  const all=document.querySelector('#approvalBatch [data-ap-select-all]');
  if(all)all.checked=selectable.length>0&&chosen.length===selectable.length;
  const count=document.querySelector('#approvalBatch [data-ap-batch-count]');
  if(count)count.textContent=approvalBatchCountText(chosen.length);
  document.querySelectorAll('#approvalBatch [data-ap-batch-approve],#approvalBatch [data-ap-batch-reject]').forEach(b=>{b.disabled=!chosen.length});
}
async function batchApproveApprovals(){
  const items=approvalSelectedRuns(state.approvalItems||[]);
  if(!items.length)return toast(lfT('请先勾选要批量通过的条目','Select the runs to approve first'),'err');
  if(!await afConfirm({title:lfT(`批量通过 ${items.length} 条`,`Approve ${items.length} ${items.length===1?'run':'runs'}`),message:lfT(`将逐条批准这 ${items.length} 条运行当前的人工确认节点，批准后各自继续下游。批量通过不会携带卡片里填写的补充上下文。`,`This approves the current human gate of ${items.length} ${items.length===1?'run':'runs'} one by one, and each continues downstream. Bulk approve does not carry any extra context typed on the cards.`),messageData:true,confirmText:lfT(`确认通过 ${items.length} 条`,`Approve ${items.length}`)}))return;
  const passed=[],failed=[];
  for(const r of items){
    const nodeId=waitingNodeId(r);
    try{await api(`/api/runs/${encodeURIComponent(r.id)}/approve`,{method:'POST',body:JSON.stringify({nodeId})});passed.push(approvalKey(r.id,nodeId))}
    catch(e){failed.push(approvalFailureLine(r,e))}
  }
  passed.forEach(key=>approvalSelection().delete(key));
  await renderApprovals(false);
  if(state.drawerOpen&&state.issueDetailData?.issue)openIssueDetail(state.issueDetailData.issue.id,'sop');
  if(!failed.length)return toast(lfT(`已批量通过 ${passed.length} 条`,`Approved ${passed.length} ${passed.length===1?'run':'runs'}`),'ok',undefined,{data:true});
  toast(lfT(`已通过 ${passed.length} 条，${failed.length} 条失败：${failed.slice(0,3).join('；')}${failed.length>3?'…':''}`,
    `Approved ${passed.length}, ${failed.length} failed: ${failed.slice(0,3).join('; ')}${failed.length>3?'…':''}`),'err',undefined,{data:true});
}
async function batchRejectApprovals(){
  const items=approvalSelectedRuns(state.approvalItems||[]);
  if(!items.length)return toast(lfT('请先勾选要批量退回的条目','Select the runs to send back first'),'err');
  const nodesOf=r=>r.workflowSnapshot?.nodes||[];
  const withTarget=items.map(r=>({run:r,target:reworkTarget(approvalNodeDef(r),nodesOf(r),r.workflowSnapshot)})).filter(x=>x.target);
  if(!withTarget.length)return toast(lfT('选中的运行都没有配置上游返工目标，只能逐条处理','None of the selected runs has an upstream step to send work back to — handle them one by one'),'err');
  const reason=await afPrompt({title:lfT(`批量退回 ${withTarget.length} 条`,`Send back ${withTarget.length} ${withTarget.length===1?'run':'runs'}`),message:lfT(`将把这些运行分别退回到各自配置的上游节点重做，并重置其下游；未配置返工目标的 ${items.length-withTarget.length} 条会跳过。请输入统一的返工原因：`,`Each run goes back to its own upstream step and has its downstream reset; ${items.length-withTarget.length} without a rework target will be skipped. Enter one reason for all of them:`),messageData:true,defaultValue:lfT('验证未通过，请上游修复后重新提交','Verification failed — fix it upstream and resubmit'),multiline:true,confirmText:lfT('批量退回','Send back')});
  if(reason===null||reason===undefined||!String(reason).trim())return;
  const rejected=[],failed=[];
  for(const {run,target} of withTarget){
    const nodeId=waitingNodeId(run);
    try{await api(`/api/runs/${encodeURIComponent(run.id)}/reject`,{method:'POST',body:JSON.stringify({nodeId,targetId:target.id,reason:String(reason).trim()})});rejected.push(approvalKey(run.id,nodeId))}
    catch(e){failed.push(approvalFailureLine(run,e))}
  }
  rejected.forEach(key=>approvalSelection().delete(key));
  await renderApprovals(false);
  if(state.drawerOpen&&state.issueDetailData?.issue)openIssueDetail(state.issueDetailData.issue.id,'sop');
  const skipped=items.length-withTarget.length;
  toast(lfT(`已退回 ${rejected.length} 条${skipped?`，跳过 ${skipped} 条（无返工目标）`:''}${failed.length?`，${failed.length} 条失败：${failed.slice(0,3).join('；')}`:''}`,
    `Sent back ${rejected.length} ${rejected.length===1?'run':'runs'}${skipped?`, skipped ${skipped} (no rework target)`:''}${failed.length?`, ${failed.length} failed: ${failed.slice(0,3).join('; ')}`:''}`),failed.length?'err':'ok',undefined,{data:true});
}
function bindApprovalBatch(){
  const host=$('#approvalBatch');if(!host)return;
  const selectAll=host.querySelector('[data-ap-select-all]');
  if(selectAll)selectAll.onchange=()=>{
    const selection=approvalSelection();
    (state.approvalItems||[]).filter(approvalSelectable).forEach(r=>{
      const key=approvalKey(r.id,waitingNodeId(r));
      if(selectAll.checked)selection.add(key);else selection.delete(key);
    });
    refreshApprovalBatchUI();
  };
  const approve=host.querySelector('[data-ap-batch-approve]');if(approve)approve.onclick=()=>batchApproveApprovals();
  const reject=host.querySelector('[data-ap-batch-reject]');if(reject)reject.onclick=()=>batchRejectApprovals();
}

// The decision / paused panels are shared with the issue drawer and run detail, so
// only the card shell changes here; #approvalsView CSS reorders their buttons.
function approvalCardHTML(r){
  // /api/runs returns the workflow snapshot without nodes, so the list summary
  // has no node name to read; fall back to the node record keyed by the
  // waiting node id, which is the step id until the run detail supplies a name.
  const nodeId=waitingNodeId(r),node=r.workflowSnapshot?.nodes?.find(n=>n.id===nodeId)||(nodeId?{id:nodeId}:undefined);
  const task=(state.data.tasks||[]).find(t=>t.runId===r.id),issue=task&&(state.data.issues||[]).find(i=>i.id===task.issueId);
  const alignRun=r.workflowId==='scheduled-baseline-align'||r.workflowSnapshot?.id==='scheduled-baseline-align';
  const repoName=r.repository?.name;
  const title=alignRun
    ?`${repoName||lfT('定时任务','Scheduled task')} · ${lfT('确认对齐基线','Confirm baseline alignment')}`
    :issue?.title||workflowDisplayName(r.workflowSnapshot||{})||r.workflowId;
  const titleAttribute=issue?.title&&!alignRun?'data-i18n-data':'data-i18n-skip';
  const key=alignRun?'定时任务基线':issue?issueKeyFor(issue,(state.data.projects||[]).find(p=>p.id===issue.projectId)):'未关联需求';
  const keyHTML=issue&&!alignRun?`<code class="ap-key">${escapeHTML(key)}</code>`:`<span class="ap-key">${escapeHTML(key)}</span>`;
  const sep='<span class="ap-sep" aria-hidden="true">·</span>';
  const sideButton=issue?`<button class="button ghost small" data-open-issue="${escapeHTML(issue.id)}">打开需求</button>`:`<button class="button ghost small" data-open-logs="${escapeHTML(r.id)}">${alignRun?'查看对齐详情':'排查日志'}</button>`;
  const more=canDecideRun(r)?`<div class="ap-more"><button type="button" class="ap-more-toggle" data-ap-more title="更多操作" aria-label="更多操作" aria-haspopup="menu" aria-expanded="false">${huiIcon('more-horizontal')}</button><div class="ap-more-menu" role="menu" hidden><button type="button" class="ap-menu-item danger" role="menuitem" data-cancel-run="${escapeHTML(r.id)}">${huiIcon('close')}<span>取消流程</span></button></div></div>`:'';
  const decision=pausedPanelApplies(r)&&canDecideRun(r)?pausedRunPanelHTML(r):humanDecisionPanelHTML(r.id,nodeId,r.nodes?.[nodeId],node,r.workflowSnapshot?.nodes||[],r);
  const overdue=approvalOverdue(r,nodeId);
  const nr=r.nodes?.[nodeId];
  const draftKey=nr?.status==='waiting_approval'&&runAcceptsApproval(r,nr)&&!runRecoveryKind(nr)&&!turnsExhausted(nr)
    ? JSON.stringify([r.id,nodeId,nr.attempt||0,nr.reworkCount||0]) : '';
  const noteKey=`${approvalKey(r.id,nodeId)}:${r.nodes?.[nodeId]?.attempt??0}:${r.pauseRequested?'paused':'waiting'}`;
  const stepName=workflowStepDisplayName(r.workflowSnapshot,node);
  return `<div class="ap-card${approvalSelectable(r)&&approvalSelection().has(approvalKey(r.id,waitingNodeId(r)))?' is-selected':''}" data-ap-note-key="${escapeHTML(noteKey)}" data-gate-draft="${escapeHTML(draftKey)}"><div class="ap-card-head">${approvalSelectBoxHTML(r)}<div class="ap-main"><div class="ap-head"><b ${titleAttribute}>${escapeHTML(title)}</b>${approvalStatusBadgeHTML(r.pauseRequested)}</div><div class="ap-meta">${keyHTML}${sep}${approvalStepMetaHTML(r.pauseRequested,stepName)}${sep}<span${overdue?' class="approval-overdue"':''} data-i18n-data>${waitingForText(r,nodeId)}</span></div></div><div class="ap-side">${sideButton}${!r.pauseRequested?refreshRunSOPButtonHTML(r):''}${more}</div></div>${decision?`<div class="ap-body">${decision}</div>`:''}</div>`;}
function closeApprovalMoreMenus(except){
  document.querySelectorAll('#approvalsView .ap-more.is-open').forEach(more=>{
    if(more===except)return;
    more.classList.remove('is-open');
    more.querySelector('.ap-more-menu')?.setAttribute('hidden','');
    more.querySelector('[data-ap-more]')?.setAttribute('aria-expanded','false');
  });
}
let approvalMoreMenusBound=false;
function bindApprovalMoreMenus(host){
  host.querySelectorAll('[data-ap-more]').forEach(toggle=>toggle.onclick=()=>{
    const more=toggle.closest('.ap-more'),open=!more.classList.contains('is-open');
    closeApprovalMoreMenus(more);
    more.classList.toggle('is-open',open);
    more.querySelector('.ap-more-menu').hidden=!open;
    toggle.setAttribute('aria-expanded',String(open));
  });
  if(approvalMoreMenusBound)return;
  approvalMoreMenusBound=true;
  document.addEventListener('pointerdown',e=>{if(!(e.target instanceof Element)||!e.target.closest('#approvalsView .ap-more'))closeApprovalMoreMenus()});
  document.addEventListener('keydown',e=>{
    if(e.key!=='Escape')return;
    const open=document.querySelector('#approvalsView .ap-more.is-open');
    if(!open)return;
    const hadFocus=open.contains(document.activeElement);
    closeApprovalMoreMenus();
    if(hadFocus)open.querySelector('[data-ap-more]')?.focus();
  });
  document.addEventListener('scroll',e=>{if(!(e.target instanceof Element&&e.target.closest('.ap-more-menu')))closeApprovalMoreMenus()},true);
}
function renderApprovalCards(host,html){
  // Preserve both kinds of unsent input across refreshes: the gate decision
  // draft (#1679, keyed by run/node/attempt/rework while the node still
  // accepts a decision) and the plain approval note (#1813, keyed by
  // run/node/attempt/pause state). A card may carry both keys; the decision
  // draft wins, the note key is the fallback.
  const snapshot=new Map();
  const capture=(prefix,card,fields)=>{
    if(!card.dataset[prefix])return;
    fields.forEach((field,i)=>{
      if(!(field.value||field===document.activeElement))return;
      snapshot.set(`${prefix}:${card.dataset[prefix]}:${i}`,{
        value:field.value,focused:field===document.activeElement,
        start:field.selectionStart,end:field.selectionEnd,direction:field.selectionDirection
      });
    });
  };
  for(const card of host.querySelectorAll('.ap-card')){
    const fields=Array.from(card.querySelectorAll('[data-human-context]'));
    if(!fields.length)continue;
    capture('gateDraft',card,fields);
    capture('apNoteKey',card,fields);
  }
  host.innerHTML=html;
  for(const card of host.querySelectorAll('.ap-card')){
    const fields=Array.from(card.querySelectorAll('[data-human-context]'));
    fields.forEach((field,i)=>{
      const draft=snapshot.get(`gateDraft:${card.dataset.gateDraft}:${i}`)||snapshot.get(`apNoteKey:${card.dataset.apNoteKey}:${i}`);
      if(!draft)return;
      field.value=draft.value;
      if(draft.focused){field.focus({preventScroll:true});field.setSelectionRange(draft.start,draft.end,draft.direction)}
    });
  }
}
async function renderApprovals(background=false){
  if(!background){try{const ticket=issueSnapshotTicket(),[runs,tasks,issues]=await Promise.all([api('/api/runs'),api('/api/tasks'),api('/api/issues')]);applyIssueSnapshot(ticket,{runs,tasks,issues})}catch(e){toast(e.message,'err')}}
  const items=(await Promise.all(approvalItems().map(async summary=>{
    const cached=cachedRun(summary.id);
    // A list summary omits node activity and routing decisions. Use current
    // detail for the approval actions, including when the artifact count is zero.
    if(cached?.workflowSnapshot?.nodes?.length && cached.updatedAt===summary.updatedAt &&
      cached.revision===summary.revision && (cached.artifacts?.length||0)===(summary.artifactCount||0)){
      return {...cached,...summary,workflowSnapshot:cached.workflowSnapshot,nodes:cached.nodes,artifacts:cached.artifacts};
    }
    try{
      const full=await api(`/api/runs/${encodeURIComponent(summary.id)}`,{silent:true});
      if(full?.id){
        const index=(state.data.runs||[]).findIndex(r=>r.id===full.id);
        if(index>=0)state.data.runs[index]=full;
        return full;
      }
    }catch(e){}
    return summary;
  }))).filter(r=>r.status==='waiting');
  $('#approvalLiveState').classList.toggle('active',items.length>0);
  const updated=$('#approvalLiveState [data-updated]');if(updated)updated.textContent=`更新于 ${new Date().toLocaleTimeString('zh-CN',{hour:'2-digit',minute:'2-digit'})}`;
  updateApprovalBadge();
  paintApprovalReminderButton();
  const overdue=items.filter(run=>approvalOverdue(run)).length;
  $('#approvalStats').innerHTML=`<span class="issue-stat"><b>${items.length}</b> 条待确认</span>${overdue?`<span class="issue-stat approval-overdue" data-i18n-data>${lfT(`${overdue} 条等待超过 1 小时`,`${overdue} waiting at least an hour`)}</span>`:''}`;
  state.approvalItems=items;pruneApprovalSelection(items);
  const batch=$('#approvalBatch');
  if(batch){batch.innerHTML=approvalBatchBarHTML(items);batch.hidden=!batch.innerHTML;bindApprovalBatch()}
  const host=$('#approvalList');
  renderApprovalCards(host,items.map(approvalCardHTML).join('')||`<div class="approval-empty"><div class="empty-box"><span class="ap-empty-icon">${huiIcon('check')}</span><b>没有需要你拍板的需求</b><p>流程停在人工确认节点时会出现在这里。</p></div></div>`);
  host.querySelectorAll('[data-open-issue]').forEach(b=>b.onclick=()=>openIssueDetail(b.dataset.openIssue,'sop'));
  host.querySelectorAll('[data-open-logs]').forEach(b=>b.onclick=()=>openRunFromId(b.dataset.openLogs,{forceRuns:true}));
  host.querySelectorAll('[data-cancel-run]').forEach(b=>b.onclick=()=>{closeApprovalMoreMenus();cancelRunFlow(b.dataset.cancelRun)});
  bindApprovalMoreMenus(host);
  host.querySelectorAll('[data-ap-select]').forEach(box=>{box.onchange=()=>{const key=approvalKey(box.dataset.apSelect,box.dataset.apNode);if(box.checked)approvalSelection().add(key);else approvalSelection().delete(key);refreshApprovalBatchUI()}});
  bindWaitingActions(host,items);
}
