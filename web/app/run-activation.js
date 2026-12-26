// Keep restoration and LOOP execution distinct. Only the final control response
// means the run has restarted; a 202 means the background restore is underway.
const runActivationRequests=new Map();

function paintRunActivationProgress(id){
  const activation=runActivationRequests.get(id);
  const workspace=state.runWorkspace;
  const restoring=workspace?.runId===id&&workspace.restoring;
  const pending=activation||restoring||state.nodeRerunDialogs?.has(id);
  const lock=button=>{
    if(pending&&!button.disabled){button.dataset.activationDisabled='true';button.disabled=true}
    else if(!pending&&button.dataset.activationDisabled){delete button.dataset.activationDisabled;button.disabled=false}
  };
  $('#issueDetailBody')?.querySelectorAll('[data-rerun-from-here]').forEach(button=>{
    if((button.dataset.run||state.issueDetailData?.run?.id)===id)lock(button);
  });
  const host=$('#runDetail');
  if(!host||host.dataset.runId!==id)return;
  let notice=host.querySelector('[data-run-activation-status]');
  if(activation||(restoring&&state.runDetailTab!=='workspace')){
    if(!notice){
      notice=document.createElement('div');
      notice.dataset.runActivationStatus='';
      notice.className='run-section-label';
      notice.setAttribute('role','status');
      notice.setAttribute('aria-live','polite');
      host.querySelector('.run-detail-header')?.after(notice);
    }
    notice.textContent=activation
      ? (activation.restoring?'正在恢复工作区，完成后继续执行，请稍候…':'正在提交执行请求，请稍候…')
      : '正在后台恢复工作区，完成后可继续操作，请稍候…';
  }else notice?.remove();
  host.querySelectorAll('[data-rerun-from-here],[data-resume-run],[data-retry-node],[data-resume-paused]').forEach(lock);
}

// Each HTTP call has its own deadline. Even a late response after a stop
// must not advance the restore loop or submit another decision.
function rerunRequestSignal(signal){
  const timeout=AbortSignal.timeout(30000);
  return signal?AbortSignal.any([signal,timeout]):timeout;
}

function activationDelay(signal){
  return new Promise((resolve,reject)=>{
    signal?.throwIfAborted();
    const stop=()=>{clearTimeout(timer);reject(signal.reason)};
    const timer=setTimeout(()=>{
      signal?.removeEventListener('abort',stop);
      resolve();
    },1000);
    signal?.addEventListener('abort',stop,{once:true});
  });
}

async function waitForRunWorkspaceRestore(id, isCurrent=()=>true,signal){
  for(;;){
    await activationDelay(signal);
    if(!isCurrent())return;
    const path=`/api/runs/${encodeURIComponent(id)}/workspace/restore`;
    const status=await api(path,{silent:true,signal:signal&&rerunRequestSignal(signal)});
    signal?.throwIfAborted();
    if(status?.status==='ready')return;
    if(status?.status==='failed')throw new Error(status.error||'工作区恢复失败，请重试');
    if(status?.status!=='restoring')throw new Error('工作区恢复状态已变化，请重新发起操作');
  }
}

async function postRunActivation(path,options,signal){
  const requestSignal=rerunRequestSignal(signal);
  requestSignal.throwIfAborted();
  try{
    const {status,body}=await api(path,{...options,signal:requestSignal,withStatus:true});
    if(status===202&&body?.workspaceRestore?.status==='restoring'&&body.ok===undefined&&!body.error)return body;
    if(status===200&&body?.ok===true&&!body.workspaceRestore&&!body.error)return body;
  }catch(err){
    // Older servers report a stale node as a plain 400 instead of a code.
    if(err.code==='APPROVAL_CHANGED'||/节点状态已变化|run is still active|retry node not found/.test(err.message)){
      throw Object.assign(new Error(lfT('节点状态已变化，请刷新后重新确认。','The step changed. Refresh and confirm again.')),{refreshRequired:true,code:err.code,status:err.status});
    }
    if(err.status>=400&&err.status<500&&err.status!==408)throw err;
  }
  // A lost response is not evidence that the server rejected the POST.
  throw Object.assign(new Error(lfT('无法确认重跑结果，请先刷新运行状态。','Rerun outcome unknown. Refresh the run status first.')),{refreshRequired:true,timedOut:requestSignal.reason?.name==='TimeoutError'});
}

function requestRunActivation(id,action,body={},{onProgress,busyLimit=0,signal}={}){
  const intent=JSON.stringify({action,body});
  const existing=runActivationRequests.get(id);
  if(existing)return existing.intent===intent?existing.promise:Promise.reject(new Error(typeof lfT==='function'?lfT('已有执行请求正在处理，请等待完成后再操作','An execution request is already in progress. Wait for it to finish before trying again.'):'已有执行请求正在处理，请等待完成后再操作'));
  // Freeze the viewed attempt before restoration starts. A delayed replay
  // cannot reset a newer attempt completed by another operator in the meantime.
  const node=body.nodeId?cachedRun(id)?.nodes?.[body.nodeId]:null;
  if(action==='retry'&&node&&!body.expected)body={...body,expected:{status:node.status,attempt:node.attempt||0,reworkCount:node.reworkCount||0}};
  const pending={restoring:false,promise:null,intent};
  const payload=JSON.stringify(body);
  runActivationRequests.set(id,pending);
  paintRunActivationProgress(id);
  pending.promise=(async()=>{
    let busyRetries=0;
    const path=`/api/runs/${encodeURIComponent(id)}/${action}`;
    const options={method:'POST',headers:{'Content-Type':'application/json','Prefer':'respond-async'},body:payload};
    for(;;){
      let result;
      try{
        result=await postRunActivation(path,options,signal);
      }catch(err){
        // Only a pre-activation workspace_busy is safe to replay. Never
        // auto-retry a transport error or a changed decision/attempt.
        if(err.status!==409||err.code!=='workspace_busy'||busyRetries>=busyLimit)throw err;
        busyRetries++;
        onProgress?.('busy',busyRetries,busyLimit);
        await activationDelay(signal);
        signal?.throwIfAborted();
        onProgress?.('submitting');
        continue;
      }
      if(result.workspaceRestore?.status!=='restoring')return result;
      pending.restoring=true;
      onProgress?.('restoring');
      paintRunActivationProgress(id);
      await waitForRunWorkspaceRestore(id,undefined,signal);
      signal?.throwIfAborted();
      pending.restoring=false;
      onProgress?.('starting');
      paintRunActivationProgress(id);
    }
  })().finally(()=>{
    runActivationRequests.delete(id);
    paintRunActivationProgress(id);
  });
  return pending.promise;
}
