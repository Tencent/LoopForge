// This is a private, page-local review thread, not the project's shared chat.
// Scope drafts to the actor and the exact gate attempt, including across SSE repaints.
const approvalThreads=new Map();

// Use only the checkouts returned by the authorized gate check. Keep the
// selection (including "none") with this page's thread, not across approvals.
function discussionDiffPicker(scope,thread,{diffRepositories:repos=[],diffRepositoryLimit}){
  const all=scope.querySelector('[data-diff]'),count=scope.querySelector('[data-diff-count]');
  const list=scope.querySelector('[data-diff-list]');
  scope.hidden=!repos.length;
  list.hidden=repos.length<2;
  const previous=thread.diffRepositoryKeys;
  const names=new Set(repos.map(repo=>repo.name));
  const checks=repos.map(({key,name},index)=>{
    const check=list.hidden?all:document.createElement('input');
    check.type='checkbox';
    check.value=key;
    check.checked=previous===undefined||previous.includes(key);
    if(!list.hidden){
      const label=document.createElement('label'),text=document.createElement('span');
      text.textContent=name||lfT(`仓库 ${index+1}`,`Repository ${index+1}`);
      if(names.size<repos.length)text.prepend(`${index+1}. `);
      label.append(check,text);
      list.appendChild(label);
    }
    return check;
  });
  function sync(event){
    if(event?.target===all)for(const check of checks)check.checked=all.checked;
    thread.diffRepositoryKeys=checks.filter(check=>check.checked).map(check=>check.value);
    const n=thread.diffRepositoryKeys.length;
    all.checked=n===checks.length&&n>0;
    all.indeterminate=n>0&&!all.checked;
    count.textContent=list.hidden?'':`${n}/${checks.length}`;
    if(n>diffRepositoryLimit)count.textContent+=lfT(` · 仅读前 ${diffRepositoryLimit} 个`,` · First ${diffRepositoryLimit} only`);
  }
  scope.onchange=sync;
  sync();
}

// Keep coverage attached to the answer rather than a transient status line.
// Repository and file names are untrusted text, never markup.
function discussionCoverage(turn){
  const rows=turn.coverage||[];
  const details=document.createElement('details');
  details.className='approval-discussion-coverage';
  const summary=document.createElement('summary');
  const count=rows.filter(row=>row.included>0).length;
  const incomplete=turn.skipped||rows.some(row=>row.truncated?.length||row.omitted?.length||row.filtered||
    row.gitTruncated||row.workingUnavailable||row.committedUnavailable);
  summary.textContent=lfT(`已附带 ${count} 个仓库的源码差异`,`Source diffs from ${count} repositories`)+
    (incomplete?lfT(' · 未完整覆盖',' · Partial coverage'):'');
  details.appendChild(summary);
  for(const row of rows){
    const lines=[lfT(`${row.repository}：附带 ${row.included} 份文件差异`,`${row.repository}: ${row.included} file diffs included`)];
    if(row.truncated?.length)lines.push(lfT('已截断：','Truncated: ')+row.truncated.join(', '));
    if(row.omitted?.length)lines.push(lfT('未附带：','Omitted: ')+row.omitted.join(', '));
    if(row.other)lines.push(lfT(`另有 ${row.other} 份未附带`,`${row.other} more omitted`));
    if(row.filtered)lines.push(lfT(`已过滤 ${row.filtered} 份非源码或受限差异`,`${row.filtered} non-source or restricted diffs filtered`));
    if(row.gitTruncated)lines.push(lfT('Git 返回的差异不完整','Git returned a partial patch'));
    if(row.workingUnavailable)lines.push(lfT('工作区差异未读取到','Working tree unavailable'));
    if(row.committedUnavailable)lines.push(lfT('已提交差异未读取到','Committed diff unavailable'));
    const entry=document.createElement('p');
    entry.textContent=lines.join('\n');
    details.appendChild(entry);
  }
  if(turn.skipped)details.append(document.createTextNode(lfT(`另有 ${turn.skipped} 个仓库超出读取上限`,`${turn.skipped} repositories beyond the read limit`)));
  return details;
}

