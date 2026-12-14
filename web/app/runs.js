function bindSquadForm(){
  const modal=$('#squadModal'),form=$('#squadForm'),project=$('#squadProject'),roster=$('#squadMembers');
  const first=$('#squadFirst'),submit=$('#startAgentSquad'),hint=$('#squadHint');
  const options=items=>items.map(item=>new Option(item.name||item.id,item.id));
  const selected=()=>Array.from(roster.querySelectorAll('input:checked'),input=>({id:input.value,name:input.parentElement.textContent}));
  function updateMembers(){
    const members=selected(),previous=first.value;
    first.replaceChildren(...options(members));
    if(members.some(m=>m.id===previous))first.value=previous;
    submit.disabled=members.length<2||members.length>12;
    hint.textContent=submit.disabled?'请选择 2 至 12 位成员。':'每轮由当前成员选择下一位成员，目标达成即可结束。';
  }
  function updateProject(){
    const visible=item=>item.projectId===project.value||item.shared;
    const roles=(state.data.agents||[]).filter(role=>role.projectId&&visible(role));
    roster.replaceChildren(...roles.map(role=>{
      const label=document.createElement('label'),input=document.createElement('input');
      input.type='checkbox';input.value=role.id;
      label.append(input,document.createTextNode(role.name||role.id));
      return label;
    }));
    const sandboxes=(state.data.sandboxes||[]).filter(box=>!box.projectId||visible(box));
    $('#squadSandbox').replaceChildren(new Option(lfT('自动选择','Auto select'),''),...options(sandboxes));
    updateMembers();
    if(roles.length<2)hint.textContent='请先在角色定义中创建或共享至少两个项目角色。';
  }
  $('#openAgentSquad').onclick=()=>{
    form.reset();
    project.replaceChildren(...options(state.data.projects||[]));
    if(state.projectFilter)project.value=state.projectFilter;
    updateProject();
    modal.classList.add('open');
    $('#squadGoal').focus();
  };
  function close(){modal.classList.remove('open');$('#openAgentSquad').focus()}
  modal.querySelector('.modal-close').onclick=close;
  modal.addEventListener('keydown',event=>{if(event.key==='Escape')close()});
  project.onchange=updateProject;
  roster.onchange=updateMembers;
  form.onsubmit=async event=>{
    event.preventDefault();
    if(submit.disabled||form.getAttribute('aria-busy')==='true')return;
    const opening=first.value;
    const memberIds=[opening,...selected().map(member=>member.id).filter(id=>id!==opening)];
    const payload={projectId:project.value,input:$('#squadGoal').value.trim(),squad:{memberIds,maxTurns:Number($('#squadLimit').value),sandboxProfileId:$('#squadSandbox').value}};
    if(!payload.input){hint.textContent='请填写小队目标。';return}
    form.setAttribute('aria-busy','true');submit.disabled=true;
    try{
      const run=await api('/api/runs',{method:'POST',body:JSON.stringify(payload)});
      close();
      state.data.runs=sortRunsDescending([run,...(state.data.runs||[]).filter(item=>item.id!==run.id)]);
      showRunDetail(run.id);
    }catch(err){hint.textContent=err.message}
    finally{form.removeAttribute('aria-busy');submit.disabled=selected().length<2||selected().length>12}
  };
}

function squadHistorySignature(run){
  return run.workflowSnapshot.nodes.map(node=>{
    const turn=run.nodes?.[node.id];
    return [node.id,turn?.attempt,turn?.status,turn?.squadDecision?.action].join('/');
  }).join('|');
}

function squadHistoryHTML(run){
  const wf=run.workflowSnapshot;
  if(!wf?.squad)return '';
  const rows=(wf.nodes||[]).map(node=>{
    const turn=run.nodes?.[node.id],decision=turn?.squadDecision;
    const next=wf.squad.members.find(m=>m.id===decision?.to);
    const limitReached=decision?.action==='handoff'&&turn?.status==='failed'&&wf.nodes.length>=wf.squad.maxTurns&&wf.nodes[wf.nodes.length-1].id===node.id;
    // Role names, turn names and the agent's summary are user data. A name can
    // equal a dictionary key ("代码审查员"), which data-i18n-data still
    // translates as a whole string, so skip them like other user-named items.
    const who=name=>`<span data-i18n-skip>${escapeHTML(name)}</span>`;
    const action=limitReached?escapeHTML(lfT('轮次已用尽，未交给 ','Turn limit reached; no handoff to '))+who(next?.name||decision.to):next?escapeHTML(lfT('交给 ','Handoff to '))+who(next.name):escapeHTML(({finish:lfT('提交交付结果','Submitted result'),blocked:lfT('受阻','Blocked')})[decision?.action]||statusText(turn?.status)||'待执行');
    return `<li><strong data-i18n-skip>${escapeHTML(node.name)}</strong> · ${action}${decision?.summary?`<p data-i18n-skip>${escapeHTML(decision.summary)}</p>`:''}</li>`;
  });
  return `<section class="squad-history"><h3>${lfT('小队交接','Squad handoffs')} · ${wf.nodes.length}/${wf.squad.maxTurns} ${lfT('轮','turns')}</h3><ol>${rows.join('')}</ol></section>`;
}

async function startRun(){
  const button=$('#confirmRun');
  const workflowId=$('#runWorkflowChoice').value,projectId=state.runModalProjectId,repositoryId=$('#runRepositoryChoice').value;
  if(!workflowId)return toast('暂无可运行 LOOP');
  if(button.disabled||button.getAttribute('aria-busy')==='true')return;
  button.disabled=true;
  button.setAttribute('aria-busy','true');
  button.textContent='正在启动…';
  try{
    button.textContent=sopSandboxPendingText(workflowId)||'正在启动…';
    const payload={workflowId,input:$('#runInput').value.trim(),projectId,repositoryId};
    if(Array.isArray(state.runModalKnowledgeRefs))payload.knowledgeRefs=state.runModalKnowledgeRefs;
    const run=await api('/api/runs',{method:'POST',body:JSON.stringify(payload)});
    state.runModalKnowledgeRefs=null;
    state.activeRun=run;state.selectedRun=run.id;state.selectedRunNode=null;
    if(run?.id){
      if(!state.data.runs)state.data.runs=[];
      const existing=state.data.runs.findIndex(x=>x.id===run.id);
      if(existing>=0)state.data.runs[existing]={...state.data.runs[existing],...run};
      else state.data.runs=sortRunsDescending([run,...state.data.runs]);
    }
    $('#runModal').classList.remove('open');
    $('#runInput').value='';
    switchView('runs');
    showRunDetail(run.id);
    toast(run.status==='queued'?'已进入项目排队，获得名额后自动启动':'流水线已开始，实时事件流已连接');
  }catch(e){
    toast(e.message);
  }finally{
    button.removeAttribute('aria-busy');
    button.textContent='开始运行';
    if($('#runModal').classList.contains('open'))syncRunModalPreflight();
  }
}
function stopLiveRun(){
  if(state.runStream){state.runStream.close();state.runStream=null}
  clearInterval(state.poll);state.poll=null;state.finishedPollRunId=null;
}
function runDetailIsOpen(id){
  return state.selectedRun===id&&state.activeRun?.id===id&&activeViewName()==='runs'&&!$('#runsDetailSection')?.hidden;
}
function watchFinishedRun(id){
  if(state.finishedPollRunId===id&&state.poll)return;
  // The child-run recovery watcher already reads a failed parent on a backing-off
  // cadence; a second every-4s finished poll here would defeat that backoff.
  if(state.childRunWatch===id&&state.childRunWatchMode==='recovery')return;
  stopLiveRun();
  if(runDetailIsOpen(id))startPollingFallback(id,{finished:true});
}
function mergeSeqItems(prev, incoming, seqOf){
  const bySeq=new Map();
  for(const item of prev||[]){const seq=Number(seqOf(item)||0);if(seq)bySeq.set(seq,item)}
  for(const item of incoming||[]){const seq=Number(seqOf(item)||0);if(seq)bySeq.set(seq,item);else bySeq.set(Symbol(),item)}
  return [...bySeq.values()].sort((a,b)=>Number(seqOf(a)||0)-Number(seqOf(b)||0));
}
function mergeLiveRun(id,incoming,payload){
  const old=state.activeRun?.id===id?state.activeRun:null,byId=new Map((old?.telemetry||[]).map(e=>[e.id,e]));
  for(const e of payload?.telemetryDelta||[])byId.set(e.id,e);
  if(state.runLogs?.runId===id){
    const nodeId=state.runLogs.nodeId;
    const extra=(payload?.logDelta||[]).filter(l=>l&&(!nodeId||l.context?.nodeId===nodeId));
    if(extra.length){
      state.runLogs.items=mergeSeqItems(state.runLogs.items, extra, l=>l.sequence);
      state.runLogs.maxSeq=Math.max(state.runLogs.maxSeq||0,...extra.map(l=>Number(l.sequence||0)));
      state.runLogs.loaded=true;
    }
  }
  if(state.runTelemetry?.runId===id){
    const nodeId=state.runTelemetry.nodeId;
    const extra=(payload?.telemetryDelta||[]).filter(e=>e&&(!nodeId||e.nodeId===nodeId)&&matchTelemetryAdapter(e,state.runTelemetryAdapter||'live'));
    if(extra.length){
      state.runTelemetry.items=mergeSeqItems(state.runTelemetry.items, extra, e=>e.sequence);
      state.runTelemetry.maxSeq=Math.max(state.runTelemetry.maxSeq||0,...extra.map(e=>Number(e.sequence||0)));
      state.runTelemetry.loaded=true;
    }
  }
  const telemetry=[...byId.values()].sort((a,b)=>a.sequence-b.sequence);
  const squad=incoming.workflowSnapshot?.squad;
  const nodes=squad?{}:{...(old?.nodes||{})};
  for(const [k,n] of Object.entries(incoming.nodes||{})){
    if(squad){nodes[k]=n;continue}
    const prev=nodes[k]||{};
    const newAttempt=(n.attempt!=null&&prev.attempt!=null&&n.attempt!==prev.attempt)||
      (n.reworkCount!=null&&prev.reworkCount!=null&&n.reworkCount!==prev.reworkCount);
    const priorResult=newAttempt?{}:prev;
    nodes[k]={...prev,...n,output:n.output||priorResult.output,outputTail:n.outputTail||(n.output?undefined:priorResult.outputTail),error:n.error||priorResult.error,
      recoveryState:n.recoveryState||(n.status===prev.status?priorResult.recoveryState:undefined),
      failureKind:n.recoveryState?n.failureKind:n.failureKind||(!n.error||n.error===prev.error?priorResult.failureKind:undefined),feedback:n.feedback||prev.feedback};
  }
  return {...(old||{}),...incoming,pauseRequested:Boolean(incoming.pauseRequested),cancelRequested:Boolean(incoming.cancelRequested),workflowSnapshot:(squad?incoming.workflowSnapshot:old?.workflowSnapshot?.id?old.workflowSnapshot:incoming.workflowSnapshot),telemetry,nodes};
}
function applyRunPayload(run,{list=true}={}){
  if(typeof syncChildRunCache==='function')syncChildRunCache(run);
  if(state.selectedRun&&run?.id!==state.selectedRun)return;
  const previousRunner=state.activeRun?.executionContext?.executionRunnerId;
  state.activeRun=run;state.selectedRun=run.id;
  const i=(state.data.runs||[]).findIndex(x=>x.id===run.id);
  if(i>=0)state.data.runs[i]={...state.data.runs[i],...run,telemetry:undefined,logs:undefined};
  else if(run?.id){
    if(!state.data.runs)state.data.runs=[];
    state.data.runs=sortRunsDescending([{...run,telemetry:undefined,logs:undefined},...state.data.runs]);
  }
  if(list)renderRuns();
  if(shouldPatchRunLive(run))patchRunLive(run);else renderRunDetail(run);
  const ec=run.executionContext;
  if(ec?.executionPool==='project-auto'&&run.concurrencyExempt&&ec.executionRunnerId&&ec.executionRunnerId!==previousRunner&&
     !state.runMachineMetadata?.runners.some(machine=>machine.id===ec.executionRunnerId)){
    void loadRunMachineMetadata(run).then(()=>{
      const current=state.activeRun;
      if(current?.id!==run.id||current.executionContext?.executionRunnerId!==ec.executionRunnerId)return;
      const chip=$('#runDetail [data-run-execution-chip]');
      if(chip)chip.outerHTML=runExecutionChipHTML(current);
    });
  }
}
function startLiveRun(id){
  stopLiveRun();
  const previous=state.activeRun?.id===id?state.activeRun:null;
  const after=previous?.telemetrySequence||state.runTelemetry?.maxSeq||0;
  const logsAfter=state.runLogs?.runId===id?(state.runLogs.maxSeq||0):0;
  const stream=new EventSource(`/api/runs/${encodeURIComponent(id)}/stream?after=${after}&logsAfter=${logsAfter}`);
  state.runStream=stream;
  stream.addEventListener('run',event=>{
    if(state.runStream!==stream)return;
    const payload=JSON.parse(event.data),run=mergeLiveRun(id,payload.run,payload);
    patchCachedRun(id,run);
    if(state.selectedRun===id){
      applyRunPayload(run,{list:false});
      const list=$('#runList')?.querySelector(`[data-id="${CSS.escape(id)}"]`);
      if(list){
        const st=list.querySelector('.hui-badge');
        if(st){st.outerHTML=runStatusBadgeHTML(run);hydrateRunIcons(list)}
        const p=runProgress(run),bar=list.querySelector('.run-progress i');
        if(bar){bar.style.width=p.pct+'%';bar.parentElement.className=`run-progress tone-${runStatusTone(run)}`}
        const text=list.querySelector('.run-progress-text');
        if(text)text.textContent=`${p.done}/${p.total}`;
      }
    }
    if(state.drawerOpen&&state.issueDetailData?.run?.id===id){
      state.issueDetailData.run=run;
      if(state.issueDetailTab!=='clarify'||!issueClarifying(state.issueDetailData.issue?.id))renderIssueDetailTab();
    }
    if(['succeeded','failed','cancelled'].includes(normalizeRunStatus(run.status))){watchFinishedRun(id);refreshWorkflowMetrics();renderRuns()}
  });
  stream.onerror=()=>{stream.close();if(state.runStream!==stream)return;state.runStream=null;startPollingFallback(id)}
}
async function refreshRunPagesDelta(id){
  const pg=state.activeRun?.id===id?runObservationTarget(state.activeRun):{runId:id,nodeId:state.selectedRunNode||''};
  id=pg.runId;
  const nodeId=pg.nodeId,jobs=[];
  const logs=state.runLogs;
  if(logs?.runId===id&&logs.nodeId===nodeId&&logs.loaded){
    const params=new URLSearchParams({limit:'100',after:String(logs.maxSeq||0)});if(nodeId)params.set('nodeId',nodeId);
    jobs.push(api(`/api/runs/${encodeURIComponent(id)}/logs?${params}`,{silent:true}).then(data=>{
      const incoming=data.logs||[];
      if(state.runLogs!==logs||!incoming.length)return;
      logs.items=mergeSeqItems(logs.items,incoming,l=>l.sequence);
      logs.maxSeq=Math.max(logs.maxSeq||0,...incoming.map(l=>Number(l.sequence||0)));
    }));
  }
  const adapter=state.runTelemetryAdapter||'live';
  const telemetry=state.runTelemetry;
  if(telemetry?.runId===id&&telemetry.nodeId===nodeId&&telemetry.adapter===adapter&&telemetry.loaded){
    const params=new URLSearchParams({limit:'100',adapter,after:String(telemetry.maxSeq||0)});if(nodeId)params.set('nodeId',nodeId);
    jobs.push(api(`/api/runs/${encodeURIComponent(id)}/telemetry?${params}`,{silent:true}).then(data=>{
      const incoming=data.events||[];
      if(state.runTelemetry!==telemetry||!incoming.length)return;
      telemetry.items=mergeSeqItems(telemetry.items,incoming,e=>e.sequence);
      telemetry.maxSeq=Math.max(telemetry.maxSeq||0,...incoming.map(e=>Number(e.sequence||0)));
    }));
  }
  if(!jobs.length)return;
  await Promise.all(jobs);
  const active=state.activeRun;
  const host=$('#runDetail');
  if(active&&host?.dataset.runId===active.id){
    const target=runObservationTarget(active);
    if(target.runId===id&&target.nodeId===nodeId)patchRunObservations(active,host);
  }
}
function startPollingFallback(id,{finished=false}={}){
  clearInterval(state.poll);
  let busy=false;
  const relevant=()=>finished?runDetailIsOpen(id):state.selectedRun===id||(state.drawerOpen&&state.issueDetailData?.run?.id===id);
  const stop=()=>{
    clearInterval(timer);
    if(state.poll===timer){state.poll=null;state.finishedPollRunId=null}
  };
  const tick=async()=>{
    if(state.poll!==timer||busy)return;
    if(!relevant()){stop();return}
    busy=true;
    try{
      const run=await api(`/api/runs/${encodeURIComponent(id)}`,{silent:true});
      if(state.poll!==timer||!relevant())return;
      const current=state.activeRun;
      if(finished&&current?.id===id){
        if(Number(current.revision||0)>Number(run.revision||0))return;
        if(current.revision===run.revision&&current.status===run.status&&current.updatedAt===run.updatedAt)return;
      }
      patchCachedRun(id,run);
      if(state.selectedRun===id){
        applyRunPayload(run,{list:false});
        if(finished&&['queued','running','waiting'].includes(run.status)){startLiveRun(id);return}
        await refreshRunPagesDelta(id);
      }
      if(state.drawerOpen&&state.issueDetailData?.run?.id===id)renderIssueDetailTab();
      if(!finished&&['succeeded','failed','cancelled'].includes(normalizeRunStatus(run.status))){
        stop();
        if(state.activeRun?.id===id&&state.selectedRun===id)watchFinishedRun(id);
        renderRuns();
      }
    }catch(error){
      if(finished&&error.status===404&&state.poll===timer&&relevant()){
        state.data.runs=(state.data.runs||[]).filter(run=>run.id!==id);
        showRunList();
      }
    }finally{busy=false}
  };
  const timer=setInterval(tick,4000);
  state.poll=timer;state.finishedPollRunId=finished?id:null;
  if(!finished)tick();
}
function sortRunsDescending(runs){
  if(!Array.isArray(runs))return [];
  return [...runs].sort((a,b)=>{
    const tb=new Date(b?.createdAt||0).getTime();
    const ta=new Date(a?.createdAt||0).getTime();
    if(tb!==ta)return tb-ta;
    return String(b?.id||'').localeCompare(String(a?.id||''));
  });
}
let queuedRunRefreshTimer=null;
function queuedRunListVisible(){return !document.hidden&&activeViewName()==='runs'&&$('#runsListSection')?.hidden===false}
function queuedRunRefreshNeeded(){return queuedRunListVisible()&&scopedRuns(sopRuns(state.data.runs)).some(r=>r.status==='queued')}
function stopQueuedRunRefresh(){clearInterval(queuedRunRefreshTimer);queuedRunRefreshTimer=null}
function syncQueuedRunRefresh(){
  if(!queuedRunRefreshNeeded()){stopQueuedRunRefresh();return}
  if(queuedRunRefreshTimer!==null)return;
  queuedRunRefreshTimer=setInterval(()=>{if(!queuedRunRefreshNeeded()){stopQueuedRunRefresh();return}refreshRuns(true,true)},4000);
}
document.addEventListener('visibilitychange',()=>{syncQueuedRunRefresh();if(queuedRunRefreshNeeded())refreshRuns(true,true)});
let refreshRunsPending=null;
async function refreshRuns(background=false,runsView=false){
  if(refreshRunsPending)return refreshRunsPending;
  refreshRunsPending=(async()=>{
    try{
      const opt=background?{silent:true}:{};
      const list=sortRunsDescending(await api('/api/runs',opt));
      state.data.runs=list;
      updateApprovalBadge();
      renderRuns();
      if(runsView||!background){
        const contextOpt=runsView?{silent:true}:opt;
        const [tasks,issues]=await Promise.all([api('/api/tasks',contextOpt),api('/api/issues',contextOpt)]);
        state.data.tasks=tasks;
        state.data.issues=issues;
        const showingRuns=activeViewName()==='runs';
        if(!runsView||showingRuns)renderRuns();
        // A direct run link can finish loading before its requirement metadata.
        const current=state.activeRun,detail=$('#runDetail');
        if(showingRuns&&current?.id&&current.id===state.selectedRun&&detail?.dataset.runId===current.id&&
          detail.dataset.issueTitle!==(runContext(current).issue?.title||'')){
          renderRunDetail(current);
        }
      }
      if(!state.selectedRun)return;
      const summary=list.find(x=>x.id===state.selectedRun);
      if(!summary){
        if($('#runsDetailSection')?.hidden===false)return;
        state.selectedRun=null;state.activeRun=null;renderRunDetail(null);
        return;
      }
      if(background||$('#runsDetailSection')?.hidden===false)return;
      selectRun(state.selectedRun,true);
    }catch(e){if(!background)toast(e.message)}
    finally{refreshRunsPending=null}
  })();
  return refreshRunsPending;
}
function runProgress(r){const nodes=Object.values(r.nodes||{}).filter(Boolean),done=nodes.filter(n=>['succeeded','skipped','failed','cancelled'].includes(runNodeForDisplay(r,n).status)).length,total=Math.max(nodes.length,done);return {done:Math.min(done,total),total,pct:total?Math.round(Math.min(done,total)*100/total):0}}
function workflowStages(workflow){const nodes=workflow?.nodes||[],edges=workflow?.edges||[],byId=new Map(nodes.map(n=>[n.id,n])),indegree=new Map(nodes.map(n=>[n.id,0]));for(const edge of edges)if(indegree.has(edge.target)&&byId.has(edge.source))indegree.set(edge.target,indegree.get(edge.target)+1);let ready=nodes.filter(n=>indegree.get(n.id)===0).map(n=>n.id),seen=new Set(),stages=[];while(ready.length){const ids=ready,stage=ids.map(id=>byId.get(id)).filter(Boolean);stages.push(stage);ready=[];for(const id of ids){seen.add(id);for(const edge of edges.filter(e=>e.source===id)){if(!indegree.has(edge.target))continue;indegree.set(edge.target,indegree.get(edge.target)-1);if(indegree.get(edge.target)===0)ready.push(edge.target)}}}const remaining=nodes.filter(n=>!seen.has(n.id));if(remaining.length)stages.push(remaining);return stages}
function routeEdgeKeyUI(edge,index,decision){return decision?.edgeKeyVersion?(edge.id?`id:${edge.id}`:`index:${index}`):String(index)}
function edgeConditionLabel(edge){const c=edge?.condition;if(!c)return '';if(c.type==='route')return (c.values||[]).join(' / ')||lfT('条件','Condition');if(c.type==='artifact')return `${c.artifact||'产物'}${c.pointer||''} = ${typeof c.equals==='string'?c.equals:JSON.stringify(c.equals)}`;return lfT('条件','Condition')}
function edgeRunLabel(edge,index,r,wf){const source=r?.nodes?.[edge.source],decision=source?.routeDecision;if(source?.status==='skipped')return '已跳过';if(!decision)return '待选路';const selected=!!decision.selectedEdges?.[routeEdgeKeyUI(edge,index,decision)];return selected?(source?.defaultTarget===edge.target?'已选中（默认）':'已选中'):(r?.nodes?.[edge.target]?.status==='skipped'?'已跳过':'未选中')}
function runFinishedAt(r){
  let end=0;
  for(const n of Object.values(r.nodes||{})){
    const t=new Date(n?.finishedAt||0).getTime();
    if(t>end)end=t;
  }
  if(['succeeded','failed','cancelled'].includes(normalizeRunStatus(r.status))) return end||new Date(r.updatedAt||0).getTime();
  return Date.now();
}
function runTiming(r){
  const t=r?.timing;
  if(!t){const wall=Math.max(0,runFinishedAt(r)-new Date(r.createdAt));return {execution:wall,wall,waiting:0}}
  const drift=Math.max(0,Date.now()-new Date(t.asOf||Date.now()).getTime());
  const open=!['succeeded','failed','cancelled'].includes(normalizeRunStatus(r.status));
  const execution=Number(t.executionMs||0)+(t.executing?drift:0);
  const wall=Math.max(execution,Number(t.wallMs||0)+(open?drift:0));
  return {execution,wall,waiting:wall-execution};
}
function runElapsed(r){return duration(runTiming(r).execution)}
function runTimingTitle(r){const t=runTiming(r);return `执行 ${duration(t.execution)}：节点实际运行时间，含每次重试\n端到端 ${duration(t.wall)}：从创建到${['succeeded','failed','cancelled'].includes(normalizeRunStatus(r.status))?'结束':'现在'}\n等待 ${duration(t.waiting)}：失败待处理、暂停、人工确认、排队等`}
function runWallNote(r){const t=runTiming(r);return t.waiting>=60000?` · 端到端 ${duration(t.wall)}（等待 ${duration(t.waiting)}）`:''}
function relativeTime(value){const seconds=Math.max(0,Math.floor((Date.now()-new Date(value))/1000));if(seconds<60)return '刚刚';if(seconds<3600)return `${Math.floor(seconds/60)} 分钟前`;if(seconds<86400)return `${Math.floor(seconds/3600)} 小时前`;return `${Math.floor(seconds/86400)} 天前`}
function runContext(r){
  const issueId=r?.executionContext?.issueId||(state.data.tasks||[]).find(t=>t.runId===r?.id)?.issueId;
  const task=(state.data.tasks||[]).find(t=>t.runId===r?.id)||(issueId?(state.data.tasks||[]).find(t=>t.issueId===issueId):null)||null;
  const issue=issueId&&(state.data.issues||[]).find(i=>i.id===issueId);
  const project=issue&&(state.data.projects||[]).find(p=>p.id===issue.projectId);
  return {task,issue,project}
}
function taskTriggerInfo(task){
  if(!task)return{label:'直接运行',kind:'manual',title:'从流程设计器或 API 直接启动，未关联需求'};
  if(task.dispatchMode==='scheduled'||task.scheduleJobId){
    const job=(state.data.scheduleJobs||[]).find(j=>j.id===task.scheduleJobId),name=job?.name||task.scheduleJobId||'定时任务';
    const action=task.triggerOrigin==='manual_run'?'立即运行':task.triggerOrigin==='timer'?'定时触发':'定时任务';
    return{label:`${action} · ${name}`,kind:'scheduled'};
  }
  if(task.dispatchMode==='rerun')return{label:'手动重跑',kind:'manual'};
  return{label:'手动触发',kind:'manual'};
}
function taskTriggerBadge(task){const info=taskTriggerInfo(task);return `<span class="run-trigger ${info.kind}" title="${escapeHTML(info.title||'触发来源')}">${escapeHTML(info.label)}</span>`}
function renderRunOverview(){
  const runs=scopedRuns(sopRuns(state.data.runs));
  const finished=runs.filter(r=>r.status==='succeeded').length;
  const successBase=finished+runs.filter(r=>r.status==='failed').length;
  const rate=successBase?Math.round(finished*100/successBase):0;
  const totalTokens=runs.reduce((n,r)=>n+Number(r.usage?.totalTokens||0),0);
  const scope=state.projectFilter?lfT('本项目累计','Project totals'):lfT('可见范围累计','Totals in visible scope');
  $('#runOverview').setAttribute('aria-label',scope);
  $('#runOverview').innerHTML=`<span class="run-scope-label" data-i18n-data>${scope}</span><span class="run-kpi" title="成功率 = 已完成 ÷（已完成 + 失败）"><span>成功率</span><b>${rate}%</b><small>${successBase} 次已结束</small></span><span class="run-kpi"><span>Token</span><b>${formatTokens(totalTokens)}</b><small>${runs.length} 次</small></span>`;
  const liveState=$('#runsLiveState'),on=liveRuns().some(runLiveState)||runs.some(r=>r.status==='queued');
  liveState.classList.toggle('active',on);
  const text=liveState.querySelector('[data-live-text]');if(text)text.textContent=on?'实时更新中':'暂无进行中的运行';
}
const RUN_FILTER_KEYS=['all','active','failedstep','queued','paused','waiting','succeeded','failed','cancelled'];
function runMatchesFilter(r,key){
  if(key==='all')return true;
  if(key==='active')return r.status==='running'&&!r.pauseRequested&&!runAwaitsConfirmation(r)&&!runHasFailedStep(r);
  if(key==='paused')return Boolean(r.pauseRequested||r.status==='paused');
  if(key==='waiting')return runAwaitsConfirmation(r)&&!runHasFailedStep(r);
  if(key==='failedstep')return runHasFailedStep(r)||sopSettledStepFailures(r);
  return normalizeRunStatus(r.status)===key;
}
function hydrateRunIcons(root){
  const icons=window.AgentFlowHarnessIcons;if(!root||!icons)return;
  root.querySelectorAll('[data-run-icon]').forEach(host=>{if(!host.querySelector('svg.agent-icon'))icons.render(host,host.dataset.runIcon)});
}
function runIconSlot(name,size,cls=''){return `<span class="${cls}" data-run-icon="${name}" aria-hidden="true"><svg width="${size}" height="${size}"></svg></span>`}
function runIdleCollaboration(r){return (r?.kind==='workspace'||runIsGroupMode(r))&&r?.status==='waiting'&&!r?.pauseRequested&&!runAwaitsConfirmation(r)}
function runStatusTone(r){
  if(r?.pauseRequested||r?.status==='paused')return 'warn';
  if(runIdleCollaboration(r))return 'neutral';
  if(runHasFailedStep(r))return 'err';
  if(runFailurePhase(r)==='settling'||runAwaitsConfirmation(r))return 'warn';
  return ({running:'info',waiting:'warn',succeeded:'ok',failed:'err'}[r?.status])||'neutral';
}
const RUN_BADGE_TONES={info:'info',ok:'success',err:'error',warn:'warn',neutral:'neutral'};
function runStatusBadgeHTML(r){
  const paused=Boolean(r?.pauseRequested||r?.status==='paused');
  // runFailurePhase is empty once a run parks at a gate (status=waiting); fall back to
  // the run's own status until the failure phase is known, so a failed step is not
  // demoted to a plain 待确认/running badge after its parallel sibling settles.
  const failed=runHasFailedStep(r)&&!(r?.status==='running'&&!runFailurePhase(r));
  const plain={queued:'clock',running:'',waiting:'user-hold',succeeded:'check',failed:'alert',cancelled:'close'}[normalizeRunStatus(r?.status)];
  const [label,icon]=paused?[runStatus('paused'),'pause']:runIdleCollaboration(r)?(r.kind==='workspace'?(runWorkspaceReclaimed(r)?[lfT('已回收','Reclaimed'),'folder']:[lfT('工作区在线','Workspace online'),'chat']):[lfT('待指令','Awaiting instruction'),'chat']):failed?[runDisplayStatus(r),'alert']:runAwaitsConfirmation(r)?[runStatus('waiting'),'user-hold']:plain!==undefined?[runStatus(r.status),plain]:[runStatus(r?.status),'circle'];
  const mark=icon?runIconSlot(icon,12,'hui-badge-glyph'):'<span class="hui-lamp" aria-hidden="true"><i></i></span>';
  return `<span class="hui-badge" data-size="sm" data-tone="${RUN_BADGE_TONES[runStatusTone(r)]}" data-status="${escapeHTML(runDisplayStatusClass(r))}" title="${escapeHTML(runDisplayStatus(r))}">${mark}${escapeHTML(label)}</span>`;
}
function runTriggerChip(task){const info=taskTriggerInfo(task);return `<span class="run-chip" title="${escapeHTML(info.title||'触发来源')}">${escapeHTML(info.label)}</span>`}
function runWorkspaceReclaimed(r){const at=String(r?.workspaceCleanedAt||'');return Boolean(at)&&!at.startsWith('0001-')}
function runRecordDeletable(r){return r.status!=='queued'&&(!['running','waiting'].includes(r.status)||r.pauseRequested)}
function runRowHTML(r,workflows){
  const p=runProgress(r),ctx=runContext(r),group=runIsGroupMode(r),sop=r.workflowSnapshot?.name||workflows.find(w=>w.id===r.workflowId)?.name||r.workflowId,title=ctx.issue?.title||sop||'自由协作';
  const sep='<span class="run-sep">·</span>';
  const meta=group?`<span>${relativeTime(r.createdAt)}</span>${runTriggerChip(ctx.task)}`:`${ctx.issue?`<span class="run-ref">${escapeHTML(issueKeyFor(ctx.issue,ctx.project))}</span>${sep}`:''}<span class="run-meta-sop">${escapeHTML(sop)}</span>${sep}<span>${relativeTime(r.createdAt)}</span>${runTriggerChip(ctx.task)}`;
  const progress=group?'<div class="run-row-progress is-empty">—</div>':`<div class="run-row-progress"><span class="run-progress-text">${p.done}/${p.total}</span><div class="run-progress tone-${runStatusTone(r)}"><i style="width:${p.pct}%"></i></div></div>`;
  const time=group?'<span class="run-row-time"></span>':`<span class="run-row-time" title="${escapeHTML(runTimingTitle(r))}">${runElapsed(r)}</span>`;
  const actions=`<button type="button" class="run-row-action run-view-btn" data-view-run="${escapeHTML(r.id)}" aria-label="查看详情" title="查看详情">${runIconSlot('eye',15)}</button>`;
  return `<div class="run-card run-row ${state.selectedRun===r.id?'active':''}" data-id="${escapeHTML(r.id)}" role="listitem" tabindex="0">${runIconSlot(group?'chat':'workflow',15,'run-glyph')}<div class="run-row-main"><b class="run-row-title" title="${escapeHTML(title)}" data-i18n-data>${escapeHTML(title)}</b><div class="run-row-meta">${r.workflowSnapshot?.generic?'<span class="run-chip">通用</span>':''}${meta}</div></div><span class="run-row-status">${runStatusBadgeHTML(r)}</span>${progress}${time}<div class="run-row-actions">${actions}</div></div>`;
}
function renderRunFilterCounts(base){
  const counts=Object.fromEntries(RUN_FILTER_KEYS.map(k=>[k,0]));
  for(const r of base)for(const k of RUN_FILTER_KEYS)if(runMatchesFilter(r,k))counts[k]++;
  $$('#runFilters [data-run-filter]').forEach(btn=>{
    const key=btn.dataset.runFilter,n=counts[key]||0,count=btn.querySelector('.sliding-tab-count');
    const active=key===(state.runFilter||'all');
    btn.classList.toggle('active',active);
    btn.setAttribute('aria-selected',String(active));
    if(count&&count.textContent!==String(n))count.textContent=String(n);
    btn.classList.toggle('is-zero',!n);
    btn.classList.toggle('is-warn',n>0&&(key==='paused'||key==='waiting'));
    btn.classList.toggle('is-danger',n>0&&(key==='failed'||key==='failedstep'));
  });
}
function openScopedRunList(filter='all',workflowId=''){
  state.runFilter=filter;
  state.runWorkflowFilter=workflowId;
  state.runQuery='';
  $('#runSearch').value='';
  resetListPage('runs');
  if(activeViewName()==='runs')showRunList();else switchView('runs');
}
function renderRuns(){
  const projectRuns=sortRunsDescending(scopedRuns(sopRuns(state.data.runs)));
  const workflows=new Map(catalogWorkflows().map(w=>[w.id,w]));
  for(const run of projectRuns){
    if(!run.workflowId||workflows.has(run.workflowId))continue;
    const workflow=(state.data.workflows||[]).find(w=>w.id===run.workflowId);
    workflows.set(run.workflowId,{id:run.workflowId,name:workflow?.name||run.workflowSnapshot?.name||run.workflowId});
  }
  const selected=(state.data.workflows||[]).find(w=>w.id===state.runWorkflowFilter);
  if(selected&&!workflows.has(selected.id))workflows.set(selected.id,selected);
  // The selected LOOP can drop out of the list (project switch, deletion); a
  // filter the dropdown can no longer show must not keep hiding every run.
  if(state.runWorkflowFilter&&!workflows.has(state.runWorkflowFilter))state.runWorkflowFilter='';
  renderRunOverview();
  $('#runWorkflowFilter').innerHTML='<option value="">全部 LOOP</option>'+[...workflows.values()].map(w=>`<option value="${escapeHTML(w.id)}" ${state.runWorkflowFilter===w.id?'selected':''} data-i18n-skip>${escapeHTML(w.name)}</option>`).join('');
  let base=projectRuns;
  if(state.runWorkflowFilter)base=base.filter(r=>r.workflowId===state.runWorkflowFilter);
  if(state.runQuery)base=base.filter(r=>{const ctx=runContext(r);return `${r.id} ${r.input} ${r.workflowSnapshot?.name||''} ${ctx.issue?.title||''}`.toLowerCase().includes(state.runQuery)});
  const scope=$('#runFilterScope');
  if(scope){
    scope.hidden=!(state.runQuery||state.runWorkflowFilter);
    scope.textContent=state.runQuery
      ? state.runWorkflowFilter?lfT('当前搜索结果 · 已按 LOOP 筛选','Search results · Filtered by LOOP'):lfT('当前搜索结果','Search results')
      : lfT('当前 LOOP 的运行','Runs for the selected LOOP');
  }
  const clear=$('#clearRunSearch');
  if(clear){
    clear.hidden=!state.runQuery;
    clear.textContent=lfT('清除关键词','Clear search');
    clear.onclick=()=>{
      const input=$('#runSearch');
      input.value='';
      state.runQuery='';
      resetListPage('runs');
      renderRuns();
      input.focus();
    };
  }
  renderRunFilterCounts(base);
  const runs=base.filter(r=>runMatchesFilter(r,state.runFilter||'all'));
  $('#runListCount')&&($('#runListCount').textContent=`${runs.length} 条`);const list=$('#runList');
  const focusedRow=document.activeElement?.closest?.('#runList .run-card'),focusedPart=focusedRow&&document.activeElement.matches('.run-view-btn')?'.run-view-btn':'';
  const pagedRuns=paginateList('runs', runs);
  const hasFilters=Boolean(state.runWorkflowFilter||state.runQuery||(state.runFilter&&state.runFilter!=='all'));
  const empty=projectRuns.length&&hasFilters
    ? ['search',lfT('没有匹配的运行','No matching runs'),lfT('清除筛选条件，或换一个关键词。','Clear the filters or try another search term.'),[['clear',lfT('清除筛选','Clear filters')]]]
    : ['workflow',lfT('当前范围还没有运行记录','No runs in this scope yet'),lfT('从需求派发 LOOP 后，可在这里查看进度和交付结果。','Start a LOOP from a requirement to see its progress and deliverables here.'),[['issues',lfT('前往需求列表','Go to requirements')],['sops',lfT('选择流程','Choose a workflow')]]];
  const definitions=[...workflows.values()];
  list.innerHTML=pagedRuns.items.map(r=>runRowHTML(r,definitions)).join('')||`<div class="run-list-empty" data-i18n-data>${runIconSlot(empty[0],17,'run-glyph')}<b>${escapeHTML(empty[1])}</b><p>${escapeHTML(empty[2])}</p><div class="run-empty-actions">${empty[3].map(([action,label])=>`<button class="button ghost small" type="button" data-run-empty-action="${action}">${escapeHTML(label)}</button>`).join('')}</div></div>`;
  list.querySelectorAll('[data-run-empty-action]').forEach(button=>button.onclick=()=>{
    if(button.dataset.runEmptyAction==='clear')openScopedRunList();else switchView(button.dataset.runEmptyAction);
  });
  const pager=$('#runPager');
  pager.innerHTML=`<span class="run-total">共 ${runs.length} 条</span>${pagerHTML('runs', pagedRuns)}`;
  hydrateRunIcons($('#runsView'));
  list.querySelectorAll('.run-card').forEach(el=>{
    el.onclick=(e)=>{if(e.target.closest('.run-view-btn'))return;showRunDetail(el.dataset.id)};
    el.onkeydown=(e)=>{if(e.key==='Enter'&&e.target===el){e.preventDefault();showRunDetail(el.dataset.id)}};
  });
  list.querySelectorAll('.run-view-btn').forEach(btn=>btn.onclick=(e)=>{e.stopPropagation();showRunDetail(btn.dataset.viewRun)});
  bindPager(pager);
  if(focusedRow){const row=list.querySelector(`[data-id="${CSS.escape(focusedRow.dataset.id)}"]`);(focusedPart?row?.querySelector(focusedPart):row)?.focus({preventScroll:true})}
  syncQueuedRunRefresh();
}
// tab opens a specific detail tab; otherwise a newly opened run starts on its default tab.
function showRunDetail(id,{tab=''}={}){
  if(!id)return;
  stopQueuedRunRefresh();
  if(state.selectedRun!==id){
    stopLiveRun();stopPreviewPoll();stopRunEvalStream();state.runWorkspace=null;state.runLogs=null;state.runTelemetry=null;
    state.runDetailTab=tab;
    state.runReviewNode=runRouteId()===id?routePart(2):'';
    state.selectedRunNode=state.runReviewNode||null;
    state.runObservationScope='';
  }else if(tab)state.runDetailTab=tab;
  state.selectedRun=id;
  syncRunHash(id);
  $('#runsView')?.classList.add('detail-open');
  document.querySelector('#runsView .run-panel')?.setAttribute('hidden','');
  $('#runsListSection').hidden=true;
  $('#runsDetailSection').hidden=false;
  void loadSelectedRunDetail(id);
}
function showRunList(){
  stopRunEvalStream();
  stopLiveRun();
  stopPreviewPoll();
  state.selectedRun=null;
  state.runReviewNode='';
  state.runObservationScope='';
  syncRunHash('');
  $('#runsView')?.classList.remove('detail-open');
  document.querySelector('#runsView .run-panel')?.removeAttribute('hidden');
  $('#runsListSection').hidden=false;
  $('#runsDetailSection').hidden=true;
  renderRuns();
}
function selectRun(id,keepPages=false){
  if(!id)return;
  if(state.selectedRun!==id){stopLiveRun();stopPreviewPoll();stopRunEvalStream()}
  if(!keepPages&&state.selectedRun!==id){state.runLogs=null;state.runTelemetry=null;state.runWorkspace=null;state.selectedRunNode=null}
  state.selectedRun=id;
  renderRuns();
  void loadSelectedRunDetail(id);
}
function renderRunLoadState(id,error=''){
  const host=$('#runDetail');if(!host)return;
  delete host.dataset.runId;
  host.innerHTML=`<div class="empty-properties run-detail-loading" role="${error?'alert':'status'}"><b data-i18n-data>${error?lfT('运行详情加载失败','Could not load run details'):lfT('正在读取运行详情…','Loading run details…')}</b>${error?`<p data-i18n-data>${escapeHTML(error)}</p><button type="button" class="button ghost small" data-retry-run-detail>${lfT('重新加载','Reload')}</button>`:''}<button type="button" class="button ghost small" data-run-list-back>${lfT('返回运行列表','Back to runs')}</button></div>`;
  const retry=host.querySelector('[data-retry-run-detail]');if(retry)retry.onclick=()=>loadSelectedRunDetail(id);
  const back=host.querySelector('[data-run-list-back]');if(back)back.onclick=showRunList;
}
async function loadSelectedRunDetail(id,{background=false}={}){
  const request=(state.runDetailRequest||0)+1;
  state.runDetailRequest=request;
  const isCurrent=()=>state.selectedRun===id&&state.runDetailRequest===request;
  const alreadyLoaded=state.activeRun?.id===id&&$('#runDetail')?.dataset.runId===id;
  if(!alreadyLoaded){
    state.activeRun=null;
    renderRunLoadState(id);
  }
  try{
    const run=await api(`/api/runs/${encodeURIComponent(id)}`,{silent:true});
    if(!isCurrent())return;
    await loadRunMachineMetadata(run);
    if(!isCurrent())return;
    const current=state.activeRun;
    const detail=current?.id===id&&Number(current.revision||0)>Number(run.revision||0)?current:run;
    if(typeof syncChildRunCache==='function')syncChildRunCache(detail);
    state.activeRun=detail;
    if(!alreadyLoaded&&typeof refreshChildRuns==='function')refreshChildRuns(detail,{force:true});
    if(shouldPatchRunLive(detail))patchRunLive(detail);else renderRunDetail(detail);
    if(['queued','running','waiting'].includes(detail.status))startLiveRun(detail.id);else watchFinishedRun(detail.id);
  }catch(error){
    if(!isCurrent())return;
    if(!alreadyLoaded)renderRunLoadState(id,error.message||lfT('请重新加载。','Reload to try again.'));
    else if(!background)toast(error.message,'err');
  }
}
function runHeaderDescription(input, title, expanded) {
  // Issue dispatch prefixes the description with the same title as the header.
  const heading = String(title || '').trim().normalize();
  const lines = String(input || '').trim().split(/\r?\n/);
  const matchesHeading = line => {
    const text = line.trim();
    const label = /^#{1,6}[ \t]/.test(text) ? text.replace(/^#{1,6}[ \t]+/, '').replace(/[ \t]+#+$/, '') : text;
    return heading&&label.replace(/^\*\*(.+)\*\*$/, '$1').trim().normalize()===heading;
  };
  while (lines.length && (!lines[0].trim() || matchesHeading(lines[0]))) lines.shift();
  const text = lines.join('\n').trim();
  if (!text) return '';
  if (text.length <= 100 && !text.includes('\n')) return `<p class="run-header-copy" data-i18n-data>${escapeHTML(text)}</p>`;
  return `<details class="run-header-description"${expanded?' open':''}>
    <summary><span class="run-header-copy" data-i18n-data>${escapeHTML(text)}</span><span class="run-description-more">展开全文</span><span class="run-description-less">收起全文</span></summary>
  </details>`;
}
function normalizeRunStatus(status){return status==='canceled'?'cancelled':status}
// Run status labels are shared by the list badge, the run header and the workspace tabs, so
// they localize here once instead of repeating a Chinese-only map at each call site.
function runStatus(s){return lfT(...({'queued':['排队中','Queued'],running:['运行中','Running'],waiting:['待确认','Awaiting confirmation'],paused:['已暂停','Paused'],succeeded:['已完成','Completed'],failed:['失败','Failed'],cancelled:['已取消','Cancelled']}[normalizeRunStatus(s)]||[s]))}
function runFailurePhase(r){
  if(r?.status!=='running'||r.pauseRequested||r.cancelRequested)return '';
  const steps=Object.values(r.nodes||{});
  if(!steps.some(node=>node?.status==='failed'))return '';
  // A sibling step that needs a human is not still executing: the run is only
  // settling when the failure is the only thing left open.
  return steps.some(node=>['running','pending_input','waiting_approval'].includes(node?.status))?'parallel':'settling';
}
function runControlSignature(r){return `${r?.status||''}:${Boolean(r?.pauseRequested)}:${Boolean(r?.cancelRequested)}:${r?.admissionState||''}:${runFailurePhase(r)}:${runAwaitsConfirmation(r)}:${runHasFailedStep(r)}`}
// Cancelling a running run is asynchronous: right after the request the run is
// still running with cancelRequested set until its active steps have stopped.
function runCancelToast(run){if(normalizeRunStatus(run?.status)==='cancelled')return run.admissionState==='unstarted'?'已取消排队':'运行已取消';return run?.cancelRequested?'正在取消运行，正在终止执行中的节点':`当前状态：${runDisplayStatus(run)}`}
function runControlToast(run,message){return run?.status==='queued'?'已进入项目排队，获得名额后自动启动':run?.status==='running'?message:`当前状态：${runDisplayStatus(run)}`}
async function syncRunControlState(runId){
  const run=await api(`/api/runs/${encodeURIComponent(runId)}`,{silent:true});
  patchCachedRun(runId,run);
  if(!(state.data.runs||[]).some(r=>r.id===runId))state.data.runs=sortRunsDescending([run,...(state.data.runs||[])]);
  const relevant=state.selectedRun===runId||(state.drawerOpen&&state.issueDetailData?.run?.id===runId);
  if(relevant){if(['queued','running','waiting'].includes(run.status))startLiveRun(runId);else watchFinishedRun(runId)}
  paintRunControl(runId);
  if(state.selectedRun===runId){
    $('#runReviewFrame')?.contentWindow?.postMessage({type:'agentflow-run-review-refresh',runId},location.origin);
  }
  return run;
}
function runDisplayStatus(r){
  if(r?.pauseRequested||r?.status==='paused')return runStatus('paused');
  if(r?.kind==='workspace')return lfT('对话工作区','Conversation workspace');
  const failure=runFailurePhase(r);
  if(failure==='settling')return lfT('节点失败，正在收尾','A step failed. Finishing the run.');
  if((failure==='parallel'||r?.status==='waiting')&&runAwaitsConfirmation(r)&&runHasFailedStep(r))return lfT('待确认 · 有节点失败','Awaiting confirmation · a step failed');
  if(failure==='parallel')return lfT('运行中 · 有节点失败','Running · a step has failed');
  if(r?.status==='running'&&runAwaitsConfirmation(r))return lfT('运行中 · 有节点待确认','Running · a step awaits confirmation');
  return runStatus(r?.status);
}
// Only LOOP waiting states require confirmation; workspaces and retired groups do not.
// A step can stop at a human gate while a parallel branch keeps the run running.
// A paused run parks nodes at waiting_approval too; the pause is a run-level
// state (pauseRequested), so the run check above already covers it.
function runAwaitsConfirmation(r){
  if(r?.kind==='workspace'||runIsGroupMode(r)||r?.pauseRequested||r?.cancelRequested)return false;
  if(r?.status==='waiting')return true;
  return r?.status==='running'&&Object.values(r.nodes||{}).some(n=>n?.status==='waiting_approval');
}
// A failed step remains visible when other branches finish and the run waits at a gate.
function runHasFailedStep(r){
  const open=r?.status==='running'||(r?.status==='waiting'&&runAwaitsConfirmation(r));
  return open&&!r.pauseRequested&&!r.cancelRequested&&Object.values(r.nodes||{}).some(n=>n?.status==='failed');
}
// failedstep: a step failed and the run is still open; waiting: a step needs a
// human; active: steps are running by themselves. A failure is never hidden by
// a sibling step that merely stops for a human.
function runLiveState(r){
  if(runHasFailedStep(r))return 'failedstep';
  if(runAwaitsConfirmation(r))return 'waiting';
  return runMatchesFilter(r,'active')?'active':'';
}
function runDisplayStatusClass(r){
  if(r?.pauseRequested||r?.status==='paused')return 'paused';
  if(runHasFailedStep(r))return 'failed';
  if(runFailurePhase(r)==='settling'||runAwaitsConfirmation(r))return 'waiting';
  return normalizeRunStatus(r?.status)||'';
}
function formatTokens(n){n=Number(n||0);if(n>=1000000)return `${(n/1000000).toFixed(n<10000000?1:0)}M`;return n>999?`${(n/1000).toFixed(n>9999?0:1)}k`:String(n)}
function compactTelemetry(events){const out=[];for(const e of events||[]){const last=out[out.length-1];if(last&&last.nodeId===e.nodeId&&last.category===e.category&&last.name===e.name&&['reasoning','output'].includes(e.category)){last.message=(last.message||'')+(e.message||'');last.sequence=e.sequence;last.timestamp=e.timestamp}else out.push({...e})}return out}
function toolInputHint(input){
  if(input==null)return '';
  if(typeof input==='string')return input.replace(/\s+/g,' ').slice(0,160);
  if(typeof input!=='object')return '';
  const v=input.command||input.cmd||input.path||input.file_path||input.filePath||input.pattern||input.glob||input.query||input.url||input.target||'';
  return String(v).replace(/\s+/g,' ').slice(0,160);
}
function formatLogBody(l){
  let body=String(l.body||'').replace(/\r\n/g,'\n').trim();
  if(!body)return '';
  if(l.level==='error'||l.level==='warn')return (body.split('\n').find(s=>s.trim())||'').slice(0,180);
  if((l.level||'')!=='error'&&isToolCompletionNoise(body)){
    const hint=toolInputHint(l.attributes?.input);
    const name=(body.split(/\s+/)[0]||'').trim();
    return hint&&/^[A-Za-z][\w./-]{0,48}$/.test(name)?`${name} ${hint}`.slice(0,180):'';
  }
  const hint=toolInputHint(l.attributes?.input);
  const first=(body.split('\n').find(s=>s.trim())||'').trim();
  const looksCode=body.split('\n').length>2||/t\.Fatalf|func |package | := |import \(/.test(body);
  if(/^[A-Za-z][\w./-]{0,48}$/.test(first)&&hint)return `${first} ${hint}`.slice(0,180);
  if(looksCode){
    if(hint)return `${(first.split(/\s+/)[0]||'tool')} ${hint}`.slice(0,180);
    if(/^(Bash|Grep|Read|Write|Edit|Glob|Shell)\b/i.test(first))return first.replace(/\s*结果.*$/,'').slice(0,180);
    return '';
  }
  return first.replace(/\s+/g,' ').slice(0,180);
}
function isToolCompletionNoise(body){
  const s=String(body||'').replace(/\s+/g,' ').trim();
  if(!s)return false;
  if(/^(工具完成|tool result|工具返回结果|工具结果)(\s|$)/i.test(s))return true;
  return /^[A-Za-z][\w./-]{0,48} (完成([:：].*)?|结果.*)$/.test(s);
}
function visibleWorkerLogs(items){
  return (items||[]).filter(l=>state.runLogDetails?String(l.body||'').trim():formatLogBody(l));
}
function logLineHTML(l){
  const details=Boolean(state.runLogDetails);
  const body=details?String(l.body||'').trim():formatLogBody(l);
  if(!body)return '';
  const repository=l.attributes?.repositoryName||l.attributes?.repositoryDir||l.attributes?.repositoryId||'';
  const [zh,en]=({error:['错误','Error'],warn:['警告','Warning']}[l.level]||['日志','Log']);
  const source=details?(l.stream||'worker'):lfT(zh,en);
  const node=details?l.context?.nodeId:runTraceNodeName(l.context?.nodeId,l.context?.runId);
  return `<div class="worker-log-line ${escapeHTML(l.level||'info')}${details?' is-detailed':''}"><time>${new Date(l.timestamp).toLocaleTimeString()}</time><span>${escapeHTML(source)}</span><b>${escapeHTML(node||lfT('运行','Run'))}${repository?` · ${escapeHTML(repository)}`:''}</b><pre data-i18n-data>${escapeHTML(body)}</pre></div>`;
}
function isOTLPAdapter(adapter){return adapter==='otlp-v1'||adapter==='codebuddy-otel-v1'}
function isHookAdapter(adapter){return adapter==='agent-hooks-v1'||adapter==='codebuddy-hooks-v1'}
function hookTraceDetails(e){const a=e.attributes||{},facts=[["ID",a.hookId],["事件",a.hook],["仓库",a.repositoryName||a.repositoryDir||a.repositoryId],["阶段",a.executionPhase],["语言",a.language],["Matcher",a.matcher],["耗时",a.durationMs!=null?`${a.durationMs} ms`:""],["退出码",a.exitCode!=null?String(a.exitCode):""]].filter(x=>x[1]!==''&&x[1]!=null);return `${facts.length?`<dl class="hook-trace-facts">${facts.map(([k,v])=>`<div><dt>${k}</dt><dd>${escapeHTML(v)}</dd></div>`).join('')}</dl>`:''}${a.stdout?`<details class="hook-trace-output"><summary>stdout</summary><pre>${escapeHTML(a.stdout)}</pre></details>`:''}${a.stderr?`<details class="hook-trace-output error"><summary>stderr</summary><pre>${escapeHTML(a.stderr)}</pre></details>`:''}`}
const RUN_KB_CATALOG_TOOLS=new Set(['list_knowledge_bases','kb_list_sources','list_documents','kb_get_source']);
const RUN_KB_READ_TOOLS=new Set(['read_document','kb_fetch']);
function isKnowledgeCatalogTool(tool){return RUN_KB_CATALOG_TOOLS.has(String(tool||'').trim())}
function isKnowledgeReadTool(tool){return RUN_KB_READ_TOOLS.has(String(tool||'').trim())}
function nodeKnowledgeReadsForAttempt(nr){
  const all=Array.isArray(nr?.knowledgeReads)?nr.knowledgeReads:[];
  const attempt=Number(nr?.attempt||0);
  if(attempt>0&&all.some(r=>Number(r?.attempt||0)>0)){
    return all.filter(r=>Number(r?.attempt||0)===attempt);
  }
  return all;
}
function artifactKnowledgeReads(run,artifact){
  const all=Array.isArray(run?.nodes?.[artifact?.nodeId]?.knowledgeReads)?run.nodes[artifact.nodeId].knowledgeReads:[];
  const attempt=Number(artifact?.attempt||0);
  if(attempt>0&&all.some(r=>Number(r?.attempt||0)>0)){
    return all.filter(r=>Number(r?.attempt||0)===attempt);
  }
  return all;
}
function nodeKnowledgeSignature(nr){
  const reads=nodeKnowledgeReadsForAttempt(nr);
  const body=reads.map(r=>`${r.id||''}:${r.status||''}:${r.cited?1:0}:${(r.evidences||[]).length}:${(r.evidences||[]).filter(e=>e?.cited).length}:${(r.citedIn||[]).length}`).join('|');
  return `${Number(nr?.attempt||0)}::${body}`;
}
function stripRunInlineCodeSpans(line){
  if(!line.includes('`'))return line;
  let out='';
  for(let i=0;i<line.length;){
    if(line[i]!=='`'){out+=line[i++];continue}
    let tickLen=0;
    while(i+tickLen<line.length&&line[i+tickLen]==='`')tickLen++;
    let closeIdx=-1;
    for(let j=i+tickLen;j<line.length;){
      if(line[j]!=='`'){j++;continue}
      let closeLen=0;
      while(j+closeLen<line.length&&line[j+closeLen]==='`')closeLen++;
      if(closeLen===tickLen){closeIdx=j+closeLen;break}
      j+=closeLen;
    }
    if(closeIdx>=0){out+=' ';i=closeIdx}else{out+=line.slice(i,i+tickLen);i+=tickLen}
  }
  return out;
}
function stripRunMarkdownCode(text=''){
  const raw=String(text||'');
  if(!raw.includes('`')&&!raw.includes('~'))return raw;
  const lines=raw.split('\n'),out=[];
  let fenceChar='',fenceLen=0;
  for(const line of lines){
    const trimmed=line.replace(/^ +/,'');
    const leadingSpaces=line.length-trimmed.length;
    if(!fenceChar){
      if(leadingSpaces<=3&&trimmed.length>=3&&(trimmed[0]==='`'||trimmed[0]==='~')){
        const ch=trimmed[0];
        let cnt=0;
        while(cnt<trimmed.length&&trimmed[cnt]===ch)cnt++;
        if(cnt>=3&&(ch==='~'||!trimmed.slice(cnt).includes('`'))){fenceChar=ch;fenceLen=cnt;continue}
      }
      out.push(stripRunInlineCodeSpans(line));
    }else if(leadingSpaces<=3&&trimmed.length>=fenceLen&&trimmed[0]===fenceChar){
      let cnt=0;
      while(cnt<trimmed.length&&trimmed[cnt]===fenceChar)cnt++;
      if(cnt>=fenceLen&&trimmed.slice(cnt).trim()===''){fenceChar='';fenceLen=0}
    }
  }
  return out.join('\n');
}
function extractKnowledgeCiteIdsInOrder(texts=[]){
  const seen=new Set(),ordered=[];
  const re=/\[\[knowledge:([A-Za-z0-9_.-]+)\]\]/g;
  for(const raw of texts){
    const rawStr=String(raw||'');
    if(!rawStr.includes('[[knowledge:'))continue;
    const s=stripRunMarkdownCode(rawStr);
    if(!s.includes('[[knowledge:'))continue;
    re.lastIndex=0;
    let m;
    while((m=re.exec(s))!==null){
      if(m[1]&&!seen.has(m[1])){seen.add(m[1]);ordered.push(m[1])}
    }
  }
  return ordered;
}
function summarizeRunKnowledgeReads(reads=[],texts=[],artifacts=[],opts={}){
  const list=Array.isArray(reads)?reads:[];
  if(!list.length)return{usedDocs:[],referencedDocs:[],byCiteId:new Map(),callCount:0,hasContentCalls:false,hasCatalogOnly:false,hasUnavailableCalls:false,allContentFailed:false,hasUnstructuredOnly:false};
  const live=!!opts?.live,scopeToTexts=!!opts?.scopeToTexts;
  const textList=Array.isArray(texts)?texts:[texts];
  const allTexts=[...textList,...(artifacts||[]).map(a=>a?.content||'')];
  const appearanceIds=extractKnowledgeCiteIdsInOrder(allTexts);
  const appearanceSet=new Set(appearanceIds);
  let hasContentCalls=false,hasCatalogCalls=false,orderCounter=0;
  const contentReads=[];
  const docMap=new Map(),citeEntries=new Map();
  const docKey=d=>{
    const primary=d.documentId||d.title||d.sourceId||d.label||d.id;
    const p=String(primary||'').trim().toLowerCase();
    if(!p)return '';
    const srv=String(d.serverId||'').trim().toLowerCase();
    const src=String(d.sourceId||'').trim().toLowerCase();
    const srcPart=src&&src!==p?src:'';
    return `${srv}::${srcPart}::${p}`;
  };
  const mergeCitedIn=(dst,arr)=>{
    for(const item of arr||[]){const s=String(item||'').trim();if(s&&!dst.includes(s))dst.push(s)}
  };
  const docLabel=item=>{
    const title=String(item?.title||'').trim(),fileName=String(item?.fileName||'').trim(),docId=String(item?.documentId||'').trim();
    const base=fileName.replace(/\.[^./\\]+$/,'');
    if(fileName&&title){
      if(title.toLowerCase()===fileName.toLowerCase()||title.toLowerCase()===base.toLowerCase())return fileName;
      return `${title} (${fileName})`;
    }
    if(fileName)return fileName;
    if(title)return title;
    if(docId)return docId.split('/').filter(Boolean).at(-1)||docId;
    return String(item?.sourceId||item?.id||'').trim();
  };
  const upsertDoc=cand=>{
    const key=docKey(cand);
    if(!key)return null;
    const prev=docMap.get(key);
    if(!prev){
      const next={key,order:orderCounter++,id:cand.id||'',label:cand.label||cand.id||'知识库文档',title:cand.title||'',fileName:cand.fileName||'',documentId:cand.documentId||'',sourceId:cand.sourceId||'',sourceName:cand.sourceName||'',serverId:cand.serverId||'',locators:cand.locator?[cand.locator]:[],citedLocators:cand.used&&cand.locator?[cand.locator]:[],used:!!cand.used,readFull:!!cand.readFull,citeIndex:0,citedIn:[]};
      mergeCitedIn(next.citedIn,cand.citedIn);
      docMap.set(key,next);
      return next;
    }
    if(!prev.title&&cand.title)prev.title=cand.title;
    if(!prev.fileName&&cand.fileName)prev.fileName=cand.fileName;
    const upgraded=docLabel(prev);
    if(upgraded)prev.label=upgraded;
    prev.documentId=prev.documentId||cand.documentId||'';
    prev.sourceId=prev.sourceId||cand.sourceId||'';
    prev.sourceName=prev.sourceName||cand.sourceName||'';
    prev.serverId=prev.serverId||cand.serverId||'';
    if(!prev.label&&cand.label)prev.label=cand.label;
    if(cand.locator&&!prev.locators.includes(cand.locator))prev.locators.push(cand.locator);
    if(cand.used&&cand.locator&&!prev.citedLocators.includes(cand.locator))prev.citedLocators.push(cand.locator);
    mergeCitedIn(prev.citedIn,cand.citedIn);
    prev.used=prev.used||!!cand.used;
    prev.readFull=prev.readFull||!!cand.readFull;
    return prev;
  };
  const recordCite=(citeId,key,locator,exact)=>{
    const id=String(citeId||'').trim();
    if(!id||!key)return;
    const prev=citeEntries.get(id);
    if(!prev||(exact&&!prev.exact))citeEntries.set(id,{docKey:key,locator:locator||'',exact:!!exact});
  };
  const callLabel=(read)=>{
    const tool=String(read?.tool||'').trim()||'知识库检索';
    const q=String(read?.query||'').trim();
    return q?`${tool} ("${q}")`:(tool||read?.serverId||'知识库检索结果');
  };
  const isEvUsed=ev=>{
    if(!ev)return false;
    const id=String(ev.id||'').trim();
    if(scopeToTexts)return !!(id&&appearanceSet.has(id));
    if(live)return !!(ev.cited||(id&&appearanceSet.has(id)));
    return !!ev.cited;
  };
  const isCallCited=read=>{
    const id=String(read?.id||'').trim();
    if(scopeToTexts)return !!(id&&appearanceSet.has(id));
    if(live)return !!(read?.cited||(id&&appearanceSet.has(id)));
    return !!read?.cited;
  };
  for(const read of list){
    if(!read)continue;
    if(isKnowledgeCatalogTool(read.tool)){hasCatalogCalls=true;continue}
    hasContentCalls=true;
    contentReads.push(read);
    const readFull=isKnowledgeReadTool(read.tool);
    const callCited=isCallCited(read);
    const evidences=Array.isArray(read.evidences)?read.evidences:[];
    if(evidences.length){
      const evUsedFlags=evidences.map(ev=>isEvUsed(ev));
      const hasEvCited=evUsedFlags.some(Boolean);
      const singleUnambiguous=!hasEvCited&&callCited&&evidences.length===1;
      evidences.forEach((ev,idx)=>{
        if(!ev)return;
        const used=evUsedFlags[idx]||singleUnambiguous;
        const label=docLabel(ev)||String(ev.id||read.tool||'知识库文档').trim();
        const doc=upsertDoc({id:ev.id||read.id||'',label,title:ev.title||'',fileName:ev.fileName||'',documentId:ev.documentId||'',sourceId:ev.sourceId||'',sourceName:ev.sourceName||'',serverId:read.serverId||'',locator:ev.locator||'',used,readFull,citedIn:used?(Array.isArray(ev.citedIn)&&ev.citedIn.length?ev.citedIn:(singleUnambiguous?read.citedIn:[])):[]});
        if(doc&&used){
          if(ev.id&&evUsedFlags[idx])recordCite(ev.id,doc.key,ev.locator||'',true);
          if(singleUnambiguous&&read.id)recordCite(read.id,doc.key,ev.locator||'',true);
        }
      });
      if(!hasEvCited&&callCited&&evidences.length>1&&read.id){
        const callDoc=upsertDoc({id:read.id,documentId:`call:${read.id}`,label:callLabel(read),title:'',sourceId:'',sourceName:'',serverId:read.serverId||'',used:true,readFull,citedIn:read.citedIn});
        if(callDoc)recordCite(read.id,callDoc.key,'',true);
      }
      continue;
    }
    const targets=(Array.isArray(read.targets)?read.targets:[]).map(t=>String(t||'').trim()).filter(Boolean);
    if(targets.length){
      const singleTarget=callCited&&targets.length===1;
      let first=null;
      for(const label of targets){
        const doc=upsertDoc({id:read.id||label,label,title:label,sourceId:'',sourceName:'',serverId:read.serverId||'',used:singleTarget,readFull,citedIn:singleTarget?read.citedIn:[]});
        if(!first)first=doc;
      }
      if(callCited&&read.id){
        if(singleTarget&&first)recordCite(read.id,first.key,'',true);
        else{
          const callDoc=upsertDoc({id:read.id,documentId:`call:${read.id}`,label:callLabel(read),title:'',sourceId:'',sourceName:'',serverId:read.serverId||'',used:true,readFull,citedIn:read.citedIn});
          if(callDoc)recordCite(read.id,callDoc.key,'',true);
        }
      }
      continue;
    }
    if(callCited){
      const doc=upsertDoc({id:read.id||'',documentId:read.id?`call:${read.id}`:'',label:callLabel(read),title:read.query||'',sourceId:'',sourceName:'',serverId:read.serverId||'',used:true,readFull,citedIn:read.citedIn});
      if(doc&&read.id)recordCite(read.id,doc.key,'',true);
    }
  }
  const usedDocs=[];
  let nextIdx=1;
  for(const cid of appearanceIds){
    const entry=citeEntries.get(cid);
    if(!entry)continue;
    const doc=docMap.get(entry.docKey);
    if(doc&&doc.used&&!doc.citeIndex){doc.citeIndex=nextIdx++;usedDocs.push(doc)}
  }
  for(const doc of docMap.values()){
    if(doc.used&&!doc.citeIndex){doc.citeIndex=nextIdx++;usedDocs.push(doc)}
  }
  const byCiteId=new Map();
  for(const [cid,entry] of citeEntries.entries()){
    const doc=docMap.get(entry.docKey);
    if(doc&&doc.citeIndex){
      const activeLocs=doc.citedLocators?.length?doc.citedLocators:doc.locators;
      byCiteId.set(cid,{citeIndex:doc.citeIndex,doc,locator:entry.locator||activeLocs?.[0]||''});
      const marker=`[[knowledge:${cid}]]`;
      if(textList.some(t=>String(t||'').includes(marker))&&!doc.citedIn.includes('节点输出'))doc.citedIn.push('节点输出');
      for(const art of artifacts||[]){
        const name=art?.path||art?.name;
        if(name&&String(art?.content||'').includes(marker)&&!doc.citedIn.includes(name))doc.citedIn.push(name);
      }
    }
  }
  const referencedDocs=[...docMap.values()].sort((a,b)=>{
    if(a.used!==b.used)return a.used?-1:1;
    if(a.used&&b.used)return a.citeIndex-b.citeIndex;
    if(a.readFull!==b.readFull)return a.readFull?-1:1;
    return a.order-b.order;
  });
  const hasUnavailableCalls=contentReads.some(r=>r.status==='unavailable');
  const allContentFailed=hasContentCalls&&contentReads.every(r=>r.status==='unavailable');
  const hasUnstructuredOnly=hasContentCalls&&referencedDocs.length===0&&contentReads.some(r=>r.status==='unstructured');
  return{usedDocs,referencedDocs,byCiteId,callCount:list.length,hasContentCalls,hasCatalogOnly:hasCatalogCalls&&!hasContentCalls,hasUnavailableCalls,allContentFailed,hasUnstructuredOnly};
}
function runKBCiteButtonHTML(citeId,summary,hasReads){
  if(!hasReads)return escapeHTML(`[[knowledge:${citeId}]]`);
  const tr=(zh,en)=>(window.lfT?window.lfT(zh,en):zh);
  const entry=summary?.byCiteId?.get(citeId);
  if(!entry)return `<span class="run-kb-cite is-unresolved" title="${escapeHTML(tr('未匹配到有效知识库证据','No matching knowledge evidence'))}">?</span>`;
  const tip=[entry.doc.sourceName||entry.doc.sourceId,entry.doc.label,entry.locator].filter(Boolean).join(' · ');
  return `<button type="button" class="run-kb-cite" data-kb-cite="${entry.citeIndex}" title="${escapeHTML(tip||entry.doc.label)}" aria-label="${escapeHTML(tr(`引用 [${entry.citeIndex}] ${entry.doc.label}`,`Citation [${entry.citeIndex}] ${entry.doc.label}`))}">${entry.citeIndex}</button>`;
}
function collapseRunAdjacentDuplicateCitations(text,summary){
  const raw=String(text||'');
  if(!raw.includes('[[knowledge:')||!summary?.byCiteId?.size)return raw;
  const runRe=/\[\[knowledge:[A-Za-z0-9_.-]+\]\](?:[ \t]*\[\[knowledge:[A-Za-z0-9_.-]+\]\])+/g;
  return replaceRunCiteMarkersOutsideCode(raw,seg=>seg.replace(runRe,run=>{
    const seen=new Set(),kept=[];
    for(const m of run.matchAll(/\[\[knowledge:([A-Za-z0-9_.-]+)\]\]/g)){
      const entry=summary.byCiteId.get(m[1]);
      if(entry){if(seen.has(entry.citeIndex))continue;seen.add(entry.citeIndex)}
      kept.push(m[0]);
    }
    return kept.join('');
  }));
}
function formatPlainTextWithKnowledgeCitations(text,summary,hasReads){
  const raw=hasReads?collapseRunAdjacentDuplicateCitations(text,summary):String(text||'');
  if(!hasReads||!raw.includes('[[knowledge:'))return escapeHTML(raw);
  const re=/\[\[knowledge:([A-Za-z0-9_.-]+)\]\]/g;
  let out='',last=0,m;
  while((m=re.exec(raw))!==null){
    if(m.index>last)out+=escapeHTML(raw.slice(last,m.index));
    out+=runKBCiteButtonHTML(m[1],summary,true);
    last=m.index+m[0].length;
  }
  if(last<raw.length)out+=escapeHTML(raw.slice(last));
  return out;
}
function replaceRunCiteMarkersOutsideCode(raw,replacer){
  if(!raw.includes('[[knowledge:'))return raw;
  const replaceSegment=seg=>{
    if(!seg.includes('[[knowledge:'))return seg;
    if(!seg.includes('`'))return replacer(seg);
    let out='',plainStart=0;
    for(let i=0;i<seg.length;){
      if(seg[i]!=='`'){i++;continue}
      let tickLen=0;
      while(i+tickLen<seg.length&&seg[i+tickLen]==='`')tickLen++;
      let closeIdx=-1;
      for(let j=i+tickLen;j<seg.length;){
        if(seg[j]!=='`'){j++;continue}
        let closeLen=0;
        while(j+closeLen<seg.length&&seg[j+closeLen]==='`')closeLen++;
        if(closeLen===tickLen){closeIdx=j+closeLen;break}
        j+=closeLen;
      }
      if(closeIdx>=0){out+=replacer(seg.slice(plainStart,i));out+=seg.slice(i,closeIdx);i=closeIdx;plainStart=i}
      else i+=tickLen;
    }
    out+=replacer(seg.slice(plainStart));
    return out;
  };
  const lines=raw.split('\n'),out=[];
  let fenceChar='',fenceLen=0;
  for(const line of lines){
    const trimmed=line.replace(/^ +/,''),leadingSpaces=line.length-trimmed.length;
    if(!fenceChar){
      if(leadingSpaces<=3&&trimmed.length>=3&&(trimmed[0]==='`'||trimmed[0]==='~')){
        const ch=trimmed[0];let cnt=0;
        while(cnt<trimmed.length&&trimmed[cnt]===ch)cnt++;
        if(cnt>=3&&(ch==='~'||!trimmed.slice(cnt).includes('`'))){fenceChar=ch;fenceLen=cnt;out.push(line);continue}
      }
      out.push(replaceSegment(line));
    }else{
      out.push(line);
      if(leadingSpaces<=3&&trimmed.length>=fenceLen&&trimmed[0]===fenceChar){
        let cnt=0;while(cnt<trimmed.length&&trimmed[cnt]===fenceChar)cnt++;
        if(cnt>=fenceLen&&trimmed.slice(cnt).trim()===''){fenceChar='';fenceLen=0}
      }
    }
  }
  return out.join('\n');
}
function formatRunTextForCopy(text,summary,hasReads){
  const raw=hasReads?collapseRunAdjacentDuplicateCitations(text,summary):String(text||'');
  if(!hasReads||!raw.includes('[[knowledge:'))return raw;
  const refsSeen=new Set();
  const formatted=replaceRunCiteMarkersOutsideCode(raw,seg=>seg.replace(/([ \t]*)\[\[knowledge:([A-Za-z0-9_.-]+)\]\]/g,(_,lead,id)=>{
    const entry=summary?.byCiteId?.get(id);
    if(!entry)return '';
    refsSeen.add(entry.citeIndex);
    return `${lead}[${entry.citeIndex}]`;
  }));
  const used=(summary?.usedDocs||[]).filter(d=>refsSeen.has(d.citeIndex));
  if(!used.length)return formatted;
  const tr=(zh,en)=>(window.lfT?window.lfT(zh,en):zh);
  const lines=used.map(d=>{
    const meta=runKBDocMetaText(d,true);
    return meta?`[${d.citeIndex}] ${d.label} (${meta})`:`[${d.citeIndex}] ${d.label}`;
  });
  return `${formatted}\n\n${tr('参考来源','References')}:\n${lines.join('\n')}`;
}
function renderMarkdownWithKnowledgeCitations(content,summary,hasReads){
  const raw=hasReads?collapseRunAdjacentDuplicateCitations(content,summary):String(content||'');
  if(!hasReads||!raw.includes('[[knowledge:'))return renderMarkdown(raw);
  let prefix='LFKBCITETOKEN';
  while(raw.includes(prefix))prefix+='X';
  const tokens=[];
  const masked=raw.replace(/\[\[knowledge:([A-Za-z0-9_.-]+)\]\]/g,(full,id)=>{
    const idx=tokens.length;
    tokens.push({full,id});
    return `${prefix}${idx}END`;
  });
  const html=renderMarkdown(masked);
  const skipRe=/(<pre\b[^>]*>[\s\S]*?<\/pre>|<code\b[^>]*>[\s\S]*?<\/code>|<a\b[^>]*>[\s\S]*?<\/a>|<[^>]+>)/gi;
  const tokRe=new RegExp(`${prefix}(\\d+)END`,'g');
  let out='',last=0,seg;
  while((seg=skipRe.exec(html))!==null){
    if(seg.index>last){
      out+=html.slice(last,seg.index).replace(tokRe,(m,i)=>{
        const entry=tokens[Number(i)];
        return entry?runKBCiteButtonHTML(entry.id,summary,true):m;
      });
    }
    out+=seg[0].replace(tokRe,(m,i)=>{
      const entry=tokens[Number(i)];
      return entry?escapeHTML(entry.full):m;
    });
    last=seg.index+seg[0].length;
  }
  if(last<html.length){
    out+=html.slice(last).replace(tokRe,(m,i)=>{
      const entry=tokens[Number(i)];
      return entry?runKBCiteButtonHTML(entry.id,summary,true):m;
    });
  }
  return out;
}
function runKBDocMetaText(doc,useCitedLocators=false){
  const tr=window.lfT||(zh=>zh);
  const src=doc.sourceName||doc.sourceId;
  const locs=useCitedLocators?(doc.citedLocators?.length?doc.citedLocators:doc.locators):doc.locators;
  const parts=[];
  if(src&&src!==doc.label)parts.push(tr(`知识库：${src}`,`Knowledge base: ${src}`));
  if(locs?.length)parts.push(tr(`片段：${locs.join('、')}`,`Excerpts: ${locs.join(', ')}`));
  return parts.join(' · ');
}
function nodeKnowledgeCardHTML(nr,nodeArtifacts=[],precomputedSummary=null){
  const tr=window.lfT||(zh=>zh);
  const reads=nodeKnowledgeReadsForAttempt(nr);
  if(!reads.length)return '';
  const summary=precomputedSummary||summarizeRunKnowledgeReads(reads,[displayNodeOutput(nr?.output||'')],nodeArtifacts,{live:nr?.status==='running'});
  const {usedDocs,referencedDocs,hasCatalogOnly,allContentFailed,hasUnstructuredOnly}=summary;
  const usedHTML=usedDocs.length?`<ol class="run-kb-list">${usedDocs.map(doc=>{
    const meta=runKBDocMetaText(doc,true);
    return `<li class="run-kb-item is-used-row" data-kb-doc-index="${doc.citeIndex}"><span class="run-kb-index">[${doc.citeIndex}]</span><div class="run-kb-doc"><strong data-i18n-data title="${escapeHTML(doc.label)}">${escapeHTML(doc.label)}</strong>${meta?`<small data-i18n-data title="${escapeHTML(meta)}">${escapeHTML(meta)}</small>`:''}${doc.citedIn?.length?`<small class="run-kb-cited-in"><span>引用位置：</span><span data-i18n-data>${escapeHTML(doc.citedIn.join('、'))}</span></small>`:''}</div>${doc.readFull?'<span class="hui-badge" data-size="sm" data-tone="info">已读正文</span>':''}</li>`;
  }).join('')}</ol>`:`<p class="run-kb-empty">${allContentFailed?'知识库检索调用失败，未能获取可用文档':referencedDocs.length?'未显式标注具体引用文档（以下为本轮检索/读取的候选文档）':hasUnstructuredOnly?'已检索到非结构化内容，未显式标注引用文档':hasCatalogOnly?'仅执行了知识库目录查询，未读取具体文档':'本次检索未命中可用文档'}</p>`;
  const limit=6;
  const hiddenCount=Math.max(0,referencedDocs.length-limit);
  const refsHTML=referencedDocs.length?`<div class="run-kb-section"><div class="run-kb-label"><span>本轮检索/读取文档</span> (${referencedDocs.length})</div><ul class="run-kb-list">${referencedDocs.map((doc,idx)=>{
    const meta=runKBDocMetaText(doc,false);
    const tone=doc.used?'success':doc.readFull?'info':'neutral';
    const badge=doc.used?tr(`[${doc.citeIndex}] 已用于回答`,`[${doc.citeIndex}] Cited in the reply`):doc.readFull?'已读正文 · 未引用':'仅检索未采用';
    return `<li class="run-kb-item${idx>=limit?' is-extra':''}"${idx>=limit?' hidden':''}><div class="run-kb-doc"><strong data-i18n-data title="${escapeHTML(doc.label)}">${escapeHTML(doc.label)}</strong>${meta?`<small data-i18n-data title="${escapeHTML(meta)}">${escapeHTML(meta)}</small>`:''}</div><span class="hui-badge" data-size="sm" data-tone="${tone}">${escapeHTML(badge)}</span></li>`;
  }).join('')}</ul>${hiddenCount?`<button type="button" class="run-kb-more" data-kb-toggle-refs="0" data-kb-hidden-count="${hiddenCount}">${tr(`展开其余 ${hiddenCount} 篇`,`Show ${hiddenCount} more documents`)}</button>`:''}</div>`:'';
  const traceHTML=`<details class="run-kb-trace"><summary>${tr(`检索调用明细 · ${reads.length}`,`Search calls (${reads.length})`)}</summary>${reads.map(read=>{
    const citedEvs=(read.evidences||[]).filter(ev=>ev?.cited);
    const evPart=citedEvs.length?tr(`引用 ${citedEvs.length} 条`,`Cited: ${citedEvs.length}`):read.evidences?.length?tr(`命中 ${read.evidences.length} 条`,`Matches: ${read.evidences.length}`):read.targets?.length?`${tr("命中：","Matches: ")}<span data-i18n-data>${escapeHTML(read.targets.join(tr("、",", ")))}</span>`:'';
    const head=[read.serverId,read.query?`${read.tool} ("${read.query}")`:read.tool].filter(Boolean).join(' · ');
    const segs=[`<span data-i18n-data>${escapeHTML(head)}</span>`];
    if(evPart)segs.push(evPart);
    if(read.status)segs.push(`<span data-i18n-data>${escapeHTML(read.status)}</span>`);
    if(read.cited)segs.push('<span>回答已引用</span>');
    if(read.warning)segs.push(`<span data-i18n-data>${escapeHTML(read.warning)}</span>`);
    return `<p>${segs.join(' · ')}</p>`;
  }).join('')}</details>`;
  return `<section class="run-kb-card" aria-label="知识库来源"><header class="run-kb-head"><b>知识库来源</b><span>${tr(`实际使用 ${usedDocs.length} 篇 · 检索读取 ${referencedDocs.length} 篇`,`Cited: ${usedDocs.length} · Retrieved: ${referencedDocs.length}`)}</span></header><div class="run-kb-section"><div class="run-kb-label">实际用于回答/产出</div>${usedHTML}</div>${refsHTML}${traceHTML}</section>`;
}
function artifactKnowledgeFooterHTML(reads,summary){
  const tr=window.lfT||(zh=>zh);
  if(!reads?.length)return '';
  const {usedDocs,referencedDocs,allContentFailed,hasUnstructuredOnly}=summary;
  const body=usedDocs.length?`<ol class="run-kb-list">${usedDocs.map(doc=>{
    const meta=runKBDocMetaText(doc,true);
    return `<li class="run-kb-item is-used-row" data-kb-doc-index="${doc.citeIndex}"><span class="run-kb-index">[${doc.citeIndex}]</span><div class="run-kb-doc"><strong data-i18n-data>${escapeHTML(doc.label)}</strong>${meta?`<small data-i18n-data>${escapeHTML(meta)}</small>`:''}</div></li>`;
  }).join('')}</ol>`:`<p class="run-kb-empty">${allContentFailed?'知识库检索调用失败，未能获取可用文档':referencedDocs.length?tr(`本产物未显式标注引用标记 · 本轮共检索 ${referencedDocs.length} 篇`,`This artifact has no explicit citations. Retrieved documents: ${referencedDocs.length}.`):hasUnstructuredOnly?'已检索到非结构化内容，未显式标注引用文档':'本轮检索未命中可用文档'}</p>`;
  return `<section class="run-kb-artifact-cites" aria-label="产物引用来源"><header class="run-kb-head"><b>知识库引用来源</b><span>${tr(`实际使用 ${usedDocs.length} 篇 · 检索读取 ${referencedDocs.length} 篇`,`Cited: ${usedDocs.length} · Retrieved: ${referencedDocs.length}`)}</span></header>${body}</section>`;
}
function bindKnowledgeCiteInteractions(host){
  if(!host)return;
  const tr=(zh,en)=>(window.lfT?window.lfT(zh,en):zh);
  host.querySelectorAll('[data-kb-cite]').forEach(btn=>{
    btn.onclick=()=>{
      const idx=btn.dataset.kbCite;
      const target=host.querySelector(`[data-kb-doc-index="${CSS.escape(String(idx))}"]`);
      if(!target)return;
      host.querySelectorAll('.run-kb-item.is-highlighted').forEach(el=>el.classList.remove('is-highlighted'));
      target.classList.add('is-highlighted');
      target.scrollIntoView?.({behavior:'smooth',block:'nearest'});
      window.clearTimeout(host._kbHighlightTimer);
      host._kbHighlightTimer=window.setTimeout(()=>target.classList.remove('is-highlighted'),2000);
    };
  });
  host.querySelectorAll('[data-kb-toggle-refs]').forEach(btn=>{
    btn.onclick=()=>{
      const expanded=btn.dataset.kbToggleRefs==='1';
      const next=!expanded;
      btn.dataset.kbToggleRefs=next?'1':'0';
      const sec=btn.closest('.run-kb-section');
      sec?.querySelectorAll('.run-kb-item.is-extra').forEach(el=>{el.hidden=!next});
      const cnt=btn.dataset.kbHiddenCount||'0';
      btn.textContent=next?tr('收起','Collapse'):tr(`展开其余 ${cnt} 篇`,`Show ${cnt} more documents`);
    };
  });
}
function knowledgeArtifactCitations(event){
  if(event.name!=='knowledge.call')return '';
  const readId=event.attributes?.knowledgeReadId;
  const nodeReads=state.activeRun?.nodes?.[event.nodeId]?.knowledgeReads||[];
  const read=readId?nodeReads.find(r=>r.id===readId):null;
  const query=event.attributes?.query||read?.query||'';
  const targets=Array.isArray(event.attributes?.targets)&&event.attributes.targets.length?event.attributes.targets:(Array.isArray(read?.targets)?read.targets:[]);
  const evidences=Array.isArray(read?.evidences)?read.evidences:[];
  const hits=event.attributes?.hits;
  const parts=[];
  if(read?.status)parts.push(`<span>状态：</span><span data-i18n-data>${escapeHTML(read.status)}</span>`);
  if(query)parts.push(`<span>检索词：</span><span data-i18n-data>${escapeHTML(query)}</span>`);
  const formatEv=ev=>{
    const name=ev.title||ev.documentId||ev.sourceId||ev.id;
    const label=ev.sourceName&&ev.sourceName!==name?`${ev.sourceName} / ${name}`:name;
    return `<span data-i18n-data>${escapeHTML(label)}</span>`;
  };
  if(evidences.length){
    const citedEvs=evidences.filter(ev=>ev.cited);
    if(citedEvs.length){
      parts.push(`<span>实际使用：</span>${citedEvs.slice(0,5).map(ev=>{
        const where=ev.citedIn?.length?` (<span data-i18n-data>${escapeHTML(ev.citedIn.join('、'))}</span>)`:'';
        return formatEv(ev)+where;
      }).join('、')}`);
    }
    const retrievedList=evidences.slice(0,5).map(ev=>ev.cited?`${formatEv(ev)}<span>（已引用）</span>`:formatEv(ev));
    parts.push(`<span>检索命中：</span>${retrievedList.join('、')}`);
  }else if(targets.length){
    parts.push(`<span>检索命中：</span><span data-i18n-data>${escapeHTML(targets.join('、'))}</span>`);
  }else if(typeof hits==='number'&&hits>0){
    parts.push(`命中 ${hits} 条`);
  }
  if(read?.warning)parts.push(`<span>提示：</span><span data-i18n-data>${escapeHTML(read.warning)}</span>`);
  const markers=[...(readId?[`[[knowledge:${readId}]]`]:[]),...evidences.map(ev=>`[[knowledge:${ev.id}]]`)];
  const artifacts=markers.length?(state.activeRun?.artifacts||[]).filter(a=>a.nodeId===event.nodeId && a.attempt===event.attributes.attempt && markers.some(m=>a.content?.includes(m))):[];
  if(artifacts.length)parts.push('产物已引用 · '+artifacts.map(a=>escapeHTML(a.name)).join('、'));
  return parts.length?parts.map(p=>`<p>${p}</p>`).join(''):'';
}
const RUN_TRACE_TITLES={
  'agent.completed':['Agent 执行结束','Agent execution ended'],
  'agent.initialized':['Agent 会话已就绪','Agent session ready'],
  'agent.output':['Agent 输出','Agent output'],
  'agent.reasoning':['模型公布的推理摘要','Model-reported reasoning summary'],
  'artifact.published':['已保存节点产物','Node artifact saved'],
  'artifact.contract.validated':['产物校验通过','Artifact validation passed'],
  'gate.mr.failed':['合并请求验收失败','PR validation failed'],
  'gate.mr.passed':['合并请求验收通过','PR validation passed'],
  'gate.submit.received':['已提交节点结论','Node result submitted'],
  'model.error':['模型服务返回错误','Model service error'],
  'node.commit.failed':['保存代码提交失败','Could not save the commit'],
  'process.finished':['执行进程已结束','Process ended'],
  'process.start_failed':['执行进程启动失败','Process could not start'],
  'process.started':['已启动执行进程','Process started'],
  'repository.checked_out':['仓库已就绪','Repository ready'],
  'route.decided':['已选择后续步骤','Next steps selected'],
  'run.parked':['工作区已暂停占用','Workspace parked'],
  'run.resumed':['运行已恢复','Run resumed'],
  'runner.claimed':['执行机器已接单','Execution machine claimed the run'],
  'runner.completed':['执行机器已结束执行','Execution machine finished'],
  'runner.dispatch':['已派发到执行机器','Dispatched to execution machine'],
  'runner.started':['执行机器开始运行','Execution machine started'],
  'sandbox.closed':['隔离环境已关闭','Sandbox closed'],
  'sandbox.created':['隔离环境已就绪','Sandbox ready'],
  'script.completed':['脚本执行结束','Script finished'],
  'sop.child.started':['子 LOOP 已启动','Child LOOP started'],
  'usage.final':['模型用量已统计','Model usage recorded'],
};
function runTraceNodeName(nodeId,runId){
  const active=state.activeRun;
  const run=runId&&active?.id!==runId?childRunState(runId):active;
  return run?.workflowSnapshot?.nodes?.find(node=>node.id===nodeId)?.name||'';
}
function telemetryTitle(e){
  let label=Object.hasOwn(RUN_TRACE_TITLES,e.name)?RUN_TRACE_TITLES[e.name]:null;
  if(e.name==='model.request')label=e.phase==='finish'?['模型调用结束','Model call ended']:['开始调用模型','Calling model'];
  if(e.category==='tool')label=e.phase==='finish'?(e.level==='error'?['工具调用失败','Tool failed']:['工具调用结束','Tool call ended']):['调用工具','Calling tool'];
  if(e.level==='error'){
    if(e.name==='agent.completed')label=['Agent 执行失败','Agent execution failed'];
    if(e.name==='process.finished')label=['执行进程失败','Process failed'];
    if(e.name==='script.completed')label=['脚本失败','Script failed'];
  }
  if(!label)label=Object.hasOwn(RUN_TRACE_CATEGORIES,e.category)?RUN_TRACE_CATEGORIES[e.category]:['运行事件','Run event'];
  return lfT(label[0],label[1]);
}
function telemetryItemHTML(e){
  const details=Boolean(state.runTelemetryDetails);
  const hook=isHookAdapter(e.source?.adapter),tag=hook?'Hook':isOTLPAdapter(e.source?.adapter)?'OTEL':'';
  const title=telemetryTitle(e);
  const repository=e.attributes?.repositoryName||e.attributes?.repositoryDir||e.attributes?.repositoryId||'';
  const node=details?e.nodeId:runTraceNodeName(e.nodeId,e.runId);
  const code=details?[e.name,e.phase,e.toolCallId].filter(Boolean).join(' · '):'';
  const note=String(e.message||'').trim();
  const message=details||['output','reasoning'].includes(e.category)?note:note.split('\n')[0].slice(0,320);
  return `<article class="telemetry-event ${escapeHTML(e.category||'')}"><time>${new Date(e.timestamp).toLocaleTimeString()}</time><span class="telemetry-category">${escapeHTML(telemetryLabel(e))}${tag?`<em class="adapter-tag">${tag}</em>`:''}</span><div><b data-i18n-data>${escapeHTML(title)}</b>${message?`<p class="msg" data-i18n-data>${escapeHTML(message)}</p>`:''}${traceArtifactPreviewHTML(e)}${knowledgeArtifactCitations(e)}${details&&hook?hookTraceDetails(e):''}<small data-i18n-data>${[node,repository,hook&&e.source?.provider,e.model].filter(Boolean).map(escapeHTML).join(' · ')}</small>${code?`<small class="telemetry-event-code"><code>${escapeHTML(code)}</code></small>`:''}</div></article>`;
}
function traceArtifactPreviewHTML(event){
  if(event.category!=='artifact'||event.name!=='artifact.published')return '';
  const runId=event.runId||state.runTelemetry?.runId||state.activeRun?.id;
  if(!runId)return '';
  let artifactId=event.attributes?.artifactId;
  if(!artifactId&&event.attributes?.path&&event.nodeId){
    const run=state.activeRun?.id===runId?state.activeRun:childRunState(runId);
    const matches=(run?.artifacts||[]).filter(a=>a.nodeId===event.nodeId&&a.path===event.attributes.path);
    if(matches.length===1)artifactId=matches[0].id;
  }
  return typeof artifactId==='string'&&artifactId
    ?`<button type="button" class="button ghost small trace-artifact-preview" data-review-run="${escapeHTML(runId)}" data-review-artifact="${escapeHTML(artifactId)}" data-i18n-data>${lfT('预览产物','Preview artifact')}</button>`:'';
}
function runDetailLevelButton(detail,attr){
  return `<button type="button" class="button ghost small" ${attr} aria-pressed="${Boolean(detail)}" data-i18n-data>${detail?lfT('切换到简洁视图','Show summary'):lfT('显示技术细节','Show technical details')}</button>`;
}
function telemetryFeedHTML(events,adapter){
  return [...events].reverse().map(telemetryItemHTML).join('')||`<div class="empty-inline"><p>${telemetryEmptyHint(adapter)}</p></div>`;
}
async function loadRunLogs(runId,nodeId,more=false){
  const current=state.runLogs;
  const same=current&&current.runId===runId&&current.nodeId===nodeId;
  if((more&&!same)||(!more&&same&&current.loading))return;
  const params=new URLSearchParams({limit:'100'});
  if(nodeId)params.set('nodeId',nodeId);
  if(more&&current.nextBefore)params.set('before',String(current.nextBefore));
  const prev=same?current.items||[]:[];
  if(!more)state.runLogs={...(same?current:{runId,nodeId}),items:prev,loaded:!!prev.length,loading:true};
  const request=state.runLogs;
  try{
    const data=await api(`/api/runs/${encodeURIComponent(runId)}/logs?${params}`,{silent:true});
    if(state.runLogs!==request)return;
    const incoming=data.logs||[];
    const items=more?mergeSeqItems(incoming,prev,l=>l.sequence):mergeSeqItems(prev,incoming,l=>l.sequence);
    const seqs=items.map(l=>Number(l.sequence||0));
    state.runLogs={runId,nodeId,items,loaded:true,loading:false,hasMore:!!data.hasMore||(!more&&incoming.length>=100),nextBefore:data.nextBefore||(seqs.length?Math.min(...seqs.filter(Boolean)):0),maxSeq:seqs.length?Math.max(...seqs):0};
    if(state.activeRun&&runObservationTarget(state.activeRun).runId===runId){const host=$('#runDetail');if(host?.dataset.runId===state.activeRun.id)patchRunObservations(state.activeRun,host);else renderRunDetail(state.activeRun)}
  }catch(e){if(state.runLogs===request){request.loading=false;toast(e.message,'err')}}
}
async function loadRunTelemetry(runId,nodeId,more=false){
  const adapter=state.runTelemetryAdapter||'live';
  const current=state.runTelemetry;
  const same=current&&current.runId===runId&&current.nodeId===nodeId&&current.adapter===adapter;
  if((more&&!same)||(!more&&same&&current.loading))return;
  const params=new URLSearchParams({limit:'100',adapter});
  if(nodeId)params.set('nodeId',nodeId);
  if(more&&current.nextBefore)params.set('before',String(current.nextBefore));
  const prev=same?current.items||[]:[];
  if(!more)state.runTelemetry={...(same?current:{runId,nodeId,adapter}),items:prev,loaded:!!prev.length,loading:true};
  const request=state.runTelemetry;
  try{
    const data=await api(`/api/runs/${encodeURIComponent(runId)}/telemetry?${params}`,{silent:true});
    if(state.runTelemetry!==request)return;
    const incoming=data.events||[];
    const items=more?mergeSeqItems(incoming,prev,e=>e.sequence):mergeSeqItems(prev,incoming,e=>e.sequence);
    const seqs=items.map(e=>Number(e.sequence||0));
    state.runTelemetry={runId,nodeId,adapter,items,loaded:true,loading:false,hasMore:!!data.hasMore||(!more&&incoming.length>=100),nextBefore:data.nextBefore||(seqs.length?Math.min(...seqs.filter(Boolean)):0),maxSeq:seqs.length?Math.max(...seqs):0};
    if(state.activeRun&&runObservationTarget(state.activeRun).runId===runId){const host=$('#runDetail');if(host?.dataset.runId===state.activeRun.id)patchRunObservations(state.activeRun,host);else renderRunDetail(state.activeRun)}
  }catch(e){if(state.runTelemetry===request){request.loading=false;toast(e.message,'err')}}
}
function ensureRunPages(runId,nodeId){
  if(!runId)return;
  if(!(state.runLogs?.runId===runId&&state.runLogs.nodeId===nodeId&&(state.runLogs.loaded||state.runLogs.loading)))loadRunLogs(runId,nodeId,false);
  const adapter=state.runTelemetryAdapter||'live';
  if(!(state.runTelemetry?.runId===runId&&state.runTelemetry.nodeId===nodeId&&state.runTelemetry.adapter===adapter&&(state.runTelemetry.loaded||state.runTelemetry.loading)))loadRunTelemetry(runId,nodeId,false);
}
const RUN_TRACE_CATEGORIES={
  lifecycle:['执行进度','Execution progress'],hook:['Hook 执行','Hook execution'],
  script:['脚本','Script'],model:['模型调用','Model call'],reasoning:['推理摘要','Reasoning summary'],
  output:['输出','Output'],tool:['工具','Tool'],usage:['Token 用量','Token usage'],
  process:['进程','Process'],verification:['验收','Validation'],sandbox:['隔离环境','Sandbox'],
  artifact:['交付物','Artifact'],workspace:['工作区','Workspace'],orchestration:['流程','Workflow'],
  preview:['预览','Preview'],mcp:['MCP 服务','MCP service'],error:['执行错误','Execution error'],
};
function telemetryLabel(e){
  const [zh,en]=Object.hasOwn(RUN_TRACE_CATEGORIES,e.category)?RUN_TRACE_CATEGORIES[e.category]:['事件','Event'];
  return lfT(zh,en);
}
function matchTelemetryAdapter(e,view){
  const a=e?.source?.adapter||'';
  if(!view||view==='all')return true;
  if(view==='hooks')return isHookAdapter(a);
  if(view==='otel')return isOTLPAdapter(a);
  if(view==='live')return !isHookAdapter(a)&&!isOTLPAdapter(a);
  return a===view;
}
function telemetrySectionTitle(adapter,all=false){return ({live:all?lfT('运行实时轨迹','Live run trace'):'节点实时轨迹',hooks:'Hook 轨迹',otel:'OTEL 轨迹'})[adapter]||'节点轨迹'}
function telemetryEmptyHint(adapter,all=false){
  if(all&&adapter==='live')return lfT('本次运行没有实时轨迹','No live trace for this run');
  if(adapter==='hooks')return lfT('此步骤尚未收到 Hook 事件。支持 Hook 的 CLI 触发角色级 Hook 后会在这里显示。','No Hook events have arrived for this step. Role-level Hook events from supported CLIs appear here.');
  if(adapter==='otel')return lfT('此步骤尚未收到 OTEL span。可检查所用 CLI 的 OTLP 导出配置。','No OTEL spans have arrived for this step. Check the CLI’s OTLP export configuration.');
  return lfT('此步骤尚未上报实时事件。可切到 Worker 日志查看已采集的输出。','No live events have been reported for this step. Check Worker logs for captured output.');
}
function runWorkerLogsHTML(items,emptyHint){
  return visibleWorkerLogs(items).map(logLineHTML).join('')||`<div class="empty-inline"><p>${escapeHTML(emptyHint || lfT('此步骤尚未收到 Worker 日志。','No Worker logs have arrived for this step.'))}</p></div>`;
}
function telemetrySourceTabs(adapter,attr){
  return `<div class="trace-source-tabs">${[['live','实时'],['hooks','Hook'],['otel','OTEL']].map(([id,label])=>`<button type="button" class="${adapter===id?'active':''}" ${attr}="${id}">${label}</button>`).join('')}</div>`;
}
function captureScrollBox(el){if(!el)return null;return {top:el.scrollTop,left:el.scrollLeft,stick:(el.scrollHeight-el.clientHeight-el.scrollTop)<72}}
function restoreScrollBox(el,saved,fallbackBottom){if(!el)return;if(saved){el.scrollTop=saved.stick?el.scrollHeight:saved.top;if(saved.left!=null)el.scrollLeft=saved.left;return}if(fallbackBottom)el.scrollTop=el.scrollHeight}
function resetRunScroll(runId){state.uiScroll={runId,nodeId:'',graphLeft:0,feedTop:0,telTop:0,mainTop:0,feedStick:true,telStick:true}}
function bindRunScrollLocks(host,runId,nodeId){
  if(!state.uiScroll||state.uiScroll.runId!==runId)resetRunScroll(runId);
  if(state.uiScroll.nodeId!==nodeId){state.uiScroll.nodeId=nodeId;state.uiScroll.feedTop=0;state.uiScroll.telTop=0;state.uiScroll.feedStick=true;state.uiScroll.telStick=true}
  const graph=host.querySelector('.run-graph'),feed=host.querySelector('.worker-log-feed'),tel=host.querySelector('.telemetry-feed'),main=host.querySelector('.run-detail-main');
  if(graph){graph.scrollLeft=state.uiScroll.graphLeft||0;graph.onscroll=()=>{state.uiScroll.graphLeft=graph.scrollLeft}}
  if(main){main.scrollTop=state.uiScroll.mainTop||0;main.onscroll=()=>{state.uiScroll.mainTop=main.scrollTop}}
  const bindBottom=(el,key,stickKey)=>{if(!el)return;el.scrollTop=state.uiScroll[stickKey]?el.scrollHeight:state.uiScroll[key];el.onscroll=()=>{state.uiScroll[key]=el.scrollTop;state.uiScroll[stickKey]=(el.scrollHeight-el.clientHeight-el.scrollTop)<72}};
  bindBottom(feed,'feedTop','feedStick');
  // Telemetry is rendered newest-first, so its live edge is the top rather
  // than the bottom used by chronological Worker logs.
  if(tel){tel.scrollTop=state.uiScroll.telStick?0:state.uiScroll.telTop;tel.onscroll=()=>{state.uiScroll.telTop=tel.scrollTop;state.uiScroll.telStick=tel.scrollTop<72}}
}
function liveUsageHTML(r){
  const usage=r.usage||{};
  return `<span>资源消耗</span><b>${formatTokens(usage.totalTokens)} tokens · ${r.toolCalls||0} tools</b><small>${formatTokens(usage.inputTokens)} 输入 / ${formatTokens(usage.outputTokens)} 输出 · cache ${formatTokens(usage.cacheReadTokens)} 命中 / ${formatTokens(usage.cacheWriteTokens)} 写入 · $${Number(usage.costUsd||0).toFixed(4)}</small><small class="usage-source">实时 stream-json · Hook / OTEL 只进轨迹</small>`;
}
function skipReasonText(nr,wf,node){
  const raw=String(nr?.skipReason||'上游分支未被选中');
  const upstream=(wf?.nodes||[]).filter(n=>n.id);
  // Match the upstream id before looking for delimiters. Payloads may also
  // contain a plausible reason ending, so try each ending before rewriting.
  function* details(rest){
    const fixed=rest.match(/^(?: 已跳过（| 已跳过(?=；|）|$)| 已命中其他条件，未选择默认分支(?=；|）|$))/)?.[0];
    if(fixed){yield fixed;return}
    if(rest.startsWith(' 路由 [')){
      for(const match of rest.matchAll(/\] 未选择此分支(?=；|）|$)/g))yield rest.slice(0,match.index+match[0].length);
    }else if(rest.startsWith(' 的产物 ')){
      // Scan marker positions independently: one quoted value can contain a
      // marker that would terminate a different, equally valid interpretation.
      const marker=' 未匹配条件 ';
      const value=/(?:"(?:\\.|[^"\\])*"|true|false|null|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)(?=；|）|$)/y;
      for(let i=rest.indexOf(marker);i!==-1;i=rest.indexOf(marker,i+1)){
        value.lastIndex=i+marker.length;
        if(value.test(rest))yield rest.slice(0,value.lastIndex);
      }
    }
  }
  const parents=Array.isArray(wf?.edges)?new Map():null;
  for(const {source,target} of wf?.edges||[]){
    if(!parents.has(target))parents.set(target,new Set());
    parents.get(target).add(source);
  }
  // Check complete, graph-consistent interpretations. A longer ID can look
  // like two joined reasons; rewriting only a unique parse avoids guessing.
  // Bound the search and preserve the original text if it cannot finish.
  let remaining=512, matches=0, text='';
  function parse(offset,targets,formatted,afterReason){
    if(matches>1||remaining<0)return;
    if(--remaining<0)return;
    if(offset===raw.length){
      if(afterReason&&targets.length===1){matches++;text=formatted}
      return;
    }
    const rest=raw.slice(offset);
    if(afterReason){
      if(rest[0]==='；')parse(offset+1,targets,formatted+'；',false);
      if(rest[0]==='）'&&targets.length>1)parse(offset+1,targets.slice(0,-1),formatted+'）',true);
      return;
    }
    const target=targets[targets.length-1];
    for(const {id,name} of upstream){
      if(matches>1||remaining<0)return;
      if((parents&&target&&!parents.get(target)?.has(id))||!rest.startsWith(id))continue;
      for(const detail of details(rest.slice(id.length))){
        const nested=detail===' 已跳过（';
        parse(offset+id.length+detail.length,nested?[...targets,id]:targets,formatted+(name||id)+detail,!nested);
        if(matches>1||remaining<0)return;
      }
    }
  }
  parse(0,[node?.id],'',false);
  if(matches!==1||remaining<0)return raw;
  const current=node?.name||'';
  return current&&text!==raw?lfT(`上游${text}，因此跳过 ${current}`,`Upstream ${text}; skipped ${current}`):text;
}
function gateResultCardHTML(nr,nodeType,wf,node){
  if(runRecoveryKind(nr))return '';
  if(nr?.status==='skipped')return `<div class="node-skip-reason"><strong>跳过原因</strong><p>${escapeHTML(skipReasonText(nr,wf,node))}</p></div>`;
  const gate=nr?.gateResult;
  if(gate&&nr.status==='waiting_approval'){
    const findings=(gate.findings||[]).map(f=>`<li><b>${escapeHTML(f.title||'待确认项')}</b>${f.evidence?`<p>${escapeHTML(f.evidence)}</p>`:''}</li>`).join('');
    return `<div class="node-decision human"><b>等待人工确认</b><div><strong>需要确认</strong><p>${escapeHTML(gate.actionRequired||'请结合节点产物和执行证据作出判断。')}</p></div><div><strong>Agent 判断依据</strong><p>${escapeHTML(gate.reason||'未提供')}</p></div>${gate.summary?`<div><strong>摘要</strong><p>${escapeHTML(gate.summary)}</p></div>`:''}${findings?`<ul>${findings}</ul>`:''}</div>`;
  }
  if(gate&&nr.status==='failed'){
    const findings=(gate.findings||[]).map(f=>`<li><b>${escapeHTML(f.title||'失败项')}</b>${f.evidence?`<p>${escapeHTML(f.evidence)}</p>`:''}</li>`).join('');
    // Only fail/rework decisions explain the failure in the agent's own words.
    // When the node failed with a pass/human decision (artifact contract or
    // command gate failed afterwards), nr.error is the real failure reason and
    // gate.reason ("任务已完成") must not mask it.
    const agentOwnsFailure=gate.decision==='fail'||gate.decision==='rework';
    const reason=agentOwnsFailure?(gate.reason||nr.error||'未提供'):(nr.error||'未提供');
    const terminalNote=agentOwnsFailure?'':`<strong>Agent 终态</strong><p>${gate.decision==='pass'?'pass：Agent 认为任务已完成，但节点客观校验未通过':'Agent 提交了 '+escapeHTML(gate.decision||'未知终态')+'，节点随后失败'}</p>`;
    return `<div class="node-error"><b>执行失败</b><div class="node-error-detail"><strong>失败原因</strong><p>${escapeHTML(reason)}</p>${credentialActionHTML(reason)}${terminalNote}${gate.summary?`<strong>摘要</strong><p>${escapeHTML(gate.summary)}</p>`:''}${findings?`<ul>${findings}</ul>`:''}</div></div>`;
  }
  if(nr?.status!=='failed')return '';
  const error=nr.error||'';
  const script=nodeType==='script'||nodeType==='command';
  let outputHTML='';
  if(script&&(!error||/(?:^|:\s*)exit status \d+\s*$/.test(error))){
    const output=(nr.outputTail||nr.output||'').trim();
    // Runs recorded before failed scripts stopped storing the "no stdout"
    // summary would otherwise show that summary as the script's output.
    if(output&&!/^# 脚本执行结果\n[\s\S]*- 标准输出：无$/.test(output)){
      const tail=output.slice(-600).replace(/^[\uDC00-\uDFFF]/,'').split(/\r?\n/).slice(-5).join('\n');
      outputHTML=`<div class="node-error-detail"><strong>${lfT('脚本末尾输出','Last script output')}</strong><pre>${nr.outputTail||tail!==output?'…':''}${escapeHTML(tail)}</pre></div>`;
    }
  }
  const reason=error||(!outputHTML?lfT('未记录失败原因，请查看此节点的 Worker 日志。','No failure reason was recorded. Check the Worker logs for this node.'):'');
  return `<div class="node-error"><b>执行失败</b>${reason?`<pre>${escapeHTML(reason)}</pre>`:''}${outputHTML}${credentialActionHTML(error)}</div>`;
}
function unescapeJSONString(body){
  const attempt=value=>{try{return JSON.parse('"'+value+'"')}catch{return null}};
  let text=attempt(body);
  if(text==null){
    const cut=body.replace(/\\+$/,slash=>slash.length%2?slash.slice(0,-1):slash);
    text=attempt(cut);
  }
  return text==null?body.replace(/\\n/g,'\n').replace(/\\t/g,'\t').replace(/\\"/g,'"').replace(/\\\\/g,'\\'):text;
}
function prettyIfJSON(value){
  const text=String(value??'');
  const trimmed=text.trim();
  if(!trimmed.startsWith('{')&&!trimmed.startsWith('['))return text;
  try{return JSON.stringify(JSON.parse(trimmed),null,2)}catch{return text}
}
function assistantMessageText(message){
  if(!message||typeof message!=='object')return '';
  const content=message.content;
  if(typeof content==='string')return content;
  if(!Array.isArray(content))return '';
  return content.map(block=>{
    if(!block)return '';
    if(typeof block==='string')return block;
    if(block.type==='text'||block.type==='output_text')return block.text||'';
    return '';
  }).filter(Boolean).join('\n');
}
function looseProtocolText(raw){
  const trimmed=String(raw||'').trim();
  if(!trimmed.startsWith('{'))return '';
  if(!/"role"\s*:\s*"assistant"|"type"\s*:\s*"(?:assistant|result|agent_message)"/.test(trimmed))return '';
  const result=raw.match(/"result"\s*:\s*"((?:\\.|[^"\\])*)/);
  const text=raw.match(/"text"\s*:\s*"((?:\\.|[^"\\])*)/);
  const body=(result&&result[1])||(text&&text[1])||'';
  return body?unescapeJSONString(body):'';
}
function displayNodeOutput(raw){
  const text=String(raw??'');
  const trimmed=text.trim();
  if(!trimmed)return '';
  let resultText='',lastAssistant='',sawProtocol=false;
  for(const line of trimmed.split(/\r?\n/)){
    const item=line.trim();
    if(!item.startsWith('{'))continue;
    let obj;
    try{obj=JSON.parse(item)}catch{continue}
    if(!obj||typeof obj!=='object')continue;
    if(obj.type==='result'&&typeof obj.result==='string'){
      sawProtocol=true;
      if(obj.result.trim())resultText=obj.result;
      continue;
    }
    const message=obj.message&&typeof obj.message==='object'?obj.message:obj;
    if(obj.type==='assistant'||message.role==='assistant'){
      const extracted=assistantMessageText(message);
      if(extracted){sawProtocol=true;lastAssistant=extracted}
      continue;
    }
    const itemBody=obj.item&&typeof obj.item==='object'?obj.item:obj;
    if((obj.type==='agent_message'||itemBody.type==='agent_message')&&typeof itemBody.text==='string'&&itemBody.text.trim()){
      sawProtocol=true;
      lastAssistant=itemBody.text;
    }
  }
  const chosen=resultText||(sawProtocol?lastAssistant:'')||looseProtocolText(trimmed);
  return prettyIfJSON(chosen||text);
}
function inspectorNeedsRefresh(host,r){
  const selected=state.selectedRunNode,nr=runNodeForDisplay(r,r.nodes?.[selected]);
  if((nr.status==='skipped')!==Boolean(host.querySelector('.node-skip-reason')))return true;
  const pausedPanel=host.querySelector('.paused-run-callout');
  const needsPausedPanel=r.kind!=='workspace'&&!runIsGroupMode(r)&&pausedPanelApplies(r);
  if(needsPausedPanel!==Boolean(pausedPanel))return true;
  if(pausedPanel){
    const hasContextField=Boolean(pausedPanel.querySelector('[data-human-context]'));
    if(hasContextField!==isRunPausedForAgent(r))return true;
  }
  const output=host.querySelector('.node-output');
  if(nr.output&&(!output||output.classList.contains('empty')))return true;
  if(nr.output){const pre=output.querySelector('pre');if(pre&&(pre.dataset.outputRaw??pre.textContent)!==displayNodeOutput(nr.output))return true}
  if(!nr.output&&output&&!output.classList.contains('empty'))return true;
  const inspector=host.querySelector('.node-inspector');
  if(inspector&&(inspector.dataset.kbSig||'')!==nodeKnowledgeSignature(nr))return true;
  const arts=(r.artifacts||[]).filter(a=>a.nodeId===selected);
  if(arts.length!==host.querySelectorAll('.node-artifact-card').length)return true;
  const hasCallout=Boolean(host.querySelector('.approval-callout,.node-decision,.node-error'));
  const needsCallout=nr.status==='waiting_approval'||nr.status==='failed';
  return needsCallout&&!hasCallout;
}
function selectRunNode(nodeId,{scrollToDrill=true}={}){
  if(!nodeId)return;
  const same=state.selectedRunNode===nodeId;
  if(same&&!scrollToDrill)return;
  state.selectedRunNode=nodeId;
  if(!same){
    state.runLogs=null;
    state.runTelemetry=null;
    state.runObservationScope='';
    state.runNodeProtoIndex=0;
  }
  const run=state.activeRun;if(!run)return;
  state._scrollToDrill=scrollToDrill;
  renderRunDetail(run);
}
/** 仅为实际执行中的节点显示动效，排除暂停、取消与子流程待确认。 */
function nodeInspectorIsRunning(run,nodeId){
  if(run.status!=='running'||run.pauseRequested||run.cancelRequested||run.nodes?.[nodeId]?.status!=='running')return false;
  /** 已加载的子流程用于校正父节点仍为运行中的过渡状态。 */
  const child=childRunState(run.nodes[nodeId].childRunId);
  return (!child||(child.status==='running'&&!child.pauseRequested&&!child.cancelRequested))&&graphNodeView(run,nodeId).cls==='running';
}
function graphNodeClass(run,nodeId,gv=graphNodeView(run,nodeId)){
  const running=gv.cls==='running'&&nodeInspectorIsRunning(run,nodeId);
  return `graph-node ${gv.cls}${running?' is-running':''}${state.selectedRunNode===nodeId?' selected':''}`;
}
function patchRunLive(r){
  const host=$('#runDetail');if(!host||host.dataset.runId!==r.id||host.dataset.controlSignature!==runControlSignature(r)){renderRunDetail(r);return}
  const usageHost=host.querySelector('[data-run-usage]');
  if(usageHost){const html=liveUsageHTML(r);if(usageHost.innerHTML!==html)usageHost.innerHTML=html}
  if(inspectorNeedsRefresh(host,r)){renderRunDetail(r);return}
  refreshChildRuns(r);
  const displayedWorkflow=runDetailWorkflow(r);
  host.querySelectorAll('[data-run-edge-index]').forEach(path=>updateRunGraphEdge(path,r,displayedWorkflow));
  syncRunGraphEdges(host.querySelector('.run-graph-dependencies'));
  const sandboxChip=host.querySelector('[data-run-sandbox]');
  if(sandboxChip){
    const sandbox=runSandboxDetails(r), label=sandboxChip.querySelector('code');
    if(sandboxChip.title!==sandbox.title)sandboxChip.title=sandbox.title;
    if(label.textContent!==sandbox.id)label.textContent=sandbox.id;
  }
  const headerStatus=host.querySelector('.run-header-main .status');if(headerStatus){headerStatus.className=`status ${runDisplayStatusClass(r)}`;headerStatus.textContent=runDisplayStatus(r)}
  const progress=runProgress(r),bar=host.querySelector('.run-progress.large i'),pct=host.querySelector('.run-progress-pct'),count=host.querySelector('.run-progress-cell>b');
  if(bar)bar.style.width=progress.pct+'%';if(pct)pct.textContent=progress.pct+'% 已完成';if(count)count.textContent=`${progress.done} / ${progress.total} 节点已结束`;
  host.querySelectorAll('[data-run-node]').forEach(btn=>{
    const n=r.nodes?.[btn.dataset.runNode]||{},small=btn.querySelector('small');
    const gv=graphNodeView(r,btn.dataset.runNode);
    btn.className=graphNodeClass(r,btn.dataset.runNode,gv);
    if(small){
      const suffix=small.dataset.dependencyText||'';
      small.textContent=gv.text+suffix;
      btn.title=btn.querySelector('b').textContent+' · '+small.textContent;
    }
    const time=btn.querySelector('.graph-node-time');
    if(time){time.textContent=graphNodeTimeLabel(n);time.title=time.textContent;time.hidden=!time.textContent}
    const count=(r.artifacts||[]).filter(a=>a.nodeId===btn.dataset.runNode).length;
    let em=btn.querySelector('em');
    if(count){if(!em){em=document.createElement('em');btn.appendChild(em)}em.textContent=`${count} 产物`}else if(em)em.remove();
  });
  const selected=state.selectedRunNode,nr=runNodeForDisplay(r,r.nodes?.[selected]);
  /** 保留现有元素，让连续日志更新不重启动效。 */
  const inspectorRunning=nodeInspectorIsRunning(r,selected);
  const inspectorStatus=host.querySelector('.node-inspector .status');if(inspectorStatus){inspectorStatus.className=`status node-inspector-status ${nr.status||'pending'}${inspectorRunning?' is-running':''}`;inspectorStatus.textContent=runStepStatusText(nr)}
  const facts=host.querySelectorAll('.node-facts b');
  if(facts[0])facts[0].textContent=String(nr.attempt||0);
  if(facts[1])facts[1].textContent=String(nr.reworkCount||0);
  if(facts[2])facts[2].textContent=formatTokens(nr.usage?.totalTokens);
  if(facts[3])facts[3].textContent=String(nr.toolCalls||0);
  const artifactTotal=host.querySelector('.run-context-grid > div:last-child b');
  if(artifactTotal)artifactTotal.textContent=`${(r.artifacts||[]).length} 个不可变快照`;
  const artifactList=host.querySelector('[data-run-artifact-list]');
  if(artifactList)renderNodeArtifactList(artifactList,r,selected);
  const activity=host.querySelector('.node-activity-inline');if(activity){activity.classList.toggle('is-running',inspectorRunning);if(nr.activity){activity.hidden=false;const b=activity.querySelector('b');if(b&&b.textContent!==nr.activity)b.textContent=nr.activity}else{activity.hidden=true}}
  patchRunObservations(r,host);
  syncRunWorkspaceRestoreButton(r,host);
  if(state.runDetailTab==='workspace'||runWorkspaceWasCleaned(r))loadRunWorkspace(r.id);
}
function patchRunObservations(r,host){
  const feed=host.querySelector('.worker-log-feed'),tel=host.querySelector('.telemetry-feed');
  const pg=runObservationTarget(r);
  const logPage=state.runLogs?.runId===pg.runId&&state.runLogs.nodeId===pg.nodeId&&state.runLogs.loaded?state.runLogs:null;
  const telAdapter=state.runTelemetryAdapter||'live';
  const telPage=state.runTelemetry?.runId===pg.runId&&state.runTelemetry.nodeId===pg.nodeId&&state.runTelemetry.adapter===telAdapter&&state.runTelemetry.loaded?state.runTelemetry:null;
  if(feed&&logPage){const html=runWorkerLogsHTML(logPage.items,runReviewEnabled(r)?runObservationEmptyHint(r,pg):null);if(feed.innerHTML!==html){feed.innerHTML=html;if(state.uiScroll.feedStick)feed.scrollTop=feed.scrollHeight;else feed.scrollTop=state.uiScroll.feedTop}}
  if(tel&&telPage){
    const html=telemetryFeedHTML(compactTelemetry(telPage.items),telAdapter);
    if(tel.innerHTML!==html){
      tel.innerHTML=html;
      bindReviewArtifactActions(tel,r);
      tel.scrollTop=state.uiScroll.telStick?0:state.uiScroll.telTop;
    }
  }
  const heading=host.querySelector('.trace-section h3');if(heading)heading.textContent=telemetrySectionTitle(telAdapter,!pg.nodeId);
  host.querySelectorAll('[data-tel-adapter]').forEach(b=>b.classList.toggle('active',b.dataset.telAdapter===telAdapter));
  syncHistoryButton(host.querySelector('.worker-log-section'),'data-logs-more','加载更早的 100 条',!!logPage?.hasMore,()=>loadRunLogs(pg.runId,pg.nodeId,true),logPage?`${visibleWorkerLogs(logPage.items).length} 条`:'');
  syncHistoryButton(host.querySelector('.trace-section'),'data-tel-more','加载更早的 100 条',!!telPage?.hasMore,()=>loadRunTelemetry(pg.runId,pg.nodeId,true),telPage?`${compactTelemetry(telPage.items).length} 条已加载`:'');
}
function syncHistoryButton(section,attr,label,hasMore,onClick,countText){
  if(!section)return;
  const heading=section.querySelector('.section-heading');
  if(!heading)return;
  const count=heading.querySelector('div span');
  if(count&&countText)count.textContent=countText;
  let actions=heading.querySelector(':scope > div:last-child');
  if(!actions){actions=document.createElement('div');heading.appendChild(actions)}
  let btn=section.querySelector(`[${attr}]`);
  if(hasMore){
    if(!btn){btn=document.createElement('button');btn.className='button ghost small';btn.setAttribute(attr,'1');btn.textContent=label;actions.appendChild(btn)}
    btn.onclick=onClick;
  }else if(btn)btn.remove();
}

function vscodeWorkbenchURL(runId,options={}){
  const params=new URLSearchParams();
  if(runId)params.set('run',runId);
  if(options.embed)params.set('embed','1');
  return `/vscode.html?${params.toString()}`;
}
function vscodeWindowName(runId){return 'agentflow-vscode-'+String(runId||'').replace(/[^A-Za-z0-9_-]/g,'')}
function openVSCodeWindow(runId){
  const win=window.open(vscodeWorkbenchURL(runId),vscodeWindowName(runId),'popup=yes,width=1440,height=900');
  if(!win)return false;
  try{win.focus()}catch(e){}
  return true;
}
function workspaceUnavailableHTML(reason, restoreError, canRetry){
  const error=restoreError?`<p role="alert">${escapeHTML(restoreError)}</p>`:'';
  const retry=restoreError&&canRetry?'<button type="button" class="button ghost small" data-workspace-refresh>重试</button>':'';
  return `<div class="workspace-unavailable"><span>◇</span><b>当前无法浏览工作区</b><p>${escapeHTML(reason||'工作区不可用')}</p><small>运行日志和不可变交付物仍可继续查看。</small>${error}${retry}</div>`;
}
function runWorkspaceWasCleaned(run){
  const raw=run?.workspaceCleanedAt;
  if(!raw)return false;
  const ts=Date.parse(raw);
  if(!Number.isFinite(ts))return false;
  return new Date(ts).getUTCFullYear()>=1971;
}
function workspaceIsAvailable(run,ws){
  return !!(ws&&ws.runId===run?.id&&ws.cleaned===runWorkspaceWasCleaned(run)&&
    !ws.restoring&&!ws.error&&!ws.restoreError&&ws.info?.available);
}
function workspaceCanRestore(run,ws){
  return !!(ws?.runId===run.id&&ws.cleaned===runWorkspaceWasCleaned(run)&&ws.info?.available===false&&ws.info.restorable);
}
function workspaceRestoreButtonHTML(){
  const hint=lfT(
    '工作区是本次运行存放代码和生成文件的目录。恢复会从保存的快照还原文件，并在 IDE 中打开。',
    'The workspace contains the code and files generated during this run. Restoring brings back the files from the saved snapshot and opens them in the IDE.'
  );
  return `<button type="button" class="button ghost small" data-workspace-restore title="${escapeHTML(hint)}" hidden>${lfT('恢复工作区','Restore workspace')}</button>`;
}
function syncRunWorkspaceRestoreButton(run,host){
  const button=host.querySelector('[data-workspace-restore]');
  if(!button)return;
  const ws=state.runWorkspace;
  button.hidden=!workspaceCanRestore(run,ws);
  button.disabled=ws?.runId===run.id&&!!ws.restoring;
}
function workspacePaneHTML(run){
  const ws=state.runWorkspace?.runId===run.id?state.runWorkspace:null;
  if(ws?.restoring)return `<div class="workspace-loading" role="status"><span class="workspace-spinner" aria-hidden="true"></span><b>${lfT('正在恢复工作区…','Restoring workspace…')}</b></div>`;
  if(!ws||(ws.loading&&!ws.info)||ws.cleaned!==runWorkspaceWasCleaned(run))return '<div class="workspace-loading"><span class="workspace-spinner"></span><b>正在读取工作区</b><p>确认工作区是否仍可浏览…</p></div>';
  if(ws.error)return `<div class="workspace-unavailable"><span>!</span><b>工作区加载失败</b><p>${escapeHTML(ws.error)}</p><button class="button ghost small" data-workspace-refresh>重试</button></div>`;
  if(!ws.info?.available||ws.restoreError)return workspaceUnavailableHTML(ws.info?.reason,ws.restoreError||ws.info?.restore?.error,workspaceCanRestore(run,ws));
  const maximized=!!ws.maximized;
  return `<section class="run-workspace vscode-embed${maximized?' maximized':''}"><iframe data-vscode-frame data-run-id="${escapeHTML(run.id)}" aria-label="VS Code" src="${escapeHTML(vscodeWorkbenchURL(run.id,{embed:true}))}" allow="clipboard-read; clipboard-write"></iframe></section>`;
}
function runPreviewDeclared(run){
  return !!(run?.workflowSnapshot?.preview&&run.workflowSnapshot.preview.enabled);
}
function runChildLinks(run){
  return JSON.stringify(Object.keys(run?.nodes||{}).sort().flatMap(id=>{
    const child=run.nodes[id]?.childRunId;
    return child?[[id,child]]:[];
  }));
}
function shouldPatchRunLive(run){
  const host=$('#runDetail');
  if(!host||host.dataset.runId!==run?.id)return false;
  if(host.dataset.controlSignature!==runControlSignature(run))return false;
  if((host.dataset.childLinks||'[]')!==runChildLinks(run))return false;
  if(run.workflowSnapshot?.squad&&host.dataset.squadHistory!==squadHistorySignature(run))return false;
  // 列表摘要没有节点。先画了空拓扑之后，完整运行到达时必须整页重画，不能只补状态。
  const want=(run?.workflowSnapshot?.nodes||[]).length;
  if(want>0&&host.querySelectorAll('[data-run-node]').length!==want)return false;
  if(runPreviewDeclared(run)&&!host.querySelector('[data-run-tab="preview"]'))return false;
  return true;
}
function previewCandidateHttpsURL(rawUrl){
  if(!rawUrl)return '';
  try{
    const u=new URL(rawUrl,window.location.href);
    if(u.protocol==='http:'){
      u.protocol='https:';
      if(u.port==='80')u.port='';
    }
    return u.href;
  }catch(e){
    return rawUrl;
  }
}
async function resolvePreviewSessionURL(rawUrl){
  if(!rawUrl)return '';
  try{
    const parsed=new URL(rawUrl,window.location.href);
    if(parsed.protocol==='https:')return parsed.href;
    const httpsCandidate=previewCandidateHttpsURL(rawUrl);
    if(httpsCandidate===rawUrl)return rawUrl;

    // One TCP port serves one protocol, so an https candidate that targets
    // the panel's own origin can never answer: that port demonstrably serves
    // this plain-http page (including the e2e default :8090), so probing it
    // would only log a failed request. Any other origin — a cross-host public
    // URL that kept its port, or another port on this host — may still serve
    // TLS, so it stays worth probing.
    const candidate=new URL(httpsCandidate,window.location.href);
    const portOf=u=>u.protocol==='https:'?(u.port||'443'):(u.port||'80');
    if(candidate.hostname===window.location.hostname&&portOf(candidate)===portOf(window.location)){
      return window.location.protocol==='https:'?httpsCandidate:rawUrl;
    }

    const controller=typeof AbortController!=='undefined'?new AbortController():null;
    const timer=controller?setTimeout(()=>controller.abort(),2500):null;
    try{
      const resp=await fetch(httpsCandidate,{
        method:'HEAD',
        signal:controller?.signal,
        credentials:'omit'
      });
      if(timer)clearTimeout(timer);
      if(resp.ok||resp.status<500){
        return httpsCandidate;
      }
    }catch(err){
      if(timer)clearTimeout(timer);
      if(window.location.protocol!=='https:'){
        return rawUrl;
      }
    }
    return httpsCandidate;
  }catch(e){
    return rawUrl;
  }
}
function previewSiteLink(href,base){
  if(!href||typeof href!=='string')return null;
  try{
    const target=new URL(href,base);
    const baseDir=base.pathname.slice(0,base.pathname.lastIndexOf('/')+1);
    if(target.origin!==base.origin||!target.pathname.startsWith(baseDir))return null;
    const id=/^_loopforge-sites\/([1-9][0-9]*)(?:\/|$)/.exec(target.pathname.slice(baseDir.length))?.[1];
    return id?{id,href:target.href}:null;
  }catch{return null}
}
function activePreviewSite(pv){
  if(pv?.info?.repositorySites)return pv.sites?.find(site=>site.href===pv.activeSiteHref);
}
function previewBackendState(pv){
  const site=activePreviewSite(pv);
  const key=site?`_loopforge-sites/${site.id}`:'';
  const url=String(pv?.info?.siteBackends?.[key]??pv?.session?.backendUrl??pv?.backendUrl??pv?.info?.backendUrl??'').trim();
  return {site,key,url,label:url?'更改后端地址':'配置后端地址',disabled:!!pv?.info?.repositorySites&&!site};
}
function previewPaneHTML(run){
  const pv=state.runPreview;
  const icon=(name,size=16)=>`<svg class="agent-icon harness-icon" data-icon="${name}" width="${size}" height="${size}" aria-hidden="true" focusable="false"></svg>`;
  const stateCard=(kind,tone,ic,title,desc,{spin=false,note='',action='',dataDesc=false}={})=>`<div class="${kind} run-preview-state"><div class="run-preview-state-icon tone-${tone}">${spin?'<span class="workspace-spinner" aria-hidden="true"></span>':icon(ic,20)}</div><b>${title}</b><p${dataDesc?' data-i18n-data':''}>${desc}</p>${note?`<small>${note}</small>`:''}${action?`<div class="run-preview-state-actions">${action}</div>`:''}</div>`;
  if(!runPreviewDeclared(run)&&!(pv&&pv.runId===run.id&&pv.info)){
    return stateCard('workspace-unavailable','neutral','stage-browser','该 LOOP 未开启前端预览','在流程编辑页左侧「流程步骤」面板添加「预览构建」节点并连线，运行时将自动构建静态站点并归档。');
  }
  if(!pv||pv.runId!==run.id||pv.loading){
    return stateCard('workspace-loading','info','arc-spinner','正在读取前端预览','确认交付物是否已经归档…',{spin:true});
  }
  if(pv.error){
    return stateCard('workspace-unavailable','error','alert','预览加载失败',escapeHTML(pv.error),{dataDesc:true,action:'<button type="button" class="button ghost small" data-preview-refresh>重试</button>'});
  }
  const info=pv.info||{};
  const build=run.nodes?.['af-preview-build'];
  if(!info.id&&build?.status==='failed'){
    return stateCard('workspace-unavailable','error','alert','预览构建失败',escapeHTML(build.error||'请查看构建静态站点步骤的日志。'),{dataDesc:!!build.error});
  }
  if(info.status==='pending'||info.status==='archiving'){
    const t=(zh,en)=>typeof lfT==='function'?lfT(zh,en):zh;
    const detail=info.repositorySites?t('各前端仓库站点正在打包归档，完成后即可预览。','Packaging frontend repository sites. Preview will be available once complete.'):t(`来源 ${escapeHTML(info.sourcePath||run.workflowSnapshot?.preview?.sourcePath||'')}，打包完成后即可打开。`,`Source: ${escapeHTML(info.sourcePath||run.workflowSnapshot?.preview?.sourcePath||'')}. Available once packaging completes.`);
    return stateCard('workspace-loading','info','arc-spinner',t('正在生成前端预览','Building frontend preview'),detail,{spin:true,action:`<button type="button" class="button ghost small" data-preview-refresh>${t('刷新状态','Refresh')}</button>`});
  }
  if(info.status==='failed'){
    return stateCard('workspace-unavailable','error','alert','预览生成失败',escapeHTML(info.error||'归档未能完成'),{dataDesc:!!info.error,note:'业务交付结果不受影响，工作区仍会按成功 Run 策略清理。'});
  }
  if(info.status==='skipped'){
    return stateCard('workspace-unavailable','neutral','skip','已跳过前端预览',escapeHTML(info.error||'该仓库没有可构建的前端工程。'),{dataDesc:!!info.error,note:'业务交付结果不受影响，主流程已成功结束。'});
  }
  if(info.status==='expired'||info.status==='deleted'){
    return stateCard('workspace-unavailable','warn','clock','预览已过期','该交付物已超过保留期限，静态包已被回收。');
  }
  if(info.status!=='ready'){
    return stateCard('workspace-unavailable','neutral','clock','预览尚未就绪',`当前状态：${escapeHTML(info.status||'未知')}`);
  }
  const session=pv.session;
  if(!session?.url){
    return stateCard('workspace-loading','info','arc-spinner','正在签发预览会话','准备沙箱预览地址与代理配置…',{spin:true});
  }
  const backend=previewBackendState(pv);
  const frameUrl=window.location.protocol==='https:'?previewCandidateHttpsURL(session.url):session.url;
  const sites=Array.isArray(pv.sites)?pv.sites:[];
  const activeHref=pv.activeSiteHref||'';
  const activeSite=backend.site;
  const activeSiteName=activeSite?.name||pv.activeSiteName||'';
  const fileCount=Number(info.fileCount)||0;
  const expandedBytes=Number(info.expandedSize)||0;
  const sizeLabel=expandedBytes>0?(expandedBytes>=1048576?`${(expandedBytes/1048576).toFixed(1)} MB`:`${Math.max(1,Math.round(expandedBytes/1024))} KB`):'';
  const filesLabel=sizeLabel?`${fileCount} 个文件 · ${sizeLabel}`:`${fileCount} 个文件`;
  let sitesMarkup='';
  if(info.repositorySites){
    const fallbackName=sites.length?sites[0].name:'';
    const currentLabel=activeSiteName||fallbackName;
    const isEmpty=!currentLabel;
    const labelMarkup=currentLabel?`<span class="run-preview-site-label" data-i18n-data>${escapeHTML(currentLabel)}</span>`:'<span class="run-preview-site-label">站点列表</span>';
    const tip=activeSite?.dir?`${activeSite.name} (${activeSite.dir})`:'切换预览站点';
    sitesMarkup=`<div class="run-preview-sites-wrap"><button type="button" class="run-preview-site-select${isEmpty?' is-loading':''}" data-preview-site-menu aria-haspopup="listbox" aria-expanded="false" aria-label="切换预览站点" title="${escapeHTML(tip)}">${icon(isEmpty?'layers':'globe',14)}${labelMarkup}<span class="run-preview-site-caret" aria-hidden="true">${icon('chevron-down',13)}</span></button></div><span class="run-preview-divider" role="separator" aria-orientation="vertical"></span>`;
  }
  const backendMarkup=`<button type="button" class="run-preview-backend-btn${backend.url?' is-configured':''}" data-preview-backend-edit aria-label="${backend.label}" title="${escapeHTML(backend.url||backend.label)}"${backend.disabled?' disabled':''}>
    ${icon('server',14)}<span class="run-preview-backend-empty">配置后端</span>
    <span class="run-preview-backend-dot" aria-hidden="true"></span><span class="run-preview-backend-tag">后端</span><code data-i18n-data>${escapeHTML(backend.url)}</code>
    <span class="run-preview-backend-edit-ic" aria-hidden="true">${icon('edit',12)}</span>
  </button>`;
  const action=(name,label,iconName)=>`<button type="button" class="hui-icon-btn" data-preview-${name} aria-label="${label}" title="${label}">${icon(iconName,15)}</button>`;
  return `<section class="run-preview-pane"${info.repositorySites?' data-preview-multi':''}>
    <div class="run-preview-toolbar" role="toolbar" focusgroup="toolbar wrap" aria-label="预览操作栏">
      <div class="run-preview-context" role="group" aria-label="站点与后端配置">
        ${sitesMarkup}${backendMarkup}
      </div>
      <div class="run-preview-actions" role="group" aria-label="预览操作">
        <span class="run-preview-files" title="入口文件 ${escapeHTML(info.entryFile||'index.html')}">${filesLabel}</span>
        <span class="run-preview-divider" role="separator" aria-orientation="vertical"></span>
        <button type="button" class="button ghost small run-preview-dl-btn" data-preview-download title="下载完整静态站点 ZIP 包">${icon('download',14)}<span data-preview-download-label>下载静态文件</span></button>
        <div class="run-preview-icon-group" role="group" aria-label="视图控制">
          ${action('refresh','刷新预览','refresh')}${action('copy','复制地址','copy')}${action('open','独立窗口','expand')}
        </div>
      </div>
    </div>
    <iframe data-preview-frame data-run-id="${escapeHTML(run.id)}" data-session-url="${escapeHTML(frameUrl)}" aria-label="前端预览" src="${escapeHTML(activeHref||frameUrl)}" sandbox="allow-scripts allow-forms allow-modals allow-downloads allow-same-origin" referrerpolicy="no-referrer"></iframe>
  </section>`;
}
function stopPreviewPoll(){
  if(state.previewPoll){clearTimeout(state.previewPoll);state.previewPoll=null}
  state.previewPollRunId=null;
  state.previewPollAttempt=0;
}
function schedulePreviewPoll(runId,status){
  if(status!=='pending'&&status!=='archiving'){stopPreviewPoll();return}
  if(state.selectedRun!==runId||(state.runDetailTab||'overview')!=='preview'){stopPreviewPoll();return}
  if(state.previewPollRunId!==runId){state.previewPollAttempt=0;state.previewPollRunId=runId}
  if(state.previewPoll){clearTimeout(state.previewPoll);state.previewPoll=null}
  const attempt=state.previewPollAttempt||0;
  if(attempt>=40){stopPreviewPoll();return}
  const delay=Math.min(8000,Math.round(1500*Math.pow(1.5,attempt)));
  state.previewPollAttempt=attempt+1;
  state.previewPoll=setTimeout(()=>{state.previewPoll=null;loadRunPreview(runId,{silent:true})},delay);
}
function previewBackendStorageKey(runId){return 'agentflow.preview.backend.'+runId}
function readPreviewBackend(runId){
  try{return (localStorage.getItem(previewBackendStorageKey(runId))||'').trim()}catch(e){return ''}
}
function persistPreviewBackend(runId, value){
  try{
    const key=previewBackendStorageKey(runId);
    value=String(value||'').trim();
    if(value)localStorage.setItem(key,value);else localStorage.removeItem(key);
  }catch(e){}
}
async function loadRunPreview(runId,opts){
  const run=state.activeRun;if(!run||run.id!==runId)return;
  const silent=!!opts?.silent;
  if(state.runPreview?.runId===runId&&state.runPreview.loading)return;
  const prior=state.runPreview?.runId===runId?state.runPreview:null;
  let backend=opts?.backend!=null?String(opts.backend).trim():(prior?.backendUrl||readPreviewBackend(runId));
  if(!silent){
    state.runPreview={runId,loading:true,error:'',info:prior?.info||null,session:prior?.session||null,backendUrl:backend,sites:prior?.sites||[],activeSiteHref:prior?.activeSiteHref||'',activeSiteName:prior?.activeSiteName||''};
    renderPreviewPane(run);
  }
  try{
    const info=await api(`/api/runs/${encodeURIComponent(runId)}/preview`,silent?{silent:true}:undefined);
    if(opts?.backend==null && info?.backendUrl!=null){
      backend=String(info.backendUrl).trim();
    }
    let session=prior?.session||null;
    const needRenew=!!(opts?.renewSession||!session||session.previewId!==info.id||String(session.backendUrl||'').trim()!==backend);
    if(info.status==='ready'&&needRenew){
      session=await api(`/api/runs/${encodeURIComponent(runId)}/preview/session`,{method:'POST',body:JSON.stringify({backendUrl:backend}),silent:!!silent});
    }
    if(session?.url){
      session.url=await resolvePreviewSessionURL(session.url);
    }
    if(state.activeRun?.id!==runId)return;
    persistPreviewBackend(runId, session?.backendUrl||backend);
    const sameSession=!!(prior?.session?.url&&session?.url&&prior.session.url===session.url);
    state.runPreview={runId,loading:false,error:'',info,session,backendUrl:session?.backendUrl||backend,sites:sameSession?(prior.sites||[]):[],activeSiteHref:sameSession?(prior.activeSiteHref||''):'',activeSiteName:sameSession?(prior.activeSiteName||''):''};
    schedulePreviewPoll(runId,info.status);
    renderPreviewPane(run);
  }catch(err){
    if(state.activeRun?.id!==runId)return;
    const msg=String(err?.message||err||'');
    const missing=msg.includes('preview not found')||msg.includes('HTTP 404')||msg.includes('not enabled');
    if(missing&&runPreviewDeclared(run)){
      state.runPreview={runId,loading:false,error:'',info:{status:'pending',sourcePath:run.workflowSnapshot?.preview?.sourcePath||''},session:null,backendUrl:backend,sites:[],activeSiteHref:'',activeSiteName:''};
      schedulePreviewPoll(runId,'pending');
    }else if(missing){
      stopPreviewPoll();
      state.runPreview={runId,loading:false,error:'',info:null,session:null,backendUrl:backend,sites:[],activeSiteHref:'',activeSiteName:''};
    }else{
      stopPreviewPoll();
      state.runPreview={runId,loading:false,error:msg,info:null,session:null,backendUrl:backend,sites:[],activeSiteHref:'',activeSiteName:''};
    }
  }
  renderPreviewPane(state.activeRun||run);
}
function renderPreviewPane(run){
  const pane=$('#runDetail')?.querySelector('[data-run-pane="preview"]');
  if(!pane||!run||pane.closest('#runDetail')?.dataset.runId!==run.id)return;
  pane.__lfCloseSitePopover?.();
  const existing=pane.querySelector('iframe[data-preview-frame]');
  const frameUrl=state.runPreview?.session?.url?(window.location.protocol==='https:'?previewCandidateHttpsURL(state.runPreview.session.url):state.runPreview.session.url):'';
  const keep=!!(existing&&existing.getAttribute('data-run-id')===run.id&&frameUrl&&(existing.getAttribute('data-session-url')||existing.getAttribute('src'))===frameUrl);
  pane.innerHTML=previewPaneHTML(run);
  if(keep){const fresh=pane.querySelector('iframe[data-preview-frame]');if(fresh)fresh.replaceWith(existing)}
  bindPreviewPane(run,pane);
}
function bindPreviewPane(run,pane){
  if(!pane)return;
  window.AgentFlowHarnessIcons?.hydrate(pane);
  const frame=pane.querySelector('[data-preview-frame]');
  const syncSiteBarState=()=>{
    const sitesList=state.runPreview?.sites||[];
    const activeHref=state.runPreview?.activeSiteHref||'';
    const activeSite=sitesList.find(s=>s.href===activeHref);
    const activeName=activeSite?.name||state.runPreview?.activeSiteName||(sitesList.length?sitesList[0].name:'');
    const menuBtn=pane.querySelector('[data-preview-site-menu]');
    if(menuBtn){
      menuBtn.classList?.toggle('is-loading',!activeName);
      menuBtn.setAttribute?.('title',activeSite?.dir?`${activeSite.name} (${activeSite.dir})`:'切换预览站点');
      const leadIcon=menuBtn.querySelector?.('.agent-icon[data-icon]');
      if(leadIcon&&leadIcon.getAttribute('data-icon')!==(activeName?'globe':'layers')){
        leadIcon.setAttribute('data-icon',activeName?'globe':'layers');
        window.AgentFlowHarnessIcons?.hydrate(menuBtn);
      }
      const labelEl=menuBtn.querySelector?.('.run-preview-site-label');
      if(labelEl){
        if(activeName){
          labelEl.setAttribute?.('data-i18n-data','');
          labelEl.textContent=activeName;
        }else{
          labelEl.removeAttribute?.('data-i18n-data');
          labelEl.textContent='站点列表';
        }
      }
    }
    const backendButton=pane.querySelector('[data-preview-backend-edit]');
    if(backendButton){
      const backend=previewBackendState(state.runPreview);
      backendButton.classList.toggle('is-configured',!!backend.url);
      backendButton.disabled=backend.disabled;
      backendButton.setAttribute('aria-label',backend.label);
      backendButton.title=backend.url||backend.label;
      backendButton.querySelector('code').textContent=backend.url;
    }
  };
  const openSite=site=>{
    if(!frame||state.runPreview?.runId!==run.id)return;
    state.runPreview.activeSiteHref=site.href;
    state.runPreview.activeSiteName=site.name;
    syncSiteBarState();
    frame.src=site.href;
  };
  let closeSitePopover=()=>{};
  const bindSiteControls=()=>{
    const menuBtn=pane.querySelector('[data-preview-site-menu]');
    if(menuBtn&&typeof document!=='undefined'&&typeof document.createElement==='function'){
      menuBtn.addEventListener('click',event=>{
        event.stopPropagation();
        if(menuBtn.getAttribute('aria-expanded')==='true'){closeSitePopover();return}
        const sitesList=state.runPreview?.sites||[];
        if(!sitesList.length)return;
        const panel=document.createElement('div');
        panel.className='hui-select-panel run-preview-site-popover';
        panel.setAttribute('role','listbox');
        panel.setAttribute('aria-label','选择预览站点');
        let searchInput=null;
        const optionsHost=document.createElement('div');
        optionsHost.className='hui-select-options';
        const emptyEl=document.createElement('div');
        emptyEl.className='hui-select-empty';
        emptyEl.textContent='没有匹配的站点';
        emptyEl.hidden=true;
        if(sitesList.length>=state.runPreview?.info?.siteSearchMin){
          const searchWrap=document.createElement('label');
          searchWrap.className='hui-select-search';
          const sIcon=document.createElementNS('http://www.w3.org/2000/svg','svg');
          sIcon.setAttribute('class','agent-icon harness-icon');
          sIcon.setAttribute('data-icon','search');
          sIcon.setAttribute('width','14');
          sIcon.setAttribute('height','14');
          sIcon.setAttribute('aria-hidden','true');
          searchInput=document.createElement('input');
          searchInput.type='search';
          searchInput.placeholder='搜索站点…';
          searchInput.setAttribute('aria-label','搜索预览站点');
          searchWrap.append(sIcon,searchInput);
          panel.append(searchWrap);
        }
        const optButtons=[];
        const activeHref=state.runPreview?.activeSiteHref||sitesList[0]?.href||'';
        for(const s of sitesList){
          const opt=document.createElement('button');
          opt.type='button';
          opt.className='hui-select-option'+(s.href===activeHref?' is-selected':'');
          opt.setAttribute('role','option');
          opt.setAttribute('aria-selected',s.href===activeHref?'true':'false');
          const lbl=document.createElement('span');
          lbl.className='hui-select-option-label';
          lbl.setAttribute('data-i18n-data','');
          lbl.textContent=s.name;
          opt.append(lbl);
          if(s.dir){
            const meta=document.createElement('span');
            meta.className='hui-select-option-meta';
            meta.setAttribute('data-i18n-data','');
            meta.textContent=s.dir;
            opt.append(meta);
          }
          if(s.href===activeHref){
            const chk=document.createElementNS('http://www.w3.org/2000/svg','svg');
            chk.setAttribute('class','agent-icon harness-icon hui-select-check');
            chk.setAttribute('data-icon','check');
            chk.setAttribute('width','14');
            chk.setAttribute('height','14');
            chk.setAttribute('aria-hidden','true');
            opt.append(chk);
          }
          opt.addEventListener('click',()=>{
            closeSitePopover();
            openSite(s);
          });
          optButtons.push({btn:opt,hay:`${s.name} ${s.dir||''}`.toLocaleLowerCase()});
          optionsHost.append(opt);
        }
        panel.append(optionsHost,emptyEl);
        document.body.append(panel);
        window.AgentFlowHarnessIcons?.hydrate(panel);
        const close=(restoreFocus=false)=>{
          if(!panel.isConnected)return;
          window.HuiPopover?.release(close);
          panel.classList.remove('is-open');
          menuBtn.setAttribute('aria-expanded','false');
          panel.remove();
          document.removeEventListener('keydown',onKey,true);
          closeSitePopover=()=>{};
          if(restoreFocus)menuBtn.focus();
        };
        const onKey=e=>{
          if(e.key==='Escape'){e.preventDefault();close(true);return}
          if(e.key==='Tab'){close(false);return}
          const visible=optButtons.map(o=>o.btn).filter(b=>!b.hidden);
          if(!visible.length)return;
          const idx=visible.indexOf(document.activeElement);
          if(e.key==='ArrowDown'){e.preventDefault();visible[(idx+1)%visible.length]?.focus()}
          else if(e.key==='ArrowUp'){e.preventDefault();visible[(idx-1+visible.length)%visible.length]?.focus()}
          else if(e.key==='Home'&&document.activeElement!==searchInput){e.preventDefault();visible[0]?.focus()}
          else if(e.key==='End'&&document.activeElement!==searchInput){e.preventDefault();visible[visible.length-1]?.focus()}
        };
        if(searchInput){
          searchInput.addEventListener('input',()=>{
            const q=searchInput.value.trim().toLocaleLowerCase();
            let shown=0;
            for(const item of optButtons){
              const ok=!q||item.hay.includes(q);
              item.btn.hidden=!ok;
              if(ok)shown++;
            }
            emptyEl.hidden=shown>0;
          });
        }
        closeSitePopover=()=>close(false);
        window.HuiPopover?.claim(close,target=>panel.contains(target)||menuBtn.contains(target));
        menuBtn.setAttribute('aria-expanded','true');
        window.HuiPopover?.place(menuBtn,panel,{gap:6,minWidth:Math.max(256,Math.round(menuBtn.getBoundingClientRect().width)),maxHeight:320});
        requestAnimationFrame(()=>panel.classList.add('is-open'));
        document.addEventListener('keydown',onKey,true);
        (searchInput||optButtons.find(o=>o.btn.classList.contains('is-selected'))?.btn||optButtons[0]?.btn)?.focus();
      });
    }
  };
  const renderSitesWrap=()=>{
    const wrap=pane.querySelector('.run-preview-sites-wrap');
    if(!wrap){syncSiteBarState();return}
    if(typeof document==='undefined'||typeof document.createElement!=='function'){syncSiteBarState();return}
    const sitesList=state.runPreview?.sites||[];
    const activeHref=state.runPreview?.activeSiteHref||'';
    const activeSite=sitesList.find(s=>s.href===activeHref);
    const activeName=activeSite?.name||state.runPreview?.activeSiteName||(sitesList.length?sitesList[0].name:'');
    const mkIcon=(name,size)=>{
      const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');
      svg.setAttribute('class','agent-icon harness-icon');
      svg.setAttribute('data-icon',name);
      svg.setAttribute('width',String(size));
      svg.setAttribute('height',String(size));
      svg.setAttribute('aria-hidden','true');
      svg.setAttribute('focusable','false');
      return svg;
    };
    const dd=document.createElement('button');
    dd.type='button';
    dd.className='run-preview-site-select'+(!activeName?' is-loading':'');
    dd.setAttribute('data-preview-site-menu','');
    dd.setAttribute('aria-haspopup','listbox');
    dd.setAttribute('aria-expanded','false');
    dd.setAttribute('aria-label','切换预览站点');
    dd.title=activeSite?.dir?`${activeSite.name} (${activeSite.dir})`:'切换预览站点';
    const lbl=document.createElement('span');
    lbl.className='run-preview-site-label';
    if(activeName){
      lbl.setAttribute('data-i18n-data','');
      lbl.textContent=activeName;
    }else{
      lbl.textContent='站点列表';
    }
    const caret=document.createElement('span');
    caret.className='run-preview-site-caret';
    caret.setAttribute('aria-hidden','true');
    caret.append(mkIcon('chevron-down',13));
    dd.append(mkIcon(activeName?'globe':'layers',14),lbl,caret);
    wrap.replaceChildren(dd);
    window.AgentFlowHarnessIcons?.hydrate(wrap);
    bindSiteControls();
    syncSiteBarState();
  };
  bindSiteControls();
  if(frame){
    frame.onload=()=>syncPreviewPickerTheme(frame);
  }
  if(typeof window!=='undefined'&&typeof window.addEventListener==='function'&&!window.__lfPreviewMsgBound){
    window.__lfPreviewMsgBound=true;
    window.addEventListener('message',event=>{
      const type=event.data?.type;
      if(type!=='loopforge:preview-sites'&&type!=='loopforge:preview-site-selected')return;
      const activePane=document.querySelector?.('#runDetail [data-run-pane="preview"]');
      const activeFrame=activePane?.querySelector?.('iframe[data-preview-frame]');
      const activeSessionUrl=activeFrame?.getAttribute('data-session-url')||activeFrame?.getAttribute('src')||'';
      if(!activeFrame?.contentWindow||event.source!==activeFrame.contentWindow||!activeSessionUrl)return;
      const pv=state.runPreview;
      if(!pv?.info?.repositorySites||pv.runId!==activeFrame.getAttribute('data-run-id'))return;
      let base;
      try{base=new URL(activeSessionUrl,window.location.href)}catch{return}
      if(event.origin!==base.origin)return;
      if(type==='loopforge:preview-sites'&&Array.isArray(event.data.sites)){
        const nextSites=new Map();
        for(const item of event.data.sites){
          const link=previewSiteLink(item?.href,base);
          if(!link||nextSites.has(link.id))continue;
          nextSites.set(link.id,{...link,name:String(item?.name||lfT('站点','Site')).trim(),dir:String(item?.dir||'').trim()});
        }
        const activeID=activePreviewSite(pv)?.id;
        pv.sites=[...nextSites.values()];
        const next=nextSites.get(activeID)||pv.sites[0];
        const navigate=next&&next.href!==pv.activeSiteHref;
        pv.activeSiteHref=next?.href||'';
        pv.activeSiteName=next?.name||'';
        activePane.__lfRenderSitesWrap?.();
        if(navigate)activeFrame.src=next.href;
      }else if(type==='loopforge:preview-site-selected'){
        const link=previewSiteLink(event.data.href,base);
        const known=link&&pv.sites?.find(site=>site.id===link.id);
        if(known){
          pv.activeSiteHref=known.href;
          pv.activeSiteName=known.name;
          activePane.__lfSyncSiteBarState?.();
        }
      }
    });
  }
  pane.__lfRenderSitesWrap=renderSitesWrap;
  pane.__lfSyncSiteBarState=syncSiteBarState;
  pane.__lfCloseSitePopover=()=>closeSitePopover();
  bindDesignReference(frame,pane.querySelector('.run-preview-actions'));
  const toolbar=pane.querySelector('[role="toolbar"]');
  if(toolbar&&typeof HTMLElement!=='undefined'&&!('focusGroup' in HTMLElement.prototype)&&typeof toolbar.addEventListener==='function'){
    const items=()=>[...toolbar.querySelectorAll('button:not(:disabled):not([hidden])')];
    const syncTabIndex=()=>{
      const list=items();
      if(!list.some(b=>b.tabIndex===0)&&list[0])list[0].tabIndex=0;
      list.forEach((b,i)=>{if(b!==document.activeElement&&b.tabIndex!==0)b.tabIndex=-1;if(i===0&&!list.some(x=>x.tabIndex===0))b.tabIndex=0});
    };
    syncTabIndex();
    toolbar.addEventListener('focusin',({target})=>{
      if(target?.tagName==='BUTTON')toolbar.querySelectorAll('button').forEach(b=>{b.tabIndex=b===target?0:-1});
    });
    toolbar.addEventListener('keydown',event=>{
      const list=items();
      const idx=list.indexOf(document.activeElement);
      if(idx<0||!['ArrowRight','ArrowLeft','Home','End'].includes(event.key))return;
      event.preventDefault();
      const next=event.key==='Home'?0:event.key==='End'?list.length-1:(idx+(event.key==='ArrowRight'?1:-1)+list.length)%list.length;
      list[next]?.focus();
    });
  }
  const activePreviewURL=()=>state.runPreview?.activeSiteHref||state.runPreview?.session?.url||'';
  pane.querySelector('[data-preview-download]')?.addEventListener('click',event=>downloadRunPreview(run.id,event.currentTarget));
  pane.querySelector('[data-preview-refresh]')?.addEventListener('click',()=>{closeSitePopover();stopPreviewPoll();state.runPreview=null;loadRunPreview(run.id)});
  pane.querySelector('[data-preview-copy]')?.addEventListener('click',event=>{
    const url=activePreviewURL();
    if(!url)return;
    const btn=event.currentTarget;
    copyText(url,'预览地址已复制');
    btn?.classList?.add('is-copied');
    setTimeout(()=>btn?.classList?.remove('is-copied'),1500);
  });
  pane.querySelector('[data-preview-open]')?.addEventListener('click',()=>{const url=activePreviewURL();if(url)window.open(url,'_blank','noopener')});
  pane.querySelector('[data-preview-backend-edit]')?.addEventListener('click',()=>{closeSitePopover();editPreviewBackend(run)});
}
function syncPreviewPickerTheme(frame=document.querySelector('[data-preview-multi] iframe[data-preview-frame]')){
  if(!frame?.contentWindow)return;
  const theme=document.documentElement.dataset.theme;
  const lang=document.documentElement.dataset.lang;
  const target=frame.src||frame.getAttribute?.('src')||frame.getAttribute?.('data-session-url');
  if(!target)return;
  frame.contentWindow.postMessage(lang?{type:'loopforge:preview-theme',theme,lang}:{type:'loopforge:preview-theme',theme},new URL(target).origin);
}
if(typeof MutationObserver==='function'){
  new MutationObserver(()=>syncPreviewPickerTheme()).observe(document.documentElement,{attributeFilter:['data-theme']});
}
const designReferences=new WeakMap();
function bindDesignReference(frame,toolbar){
  if(!frame||!toolbar||toolbar.querySelector('[data-design-reference]'))return;
  const input=document.createElement('input');
  input.type='file';
  input.accept='image/png,image/jpeg,image/webp';
  input.hidden=true;
  const choose=document.createElement('button');
  choose.type='button';
  choose.className='button ghost small';
  choose.dataset.designReference='';
  const remove=document.createElement('button');
  remove.type='button';
  remove.className=choose.className;
  remove.textContent=lfT('移除设计稿','Remove reference');
  const compare=document.createElement('div');
  compare.className='design-comparison';
  const design=document.createElement('figure');
  const label=document.createElement('figcaption');
  const image=document.createElement('img');
  image.alt=lfT('用于页面验收的设计稿','Design reference for reviewing this page');
  design.append(label,image);
  frame.before(compare);
  compare.append(frame,design);
  toolbar.append(input,choose,remove);
  function render(){
    const reference=designReferences.get(frame);
    remove.hidden=design.hidden=!reference;
    choose.textContent=reference?lfT('替换设计稿','Replace reference'):lfT('对照设计稿','Compare with design');
    if(reference){
      label.textContent=reference.name;
      image.src=reference.url;
    }else image.removeAttribute('src');
  }
  choose.onclick=()=>input.click();
  let sequence=0;
  remove.onclick=()=>{sequence++;designReferences.delete(frame);render();choose.focus()};
  input.onchange=()=>{
    const file=input.files?.[0];
    input.value='';
    if(!file)return;
    if(!['image/png','image/jpeg','image/webp'].includes(file.type)||file.size>8*1024*1024){
      toast(lfT('请选择一张 8 MiB 以内的 PNG、JPEG 或 WebP 设计稿','Choose a PNG, JPEG or WebP design image up to 8 MiB'),'err');
      return;
    }
    const request=++sequence;
    const reader=new FileReader();
    reader.onload=()=>{
      if(!compare.isConnected||request!==sequence)return;
      designReferences.set(frame,{name:file.name,url:reader.result});
      render();
    };
    reader.onerror=()=>toast(lfT('读取设计稿失败','Could not read the design image'),'err');
    reader.readAsDataURL(file);
  };
  render();
}
async function downloadRunPreview(runId,button){
  if(button?.disabled)return;
  const caption=button?.querySelector('[data-preview-download-label]')??button;
  const label=caption?.textContent;
  if(button){button.disabled=true;caption.textContent='正在打包…'}
  try{
    const res=await fetch(`/api/runs/${encodeURIComponent(runId)}/preview/download`);
    if(!res.ok){
      const body=await res.json().catch(()=>({}));
      throw new Error(body.error||`HTTP ${res.status}`);
    }
    if(!res.headers.get('Content-Type')?.startsWith('application/zip'))throw new Error('下载失败，请刷新页面后重试');
    const blob=await res.blob();
    const url=URL.createObjectURL(blob);
    try{
      const a=document.createElement('a');
      a.href=url;
      a.download=`preview-${runId}.zip`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      toast('已开始下载静态文件','ok');
    }finally{setTimeout(()=>URL.revokeObjectURL(url),60000)}
  }catch(err){toast(err.message,'err')}
  finally{if(button){button.disabled=false;caption.textContent=label}}
}
async function editPreviewBackend(run){
  const pv=state.runPreview;
  if(pv?.runId!==run.id)return;
  const {site,key,url:current,disabled}=previewBackendState(pv);
  if(disabled)return;
  const siteName=site?.name;
  const value=await afPrompt({
    title:site?`${lfT('站点后端','Site backend')}${siteName?` · ${siteName}`:''}`:'自定义预览后端',
    titleData:!!(site&&siteName),
    message:site?lfT('此地址仅应用于当前站点。留空会关闭这个站点的后端访问。','This address applies to the selected site. Leave it blank to disable backend access for the site.'):'预览页会拦截接口请求（fetch / XHR / axios / sendBeacon / WebSocket）：其它站点或站点根路径如 /api 会原样转到这个地址，静态资源仍走预览。留空则不允许访问任何后端。',
    label:'后端地址',
    placeholder:'https://api.example.com',
    defaultValue:current,
    confirmText:'应用'
  });
  if(value===null||value===undefined)return;
  const next=String(value).trim();
  if(pv.session?.url && current===next && (!site||Object.hasOwn(pv.info.siteBackends||{},key))){
    toast(next?'已是当前后端':'当前未设置后端','ok');
    return;
  }
  try{
    const route=site?`/sites/${site.id}/backend`:'/backend';
    const res=await api(`/api/runs/${encodeURIComponent(run.id)}/preview${route}`,{
      method:'PUT',
      body:JSON.stringify({backendUrl:next})
    });
    if(site){
      const updated=res?.preview?.siteBackends?.[key];
      if(typeof updated!=='string')throw new Error('设置后端地址失败');
      const active=state.runPreview;
      if(active?.runId===run.id&&active.info?.id===pv.info.id){
        active.info={...active.info,siteBackends:{...active.info.siteBackends,[key]:updated}};
        if(activePreviewSite(active)?.id===site.id)renderPreviewPane(state.activeRun||run);
      }
      toast(next?'已应用到预览页':'已清除预览后端','ok');
      return;
    }
    persistPreviewBackend(run.id, next);
    let session=res?.session||null;
    if(session?.url){
      session.url=await resolvePreviewSessionURL(session.url);
    }
    const info=res?.preview||state.runPreview?.info||null;
    const sameSession=!!(state.runPreview?.session?.url&&session?.url&&state.runPreview.session.url===session.url);
    state.runPreview={
      runId:run.id,
      loading:false,
      error:'',
      info,
      session,
      backendUrl:session?.backendUrl||next,
      sites:sameSession?(state.runPreview.sites||[]):[],
      activeSiteHref:sameSession?(state.runPreview.activeSiteHref||''):'',
      activeSiteName:sameSession?(state.runPreview.activeSiteName||''):''
    };
    renderPreviewPane(state.activeRun||run);
    toast(next?'已应用到预览页':'已清除预览后端','ok');
  }catch(err){
    toast(err?.message||'设置后端地址失败','err');
  }
}
function renderWorkspacePane(run){
  const host=$('#runDetail');
  if(!run||host?.dataset.runId!==run.id)return;
  syncRunWorkspaceRestoreButton(run,host);
  paintRunActivationProgress(run.id);
  const pane=host.querySelector('[data-run-pane="workspace"]');
  if(!pane)return;
  const frame=pane.querySelector('iframe[data-vscode-frame]');
  const keepFrame=frame?.dataset.runId===run.id&&workspaceIsAvailable(run,state.runWorkspace);
  if(!keepFrame)pane.innerHTML=workspacePaneHTML(run);
  bindWorkspacePane(run,pane);
}
function bindWorkspacePane(run,pane){
  if(!pane)return;
  if(!window.__agentflowVscodeBound){
    window.addEventListener('message',onWorkspaceVscodeMessage);
    window.__agentflowVscodeBound=true;
  }
  pane.querySelectorAll('[data-workspace-refresh]').forEach(button=>button.onclick=()=>loadRunWorkspace(run.id,{refresh:true,restore:true}));
  applyWorkspaceEmbedState(run,pane);
}
async function loadRunWorkspace(runId,{refresh=false,restore=false}={}){
  const run=state.activeRun;
  if(run?.id!==runId||state.selectedRun!==runId)return;
  const cleaned=runWorkspaceWasCleaned(run);
  const cached=state.runWorkspace?.runId===runId?state.runWorkspace:null;
  if(cached?.restoring)return;
  if(cached?.loading){
    cached.restoreRequested ||= restore;
    return;
  }
  if(!refresh&&cached?.cleaned===cleaned)return;
  // Keep the IDE connected while rechecking a previously available checkout.
  const info=workspaceIsAvailable(run,cached)?cached.info:null;
  const ws={runId,cleaned,restoreRequested:restore,loading:true,error:'',info,maximized:!!cached?.maximized};
  state.runWorkspace=ws;
  renderWorkspacePane(run);
  try{
    ws.info=await api(`/api/runs/${encodeURIComponent(runId)}/workspace`);
  }catch(e){
    ws.error=e.message;
  }
  ws.loading=false;
  if(state.selectedRun!==runId||state.runWorkspace!==ws)return;
  if(ws.cleaned!==runWorkspaceWasCleaned(state.activeRun))return loadRunWorkspace(runId,{restore:ws.restoreRequested});
  if(ws.info?.restore?.status==='restoring')return restoreRunWorkspace(runId,true);
  if(ws.restoreRequested&&workspaceCanRestore(state.activeRun,ws))return restoreRunWorkspace(runId);
  renderWorkspacePane(state.activeRun);
}
async function restoreRunWorkspace(runId,inProgress=false){
  const ws=state.runWorkspace;
  if(ws?.runId!==runId||ws.restoring||state.selectedRun!==runId)return;
  const isCurrent=()=>state.selectedRun===runId&&state.runWorkspace===ws;
  ws.restoring=true;
  ws.restoreError='';
  renderWorkspacePane(state.activeRun);
  try{
    if(!inProgress){
      const path='/api/runs/'+encodeURIComponent(runId)+'/workspace/restore';
      for(let retries=0;isCurrent();retries++){
        try{
          const result=await api(path,{method:'POST',headers:{'Prefer':'respond-async'}});
          inProgress=result.workspaceRestore?.status==='restoring';
          break;
        }catch(err){
          if(err.code!=='workspace_busy'||retries>=4)throw err;
          await new Promise(resolve=>setTimeout(resolve,1000));
        }
      }
    }
    if(inProgress)await waitForRunWorkspaceRestore(runId,isCurrent);
    if(isCurrent())await syncRunControlState(runId);
  }catch(e){
    ws.restoreError=e.message;
  }finally{
    ws.restoring=false;
  }
  if(!isCurrent())return;
  if(!ws.restoreError)return loadRunWorkspace(runId,{refresh:true});
  renderWorkspacePane(state.activeRun);
}
function applyWorkspaceEmbedState(run,pane){
  const section=pane?.querySelector('.run-workspace')||pane;
  section?.classList.toggle('maximized',!!state.runWorkspace?.maximized&&state.runWorkspace?.runId===run.id);
}
function onWorkspaceVscodeMessage(ev){
  if(ev.origin!==location.origin||ev.data?.type!=='agentflow-vscode')return;
  const run=state.activeRun;
  if(!run||ev.data.runId!==run.id)return;
  if(ev.data.action==='maximize'){
    const maximized=ev.data.maximized!=null?!!ev.data.maximized:!(state.runWorkspace?.maximized);
    state.runWorkspace={...(state.runWorkspace||{}),runId:run.id,maximized};
    applyWorkspaceEmbedState(run,$('#runDetail')?.querySelector('[data-run-pane="workspace"]'));
    const frame=$('#runDetail')?.querySelector('iframe[data-vscode-frame]');
    try{frame?.contentWindow?.postMessage({type:'agentflow-vscode',action:'maximized',maximized,runId:run.id},location.origin)}catch(e){}
  }
  if(ev.data.action==='popout')openVSCodeWindow(run.id);
}
function runPageTarget(r,nodeId){
  const child=r?.nodes?.[nodeId]?.childRunId||'';
  return child?{runId:child,nodeId:'',child:true}:{runId:r?.id||'',nodeId:nodeId||'',child:false};
}
function runReviewEnabled(run){
  return run.kind!=='workspace'&&!runIsGroupMode(run)&&!['conversation-workspace','free-collaboration'].includes(run.workflowId);
}
function runObservationTarget(run,nodeId=state.selectedRunNode){
  if(!runReviewEnabled(run))return runPageTarget(run,nodeId);
  const approval=run.workflowSnapshot?.nodes?.some(node=>node.id===nodeId&&node.type==='approval');
  const all=state.runObservationScope==='all'||(!state.runObservationScope&&approval);
  return runPageTarget(run,all?'':nodeId);
}
function runObservationScopeHTML(selected,target){
  const current=Boolean(target.nodeId||target.child);
  const nodeLabel=selected?` · ${escapeHTML(selected.name||selected.id)}`:'';
  return `<label class="run-observation-scope"><span>${lfT('范围','Scope')}</span><select data-run-observation-scope>
    <option value="all"${current?'':' selected'}>${lfT('全部节点','All nodes')}</option>
    <option value="node"${current?' selected':''}${selected?'':' disabled'} data-i18n-data>${lfT('当前节点','Current node')}${nodeLabel}</option>
  </select></label>`;
}
function runObservationEmptyHint(run,target,adapter){
  const approval=target.nodeId&&run.workflowSnapshot?.nodes?.some(node=>node.id===target.nodeId&&node.type==='approval');
  if(runReviewEnabled(run)&&approval&&(!adapter||adapter==='live')){
    return lfT('人工审批节点没有 Worker 执行记录。切换到「全部节点」可查看本次运行。','Manual approval has no worker activity. Choose All nodes to inspect this run.');
  }
  if(adapter)return telemetryEmptyHint(adapter,!target.nodeId);
  return target.nodeId?lfT('该节点没有日志','No logs for this node'):lfT('本次运行没有 Worker 日志','No worker logs for this run');
}
function childRunState(id){return state.childRuns?.[id]?.run||null}
function syncChildRunCache(run){
  if(!run?.id||!state.childRuns?.[run.id])return;
  state.childRuns[run.id]={...(state.childRuns[run.id]||{}),run,at:Date.now(),loading:false};
}
// Background timestamps do not affect what the parent shows about this child.
function childRunSignature(run){
  const workflow=run.workflowSnapshot;
  const nodes=(workflow?.nodes||[]).map(node=>{
    const result=run.nodes?.[node.id];
    return [node.id,node.name,result?.status,result?.attempt,result?.reworkCount,
      runStepStatusText(result),runRecoveryKind(result),String(result?.error||'').slice(0,200)];
  });
  return JSON.stringify([run.status,run.pauseRequested,run.cancelRequested,workflow?.name||run.workflowId,nodes]);
}
// Where the child LOOP needs attention: a pending human decision first, then a failure, then the running node.
function childRunFocus(child){
  if(!child)return null;
  const nodes=child.workflowSnapshot?.nodes||[];
  const pick=status=>nodes.find(n=>runNodeForDisplay(child,child.nodes?.[n.id]).status===status);
  for(const status of ['waiting_approval','failed','running']){const node=pick(status);if(node)return{status,node}}
  return{status:normalizeRunStatus(child.status),node:null};
}
function runNodeForDisplay(run,node){
  // Keep the stored approval state available to retry when a cancelled run reopens.
  if(normalizeRunStatus(run?.status)==='cancelled'&&node?.status==='waiting_approval')return {...node,status:'cancelled',activity:''};
  return node||{};
}
function runStepStatusText(result){
  if(result?.status==='succeeded')return /^(?:人工(?:通过|跳过)|已人工跳过|manually passed|passed by operator|skipped by operator)/i.test(result.activity||'')?lfT('人工跳过','Skipped by operator'):lfT('执行完成','Execution finished');
  if(result?.status==='waiting_approval'&&/用户暂停|paused by user/i.test(String(result.activity||'')))return lfT('已暂停','Paused');
  return statusText(result?.status)||lfT('待执行','Pending');
}
function graphNodeView(r,nodeId){
  const x=runNodeForDisplay(r,r.nodes?.[nodeId]);
  const view={cls:x.status||'pending',text:`${runStepStatusText(x)} · attempt ${x.attempt||0}`};
  const focus=x.childRunId&&x.status==='running'?childRunFocus(childRunState(x.childRunId)):null;
  if(focus?.node){
    if(focus.status!=='running')view.cls=focus.status;
    view.text=lfT(`子 LOOP ${statusText(focus.status)} · ${focus.node.name||focus.node.id}`,`Child LOOP ${statusText(focus.status)} · ${focus.node.name||focus.node.id}`);
  }
  return view;
}
// Go zero time marks a node that has not started or finished.
function runTimeMs(value){
  if(!value)return null;
  const ms=new Date(value).getTime();
  return Number.isFinite(ms)&&new Date(ms).getUTCFullYear()>1?ms:null;
}

const runGraphClock=new Intl.DateTimeFormat(undefined,{hour:'2-digit',minute:'2-digit',second:'2-digit',hourCycle:'h23'});

function graphNodeTimeLabel(node){
  const start=runTimeMs(node?.startedAt);
  if(start===null)return '';
  const end=runTimeMs(node.finishedAt);
  return runGraphClock.format(start)+' → '+(end===null?lfT('现在','Now'):runGraphClock.format(end));
}

function runGraphPositions(workflow, parents){
  const columns=workflowStages(workflow), positions=new Map();
  for(const [column, nodes] of columns.entries()){
    const lanes=nodes.map((node,index)=>{
      const upstream=parents.get(node.id).map(edge=>positions.get(edge.source)).filter(Boolean);
      const center=upstream.length?upstream.reduce((sum,pos)=>sum+pos.lane,0)/upstream.length:index-(nodes.length-1)/2;
      return {node,center};
    }).sort((left,right)=>left.center-right.center);
    // Pack each column around its preferred lanes. Single-parent chains stay
    // aligned, and split/merge nodes remain centered on their connected lanes.
    let previous=-Infinity,offset=0;
    for(const lane of lanes){
      previous=Math.max(lane.center,previous+1);
      lane.row=previous;
      offset+=lane.row-lane.center;
    }
    for(const lane of lanes){
      positions.set(lane.node.id,{column,lane:lane.row-offset/lanes.length});
    }
  }
  return {columns:columns.length,positions};
}

/** Render orthogonal bus paths with rounded quadratic corners. */
function runGraphOrthogonalPath(points,radius=6){
  const clean=[];
  for(const pt of points){
    const prev=clean[clean.length-1];
    if(!prev||Math.hypot(pt[0]-prev[0],pt[1]-prev[1])>=0.5)clean.push(pt);
  }
  if(clean.length<2)return '';
  const fmt=n=>Number(n.toFixed(1));
  let d='M '+fmt(clean[0][0])+' '+fmt(clean[0][1]);
  for(let i=1;i<clean.length-1;i++){
    const [px,py]=clean[i-1],[cx,cy]=clean[i],[nx,ny]=clean[i+1];
    const v1x=cx-px,v1y=cy-py,v2x=nx-cx,v2y=ny-cy;
    const l1=Math.hypot(v1x,v1y),l2=Math.hypot(v2x,v2y);
    if(!l1||!l2)continue;
    if(Math.abs(v1x*v2y-v1y*v2x)<1e-3)continue;
    const rad=Math.min(radius,l1/2,l2/2);
    const sx=cx-(v1x/l1)*rad,sy=cy-(v1y/l1)*rad;
    const ex=cx+(v2x/l2)*rad,ey=cy+(v2y/l2)*rad;
    d+=' L '+fmt(sx)+' '+fmt(sy)+' Q '+fmt(cx)+' '+fmt(cy)+' '+fmt(ex)+' '+fmt(ey);
  }
  const last=clean[clean.length-1];
  return d+' L '+fmt(last[0])+' '+fmt(last[1]);
}

function runGraphMergeIntervals(intervals){
  if(!intervals.length)return [];
  const sorted=[...intervals].sort((a,b)=>a[0]-b[0]||a[1]-b[1]);
  const merged=[sorted[0].slice()];
  for(let i=1;i<sorted.length;i++){
    const prev=merged[merged.length-1],cur=sorted[i];
    if(cur[0]<=prev[1])prev[1]=Math.max(prev[1],cur[1]);
    else merged.push(cur.slice());
  }
  return merged;
}

/**
 * Assign horizontal tracks for cross-column edges (>1 column span).
 * Straight unobstructed tracks go first, then level source/target tracks,
 * and obstructed edges pick the nearest clear gap or outer detour lane.
 */
function runGraphLongEdges(edges,positions,width,height){
  const routes=new Map(),taken=[];
  const cardClearance=6,wireClearance=10,outerClearance=16;
  const longEdges=edges.filter(edge=>{
    const s=positions.get(edge.source),t=positions.get(edge.target);
    return s&&t&&t.column-s.column>1;
  });
  const laneFor=edge=>{
    const s=positions.get(edge.source),t=positions.get(edge.target);
    return {edge,s,t,y:s.top+height/2,endY:t.top+height/2};
  };
  const items=longEdges.map(laneFor);
  const cardsBetween=(s,t)=>[...positions.values()].filter(pos=>pos.column>s.column&&pos.column<t.column);
  const isClear=(laneY,cards,s,t)=>cards.every(card=>laneY<=card.top-cardClearance||laneY>=card.top+height+cardClearance)&&
    taken.every(other=>!(other.from<t.column&&s.column<other.to&&Math.abs(laneY-other.y)<wireClearance));

  const tryDirect=(item,preferredY)=>{
    if(routes.has(item.edge.index))return false;
    const cards=cardsBetween(item.s,item.t);
    if(!isClear(preferredY,cards,item.s,item.t))return false;
    taken.push({from:item.s.column,to:item.t.column,y:preferredY});
    routes.set(item.edge.index,{lane:preferredY,direct:preferredY===item.y});
    return true;
  };

  for(const item of items)if(item.y===item.endY)tryDirect(item,item.y);
  for(const item of items)tryDirect(item,item.y);
  for(const item of items)tryDirect(item,item.endY);

  for(const item of items){
    if(routes.has(item.edge.index))continue;
    const {edge,s,t,y,endY}=item;
    const cards=cardsBetween(s,t);
    const cardBlocks=runGraphMergeIntervals(cards.map(card=>[card.top-cardClearance,card.top+height+cardClearance]));
    const overlappingTaken=taken.filter(other=>other.from<t.column&&s.column<other.to);
    const blocked=[...cardBlocks,...overlappingTaken.map(other=>[other.y-wireClearance,other.y+wireClearance])];
    const isUnblocked=val=>blocked.every(([above,below])=>val<=above||val>=below);
    const candidates=[y,endY];
    for(let i=0;i<cardBlocks.length-1;i++)candidates.push((cardBlocks[i][1]+cardBlocks[i+1][0])/2);
    for(const other of overlappingTaken){
      candidates.push(other.y-wireClearance,other.y+wireClearance);
    }
    const valid=candidates.filter(isUnblocked);
    const minTop=cards.length?Math.min(...cards.map(c=>c.top)):Math.min(y,endY);
    const maxBottom=cards.length?Math.max(...cards.map(c=>c.top+height)):Math.max(y,endY);
    const nextOuter=(start,step)=>{
      let val=start;
      for(let k=0;k<=overlappingTaken.length*2;k++,val+=step){
        if(isUnblocked(val))return val;
      }
      return null;
    };
    const aboveOuter=nextOuter(minTop-outerClearance,-wireClearance);
    const belowOuter=nextOuter(maxBottom+outerClearance,wireClearance);
    if(aboveOuter!==null)valid.push(aboveOuter);
    if(belowOuter!==null)valid.push(belowOuter);
    const crossings=val=>overlappingTaken.reduce((count,other)=>count+((y-other.y)*(val-other.y)<0||(endY-other.y)*(val-other.y)<0?1:0),0);
    const score=val=>crossings(val)*10000+Math.abs(val-y)+Math.abs(val-endY);
    valid.sort((a,b)=>score(a)-score(b)||Math.abs(a-y)-Math.abs(b-y));
    const lane=valid[0]??minTop-outerClearance;
    taken.push({from:s.column,to:t.column,y:lane});
    routes.set(edge.index,{lane,direct:false});
  }
  routes.taken=taken;
  return routes;
}

/**
 * Allocate shared vertical rails per column gap so branch stems, merge rails,
 * and cross-column risers keep >= 12px horizontal clearance whenever Y spans overlap.
 */
function runGraphColumnGaps(columns,positions,edges,edgeRoutes,outgoingByNode,incomingByNode,width,height,baseGap){
  const minRailGap=12,padY=8,leftMargin=14,rightMargin=18;
  const mergeSlotByEdge=new Map();
  for(const [targetId,list] of incomingByNode){
    const t=positions.get(targetId),endY=t.top+height/2;
    const above=[],below=[];
    for(const edge of list){
      const s=positions.get(edge.source),route=edgeRoutes.get(edge.index);
      const approachY=t.column-s.column===1?s.top+height/2:route.lane;
      if(approachY<endY-0.5)above.push({edge,dist:endY-approachY});
      else if(approachY>endY+0.5)below.push({edge,dist:approachY-endY});
    }
    for(const [sideName,side] of [['above',above],['below',below]]){
      side.sort((a,b)=>a.dist-b.dist);
      side.forEach(({edge},slot)=>mergeSlotByEdge.set(edge.index,{targetId,side:sideName,slot}));
    }
  }

  const gaps=Array.from({length:Math.max(0,columns-1)},()=>new Map());
  const addDemand=(gapIdx,key,kind,y1,y2,orderKey,meta)=>{
    if(gapIdx<0||gapIdx>=gaps.length)return;
    const map=gaps[gapIdx];
    let item=map.get(key);
    if(!item){item={key,kind,intervals:[],orderKey,refs:[],...meta};map.set(key,item)}
    item.intervals.push([Math.min(y1,y2),Math.max(y1,y2)]);
    item.refs.push(meta.ref);
  };

  for(const edge of edges){
    const s=positions.get(edge.source),t=positions.get(edge.target);
    if(t.column<=s.column)continue;
    const y=s.top+height/2,endY=t.top+height/2;
    const trackY=t.column-s.column===1?endY:edgeRoutes.get(edge.index).lane;
    if(Math.abs(trackY-y)<0.5&&Math.abs(trackY-endY)<0.5)continue;
    const outCount=outgoingByNode.get(edge.source).length;
    const inCount=incomingByNode.get(edge.target).length;
    if(t.column-s.column===1){
      if(outCount>1||inCount<=1){
        addDemand(s.column,'b:'+edge.source,'branch',y,endY,s.top,{nodeId:edge.source,ref:{edgeIndex:edge.index,role:'both'}});
      }else{
        const m=mergeSlotByEdge.get(edge.index);
        const key=m.slot===0?'m:'+edge.target:'m:'+edge.target+':'+m.side+':'+m.slot;
        addDemand(s.column,key,'merge',y,endY,t.top,{targetId:edge.target,slot:m.slot,ref:{edgeIndex:edge.index,role:'both'}});
      }
    }else{
      if(Math.abs(trackY-y)>=0.5){
        addDemand(s.column,'b:'+edge.source,'branch',y,trackY,s.top,{nodeId:edge.source,ref:{edgeIndex:edge.index,role:'depart'}});
      }
      if(Math.abs(trackY-endY)>=0.5){
        const m=mergeSlotByEdge.get(edge.index);
        const key=m.slot===0?'m:'+edge.target:'m:'+edge.target+':'+m.side+':'+m.slot;
        addDemand(t.column-1,key,'merge',trackY,endY,t.top,{targetId:edge.target,slot:m.slot,ref:{edgeIndex:edge.index,role:'arrive'}});
      }
    }
  }

  const overlaps=(aList,bList)=>aList.some(([a0,a1])=>bList.some(([b0,b1])=>Math.min(a1,b1)+padY>Math.max(a0,b0)));
  const packTrack=(tracks,item,minTrack=0)=>{
    let idx=minTrack;
    while(idx<tracks.length&&tracks[idx].some(other=>overlaps(other.intervals,item.intervals)))idx++;
    if(!tracks[idx])tracks[idx]=[];
    tracks[idx].push(item);
    return idx;
  };

  const gapPlan=gaps.map(map=>{
    const items=[...map.values()];
    const branchItems=items.filter(i=>i.kind==='branch').sort((a,b)=>a.orderKey-b.orderKey||a.key.localeCompare(b.key));
    const mergeMainItems=items.filter(i=>i.kind==='merge'&&i.slot===0).sort((a,b)=>a.orderKey-b.orderKey||a.key.localeCompare(b.key));
    const mergeExtraItems=items.filter(i=>i.kind==='merge'&&i.slot>0).sort((a,b)=>a.slot-b.slot||a.orderKey-b.orderKey);
    const branchTracks=[],mergeTracks=[],mainTrackByTarget=new Map();
    for(const item of branchItems)item.track=packTrack(branchTracks,item,0);
    for(const item of mergeMainItems){
      const track=packTrack(mergeTracks,item,0);
      item.track=track;
      mainTrackByTarget.set(item.targetId,track);
    }
    for(const item of mergeExtraItems){
      const minTrack=(mainTrackByTarget.get(item.targetId)??0)+1;
      item.track=packTrack(mergeTracks,item,minTrack);
    }
    const B=branchTracks.length,M=mergeTracks.length,total=B+M;
    const gapWidth=Math.max(baseGap,total?leftMargin+rightMargin+(total-1)*minRailGap:baseGap);
    return {items,B,M,total,gapWidth};
  });

  const colLeft=[0];
  for(let c=1;c<columns;c++)colLeft[c]=colLeft[c-1]+width+gapPlan[c-1].gapWidth;

  const branchRailX=new Map(),edgeTurnX=new Map(),targetMergeX=new Map();
  gapPlan.forEach((plan,c)=>{
    const colRight=colLeft[c]+width,nextLeft=colLeft[c+1];
    const startX=colRight+leftMargin,endX=nextLeft-rightMargin;
    const step=plan.total>1?Math.min(18,Math.max(minRailGap,(endX-startX)/(plan.total-1))):0;
    const span=(plan.total-1)*step;
    const baseX=plan.total>1?startX+((endX-startX)-span)/2:0;
    for(const item of plan.items){
      let xVal;
      if(plan.B===1&&plan.M===0)xVal=colRight+20;
      else if(plan.B===0&&plan.M===1)xVal=nextLeft-24;
      else{
        const slot=item.kind==='branch'?item.track:(plan.total-1-item.track);
        xVal=baseX+slot*step;
      }
      if(item.kind==='branch')branchRailX.set(item.nodeId,xVal);
      else if(item.slot===0)targetMergeX.set(item.targetId,xVal);
      for(const ref of item.refs){
        let entry=edgeTurnX.get(ref.edgeIndex);
        if(!entry){entry={};edgeTurnX.set(ref.edgeIndex,entry)}
        if(ref.role==='both'){entry.depart=xVal;entry.arrive=xVal;}
        else entry[ref.role]=xVal;
      }
    }
  });
  return {colLeft,branchRailX,edgeTurnX,targetMergeX};
}

function updateRunGraphEdge(path, r, workflow){
  const edge=(workflow.edges||[])[Number(path.dataset.runEdgeIndex)];
  if(!edge)return;
  const source=r.nodes?.[edge.source];
  const conditional=edge.condition||workflow.nodes.find(node=>node.id===edge.source)?.defaultTarget===edge.target;
  const skipped=source?.status==='skipped'||(conditional&&source?.routeDecision&&!source.routeDecision.selectedEdges?.[routeEdgeKeyUI(edge,Number(path.dataset.runEdgeIndex),source.routeDecision)]);
  path.classList.toggle('is-skipped',!!skipped);
}

/**
 * Keep one terminal arrowhead per target node when idle so merged rails never
 * double-darken, and switch highlighted edges to the active arrow marker.
 */
function syncRunGraphEdges(wires){
  if(!wires)return;
  const paths=[...wires.querySelectorAll('.run-graph-edge')];
  const byTarget=new Map();
  for(const path of paths){
    const target=path.dataset.runEdgeTarget||'';
    if(!byTarget.has(target))byTarget.set(target,[]);
    byTarget.get(target).push(path);
  }
  const repByTarget=new Map();
  for(const [target,list] of byTarget){
    repByTarget.set(target,list.find(p=>!p.classList.contains('is-skipped'))||list[0]);
  }
  for(const path of paths){
    if(path.classList.contains('is-highlighted')){
      path.setAttribute('marker-end','url(#runGraphArrowActive)');
    }else if(repByTarget.get(path.dataset.runEdgeTarget||'')===path){
      path.setAttribute('marker-end','url(#runGraphArrow)');
    }else{
      path.removeAttribute('marker-end');
    }
  }
}

function runDetailWorkflow(r){
  return r.workflowSnapshot?.id?r.workflowSnapshot:((state.data.workflows||[]).find(w=>w.id===r.workflowId)||state.workflow||{id:r.workflowId||'',name:r.workflowId||'流程',nodes:[],edges:[],version:1});
}

function renderRunTopology(graph,r,workflow,nodes){
  const buttons=new Map([...graph.querySelectorAll('[data-run-node]')].map(btn=>[btn.dataset.runNode,btn]));
  if(!buttons.size)return;
  const byId=new Map(nodes.map(node=>[node.id,node]));
  const parents=new Map(nodes.map(node=>[node.id,[]]));
  const edges=(workflow.edges||[]).map((edge,index)=>({...edge,index})).filter(edge=>byId.has(edge.source)&&byId.has(edge.target));
  for(const edge of edges)parents.get(edge.target).push(edge);
  const {columns,positions}=runGraphPositions({nodes,edges},parents);
  const width=192,height=76,columnGap=56,rowGap=32,pad=10,cornerRadius=6,arrowGap=2;
  const lanes=[...positions.values()].map(pos=>pos.lane);
  const top=Math.min(...lanes),bottom=Math.max(...lanes);
  for(const pos of positions.values()){
    pos.top=(pos.lane-top)*(height+rowGap);
  }
  const edgeRoutes=runGraphLongEdges(edges,positions,width,height);
  const outgoingByNode=new Map(),incomingByNode=new Map();
  for(const edge of edges){
    const s=positions.get(edge.source),t=positions.get(edge.target);
    if(t.column<=s.column)continue;
    if(!outgoingByNode.has(edge.source))outgoingByNode.set(edge.source,[]);
    if(!incomingByNode.has(edge.target))incomingByNode.set(edge.target,[]);
    outgoingByNode.get(edge.source).push(edge);
    incomingByNode.get(edge.target).push(edge);
  }
  const {colLeft,branchRailX,edgeTurnX,targetMergeX}=runGraphColumnGaps(columns,positions,edges,edgeRoutes,outgoingByNode,incomingByNode,width,height,columnGap);
  for(const pos of positions.values()){
    pos.left=colLeft[pos.column]??0;
  }

  // Assign staggered lanes and outer X margins for backward/same-column edges.
  const takenBack=[...(edgeRoutes.taken||[])];
  const backRoutes=new Map();
  const backEdges=edges.filter(edge=>positions.get(edge.target).column<=positions.get(edge.source).column)
    .sort((a,b)=>positions.get(b.source).top-positions.get(a.source).top||positions.get(a.target).top-positions.get(b.target).top);
  const backDeparts=new Map(),backArrives=new Map();
  for(const edge of backEdges){
    const s=positions.get(edge.source),t=positions.get(edge.target);
    const minC=Math.min(s.column,t.column),maxC=Math.max(s.column,t.column);
    const spanCards=[...positions.values()].filter(pos=>pos.column>=minC&&pos.column<=maxC);
    const minCardBottom=spanCards.reduce((m,c)=>Math.max(m,c.top+height),Math.max(s.top,t.top)+height);
    let lane=minCardBottom+18;
    while(takenBack.some(other=>!(other.to<minC||maxC<other.from)&&Math.abs(lane-other.y)<12))lane+=12;
    takenBack.push({from:minC,to:maxC,y:lane});
    const dSlot=backDeparts.get(s.column)||0;backDeparts.set(s.column,dSlot+1);
    const aSlot=backArrives.get(t.column)||0;backArrives.set(t.column,aSlot+1);
    backRoutes.set(edge.index,{lane,departX:s.left+width+18+dSlot*12,arriveX:t.left-18-aSlot*12});
  }

  const detourLanes=[...edgeRoutes.values()].map(route=>route.lane).filter(lane=>lane!==undefined);
  const backLanes=[...backRoutes.values()].map(r=>r.lane);
  const allExtraLanes=[...detourLanes,...backLanes];
  const graphTop=Math.min(0,...allExtraLanes.map(y=>y-6));
  const graphBottom=Math.max(height+(bottom-top)*(height+rowGap),...allExtraLanes.map(y=>y+6));
  const graphLeft=Math.min(0,...[...backRoutes.values()].map(r=>r.arriveX-6));
  const graphRight=Math.max(colLeft[columns-1]+width,...[...backRoutes.values()].map(r=>r.departX+6));
  const offset=pad-graphTop,xOffset=pad-graphLeft;
  const graphWidth=2*pad+graphRight-graphLeft;
  const graphHeight=2*pad+graphBottom-graphTop;
  for(const pos of positions.values())pos.left+=xOffset;
  for(const [k,v] of branchRailX)branchRailX.set(k,v+xOffset);
  for(const [k,v] of targetMergeX)targetMergeX.set(k,v+xOffset);
  for(const entry of edgeTurnX.values()){
    if(entry.depart!==undefined)entry.depart+=xOffset;
    if(entry.arrive!==undefined)entry.arrive+=xOffset;
  }
  for(const b of backRoutes.values()){b.departX+=xOffset;b.arriveX+=xOffset;}

  const surface=document.createElement('div');
  surface.className='run-graph-layout';
  surface.style.width=graphWidth+'px';
  surface.style.height=graphHeight+'px';
  const svgNS='http://www.w3.org/2000/svg';
  const wires=document.createElementNS(svgNS,'svg');
  wires.classList.add('run-graph-dependencies');
  wires.setAttribute('viewBox','0 0 '+graphWidth+' '+graphHeight);
  wires.setAttribute('aria-hidden','true');
  const defs=document.createElementNS(svgNS,'defs');
  for(const [id,cls] of [['runGraphArrow','run-graph-arrow'],['runGraphArrowActive','run-graph-arrow is-active']]){
    const marker=document.createElementNS(svgNS,'marker');
    marker.setAttribute('id',id);
    marker.setAttribute('viewBox','0 0 10 10');
    marker.setAttribute('refX','8');
    marker.setAttribute('refY','5');
    marker.setAttribute('markerWidth','6');
    marker.setAttribute('markerHeight','6');
    marker.setAttribute('orient','auto');
    const tri=document.createElementNS(svgNS,'path');
    tri.setAttribute('d','M 1 1.5 L 8.5 5 L 1 8.5 z');
    tri.setAttribute('class',cls);
    marker.append(tri);
    defs.append(marker);
  }
  const edgeLayer=document.createElementNS(svgNS,'g');
  edgeLayer.classList.add('run-graph-edges');
  const junctionLayer=document.createElementNS(svgNS,'g');
  junctionLayer.classList.add('run-graph-junctions');
  wires.append(defs,edgeLayer,junctionLayer);
  surface.append(wires);

  for(const [id,pos] of positions){
    const btn=buttons.get(id);
    if(!btn)continue;
    pos.top+=offset;
    Object.assign(btn.style,{left:pos.left+'px',top:pos.top+'px',width:width+'px',height:height+'px'});
    const incoming=parents.get(id);
    const upstream=incoming.map(edge=>byId.get(edge.source).name).filter(Boolean);
    const details=incoming.filter(edge=>edge.condition||byId.get(edge.source).defaultTarget===id).map(edge=>{
      const condition=edgeConditionLabel(edge)||(byId.get(edge.source).defaultTarget===id?lfT('默认分支','Default route'):lfT('条件','Condition'));
      return condition+' · '+edgeRunLabel(edge,edge.index,r,workflow);
    });
    const small=btn.querySelector('small');
    small.dataset.dependencyText=(upstream.length?' · '+lfT('上游','Upstream')+' '+upstream.join('、'):'')+
      (details.length?' · '+details.join('；'):'');
    small.append(small.dataset.dependencyText);
    btn.title=[byId.get(id).name,small.textContent].join(' · ');
    const time=document.createElement('span');
    time.className='graph-node-time';
    time.textContent=graphNodeTimeLabel(r.nodes?.[id]);
    time.title=time.textContent;
    time.hidden=!time.textContent;
    small.after(time);
    surface.append(btn);
  }

  for(const edge of edges){
    const s=positions.get(edge.source),t=positions.get(edge.target);
    const x=s.left+width,y=s.top+height/2,endX=t.left-arrowGap,endY=t.top+height/2;
    let pts;
    if(t.column<=s.column){
      const b=backRoutes.get(edge.index),lane=b.lane+offset;
      pts=[[x,y],[b.departX,y],[b.departX,lane],[b.arriveX,lane],[b.arriveX,endY],[endX,endY]];
    }else{
      const route=edgeRoutes.get(edge.index);
      const trackY=t.column-s.column===1?endY:route.lane+offset;
      const turns=edgeTurnX.get(edge.index)||{};
      const bX=turns.depart??branchRailX.get(edge.source)??(x+20);
      const mX=turns.arrive??targetMergeX.get(edge.target)??(t.left-24);
      if(Math.abs(trackY-y)<0.5&&Math.abs(trackY-endY)<0.5){
        pts=[[x,y],[endX,endY]];
      }else if(t.column-s.column===1){
        const turnX=turns.depart??turns.arrive??bX;
        pts=[[x,y],[turnX,y],[turnX,endY],[endX,endY]];
      }else{
        pts=[[x,y]];
        if(Math.abs(trackY-y)>=0.5)pts.push([bX,y],[bX,trackY]);
        if(Math.abs(trackY-endY)>=0.5)pts.push([mX,trackY],[mX,endY]);
        pts.push([endX,endY]);
      }
    }
    const path=document.createElementNS(svgNS,'path');
    path.classList.add('run-graph-edge');
    path.dataset.runEdgeIndex=edge.index;
    path.dataset.runEdgeSource=edge.source;
    path.dataset.runEdgeTarget=edge.target;
    path.setAttribute('d',runGraphOrthogonalPath(pts,cornerRadius));
    updateRunGraphEdge(path,r,workflow);
    edgeLayer.append(path);
  }

  // Add subtle branch/merge junction dots where >=2 edges split or converge.
  const addJunction=(jx,jy,edgeList)=>{
    const dot=document.createElementNS(svgNS,'circle');
    dot.classList.add('run-graph-junction');
    dot.setAttribute('cx',jx.toFixed(1));
    dot.setAttribute('cy',jy.toFixed(1));
    dot.setAttribute('r','3.2');
    dot.dataset.runJunctionEdges=edgeList.map(e=>e.index).join(',');
    junctionLayer.append(dot);
  };
  for(const [nodeId,list] of outgoingByNode){
    if(list.length<2)continue;
    const s=positions.get(nodeId),y=s.top+height/2,bX=branchRailX.get(nodeId);
    if(bX===undefined)continue;
    const ys=list.map(e=>{
      const t=positions.get(e.target);
      return t.column-s.column===1?t.top+height/2:edgeRoutes.get(e.index).lane+offset;
    });
    const hasAbove=ys.some(v=>v<y-0.5),hasBelow=ys.some(v=>v>y+0.5),hasCenter=ys.some(v=>Math.abs(v-y)<0.5);
    const jy=(hasCenter||(hasAbove&&hasBelow))?y:(hasAbove?Math.max(...ys):Math.min(...ys));
    addJunction(bX,jy,list);
  }
  for(const [targetId,list] of incomingByNode){
    if(list.length<2)continue;
    const t=positions.get(targetId),endY=t.top+height/2;
    let mX=targetMergeX.get(targetId);
    if(mX===undefined){
      const turnXs=list.map(e=>edgeTurnX.get(e.index)?.depart).filter(v=>v!==undefined);
      if(turnXs.length)mX=Math.max(...turnXs);
    }
    if(mX!==undefined)addJunction(mX,endY,list);
  }

  syncRunGraphEdges(wires);

  const setHoveredNode=nodeId=>{
    const edgePaths=[...edgeLayer.querySelectorAll('.run-graph-edge')];
    const dots=[...junctionLayer.querySelectorAll('.run-graph-junction')];
    if(!nodeId){
      edgePaths.sort((a,b)=>Number(a.dataset.runEdgeIndex)-Number(b.dataset.runEdgeIndex)).forEach(p=>{
        p.classList.remove('is-highlighted','is-dimmed');
        edgeLayer.append(p);
      });
      dots.forEach(d=>d.classList.remove('is-highlighted','is-dimmed'));
      syncRunGraphEdges(wires);
      return;
    }
    const activeIds=new Set();
    const highlighted=[];
    for(const p of edgePaths){
      const hit=p.dataset.runEdgeSource===nodeId||p.dataset.runEdgeTarget===nodeId;
      p.classList.toggle('is-highlighted',hit);
      p.classList.toggle('is-dimmed',!hit);
      if(hit){activeIds.add(p.dataset.runEdgeIndex);highlighted.push(p);}
    }
    highlighted.forEach(p=>edgeLayer.append(p));
    for(const d of dots){
      const linked=(d.dataset.runJunctionEdges||'').split(',').some(id=>activeIds.has(id));
      d.classList.toggle('is-highlighted',linked);
      d.classList.toggle('is-dimmed',!linked);
    }
    syncRunGraphEdges(wires);
  };
  surface.addEventListener('mouseover',ev=>{
    const btn=ev.target.closest?.('[data-run-node]');
    if(btn)setHoveredNode(btn.dataset.runNode);
  });
  surface.addEventListener('mouseout',ev=>{
    const btn=ev.target.closest?.('[data-run-node]');
    if(!btn)return;
    const next=ev.relatedTarget?.closest?.('[data-run-node]');
    if(next!==btn)setHoveredNode(next?next.dataset.runNode:null);
  });

  graph.replaceChildren(surface);
}
function runNodeIcon(kind){
  const types=typeof FLOW_NODE_TYPES==='object'&&FLOW_NODE_TYPES?FLOW_NODE_TYPES:{};
  const name=types[kind]?.icon||'bot';
  return typeof flowPalette!=='undefined'?flowPalette.icon(name,16):'';
}
const CHILD_RUN_POLL_MS=4000;
function childRunParentNodeSignature(nodeResult){
  if(!nodeResult)return '';
  return `${nodeResult.status||''}:${nodeResult.attempt||0}:${nodeResult.finishedAt||''}`;
}
function childRunNeedsRefresh(parentRun,nodeResult,cached,now=Date.now(),force=false){
  if(cached?.loading)return false;
  if(!cached?.run)return true;
  if(force)return true;
  const childStatus=normalizeRunStatus(cached.run.status)||'';
  const childLive=['running','waiting','queued'].includes(childStatus);
  const parentLive=['running','waiting','queued'].includes(parentRun?.status||'');
  const nodeSig=childRunParentNodeSignature(nodeResult);
  // Force an immediate re-fetch (bypassing both !live and the 4s throttle) when
  // the parent node changed state/attempt since the cached fetch, or when the
  // parent/node reached a state that disagrees with the cached child status
  // (e.g. a failed child later retried and recovered, or a parent cancel cascaded).
  if(nodeSig&&cached.parentNodeSig!==undefined&&cached.parentNodeSig!==nodeSig)return true;
  const nodeStatus=nodeResult?.status||'';
  if(nodeStatus==='succeeded'&&childStatus!=='succeeded')return true;
  if(nodeStatus==='cancelled'&&childStatus!=='cancelled')return true;
  if(nodeStatus==='failed'&&childStatus!=='failed'&&childStatus!=='cancelled'){
    return cached.parentNodeSig!==nodeSig||now-(cached.at||0)>=CHILD_RUN_POLL_MS;
  }
  if(!parentLive&&childLive)return cached.parentNodeSig!==nodeSig||now-(cached.at||0)>=CHILD_RUN_POLL_MS;
  const canRetry=parentRun?.status==='failed'&&nodeStatus==='failed'&&childStatus==='failed';
  return (childLive||canRetry)&&now-(cached.at||0)>=CHILD_RUN_POLL_MS;
}
function shouldPollFailedParentAfterChildSucceeded(tick){
  // Poll every 4s for the first 24s (ticks 0..5), then back off to 8s (ticks 6..17)
  // and 16s thereafter, without stopping while the failed parent detail stays open.
  if(tick<6)return true;
  if(tick<18)return (tick-5)%2===0;
  return (tick-17)%4===0;
}
function refreshFailedParentRun(id){
  if(state.childParentLoad?.id===id)return;
  const request={id};
  state.childParentLoad=request;
  void loadSelectedRunDetail(id,{background:true}).finally(()=>{
    if(state.childParentLoad===request)state.childParentLoad=null;
  });
}
function refreshChildRuns(r,{force=false}={}){
  state.childRuns=state.childRuns||{};
  const refs=new Map();
  for(const nodeResult of Object.values(r?.nodes||{})){
    if(nodeResult?.childRunId&&!refs.has(nodeResult.childRunId))refs.set(nodeResult.childRunId,nodeResult);
  }
  const ids=[...refs.keys()];
  const now=Date.now();
  for(const [id,nodeResult] of refs.entries()){
    const cached=state.childRuns[id];
    if(!childRunNeedsRefresh(r,nodeResult,cached,now,force))continue;
    const before=cached?.run?childRunSignature(cached.run):'';
    const parentNodeSig=childRunParentNodeSignature(nodeResult);
    const request={...(cached||{}),loading:true,at:now,parentNodeSig};
    state.childRuns[id]=request;
    api(`/api/runs/${encodeURIComponent(id)}`,{silent:true}).then(run=>{
      if(state.childRuns[id]!==request)return;
      state.childRuns[id]={run,at:Date.now(),loading:false,parentNodeSig};
      const parent=state.activeRun;
      if(childRunSignature(run)===before||parent?.id!==r.id||state.selectedRun!==r.id||
        !Object.values(parent.nodes||{}).some(n=>n?.childRunId===id))return;
      renderRunDetail(parent);
      if(cached?.run&&parent.status==='failed')refreshFailedParentRun(parent.id);
    }).catch(()=>{
      if(state.childRuns[id]===request)state.childRuns[id]={...(cached||{}),loading:false,at:Date.now()};
    });
  }
  return ids;
}
function hasUnsettledChildRuns(r,ids){
  return ids.some(id=>{
    const status=state.childRuns?.[id]?.run?.status;
    return !status||['running','waiting','queued'].includes(status);
  });
}
// A parent run's own stream stays quiet while its child waits or runs, so poll the child here.
// When a parent reaches a terminal state (e.g. cancelled) while a cached child is still live,
// keep a short bounded convergence poll until the child settles so the embedded panel does not freeze.
function watchChildRuns(r){
  const ids=refreshChildRuns(r);
  const parentLive=['queued','running','waiting'].includes(r.status);
  const recovering=r.status==='failed'&&Object.values(r.nodes||{}).some(n=>n?.status==='failed'&&n.childRunId);
  const settling=!parentLive&&ids.length>0&&hasUnsettledChildRuns(r,ids);
  const mode=parentLive?'live':recovering?'recovery':settling?'settling':'idle';
  if(state.childRunTimer&&state.childRunWatch===r.id&&state.childRunWatchMode===mode)return;
  clearInterval(state.childRunTimer);state.childRunTimer=null;state.childRunWatchMode='idle';
  if(!ids.length||mode==='idle')return;
  state.childRunWatch=r.id;
  state.childRunWatchMode=mode;
  // Entering recovery watch takes over parent reads from any finished-run
  // poll started before this render, restoring the recovery backoff.
  if(mode==='recovery'&&state.poll&&state.finishedPollRunId===r.id)stopLiveRun();
  let settleTicks=0;
  let parentSettleTicks=0;
  state.childRunTimer=setInterval(()=>{
    const run=state.activeRun;
    if(activeViewName()!=='runs'||$('#runsDetailSection')?.hidden||run?.id!==r.id||state.selectedRun!==r.id){
      clearInterval(state.childRunTimer);state.childRunTimer=null;state.childRunWatchMode='idle';return;
    }
    if(mode==='settling'){
      const currentIds=[...new Set(Object.values(run.nodes||{}).map(n=>n?.childRunId).filter(Boolean))];
      if(!hasUnsettledChildRuns(run,currentIds)||++settleTicks>6){
        clearInterval(state.childRunTimer);state.childRunTimer=null;state.childRunWatchMode='idle';
        return;
      }
      refreshChildRuns(run,{force:true});
      return;
    }
    if(mode==='live'&&!['queued','running','waiting'].includes(run.status)){
      clearInterval(state.childRunTimer);state.childRunTimer=null;state.childRunWatchMode='idle';
      watchChildRuns(run);
      return;
    }
    refreshChildRuns(run);
    if(mode==='recovery'){
      // A child may resume or finish before its parent finishes restoring the workspace.
      // Keep checking the parent while the detail stays open, backing off after 24s when
      // the child already succeeded so long workspace restores still converge.
      const statuses=Object.values(run.nodes||{}).filter(n=>n?.status==='failed'&&n.childRunId)
        .map(n=>childRunState(n.childRunId)?.status);
      const childLive=statuses.some(status=>['queued','running','waiting'].includes(status));
      const childSucceeded=statuses.includes('succeeded');
      if(childLive||!childSucceeded)parentSettleTicks=0;
      if(childLive||(childSucceeded&&shouldPollFailedParentAfterChildSucceeded(parentSettleTicks++))){
        refreshFailedParentRun(run.id);
      }
    }
    if(runObservationTarget(run).child)refreshRunPagesDelta(run.id);
  },mode==='settling'?1200:CHILD_RUN_POLL_MS);
}
function childSOPPanelHTML(r,nodeId){
  const x=r?.nodes?.[nodeId];
  if(!x?.childRunId)return '';
  const child=childRunState(x.childRunId);
  const open=`<button type="button" class="button ghost small" data-open-child-run="${escapeHTML(x.childRunId)}">${lfT('打开子 LOOP 运行','Open child LOOP run')}</button>`;
  if(!child)return `<div class="child-sop-panel"><div class="child-sop-head"><b>${lfT('子 LOOP 运行','Child LOOP run')}</b>${open}</div><p class="muted">${lfT('正在加载子 LOOP 状态…','Loading child LOOP status…')}</p></div>`;
  const rows=(child.workflowSnapshot?.nodes||[]).map(n=>{
    const result=runNodeForDisplay(child,child.nodes?.[n.id]);
    const reason=runRecoveryGuidance(result)?.reason||(result.status==='failed'?String(result.error||'').slice(0,200):'');
    return `<div class="child-sop-row"><span data-i18n-data>${escapeHTML(n.name||n.id)}</span><span class="status ${escapeHTML(result.status||'pending')}">${runStepStatusText(result)}</span>${reason?`<small data-i18n-data>${escapeHTML(reason)}</small>`:''}</div>`;
  }).join('');
  const childName=child.workflowSnapshot?.name||child.workflowId||'';
  return `<div class="child-sop-panel"><div class="child-sop-head"><b data-i18n-skip>${lfT('子 LOOP：','Child LOOP: ')}<span>${escapeHTML(childName)}</span></b><span class="status ${runDisplayStatusClass(child)}">${runDisplayStatus(child)}</span>${open}</div>${rows}</div>`;
}
function childSOPCalloutHTML(r){
  const out=[];
  for(const [nodeId,x] of Object.entries(r?.nodes||{})){
    if(!x?.childRunId)continue;
    if(x.status!=='running'&&!(x.status==='failed'&&r.status==='failed'))continue;
    const child=childRunState(x.childRunId);
    if(!child){
      if(x.status==='failed'){
        const parentName=(r.workflowSnapshot?.nodes||[]).find(n=>n.id===nodeId)?.name||nodeId;
        const title=lfT(`「${parentName}」里的子 LOOP 失败了`,`Child LOOP inside “${parentName}” failed`);
        const detail=lfT('请打开子 LOOP 查看失败原因和恢复入口。恢复成功后父流程会继续。','Open the child LOOP to check the failure reason and recovery options. The parent LOOP resumes automatically once it recovers.');
        out.push(`<div class="child-sop-callout failed"><div><b data-i18n-skip>${escapeHTML(title)}</b><p data-i18n-skip>${escapeHTML(detail)}</p></div><button type="button" class="button primary small" data-open-child-run="${escapeHTML(x.childRunId)}">${lfT('查看子 LOOP 运行','View child LOOP run')}</button></div>`);
      }
      continue;
    }
    const focus=childRunFocus(child);
    if(!focus?.node||!['waiting_approval','failed'].includes(focus.status))continue;
    const parentName=(r.workflowSnapshot?.nodes||[]).find(n=>n.id===nodeId)?.name||nodeId,childName=child.workflowSnapshot?.name||child.workflowId||'';
    const nodeName=focus.node.name||focus.node.id,result=child.nodes?.[focus.node.id];
    const recovery=runRecoveryGuidance(result),review=focus.status==='waiting_approval'&&!recovery;
    const title=review
      ?lfT(`「${parentName}」里的子 LOOP 待人工确认`,`Child LOOP inside “${parentName}” awaits human approval`)
      :lfT(`「${parentName}」里的子 LOOP 需要恢复执行`,`Child LOOP inside “${parentName}” needs recovery`);
    const reason=recovery?.reason||(result?.error?lfT(`失败原因 ${String(result.error).slice(0,200)}`,`Failure reason: ${String(result.error).slice(0,200)}`):'');
    const detail=review
      ?lfT(`子 LOOP「${childName}」的节点「${nodeName}」需要人工判断，请在子 LOOP 运行里处理，处理完父流程会自动继续。`,`Step “${nodeName}” in child LOOP “${childName}” needs human confirmation. Handle it in the child LOOP run; the parent LOOP resumes automatically afterwards.`)
      :lfT(`子 LOOP「${childName}」的节点「${nodeName}」停止执行。${reason} 请打开子 LOOP 查看恢复入口。`,`Step “${nodeName}” in child LOOP “${childName}” stopped.${reason?` ${reason}`:''} Open the child LOOP to view recovery options.`);
    out.push(`<div class="child-sop-callout ${focus.status}"><div><b data-i18n-skip>${escapeHTML(title)}</b><p data-i18n-skip>${escapeHTML(detail)}</p></div><button type="button" class="button primary small" data-open-child-run="${escapeHTML(x.childRunId)}">${review?lfT('去确认','Review'):lfT('查看子 LOOP 运行','View child LOOP run')}</button></div>`);
  }
  return out.join('');
}
function openRunDetailFresh(id){
  if(!id)return;
  state.selectedRunNode=null;state.runLogs=null;state.runTelemetry=null;
  showRunDetail(id);
}
function bindChildSOPActions(host,r,pg){
  host.querySelectorAll('[data-open-child-run]').forEach(b=>b.onclick=e=>{e.stopPropagation();openRunDetailFresh(b.dataset.openChildRun)});
  host.querySelector('[data-open-parent-run]')?.addEventListener('click',e=>{e.stopPropagation();openRunDetailFresh(e.currentTarget.dataset.openParentRun)});
  watchChildRuns(r);
}

function runIsGroupMode(r){return r?.kind!=='workspace'&&r?.workflowSnapshot?.collaborationMode==='group'}
function runFrozenSopNodes(r,wf){
  const frozen=wf?.sopCheckpoint?.workflow||wf;
  return (frozen.nodes||[]).filter(n=>!n.requestId);
}
function runProgressCellHTML(r,wf,progress,graphNodes){
  if(wf.groupCompletion){
    return `<div class="run-progress-cell"><span>${lfT('交付状态','Delivery status')}</span><b>${lfT('用户已验收 · 交付闭环','Accepted · Delivery closed')}</b><small class="run-progress-pct">${lfT(`${progress.done} / ${progress.total} 节点已结束 · 执行进度不代表测试通过`,`${progress.done} / ${progress.total} steps finished · progress does not imply tests passed`)}</small></div>`;
  }
  if(!runIsGroupMode(r)){
    return `<div class="run-progress-cell"><span>${lfT('执行进度','Progress')}</span><b>${lfT(`${progress.done} / ${progress.total} 节点已结束`,`${progress.done} / ${progress.total} steps finished`)}</b><div class="run-progress large"><i style="width:${progress.pct}%"></i></div><small class="run-progress-pct">${lfT(`${progress.pct}% 已完成`,`${progress.pct}% completed`)}</small></div>`;
  }
  const live=(wf.nodes||[]).filter(n=>n.requestId).length;
  return `<div class="run-progress-cell"><span>${lfT('协作模式','Collaboration')}</span><b>${lfT('历史协作记录','Past collaboration')}</b><small class="run-progress-pct">${lfT(`LOOP 主干已冷冻 · ${graphNodes.length} 步可展开 · 群内任务 ${live} 个`,`LOOP frozen · ${graphNodes.length} expandable steps · ${live} group tasks`)}</small></div>`;
}
function runModeChipHTML(r,wf){if(r?.kind==='workspace')return `<span class="run-meta-chip">${lfT('对话工作区','Chat workspace')}</span>`;
  if(runIsGroupMode(r))return `<span class="run-meta-chip">${lfT('历史协作记录','Past collaboration')}</span><span class="run-meta-chip">${lfT(`冷冻 LOOP v${wf.sopCheckpoint?.workflow?.version||wf.version||1}`,`Frozen LOOP v${wf.sopCheckpoint?.workflow?.version||wf.version||1}`)}</span>`;
  return `<span class="run-meta-chip">LOOP v${wf.version||1}</span>`;
}

function bindRunDetailTabs(run,host){
  const tabs=[...host.querySelectorAll('[data-run-tab]')];
  function selectTab(tab){
    if(state.selectedRun!==run.id)return;
    if((state.runDetailTab||'overview')===tab&&tab!=='workspace')return;
    state.runDetailTab=tab;
    tabs.forEach(button=>{
      const active=button.dataset.runTab===tab;
      button.classList.toggle('active',active);
      button.setAttribute('aria-selected',String(active));
      button.tabIndex=active?0:-1;
    });
    host.querySelectorAll('[data-run-pane]').forEach(pane=>pane.hidden=pane.dataset.runPane!==tab);
    if(runReviewEnabled(run)){
      host.querySelector('.run-detail-main').scrollTop=0;
      if(state.uiScroll)state.uiScroll.mainTop=0;
      host.querySelector('.run-info')?.removeAttribute('open');
    }
    paintRunActivationProgress(run.id);
    if(tab==='preview')return loadRunPreview(run.id);
    host.querySelector('[data-run-pane="preview"]')?.__lfCloseSitePopover?.();
    stopPreviewPoll();
    if(tab==='workspace')return loadRunWorkspace(run.id,{refresh:true,restore:true});
    if(tab==='eval')return loadRunEval(run.id);
  }
  tabs.forEach((button,index)=>{
    button.tabIndex=button.classList.contains('active')?0:-1;
    button.onclick=()=>selectTab(button.dataset.runTab);
    button.onkeydown=event=>{
      const offset={ArrowLeft:-1,ArrowRight:1}[event.key];
      const next=event.key==='Home'?tabs[0]:event.key==='End'?tabs.at(-1):
        offset?tabs[(index+offset+tabs.length)%tabs.length]:null;
      if(!next)return;
      event.preventDefault();
      next.focus();
      selectTab(next.dataset.runTab);
    };
  });
  const restoreButton=host.querySelector('[data-workspace-restore]');
  if(restoreButton)restoreButton.onclick=()=>selectTab('workspace');
  syncRunWorkspaceRestoreButton(run,host);
}
function runSandboxDetails(run){
  const id=run.workflowSnapshot?.sandboxProfileId||run.sandboxId||'—';
  const decision=run.events?.find(event=>event.type==='sandbox.selected');
  return {id,title:decision?.message||run.sandboxId||id};
}
function artifactDeliveryName(artifact){
  const name=String(artifact.name||'').trim(),path=String(artifact.path||'').trim();
  if(name&&!/[\\/]/.test(name)&&!/^[a-f0-9]{12,}(?:\.[a-z]+)?$/i.test(name))return name;
  return (path||name).split(/[\\/]/).filter(Boolean).at(-1)||lfT('交付文件','Deliverable');
}
function isRunRetrospectiveArtifact(artifact){
  return artifact.name==='loop-retro'||/^\.agentflow\/loop-retro-[^/]+\.md$/.test(String(artifact.path||'').replaceAll('\\','/'));
}
function nodeArtifactGroups(artifacts,node){
  const current=new Map();
  const history=[],retrospectives=[];
  for(const artifact of artifacts){
    if(isRunRetrospectiveArtifact(artifact)){
      retrospectives.push(artifact);
      continue;
    }
    if(artifact.stale||Number(artifact.attempt)!==Number(node.attempt)||!Number(node.attempt)){
      history.push(artifact);
      continue;
    }
    const key=JSON.stringify([artifact.repositoryDir||'',artifact.path||artifact.name]);
    const earlier=current.get(key);
    if(earlier&&Date.parse(earlier.createdAt)>Date.parse(artifact.createdAt)){
      history.push(artifact);
    }else{
      if(earlier)history.push(earlier);
      current.set(key,artifact);
    }
  }
  const newestFirst=(a,b)=>(Date.parse(b.createdAt)||0)-(Date.parse(a.createdAt)||0)||Number(b.attempt||0)-Number(a.attempt||0);
  return {current:[...current.values()],history:history.sort(newestFirst),retrospectives:retrospectives.sort(newestFirst)};
}
function nodeArtifactCardHTML(artifact,final=false){
  const name=artifactDeliveryName(artifact);
  const isHtml=typeof isHTMLArtifact==='function'&&isHTMLArtifact(artifact);
  const extension=isHtml?'HTML':(String(artifact.path||artifact.name||'').match(/\.([a-z0-9]{1,6})$/i)?.[1]||'').toUpperCase();
  return `<button type="button" class="node-artifact-card" data-artifact="${escapeHTML(artifact.id)}" title="${escapeHTML(artifact.path||name)}">
    <span class="artifact-file-icon${isHtml?' is-html':''}" aria-hidden="true">${escapeHTML(extension||'FILE')}</span>
    <span class="node-artifact-info"><b data-i18n-data>${escapeHTML(name)}</b>
      <small data-i18n-data>${final?lfT('最终版','Final')+' · ':''}${artifact.attempt?lfT('第 '+artifact.attempt+' 次执行','Attempt '+artifact.attempt)+' · ':''}${escapeHTML(artifactSizeText(artifact.size))}</small>
    </span>
    <span class="node-artifact-open" data-i18n-data>${isHtml?lfT('交互预览','Interactive preview'):lfT('预览','Preview')} ›</span>
  </button>`;
}
function nodeArtifactsHTML(artifacts,node){
  if(!artifacts.length)return `<div class="empty-inline"><p>${lfT('此节点还没有登记交付物','This step has no deliverables yet')}</p></div>`;
  const {current,history,retrospectives}=nodeArtifactGroups(artifacts,node);
  const disclosure=(group,label,items)=>items.length?`<details class="node-artifact-history" data-artifact-group="${group}"><summary data-i18n-data>${label} · ${items.length}</summary><div class="node-artifact-list">${items.map(artifact=>nodeArtifactCardHTML(artifact)).join('')}</div></details>`:'';
  const deliverables=current.length?`<div class="node-artifact-list" data-artifact-group="current">${current.map(artifact=>nodeArtifactCardHTML(artifact,node.status==='succeeded')).join('')}</div>`:'';
  return deliverables+disclosure('history',lfT('历史快照','Historical snapshots'),history)+disclosure('retrospectives',lfT('执行复盘','Execution retrospectives'),retrospectives);
}
function renderNodeArtifactList(list,run,nodeId){
  const node=run.nodes?.[nodeId]||{};
  const artifacts=(run.artifacts||[]).filter(artifact=>artifact.nodeId===nodeId);
  const signature=JSON.stringify([node.status,node.attempt,artifacts.map(artifact=>[artifact.id,artifact.stale])]);
  if(list.dataset.signature===signature)return;
  const openGroups=new Set([...list.querySelectorAll('details[data-artifact-group][open]')].map(group=>group.dataset.artifactGroup));
  list.innerHTML=nodeArtifactsHTML(artifacts,node);
  list.querySelectorAll('details[data-artifact-group]').forEach(group=>group.open=openGroups.has(group.dataset.artifactGroup));
  list.dataset.signature=signature;
  const count=list.parentElement.querySelector('[data-node-artifact-count]');
  if(count)count.textContent=lfT(`${artifacts.length} 个版本`,`${artifacts.length} versions`);
  list.querySelectorAll('[data-artifact]').forEach(button=>{
    button.onclick=()=>previewArtifact(state.activeRun||run,button.dataset.artifact,button);
  });
}
function runNodeFailureHTML(node){
  const recovery=runRecoveryGuidance(node);
  if(recovery)return `<div class="run-node-failure" role="alert"><b data-i18n-data>${lfT('节点失败原因','Step failure reason')}</b><p data-i18n-data>${recovery.reason}</p><p data-i18n-data>${recovery.next}</p>${failureDiagnosticsHTML(node.error)}</div>`;
  if(node.status!=='failed')return '';
  const reason=String(node.error||'').trim();
  return `<div class="run-node-failure" role="alert"><b data-i18n-data>${lfT('节点失败原因','Step failure reason')}</b><p data-i18n-data>${escapeHTML(reason||lfT('未记录失败原因，请查看实时轨迹和执行日志。','No failure reason was recorded. Check the execution trace and logs.'))}</p>${credentialActionHTML(reason)}</div>`;
}

function syncRunReviewSelection(nodeId){
  if(state.runReviewNode===nodeId)return;
  state.runReviewNode=nodeId;
  $('#runReviewFrame')?.contentWindow?.postMessage({
    type:'agentflow-run-review-select',runId:state.selectedRun,nodeId
  },location.origin);
}

function selectRunReviewNode(nodeId){
  syncRunReviewSelection(nodeId);
  if(nodeId){
    syncRunHash(state.selectedRun);
    selectRunNode(nodeId,{scrollToDrill:false});
    $('#runDetail [data-run-tab="review"]')?.click();
  }
}

let runReviewBridgeBound=false;
function ensureRunReviewPane(workspacePane,run){
  const old=workspacePane.parentElement.querySelector('[data-run-pane="review"]');
  if(old?.dataset.runId===run.id)return old;
  old?.remove();
  const pane=document.createElement('div');
  pane.className='run-pane run-review-pane';
  pane.dataset.runPane='review';
  pane.dataset.runId=run.id;
  const frame=document.createElement('iframe');
  frame.id='runReviewFrame';
  frame.setAttribute('aria-label','LOOP 会话审阅');
  const query=new URLSearchParams({surface:'run-review',runId:run.id});
  if(state.runReviewNode)query.set('nodeId',state.runReviewNode);
  frame.src='/chatbot/?'+query;
  pane.append(frame);
  workspacePane.after(pane);
  if(!runReviewBridgeBound){
    runReviewBridgeBound=true;
    window.addEventListener('message',event=>{
      const activeFrame=$('#runReviewFrame');
      if(event.origin!==location.origin||event.source!==activeFrame?.contentWindow||activeViewName()!=='runs')return;
      const message=event.data||{};
      const id=state.selectedRun;
      if(!id||activeFrame.parentElement.dataset.runId!==id)return;
      if(message.type==='agentflow-run-review-node'&&message.runId===id&&typeof message.nodeId==='string'){
        state.runReviewNode=message.nodeId;
        syncRunHash(id);
        selectRunNode(message.nodeId,{scrollToDrill:false});
      }else if(message.type==='agentflow-run-review-updated'&&message.runId===id){
        syncRunControlState(id).then(()=>refreshRuns(true,true)).catch(()=>{});
        $('#chatNextFrame')?.contentWindow?.postMessage({type:'agentflow-run-review-updated'},location.origin);
      }else if(message.type==='agentflow-chat-open-view'&&message.view==='runs'&&/^run-[\w-]+$/.test(message.runId||'')){
        location.hash=runViewHash(message.runId,typeof message.nodeId==='string'?message.nodeId:'');
      }else if(message.type==='agentflow-chat-open-view'&&message.view==='settings'&&message.credential==='executors'){
        gotoCredential(message.credential);
      }
    });
  }
  return pane;
}

function renderRunDetail(r){
  const host=$('#runDetail');if(!r){host.innerHTML='<div class="empty-properties"><div>◷</div><b>选择一次运行</b><p>节点状态、产物和执行轨迹会显示在这里</p></div>';delete host.dataset.runId;delete host.dataset.nodeId;return}
  if(host.dataset.runId&&host.dataset.runId!==r.id){
    resetRunScroll(r.id);
    state.runPreview=null;
  }
  const existingPreviewFrame=host.querySelector('iframe[data-preview-frame]');
  const previewFrameUrl=state.runPreview?.session?.url?(window.location.protocol==='https:'?previewCandidateHttpsURL(state.runPreview.session.url):state.runPreview.session.url):'';
  const keepPreview=!!(existingPreviewFrame&&host.dataset.runId===r.id&&existingPreviewFrame.getAttribute('data-run-id')===r.id&&previewFrameUrl&&(existingPreviewFrame.getAttribute('data-session-url')||existingPreviewFrame.getAttribute('src'))===previewFrameUrl);
  const wf=runDetailWorkflow(r),nodes=wf.nodes||[],graphNodes=runIsGroupMode(r)?runFrozenSopNodes(r,wf):nodes,progress=runProgress(r),ctx=runContext(r),usage=r.usage||{};
  const issueId=ctx.issue?.id||r.executionContext?.issueId||'';
  const pickNodes=runIsGroupMode(r)?(graphNodes.length?graphNodes:nodes):nodes;if(!state.selectedRunNode||!pickNodes.some(n=>n.id===state.selectedRunNode)){state.selectedRunNode=pickNodes.find(n=>['running','waiting_approval','failed','cancelled'].includes(r.nodes?.[n.id]?.status))?.id||pickNodes.find(n=>r.nodes?.[n.id]?.status==='succeeded')?.id||pickNodes[0]?.id}const pg=runObservationTarget(r);const selected=pickNodes.find(n=>n.id===state.selectedRunNode)||nodes.find(n=>n.id===state.selectedRunNode),nr=runNodeForDisplay(r,r.nodes?.[selected?.id]),nodeArtifacts=(r.artifacts||[]).filter(a=>a.nodeId===selected?.id),logPage=state.runLogs?.runId===pg.runId&&state.runLogs.nodeId===pg.nodeId&&state.runLogs.loaded?state.runLogs:null,telAdapter=state.runTelemetryAdapter||'live',telPage=state.runTelemetry?.runId===pg.runId&&state.runTelemetry.nodeId===pg.nodeId&&state.runTelemetry.adapter===telAdapter&&state.runTelemetry.loaded?state.runTelemetry:null,telemetry=compactTelemetry(telPage?.items||[]);
  /** 首次渲染与实时更新使用同一节点活动判断。 */
  const inspectorRunning=nodeInspectorIsRunning(r,selected?.id);
  const issueRef=ctx.issue?escapeHTML(issueKeyFor(ctx.issue,ctx.project)):lfT('独立运行','Standalone run');
  const alignPanelHTML=r.workflowId==='scheduled-baseline-align'?alignConflictPanelHTML(r):'';
  const logBusy=state.runLogs?.runId===pg.runId&&state.runLogs.nodeId===pg.nodeId&&state.runLogs.loading&&!logPage;
  const previewEnabled=runPreviewDeclared(r);
  const reviewEnabled=runReviewEnabled(r);
  const observationScope=reviewEnabled?runObservationScopeHTML(selected,pg):'';
  const waitId=waitingNodeId(r);
  const failId=failedNodeId(r);
  const reviewApproval=reviewEnabled&&!r.pauseRequested?nodes.find(n=>n.id===waitId):null;
  const reviewFailure=reviewEnabled&&!reviewApproval&&r.status==='failed'?nodes.find(n=>n.id===failId):null;
  const reviewTarget=reviewApproval||reviewFailure;
  const statusBadge=`<span class="status ${runDisplayStatusClass(r)}">${runDisplayStatus(r)}</span>`;
  const statusControl=reviewTarget?`<button type="button" class="run-approval-link" data-run-review-approval="${escapeHTML(reviewTarget.id)}" title="${escapeHTML(reviewTarget.name||reviewTarget.id)}">
    ${statusBadge}<span class="run-approval-node" data-i18n-data>${escapeHTML(reviewTarget.name||reviewTarget.id)}</span>
  </button>`:statusBadge;
  const allowedTabs=['overview','trace','logs','workspace','eval'];
  if(reviewEnabled)allowedTabs.unshift('review');
  if(previewEnabled)allowedTabs.splice(4,0,'preview');
  // A direct link to a blocked run should open on the actionable node.
  // Keep an explicit tab selection while the user is inspecting the run.
  const defaultTab=reviewTarget?'overview':allowedTabs[0];
  const runDetailTab=allowedTabs.includes(state.runDetailTab)?state.runDetailTab:defaultTab;
  state.runDetailTab=runDetailTab;
  const runTabs=['overview:概览','trace:实时轨迹','logs:Worker日志','workspace:工作区'];
  if(reviewEnabled)runTabs.unshift('review:会话审阅');
  if(previewEnabled)runTabs.push('preview:前端预览');
  runTabs.push('eval:智能评测');
  const nodeOutputText=nr.output?displayNodeOutput(nr.output):'';
  const nodeKBReads=nodeKnowledgeReadsForAttempt(nr);
  const nodeKBSummary=nodeKBReads.length?summarizeRunKnowledgeReads(nodeKBReads,[nodeOutputText],nodeArtifacts,{live:nr.status==='running'}):null;
  const nodeOutputHTML=nodeKBReads.length?formatPlainTextWithKnowledgeCitations(nodeOutputText,nodeKBSummary,true):escapeHTML(nodeOutputText);
  const nodeKBHTML=nodeKnowledgeCardHTML(nr,nodeArtifacts,nodeKBSummary);
  const nodeKBSig=nodeKnowledgeSignature(nr);
  const runTitle = ctx.issue?.title || wf.name || '';
  const runDescription = ctx.issue?.description || r.input;
  const descriptionExpanded = host.dataset.runId === r.id &&
    host.querySelector('.run-header-description')?.open;
  const description=runHeaderDescription(runDescription,ctx.issue?.title,descriptionExpanded);
  const runMetaHTML=`<div class="run-header-meta"><span class="run-meta-chip run-id-chip" title="${escapeHTML(r.id)}">Run <code>${escapeHTML(r.id.slice(-12))}</code><button type="button" class="run-id-copy" data-copy-run title="复制完整 Run ID" aria-label="复制 Run ID"><svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true"><rect x="5.5" y="5.5" width="8" height="8" rx="1.5"/><path d="M10.5 5.5V3.5A1.5 1.5 0 0 0 9 2H3.5A1.5 1.5 0 0 0 2 3.5V9A1.5 1.5 0 0 0 3.5 10.5H5.5"/></svg></button></span>${runModeChipHTML(r,wf)}${runExecutionChipHTML(r)}${clarificationEvidenceHTML(r,'run')}<span class="run-meta-chip"><svg viewBox="0 0 24 24" width="11" height="11" fill="none" stroke="currentColor" stroke-width="2" style="vertical-align:-1px;margin-right:4px;"><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg>启动于 ${new Date(r.createdAt).toLocaleString()}</span><span class="run-meta-chip" title="${escapeHTML(runTimingTitle(r))}"><svg viewBox="0 0 24 24" width="11" height="11" fill="none" stroke="currentColor" stroke-width="2" style="vertical-align:-1px;margin-right:4px;"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/></svg>执行 ${runElapsed(r)}${runWallNote(r)}</span></div>`;
  const infoOpen=host.dataset.runId===r.id&&host.querySelector('.run-info')?.open;
  const runInfo=reviewEnabled?`<details class="run-info"${infoOpen?' open':''}>
    <summary>${lfT('运行信息','Run info')}</summary>
    <div class="run-info-panel">${description}${runMetaHTML}</div>
  </details>`:'';
  const approval=host.dataset.runId===r.id?host.querySelector('[data-run-approval]'):null;
  const note=approval?.querySelector('[data-human-context]');
  const noteSelection=note&&document.activeElement===note?[note.selectionStart,note.selectionEnd,note.selectionDirection]:null;
  let workspacePane=host.querySelector('.run-detail-main > [data-run-pane="workspace"]');
  if(!workspacePane){
    host.innerHTML='<div class="run-detail-main"><div class="run-pane" data-run-pane="workspace" hidden></div></div>';
    workspacePane=host.querySelector('[data-run-pane="workspace"]');
  }
  host.querySelector('[data-run-pane="preview"]')?.__lfCloseSitePopover?.();
  const reviewPane=reviewEnabled?ensureRunReviewPane(workspacePane,r):null;
  if(reviewPane)reviewPane.hidden=runDetailTab!=='review';
  // Keep both browsing contexts connected during live updates.
  for(const child of [...workspacePane.parentElement.children]){
    if(child!==workspacePane&&child!==reviewPane)child.remove();
  }
  workspacePane.hidden=runDetailTab!=='workspace';
  workspacePane.insertAdjacentHTML('beforebegin',`<header class="run-detail-header"${ctx.issue?' data-linked-issue':''}><div class="run-detail-topbar"><button class="button ghost small run-back-inline" data-run-back aria-label="返回运行列表"><span aria-hidden="true">←</span><span class="run-back-label">返回运行列表</span></button><div class="run-breadcrumb"><span>${issueRef}</span><i>›</i><span>${escapeHTML(wf.name)}</span></div>${r.executionContext?.parentRunId?`<button class="button ghost small" data-open-parent-run="${escapeHTML(r.executionContext.parentRunId)}">↑ 返回父 LOOP 运行</button>`:''}<div class="run-header-actions">${issueId?`<button class="button primary small" data-open-issue="${escapeHTML(issueId)}">打开需求</button>`:''}${!r.pauseRequested?refreshRunSOPButtonHTML(r):''}<button class="button ghost small" data-open-flow>查看流程定义</button>${runInfo}${['queued','running','waiting'].includes(r.status)&&runFailurePhase(r)!=='settling'?'<button class="button danger-outline small" data-cancel-run>取消运行</button>':''}${runRecordDeletable(r)?'<details class="run-detail-more"><summary class="button ghost small">更多操作</summary><button type="button" class="button danger-outline small" data-delete-run>删除记录</button></details>':''}</div></div><div class="run-header-main"><div><h2 data-i18n-data>${escapeHTML(runTitle)}</h2>${reviewEnabled?'':description}</div><div class="run-status-wrap">${workspaceRestoreButtonHTML()}${statusControl}${r.status==='failed'&&!runRecoveryKind(r.nodes?.[failedNodeId(r)])&&!gongfengIssueClosed(ctx.issue)?'<button class="button primary small" data-resume-run>↻ '+(failedNodeId(r)?lfT('重试失败步骤','Retry failed step'):lfT('重新启动运行','Restart run'))+'</button>':''}</div></div>${reviewEnabled?'':runMetaHTML}</header><div class="run-section-label"><b>执行详情</b><div class="run-section-label-actions"><button class="button ghost small" data-export-logs title="下载本次运行全部节点的 Worker 日志">导出全部日志</button><div class="run-tabs" role="tablist">${runTabs.map(t=>{const[k,label]=t.split(':');return `<button class="run-tab ${runDetailTab===k?'active':''}" data-run-tab="${k}" role="tab" aria-selected="${runDetailTab===k}">${label}</button>`}).join('')}</div></div></div><div class="run-pane" data-run-pane="overview" ${runDetailTab==='overview'?'':'hidden'}><section class="run-context-grid">${runProgressCellHTML(r,wf,progress,graphNodes)}<div data-run-usage>${liveUsageHTML(r)}</div><div><span>交付物</span><b>${(r.artifacts||[]).length} 个不可变快照</b><small>按节点和尝试次数保留版本</small></div></section></section>${alignPanelHTML}${runIsGroupMode(r)?`<details class="run-sop-snapshot"><summary><div><b>已冷冻 LOOP 快照</b><span>历史协作 · ${graphNodes.length} 个节点可展开审计</span></div></summary>`:''}<section class="run-graph-section"><div class="section-heading"><div><h3>节点执行拓扑</h3><span>点击节点查看该节点的输出、产物和执行事件</span></div><div class="graph-legend"><span><i class="succeeded"></i>完成</span><span><i class="running"></i>运行中</span><span><i class="waiting_approval"></i>待确认</span><span><i></i>未开始</span></div></div><div class="run-graph">${graphNodes.map(n=>{const gv=graphNodeView(r,n.id),meta=nodeMeta(n),arts=(r.artifacts||[]).filter(a=>a.nodeId===n.id).length;return `<button class="${graphNodeClass(r,n.id,gv)}" data-run-node="${escapeHTML(n.id)}"><span class="node-icon ${meta.kind}">${runNodeIcon(meta.kind)}</span><div><b>${escapeHTML(n.name)}</b><small>${escapeHTML(gv.text)}</small></div>${gv.cls==='succeeded'&&runStepStatusText(r.nodes?.[n.id])===lfT('执行完成','Execution finished')?`<span class="run-step-done" aria-hidden="true">${huiIcon('check')}</span>`:''}${arts?`<em>${arts} 产物</em>`:''}</button>`}).join('')}</div></section><div class="node-drilldown"><section class="node-inspector" data-kb-sig="${escapeHTML(nodeKBSig)}"><div class="section-heading"><div class="node-inspector-title"><h3>${escapeHTML(selected?.name||'节点详情')}</h3><span class="node-activity-inline${inspectorRunning?' is-running':''}" ${nr.activity?'':'hidden'}>当前活动：<b>${escapeHTML(nr.activity||'')}</b></span><span class="node-inspector-model">${escapeHTML(nr.provider||'未分配')}${nr.model?` · ${escapeHTML(nr.model)}`:''}</span></div><span class="status node-inspector-status ${nr.status||'pending'}${inspectorRunning?' is-running':''}">${runStepStatusText(nr)}</span></div><div class="node-facts"><div><span>执行次数</span><b>${nr.attempt||0}</b></div><div><span>返工</span><b>${nr.reworkCount||0}</b></div><div><span>Token</span><b>${formatTokens(nr.usage?.totalTokens)}</b></div><div><span>工具调用</span><b>${nr.toolCalls||0}</b></div></div>${childSOPPanelHTML(r,selected?.id)}${gateResultCardHTML(nr,selected?.type,wf,selected)}${runNodeFailureHTML(nr)}${nodeKBHTML}${canRerunFromHere(r,selected?.id)?`<div class="node-rerun-row"><button type="button" class="button ghost small" data-rerun-from-here="${escapeHTML(selected.id)}">从这里重跑</button><small>保留上游结果，从本节点及下游重跑</small></div>`:''}${nr.output?`<div class="node-output"><div><b>节点输出</b><button data-copy-output>复制</button></div><pre data-output-raw="${escapeHTML(nodeOutputText)}">${nodeOutputHTML}</pre></div>`:'<div class="node-output empty"><b>节点输出</b><p>节点完成后，结构化输出会显示在这里。</p></div>'}<div class="runtime-details"><span>Sandbox <code>${escapeHTML(nr.sandboxId||'—')}</code></span><span>Session <code>${escapeHTML(nr.sessionId||'—')}</code></span></div></section><section class="node-artifacts"><div class="section-heading"><div><h3>节点交付物</h3><span data-node-artifact-count>${nodeArtifacts.length} 个版本</span></div></div><div data-run-artifact-list>${nodeArtifactsHTML(nodeArtifacts,nr)}</div>${runHtmlPrototypePreviewHTML(r,nodeArtifacts,state.runNodeProtoIndex||0,{selectAttr:'data-select-node-proto',className:'run-node-proto-section'})}</section></div>${runIsGroupMode(r)?'</details>':''}</div><div class="run-pane" data-run-pane="trace" ${runDetailTab==='trace'?'':'hidden'}><section class="trace-section"><div class="section-heading"><div><h3>${telemetrySectionTitle(telAdapter)}</h3><span>${telPage?`${telemetry.length} 条已加载`:'加载最近 100 条'}</span></div><div class="trace-heading-actions">${observationScope}${telemetrySourceTabs(telAdapter,'data-tel-adapter')}${runDetailLevelButton(state.runTelemetryDetails,'data-tel-detail')}${telPage?.hasMore?`<button class="button ghost small" data-tel-more>加载更早的 100 条</button>`:''}</div></div><p class="trace-source-note" data-i18n-data>${lfT('这里显示执行环境与 CLI 已上报的事件。工具、消息与 Hook 的上报范围因 CLI 而异。','This trace shows events reported by the execution environment and CLI. Tool, message, and Hook coverage varies by CLI.')}</p><div class="telemetry-feed">${telPage?telemetryFeedHTML(telemetry,telAdapter):'<div class="empty-inline"><p>正在加载轨迹…</p></div>'}</div></section></div><div class="run-pane" data-run-pane="logs" ${runDetailTab==='logs'?'':'hidden'}><section class="worker-log-section"><div class="section-heading"><div><h3>执行日志</h3><span>${logPage?`${visibleWorkerLogs(logPage.items).length} 条调用`:(logBusy?'正在接收…':'实时加载最近调用')}</span></div><div class="worker-log-heading-actions">${observationScope}${runDetailLevelButton(state.runLogDetails,'data-log-detail')}${logPage?.hasMore?`<button class="button ghost small" data-logs-more>加载更早的 100 条</button>`:''}</div></div><div class="worker-log-feed">${logPage?runWorkerLogsHTML(logPage.items,runReviewEnabled(r)?runObservationEmptyHint(r,pg):null):'<div class="empty-inline"><p>正在加载执行日志…</p></div>'}</div></section></div>`);
  workspacePane.insertAdjacentHTML('afterend',`${previewEnabled?`<div class="run-pane" data-run-pane="preview" ${runDetailTab==='preview'?'':'hidden'}>${previewPaneHTML(r)}</div>`:''}<div class="run-pane" data-run-pane="eval" ${runDetailTab==='eval'?'':'hidden'}>${runEvalPaneHTML(r)}</div>`);
  if(keepPreview){const fresh=host.querySelector('iframe[data-preview-frame]');if(fresh)fresh.replaceWith(existingPreviewFrame);}
  const headerActions=host.querySelector('.run-header-actions');if(r.status==='running'&&runFailurePhase(r)!=='settling'&&headerActions)headerActions.querySelector('[data-cancel-run]')?.insertAdjacentHTML('beforebegin','<button class="button ghost small" data-pause-run>暂停运行</button>');
  if(wf.squad)host.querySelectorAll('[data-open-flow],[data-refresh-run-sop]').forEach(el=>el.remove());
  const nonSOP=r.kind==='workspace'||runIsGroupMode(r);
  if(nonSOP){
    host.querySelectorAll('[data-open-flow],[data-pause-run],[data-resume-run],[data-refresh-run-sop],[data-rerun-from-here],[data-pass-node],[data-approve],[data-reject],[data-retry-node],[data-decline-retry]').forEach(el=>el.remove());
    if(runIsGroupMode(r))host.querySelector('[data-cancel-run]')?.remove();
  }
  const attentionId=r.status==='failed'?(r.nodes?.[selected?.id]?.status==='failed'?selected.id:failId):waitId;
  const focusNode=nodes.find(n=>n.id===attentionId)||selected;
  const focusNr=focusNode?(r.nodes?.[focusNode.id]||{}):nr;
  if(r.status==='queued'){
    host.querySelector('[data-cancel-run]')?.replaceChildren(document.createTextNode('取消排队'));
    host.querySelector('.run-detail-header')?.insertAdjacentHTML('afterend',queuedRunCalloutHTML(r));
  }else if(r.status==='failed'&&r.executionContext?.executionPool==='project-auto'&&!r.executionContext.executionMode){
    const reason=(r.events||[]).findLast(event=>event.type==='run.failed')?.message;
    if(reason)host.querySelector('.run-detail-header')?.insertAdjacentHTML('afterend',`<div class="approval-callout"><b>自动分配失败</b><p>${escapeHTML(reason)}</p></div>`);
  }else if(!nonSOP&&r.pauseRequested&&pausedPanelApplies(r)){
    const header=host.querySelector('.run-detail-header');header?.insertAdjacentHTML('afterend',canDecideRun(r)?pausedRunPanelHTML(r,{advanced:!issueExecutionBlocked(ctx.issue)}):runReadOnlyHTML(r));
    host.querySelector('.node-inspector .approval-callout')?.remove();
    const status=host.querySelector('.run-header-main .status');if(status){status.textContent='已暂停';status.className='status paused'}
  }else if(!nonSOP&&r.pauseRequested){
    // Paused while an ordinary human gate waits: keep the gate's decision
    // callout actionable (approving or rejecting also clears the pause); only
    // badge the status. Resume refuses to approve the gate, so the paused
    // panel's 直接继续 button must not replace the gate decision here.
    const status=host.querySelector('.run-header-main .status');if(status){status.textContent='已暂停';status.className='status paused'}
    if(focusNode&&focusNr&&focusNr.status==='waiting_approval'){
      const header=host.querySelector('.run-detail-header');
      header?.insertAdjacentHTML('afterend',approvalCalloutHTML(focusNode,focusNr,nodes,r));
      host.querySelector('.node-inspector .approval-callout')?.remove();
    }
  }else if(!nonSOP&&focusNode&&focusNr&&((runAcceptsApproval(r,focusNr)&&focusNr.status==='waiting_approval')||(r.status==='failed'&&focusNr.status==='failed'&&focusNode.type!=='sop'))){
    const header=host.querySelector('.run-detail-header');
    const callout=focusNr.status==='waiting_approval'?approvalCalloutHTML(focusNode,focusNr,nodes,r):failedNodeRecoveryCalloutHTML(r.id,focusNode,focusNr,{run:r,advanced:true});
    if(reviewEnabled){
      host.querySelector('[data-run-pane="overview"]')?.insertAdjacentHTML('afterbegin',callout);
    }else header?.insertAdjacentHTML('afterend',callout);
    host.querySelector('.node-inspector .approval-callout')?.remove();
    if(focusNode.id===selected?.id&&runRecoveryKind(focusNr))host.querySelector('.node-inspector .run-node-failure')?.remove();
  }
  const childCallout=r.status==='queued'?'':childSOPCalloutHTML(r);if(childCallout)host.querySelector('.run-detail-header')?.insertAdjacentHTML('afterend',childCallout);
  if(!nonSOP){
    const release=(r.events||[]).findLast(event=>event.type==='run.admission_released');
    if(release?.message)host.querySelector('.run-detail-header')?.insertAdjacentHTML('afterend',`<div class="approval-callout" role="status"><p>${escapeHTML(release.message)}</p></div>`);
  }
  if(pg.child){const note=`<p class="child-sop-trace-note">这是 LOOP 节点，下面显示的是子 LOOP 运行 <code>${escapeHTML(pg.runId.slice(-12))}</code> 全部节点的内容。</p>`;host.querySelectorAll('.trace-section>.section-heading,.worker-log-section>.section-heading').forEach(h=>h.insertAdjacentHTML('afterend',note))}
  if(wf.squad){
    host.dataset.squadHistory=squadHistorySignature(r);
    host.querySelector('.run-detail-header')?.insertAdjacentHTML('afterend',squadHistoryHTML(r));
  }
  const runMeta=host.querySelector('.run-header-meta');
  const sandbox=runSandboxDetails(r);
  if(runMeta)runMeta.insertAdjacentHTML('beforeend',`${taskTriggerBadge(ctx.task)}<span class="run-meta-chip" data-run-sandbox title="${escapeHTML(sandbox.title)}">Sandbox <code>${escapeHTML(sandbox.id)}</code></span>`);
  const nodeSandbox=host.querySelector('.runtime-details span:first-child');if(nodeSandbox)nodeSandbox.remove();
  const graph=host.querySelector('.run-graph');
  if(graph)renderRunTopology(graph,r,wf,graphNodes);
  host.querySelector('[data-run-back]')?.addEventListener('click',()=>showRunList());
  bindRunDetailTabs(r,host);
  bindReviewArtifactActions(host,r);
  const artifactList=host.querySelector('[data-run-artifact-list]');
  if(artifactList)renderNodeArtifactList(artifactList,r,selected?.id);
  for(const [attr,key] of [['data-tel-detail','runTelemetryDetails'],['data-log-detail','runLogDetails']]){
    const button=host.querySelector(`[${attr}]`);
    if(!button)continue;
    button.onclick=()=>{
      state[key]=!state[key];
      button.setAttribute('aria-pressed',String(state[key]));
      button.textContent=state[key]?lfT('切换到简洁视图','Show summary'):lfT('显示技术细节','Show technical details');
      patchRunLive(state.activeRun||r);
    };
  }
  host.querySelectorAll('[data-run-node]').forEach(button=>button.onclick=()=>{
    const nodeId=button.dataset.runNode;
    if(reviewEnabled){
      syncRunReviewSelection(nodeId);
      syncRunHash(r.id);
    }
    selectRunNode(nodeId);
  });
  const approvalLink=host.querySelector('[data-run-review-approval]');
  if(approvalLink)approvalLink.onclick=()=>{
    const target=approvalLink.dataset.runReviewApproval;
    syncRunReviewSelection(target);
    syncRunHash(r.id);
    selectRunNode(target,{scrollToDrill:false});
    host.querySelector('[data-run-tab="overview"]')?.click();
    const decision=host.querySelector('[data-run-pane="overview"] .approval-callout');
    decision?.scrollIntoView?.({block:'nearest'});
    decision?.querySelector('[data-human-context],button:not([disabled])')?.focus({preventScroll:true});
  };
  if(!window.__runInfoDismissBound&&typeof document!=='undefined'&&document.addEventListener){
    window.__runInfoDismissBound=true;
    document.addEventListener('pointerdown',event=>{
      const openInfo=document.querySelector('#runDetail .run-info[open]');
      if(openInfo&&!openInfo.contains(event.target))openInfo.removeAttribute('open');
    });
    document.addEventListener('keydown',event=>{
      if(event.key==='Escape'){
        const openInfo=document.querySelector('#runDetail .run-info[open]');
        if(openInfo){openInfo.removeAttribute('open');openInfo.querySelector('summary')?.focus({preventScroll:true})}
      }
    });
  }
  host.querySelectorAll('[data-run-observation-scope]').forEach(select=>select.onchange=()=>{
    state.runObservationScope=select.value;
    renderRunDetail(state.activeRun||r);
    host.querySelector('[data-run-pane]:not([hidden]) [data-run-observation-scope]')?.focus({preventScroll:true});
  });
  host.querySelectorAll('[data-tel-adapter]').forEach(b=>b.onclick=()=>{if((state.runTelemetryAdapter||'live')===b.dataset.telAdapter)return;state.runTelemetryAdapter=b.dataset.telAdapter;state.runTelemetry=null;renderRunDetail(state.activeRun||r)});host.querySelector('[data-logs-load]')?.addEventListener('click',()=>loadRunLogs(pg.runId,pg.nodeId,false));host.querySelector('[data-logs-more]')?.addEventListener('click',()=>loadRunLogs(pg.runId,pg.nodeId,true));host.querySelector('[data-tel-load]')?.addEventListener('click',()=>loadRunTelemetry(pg.runId,pg.nodeId,false));host.querySelector('[data-tel-more]')?.addEventListener('click',()=>loadRunTelemetry(pg.runId,pg.nodeId,true));host.querySelector('[data-open-issue]')?.addEventListener('click',ev=>{ev.preventDefault();ev.stopPropagation();openIssueDetail(ev.currentTarget.dataset.openIssue||issueId,'sop')});host.querySelectorAll('[data-rerun-from-here]').forEach(b=>b.onclick=()=>openRerunFromNode(state.activeRun||r,b.dataset.rerunFromHere));host.querySelector('[data-copy-run]')?.addEventListener('click',()=>copyText(r.id,'Run ID 已复制'));host.querySelector('[data-export-logs]')?.addEventListener('click',()=>downloadRunLogs(r.id));host.querySelector('[data-copy-output]')?.addEventListener('click',()=>copyText(nodeKBSummary?formatRunTextForCopy(displayNodeOutput(nr.output),nodeKBSummary,true):displayNodeOutput(nr.output),'节点输出已复制'));host.querySelector('[data-open-flow]')?.addEventListener('click',()=>{state.workflow=clone(state.data.workflows.find(w=>w.id===r.workflowId)||wf);state.selectedNode=selected?.id||null;switchView('flow');renderAll()});host.querySelector('[data-cancel-run]')?.addEventListener('click',async ()=>{if(await afConfirm({title:'取消运行确认',message:r.status==='queued'?'确定取消排队？此运行将不会启动，之后可删除记录。':'确定取消这次运行？正在执行的节点会被终止。',confirmText:r.status==='queued'?'取消排队':'确认取消',isDanger:true}))runAction(r.id,'cancel',{})});host.querySelector('[data-delete-run]')?.addEventListener('click',()=>deleteRun(r.id));host.querySelectorAll('[data-resume-run]').forEach(b=>b.addEventListener('click',ev=>resumeRun(b.dataset.resumeRun||r.id,ev.currentTarget)));host.querySelectorAll('[data-pass-node]').forEach(b=>b.onclick=()=>passFailedNode(b.dataset.passNode,b.dataset.node,b));host.querySelectorAll('[data-run-recovery-new]').forEach(b=>b.onclick=()=>restartWithCurrentConfig(b.dataset.runRecoveryNew));
  host.querySelectorAll('[data-approve], [data-reject]').forEach(button=>{
    const nodeId=button.dataset.node;
    const expected=pausedGateExpectation(r,r.nodes?.[nodeId]);
    const action=button.hasAttribute('data-reject')?'reject':'approve';
    button.onclick=async ()=>{
      const decision={nodeId,expected,context:readHumanContext(button)};
      if(action==='reject'){
        const reason=await afPrompt({title:'打回返工',message:'请输入打回原因：',defaultValue:'验证未通过，请修复后重新提交'});
        if(reason==null)return;
        decision.targetId=button.dataset.target;
        decision.reason=reason;
      }
      return runAction(r.id,action,withHumanContext(decision));
    };
  });
  host.querySelectorAll('[data-retry-node]').forEach(b=>b.onclick=()=>retryWaitingNode(r.id,b.dataset.node,b));host.querySelectorAll('[data-decline-retry]').forEach(b=>b.onclick=()=>declineRetry(r.id,b.dataset.node));host.querySelectorAll('[data-realign-run]').forEach(b=>b.onclick=()=>realignBaseline(b.dataset.realignRun));
  host.querySelector('[data-pause-run]')?.addEventListener('click',()=>pauseRun(r.id));bindPausedResumeActions(host);host.querySelectorAll('[data-refresh-run-sop]').forEach(b=>b.onclick=()=>refreshRunSOP(b.dataset.refreshRunSop));
  host.querySelectorAll('[data-select-node-proto]').forEach(b=>b.onclick=()=>{state.runNodeProtoIndex=Number(b.dataset.selectNodeProto)||0;renderRunDetail(state.activeRun||r)});
  if(typeof evoDecorateRunDetail==='function')evoDecorateRunDetail(host,r);
  host.dataset.runId=r.id;host.dataset.nodeId=state.selectedRunNode||'';host.dataset.controlSignature=runControlSignature(r);
  host.dataset.childLinks=runChildLinks(r);
  host.dataset.issueTitle=ctx.issue?.title||'';
  renderWorkspacePane(r);
  if(runDetailTab==='workspace'||runWorkspaceWasCleaned(r))loadRunWorkspace(r.id);
  if(previewEnabled){
    bindPreviewPane(r,host.querySelector('[data-run-pane="preview"]'));
    if(runDetailTab==='preview')loadRunPreview(r.id);
  }
  bindRunScrollLocks(host,r.id,state.selectedRunNode||'');
  if(state._scrollToDrill){state._scrollToDrill=false;requestAnimationFrame(()=>{const main=host.querySelector('.run-detail-main'),drill=host.querySelector('.node-drilldown');if(main&&drill){const top=drill.getBoundingClientRect().top-main.getBoundingClientRect().top+main.scrollTop-12;main.scrollTo({top:Math.max(0,top),behavior:'smooth'});state.uiScroll&&(state.uiScroll.mainTop=Math.max(0,top))}})}
  ensureRunPages(pg.runId,pg.nodeId);
  bindChildSOPActions(host,r,pg);
  bindRunEvalPane(r,host);
  bindKnowledgeCiteInteractions(host);
  if(note){
    const current=host.querySelector('[data-run-approval]');
    const field=current?.dataset.runApproval===approval.dataset.runApproval?current.querySelector('[data-human-context]'):null;
    if(field){
      field.value=note.value;
      if(noteSelection){
        field.focus({preventScroll:true});
        field.setSelectionRange(...noteSelection);
      }
    }
  }
  if(runDetailTab==='eval')loadRunEval(r.id);
}
function fallbackCopyText(value){
  const input=document.createElement('textarea');
  input.value=value;
  input.readOnly=true;
  input.style.cssText='position:fixed;top:-9999px;left:-9999px';
  const modal=$('#artifactModal[open]');
  const previousFocus=document.activeElement;
  const container=modal||document.body;
  container.appendChild(input);
  try{
    input.select();
    return document.execCommand('copy');
  }catch{
    return false;
  }finally{
    input.remove();
    if(modal?.contains(previousFocus))previousFocus.focus({preventScroll:true});
  }
}
async function copyText(value,message){if(navigator.clipboard&&window.isSecureContext){try{await navigator.clipboard.writeText(value);toast(message);return}catch(e){}}toast(fallbackCopyText(value)?message:'复制失败，请手动复制')}
async function downloadRunLogs(runId){
  try{
    const res=await fetch(`/api/runs/${encodeURIComponent(runId)}/logs.txt`);
    if(!res.ok)throw new Error(`HTTP ${res.status}`);
    const blob=await res.blob();
    const url=URL.createObjectURL(blob);
    const a=document.createElement('a');
    a.href=url;
    a.download=`${runId}-worker-logs.txt`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
    toast('已导出全部 Worker 日志，可发给 AI 复盘');
  }catch(e){toast(e.message,'err')}
}
function defaultRunEval(){
  return {version:1,threshold:70,dimensions:[
    {id:'control',name:'控制流健康',question:'节点是否多次循环、返工或打回？',weight:25},
    {id:'latency',name:'耗时与等待',question:'单节点是否占了大部分执行时间？',weight:20},
    {id:'tools',name:'工具浪费',question:'是否有同工具连续失败或空转调用？',weight:20},
    {id:'tokens',name:'Token 效率',question:'Token 是否集中在单一节点？',weight:15},
    {id:'recovery',name:'错误恢复',question:'相同错误是否反复出现？',weight:10},
    {id:'delivery',name:'交付完整',question:'终态、产物和验证信号是否齐全？',weight:10}
  ]};
}

const RUN_EVAL_STAGES=[
  {id:'queued',label:'等待执行',labelEn:'Queued',description:'评测已提交，正在等待可用的执行名额。',descriptionEn:'Evaluation submitted; waiting for an available execution slot.'},
  {id:'collecting',label:'整理运行轨迹',labelEn:'Collecting trace',description:'正在汇总本次运行的节点、工具调用和交付记录。',descriptionEn:'Collecting steps, tool calls, and delivery artifacts from this run.'},
  {id:'evaluating',label:'分析并评分',labelEn:'Analyzing & scoring',description:'正在检查流程、耗时、资源用量与交付质量。',descriptionEn:'Inspecting workflow structure, duration, usage, and delivery quality.'},
  {id:'validating',label:'校验并保存',labelEn:'Validating & saving',description:'正在校验评分和建议，随后保存评测报告。',descriptionEn:'Validating scores and recommendations before saving the report.'}
];
const RUN_EVAL_ACTION_LABELS={
  'workflow.update_node':'调整节点策略',
  'agent.upsert_gate':'新增或更新角色门禁',
  'agent.remove_gate':'移除角色门禁',
  'agent.append_instructions':'追加角色任务说明',
  'agent.append_task_prompt':'追加角色任务说明'
};
const RUN_EVAL_FAILURE_LABELS={fail:'标记失败',reject:'驳回',loop:'返工重跑',human:'转人工确认'};
const runEvalSubmitting=new Set();
const runEvalApplying=new Map();
let runEvalModelChoice;
let runEvalStream;

function runEvalAction(item){
  const target=(item.target||'').trim().toLowerCase();
  const action=(item.action||'').trim().toLowerCase();
  return target&&action&&!action.includes('.')?target+'.'+action:action;
}

function runEvalBadge(tone,label,icon){
  return `<span class="hui-badge" data-size="sm" data-tone="${tone}">${icon?runIconSlot(icon,12,'hui-badge-glyph'):''}<span class="hui-badge-label">${label}</span></span>`;
}

function runEvalModelLabel(model){
  if(!model)return '';
  const catalog=window.AgentFlowAssistantModels?.catalog();
  const item=catalog?.models.find(item=>item.id===model||`${item.engine}:${item.id}`===model);
  return item?.name||model;
}

function runEvalPaneHTML(run){
  const rec=state.runEval?.runId===run.id?state.runEval:null;
  const policy=rec?.policy||defaultRunEval();
  const dims=policy.dimensions?.length?policy.dimensions:defaultRunEval().dimensions;
  const terminal=['succeeded','failed','cancelled'].includes(run.status);
  const submitting=runEvalSubmitting.has(run.id);
  const running=submitting||rec?.status==='running';
  const label=rec?.status==='succeeded'?'重新评测':rec?.status==='failed'?'重试评测':'启动智能评测';
  const toolbar=`<header class="run-eval-toolbar">
    <h3>LOOP 运行评测</h3>
    <div class="run-eval-controls">
      ${running?'':`<div class="feature-model-picker run-eval-picker" id="runEvalModelPicker">${window.AgentFlowAssistantModels?.featurePickerHTML()||''}</div>`}
      <button type="button" class="button primary" data-start-run-eval ${!terminal||running||runEvalApplying.has(run.id)?'disabled':''}>${running?'评测中…':label}</button>
    </div>
  </header>`;
  let content;
  if(!terminal){
    content=`<div class="run-eval-panel run-eval-notice">${runIconSlot('clock',17)}<div><h4>运行结束后可评测</h4><p>评测会使用本次运行的完整轨迹和交付记录。</p></div></div>`;
  }else if(running){
    const model=submitting?runEvalModelChoice?.model:rec?.model;
    const stream=runEvalStream?.runId===run.id?runEvalStream:null;
    content=`<section class="run-eval-panel" aria-labelledby="runEvalProgressTitle">
      <div class="run-eval-panel-head"><h4 id="runEvalProgressTitle">评测进度</h4>
        ${model?`<span class="run-eval-meta"><span>评测模型</span> <b data-i18n-data>${escapeHTML(runEvalModelLabel(model))}</b></span>`:''}
      </div>
      <div data-run-eval-progress>${runEvalProgressHTML(stream,submitting)}</div>
    </section>`;
  }else if(rec?.sopDetection){
    const findings=(rec.result?.findings||[]).map(f=>`<li><b>${escapeHTML(f.message||'')}</b>${f.evidence?`<p>${escapeHTML(f.evidence)}</p>`:''}</li>`).join('');
    const text=rec.status==='failed'?escapeHTML(rec.error||'检测执行失败'):escapeHTML(rec.result?.summary||'');
    content=`<section class="run-eval-panel"><div class="run-eval-panel-head"><h4>LOOP 自动检测</h4></div><p>${text}</p>${findings?`<ul>${findings}</ul>`:''}</section>`;
  }else if(rec?.status==='failed'){
    content=`<section class="run-eval-panel run-eval-failed" role="alert">
      <div class="run-eval-panel-head"><h4>${runIconSlot('alert',16)} 评测失败</h4></div>
      <pre>${escapeHTML(rec.error||'评测未返回结果。')}</pre>
    </section>`;
  }else if(rec?.status==='succeeded'){
    content=runEvalReportHTML(run,rec,dims);
  }else{
    content=`<section class="run-eval-panel">
      <div class="run-eval-panel-head"><h4>评分维度</h4><span class="run-eval-meta"><span>准入线</span> <b>${escapeHTML(policy.threshold||70)}/100</b></span></div>
      <ul class="run-eval-criteria">${dims.map(d=>`<li><div><b>${escapeHTML(d.name)}</b><span>${escapeHTML(d.weight)}%</span></div><p>${escapeHTML(d.question)}</p></li>`).join('')}</ul>
    </section>`;
  }
  return `<section class="run-eval-section" data-eval-record="${escapeHTML(rec?.id||'')}">${toolbar}${content}</section>`;
}

function runEvalStepsHTML(current){
  return RUN_EVAL_STAGES.map((step,index)=>`<li class="${index<current?'is-complete':''}" ${index===current?'aria-current="step"':''}>
    <span class="run-eval-step-mark" aria-hidden="true">${index<current?runIconSlot('check',12):''}</span>
    <span>${escapeHTML(lfT(step.label,step.labelEn))}</span>
  </li>`).join('');
}

function runEvalProgressMessage(stream,submitting){
  if(submitting)return lfT('正在提交评测…','Submitting evaluation…');
  if(stream?.source.readyState===2)return lfT('评测连接已断开。','Evaluation stream disconnected.');
  if(stream?.reconnecting)return lfT('正在重新连接评测…','Reconnecting to evaluation…');
  const step=RUN_EVAL_STAGES[stream?.stage||0];
  return lfT(step.description,step.descriptionEn);
}

function runEvalProgressHTML(stream,submitting){
  return `<ol class="run-eval-steps">${runEvalStepsHTML(stream?.stage||0)}</ol>
  <div class="run-eval-live"><p role="status">${runEvalProgressMessage(stream,submitting)}</p>
    <button type="button" class="button ghost small" data-reconnect-run-eval ${stream?.source.readyState===2?'':'hidden'}>重新连接</button>
  </div>`;
}

function runEvalReportHTML(run,rec,dims){
  const result=rec.result||{};
  const model=runEvalModelLabel(rec.model);
  const elapsed=Date.parse(rec.finishedAt)-Date.parse(rec.createdAt);
  const findings=[...(result.findings||[])];
  const severityOrder={error:0,warn:1,info:2};
  findings.sort((a,b)=>(severityOrder[a.severity]??2)-(severityOrder[b.severity]??2));
  const recs=result.recommendations||[];
  return `<div class="run-eval-report-grid">
    <section class="run-eval-panel run-eval-verdict">
      <div class="run-eval-panel-head"><h4>评测结论</h4>${rec.passed?runEvalBadge('success','已达标','check'):runEvalBadge('warn','未达标','alert')}</div>
      <div class="run-eval-score">
        <strong>${escapeHTML(rec.score??result.score??'—')}</strong><span>/ 100</span>
        <span class="run-eval-score-threshold"><span>准入线</span> <b>${escapeHTML(rec.policy?.threshold||70)}</b></span>
      </div>
      ${result.summary?`<p class="run-eval-summary" data-i18n-skip>${escapeHTML(result.summary)}</p>`:''}
      <div class="run-eval-report-meta">
        ${model?`<span><span>评测模型</span> <b data-i18n-data>${escapeHTML(model)}</b></span>`:''}
        ${elapsed>=0?`<span><span>评测耗时</span> <b>${escapeHTML(duration(elapsed))}</b></span>`:''}
        <span><span>规则版本</span> <b>v${escapeHTML(rec.policy?.version||1)}</b></span>
      </div>
    </section>
    <section class="run-eval-panel">
      <div class="run-eval-panel-head"><h4>维度得分</h4></div>
      <ul class="run-eval-scores">${dims.map(d=>{
        const score=result.dimensions?.[d.id];
        const width=Number.isFinite(score)?Math.max(0,Math.min(100,score)):0;
        return `<li><span>${escapeHTML(d.name)}</span><span class="run-eval-bar" aria-hidden="true"><i style="width:${width}%"></i></span><b>${escapeHTML(score??'—')}</b></li>`;
      }).join('')}</ul>
    </section>
  </div>
  <section class="run-eval-panel run-eval-list-panel">
    <header class="run-eval-panel-head"><h4>诊断发现 <span>${findings.length}</span></h4></header>
    ${findings.length?`<ul class="run-eval-list">${findings.map((finding,index)=>runEvalFindingHTML(run,rec,dims,finding,index)).join('')}</ul>`:'<p class="run-eval-empty">本次评测没有记录诊断发现。</p>'}
  </section>
  <section class="run-eval-panel run-eval-list-panel">
    <header class="run-eval-panel-head"><h4>改进建议 <span>${recs.length}</span></h4></header>
    ${recs.length?`<ul class="run-eval-list">${recs.map((item,index)=>runEvalRecHTML(run,rec,item,index)).join('')}</ul>`:'<p class="run-eval-empty">本次评测没有提出改进建议。</p>'}
  </section>`;
}

function runEvalNodeName(run,rec,nodeId){
  return run.workflowSnapshot?.nodes?.find(node=>node.id===nodeId)?.name||
    rec.facts?.nodes?.find(node=>node.nodeId===nodeId)?.name||nodeId;
}

function runEvalFindingHTML(run,rec,dims,finding,index){
  const severity=finding.severity==='error'?runEvalBadge('error','严重问题'):
    finding.severity==='warn'?runEvalBadge('warn','待改进'):runEvalBadge('neutral','观察项');
  const dimension=dims.find(d=>d.id===finding.dimension)?.name||finding.dimension||'运行诊断';
  const nodeName=runEvalNodeName(run,rec,finding.nodeId);
  return `<li class="run-eval-row">
    <div class="run-eval-row-head"><div><b>${escapeHTML(dimension)}</b>
      ${nodeName?`<span class="run-eval-node" title="${escapeHTML(finding.nodeId)}" data-i18n-data>${escapeHTML(nodeName)}</span>`:''}
    </div>${severity}</div>
    <p data-i18n-skip>${escapeHTML(finding.message||'')}</p>
    ${finding.evidence?`<details class="run-eval-disclosure" data-eval-detail="finding-${index}">
      <summary>${runIconSlot('chevron-right',13)}<span>查看证据</span></summary>
      <pre>${escapeHTML(finding.evidence)}</pre>
    </details>`:''}
  </li>`;
}

function runEvalChange(item,action){
  const set=item.set||{};
  const gate=item.gate;
  const gateId=(gate?.id||'').trim()||(typeof set.gateId==='string'?set.gateId.trim():'');
  if(action==='agent.append_task_prompt'||action==='agent.append_instructions'){
    const text=[item.text,set.text,set.instructionsDelta].find(value=>typeof value==='string'&&value.trim());
    return {text:text?.trim()};
  }
  const label=(options,value)=>Object.hasOwn(options,value)?options[value]:value;
  let fields=[];
  if(action==='workflow.update_node'){
    fields=[
      ['最大尝试次数',set.maxAttempts],['最大返工次数',set.maxReworks],
      ['失败处理',label(RUN_EVAL_FAILURE_LABELS,set.onFailure)],
      ['重试策略',label({targeted_fix:'定向修复',full_redo:'完整重跑'},set.retryStrategy)]
    ];
  }else if(action==='agent.remove_gate'&&gateId){
    fields=[['门禁标识',gateId],['门禁名称',gate?.name]];
  }else if(action==='agent.upsert_gate'&&gateId){
    fields=[
      ['门禁标识',gateId],['门禁名称',gate?.name],
      ['门禁类型',label({command:'命令',manual:'人工',mr:'合并请求'},gate?.mode||'command')],
      ['执行时机',label({after_execution:'节点执行后',before_publish:'发布前'},gate?.stage)],
      ['执行范围',label({run:'运行工作区',repositories:'代码仓库'},gate?.executionScope)],
      ['是否必需',(gate?.required??!gate)?lfT('是','Yes'):lfT('否','No')],
      ['失败处理',label(RUN_EVAL_FAILURE_LABELS,gate?.onFailure)]
    ];
    return {fields:fields.filter(([,value])=>value!=null&&value!==''),commands:gate?.commands?.join('\n')};
  }
  return {fields:fields.filter(([,value])=>value!=null&&value!=='')};
}

function runEvalRecommendation(run,rec,item){
  const action=runEvalAction(item);
  const type=action.startsWith('agent.')?'agent':action.startsWith('workflow.')?'workflow':'';
  const catalog=rec.facts?.editableCatalog;
  const node=run.workflowSnapshot?.nodes?.find(node=>node.id===item.nodeId);
  const sourceId=type==='agent'?node?.agentId:type==='workflow'?run.workflowId||run.workflowSnapshot?.id:'';
  // Match the server: a targetId that names no LOOP or role falls back to the run's own.
  const known=id=>type==='agent'?Boolean(state.data.agents?.some(agent=>agent.id===id)||catalog?.agents?.some(agent=>agent.id===id)):
    Boolean(state.data.workflows?.some(workflow=>workflow.id===id)||run.workflowSnapshot?.id===id);
  const requestedId=item.targetId?.trim()||'';
  const targetId=item.appliedTargetId||(requestedId&&(known(requestedId)||!sourceId)?requestedId:sourceId)||'';
  const workflow=run.workflowSnapshot?.id===targetId?run.workflowSnapshot:null;
  const target=type==='agent'?state.data.agents?.find(agent=>agent.id===targetId)||catalog?.agents?.find(agent=>agent.id===targetId):
    state.data.workflows?.find(workflow=>workflow.id===targetId)||workflow;
  const name=target?.name||(type==='workflow'&&rec.facts?.workflowId===targetId?rec.facts.workflowName:'')||targetId;
  const scope=type==='agent'?'角色':'LOOP';
  const projectId=run.executionContext?.projectId||rec.facts?.projectId||'';
  const usesCopy=Boolean((type==='agent'?target?.shared:target?.generic)||(target?.projectId&&target.projectId!==projectId));
  const change=runEvalChange(item,action);
  const hasChange=Boolean(change.text||change.fields?.length);
  const applied=item.status==='applied';
  const canApply=!applied&&Boolean(item.id&&targetId&&hasChange&&Object.hasOwn(RUN_EVAL_ACTION_LABELS,action)&&
    (type!=='workflow'||item.nodeId?.trim()));
  const title=item.title?.trim();
  const actionLabel=Object.hasOwn(RUN_EVAL_ACTION_LABELS,action)?RUN_EVAL_ACTION_LABELS[action]:'优化建议';
  const displayTitle=title&&![action,item.action?.trim().toLowerCase(),action.split('.').at(-1)].includes(title.toLowerCase())?title:actionLabel;
  return {type,targetId,name,scope,usesCopy,change,hasChange,applied,canApply,title:displayTitle};
}

function runEvalRecHTML(run,rec,item,index){
  const info=runEvalRecommendation(run,rec,item);
  const applying=runEvalApplying.get(run.id);
  const nodeName=runEvalNodeName(run,rec,item.nodeId);
  const badge=info.applied?runEvalBadge('success','已回写','check'):
    item.applyError?runEvalBadge('error','回写失败'):
    info.canApply?runEvalBadge('accent','可回写'):runEvalBadge('neutral','仅供参考');
  const {fields,text,commands}=info.change;
  return `<li class="run-eval-row" data-eval-recommendation="${escapeHTML(item.id||'')}">
    <div class="run-eval-row-head"><b data-i18n-data>${escapeHTML(info.title)}</b>${badge}</div>
    ${info.name||nodeName?`<div class="run-eval-target">
      ${info.type&&info.name?`<span>${info.scope}</span> <b data-i18n-data>${escapeHTML(info.name)}</b>`:''}
      ${nodeName?`<span class="run-eval-node" title="${escapeHTML(item.nodeId)}" data-i18n-data>${escapeHTML(nodeName)}</span>`:''}
    </div>`:''}
    ${item.rationale?`<p data-i18n-skip>${escapeHTML(item.rationale)}</p>`:''}
    ${item.applyError?`<p class="run-eval-apply-error" role="alert" data-i18n-data>${escapeHTML(item.applyError)}</p>`:''}
    <div class="run-eval-row-actions">
      ${info.hasChange?`<details class="run-eval-disclosure" data-eval-detail="recommendation-${index}">
        <summary>${runIconSlot('chevron-right',13)}<span>${info.canApply?'查看并应用':'查看改动'}</span></summary>
        <div class="run-eval-patch">
          ${fields?.length?`<dl>${fields.map(([label,value])=>`<div><dt>${label}</dt><dd>${escapeHTML(value)}</dd></div>`).join('')}</dl>`:''}
          ${text?`<pre>${escapeHTML(text)}</pre>`:''}
          ${commands?`<div class="run-eval-patch-label">执行命令</div><pre>${escapeHTML(commands)}</pre>`:''}
          ${info.canApply?`<div class="run-eval-patch-actions">
            ${info.usesCopy?'<span>将写入当前项目的评测副本</span>':''}
            <button type="button" class="button primary small" data-apply-eval="${escapeHTML(item.id)}" ${applying?'disabled':''}>${applying===item.id?'正在回写…':'应用建议'}</button>
          </div>`:''}
        </div>
      </details>`:''}
      ${info.applied&&info.type&&info.targetId?`<button type="button" class="button ghost small" data-open-eval-target="${info.type}" data-open-eval-id="${escapeHTML(info.targetId)}">${info.type==='agent'?'打开角色':'打开 LOOP'}${runIconSlot('arrow-right',13)}</button>`:''}
    </div>
  </li>`;
}
function bindRunEvalPane(run,host){
  const pane=host.querySelector('[data-run-pane="eval"]');
  hydrateRunIcons(pane);
  bindRunEvalModelPicker(pane?.querySelector('#runEvalModelPicker'),run.id);
  host.querySelectorAll('[data-run-eval]').forEach(button=>button.onclick=()=>{
    if(state.selectedRun!==run.id)return;
    state.runDetailTab='eval';
    host.querySelectorAll('[data-run-tab]').forEach(tab=>tab.classList.toggle('active',tab.dataset.runTab==='eval'));
    host.querySelectorAll('[data-run-pane]').forEach(tabPane=>tabPane.hidden=tabPane.dataset.runPane!=='eval');
    startRunEval(run);
  });
  pane?.querySelectorAll('[data-start-run-eval]').forEach(button=>button.onclick=()=>startRunEval(run));
  pane?.querySelectorAll('[data-apply-eval]').forEach(button=>button.onclick=()=>applyRunEvalRec(run,button.dataset.applyEval));
  pane?.querySelectorAll('[data-open-eval-target]').forEach(button=>button.onclick=()=>openRunEvalTarget(button.dataset.openEvalTarget,button.dataset.openEvalId));
  const reconnect=pane?.querySelector('[data-reconnect-run-eval]');
  if(reconnect)reconnect.onclick=()=>loadRunEval(run.id);
}

function bindRunEvalModelPicker(host,runId){
  window.AgentFlowAssistantModels?.bindFeaturePicker(host,{
    model:runEvalModelChoice?.runId===runId?runEvalModelChoice.model:'',
    legacyModel:localStorage.getItem('agentflow.runEvalModel'),
    onChange:model=>{runEvalModelChoice={runId,model}}
  });
}

function runEvalIsCurrent(runId){
  return state.selectedRun===runId&&state.activeRun?.id===runId;
}

function paintRunEvalPane(runId){
  if(!runEvalIsCurrent(runId))return;
  const host=$('#runDetail');
  const pane=host?.querySelector('[data-run-pane="eval"]');
  if(!pane)return;
  const previous=pane.querySelector('[data-eval-record]');
  const sameRecord=previous&&previous.dataset.evalRecord===state.runEval?.id;
  const openDetails=new Set(sameRecord?[...previous.querySelectorAll('details[open]')].map(detail=>detail.dataset.evalDetail):[]);
  const focusDetail=sameRecord&&pane.contains(document.activeElement)?document.activeElement.closest('[data-eval-detail]')?.dataset.evalDetail:null;
  pane.innerHTML=runEvalPaneHTML(state.activeRun);
  for(const detail of pane.querySelectorAll('[data-eval-detail]')){
    if(openDetails.has(detail.dataset.evalDetail))detail.open=true;
    if(detail.dataset.evalDetail===focusDetail)detail.querySelector('summary')?.focus({preventScroll:true});
  }
  bindRunEvalPane(state.activeRun,host);
}

async function loadRunEval(runId,background=false){
  if(!runEvalIsCurrent(runId)||runEvalSubmitting.has(runId))return;
  const previous=state.runEval;
  try{
    const rec=await api(`/api/runs/${encodeURIComponent(runId)}/eval`,{silent:true});
    if(!runEvalIsCurrent(runId)||runEvalSubmitting.has(runId)||
      (state.runEval?.runId===runId&&state.runEval!==previous))return;
    state.runEval={...rec,runId};
    if(rec?.status==='running')attachRunEvalStream(runId,rec.id);
    else if(runEvalStream?.runId===runId)stopRunEvalStream();
    if(!background)paintRunEvalPane(runId);
  }catch(e){
    if(!background&&runEvalIsCurrent(runId))toast(e.message,'err');
  }
}

async function startRunEval(run){
  if(!['succeeded','failed','cancelled'].includes(run.status))return toast('请等 LOOP 跑完后再评测');
  let picker=$('#runEvalModelPicker');
  await picker?.modelPickerReady;
  if(picker&&!picker.isConnected&&runEvalIsCurrent(run.id)){
    // Loading the last evaluation can replace the picker while its catalog is loading.
    picker=$('#runEvalModelPicker');
    await picker?.modelPickerReady;
  }
  if(!picker?.isConnected||!runEvalIsCurrent(run.id)||runEvalSubmitting.has(run.id)||
    runEvalApplying.has(run.id)||(state.runEval?.runId===run.id&&state.runEval.status==='running'))return;
  const model=picker.querySelector('[data-feature-model]')?.value;
  if(!model)return toast('暂无可选模型，请检查个人配置中的执行器');
  runEvalModelChoice={runId:run.id,model};
  runEvalSubmitting.add(run.id);
  paintRunEvalPane(run.id);
  let failed=false;
  try{
    const rec=await api(`/api/runs/${encodeURIComponent(run.id)}/eval`,{method:'POST',body:JSON.stringify({model})});
    if(!runEvalIsCurrent(run.id))return;
    state.runEval={...rec,runId:run.id};
    attachRunEvalStream(run.id,rec.id);
  }catch(e){
    failed=true;
    if(runEvalIsCurrent(run.id))toast(e.message,'err');
  }finally{
    runEvalSubmitting.delete(run.id);
    paintRunEvalPane(run.id);
  }
  // Another tab or API replica may already be evaluating this run.
  if(failed)await loadRunEval(run.id);
}

function stopRunEvalStream(){
  runEvalStream?.source.close();
  runEvalStream=null;
}

function paintRunEvalProgress(stream){
  if(!runEvalIsCurrent(stream.runId))return;
  const progress=$('#runDetail')?.querySelector('[data-run-eval-progress]');
  if(!progress)return;
  progress.querySelector('.run-eval-steps').innerHTML=runEvalStepsHTML(stream.stage);
  const status=progress.querySelector('[role="status"]');
  const message=runEvalProgressMessage(stream,false);
  if(status.textContent!==message)status.textContent=message;
  progress.querySelector('[data-reconnect-run-eval]').hidden=stream.source.readyState!==2;
  hydrateRunIcons(progress);
}

function attachRunEvalStream(runId,evalId){
  if(runEvalStream?.runId===runId&&runEvalStream.evalId===evalId&&runEvalStream.source.readyState!==2)return;
  stopRunEvalStream();
  const source=new EventSource(`/api/runs/${encodeURIComponent(runId)}/eval/stream`);
  const stream={runId,evalId,source,stage:0,reconnecting:false};
  runEvalStream=stream;
  const current=()=>runEvalStream===stream&&runEvalIsCurrent(runId)&&state.runEval?.id===evalId;
  const finish=rec=>{
    if(!current())return;
    stopRunEvalStream();
    state.runEval={...rec,runId};
    paintRunEvalPane(runId);
  };
  source.addEventListener('thought',event=>{
    if(!current())return;
    let payload;
    try{payload=JSON.parse(event.data)}catch{return}
    const stage=RUN_EVAL_STAGES.findIndex(step=>step.id===payload?.stage);
    if(stage<=stream.stage)return;
    stream.stage=stage;
    paintRunEvalProgress(stream);
  });
  source.addEventListener('open',()=>{
    if(!current()||!stream.reconnecting)return;
    stream.reconnecting=false;
    paintRunEvalProgress(stream);
  });
  source.addEventListener('done',event=>{
    if(!current())return;
    let rec;
    try{rec=JSON.parse(event.data)}catch{}
    if(rec?.id!==evalId){
      stopRunEvalStream();
      loadRunEval(runId);
      return;
    }
    if(rec.status==='running'){
      // Another API instance can return the persisted record without owning
      // the evaluation job. EventSource will reconnect for progress.
      stream.reconnecting=true;
      paintRunEvalProgress(stream);
      return;
    }
    finish(rec);
  });
  source.addEventListener('error',event=>{
    if(!current())return;
    if(event.data){
      let error;
      try{error=JSON.parse(event.data)?.error}catch{}
      finish({...state.runEval,status:'failed',error});
      return;
    }
    stream.reconnecting=true;
    paintRunEvalProgress(stream);
  });
}

async function applyRunEvalRec(run,recId){
  const rec=state.runEval;
  if(!runEvalIsCurrent(run.id)||rec?.runId!==run.id||rec.status!=='succeeded'||
    runEvalApplying.has(run.id)||runEvalSubmitting.has(run.id))return;
  const recommendation=rec.result?.recommendations?.find(item=>item.id===recId);
  if(!recommendation)return;
  const info=runEvalRecommendation(run,rec,recommendation);
  if(!info.canApply)return;
  runEvalApplying.set(run.id,recId);
  let writing=false,applied=false;
  try{
    const destination=`${info.scope} · ${info.name}`;
    const copyNote=info.usesCopy?'\n将写入当前项目的评测副本':'';
    if(!await afConfirm({title:'应用评测建议',message:`将建议写入以下目标？\n${destination}${copyNote}`,confirmText:'确认回写'}))return;
    if(!runEvalIsCurrent(run.id)||state.runEval?.id!==rec.id)return;
    writing=true;
    paintRunEvalPane(run.id);
    const updated=await api(`/api/runs/${encodeURIComponent(run.id)}/eval/apply`,{
      method:'POST',body:JSON.stringify({evalId:rec.id,recommendationIds:[recId]})
    });
    if(runEvalIsCurrent(run.id)&&state.runEval?.id===rec.id)state.runEval={...updated,runId:run.id};
    const outcome=updated.result?.recommendations?.find(item=>item.id===recId);
    applied=outcome?.status==='applied';
    if(applied)toast('建议已回写','ok');
    else if(!outcome?.applyError)toast('回写未完成，请刷新评测结果后重试。','err');
  }catch(e){
    toast(e.message,'err');
  }finally{
    runEvalApplying.delete(run.id);
    if(writing)paintRunEvalPane(run.id);
  }
  if(!applied)return;
  const [workflows,agents]=await Promise.allSettled([api('/api/workflows',{silent:true}),api('/api/agents',{silent:true})]);
  if(workflows.status==='fulfilled')state.data.workflows=workflows.value;
  if(agents.status==='fulfilled')state.data.agents=agents.value;
  paintRunEvalPane(run.id);
}

function openRunEvalTarget(target,id){
  if(target==='agent'){
    const agent=(state.data.agents||[]).find(agent=>agent.id===id);
    if(!agent)return toast('暂时无法打开回写后的角色，请刷新后再试。','err');
    state.selectedAgent=id;
    switchView('agents');
    if(typeof openAgentWizard==='function')openAgentWizard(agent);
    return;
  }
  return openWorkflowInDesigner(id,'暂时无法打开回写后的 LOOP，请刷新后再试。');
}

let artifactPreviewRequest;
function bindArtifactPreview(){
  const modal=$('#artifactModal');
  modal.querySelector('.artifact-close').onclick=()=>modal.close();
  modal.addEventListener('close',()=>{
    if(modal.open)return;
    artifactPreviewRequest?.abort();
    $('#artifactToastContainer').replaceChildren();
  });
  modal.addEventListener('pointerdown',e=>{
    if(e.target!==modal)return;
    const box=modal.getBoundingClientRect();
    if(e.clientX<box.left||e.clientX>box.right||e.clientY<box.top||e.clientY>box.bottom)modal.close();
  });
  modal.addEventListener('keydown',e=>{
    if(e.key!=='Tab')return;
    const items=afDialogFocusables(modal);
    const first=items[0],last=items.at(-1);
    if(!first||document.activeElement!==(e.shiftKey?first:last))return;
    e.preventDefault();
    (e.shiftKey?last:first).focus();
  });
}
function openArtifactPreview({title,icon,details,url,action,download=false,loading,opener}){
  const modal=$('#artifactModal');
  artifactPreviewRequest?.abort();
  artifactPreviewRequest=new AbortController();
  $('#artifactPreviewHeading').innerHTML=`
    <div class="artifact-preview-head-left">
      <span class="artifact-preview-icon" aria-hidden="true">${escapeHTML(icon)}</span>
      <div class="artifact-preview-titles">
        <h2 id="artifactPreviewTitle">${escapeHTML(title)}</h2>
        <div class="artifact-preview-sub">${details.map(part=>`<span>${escapeHTML(part)}</span>`).join('<span>·</span>')}</div>
      </div>
    </div>
    <div class="artifact-preview-head-actions">
      ${url?`<a class="button ghost small" href="${escapeHTML(url)}" ${download?'download':'target="_blank" rel="noopener noreferrer"'}>${escapeHTML(action)}</a>`:''}
    </div>`;
  $('#artifactPreview').innerHTML=`<div class="artifact-loading" role="status">${escapeHTML(loading)}</div>`;
  if(!modal.open){
    if(opener?.isConnected)opener.focus({preventScroll:true});
    modal.showModal();
  }else modal.querySelector('.artifact-close').focus();
  return artifactPreviewRequest.signal;
}
// Keep the raw patch intact. Only the selected file is rendered, even
// when the patch contains many thousands of lines.
function reviewDiffFiles(patch){
  if(!patch)return [];
  return String(patch).split(/(?=^diff --(?:git|cc|combined) )/m).filter(Boolean).map((part,i)=>{
    const header=part.split(/^@@/m,1)[0];
    const destination=header.match(/^\+\+\+ (.+)$/m)?.[1]?.trim();
    const source=header.match(/^--- (.+)$/m)?.[1]?.trim();
    const fallback=header.match(/^diff --git .*? ("?b\/.*)$/m)?.[1];
    const raw=(destination&&destination!=='/dev/null'?destination:source)||fallback||header.match(/^rename to (.+)$/m)?.[1]||'';
    const path=raw.replace(/^"|"$/g,'').replace(/^[ab]\//,'')||lfT(`变更 ${i+1}`,`Change ${i+1}`);
    const body=part.slice(header.length);
    const added=body.match(/^\+/gm)?.length||0;
    const removed=body.match(/^-/gm)?.length||0;
    return {path,part,added,removed};
  });
}
function renderReviewDiff(host,sections,problemText){
  const groups=sections.map(s=>reviewDiffFiles(s.diff));
  host.innerHTML=`<div class="artifact-body review-patches">${sections.map((section,i)=>{
    const files=groups[i];
    const notice=section.truncated?lfT('变更超过预览大小上限，仅展示已返回的内容。','Changes exceed the preview size limit. Showing partial results.'):
      section.problem?problemText[section.problem]||problemText.diff_unavailable:
      !files.length?lfT('没有已提交的代码变更。','There are no committed code changes.'):'';
    return `<section class="artifact-review-diff" data-i18n-data>
      <h3>${escapeHTML(section.repository||lfT('仓库','Repository'))}</h3>
      ${notice?`<p>${escapeHTML(notice)}</p>`:''}
      ${files.length?`<div class="review-file-nav">
        <select aria-label="${lfT('选择变更文件','Choose changed file')}">${files.map((f,n)=>`<option value="${n}">${escapeHTML(f.path)}${f.added||f.removed?`   +${f.added} −${f.removed}`:''}</option>`).join('')}</select>
        <button type="button" class="button ghost small" aria-label="${lfT('上一个文件','Previous file')}">‹</button><output aria-live="polite"></output><button type="button" class="button ghost small" aria-label="${lfT('下一个文件','Next file')}">›</button>
      </div><pre class="artifact-content" tabindex="0"></pre>`:''}
    </section>`;
  }).join('')||`<p class="artifact-loading" data-i18n-data>${lfT('这次运行未绑定仓库。','This run has no linked repository.')}</p>`}</div>`;
  host.querySelectorAll('.artifact-review-diff').forEach((section,i)=>{
    const files=groups[i];
    if(!files.length)return;
    const select=section.querySelector('select'),pre=section.querySelector('pre');
    const [prev,next]=section.querySelectorAll('button');
    const show=n=>{
      if(!files[n])return;
      select.selectedIndex=n;
      select.title=files[n].path;
      prev.disabled=n===0;
      next.disabled=n===files.length-1;
      section.querySelector('output').textContent=`${n+1} / ${files.length}`;
      const patch=files[n].part;
      if(patch.length>250000)pre.textContent=patch;
      else pre.innerHTML=patch.split('\n').map(line=>{
        const type=line.startsWith('@@')?'hunk':line.startsWith('+')?'added':line.startsWith('-')?'removed':'';
        return type?`<span class="patch-${type}">${escapeHTML(line)}</span>`:escapeHTML(line);
      }).join('\n');
      pre.scrollTop=0;
      pre.scrollLeft=0;
    };
    select.onchange=()=>show(select.selectedIndex);
    prev.onclick=()=>show(select.selectedIndex-1);
    next.onclick=()=>show(select.selectedIndex+1);
    show(0);
  });
}
async function previewReviewDiff(runId,opener){
  const host=$('#artifactPreview');
  const signal=openArtifactPreview({
    title:lfT('已提交的代码变更','Committed code changes'),icon:'±',
    details:[lfT('与本次运行记录的仓库基准对比','Compared with the recorded baseline for each repository')],
    loading:lfT('正在读取代码变更…','Loading code changes…'),opener,
  });
  try{
    const sections=await api(`/api/runs/${encodeURIComponent(runId)}/workspace/diff?base=recorded`,{silent:true,signal});
    if(signal.aborted)return;
    if(!Array.isArray(sections))throw new Error(lfT('执行机器未返回基准对比，请确认 Runner 版本。','No baseline comparison was returned. Check the Runner version.'));
    const problemText={
      checkout_unavailable:lfT('当前工作区没有可读取的仓库。','The checkout is unavailable in this workspace.'),
      baseline_unavailable:lfT('本次运行没有可读取的仓库基准。','No recorded Git baseline is available.'),
      diff_unavailable:lfT('无法读取 Git 差异。','Git could not read the diff.'),
    };
    renderReviewDiff(host,sections,problemText);
  }catch(error){
    if(!signal.aborted)host.innerHTML=`<p class="artifact-loading" role="alert" data-i18n-data>${escapeHTML(error.message)}</p>`;
  }
}
/** 页面内预览会整份读入并渲染正文，超过 5 MiB 的产物只提供下载。 */
const ARTIFACT_PREVIEW_MAX_BYTES=5*1024*1024;
function artifactHasBinaryType(artifact){
  const type=String(artifact?.mediaType||'').split(';')[0].trim().toLowerCase();
  return (type.startsWith('image/')&&type!=='image/svg+xml')||type.startsWith('audio/')||type.startsWith('video/')||
    ['application/octet-stream','application/pdf','application/zip','application/x-zip-compressed',
      'application/gzip','application/x-gzip','application/x-tar','application/x-7z-compressed'].includes(type);
}
/** 未声明类型的产物会登记为 Markdown，因此按正文判断二进制：含 NUL，或开头有大量无法解码的字符。 */
function artifactLooksBinary(content){
  if(content.includes('\u0000'))return true;
  const head=content.slice(0,65536);
  return (head.match(/\uFFFD/g)||[]).length>head.length*0.1;
}
function runArtifactURL(runId,artifactId,params){
  const base=`/api/runs/${encodeURIComponent(runId)}/artifacts/${encodeURIComponent(artifactId)}`;
  if(!params)return base;
  const qs=new URLSearchParams(params).toString();
  return qs?`${base}?${qs}`:base;
}
function runArtifactIconBadge(a){
  if(isHTMLArtifact(a))return {text:'HTML',cls:' is-html'};
  const type=String(a?.mediaType||'').split(';')[0].trim().toLowerCase();
  const path=String(a?.path||'').toLowerCase();
  if(type==='application/json'||path.endsWith('.json'))return {text:'{}',cls:''};
  return {text:'MD',cls:''};
}
function runHtmlPrototypePreviewHTML(run,artifacts,activeIdx,opts={}){
  const htmlList=(artifacts||[]).filter(a=>isHTMLArtifact(a));
  if(!htmlList.length||!run?.id)return '';
  const idx=Math.min(Math.max(Number(activeIdx)||0,0),htmlList.length-1);
  const active=htmlList[idx];
  const wf=run.workflowSnapshot;
  const nodeName=opts.showNodeName?(wf?.nodes?.find(n=>n.id===active.nodeId)?.name||active.nodeId||''):'';
  const previewUrl=runArtifactURL(run.id,active.id);
  const downloadUrl=runArtifactURL(run.id,active.id,{download:'1'});
  const selectAttr=opts.selectAttr||'data-select-node-proto';
  const tabs=htmlList.length>1?`<div class="issue-proto-tabs">${htmlList.map((a,i)=>{
    const label=a.name||a.path||`原型 ${i+1}`;
    return `<button type="button" class="button quiet small${i===idx?' is-active':''}" ${selectAttr}="${i}">${escapeHTML(label)}</button>`;
  }).join('')}</div>`:'';
  const extraClass=opts.className?` ${opts.className}`:'';
  return `<section class="issue-proto-section${extraClass}" aria-label="HTML 原型交付物">
    <div class="issue-proto-head">
      <div class="issue-proto-title">
        <span class="req-asset-kind-pill" data-kind="html">HTML 原型</span>
        <b title="${escapeHTML(active.path||active.name||'')}">${escapeHTML(active.name||active.path||'HTML 原型')}</b>
        ${nodeName?`<span class="req-asset-size">${escapeHTML(nodeName)}</span>`:''}
        <span class="req-asset-size">attempt ${active.attempt||1} · ${escapeHTML(artifactSizeText(active.size))}</span>
      </div>
      <div class="issue-proto-actions">
        <button type="button" class="button ghost small" data-artifact="${escapeHTML(active.id)}">${lfT('放大预览','Enlarge preview')}</button>
        <a class="button ghost small" href="${escapeHTML(downloadUrl)}" download="${escapeHTML(artifactDownloadName(active))}">下载</a>
      </div>
    </div>
    ${tabs}
    <div class="issue-proto-frame-wrap">
      <iframe class="issue-proto-frame" title="${escapeHTML(active.name||active.path||'HTML 原型预览')}" sandbox="allow-scripts allow-forms" referrerpolicy="no-referrer" src="${escapeHTML(previewUrl)}"></iframe>
    </div>
  </section>`;
}
function artifactDownloadName(artifact){
  return String(artifact?.path||'').split('/').pop()||artifact?.name||'artifact.txt';
}
/** 通过产物地址下载原始字节，二进制文件不会经过文本解码。 */
function downloadArtifactFile(url,artifact){
  const a=document.createElement('a');
  a.href=url;
  a.download=artifactDownloadName(artifact);
  document.body.appendChild(a);
  a.click();
  a.remove();
}
// Artifact sizes are shown in the unit that fits them: a 13-byte file reads
// "13 B", not the "1 KB" a whole-KB rounding produced.
function artifactSizeText(bytes){
  const n=Number(bytes)||0;
  if(n<1024)return `${n} B`;
  if(n<1024*1024)return `${(n/1024).toFixed(1)} KB`;
  return `${(n/(1024*1024)).toFixed(1)} MB`;
}
async function previewArtifact(run,artifactId,opener){
  const artifact=(run.artifacts||[]).find(a=>a.id===artifactId);
  if(!artifact)return;
  const host=$('#artifactPreview');
  const url=runArtifactURL(run.id,artifactId);
  const declaredHtml=isHTMLArtifact(artifact);
  const signal=openArtifactPreview({
    title:artifactDeliveryName(artifact),icon:declaredHtml?'HTML':(isMarkdownArtifact(artifact)?'MD':'{}'),
    details:[artifact.path,artifact.attempt?lfT(`第 ${artifact.attempt} 次执行`,`Attempt ${artifact.attempt}`):''].filter(Boolean),
    url,action:declaredHtml?lfT('下载 HTML','Download HTML'):'在新窗口打开 ↗',download:declaredHtml,loading:'正在加载交付物…',opener,
  });
  try{
    const renderDownloadOnly=reason=>{
      const size=artifactSizeText(artifact.size);
      host.innerHTML=`
        <div class="artifact-preview-toolbar">
          <div class="artifact-toolbar-left">
            <div class="artifact-evidence-badges">
              <span>SHA-256: <code>${escapeHTML((artifact.sha256||'—').slice(0, 16))}…</code></span>
              <span>${size}</span>
            </div>
          </div>
          <div class="artifact-toolbar-right">
            <button type="button" class="button ghost small" data-download-artifact>⬇ 下载文件</button>
          </div>
        </div>
        <div class="empty-properties"><b>此文件不在页面内预览</b><p>${escapeHTML(reason)}</p></div>`;
      host.querySelector('[data-download-artifact]').onclick=()=>downloadArtifactFile(url,artifact);
    };
    if((artifact.size||0)>ARTIFACT_PREVIEW_MAX_BYTES){renderDownloadOnly('文件超过 5 MiB，请下载后查看。');return}
    if(artifactHasBinaryType(artifact)){renderDownloadOnly('此类型请下载后查看。');return}
    const res=await fetch(url,{signal});
    if(!res.ok){
      const details=res.headers?.get('content-type')?.includes('application/json')?await res.json().catch(()=>null):null;
      const reason=({
        401:lfT('登录已失效，请重新登录后重试。','Sign in again, then retry.'),
        403:lfT('当前账号没有查看这个交付物的权限。','Your account does not have permission to view the deliverable.'),
        404:lfT('找不到这个交付物，请刷新运行记录。','The deliverable could not be found. Refresh the run record.')
      })[res.status];
      throw new Error(String(details?.error||reason||`HTTP ${res.status}`));
    }
    const content=await res.text();
    if(signal.aborted)return;
    if(artifactLooksBinary(content)){renderDownloadOnly('无法按文本显示，请下载后查看。');return}
    const isHtml=declaredHtml||isHTMLArtifact(artifact, content);
    const isMd=!isHtml&&isMarkdownArtifact(artifact, content);
    const canPreview=isHtml||isMd;
    const artReads=isMd?artifactKnowledgeReads(run, artifact):[];
    const artSummary=artReads.length?summarizeRunKnowledgeReads(artReads,[],[{name:artifact.name,path:artifact.path,content}],{scopeToTexts:true}):null;
    const iconEl=$('#artifactPreviewHeading .artifact-preview-icon');
    if(iconEl){
      iconEl.textContent=isHtml?'HTML':(isMd?'MD':'{}');
      iconEl.classList.toggle('is-html',isHtml);
    }
    let viewMode=canPreview?'preview':'source';
    let viewport='desktop';

    function renderModal(){
      const previewHTML=isMd?(artReads.length?renderMarkdownWithKnowledgeCitations(content,artSummary,true):renderMarkdown(content)):'';
      const footerHTML=isMd&&artReads.length?artifactKnowledgeFooterHTML(artReads,artSummary):'';
      const modeSwitchHTML=canPreview?`
        <div class="artifact-view-mode">
          <button type="button" class="artifact-mode-btn ${viewMode==='preview'?'active':''}" data-mode="preview">${isHtml?lfT('交互预览','Interactive preview'):'📖 渲染预览'}</button>
          <button type="button" class="artifact-mode-btn ${viewMode==='source'?'active':''}" data-mode="source">${isHtml?'源码':'📄 源码'}</button>
        </div>
      `:'';
      const vpSwitchHTML=isHtml&&viewMode==='preview'?`
        <div class="req-proto-vp-group artifact-proto-vp" role="group" aria-label="${lfT('预览视口','Preview viewport')}">
          <button type="button" class="button quiet small${viewport==='desktop'?' is-active':''}" data-vp="desktop">${lfT('桌面','Desktop')}</button>
          <button type="button" class="button quiet small${viewport==='tablet'?' is-active':''}" data-vp="tablet">${lfT('平板','Tablet')}</button>
          <button type="button" class="button quiet small${viewport==='mobile'?' is-active':''}" data-vp="mobile">${lfT('手机','Mobile')}</button>
        </div>
      `:'';
      const bodyHTML=isHtml&&viewMode==='preview'
        ? `<div class="artifact-body is-html-preview"><div class="req-proto-stage is-${viewport}"><iframe class="req-proto-frame artifact-html-preview" data-artifact-html title="${escapeHTML(artifact.name||artifact.path||lfT('HTML 交付物预览','HTML deliverable preview'))}"></iframe></div></div>`
        : (isMd&&viewMode==='preview'
          ? `<div class="artifact-body"><div class="markdown-body">${previewHTML}</div>${footerHTML}</div>`
          : `<div class="artifact-body"><pre class="artifact-content" data-i18n-data>${escapeHTML(content)}</pre></div>`);
      host.innerHTML=`
        <div class="artifact-preview-toolbar">
          <div class="artifact-toolbar-left">
            ${modeSwitchHTML}
            ${vpSwitchHTML}
            <div class="artifact-evidence-badges">
              <span>SHA-256: <code>${escapeHTML((artifact.sha256||'—').slice(0, 16))}…</code></span>
              <span>${escapeHTML(artifactSizeText(artifact.size))}</span>
            </div>
          </div>
          <div class="artifact-toolbar-right">
            <button type="button" class="button ghost small" data-copy-artifact>📋 复制内容</button>
            <button type="button" class="button ghost small" data-download-artifact>⬇ 下载文件</button>
          </div>
        </div>
        ${bodyHTML}
      `;

      if(isHtml&&viewMode==='preview'){
        const frame=host.querySelector('[data-artifact-html]');
        if(frame){
          if(typeof mountSandboxedHtmlFrame==='function'){
            mountSandboxedHtmlFrame(frame, declaredHtml?{url}:{source:content});
          }else{
            frame.setAttribute('sandbox', declaredHtml?'allow-scripts allow-forms':'allow-scripts');
            frame.setAttribute('referrerpolicy', 'no-referrer');
            frame.src=declaredHtml?url:'/chatbot/preview.html';
          }
          bindDesignReference(frame,host.querySelector('.artifact-toolbar-right'));
        }
        host.querySelectorAll('[data-vp]').forEach(btn=>{
          btn.onclick=()=>{
            viewport=btn.dataset.vp;
            host.querySelectorAll('[data-vp]').forEach(b=>b.classList.toggle('is-active',b===btn));
            const stage=host.querySelector('.req-proto-stage');
            if(stage)stage.className=`req-proto-stage is-${viewport}`;
          };
        });
      }else if(isMd&&viewMode==='preview'){
        bindKnowledgeCiteInteractions(host);
        if(typeof enhanceMarkdownHtmlBlocks==='function')enhanceMarkdownHtmlBlocks(host);
      }

      host.querySelectorAll('.artifact-mode-btn').forEach(btn=>{
        btn.onclick=()=>{
          viewMode=btn.dataset.mode;
          renderModal();
          host.querySelector('.artifact-mode-btn.active').focus();
        };
      });

      host.querySelector('[data-copy-artifact]').onclick=()=>copyText(viewMode==='preview'&&isMd&&artReads.length?formatRunTextForCopy(content,artSummary,true):content, '产物内容已复制到剪贴板');
      host.querySelector('[data-download-artifact]').onclick=()=>downloadArtifactFile(url,artifact);

      host.querySelectorAll('.md-code-copy').forEach(b=>{
        b.onclick=()=>{
          const codeText=b.closest('.md-code-block')?.querySelector('pre code')?.textContent||'';
          copyText(codeText, '代码片段已复制');
        };
      });
    }

    renderModal();
  }catch(e){
    if(signal.aborted)return;
    host.innerHTML=`<div class="empty-properties"><b>${lfT('交付物加载失败','Could not load deliverable')}</b><p>${escapeHTML(e.message)}</p><button type="button" class="button ghost small" data-retry-artifact>${lfT('重试','Retry')}</button></div>`;
    host.querySelector('[data-retry-artifact]').onclick=()=>previewArtifact(run,artifactId,opener);
  }
}
async function runAction(id,action,body){
  if(action!=='cancel'&&queuedRunActionBlocked(id))return;
  try{
    if(action==='retry'||action==='resume')await requestRunActivation(id,action,body);
    else await api(`/api/runs/${encodeURIComponent(id)}/${action}`,{method:'POST',body:JSON.stringify(body)});
    const run=await syncRunControlState(id);
    await refreshRuns(true);
    toast(action==='cancel'?runCancelToast(run):runControlToast(run,action==='approve'?'已批准，流程继续':action==='reject'?'已打回，开始返工':'已从中断处继续'));
  }catch(e){toast(e.message)}
}
async function loadRunMachineMetadata(r){
  const ec=r.executionContext||{};
  if(ec.executionMode!=='runner'&&ec.executionPool!=='project-auto')return;
  // Unlike refreshRunners, this read-only lookup does not create a binding code.
  try{
    const query=ec.projectId?`projectId=${encodeURIComponent(ec.projectId)}`:'mine=1';
    const runners=await api('/api/runners?'+query,{silent:true});
    if(state.selectedRun===r.id)state.runMachineMetadata={runId:r.id,runners:runners||[]};
  }catch{} // Machine metadata must not prevent displaying the run.
}
function runExecutionChipHTML(r){
  const ec=r.executionContext||{};
  const auto=ec.executionPool==='project-auto',cloudPool=ec.executionPool==='cloud';
  const id=ec.executionRunnerId||'';
  const metadata=state.runMachineMetadata;
  const list=metadata&&metadata.runId===r.id?metadata.runners:state.runners||[];
  const machine=list.find(m=>m.id===id);
  const personal=r.concurrencyExempt===true||Number(machine?.ownerUserId)>0;
  const machineName=machine?.name||id||lfT('机器未记录','Machine unrecorded');
  const machineLimit=Number(machine?.runLimit)||0;
  const limitLabel=personal&&machineLimit>0?lfT(`本机最多 ${machineLimit} 条`,`Machine limit ${machineLimit}`):'';
  let label;
  if(auto&&!ec.executionMode&&!id){
    label=r.status==='queued'?lfT('自动分配 · 等待可用机器','Automatic · Waiting for a machine'):lfT('自动分配 · 尚未分配','Automatic · Unassigned');
  }else if(cloudPool&&!id){
    label=lfT('平台执行池 · 等待机器','Platform machine pool · Waiting for a machine');
  }else if(id||ec.executionMode==='runner'){
    const location=cloudPool?lfT('平台执行池','Platform machine pool'):personal?lfT('自托管 Runner','Self-hosted Runner'):lfT('执行机器（Runner）','Runner machine');
    label=[auto?lfT('自动分配','Automatic'):'',location,machineName,limitLabel].filter(Boolean).join(' · ');
  }else if(ec.executionMode==='cloud'){
    label=[auto?lfT('自动分配','Automatic'):'',lfT('平台服务端执行','Runs on the platform server')].filter(Boolean).join(' · ');
  }else{
    if(r.status==='queued')return '';
    label=lfT('执行位置未记录','Execution location unrecorded');
  }
  const sandbox=runSandboxDetails(r);
  const sandboxLabel=sandbox.id==='—'?lfT('沙箱未记录','Sandbox unrecorded'):lfT(`沙箱 ${sandbox.id}`,`Sandbox ${sandbox.id}`);
  return `<span class="run-meta-chip" data-run-execution-chip title="${escapeHTML([id,sandbox.title].filter(Boolean).join(' · '))}" data-i18n-data>${escapeHTML(`${label} · ${sandboxLabel}`)}</span>`;
}
function queuedRunCalloutHTML(r){
  const ec=r.executionContext||{};
  let queue='平台所有项目共用名额，默认 10 条，平台管理员可调整。';
  if(ec.executionPool==='project-auto'&&!ec.executionMode)queue='系统会选择兼容且有空余名额的执行机器。';
  else if(r.concurrencyExempt)queue='此机器的所有共享项目共用本机名额。';
  return `<div class="approval-callout queued-run-callout"><b>排队中，获得运行名额后自动启动</b><p>${queue}失败、暂停、待确认的 LOOP 默认空闲 1 小时后归档并释放名额。排队期间可以取消运行。</p></div>`;
}
async function deleteRun(id){
  if(!id)return;
  if(queuedRunActionBlocked(id))return;
  if(!(await afConfirm({title:'删除运行记录',message:'确定删除这条运行记录？其节点状态、日志、产物以及对应执行工作区和沙箱会一并清理，且不可恢复。',danger:true,confirmText:'确定删除'})))return;
  try{
    await api(`/api/runs/${encodeURIComponent(id)}`,{method:'DELETE'});
    toast('运行记录已删除');
    if(state.selectedRun===id){state.selectedRun=null;state.activeRun=null;showRunList()}
    // Deleting a Run also changes the execution state of its Task/Issue.  Pull
    // all three collections so the issue list and an open LOOP pane cannot keep
    // rendering the deleted run as “正在启动中”.
    await Promise.all([refreshRuns(),refreshIssues()]);
  }catch(e){toast(e.message,'err')}
}
