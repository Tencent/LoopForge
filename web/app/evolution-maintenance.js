// The impact scan follows the RSI overview's lifecycle. No independent
// polling, model invocation or workflow execution happens in this panel.
function evoMaintenanceButton(settings, overview) {
  if (!settings) return;
  let button = $('#evoMaintenanceOpen');
  if (!button) {
    button = document.createElement('button');
    button.type = 'button';
    button.id = 'evoMaintenanceOpen';
    button.className = 'kb-btn';
    button.onclick = evoOpenMaintenance;
    settings.before(button);
  }
  const projectId = evoProjectId();
  button.hidden = !overview || !projectId;
  if (button.hidden) {
    button.scan?.abort();
    button.scan = null;
    button.source = null;
    return;
  }
  if (button.source===overview && button.projectId===projectId) return;
  button.source = overview;
  button.projectId = projectId;
  button.scan?.abort();
  const scan = button.scan = new AbortController();
  button.textContent = lfT('流程维护','Maintenance');
  api('/api/evolution/maintenance?'+new URLSearchParams({projectId}), {silent:true,signal:scan.signal})
    .then(index=>{
      if (button.scan===scan && projectId===evoProjectId()) evoMaintenanceCount(button,index);
    }).catch(()=>{}); // The user can always open the panel and retry.
}

function evoMaintenanceCount(button,index) {
  if (!button) return;
  const n = index.items.filter(item=>!item.existingId).length;
  button.textContent = lfT('流程维护','Maintenance')+(n?' · '+n:'');
}

function evoMaintenanceCard(item,i,canSave,canRelease,autoEnabled) {
  const kinds = {benchmark:lfT('反复出现','Recurring'),agent:lfT('角色','Role'),rule:lfT('规则','Rule'),skill:lfT('技能','Skill'),loop:lfT('子流程','Nested LOOP'),mcp:'MCP'};
  const changes = item.impacts.map(change=>`<li><b>${kinds[change.kind]}</b><span>${escapeHTML(change.name)}
    ${change.checks?lfT(` · ${Number(change.checks)} 条验证命令`,` · ${Number(change.checks)} verification commands`):''}
    <small>${lfT('影响','Affects')} ${escapeHTML(change.node)}${change.missing?'':' · '+new Date(change.edited).toLocaleString(lfT('zh-CN','en-US'))}</small></span></li>`);
  const more=changes.length-3;
  const owner = item.ownerGate ? lfT('项目负责人或维护者','Project owner or maintainer') : lfT('执行责任人或维护者','Responsible user or maintainer');
  const graph = (n,e) => lfT(`${n} 个步骤 · ${e} 条连线`,`${n} steps · ${e} edges`);
  const review = item.updatedSteps?.length ? `<p>${lfT('追加验证要求','Add verification to')} · ${item.updatedSteps.map(name=>escapeHTML(name)).join('、')}</p><blockquote>${escapeHTML(item.instructions)}</blockquote>` : '';
  const message = item.blocker || (!canSave ? lfT('请由项目负责人或维护者确认此变更。','Ask a project manager to confirm.') : '');
  let action = message ? `<p class="em-warn">${escapeHTML(message)}</p>` :
    `<label><input type="checkbox">${lfT('我已核对变更范围，保留原流程和运行中的任务。','I reviewed the changes. Keep the source and active runs unchanged.')}</label>
      <button class="kb-btn primary" type="button" data-copy disabled>${lfT('另存为项目草稿','Save project draft')}</button>`;
  if (item.existingId) action = `<button type="button" class="kb-btn" data-open>${lfT('打开已有副本','Open existing copy')}</button>`;
  return `<article data-row="${i}">
    <header><strong>${escapeHTML(item.name)}</strong><span>v${item.version} · r${item.revision}</span></header>
    <ul>${changes.slice(0,3).join('')}</ul>
    ${more>0?`<details class="em-changes"><summary>${lfT(`查看其余 ${more} 项`,`Show ${more} more`)}</summary><ul>${changes.slice(3).join('')}</ul></details>`:''}
    <details><summary>${lfT('核对候选差异','Review changes')}</summary>
      <div class="em-diff"><span>${graph(item.oldNodes,item.oldEdges)}</span><b>→</b><span>${graph(item.oldNodes+1,item.oldEdges+item.newEdges)}</span></div>
      <p>${lfT('在全部入口前增加一次人工复核，需','Add an approval before all entry points by ')}${owner}${lfT('确认后才能开始。原有审批人、分支和打回路径保留。','. Keep existing reviewers, branches and rejection paths.')}</p>
      ${review}
      <p>${lfT('静态检查不执行命令。试用前仍需在隔离环境验证。','Static checks run no commands. Verify in isolation before a trial.')}</p>
      ${action}
      <div role="alert"></div>
    </details>
    ${canRelease?evoFlowSetup(item,autoEnabled):''}
    <footer>${item.blocker?lfT('需处理','Blocked'):item.existingId?lfT('已有副本','Copy saved'):lfT('结构检查通过','Structure checked')}
      <button class="kb-btn quiet" type="button" data-history>${lfT('查看进化记录','View history')}</button></footer>
    </article>`;
}

