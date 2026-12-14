// Plan inside the requirement. Preview is read-only, and every change to the
// scope or brief invalidates the previous server confirmation.
function issuePlannerEntry(issue,data){
  if(!issueProjectWritable(issue.projectId)||conversationWorkspaceIssue(issue,data.run)||
    issueExecutionBlocked(issue)||clarificationNeedsConfirm(issue)||issueClarifying(issue.id)||
    ['queued','running','waiting'].includes(data.run?.status)||['queued','dispatched','running'].includes(data.task?.status))return '';
  return `<button type="button" class="button ghost small" data-plan-issue>${reqIcon('sparkles',14)}${lfT('规划交付与组队','Plan & assemble')}</button>`;
}

function issuePlanReview(plan){
  const {request,check,assets,choices,roles,repositories}=plan;
  const esc=escapeHTML,t=lfT;
  const squad=!!request.squad;
  const selected=(choices||[]).find(c=>c.id===request.workflowId);
  const evidence=selected&&(!request.generate||!roles?.length)?[
    selected.bound?t('需求已关联','Already linked'):null,
    selected.matched?.join(' · '),
    selected.runs?t(`本项目该修订成功 ${selected.success}/${selected.runs} 次`,`${selected.success}/${selected.runs} successful runs of this revision`):t('暂无本项目当前修订的交付记录','No project runs for this revision'),
  ].filter(Boolean).join(' · '):'';
  const option=(id,name,on)=>`<option value="${esc(id)}"${on?' selected':''}>${esc(name)}</option>`;
  const role=(field,label)=>`<label>${label}<select data-choice="${field}">${roles.map(r=>option(r.id,r.name+(r.rsiReview?t(' · RSI 待复核',' · RSI review') : ''),request[field]===r.id)).join('')}</select></label>`;
  // Preflight lists one available environment. Automatic placement can change
  // at dispatch time, especially when each squad assignment runs separately.
  const sandbox=check.autoSandbox
    ?t('启动时自动选择沙箱','Sandbox selected at launch')+(check.sandbox?t('（当前可用 '+check.sandbox+'）',' (available now: '+check.sandbox+')'):'')
    :check.sandbox;
  const machine=check.target==='automatic'?t('自动分配执行机','Automatic runner'):check.machine;
  const fields=[
    [t('角色','Roles'),assets.roles],[t('规则','Rules'),assets.rules],[t('技能','Skills'),assets.skills],['MCP',assets.tools],
    [t('知识库','Knowledge'),assets.knowledge?[t('依照执行人的连接权限读取','Read with the runner user’s permissions')]:null],
    [t('测试与脚本','Tests and scripts'),assets.scripts],[t('门禁与审批','Checks and approvals'),assets.gates],
    [t('项目凭据','Project credentials'),assets.projectCredentials?[t(`使用 ${assets.projectCredentials} 项授权`,`${assets.projectCredentials} bindings`)]:null],
    [t('执行环境','Run environment'),[check.responsibleUser,machine,sandbox,...(check.executors||[]).map(x=>x.name)].filter(Boolean)],
  ].filter(([,values])=>values?.length);
  const warnings=[...(assets.missing||[]),...(check.warnings||[])];
  const pending=(roles||[]).filter(r=>r.rsiReview&&[request.buildRole,request.designRole,request.testRole].includes(r.id));
  if(!request.generate&&selected?.rsiReview)warnings.push(t('该流程含有待复核的角色，请查看 RSI 工作台。','A role in this LOOP has open RSI findings.'));
  if(pending.length)warnings.push(t('以下角色有待复核的 RSI 反馈，请检查分工','These roles have pending RSI findings')+' · '+pending.map(r=>r.name).join('、'));
  if(request.generate&&request.testRole&&request.buildRole===request.testRole)warnings.push(t('同一角色负责实施和验证，请重点核对交付证据。','The same role builds and verifies. Review the evidence carefully.'));
  if(assets.notifications)warnings.push(t('此流程已配置外部通知，执行时按原设置发送。','This LOOP sends its configured notifications during execution.'));
  const steps=nodesInExecutionOrder({nodes:check.steps||plan.draft?.nodes||[],edges:check.edges||plan.draft?.edges});
  const next=new Map(steps.map(n=>[n.id,n.name]));
  return `${check.blocker?`<p class="ip-block" role="alert">${esc(check.blocker)}${plan.executorSetup?` <a href="#/settings" target="_blank" rel="noopener">${t('打开个人配置 ↗','Personal settings ↗')}</a>`:''}</p>`:''}
  <div class="ip-choice">
    ${squad?`<p>${t('确认后将你与下列角色加入小队，立即启动首项。每项由成员验收后，下一项才能开始。','You and the selected roles will join the squad. The first task starts immediately. Each handoff requires a member’s approval.')}</p>`:`<label>${t('交付方式','Plan')}<select data-mode>
      ${(choices||[]).map((c,i)=>option('reuse:'+c.id,`${i===0?t('推荐 · ','Recommended · '):''}${c.name} · v${c.version} / r${c.revision}${c.status==='draft'?t(' · 草稿',' · Draft'):''}`, !request.generate&&request.workflowId===c.id)).join('')}
      ${option('generate',t('为这条需求生成新 LOOP','Generate a new LOOP'),request.generate)}
    </select></label>`}
    ${request.generate&&roles?.length?`<div class="ip-grid">${request.designRole?role('designRole',t('设计角色','Design')):''}${role('buildRole',t('实施角色','Implementation'))}${role('testRole',t('验证角色','Verification'))}</div>`:''}
    ${evidence?`<p>${esc(evidence)}</p>`:''}
    ${request.generate&&!squad?`<p>${t('确认后会保存项目私有草稿，不会发布或覆盖原模板。','Confirmation saves a private project draft. Existing templates remain unchanged.')}</p>`:''}
  </div>
  ${repositories?.length?`<fieldset><legend>${t('本次可修改的仓库','Repositories writable for this run')}</legend><div class="ip-repos">${repositories.map(r=>squad&&!r.reference?`<span>${esc(r.name)} · ${t('可修改','Writable')}</span>`:r.reference?
    `<span>${esc(r.name)} · ${t('只读参考','Reference only')}</span>`:
    `<label><input type="checkbox" value="${esc(r.id)}" data-repository${request.repositoryIds.includes(r.id)?' checked':''}>${esc(r.name)}</label>`).join('')}</div></fieldset>`:`<p>${t('使用任务工作区，无关联仓库。','Task workspace only. No repositories linked.')}</p>`}
  ${steps.length?`<div><strong>${esc(plan.name)}</strong><ol class="ip-steps">${steps.map(n=>{
    const parents=(check.edges||[]).filter(e=>e.target===n.id).map(e=>next.get(e.source)).filter(Boolean);
    const note=[n.type==='approval'?t('人工确认','Approval'):n.role===n.name?'':n.role,n.executor?.name,parents.length>1?t('等待 ','After ')+parents.join(' / ') :''].filter(Boolean).join(' · ');
    return `<li><span>${esc(n.name)}</span>${note?`<small>${esc(note)}</small>`:''}</li>`;
  }).join('')}</ol></div>`:''}
  ${fields.length?`<dl>${fields.map(([k,v])=>`<div><dt>${k}</dt><dd>${esc(v.join(' · '))}</dd></div>`).join('')}</dl>`:''}
  ${warnings.map(s=>`<p class="ip-warning">${esc(s)}</p>`).join('')}
  ${squad?'':`<button class="button ghost small" type="button" data-designer>${t('在 AI 编排助手中调整','Edit in AI designer')}</button>`}
  ${!check.blocker&&request.digest?`<label class="ip-consent"><input type="checkbox" data-agree>${t('我已核对目标、验收标准和执行权限','I confirm the brief, acceptance criteria, access and approval steps')}</label>`:''}`;
}

