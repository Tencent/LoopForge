// The server owns eligibility (including machine ownership and the frozen
// review path). Never infer permission or pick a target node in the browser.
const workspaceHandoffBusy=new Set();
function workspaceHandoffTitle(t){
  return Date.parse(t.until)>Date.now()?lfT('人工接管中','Manual control'):lfT('保护已过期','Protection expired');
}
function workspaceHandoffSlot(run){
  if(!run?.revision||!['running','waiting'].includes(run.status)||run.cancelRequested||run.executionContext?.parentRunId||
      run.workflowSnapshot?.sandboxSnapshot?.profile?.driver==='docker')return '';
  const active=Object.entries(run.nodes||{}).filter(([,n])=>n?.status==='running');
  const [nodeId,n]=active[0]||[];
  const stamp=run.status==='running'?JSON.stringify([nodeId,n?.attempt||0,n?.reworkCount||0]):'';
  return `<span class="workspace-handoff-actions" hidden data-workspace-plan="${escapeHTML(run.id)}" data-revision="${Number(run.revision)}" data-active="${escapeHTML(stamp)}"></span>`;
}
function sameHandoffStep(slot,plan){
  return !!slot.dataset.active&&plan?.actions?.includes('pause_claim')&&
    slot.dataset.active===JSON.stringify([plan.nodeId,plan.attempt,plan.reworkCount]);
}
function workspaceHandoffPanel(run){
  const t=run.workspaceTakeover,until=new Date(t.until).toLocaleString();
  return `<section class="approval-callout workspace-handoff">
    <div class="callout-title-row"><b data-handoff-title>${workspaceHandoffTitle(t)}</b><span data-i18n-data>${escapeHTML(t.ownerName)}</span></div>
    <p class="callout-text" data-i18n-data><span data-handoff-machine></span>${lfT('保护截止：','Protected until: ')}${escapeHTML(until)}<br>${lfT('交还前不能审批。保护到期后可保存快照并回收，不会自动继续。','Approval is blocked until handback. Expiry permits archiving and reclamation, not automatic execution.')}</p>
    ${workspaceHandoffSlot(run)}
  </section>`;
}
function workspaceHandoffLabels(){
  return {
    pause_claim:lfT('暂停并接管','Pause and take control'),
    claim:lfT('人工接管','Take control'), renew:lfT('延长保护','Renew protection'),
    copy:lfT('复制工作区路径','Copy workspace path'), review:lfT('交还并重新评审','Hand back for review'),
    develop:lfT('交还并继续开发','Hand back for development'), resume:lfT('交还并继续执行','Hand back and resume'),
    return:lfT('未改动，仅交还','Return unchanged'),
    cancel:lfT('结束接管并取消运行','End takeover and cancel run')
  };
}
function renderWorkspaceHandoffActions(slot,plan,taken){
  const actions=plan?.actions||[],labels=workspaceHandoffLabels();
  slot.replaceChildren();
  slot.hidden=!actions.length;
  if(!actions.length)return;
  if(taken)labels.claim=lfT('重新接管','Take control again');
  const choices={
    review:['review',lfT('检查已保存的代码，不自动返工','Review saved changes without automatic rework.')],
    resume:['play',lfT('保留已保存的修改，从暂停的步骤继续','Keep saved edits and resume the paused step.')],
    develop:['edit',lfT('保留你的修改，AI 继续开发、自测和复审','Keep your edits. AI continues development, testing and review.')],
    return:['undo',lfT('仅解除保护，仍停在当前步骤','Release protection and stay at this step.')]
  };
  const hints={
    claim:lfT('保护工作区 8 小时，交还前无法审批','Protect the workspace for 8 hours. Approval waits for handback.'),
    pause_claim:lfT('中断当前步骤，等待执行机器停止后再编辑','Interrupt this step. Wait for the machine to stop before editing.'),
    copy:lfT('在执行机器上用编辑器打开此目录','Open this directory in an editor on the execution machine.'),
    renew:lfT('从现在起保护 8 小时，不在原截止时间上累加','Protect for 8 hours from now, not from the previous expiry.')
  };
  function button(action){
    const b=document.createElement('button');
    b.type='button';
    b.dataset.handoff=action;
    if(choices[action]){
      const [icon,hint]=choices[action];
      b.className='approval-step-choice';
      b.innerHTML=approvalStepContent(icon,labels[action],hint);
    }else{
      b.className='button small '+(action==='cancel'?'danger-outline':'ghost');
      b.textContent=labels[action];
      if(hints[action])b.title=hints[action];
    }
    b.onclick=()=>executeWorkspaceHandoff(slot,action,labels[action],plan);
    return b;
  }
  const handback=Object.keys(choices).filter(action=>actions.includes(action));
  if(handback.length){
    const group=document.createElement('span');
    group.className='workspace-handoff-choices';
    group.setAttribute('role','group');
    group.setAttribute('aria-label',lfT('交还工作区','Hand back workspace'));
    group.append(...handback.map(button));
    slot.appendChild(group);
  }
  for(const action of ['claim','pause_claim'])if(actions.includes(action))slot.appendChild(button(action));
  // Copy uses the same native-path eligibility as renewal, not the admin's
  // emergency cancellation permission.
  if(actions.includes('renew'))slot.append(button('copy'),button('renew'));
  if(actions.includes('cancel'))slot.appendChild(button('cancel'));
  window.AgentFlowHarnessIcons?.hydrate?.(slot);
}
function bindWorkspaceHandoffs(root){
  root.querySelectorAll('[data-workspace-plan]').forEach(slot=>{
    if(slot.dataset.bound)return;
    slot.dataset.bound='1';
    void loadWorkspaceHandoff(slot);
  });
}
async function loadWorkspaceHandoff(slot){
  const id=slot.dataset.workspacePlan;
  try{
    const control=await api('/api/runs/'+encodeURIComponent(id)+'/control',{silent:true});
    if(!slot.isConnected||control.revision!==Number(slot.dataset.revision)&&!sameHandoffStep(slot,control.workspaceHandoff))return;
    const t=control.workspaceTakeover;
    if(t){
      const title=slot.closest('.workspace-handoff')?.querySelector('[data-handoff-title]');
      if(title)title.textContent=workspaceHandoffTitle(t);
      const delay=Date.parse(t.until)-Date.now();
      if(delay>0){
        // Avoid retaining an obsolete run view on every redraw.
        const ref=new WeakRef(slot);
        setTimeout(()=>{const current=ref.deref();if(current?.isConnected)void loadWorkspaceHandoff(current)},Math.min(delay+500,8*3600000));
      }
    }
    const plan=control.workspaceHandoff;
    const machine=slot.closest('.workspace-handoff')?.querySelector('[data-handoff-machine]');
    if(machine&&plan?.machineName)machine.textContent=plan.machineName+' · ';
    renderWorkspaceHandoffActions(slot,plan,t);
  }catch(e){
    if(slot.closest('.workspace-handoff')){
      slot.hidden=false;
      slot.textContent=lfT('无法读取接管操作，请刷新重试。','Could not load handback actions. Refresh to retry.');
    }
  }
}
async function executeWorkspaceHandoff(slot,action,title,plan){
  const id=slot.dataset.workspacePlan;
  let revision=Number(slot.dataset.revision);
  if(workspaceHandoffBusy.has(id))return;
  workspaceHandoffBusy.add(id);
  let sent=false,accepted=false;
  const endpoint='/api/runs/'+encodeURIComponent(id)+'/workspace';
  try{
    if(action==='copy'){
      const info=await api(endpoint,{silent:true});
      if(!info.available||!info.location?.hostPath)throw new Error(lfT('当前无可用本机路径，请检查执行机器和工作区。','Workspace path unavailable. Check the execution machine.'));
      return await copyText(info.location.hostPath,lfT('工作区路径已复制','Workspace path copied'));
    }
    const messages={
      pause_claim:lfT('中断当前开发或测试步骤，等待执行机器停止后保护工作区 8 小时。请看到接管成功后再编辑。','Interrupt the current development or test step and protect the workspace for 8 hours once execution stops. Wait for confirmation before editing.'),
      claim:lfT('如有需要将先恢复快照。接管后保护 8 小时，旧审批卡片失效。请在执行机器打开原目录，不要切换分支或推送。','Restore the snapshot if needed and protect this checkout for 8 hours. Old approval cards expire. Open the original folder on the execution machine; do not switch branches or push.'),
      renew:lfT('保护截止时间将设为从现在起 8 小时，不在原截止时间上累加。','Reset protection to 8 hours from now, not from the previous expiry.'),
      review:lfT('请先保存文件并停止外部编辑。只评审当前代码，发现问题时等你决定，不自动返工。','Save files and stop external edits. Only rerun the review. Findings wait for your decision without automatic rework.'),
      develop:lfT('请先保存文件并停止外部编辑。AI 会保留你的修改，按要求继续开发和自测。复审可按流程自动返工，完成后仍需人工验收，不直接推送。','Save files and stop external edits. AI keeps your edits, continues development and tests. Review may trigger rework. Human approval is still required before push.'),
      resume:lfT('请先保存并停止外部编辑。若工作区有修改，将在新会话中重新读取代码，再继续原步骤。','Stop editing and save. If files changed, a new session will read the workspace before continuing.'),
      cancel:lfT('仅在无法正常交还或不再继续时使用。将取消本次运行并释放名额，不执行后续步骤。','For recovery or stopping only. This cancels the run and releases its slot without running later steps.'),
      return:lfT('请先停止外部编辑。工作区未变化时解除保护，不启动任何步骤。若检测到改动，仍由你接管。','Stop external edits. Release protection without starting a step. If changes are detected, you stay in control.')
    };
    const opts={title,message:messages[action],confirmText:title};
    let context='';
    if(['develop','review','resume'].includes(action)){
      const develop=action==='develop',resume=action==='resume';
      const note=await approvalStepPrompt({...opts,runId:id,required:develop,
        steps:resume?[plan.nodeId]:[develop&&plan.targets?.editId,plan.targets?.reviewId,plan.nodeId],
        confirmText:resume?lfT('交还并继续','Hand back and resume'):develop?lfT('交还并开始修改','Hand back and edit'):lfT('交还并开始评审','Hand back and review'),
        ...(resume?{icon:'play',label:lfT('补充说明（选填）','Notes (optional)'),
          placeholder:lfT('可以说明接管期间已完成的修改','Describe any changes you made.')}:{})
      });
      if(note==null)return;
      context=note;
    }else if(action==='cancel'){
      if(!await afConfirm({...opts,confirmText:lfT('继续确认','Continue'),danger:true}))return;
      if(!await afConfirm({title:lfT('确认取消这次运行？','Cancel this run?'),danger:true,
        message:lfT('保留已有快照和剩余文件，不会创建新备份。请先自行保存重要修改。','Existing snapshots and files are kept. No new backup will be created. Save any important changes first.'),
        confirmText:lfT('确认取消运行','Cancel run')}))return;
    }else if(!await afConfirm(opts))return;
    // Telemetry changes the run revision while the agent is working. Rebind
    // only to the exact same running step and attempt, never to a later one.
    if(action==='pause_claim'){
      const latest=await api('/api/runs/'+encodeURIComponent(id)+'/control',{silent:true});
      if(!sameHandoffStep(slot,latest.workspaceHandoff))throw new Error(lfT('当前步骤已更新，请重新确认','Step changed. Confirm again.'));
      revision=latest.revision;
    }else if(!slot.isConnected)throw new Error(lfT('运行状态已更新，请重新确认','Run updated. Confirm again.'));
    sent=true;
    slot.querySelectorAll('button').forEach(b=>{b.disabled=true});
    const progress=document.createElement('span');
    progress.setAttribute('role','status');
    progress.textContent=lfT('正在检查工作区…','Checking workspace…');
    slot.appendChild(progress);
    try{
      await api(endpoint+'/handoff',{method:'POST',body:JSON.stringify({action,revision,confirm:true,context,confirmCancel:action==='cancel'?true:undefined})});
      accepted=true;
    }finally{progress.remove()}
    toast(lfT('操作成功：','Completed: ')+title,'ok');
  }catch(err){toast(err.message,'err')}
  finally{
    if(sent){
      try{
        await syncRunControlState(id);
        if(state.page==='approvals'||document.querySelector('#approvalsView.active'))await renderApprovals(true);
      }catch{
        toast(accepted?lfT('操作已完成，请刷新状态','Completed. Refresh the run.'):lfT('请刷新核实运行状态','Refresh to check the run.'),'err');
      }
    }
    workspaceHandoffBusy.delete(id);
    if(!accepted)slot.querySelectorAll('button').forEach(b=>{b.disabled=false});
  }
}