function evoFlowSetup(item,autoEnabled) {
  if (!item.eligible || item.blocker || !item.updatedSteps?.length) return '';
  return `<details data-flow-setup>
    <summary>${lfT('验证并试用新指引','Verify and try new instructions')}</summary>
    <p>${lfT('仅在下列步骤追加指引，保留原有审批和执行权限。','Append instructions only to these steps. Keep approvals and permissions.')}</p>
    <strong>${item.updatedSteps.map(escapeHTML).join(' · ')}</strong><blockquote>${escapeHTML(item.instructions)}</blockquote>
    <p>${lfT('选取带输出或文件验收规则的版本。每个样本先运行原流程，再运行候选，均为完整隔离回放。两次都会消耗你的模型额度。','Choose a version with output or artifact checks. Each sample runs the original and then the candidate in isolation. Both full replays use your model budget.')}</p>
    ${item.evidenceVersion?`<p>${lfT('已锁定发现问题的评测版本。至少一条样本比本次原流程回放更好，且其余样本没有退化，才可试用。','Using the version that exposed the issue. A trial requires at least one improvement over the fresh control and no regressions.')}</p>`:''}
    <div class="em-bench"><select disabled aria-label="${lfT('评测版本','Benchmark version')}"></select>
      <button type="button" class="kb-btn" data-benchmark>${lfT('管理评测样本','Manage samples')}</button></div>
    <p>${lfT('验证通过后可试用 14 天。20% 的新需求使用新指引，两组各满 5 次再比较。试用失败、返工或验收不通过时自动恢复原流程。','After verification, 20% of new issue runs can try the change for 14 days. Compare at least 5 per group. Failures, rework or failed checks restore the original.')}</p>
    ${autoEnabled?`<label><input type="checkbox" data-auto>${lfT('授权本次验证通过后自动开始试用，试用达标后自动全量发布','Automatically start this trial and roll out if it passes')}</label>`:''}
    <label><input type="checkbox" data-authorize>${lfT('我已核对变更、样本和发布范围，同意回放。','I reviewed the changes, samples and release scope. Authorize replay.')}</label>
    <button type="button" class="kb-btn primary" data-start disabled>${lfT('开始验证','Start verification')}</button>
    <div role="alert"></div>
  </details>`;
}

function evoFlowPair(c,stage) {
  const control = c.baseline || {runId:c.runId};
  const candidate = c.baseline ? c : {};
  function arm(run,label) {
    const measured = typeof run.score === 'number' && (run.checks || run.status);
    const waiting = !run.runId ? lfT('未启动','Not started') : stage==='closed' ? lfT('已停止','Stopped') : lfT('回放中','Replaying');
    const result = measured ? lfT(`验收 ${Number(run.passedChecks)}/${Number(run.checks)} · 评分 ${Number(run.score)}`,
      `Checks ${Number(run.passedChecks)}/${Number(run.checks)} · Score ${Number(run.score)}`) : waiting;
    return `<div><b>${label}</b><span>${result}</span>
      ${measured ? `<small>${lfT('发现','Findings')} ${Number(run.findings||0)} · ${lfT('返工','Rework')} ${Number(run.reworks||0)} · ${lfT('重试','Retries')} ${Number(run.retries||0)}</small>` : ''}
      ${run.runId?`<small>${escapeHTML(run.runId)}</small>`:''}</div>`;
  }
  return `<section class="em-pair"><small>${lfT('原始样本','Source')} · ${escapeHTML(c.sourceId)}</small>
    ${arm(control,lfT('原流程','Original'))}${arm(candidate,lfT('候选','Candidate'))}</section>`;
}

