// This is a private, page-local review thread, not the project's shared chat.
// Scope drafts to the actor and the exact gate attempt, including across SSE repaints.
const approvalThreads=new Map();

function approvalStepContent(icon,title,hint){
  return `<span class="approval-step-title">${huiIcon(icon)}${escapeHTML(title)}</span>
    <span class="approval-step-hint">${escapeHTML(hint)}</span>`;
}

// These IDs come from the server's allowed path. Use the frozen run's labels,
// not the current template or the display order of its steps.
function approvalStepPrompt({runId,steps,title,message,confirmText,required=false,value='',icon,label,placeholder}){
  const snapshot=[cachedRun(runId),...(state.approvalItems||[])].find(run=>
    run?.id===runId&&run.workflowSnapshot?.nodes?.length)?.workflowSnapshot;
  const names=steps.filter(Boolean).map(id=>{
    const node=snapshot?.nodes.find(n=>n.id===id);
    return node?workflowStepDisplayName(snapshot,node):id;
  });
  return afOpenDialog(()=>{
    const field=$('#confirmPromptMultiline'),wrap=$('#confirmPromptWrap'),ok=$('#confirmOkBtn');
    $('#confirmTitle').textContent=title;
    $('#confirmMessage').textContent=message;
    setConfirmIcon('info',icon||(required?'edit':'review'));
    const path=document.createElement('div');
    path.className='approval-step-path';
    path.setAttribute('data-i18n-skip','');
    path.textContent=names.join(' → ');
    path.hidden=!names.length;
    wrap.before(path);
    wrap.hidden=false;
    $('#confirmPromptInput').hidden=true;
    $('#confirmPromptLabel').htmlFor=field.id;
    $('#confirmPromptLabel').textContent=label||(required
      ?lfT('修改要求（必填）','Change instructions (required)'):lfT('评审重点（选填）','Review focus (optional)'));
    field.hidden=false;
    field.required=required;
    field.placeholder=placeholder||(required
      ?lfT('说明要修改的内容和需要保留的行为','Describe what to change and what to preserve')
      :lfT('例如：重点检查是否影响原有功能','For example, check for regressions in existing features'));
    field.value=value;
    field.setSelectionRange(0,0);
    field.scrollTop=0;
    const warning=document.createElement('span');
    warning.className='approval-step-warning';
    warning.setAttribute('role','status');
    wrap.appendChild(warning);
    ok.textContent=confirmText;
    ok.className='button primary';
    $('#confirmCancelBtn').textContent=lfT('取消','Cancel');
    function validate(){
      const text=field.value.trim(),long=new TextEncoder().encode(text).length>7600;
      warning.textContent=long?lfT('内容过长，请精简至 7600 字节以内。','Shorten the instructions to 7,600 bytes.'):'';
      ok.disabled=long||(required&&!text);
    }
    field.addEventListener('input',validate);
    validate();
    return {focus:field,value:confirmed=>{
      validate();
      const result=confirmed&&!ok.disabled?field.value.trim():null;
      field.removeEventListener('input',validate);
      field.required=ok.disabled=false;
      field.value=field.placeholder='';
      warning.remove();
      path.remove();
      return result;
    }};
  });
}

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
    row.gitTruncated||row.workingUnavailable||row.committedUnavailable||row.untracked||row.untrackedUnavailable||row.remoteMismatch);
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
    if(row.committedUnavailable)lines.push(lfT('无法核对交付目标，未附带已提交差异','Could not verify the delivery comparison. Committed diff not included.'));
    if(row.targetSha&&row.headSha)lines.push(lfT(`目标 ${row.targetBranch}@${row.targetSha.slice(0,8)}，工作提交 ${row.headSha.slice(0,8)}`,`Target ${row.targetBranch}@${row.targetSha.slice(0,8)}, work commit ${row.headSha.slice(0,8)}`));
    if(row.remoteMismatch)lines.push(lfT('工作区提交与远端不同或未确认，不能视为远端 PR 内容','Local commit differs from the remote or is unverified; not the remote PR diff.'));
    if(row.untrackedIncluded)lines.push(lfT(`含 ${row.untrackedIncluded} 个未跟踪的源码文件（尚未提交）`,`Includes ${row.untrackedIncluded} untracked source files (not committed)`));
    if(row.untrackedUnavailable)lines.push(lfT('无法核对未跟踪文件','Untracked files could not be checked'));
    if(row.untracked)lines.push(lfT(`未附带 ${row.untracked} 个未跟踪文件`,`${row.untracked} untracked files not included`));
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
      <p data-discussion-model data-i18n-skip hidden></p>
      <p>${lfT('只读提问，不会修改代码或推进验收。讨论仅保留在当前页面。','Questions never edit code or advance approval. This conversation stays on this page.')}</p></div>
      <button type="button" class="hui-icon-btn" data-close aria-label="${lfT('关闭','Close')}">${huiIcon('close')}</button></header>
    <div class="approval-discussion-log" role="log" aria-live="polite" tabindex="0" data-i18n-skip></div>
    <form>
      <p role="status"></p>
      <textarea rows="2" maxlength="2000" aria-label="${lfT('提问','Question')}" placeholder="${lfT('有哪些改动？还有哪些风险？','What changed? What remains unverified?')}"></textarea>
      <div class="approval-discussion-bar">
        <div class="approval-discussion-sources" hidden>
          <label><input type="checkbox" data-diff>${lfT('附带部分源码差异（含新文件）','Include partial source diffs and new files')}<span data-diff-count></span></label>
          <div data-diff-list role="group" aria-label="${lfT('选择附带差异的仓库','Repositories to include')}" data-i18n-skip></div>
        </div>
        <button type="submit" class="button primary">${lfT('发送','Send')}</button></div>
    </form>
    <footer hidden>
      <span>${lfT('下一步（可选）','Next steps (optional)')}</span>
      <div class="approval-discussion-choices">
        <button type="button" class="approval-step-choice" data-review hidden>${approvalStepContent('review',lfT('仅重新评审','Review only'),lfT('检查代码，不自动返工','Check code without rework.'))}</button>
        <button type="button" class="approval-step-choice" data-edit hidden>${approvalStepContent('edit',lfT('修改代码并复审','Edit and review'),lfT('按要求修改、自测和评审','Make changes, test and review.'))}</button>
      </div>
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
    for(const action of log.querySelectorAll('[data-use-answer]')){
      action.hidden=!targets.editId;
      action.disabled=edit.disabled;
    }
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
    const tools=document.createElement('div');
    tools.className='approval-discussion-tools';
    tools.innerHTML=`<button type="button" data-copy-answer>${huiIcon('copy')}<span aria-live="polite">${lfT('复制回答','Copy answer')}</span></button>
      <button type="button" data-use-answer hidden>${lfT('用作修改要求','Use as instructions')}${huiIcon('arrow-right')}</button>`;
    const copy=tools.querySelector('[data-copy-answer]'),label=copy.querySelector('span');
    let reset;
    copy.onclick=async()=>{
      const copied=await writeClipboardText(turn.answer,panel);
      clearTimeout(reset);
      label.textContent=copied?lfT('已复制','Copied'):lfT('复制失败，请手动复制','Copy failed. Copy manually.');
      reset=setTimeout(()=>{label.textContent=lfT('复制回答','Copy answer')},2200);
    };
    tools.querySelector('[data-use-answer]').onclick=event=>replay(true,event.currentTarget,turn.answer);
    reply.appendChild(tools);
    window.AgentFlowHarnessIcons?.hydrate?.(tools);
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
      const meta=find('[data-discussion-model]'),{executor,model,effort}=data.discussionModel||{};
      meta.hidden=!executor;
      const modelName=model&&model!=='default'?model:lfT('默认模型','Default model');
      const level=effort?lfT(DEFAULT_EFFORT_LABELS[effort]||effort,effort):'';
      meta.textContent=executor?[executor,modelName,level].filter(Boolean).join(' · '):'';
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
  async function replay(modify,trigger,value=''){
    const target=modify?targets.editId:targets.reviewId;
    if(!ready||busy||!target)return;
    busy=confirming=true;
    refresh();
    // Use the workbench's standard confirmation surface. Never send the
    // transcript to the coding agent, only the instructions the user reviewed.
    panel.close();
    let accepted=false;
    try{
      const context=await approvalStepPrompt({
        runId:id,steps:[modify&&targets.editId,targets.reviewId,nodeId],required:modify,value,
        title:modify?lfT('修改代码并复审','Edit and review'):lfT('重新评审现有代码','Review current code'),
        message:modify
          ?lfT('在原工作区修改并自测，复审可按流程自动返工。完成后仍需人工验收，不直接推送。\n讨论时勾选的仓库不限制修改范围，请写明要改的仓库。',
            'Edit and test in this workspace. Review may trigger rework. Human approval is still required before push.\nDiff selection does not limit edits. Specify which repositories to change.')
          :lfT('评审发现问题时等你决定，不自动返工。',
            'Rerun only the review. If changes are needed, wait for your decision without automatic rework.'),
        confirmText:modify?lfT('开始修改','Start editing'):lfT('开始评审','Start review')});
      if(context==null)return;
      status.textContent=lfT('正在提交，请稍候…','Submitting…');
      panel.showModal();
      if(typeof recheckViewedReview==='function')await recheckViewedReview(id);
      const receipt=await requestRunActivation(id,'retry',{nodeId:target,fromApprovalId:nodeId,expected,context:context.trim()});
      // Keep the thread until the control endpoint explicitly accepts the retry.
      if(receipt?.ok!==true||receipt.error||receipt.workspaceRestore)throw new Error(lfT('无法确认重跑结果，请先刷新运行状态。','Rerun outcome unknown. Refresh the run status first.'));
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
      else{if(!panel.open)panel.showModal();refresh();(ready?trigger:input).focus({preventScroll:true})}
    }
  }
  find('[data-close]').onclick=dismiss;
  panel.oncancel=event=>{event.preventDefault();dismiss()};
  panel.onclick=event=>{if(event.target===panel)dismiss()};
  window.addEventListener('hashchange',dismiss);
  edit.onclick=()=>replay(true,edit);
  review.onclick=()=>replay(false,review);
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