function openApprovalDiscussion(opener){
  if(document.querySelector('.approval-discussion'))return;
  const {approvalDiscuss:id,gate:nodeId,attempt,reworks}=opener.dataset;
  const expected={status:'waiting_approval',attempt:Number(attempt),reworkCount:Number(reworks)};
  const key=JSON.stringify([state.currentUser?.id,id,nodeId,expected]);
  const thread=approvalThreads.get(key)||{history:[],draft:''};
  approvalThreads.set(key,thread);
  if(approvalThreads.size>8)approvalThreads.delete(approvalThreads.keys().next().value);
  const panel=document.createElement('dialog');
  panel.className='approval-discussion';
  panel.setAttribute('aria-labelledby','approvalDiscussionTitle');
  panel.innerHTML=`<div class="approval-discussion-content">
    <header><div><h2 id="approvalDiscussionTitle">${lfT('与 AI 讨论','Discuss with AI')}</h2>
      <p>${lfT('只读提问，不会修改代码或推进验收。讨论仅保留在当前页面。','Questions never edit code or advance approval. This conversation stays on this page.')}</p></div>
      <button type="button" class="hui-icon-btn" data-close aria-label="${lfT('关闭','Close')}">${huiIcon('close')}</button></header>
    <div class="approval-discussion-log" role="log" aria-live="polite" tabindex="0" data-i18n-skip></div>
    <form>
      <p role="status"></p>
      <textarea rows="3" maxlength="2000" aria-label="${lfT('提问','Question')}" placeholder="${lfT('有哪些改动？还有哪些风险？','What changed? What remains unverified?')}"></textarea>
      <div class="approval-discussion-bar">
        <div class="approval-discussion-sources" hidden>
          <label><input type="checkbox" data-diff>${lfT('附带部分源码差异给模型','Include partial source diffs')}<span data-diff-count></span></label>
          <div data-diff-list role="group" aria-label="${lfT('选择附带差异的仓库','Repositories to include')}" data-i18n-skip></div>
        </div>
        <button type="submit" class="button primary">${lfT('发送','Send')}</button></div>
    </form>
    <footer hidden>
      <button type="button" class="button ghost" data-review hidden>${lfT('重新评审','Review again')}</button>
      <button type="button" class="button hui-btn-soft" data-edit hidden>${lfT('微调并复审','Refine and review')}</button>
    </footer></div>`;
  document.body.appendChild(panel);
  window.AgentFlowHarnessIcons?.hydrate?.(panel);
  const find=selector=>panel.querySelector(selector);
  const form=find('form'),input=find('textarea'),sources=find('.approval-discussion-sources'),send=find('[type=submit]');
  const log=find('.approval-discussion-log'),status=find('[role=status]'),edit=find('[data-edit]'),review=find('[data-review]');
  const placeholder=input.placeholder;
  const prompt=lfT('按仓库说明本次改动、测试结果和待确认项','Summarize changes, tests and outstanding questions by repository');
  const suggestion=document.createElement('button');
  suggestion.type='button';
  suggestion.className='button ghost small';
  suggestion.textContent=prompt;
  suggestion.onclick=()=>{if(!busy){thread.draft=input.value=prompt;refresh();input.focus()}};
  input.value=thread.draft;
  let busy=false,ready=false,targets={},confirming=false,request=null;
  function refresh(){
    send.disabled=!ready||busy||!input.value.trim();
    edit.disabled=review.disabled=!ready||busy;
    for(const check of sources.querySelectorAll('input'))check.disabled=!ready||busy;
    input.readOnly=busy&&ready;
    form.setAttribute('aria-busy',String(busy));
  }
  function appendTurn(question){
    suggestion.remove();
    const pair=document.createElement('div');
    pair.innerHTML=`<div class="approval-discussion-question"><strong>${lfT('你','You')}</strong></div>
      <div class="approval-discussion-answer"><strong>AI</strong></div>`;
    pair.querySelector('.approval-discussion-question').append(document.createTextNode(question));
    log.appendChild(pair);
    return pair;
  }
  function showAnswer(pair,turn){
    const reply=pair.querySelector('.approval-discussion-answer');
    const body=document.createElement('div');
    body.className='markdown-body';
    // Use the workbench's escaped Markdown, without images or artifact controls.
    body.innerHTML=renderMarkdown(turn.answer,{copyCode:false});
    reply.querySelector('.approval-discussion-wait')?.remove();
    reply.appendChild(body);
    if(turn.coverage?.length)reply.appendChild(discussionCoverage(turn));
  }
  function showWait(pair,controller){
    const wait=document.createElement('div');
    wait.className='approval-discussion-wait';
    wait.innerHTML=`<span>${lfT('正在思考','Thinking')}<span class="approval-discussion-dots" aria-hidden="true"><i></i><i></i><i></i></span></span>
      <span data-elapsed aria-hidden="true"></span>
      <button type="button" class="button ghost small" data-stop>${lfT('停止等待','Stop waiting')}</button>`;
    wait.querySelector('[data-stop]').onclick=()=>controller.abort();
    pair.querySelector('.approval-discussion-answer').appendChild(wait);
    const elapsed=wait.querySelector('[data-elapsed]'),start=performance.now();
    function tick(){
      const seconds=Math.floor((performance.now()-start)/1000);
      elapsed.textContent=lfT(`${seconds} 秒`,`${seconds}s`);
    }
    tick();
    return setInterval(tick,1000);
  }
  function dismiss(){
    if(confirming)return;
    if(panel.open)panel.close();
    request?.abort();
    panel.remove();
    window.removeEventListener('hashchange',dismiss);
    if(opener.isConnected)opener.focus();
  }
  async function ask(question){
    if(busy)return;
    const controller=new AbortController();
    request=controller;
    // Never send the legacy all-repositories flag for a scoped request.
    const diffRepositoryKeys=question?thread.diffRepositoryKeys:[];
    busy=true;
    status.textContent=question?'':lfT('正在核对验收状态…','Checking approval…');
    // Pending questions are visible immediately but never enter model history.
    let pending,timer;
    if(question){
      thread.draft=input.value;
      input.value='';
      input.placeholder=lfT('AI 回复后可继续提问','You can ask a follow-up after the reply.');
      pending=appendTurn(question);
      timer=showWait(pending,controller);
      log.scrollTop=log.scrollHeight;
    }
    refresh();
    function finish(){
      controller.signal.onabort=null;
      clearInterval(timer);
      if(pending){
        pending.remove();
        if(!thread.history.length)log.appendChild(suggestion);
        input.value=thread.draft;
      }
      input.placeholder=placeholder;
      request=null;
      busy=false;
      refresh();
      if(panel.open&&question&&!panel.contains(document.activeElement))input.focus({preventScroll:true});
    }
    controller.signal.onabort=finish;
    try{
      const data=await api(`/api/runs/${encodeURIComponent(id)}/approval-discussion`,{
        method:'POST',silent:true,signal:controller.signal,
        body:JSON.stringify({nodeId,expected,question,diffRepositoryKeys,
          history:question?thread.history.slice(-4).map(({question,answer})=>({question,answer})):[]})
      });
      if(controller.signal.aborted)return;
      targets=data.targets||{};
      ready=true;
      edit.hidden=!targets.editId;
      review.hidden=!targets.reviewId;
      find('footer').hidden=edit.hidden&&review.hidden;
      status.textContent='';
      if(pending){
        if(!data.answer?.trim())throw new Error(lfT('未收到答复，请重试','No reply. Please retry.'));
        const turn={question,answer:data.answer,coverage:data.diffCoverage,skipped:data.diffSkippedRepositories};
        const follow=log.scrollHeight-log.scrollTop-log.clientHeight<32;
        showAnswer(pending,turn);
        thread.history.push(turn);
        if(thread.history.length>12){thread.history.shift();log.firstElementChild.remove()}
        // Show the start of a long reply, unless the reader scrolled back.
        if(follow){
          const reply=pending.querySelector('.approval-discussion-answer');
          log.scrollTop+=Math.max(0,reply.getBoundingClientRect().top-log.getBoundingClientRect().top-12);
        }
        pending=null;
        thread.draft='';
        if(diffRepositoryKeys.length&&!data.diffIncluded)status.textContent=lfT('所选仓库没有可用的源码差异，本轮未附带代码。','No eligible source diffs were available from the selected repositories.');
      }else{
        discussionDiffPicker(sources,thread,data);
        log.scrollTop=log.scrollHeight;
      }
    }catch(err){
      if(controller.signal.aborted)return;
      if(err.code==='APPROVAL_CHANGED')ready=false;
      status.textContent=err.message;
    }finally{
      if(!controller.signal.aborted)finish();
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
        message:modify
          ?lfT(`从「${name}」开始，在原工作区微调并复审。复审可按流程自动返工，完成后仍需人工验收。`,
            `Start at “${name}” in this workspace. Review may request automatic rework. Human approval is still required.`)
          :lfT(`只重跑「${name}」。发现需要修改的问题时会停下等你决定，不自动返工。`,
            `Rerun only “${name}”. If changes are needed, wait for your decision without automatic rework.`),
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
  if(!thread.history.length)log.appendChild(suggestion);
  for(const turn of thread.history)showAnswer(appendTurn(turn.question),turn);
  panel.showModal();
  input.focus();
  ask('');
}
