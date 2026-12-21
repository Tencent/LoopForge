// This is a private, page-local review thread, not the project's shared chat.
// Scope drafts to the actor and the exact gate attempt, including across SSE repaints.
const approvalThreads=new Map();

function approvalDiscussionButton(run,node){
  const gate=run?.nodes?.[node?.id];
  if(!run?.id||node?.type!=='approval'||gate?.status!=='waiting_approval'||run.pauseRequested||
     run.cancelRequested||!runAcceptsApproval(run)||nodeDecisionBlock(run,node.id))return '';
  return `<button type="button" class="button ghost small" data-approval-discuss="${escapeHTML(run.id)}"
    data-gate="${escapeHTML(node.id)}" data-attempt="${Number(gate.attempt)||0}" data-reworks="${Number(gate.reworkCount)||0}"
    data-i18n-data>${huiIcon('chat')}${lfT('与 AI 讨论','Discuss with AI')}</button>`;
}

function openApprovalDiscussion(opener){
  if(document.querySelector('.approval-discussion'))return;
  const {approvalDiscuss:id,gate:nodeId,attempt,reworks}=opener.dataset;
  const expected={status:'waiting_approval',attempt:Number(attempt),reworkCount:Number(reworks)};
  const key=JSON.stringify([state.currentUser?.id,id,nodeId,expected]);
  const thread=approvalThreads.get(key)||{history:[],draft:''};
  approvalThreads.set(key,thread);
  if(approvalThreads.size>8)approvalThreads.delete(approvalThreads.keys().next().value);
  const controller=new AbortController();
  const panel=document.createElement('dialog');
  panel.className='approval-discussion';
  panel.setAttribute('aria-labelledby','approvalDiscussionTitle');
  panel.innerHTML=`<div class="ad-content">
    <header><div><h2 id="approvalDiscussionTitle">${lfT('与 AI 讨论','Discuss with AI')}</h2>
      <p>${lfT('只读提问，不会修改代码或推进验收。讨论仅保留在当前页面。','Questions never edit code or advance approval. This conversation stays on this page.')}</p></div>
      <button type="button" class="hui-icon-btn" data-close aria-label="${lfT('关闭','Close')}">${huiIcon('close')}</button></header>
    <div class="ad-log" role="log" aria-live="polite" data-i18n-skip></div>
    <form>
      <p role="status"></p>
      <textarea rows="3" maxlength="2000" aria-label="${lfT('提问','Question')}" placeholder="${lfT('有哪些改动？还有哪些风险？','What changed? What remains unverified?')}"></textarea>
      <div class="ad-bar"><label><input type="checkbox" data-diff>${lfT('附带部分源码差异给模型','Include partial source diffs')}</label>
        <button type="submit" class="button primary">${lfT('发送','Send')}</button></div>
    </form>
    <footer hidden>
      <button type="button" class="button ghost" data-review hidden>${lfT('重新评审','Review again')}</button>
      <button type="button" class="button hui-btn-soft" data-edit hidden>${lfT('微调并复审','Refine and review')}</button>
    </footer></div>`;
  document.body.appendChild(panel);
  window.AgentFlowHarnessIcons?.hydrate?.(panel);
  const find=selector=>panel.querySelector(selector);
  const form=find('form'),input=find('textarea'),diff=find('[data-diff]'),send=find('[type=submit]');
  const log=find('.ad-log'),status=find('[role=status]'),edit=find('[data-edit]'),review=find('[data-review]');
  const prompt=lfT('按仓库说明本次改动、测试结果和待确认项','Summarize changes, tests and outstanding questions by repository');
  input.value=thread.draft;
  let busy=false,ready=false,targets={},confirming=false;
  function refresh(){
    send.disabled=!ready||busy||!input.value.trim();
    diff.disabled=edit.disabled=review.disabled=!ready||busy;
    input.readOnly=busy&&ready;
    form.setAttribute('aria-busy',String(busy));
  }
  function draw(){
    log.replaceChildren();
    if(!thread.history.length){
      const suggestion=document.createElement('button');
      suggestion.type='button';
      suggestion.className='button ghost small';
      suggestion.textContent=prompt;
      suggestion.onclick=()=>{if(!busy){thread.draft=input.value=prompt;refresh();input.focus()}};
      log.appendChild(suggestion);
    }
    for(const turn of thread.history){
      for(const [kind,text] of [['question',turn.question],['answer',turn.answer]]){
        const entry=document.createElement('div');
        entry.className='ad-'+kind;
        const label=document.createElement('strong');
        label.textContent=kind==='question'?lfT('你','You'):'AI';
        entry.append(label,document.createTextNode(text));
        log.appendChild(entry);
      }
    }
    log.scrollTop=log.scrollHeight;
  }
  function dismiss(){
    if(confirming)return;
    controller.abort();
    if(panel.open)panel.close();
    panel.remove();
    window.removeEventListener('hashchange',dismiss);
    if(opener.isConnected)opener.focus();
  }
  async function ask(question){
    if(busy)return;
    busy=true;
    refresh();
    status.textContent=question?lfT('正在分析本轮改动…','Reviewing this attempt…'):lfT('正在核对验收状态…','Checking approval…');
    try{
      const data=await api(`/api/runs/${encodeURIComponent(id)}/approval-discussion`,{
        method:'POST',silent:true,signal:controller.signal,
        body:JSON.stringify({nodeId,expected,question,includeDiff:!!question&&diff.checked,history:question?thread.history.slice(-4):[]})
      });
      if(controller.signal.aborted)return;
      targets=data.targets||{};
      ready=true;
      edit.hidden=!targets.editId;
      review.hidden=!targets.reviewId;
      find('footer').hidden=edit.hidden&&review.hidden;
      status.textContent='';
      if(question){
        if(!data.answer)throw new Error(lfT('未收到答复，请重试','No reply. Please retry.'));
        thread.history.push({question,answer:data.answer});
        if(thread.history.length>12)thread.history.shift();
        thread.draft=input.value='';
        draw();
        if(diff.checked&&!data.diffIncluded)status.textContent=lfT('未获取到可用的源码差异，本轮仅参考步骤输出。','No eligible diffs were available; this answer uses step reports.');
      }
    }catch(err){
      if(err.code==='APPROVAL_CHANGED')ready=false;
      if(!controller.signal.aborted)status.textContent=err.message;
    }finally{
      busy=false;
      refresh();
      if(panel.open&&question)input.focus();
    }
  }
  async function replay(modify){
    const target=modify?targets.editId:targets.reviewId;
    if(!ready||busy||!target)return;
    busy=confirming=true;
    refresh();
    // Use the workbench's standard confirmation surface. Never send the
    // transcript to the coding agent, only the instructions the user reviewed.
    panel.close();
    const run=cachedRun(id);
    const name=run?.workflowSnapshot?.nodes?.find(n=>n.id===target)?.name||target;
    const title=modify?lfT('微调并复审','Refine and review'):lfT('重新评审','Review again');
    let accepted=false;
    try{
      const context=await afPrompt({title,multiline:true,messageData:true,
        message:lfT(`从「${name}」重跑，复用本轮工作区，完成后仍需人工验收。只发送下方说明，不会批准或推送。`,
          `Rerun from “${name}” in this workspace. Only the instructions below are sent. Human approval is still required.`),
        label:modify?lfT('请核对并编辑微调要求（必填）','Check and edit the requested change (required)'):lfT('复审重点（可选）','Review focus (optional)'),
        defaultValue:modify?(input.value.trim()||thread.history.at(-1)?.answer||''):'',
        confirmText:lfT('开始执行','Start')});
      if(context==null)return;
      if(modify&&!context.trim()){status.textContent=lfT('请先填写要修改的内容。','Enter a change request first.');return}
      if(new TextEncoder().encode(context).length>7600){status.textContent=lfT('说明太长，请精简到 7600 字节以内。','Shorten the instructions to 7,600 bytes.');return}
      status.textContent=lfT('正在提交，请稍候…','Submitting…');
      panel.showModal();
      await requestRunActivation(id,'retry',{nodeId:target,fromApprovalId:nodeId,expected,context:context.trim()});
      accepted=true;
      approvalThreads.delete(key);
      const updated=await syncRunControlState(id);
      toast(runControlToast(updated,lfT('已开始执行，完成后请再次验收','Started. Review again once complete.')),'ok');
      if(state.page==='approvals'||document.querySelector('#approvalsView.active'))renderApprovals(true);
    }catch(err){
      if(err.code==='APPROVAL_CHANGED')ready=false;
      if(accepted)toast(lfT('已提交，请刷新查看运行状态','Submitted. Refresh to check progress.'),'err');
      else status.textContent=err.message;
    }finally{
      busy=confirming=false;
      if(accepted)dismiss();
      else{if(!panel.open)panel.showModal();refresh();input.focus()}
    }
  }
  find('[data-close]').onclick=dismiss;
  panel.oncancel=event=>{event.preventDefault();dismiss()};
  panel.onclick=event=>{if(event.target===panel)dismiss()};
  window.addEventListener('hashchange',dismiss);
  edit.onclick=()=>replay(true);
  review.onclick=()=>replay(false);
  input.oninput=()=>{thread.draft=input.value;refresh()};
  input.onkeydown=event=>{
    if(event.key==='Enter'&&(event.ctrlKey||event.metaKey)&&!event.isComposing){event.preventDefault();form.requestSubmit()}
  };
  form.onsubmit=event=>{
    event.preventDefault();
    if(ready&&input.value.trim())ask(input.value.trim());
  };
  draw();
  panel.showModal();
  input.focus();
  ask('');
}
