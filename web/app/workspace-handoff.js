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
    const actions=plan?.actions||[],labels=workspaceHandoffLabels();
    slot.replaceChildren();
    slot.hidden=!actions.length;
    const ordered=actions.includes('renew')?['review','resume','develop','return','copy','renew','cancel']:['claim','pause_claim','cancel'];
    for(const action of ordered){
      if(action!=='copy'&&!actions.includes(action))continue;
      const button=document.createElement('button');
      button.type='button';
      button.className='button small '+(action==='cancel'?'danger-outline':['review','resume'].includes(action)?'primary':'ghost');
      button.dataset.handoff=action;
      button.textContent=labels[action];
      button.onclick=()=>executeWorkspaceHandoff(slot,action,labels[action]);
      slot.appendChild(button);
    }
  }catch(e){
    if(slot.closest('.workspace-handoff')){
      slot.hidden=false;
      slot.textContent=lfT('无法读取接管操作，请刷新重试。','Could not load handback actions. Refresh to retry.');
    }
  }
}
async function executeWorkspaceHandoff(slot,action,title){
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
      renew:lfT('将工作区保护时间重新设为从现在起 8 小时。','Protect this workspace for another 8 hours from now.'),
      review:lfT('请先保存文件并停止外部编辑。仅重跑评审，发现问题时停下等你决定，不自动返工。','Save files and stop external edits. Only rerun the review. Findings wait for your decision without automatic rework.'),
      develop:lfT('请先保存并停止外部编辑。保留当前工作区，按要求继续开发和复审，完成后仍需人工验收。','Save files and stop external edits. Continue development and review in place. Human approval is still required.'),
      resume:lfT('请先保存并停止外部编辑。若工作区有修改，将在新会话中重新读取代码，再继续原步骤。','Stop editing and save. If files changed, a new session will read the workspace before continuing.'),
      cancel:lfT('仅在无法正常交还或不再继续时使用。将取消本次运行并释放名额，不执行后续步骤。','For recovery or stopping only. This cancels the run and releases its slot without running later steps.'),
      return:lfT('请先停止外部编辑。工作区未变化时解除保护，仍停留在当前步骤。','Stop external edits. Release protection only if the workspace is unchanged, without continuing the run.')
    };
    const opts={title,message:messages[action],confirmText:title};
    let context='';
    if(['develop','review','resume'].includes(action)){
      const note=await afPrompt({...opts,multiline:true,label:action==='develop'?lfT('开发要求（必填）','Instructions (required)'):lfT('补充说明（可选）','Notes (optional)')});
      if(note==null)return;
      context=note.trim();
      if(action==='develop'&&!context)throw new Error(lfT('请填写开发要求','Enter development instructions'));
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
