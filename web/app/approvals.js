// ================= 待办验收 =================
function waitingNodeId(run){return run.status==='queued'?undefined:Object.keys(run.nodes||{}).find(id=>run.nodes[id]?.status==='waiting_approval')}
function turnsExhausted(nr){
  if(nr?.recoveryState)return nr.recoveryState==='retry_decision_required';
  if(nr?.gateResult?.decision==='human'&&['等待人工确认','Waiting for human confirmation'].includes(nr.activity))return false;
  return /max turns|轮次用尽|是否重试/i.test(`${nr?.error||''} ${nr?.activity||''}`);
}
// Match a question, not a manual gate, an approval of a submitted route or
// a recovery state carrying a stale result from an earlier attempt.
function needsNodeAnswer(nr,node){
  const gate=nr?.gateResult;
  return node?.type==='agent'&&nr?.status==='waiting_approval'&&gate?.decision==='human'&&
    (!nr.activity||['等待人工确认','Waiting for human confirmation'].includes(nr.activity))&&
    !!String(gate.actionRequired||'').trim()&&!gate.route?.length&&!nr.routeDecision&&!turnsExhausted(nr)&&!runRecoveryKind(nr);
}
let answerGroupSequence=0;
function waitingFieldHTML(nr,node){
  if(isScriptWorkflowNode(node))return '';
  if(!needsNodeAnswer(nr,node))return humanContextFieldHTML(nr?.gateResult?.actionRequired||nr?.gateResult?.findings?.length||node?.taskPrompt);
  const options=nr.gateResult.answerOptions||[],name='node-answer-'+(++answerGroupSequence);
  const choices=options.length?`<fieldset class="node-answer-options"><legend data-i18n-data>${lfT('请选择一项（必填）','Choose one (required)')}</legend>
    ${options.map(label=>`<label><input type="radio" data-answer-option name="${name}" value="${escapeHTML(label)}" required><span data-i18n-data>${escapeHTML(label)}</span></label>`).join('')}
  </fieldset>`:'';
  const label=options.length?lfT('补充说明（可选）','Additional details (optional)'):lfT('你的答复（必填）','Your answer (required)');
  const placeholder=options.length?lfT('如有其他要求，请在这里补充','Add any other requirements here'):lfT('请回答上面的问题','Answer the question above');
  return `${choices}<label class="human-context-field"><span class="human-context-label" data-i18n-data>${label}</span><textarea data-human-context ${options.length?'':'required'} rows="${options.length?2:3}" data-i18n-data-attrs="placeholder" placeholder="${placeholder}"></textarea></label>`;
}
function readNodeAnswer(root){
  const note=root.querySelector('[data-human-context]').value.trim();
  if(!root.querySelector('[data-answer-option]'))return note;
  const choice=root.querySelector('[data-answer-option]:checked')?.value;
  return choice?[choice,note].filter(Boolean).join('\n'):'';
}
function restoreAnswerChoice(root,value){
  if(!value)return;
  const option=Array.from(root.querySelectorAll('[data-answer-option]')).find(input=>input.value===value);
  if(option)option.checked=true;
}
function nodeAnswerKey(button){
  const {retryNode,node,attempt,reworks}=button.dataset;
  return JSON.stringify([retryNode,node,attempt,reworks]);
}
function captureNodeAnswers(host){
  const answers=new Map();
  for(const button of host.querySelectorAll('[data-submit-answer]')){
    const panel=button.closest('[data-human-context-root]');
    answers.set(nodeAnswerKey(button),{note:panel.querySelector('[data-human-context]').value,choice:panel.querySelector('[data-answer-option]:checked')?.value});
  }
  return answers;
}
function restoreNodeAnswers(host,answers){
  for(const button of host.querySelectorAll('[data-submit-answer]')){
    const draft=answers.get(nodeAnswerKey(button));
    if(!draft)continue;
    const panel=button.closest('[data-human-context-root]');
    panel.querySelector('[data-human-context]').value=draft.note;
    restoreAnswerChoice(panel,draft.choice);
  }
}
function bindNodeAnswers(host){
  host.querySelectorAll('[data-submit-answer]').forEach(button=>{
    const root=button.closest('[data-human-context-root]');
    const update=()=>{button.disabled=!!button.dataset.activationDisabled||button.hasAttribute('aria-busy')||!readNodeAnswer(root)};
    root.querySelectorAll('[data-answer-option],[data-human-context]').forEach(input=>input.oninput=input.onchange=update);
    update();
  });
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
function withHumanContext(payload){
  const context=String(payload?.context||'').trim();
  if(!context)return payload;
  const reason=String(payload.reason||'').trim();
  return {...payload, context, reason:reason?`${reason}\n\n人工补充上下文：\n${context}`:context};
}
function reworkTarget(node,nodes,workflow){
  const id=String(node?.rejectTo||'').trim();
  if(!id)return null;
  return {id,name:workflowStepDisplayName(workflow,(nodes||[]).find(n=>n.id===id))||id};
}
function queuedRunActionBlocked(runId){if(cachedRun(runId)?.status!=='queued')return false;toast(lfT('运行正在排队，请先取消排队','This run is queued — cancel the queue first'),'err');return true}
function waitingActionButtons(runId,nodeId,nr,node,nodes,run=cachedRun(runId),small=true){
  if(!runAcceptsApproval(run)||run?.approvalDetailMissing||nr?.status!=='waiting_approval'||runRecoveryKind(nr))return '';
  const size=small?' small':'';
  if(needsNodeAnswer(nr,node))return `<button type="button" class="button primary${size}" disabled data-submit-answer data-retry-node="${escapeHTML(runId)}" data-node="${escapeHTML(nodeId)}" data-attempt="${Number(nr.attempt)||0}" data-reworks="${Number(nr.reworkCount)||0}" data-i18n-data>${lfT('提交答案并继续','Submit answer and continue')}</button>`;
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
function approvalArtifactLinksHTML(run,node) {
  if (!node?.id || !run?.artifacts?.length) return '';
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
function approvalReviewLinksHTML(run,node){
  const artifacts=approvalArtifactLinksHTML(run,node);
  const hasRepositories=(run?.repositories||[]).length||run?.repository?.repositoryId||run?.repository?.name;
  const diff=hasRepositories?`<button type="button" class="button ghost small" data-review-diff="${escapeHTML(run.id)}" data-i18n-data>${huiIcon('doc')}${lfT('查看已提交的代码变更','Review committed code changes')}</button>`:'';
  return artifacts||diff?`<div class="approval-review-links">${artifacts}${diff}</div>`:'';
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
function approvalFailureReason(nr,node){
  if(node?.type==='approval'||nr?.status!=='waiting_approval'||nr.gateResult||turnsExhausted(nr))return '';
  const error=String(nr.error||'').trim();
  if(/^exit status \d+$/.test(error))return lfT(`执行器返回 ${error}，请查看当前步骤的 Worker 日志。`,`The executor returned ${error}. Check this step’s Worker log.`);
  const chars=Array.from(error);
  return chars.length>240?chars.slice(0,240).join('')+'…':error;
}
function humanGateSectionsHTML(nr,node){
  const gate=nr?.gateResult;
  const sections=[];
  const reason=String(gate?.reason||nr?.error||nr?.feedback||'').trim();
  if(reason&&reason!==String(gate?.summary||'').trim()&&!approvalFailureReason(nr,node).includes(reason)){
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
  const why=!question&&!summary&&!items.length&&node?.type==='approval'?approvalWaitReason(run,node.id):approvalFailureReason(nr,node);
  return `<div class="approval-question">
    ${question?`<b data-i18n-data>${needsNodeAnswer(nr,node)?lfT('需要你回答','Your answer is needed'):lfT('需要你确认','Your decision is needed')}</b><p data-i18n-data>${escapeHTML(question)}</p>`:''}
    ${summary&&summary!==question?`<div class="approval-summary"><b data-i18n-data>${lfT('结果摘要','Result summary')}</b><p data-i18n-data>${escapeHTML(summary)}</p></div>`:''}
    ${items.length?`<div><b data-i18n-data>${lfT('待答事项','Items to answer')}</b><ul class="callout-findings" data-i18n-data>${items.map(item=>`<li>${escapeHTML(item)}</li>`).join('')}</ul></div>`:''}
    ${why?`<div class="callout-section"><strong class="callout-label" data-i18n-data>${lfT('为什么需要人工确认','Why approval is needed')}</strong><p class="callout-text" data-i18n-data>${escapeHTML(why)}</p></div>`:''}
    ${!question&&!summary&&!items.length&&!why?`<p data-i18n-data>${lfT('请核对交付物和依据，再决定下一步。','Review the deliverables and evidence before deciding how to continue.')}</p>`:''}
    ${nodeApproversHTML(run,nodeId)}
    ${clarificationEvidenceHTML(run)}
  </div>`;
}
function approvalActionScopeHTML(nr,node){
  if(needsNodeAnswer(nr,node))return `<p class="approval-action-scope" role="status" data-i18n-data>${lfT('AI 将根据你的答复继续处理当前节点。','The agent will continue this step using your answer.')}</p>`;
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
  if(run&&!run.pauseRequested&&runRecoveryKind(nr))return failedNodeRecoveryCalloutHTML(runId,node||{id:nodeId},nr,{run});
  const field=waitingFieldHTML(nr,node);
  const buttons=waitingActionButtons(runId,nodeId,nr,node,nodes,run);
  const actions=!nodeDecisionBlock(run,nodeId)?(buttons?`${field}<div class="ap-buttons">${buttons}</div>${approvalActionScopeHTML(nr,node)}`:''):runReadOnlyHTML(run,nodeId);
  return `<div class="human-decision" data-human-context-root>${approvalQuestionHTML(nr,run,node,nodeId)}${approvalReviewLinksHTML(run,node)}${actions}${humanGateSectionsHTML(nr,node)}</div>`;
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
function runAcceptsApproval(run){
  return !run||(['running','waiting'].includes(run.status)&&!run.pauseRequested&&!run.cancelRequested);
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
  if(!paused.length&&run?.pauseRequested){
    paused=nodes.filter(node=>run?.nodes?.[node.id]?.status==='waiting_approval');
  }
  return paused;
}
function isRunPausedForAgent(run){
  return pausedWorkflowNodes(run).some(node=>!isScriptWorkflowNode(node));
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
  if(run&&!run.pauseRequested&&runRecoveryKind(nr))return failedNodeRecoveryCalloutHTML(run.id,node,nr,{run});
  const field=waitingFieldHTML(nr,node);
  const nodeTitle=escapeHTML(node?.name||node?.id||'当前节点');
  const gate=nr?.gateResult;
  const buttons=waitingActionButtons(run?.id||'',node?.id||'',nr,node,nodes,run,false);
  const title=turnsExhausted(nr)?'对话轮次已用尽':(gate?.decision==='human'?'等待人工确认':'需要人工判断');
  const actions=!nodeDecisionBlock(run,node?.id)?(buttons?`${field}<div class="ap-buttons">${buttons}</div>${approvalActionScopeHTML(nr,node)}`:''):runReadOnlyHTML(run,node?.id);
  const approvalKey=JSON.stringify([node?.id,nr?.attempt||0,nr?.reworkCount||0,gate?.decision||'']);
  return `<div class="approval-callout human" data-human-context-root data-run-approval="${escapeHTML(approvalKey)}"><div class="callout-head"><div class="callout-title-row"><span class="callout-badge human">待确认</span><b class="callout-title">${title}</b><span class="callout-node-name">${lfT('步骤：','Step: ')}<b data-i18n-data>${nodeTitle}</b></span></div></div>${approvalQuestionHTML(nr,run,node,node?.id)}${approvalReviewLinksHTML(run,node)}${actions}${humanGateSectionsHTML(nr,node)}</div>`;
}
async function submitNodeAnswer(runId,nodeId,button){
  if(button.disabled)return;
  const root=button.closest('[data-human-context-root]'),context=readNodeAnswer(root);
  if(!context)return;
  if(new Blob([context]).size>8000)return toast(lfT('答案超过 8000 字节，请精简后重新提交。','Answer exceeds 8000 bytes. Shorten it and try again.'),'err');
  const expected={status:'waiting_approval',attempt:Number(button.dataset.attempt),reworkCount:Number(button.dataset.reworks)};
  const status=root.querySelector('[role="status"].approval-action-scope');
  const controls=root.querySelectorAll('[data-human-context],[data-answer-option]');
  button.disabled=true;
  button.setAttribute('aria-busy','true');
  controls.forEach(input=>input.disabled=true);
  status.textContent=lfT('正在提交答案…','Submitting answer…');
  let accepted=false;
  try{
    const receipt=await requestRunActivation(runId,'retry',{nodeId,context,expected,reason:lfT('回答节点问题','Answer the step question')});
    if(receipt?.ok!==true)throw new Error(lfT('无法确认提交结果，请刷新运行状态。','Submission not confirmed. Refresh the run status.'));
    accepted=true;
    status.textContent=lfT('答案已提交，正在更新状态…','Answer submitted. Updating status…');
    const run=await syncRunControlState(runId);
    const message=run.status==='queued'?lfT('答案已提交，正在排队。','Answer submitted. Waiting in the queue.'):
      run.status==='running'?lfT('AI 正在处理你的答复。','The agent is processing your answer.'):lfT('答案已提交。','Answer submitted.');
    status.textContent=message;
    toast(message,'ok');
    void renderApprovals(true);
    if(state.drawerOpen&&state.issueDetailData?.run?.id===runId)openIssueDetail(state.issueDetailData.issue.id,'sop');
  }catch(err){
    status.textContent=accepted?lfT('答案已提交，请刷新查看运行状态。','Answer submitted. Refresh the run for its status.'):err.message;
    toast(status.textContent,'err');
    if(!accepted){
      button.removeAttribute('aria-busy');
      controls.forEach(input=>input.disabled=false);
      button.disabled=!readNodeAnswer(root);
    }
  }
}
async function retryWaitingNode(runId,nodeId,fromEl){
  if(queuedRunActionBlocked(runId))return;
  const issue=(state.data.issues||[]).find(i=>i.id===issueIdForRun(runId))||state.issueDetailData?.issue;
  const blocked=issueExecutionBlocked(issue);if(blocked)return toast(blocked,'err');
  if(fromEl?.hasAttribute('data-submit-answer'))return submitNodeAnswer(runId,nodeId,fromEl);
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
function bindWaitingActions(root){
  if(!root)return;
  bindNodeAnswers(root);
  bindReviewArtifactActions(root);
  root.querySelectorAll('[data-approve]').forEach(b=>b.onclick=()=>approveRun(b.dataset.approve,b.dataset.node,b));
  root.querySelectorAll('[data-reject]').forEach(b=>b.onclick=()=>rejectRun(b.dataset.reject,b.dataset.node,b));
  root.querySelectorAll('[data-retry-node]').forEach(b=>b.onclick=()=>retryWaitingNode(b.dataset.retryNode,b.dataset.node,b));
  root.querySelectorAll('[data-pass-node]').forEach(b=>b.onclick=()=>passFailedNode(b.dataset.passNode,b.dataset.node,b));
  root.querySelectorAll('[data-run-recovery-new]').forEach(b=>b.onclick=()=>restartWithCurrentConfig(b.dataset.runRecoveryNew));
  root.querySelectorAll('[data-decline-retry]').forEach(b=>b.onclick=()=>declineRetry(b.dataset.declineRetry,b.dataset.node));
  bindPausedResumeActions(root);
  root.querySelectorAll('[data-refresh-run-sop]').forEach(b=>b.onclick=()=>refreshRunSOP(b.dataset.refreshRunSop));
}
function approvalItems(){
  return approvalGroups(approvalWaitingRuns()).flatMap(group=>group.current);
}
function approvalWaitingRuns(){
  const waiting=scopedRuns((state.data.runs||[]).filter(r=>{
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
// 只有派发记录能区分当前门禁和被重跑取代的门禁。两份数据齐备后再更新徽标。
async function preloadApprovalBadge(){
  const opt={silent:true},ticket=issueSnapshotTicket(),data=state.data;
  try{
    const [runs,tasks]=await Promise.all([api('/api/runs',opt),api('/api/tasks',opt)]);
    if(data!==state.data||!Array.isArray(runs??[])||!Array.isArray(tasks??[]))return;
    if(applyApprovalSnapshot(ticket,runs,tasks))updateApprovalBadge();
  }catch{}
}
async function cancelRunFlow(runId){
  if(!await afConfirm({title:'取消流程确认',message:'确定取消该流程？取消后将不再出现在待我确认列表，对应需求可重新派发。',confirmText:'确认取消',isDanger:true}))return;
  try{await api(`/api/runs/${encodeURIComponent(runId)}/cancel`,{method:'POST'});toast('流程已取消','ok');await renderApprovals()}catch(e){toast(e.message,'err')}
}
async function approveRun(runId,nodeId,fromEl){if(queuedRunActionBlocked(runId))return;const run=cachedRun(runId),node=run?.nodes?.[nodeId];if(!runAcceptsApproval(run)||(node&&(node.status!=='waiting_approval'||runRecoveryKind(node)||turnsExhausted(node))))return toast(lfT('当前节点需要恢复或已经处理。请刷新运行。','This step needs recovery or has already been handled. Refresh the run.'),'err');try{await api(`/api/runs/${encodeURIComponent(runId)}/approve`,{method:'POST',body:JSON.stringify(withHumanContext({nodeId,context:readHumanContext(fromEl)}))});toast('已批准，流程继续','ok');await renderApprovals();if(state.drawerOpen&&state.issueDetailData?.issue)openIssueDetail(state.issueDetailData.issue.id,'sop')}catch(e){toast(e.message,'err')}}
async function rejectRun(runId,nodeId,fromEl){if(queuedRunActionBlocked(runId))return;const target=String(fromEl?.dataset?.target||'').trim(),targetName=String(fromEl?.dataset?.targetName||target).trim();if(!target)return toast(lfT('当前节点没有配置上游返工目标','This step has no upstream step to send work back to'),'err');const reason=await afPrompt({title:lfT(`退回上游「${targetName}」重做`,`Send work back to “${targetName}”`),titleData:true,message:lfT(`将重置「${targetName}」及其全部下游节点。请输入返工原因：`,`This resets “${targetName}” and everything after it. Enter the reason:`),messageData:true,defaultValue:lfT('验证未通过，请上游修复后重新提交','Verification failed — fix it upstream and resubmit')});if(reason===null||reason===undefined)return;try{await api(`/api/runs/${runId}/reject`,{method:'POST',body:JSON.stringify(withHumanContext({nodeId,targetId:target,reason,context:readHumanContext(fromEl)}))});toast(lfT(`已退回「${targetName}」，开始重跑后续流程`,`Sent back to “${targetName}”. Rerunning downstream`),'ok',undefined,{data:true});await renderApprovals();if(state.drawerOpen&&state.issueDetailData?.issue)openIssueDetail(state.issueDetailData.issue.id,'sop')}catch(e){toast(e.message,'err')}}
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
  if(!r||r.approvalDetailMissing||r.status!=='waiting'||!runAcceptsApproval(r))return false;
  const nodeId=waitingNodeId(r),nr=r.nodes?.[nodeId];
  if(nodeDecisionBlock(r,nodeId)||needsNodeAnswer(nr,approvalNodeDef(r)))return false;
  return !!nodeId&&nr?.status==='waiting_approval'&&!turnsExhausted(nr)&&!runRecoveryKind(nr);
}
function approvalSelectedRuns(items){
  const selection=approvalSelection();
  return (items||[]).filter(r=>approvalSelectable(r)&&selection.has(approvalKey(r.id,waitingNodeId(r))));
}
function pruneApprovalSelection(items){
  const selection=approvalSelection(),valid=new Map();
  for(const run of (items||[]).filter(approvalSelectable)){
    const id=waitingNodeId(run),nr=run.nodes[id];
    valid.set(approvalKey(run.id,id),`${nr.attempt||0}:${nr.reworkCount||0}`);
  }
  for(const key of selection)if(!valid.has(key)||state.approvalAttempts?.get(key)!==valid.get(key))selection.delete(key);
  state.approvalAttempts=valid;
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
function approvalCardHTML(r,issueId=issueIdForRun(r.id,r)){
  const nodeId=waitingNodeId(r),node=r.workflowSnapshot?.nodes?.find(n=>n.id===nodeId);
  const issue=(state.data.issues||[]).find(i=>i.id===issueId);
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
  const decision=r.pauseRequested?(canDecideRun(r)?pausedRunPanelHTML(r):humanDecisionPanelHTML(r.id,nodeId,r.nodes?.[nodeId],node,r.workflowSnapshot?.nodes||[],r)):humanDecisionPanelHTML(r.id,nodeId,r.nodes?.[nodeId],node,r.workflowSnapshot?.nodes||[],r);
  const overdue=approvalOverdue(r,nodeId);
  const noteKey=`${approvalKey(r.id,nodeId)}:${r.nodes?.[nodeId]?.attempt??0}:${r.nodes?.[nodeId]?.reworkCount??0}:${r.pauseRequested?'paused':'waiting'}`;
  const stepName=workflowStepDisplayName(r.workflowSnapshot,node);
  return `<div class="ap-card${approvalSelectable(r)&&approvalSelection().has(approvalKey(r.id,waitingNodeId(r)))?' is-selected':''}" data-ap-note-key="${escapeHTML(noteKey)}"><div class="ap-card-head">${approvalSelectBoxHTML(r)}<div class="ap-main"><div class="ap-head"><b ${titleAttribute}>${escapeHTML(title)}</b>${approvalStatusBadgeHTML(r.pauseRequested)}</div><div class="ap-meta">${keyHTML}${sep}${approvalStepMetaHTML(r.pauseRequested,stepName)}${sep}<span${overdue?' class="approval-overdue"':''} data-i18n-data>${waitingForText(r,nodeId)}</span></div></div><div class="ap-side">${sideButton}${!r.pauseRequested?refreshRunSOPButtonHTML(r):''}${more}</div></div>${decision?`<div class="ap-body">${decision}</div>`:''}</div>`;
}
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
// A new LOOP lane on the same issue is independent. Only a recorded rerun
// of the same lane with a real run id can supersede a dispatch, even after
// that rerun has finished. Editing an old run does not change its order.
function approvalGroups(rows){
  if(!rows.length)return [];
  const index={runs:new Map((state.data.runs||[]).map(r=>[r.id,r])),tasks:new Map()};
  const replacements=new Map(),lane=t=>JSON.stringify([t.issueId,t.workflowId]);
  for(const task of state.data.tasks||[]){
    if(!task.runId||!task.issueId)continue;
    if(!index.tasks.has(task.runId))index.tasks.set(task.runId,task);
    if(task.dispatchMode!=='rerun'||!task.workflowId)continue;
    const key=lane(task),at=Date.parse(task.createdAt);
    if(at>(replacements.get(key)||0))replacements.set(key,at);
  }
  const gates=new Map();
  for(const run of rows){
    const nodeId=waitingNodeId(run),key=approvalKey(run.id,nodeId);
    const prev=gates.get(key)?.nodes?.[nodeId],next=run.nodes?.[nodeId];
    if(!prev||(next?.attempt||0)>(prev.attempt||0)||
      ((next?.attempt||0)===(prev.attempt||0)&&(next?.reworkCount||0)>(prev.reworkCount||0)))gates.set(key,run);
  }
  const groups=new Map();
  for(const run of gates.values()){
    const {issueId,task}=runIssueLink(run.id,run,index);
    const key=issueId||run;
    if(!groups.has(key))groups.set(key,{issueId,current:[],history:[]});
    const group=groups.get(key),at=Date.parse(task?.createdAt);
    const replaced=task&&task.issueId===issueId&&at>0&&at<replacements.get(lane(task));
    (replaced?group.history:group.current).push(run);
  }
  return [...groups.values()];
}
function approvalGroupHTML({issueId,current,history}){
  const cards=current.map(run=>approvalCardHTML(run,issueId)).join('');
  if(!history.length&&current.length===1)return cards;
  const title=(state.data.issues||[]).find(i=>i.id===issueId)?.title||issueId;
  const label=lfT(`历史记录（${history.length}）· 同一 LOOP 已重新运行`,`History (${history.length}) · This LOOP has been rerun`);
  const older=history.map(run=>`<button class="button ghost small" data-open-logs="${escapeHTML(run.id)}" data-i18n-data>${escapeHTML(workflowDisplayName(run.workflowSnapshot||{})||run.workflowId)} · ${escapeHTML(run.id)}</button>`).join('');
  return `<div class="approval-list" role="group" aria-label="${escapeHTML(title)}">${cards}${older?`<details class="ap-history"><summary data-i18n-data>${escapeHTML(title)} · ${label}</summary>${older}</details>`:''}</div>`;
}
async function renderApprovals(background=false){
  if(!background){try{const ticket=issueSnapshotTicket(),[runs,tasks,issues]=await Promise.all([api('/api/runs'),api('/api/tasks'),api('/api/issues')]);applyIssueSnapshot(ticket,{runs,tasks,issues})}catch(e){toast(e.message,'err')}}
  const rows=(await Promise.all(approvalWaitingRuns().map(async summary=>{
    const cached=cachedRun(summary.id);
    if(cached?.workflowSnapshot?.id && (cached===summary||approvalNodeDef(cached)?.type!=='agent') && (cached.artifacts?.length||0)===(summary.artifactCount||0) &&
      (!summary.artifactCount || cached.updatedAt===summary.updatedAt)){
      return {...cached,...summary,workflowSnapshot:cached.workflowSnapshot,artifacts:cached.artifacts};
    }
    try{
      const full=await api(`/api/runs/${encodeURIComponent(summary.id)}`,{silent:true});
      if(full?.id){
        const index=(state.data.runs||[]).findIndex(r=>r.id===full.id);
        if(index>=0)state.data.runs[index]=full;
        return full;
      }
    }catch(e){}
    return approvalNodeDef(summary)?summary:{...summary,approvalDetailMissing:true};
  }))).filter(r=>r.status==='waiting');
  const groups=approvalGroups(rows),items=groups.flatMap(group=>group.current);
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
  const drafts=new Map();
  host.querySelectorAll('[data-ap-note-key]').forEach(card=>{
    const field=card.querySelector('[data-human-context]');
    if(field)drafts.set(card.dataset.apNoteKey,{
      choice:card.querySelector('[data-answer-option]:checked')?.value,
      value:field.value,focused:document.activeElement===field,
      start:field.selectionStart,end:field.selectionEnd,direction:field.selectionDirection
    });
  });
  host.innerHTML=groups.map(approvalGroupHTML).join('')||`<div class="approval-empty"><div class="empty-box"><span class="ap-empty-icon">${huiIcon('check')}</span><b>没有需要你拍板的需求</b><p>流程停在人工确认节点时会出现在这里。</p></div></div>`;
  host.querySelectorAll('[data-ap-note-key]').forEach(card=>{
    const draft=drafts.get(card.dataset.apNoteKey);
    const field=card.querySelector('[data-human-context]');
    if(!draft||!field)return;
    field.value=draft.value;
    restoreAnswerChoice(card,draft.choice);
    if(draft.focused){
      field.focus({preventScroll:true});
      field.setSelectionRange(draft.start,draft.end,draft.direction);
    }
  });
  host.querySelectorAll('[data-open-issue]').forEach(b=>b.onclick=()=>openIssueDetail(b.dataset.openIssue,'sop'));
  host.querySelectorAll('[data-open-logs]').forEach(b=>b.onclick=()=>openRunFromId(b.dataset.openLogs,{forceRuns:true}));
  host.querySelectorAll('[data-cancel-run]').forEach(b=>b.onclick=()=>{closeApprovalMoreMenus();cancelRunFlow(b.dataset.cancelRun)});
  bindApprovalMoreMenus(host);
  host.querySelectorAll('[data-ap-select]').forEach(box=>{box.onchange=()=>{const key=approvalKey(box.dataset.apSelect,box.dataset.apNode);if(box.checked)approvalSelection().add(key);else approvalSelection().delete(key);refreshApprovalBatchUI()}});
  bindWaitingActions(host);
}