async function openIssuePlanner(issue){
  if(!issueProjectWritable(issue.projectId)||issueDispatchInFlight.has(issue.id))return;
  const result=await afOpenDialog(modal=>{
    const card=modal.querySelector('.confirm-modal-card');
    const ok=$('#confirmOkBtn'),cancel=$('#confirmCancelBtn');
    const t=lfT;
    setConfirmIcon('info','workflow');
    $('#confirmTitle').textContent=t('规划交付','Plan delivery');
    $('#confirmMessage').textContent=t('先看方案，确认后才会执行。','Review first. Work starts only after confirmation.');
    ok.className='button primary';
    ok.textContent=t('确认并启动','Confirm and run');
    ok.disabled=true;
    cancel.textContent=t('取消','Cancel');
    const host=document.createElement('div');
    host.className='issue-planner';
    host.innerHTML=`<div class="ip-modes" role="group" aria-label="${t('交付方式','Delivery mode')}">
      <button type="button" data-loop aria-pressed="true">${t('自动编排 LOOP','Plan a LOOP')}<small>${t('按流程连续执行','Follow workflow steps')}</small></button>
      <button type="button" data-team aria-pressed="false">${t('自动组建小队','Assemble a squad')}<small>${t('在群聊中分工与交接','Review handoffs in chat')}</small></button>
      </div><label>${t('交付目标','Goal')}<input maxlength="1024" type="text" data-goal></label>
      <label>${t('验收标准','Acceptance criteria')}<textarea rows="3" maxlength="2048" data-accept placeholder="${t('例如，导出文件保留筛选条件，空结果有提示，自动化测试通过','Example: exports honor filters, empty results show a message, and tests pass')}"></textarea></label>
      <div class="ip-preview"><button type="button" class="button ghost small" data-ai>${reqIcon('sparkles',14)}${t('用 AI 规划','Plan with AI')}</button><button type="button" class="button ghost small" data-preview>${t('预览方案','Preview plan')}</button><span role="status" aria-live="polite"></span></div>
      <div class="ip-result" hidden></div>`;
    card.querySelector('.confirm-modal-footer').before(host);
    card.classList.add('ip-card');
    const goal=host.querySelector('[data-goal]'),accept=host.querySelector('[data-accept]');
    const status=host.querySelector('[role=status]'),preview=host.querySelector('[data-preview]'),review=host.querySelector('.ip-result');
    goal.value=issue.title||'';
    const ai=host.querySelector('[data-ai]'),loop=host.querySelector('[data-loop]'),team=host.querySelector('[data-team]');
    const criteria=(issue.description||'').match(/(?:验收标准|验收条件|acceptance criteria)\s*[：:]?\s*([^#]{1,1000})/i);
    accept.value=criteria?.[1]?.trim()||t('逐项核对需求，提供交付物和验证结果，列出尚未解决的问题。','Verify each requirement, provide deliverables and test results, and list unresolved issues.');
    let squad=false,adding=false;
    let plan=null,controller=null,designer=false;
    function invalidate(){
      controller?.abort();
      controller=null;
      plan=null;
      ok.disabled=true;
      review.hidden=true;
      review.replaceChildren();
      status.textContent='';
      ai.disabled=preview.disabled=!goal.value.trim()||!accept.value.trim();
    }
    function showStarterRoles(options){
      const t=lfT;
      status.textContent=t('当前项目暂无可用角色','No available roles in this project');
      review.innerHTML=`<section class="ip-starter">
        <h3>${t('用两个角色开始协作','Start with two roles')}</h3>
        <div><b>${t('开发实现','Developer')}</b><span>${t('根据目标完成修改，交付改动说明。','Implement the goal and summarize changes.')}</span></div>
        <div><b>${t('测试验收','Tester')}</b><span>${t('独立核对验收标准，报告问题和证据。','Verify the criteria independently and report findings.')}</span></div>
        <p>${t('这两个角色将保存在当前项目，使用执行人的默认模型。添加后只预览分工，不会启动任务。','These roles stay in this project and use the operator’s default model. Adding roles only previews the plan.')}</p>
        <button type="button" class="button ghost" data-setup-roles>${t('添加两个角色并预览','Add both roles and preview')}</button>
      </section>`;
      review.hidden=false;
      const add=review.querySelector('[data-setup-roles]');
      add.onclick=async()=>{
        if(adding||state.projectFilter!==issue.projectId){
          if(!adding)status.textContent=t('请先切回需求所属项目','Return to the requirement’s project first');
          return;
        }
        adding=true;
        const fields=[add,loop,team,ai,preview,goal,accept];
        fields.forEach(el=>el.disabled=true);
        status.textContent=t('正在添加角色…','Adding roles…');
        const setup=new AbortController();
        controller=setup;
        const timer=setTimeout(()=>setup.abort(),15000);
        let ready=false;
        try{
          await api(`/api/issues/${encodeURIComponent(issue.id)}/starter-roles`,{method:'POST',body:'{}',signal:setup.signal,silent:true});
          ready=true;
        }catch(err){
          if(controller===setup)status.textContent=setup.signal.aborted?t('请求超时，请重新预览确认角色是否已保存。','Timed out. Refresh the preview to verify the roles.'):err.message;
        }finally{
          clearTimeout(timer);
          fields.forEach(el=>el.disabled=false);
          adding=false;
        }
        if(!ready||controller!==setup||state.projectFilter!==issue.projectId)return;
        // Creating roles is not permission to call a model.
        await load({generate:true,repositoryIds:options.repositoryIds});
      };
    }
    async function load(options={},restore=''){
      if(adding)return;
      invalidate();
      if(preview.disabled)return;
      const request=new AbortController();
      controller=request;
      ai.disabled=preview.disabled=true;
      status.textContent=options.ai?t('正在请求模型规划…','Requesting a model plan…'):t('正在匹配项目资产…','Matching project assets…');
      const timer=setTimeout(()=>request.abort(),25000);
      try{
        const response=await api(`/api/issues/${encodeURIComponent(issue.id)}/loop-plan`,{method:'POST',silent:true,signal:request.signal,
          body:JSON.stringify({...options,squad,confirmed:false,digest:'',goal:goal.value.trim(),acceptance:accept.value.trim()})});
        if(controller!==request)return;
        review.innerHTML=issuePlanReview(response);
        plan=response;
        status.textContent=response.source==='model'?t('AI 建议 · 已核对角色范围','AI recommendation · roles checked'):response.source==='fallback'?t('模型不可用或未返回有效建议，已用项目规则匹配','Model unavailable or invalid. Used project rules.'):t('按项目规则匹配','Matched by project rules');
        review.hidden=false;
        if(restore)review.querySelector(restore)?.focus();
        else if(options.ai)preview.scrollIntoView({block:'nearest'});
      }catch(err){
        if(controller===request&&err.code==='starter_roles_required'){
          showStarterRoles(options);
          return;
        }
        if(controller===request)status.textContent=request.signal.aborted?t('检查超时，请重试','Check timed out. Retry.'):err.message;
      }finally{
        clearTimeout(timer);
        if(controller===request){controller=null;ai.disabled=preview.disabled=false}
      }
    }
    // The shared dialog accepts Enter. Require an intentional click or
    // keyboard activation on the final action when a scope is involved.
    host.onkeydown=e=>{if(e.key==='Enter'&&e.target.tagName!=='BUTTON')e.stopPropagation()};
    goal.oninput=accept.oninput=invalidate;
    preview.onclick=()=>load(plan?.request);
    ai.onclick=()=>load({ai:true,repositoryIds:plan?.request.repositoryIds});
    function changeMode(value){
      squad=value;
      team.setAttribute('aria-pressed',String(squad));
      loop.setAttribute('aria-pressed',String(!squad));
      ok.textContent=squad?t('组队并启动首项','Assemble & start'):t('确认并启动','Confirm and run');
      load();
    }
    loop.onclick=()=>changeMode(false);
    team.onclick=()=>changeMode(true);
    review.onchange=e=>{
      if(!plan)return;
      const el=e.target;
      if(el.matches('[data-agree]')){ok.disabled=!el.checked||!plan.request.digest||!!plan.check.blocker;return}
      const options={...plan.request};
      if(el.matches('[data-mode]')){
        options.generate=el.value==='generate';
        if(!options.generate)options.workflowId=el.value.slice(6);
        return load(options,'[data-mode]');
      }
      if(el.matches('[data-choice]'))return load({...options,[el.dataset.choice]:el.value},`[data-choice="${el.dataset.choice}"]`);
      if(el.matches('[data-repository]')){
        options.repositoryIds=Array.from(review.querySelectorAll('[data-repository]:checked'),x=>x.value);
        return load(options,`[data-repository][value="${CSS.escape(el.value)}"]`);
      }
    };
    review.onclick=e=>{
      if(!plan||!e.target.closest('[data-designer]'))return;
      designer=true;
      cancel.click();
    };
    load();
    return {focus:loop,value:confirmed=>{
      const accepted=confirmed&&plan&&!ok.disabled&&review.querySelector('[data-agree]')?.checked;
      controller?.abort();
      controller=null;
      card.classList.remove('ip-card');
      host.remove();
      ok.disabled=false;
      return accepted||designer?{plan,designer}:null;
    }};
  });
  if(!result)return;
  const {plan,designer}=result;
  if(designer){
    if(state.projectFilter!==issue.projectId)return toast(lfT('请先切换到需求所属项目','Switch to this requirement’s project first'));
    if(plan.draft){
      const draft={...plan.draft,id:uid('sop'),description:[plan.draft.description,plan.request.goal,plan.request.acceptance].join('\n')};
      if(await playWorkflowOnCanvas(draft))closeIssueDrawer();
    }else if(await openSOPDesigner(plan.workflowId)){
      closeIssueDrawer();
      openAIOrchestrator();
    }
    return;
  }
  if(plan.request.squad){
    const body={action:'assemble',revision:plan.squadRevision,plan:{...plan.request,confirmed:true}};
    try{
      const response=await api(`/api/issues/${encodeURIComponent(issue.id)}/squad`,{method:'POST',body:JSON.stringify(body)});
      const failed=response.tasks?.find(x=>x.status==='failed'&&!x.question);
      if(failed)toast(failed.error||lfT('请在小队中查看失败原因','Review the failure in squad chat'));
      closeIssueDrawer();
      location.hash='#/workspace/squad/'+encodeURIComponent(issue.id);
    }catch(err){toast(err.message)}
    return;
  }
  await dispatchIssueById(issue.id,false,plan.workflowId,{plan:{...plan.request,confirmed:true}});
}