function evoFlowHistory(f,i,canRelease) {
  const states = {queued:lfT('等待回放','Queued'),starting:lfT('准备中','Starting'),checking:lfT('正在验证','Verifying'),
    verified:lfT('验证通过','Verified'),trial:lfT('20% 试用中','20% trial'),ready:lfT('试用通过','Trial passed'),
    released:lfT('全量使用中','Released'),closed:lfT('已停止','Stopped')};
  const next = f.stage==='verified'?'trial':f.stage==='ready'?'release':'';
  const serving = ['trial','ready','released'].includes(f.stage);
  const actions = canRelease && f.stage!=='closed' ? `<footer>
    <button class="kb-btn" type="button" data-action="stop">${serving?lfT('恢复原流程','Restore original'):lfT('停止验证','Stop verification')}</button>
    ${next?`<button type="button" class="kb-btn primary" data-action="${next}">${next==='trial'?lfT('开始 20% 试用','Start 20% trial'):lfT('全量发布','Roll out')}</button>`:''}
    </footer>`:'';
  return `<section class="em-rollout" data-release="${i}">
    <header><strong>${escapeHTML(f.workflowName)}</strong><span>${states[f.stage]||lfT('未知状态','Unknown')}</span></header>
    <p>${escapeHTML(f.reason)}</p>
    <div class="em-stats"><span>${lfT('样本','Samples')} v${Number(f.benchmark)}</span><span>${lfT('回放通过','Passed')} ${f.checks.filter(c=>c.passed).length}/${f.checks.length}</span>
      ${serving?`<span>${lfT('试用','Trial')} ${Number(f.trial.runs)} · ${lfT('对照','Control')} ${Number(f.control.runs)}</span>`:''}
      <span>${f.automatic?lfT('自动推进','Automatic'):lfT('逐步确认','Manual')}</span></div>
    <details><summary>${lfT('查看指引与回放结果','View instructions and replays')}</summary>
      <blockquote>${escapeHTML(f.instructions)}</blockquote>
      ${f.checks.map(c=>f.paired?evoFlowPair(c,f.stage):`<p>${escapeHTML(c.sourceId)} → ${escapeHTML(c.runId||lfT('未启动','Not started'))}${c.checks?' · '+lfT('验收','Checks')+' '+Number(c.passedChecks)+'/'+Number(c.checks):''}</p>`).join('')}
      <small>${escapeHTML(f.id)} · ${new Date(f.changed).toLocaleString()}</small></details>
    ${actions}<div role="alert"></div></section>`;
}

function evoOpenMaintenance() {
  const projectId = evoProjectId();
  if (!projectId) return;
  const seq = evoDrawerOpen(lfT('流程维护','Workflow maintenance'),
    lfT('查看资产变更。可另存带人工复核的草稿，或隔离验证已发布流程的新指引。','Review changes. Save a draft with an approval or verify new instructions on a published workflow.'),
    '<section id="evoMaintenancePanel"></section>', '', {wide:true});
  const host = $('#evoMaintenancePanel');
  if (!host) return;
  let busy = false;
  const active = () => host.isConnected && evoDrawerLive(seq) && projectId===evoProjectId();
  const query = '?'+new URLSearchParams({projectId});
  async function decide(scope,button,item,data) {
    if (!active() || busy) return;
    busy=button.disabled=true;
    const error = scope.querySelector('[role=alert]');
    error.textContent='';
    const control=new AbortController();
    const timer=setTimeout(()=>control.abort(),30000);
    try {
      await api('/api/evolution/maintenance/release'+query,{method:'POST',signal:control.signal,
        body:JSON.stringify({workflowId:item.workflowId,digest:item.digest,confirmed:true,...data})});
    } catch (err) {
      if (active()) error.textContent=control.signal.aborted?lfT('请求超时，请刷新核对状态。','Request timed out. Refresh to check progress.'):err.message;
      return;
    } finally { clearTimeout(timer); busy=button.disabled=false; }
    await refresh();
  }
  function setup(panel,item) {
    const select=panel.querySelector('select'), start=panel.querySelector('[data-start]');
    const confirm=panel.querySelector('[data-authorize]'), auto=panel.querySelector('[data-auto]');
    const error=panel.querySelector('[role=alert]');
    panel.querySelector('[data-benchmark]').onclick=()=>{if(!busy && active()) evoBenchmarkOpen(item.workflowId)};
    let loading=false;
    panel.ontoggle=async()=>{
      if (!panel.open || loading || select.options.length || !active()) return;
      loading=true;
      error.textContent='';
      const control=new AbortController();
      const timer=setTimeout(()=>control.abort(),20000);
      try {
        const index=await api('/api/evolution/benchmarks?'+new URLSearchParams({projectId,workflowId:item.workflowId}),{signal:control.signal});
        if (!active() || !panel.isConnected) return;
        const versions=(index.versions||[]).filter(v=>v.samples>=1 && v.samples<=3 && (!item.evidenceVersion || item.evidenceVersion===v.version));
        if (!versions.length || !index.checks) {
          error.textContent=lfT('请先设置验收规则，并在「管理评测样本」中保存含 1 至 3 条运行的版本。','Set acceptance checks and save a version with 1–3 runs in Manage samples.');
          return;
        }
        for (const v of versions) {
          const count=Number(v.samples);
          const cost=lfT(`${count} 个样本 · ${2*count} 次回放`,`${count} samples · ${2*count} replays`);
          select.append(new Option(`v${v.version} · ${v.name} (${cost})`,v.version));
        }
        select.disabled=false;
        validate();
      } catch(err) { if(active()) error.textContent=err.message; }
      finally { clearTimeout(timer); loading=false; }
    };
    function validate() { start.disabled=!confirm.checked || !select.value; }
    confirm.onchange=validate;
    select.onchange=()=>{confirm.checked=false;validate()};
    if(auto) auto.onchange=select.onchange;
    start.onclick=()=>{
      if (!confirm.checked || !select.value) return;
      return decide(panel,start,item,{action:'start',benchmark:Number(select.value),paired:true,automatic:!!auto?.checked});
    };
  }
  async function refresh() {
    if (busy || !active()) return;
    busy = true;
    host.innerHTML = `<p role="status">${lfT('正在检查依赖变化…','Checking dependencies…')}</p>`;
    let index;
    const control=new AbortController();
    const timer=setTimeout(()=>control.abort(),20000);
    try {
      index = await api('/api/evolution/maintenance'+query,{signal:control.signal});
    } catch (err) {
      if (!active()) return;
      const message=control.signal.aborted ? lfT('检查超时，请重试。','Check timed out. Try again.') : err.message;
      host.innerHTML = `<p role="alert">${escapeHTML(message)}</p><button type="button" class="kb-btn">${lfT('重试','Retry')}</button>`;
      host.querySelector('button').onclick = refresh;
      return;
    } finally { clearTimeout(timer); busy=false; }
    if (!active()) return;
    const button = $('#evoMaintenanceOpen');
    button?.scan?.abort();
    evoMaintenanceCount(button,index);
    const {items,checked,canSave,releases=[],canRelease,autoEnabled} = index;
    const live=new Set(releases.filter(f=>f.stage!=='closed').map(f=>f.workflowId));
    host.innerHTML = `<div class="em-toolbar">${lfT(`已检查 ${checked} 条流程 · ${items.length} 条受影响`,`${checked} checked · ${items.length} affected`)}<button type="button" class="kb-btn">${lfT('刷新','Refresh')}</button></div>`+
      releases.filter(f=>f.stage!=='closed').map(f=>evoFlowHistory(f,releases.indexOf(f),canRelease)).join('')+
      (items.map((item,i)=>evoMaintenanceCard(item,i,canSave,canRelease&&!live.has(item.workflowId),autoEnabled)).join('')||`<p>${checked?lfT('暂无需要复核的变化。这里会检查项目依赖，以及最近一版评测中反复出现的交付问题。','No changes detected in project dependencies or recurring issues in the latest benchmark.'):lfT('请先在项目中创建 LOOP。','Create a project LOOP first.')}</p>`);
    const history=releases.filter(f=>f.stage==='closed');
    if (history.length) host.insertAdjacentHTML('beforeend',`<details><summary>${lfT('最近停止的策略','Recent stopped releases')} · ${history.length}</summary>${history.map(f=>evoFlowHistory(f,releases.indexOf(f),false)).join('')}</details>`);
    host.querySelector('button').onclick = refresh;
    host.querySelectorAll('[data-release]').forEach(scope=>{
      const f=releases[Number(scope.dataset.release)];
      scope.querySelectorAll('[data-action]').forEach(button=>{
        button.onclick=async()=>{
          if (!active() || busy) return;
          const action=button.dataset.action;
          const message=action==='stop'?lfT('停止本次验证或发布？新需求使用原流程，已开始的业务运行不变。','Stop verification or release? New issues use the original. Existing business runs keep their version.'):
            action==='trial'?lfT('让 20% 的新需求试用新指引？','Try new instructions on 20% of new issue runs?'):lfT('让所有符合条件的新需求使用新指引？','Use new instructions for all eligible new issue runs?');
          const confirmed=await afConfirm({title:f.workflowName,message,confirmText:button.textContent,danger:action==='stop'});
          if (confirmed && scope.isConnected) await decide(scope,button,f,{action,releaseId:f.id,revision:f.revision});
        };
      });
    });
    host.querySelectorAll('article[data-row]').forEach((card,i)=>{
      const item = items[i];
      const panel=card.querySelector('[data-flow-setup]');
      if (panel) setup(panel,item);
      card.querySelector('[data-history]').onclick=()=>{if(!busy){evoDrawerClose();evoOpenSOP(item.workflowId,'change')}};
      const open = card.querySelector('[data-open]');
      if (open) open.onclick=()=>{if(!busy){evoDrawerClose();openSOPDesigner(item.existingId)}};
      const copy = card.querySelector('[data-copy]');
      if (!copy) return;
      const check = card.querySelector('input');
      check.onchange=()=>copy.disabled=!check.checked;
      copy.onclick=async()=>{
        if (busy || !check.checked || !active()) return;
        busy=true;
        copy.disabled=check.disabled=true;
        copy.textContent = lfT('再次检查…','Rechecking…');
        const error = card.querySelector('[role=alert]');
        error.textContent='';
        const control = new AbortController();
        const timer = setTimeout(()=>control.abort(),30000);
        try {
          const {draft} = await api('/api/evolution/maintenance/draft'+query,{method:'POST',signal:control.signal,
            body:JSON.stringify({workflowId:item.workflowId,digest:item.digest,confirmed:true})});
          if (!active()) return;
          if (draft.projectId!==projectId || draft.id===item.workflowId || draft.status!=='draft' || draft.revision || draft.shared)
            throw new Error(lfT('副本信息不一致，已停止。','Invalid draft. Save cancelled.'));
          const saved = await api('/api/workflows',{method:'PUT',signal:control.signal,body:JSON.stringify(draft)});
          if (!active()) return;
          state.data.workflows = [...(state.data.workflows||[]).filter(w=>w.id!==saved.id),saved];
          evoDrawerClose();
          await openSOPDesigner(saved.id);
        } catch (err) {
          if (active()) error.textContent=control.signal.aborted?lfT('请求超时，请刷新检查是否已保存。','Request timed out. Refresh to check the draft.'):err.message;
        } finally {
          clearTimeout(timer);
          busy=false;
          copy.textContent=lfT('另存为项目草稿','Save project draft');
          check.disabled=copy.disabled=false;
        }
      };
    });
  }
  refresh();
}
