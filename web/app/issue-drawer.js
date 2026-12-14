// ================= Issue 详情抽屉 =================
const issueClarifyJobs=new Map();
const issueCommentDrafts=new Map(),issueCommentSubmissions=new Set();
let issueDetailRequest=0;
let issueDetailController=null;
let renderedIssueClarifyKey='';
let submittedClarifyDraft=null;
function issueClarifying(id){
  if(!!id&&issueClarifyJobs.has(id))return true;
  const issue=(state.data.issues||[]).find(i=>i.id===id)||state.issueDetailData?.issue;
  return issue?.id===id&&issue?.clarification?.status==='analyzing';
}
function closeIssueDrawer(){
  issueDetailRequest++;
  issueDetailController?.abort();
  issueDetailController=null;
  const id=state.issueDetailData?.issue?.id;
  const running=issueClarifying(id);
  const url=new URL(location.href);
  if(state.drawerOpen&&url.searchParams.get('issueId')===state.selectedIssue){
    url.searchParams.delete('issueId');
    history.replaceState(history.state,'',url);
  }
  state.drawerOpen=false;
  const d=$('#issueDetailDrawer');if(d){d.classList.remove('open');d.setAttribute('aria-hidden','true')}
  $('#issueDetailBody')?.removeAttribute('aria-busy');
  if(running)toast('澄清继续在后台进行');
}
async function openIssueDetail(id,tab,{scrollTop=0,saved=false}={}){
  if(!id)return;
  const issueId=String(id);
  if(state.currentView==='issues'){
    const url=new URL(location.href);
    if(url.searchParams.get('issueId')!==issueId){
      url.searchParams.set('issueId',issueId);
      history.replaceState(history.state,'',url);
    }
  }
  const request=++issueDetailRequest;
  // A slower earlier response (or its failure) for another requirement — or an
  // older load of the same one — cannot overwrite the drawer: only the latest
  // request may write, and only while this issue is still the selected one.
  const stale=()=>request!==issueDetailRequest||String(state.selectedIssue)!==issueId;
  issueDetailController?.abort();
  const controller=typeof AbortController==='undefined'?null:new AbortController();
  issueDetailController=controller;
  state.drawerOpen=true;state.selectedIssue=issueId;state.issueDetailData=null;state.issueProtoIndex=0;state.issueRunProtoIndex=0;
  state.issueDetailTab=tab||'';
  syncIssueDetailNavigation();
  for(const id of ['#issueDetailKey','#issueDetailTitle','#issueDetailSubtitle'])$(id).textContent='';
  const drawer=$('#issueDetailDrawer');
  if(drawer&&drawer.parentElement!==document.body)document.body.appendChild(drawer);
  drawer.classList.add('open');
  drawer.setAttribute('aria-hidden','false');
  const body=$('#issueDetailBody'),feedback=$('#issueDetailStatus');
  if(feedback)delete feedback.dataset.incomplete;
  if(feedback)feedback.textContent=saved?lfT('需求已保存','Requirement saved'):'';
  body.innerHTML='<div class="detail-empty">正在加载需求详情…</div>';
  body.setAttribute('aria-busy','true');
  const retry=()=>{
    if(request===issueDetailRequest)openIssueDetail(issueId,state.issueDetailTab,{scrollTop:body.scrollTop,saved});
  };
  function offerRetry(container){
    const button=document.createElement('button');
    button.className='button ghost small';
    button.type='button';
    button.textContent=lfT('重新加载','Try again');
    button.addEventListener('click',retry,{once:true});
    container.append(' ',button);
  }
  try{
    const snapshot=await readIssueSnapshot(issueId,{
      signal:controller?.signal,read:api,findLocal:key=>(state.data.issues||[]).find(i=>i.id===key),
      findTask:latestIssueTask,findRun:latestIssueRun
    });
    if(request!==issueDetailRequest||!snapshot)return;
    const {data,permissions,failed}=snapshot;
    const {issue,run}=data;
    const localIssue=(state.data.issues||[]).find(i=>i.id===issueId);
    if(localIssue)Object.assign(localIssue,permissions);
    if(run){
      if(!state.data.runs)state.data.runs=[];
      const rIdx=state.data.runs.findIndex(r=>r.id===run.id);
      if(rIdx>=0)state.data.runs[rIdx]={...state.data.runs[rIdx],...run};
      else state.data.runs=sortRunsDescending([run,...state.data.runs]);
      if(['queued','running','waiting'].includes(run.status))startLiveRun(run.id);
    }
    if(failed.length&&feedback){
      feedback.dataset.incomplete='true';
      feedback.append(' ',lfT('部分进度未能加载，请刷新后再操作。','Some progress is unavailable. Reload before taking action.'));
      offerRetry(feedback);
    }
    state.issueDetailData=data;
    const health=issueRunHealth(issue),stage=issueCurrentStage(issue),needsConfirm=clarificationNeedsConfirm(issue);
    if(!state.issueDetailTab)state.issueDetailTab=issueClarifying(issueId)||needsConfirm?'clarify':((health==='attention'||health==='active'||stage.key==='waiting')?'sop':'overview');
    renderIssueDetailTab();
    body.scrollTop=scrollTop;
    if(issueClarifying(issueId)){
      restoreIssueClarifyThinking(issueId);
      attachIssueClarifyStream(issueId);
    }
  }catch(e){
    if(stale())return;
    const message=document.createElement('div');
    message.className='detail-empty';
    message.setAttribute('role','alert');
    message.textContent=lfT('加载失败','Could not load requirement')+' · '+e.message;
    offerRetry(message);
    body.replaceChildren(message);
  }finally{
    if(request===issueDetailRequest){
      issueDetailController=null;
      body.removeAttribute('aria-busy');
    }
  }
}
function issueClarifyViewKey(issue,project){
  const c=issue?.clarification||{};
  return JSON.stringify({
    analyzing:!!issueClarifying(issue?.id),
    status:c.status||'',
    lastError:c.lastError||'',
    summary:c.summary||'',
    writeBack:c.writeBackStatus||'',
    writeBackError:c.writeBackError||'',
    questions:(c.questions||[]).map(q=>({question:q.question||'',multi:!!q.multiSelect,options:clarifyQuestionOptions(q)})),
    history:(c.history||[]).map(h=>({role:h.role||'',content:h.content||''})),
    source:issue?.source||'',
    external:issue?.externalRef?.externalUrl||'',
    confirm:!!clarificationNeedsConfirm(issue),
    blocked:issueExecutionBlocked(issue)||''
  });
}
function clarifyQuestionKey(questions){
  return (questions||[]).map(q=>`${q.question||''}\n${clarifyQuestionOptions(q).join('\n')}`).join('\n---\n');
}
function rememberSubmittedClarifyDraft(issue,msg){
  const questions=issue?.clarification?.questions||[];
  const captured=captureIssueClarifyDraft($('#issueDetailBody'));
  const reply=String(msg||'').trim();
  submittedClarifyDraft={
    issueId:issue?.id||'',
    questionKey:clarifyQuestionKey(questions),
    questions:captured?.questions||[],
    extra:captured?.extra||'',
    reply:isClarifyAutoPrompt(reply)?'':reply
  };
}
function clarifyAnswerDraft(issue){
  const saved=submittedClarifyDraft;
  if(!saved||saved.issueId!==issue?.id)return null;
  const status=issue?.clarification?.status||'';
  if(status==='ready'){submittedClarifyDraft=null;return null}
  if(!issueClarifying(issue.id)&&saved.questionKey!==clarifyQuestionKey(issue?.clarification?.questions)){
    submittedClarifyDraft=null;
    return null;
  }
  return saved;
}
function clarifySubmittedHTML(reply){
  const text=String(reply||'').trim();
  if(!text||isClarifyAutoPrompt(text))return '';
  return `<div class="clarify-submitted"><b>本轮回答已提交</b><p data-i18n-skip>${escapeHTML(text)}</p></div>`;
}
function clarifyQuestionCardsHTML(questions,saved){
  return (questions||[]).map((q,i)=>{
    const picked=saved?.questions?.[i];
    // AI-written questions and options are data: data-i18n-skip keeps English
    // mode from rewriting them, so collectIssueClarifyReply sends back exactly
    // the text the agent offered and the user picked.
    const options=clarifyQuestionOptions(q).map((opt,j)=>`<button type="button" class="issue-clarify-option${picked?.selected?.[j]?' selected':''}" data-multi="${!!q.multiSelect}" data-i18n-skip>${escapeHTML(opt)}</button>`).join('');
    return `<div class="issue-clarify-question"><b data-i18n-skip>${i+1}. ${escapeHTML(q.question)}</b><div class="issue-clarify-options">${options}</div><input class="issue-clarify-other" data-question="${i}" placeholder="其他：自己填写" value="${escapeHTML(picked?.other||'')}"></div>`;
  }).join('');
}
function captureIssueClarifyDraft(host){
  if(!host?.querySelectorAll)return null;
  const active=document.activeElement;
  const others=[...host.querySelectorAll('.issue-clarify-other')];
  const questions=[...host.querySelectorAll('.issue-clarify-question')].map(row=>({
    text:row.querySelector('b')?.textContent||'',
    selected:[...row.querySelectorAll('.issue-clarify-option')].map(b=>b.classList.contains('selected')),
    other:row.querySelector('.issue-clarify-other')?.value||''
  }));
  const extra=host.querySelector('#issueClarifyInput');
  if(!questions.length&&!extra)return null;
  let focus=null;
  if(active&&host.contains?.(active)){
    const sel=typeof active.selectionStart==='number'?{start:active.selectionStart,end:active.selectionEnd}:null;
    if(active.id==='issueClarifyInput')focus={kind:'extra',sel};
    else if(active.classList?.contains('issue-clarify-other'))focus={kind:'other',index:others.indexOf(active),sel};
  }
  return {questions,extra:extra?.value||'',focus,scroll:host.scrollTop||0};
}
function restoreIssueClarifySelection(el,sel){
  if(!el||!sel||typeof el.setSelectionRange!=='function')return;
  try{el.setSelectionRange(sel.start,sel.end)}catch{}
}
function restoreIssueClarifyDraft(host,draft){
  if(!host||!draft)return;
  const rows=[...host.querySelectorAll('.issue-clarify-question')];
  const same=rows.length===draft.questions.length&&rows.every((row,i)=>(row.querySelector('b')?.textContent||'')===draft.questions[i].text);
  if(!same)return;
  rows.forEach((row,i)=>{
    const saved=draft.questions[i];
    [...row.querySelectorAll('.issue-clarify-option')].forEach((b,j)=>b.classList.toggle('selected',!!saved.selected[j]));
    const other=row.querySelector('.issue-clarify-other');
    if(other)other.value=saved.other||'';
  });
  const extra=host.querySelector('#issueClarifyInput');
  if(extra)extra.value=draft.extra||'';
  if(host.scrollTop!=null)host.scrollTop=draft.scroll||0;
  if(draft.focus?.kind==='extra'&&extra){
    extra.focus?.();
    restoreIssueClarifySelection(extra,draft.focus.sel);
  }else if(draft.focus?.kind==='other'){
    const input=host.querySelectorAll('.issue-clarify-other')[draft.focus.index];
    if(input){input.focus?.();restoreIssueClarifySelection(input,draft.focus.sel)}
  }
}
// Leaf keys remain stable for approvals, retries and links from the issue list.
function syncIssueDetailNavigation(){
  const leaf=state.issueDetailTab||'overview';
  const group=Array.from($$('#issueDetailSections [data-section]')).find(row=>
    Array.from(row.querySelectorAll('[data-dtab]')).some(b=>b.dataset.dtab===leaf));
  const section=group?.dataset.section||(leaf==='clarify'?'conversations':leaf);
  $$('#issueDetailSections [data-section]').forEach(row=>{row.hidden=row!==group});
  $$('#issueDetailTabs [data-dtab], #issueDetailSections [data-dtab]').forEach(button=>{
    const active=button.dataset.dtab===(button.closest('#issueDetailTabs')?section:leaf);
    button.classList.toggle('active',active);
    if(button.closest('#issueDetailTabs')){
      button.id='issueTab-'+button.dataset.dtab;
      button.setAttribute('aria-selected',String(active));
      button.tabIndex=active?0:-1;
      if(active)$('#issueDetailBody').setAttribute('aria-labelledby',button.id);
    }else button.setAttribute('aria-pressed',String(active));
    button.setAttribute('aria-controls','issueDetailBody');
  });
}
function bindIssueDetailNavigation(){
  const tabs=$('#issueDetailTabs');
  tabs.onkeydown=event=>{
    if(event.altKey||event.ctrlKey||event.metaKey||event.shiftKey)return;
    const buttons=Array.from(tabs.querySelectorAll('[role="tab"]'));
    const index=buttons.indexOf(event.target);
    if(index<0)return;
    const n=buttons.length;
    let next;
    switch(event.key){
      case 'ArrowLeft': next=(index+n-1)%n;break;
      case 'ArrowRight': next=(index+1)%n;break;
      case 'Home': next=0;break;
      case 'End': next=n-1;break;
      default: return;
    }
    event.preventDefault();
    buttons[next].click();
    buttons[next].focus();
  };
  $$('#issueDetailTabs [data-dtab], #issueDetailSections [data-dtab]').forEach(button=>{
    button.onclick=()=>{
      const tab=button.dataset.dtab;
      if(tab===state.issueDetailTab)return;
      state.issueDetailTab=tab;
      $('#issueDetailBody').scrollTop=0;
      if(state.issueDetailData)renderIssueDetailTab();
      else syncIssueDetailNavigation();
    };
  });
}
function renderIssueDetailTab(){
  const data=state.issueDetailData;const host=$('#issueDetailBody');if(!data||!host)return;
  const issue=data.issue;if(!issue){host.innerHTML='<div class="detail-empty">未找到该需求</div>';renderedIssueClarifyKey='';return}
  const project=(state.data.projects||[]).find(p=>p.id===issue.projectId);
  $('#issueDetailKey').textContent=issueKeyLabel(issue);
  $('#issueDetailTitle').textContent=issue.title||'';
  $('#issueDetailSubtitle').textContent=`${project?.name||'—'} · ${issuePriorityLabel(issue.priority)} · ${issueStatusText(issue)} · 更新于 ${new Date(issue.updatedAt).toLocaleString()}`;
  // 答案只存在输入框里。问题没变时跳过重绘，避免轮询和运行推送把正在填的内容清掉。
  const clarifyKey=state.issueDetailTab==='clarify'?issueClarifyViewKey(issue,project):'';
  if(clarifyKey&&clarifyKey===renderedIssueClarifyKey&&host.querySelector?.('.clarify-workspace'))return;
  const clarifyDraft=clarifyKey?captureIssueClarifyDraft(host):null;
  const managing=host.querySelector('.issue-manage[open]')!=null;
  const inspecting=host.querySelector('.issue-diagnostics[open]')!=null;
  const expandedOperations=new Set(Array.from(host.querySelectorAll('details[data-issue-operation][open]'),el=>el.dataset.issueOperation));
  syncIssueDetailNavigation();
  const panes={
    __proto__:null,
    conversations:()=>'<div class="detail-empty">正在加载关联会话…</div>',
    overview:()=>overviewPane(issue,data),
    operations:()=>operationsPane(issue),
    clarify:()=>clarifyPane(issue,project),
    sop:()=>sopPane(issue,data),
    artifacts:()=>artifactsPane(data),
    delivery:()=>deliveryPane(issue,data),
    acceptance:()=>acceptancePane(issue,data),
    activity:()=>activityPane(issue,data)
  };
  host.innerHTML=panes[state.issueDetailTab]?.()||'<div class="detail-empty">暂无内容</div>';
  if(managing)host.querySelector('.issue-manage')?.setAttribute('open','');
  if(inspecting)host.querySelector('.issue-diagnostics')?.setAttribute('open','');
  if(data.runUnavailable){
    host.querySelectorAll('[data-dispatch-issue],[data-retrigger-issue],[data-rerun-from-here],[data-no-sop-run],[data-plan-issue]').forEach(button=>{
      button.disabled=true;
      button.title=lfT('请先重新加载运行进度','Reload run progress first');
    });
  }
  if(!issueProjectWritable(issue.projectId)){
    const writes=['edit-issue','delete-issue','close-issue','reopen-issue','pause-run','resume-run',
      'dispatch-issue','retrigger-issue','rerun-from-here','pass-node','no-sop-bind','no-sop-run',
      'push-tapd','resync-tapd','sop-assignee','start-clarify','stop-clarify','reclarify','retry-clarify','continue-clarify'];
    host.querySelectorAll(writes.map(name=>'[data-'+name+']').join(',')).forEach(control=>{
      control.disabled=true;
      control.title=lfT('此项目仅可查看','Read-only access to this project');
    });
  }
  host.querySelectorAll('details[data-issue-operation]').forEach(el=>{el.open=expandedOperations.has(el.dataset.issueOperation)});
  const commentForm=host.querySelector('[data-issue-comment]');
  if(commentForm){
    const input=commentForm.elements.body;
    input.oninput=()=>issueCommentDrafts.set(issue.id,input.value);
    commentForm.onsubmit=event=>{event.preventDefault();void submitIssueComment(issue.id,commentForm)};
  }
  if(state.issueDetailTab==='conversations')void renderIssueConversations(issue,host);
  if(state.issueDetailTab==='overview')bindIssueOverviewAssets(issue,data,host);
  if(state.issueDetailTab==='clarify'&&typeof enhanceMarkdownHtmlBlocks==='function')enhanceMarkdownHtmlBlocks(host);
  if(state.issueDetailTab==='artifacts'){
    host.querySelectorAll('[data-select-run-proto]').forEach(btn=>{
      btn.onclick=()=>{
        state.issueRunProtoIndex=Number(btn.dataset.selectRunProto)||0;
        renderIssueDetailTab();
      };
    });
    if(host.querySelector('[data-select-proto],[data-expand-issue-att]'))bindIssueOverviewAssets(issue,data,host);
  }
  renderedIssueClarifyKey=clarifyKey;
  host.querySelectorAll('[data-edit-issue]').forEach(b=>b.onclick=()=>{
    const scrollTop=host.scrollTop;
    closeIssueDrawer();
    openIssue(issue);
    rememberIssueEditReturn(issue.id,scrollTop);
  });
  host.querySelectorAll('[data-open-squad]').forEach(b=>b.onclick=()=>{
    if(issue.projectId===state.projectFilter)location.hash='#/workspace/squad/'+encodeURIComponent(issue.id);
  });
  host.querySelectorAll('[data-tracker-push]').forEach(b=>b.onclick=()=>openTrackerUI(issue.source,issue));
  host.querySelectorAll('[data-plan-issue]').forEach(b=>b.onclick=()=>openIssuePlanner(issue));
  host.querySelectorAll('[data-dispatch-issue]').forEach(b=>b.onclick=()=>triggerIssue(b.dataset.dispatchIssue,b.dataset.workflow));
  host.querySelectorAll('[data-breakdown-issue]').forEach(b=>b.onclick=()=>openIssueDetail(b.dataset.breakdownIssue,'overview'));
  host.querySelectorAll('[data-retrigger-issue]').forEach(b=>b.onclick=()=>retriggerIssue(b.dataset.retriggerIssue,b.dataset.workflow));
  host.querySelectorAll('[data-chat-issue]').forEach(b=>b.onclick=()=>openIssueInChatById(b.dataset.chatIssue));
  const noSOPWorkflow=()=>host.querySelector('[data-no-sop-workflow]')?.value||'';
  host.querySelectorAll('[data-no-sop-bind]').forEach(b=>b.onclick=()=>addIssueSOP(b.dataset.noSopBind,noSOPWorkflow()));
  host.querySelectorAll('[data-no-sop-run]').forEach(b=>b.onclick=()=>triggerIssue(b.dataset.noSopRun,noSOPWorkflow()));
  host.querySelectorAll('[data-rerun-from-here]').forEach(b=>b.onclick=()=>openRerunFromNode((b.dataset.run&&(state.data.runs||[]).find(r=>r.id===b.dataset.run))||data.run,b.dataset.rerunFromHere));
  host.querySelectorAll('[data-toggle-sop-row]').forEach(el=>el.onclick=e=>{
    if(e.target.closest('button,a,select,input,.user-combobox'))return;
    const id=el.dataset.toggleSopRow;
    state.issueSOPOpen=state.issueSOPOpen===id?'':id;
    renderIssueDetailTab();
  });
  bindUserSearches(host);
  host.querySelectorAll('[data-sop-assignee] input[type="hidden"]').forEach(input=>input.onchange=()=>setIssueSOPOwner(issue.id, input.closest('[data-sop-assignee]').dataset.sopAssignee, Number(input.value)||0));
  host.querySelectorAll('[data-push-tapd]').forEach(b=>b.onclick=()=>pushIssueToTAPDFromDetail(b.dataset.pushTapd));
  host.querySelectorAll('[data-resync-tapd]').forEach(b=>b.onclick=()=>resyncTAPDIssueById(b.dataset.resyncTapd));
  host.querySelectorAll('[data-reopen-issue]').forEach(b=>b.onclick=()=>reopenDeliveredIssue(b.dataset.reopenIssue));
  host.querySelectorAll('[data-delete-issue]').forEach(b=>b.onclick=()=>deleteIssueById(b.dataset.deleteIssue||issue.id));
  bindIssueDeletionContext(host);
  host.querySelectorAll('[data-close-issue]').forEach(b=>b.onclick=()=>closeIssueById(b.dataset.closeIssue||issue.id));
  host.querySelectorAll('[data-resume-run]').forEach(b=>b.onclick=()=>resumeRun(b.dataset.resumeRun,b));
  host.querySelectorAll('[data-pause-run]').forEach(b=>b.onclick=()=>pauseRun(b.dataset.pauseRun));
  host.querySelectorAll('[data-open-run]').forEach(b=>b.onclick=e=>{e.stopPropagation();openRunFromId(b.dataset.openRun,{forceRuns:true})});
  host.querySelectorAll('[data-open-logs]').forEach(b=>b.onclick=()=>openRunFromId(b.dataset.openLogs,{forceRuns:true}));
  host.querySelectorAll('[data-rerun-from-here]').forEach(b=>b.onclick=()=>openRerunFromNode(cachedRun(b.dataset.run),b.dataset.rerunFromHere));
  host.querySelectorAll('[data-export-logs]').forEach(b=>b.onclick=()=>downloadRunLogs(b.dataset.exportLogs));
  host.querySelectorAll('[data-artifact]').forEach(b=>b.onclick=()=>previewArtifact(data.run,b.dataset.artifact,b));
  host.querySelectorAll('[data-view-clarify]').forEach(b=>b.onclick=()=>{setIssueClarifyTab();renderIssueDetailTab()});
  host.querySelectorAll('[data-start-clarify]').forEach(b=>b.onclick=()=>openIssueClarification(true));
  host.querySelectorAll('[data-continue-clarify]').forEach(b=>b.onclick=()=>{
    const current=state.issueDetailData?.issue;
    if(current?.clarification?.lastError){retryIssueClarifyTurn();return;}
    sendIssueClarification();
  });
  host.querySelectorAll('[data-stop-clarify]').forEach(b=>b.onclick=()=>stopIssueClarification(issue.id));
  host.querySelectorAll('[data-retry-clarify]').forEach(b=>b.onclick=()=>retryIssueClarificationWriteBack());
  host.querySelectorAll('[data-retry-clarify-turn]').forEach(b=>b.onclick=()=>retryIssueClarifyTurn());
  host.querySelectorAll('[data-reclarify]').forEach(b=>b.onclick=()=>openIssueClarification(false,true));
  host.querySelectorAll('.issue-clarify-option').forEach(b=>b.onclick=()=>{
    if(b.dataset.multi==='true'){
      b.classList.toggle('selected');
    }else{
      const wasSelected=b.classList.contains('selected');
      b.parentElement.querySelectorAll('.issue-clarify-option').forEach(x=>x.classList.remove('selected'));
      if(!wasSelected)b.classList.add('selected');
    }
  });
  host.querySelectorAll('[data-clarify-model]').forEach(picker=>bindClarifyModelPicker(picker,issue));
  bindWaitingActions(host,data.run?[data.run]:[]);
  if(state.issueDetailTab==='clarify'&&issueClarifying(issue.id))restoreIssueClarifyThinking(issue.id);
  if(clarifyDraft)restoreIssueClarifyDraft(host,clarifyDraft);
}
function drawerFact(label,value,title){return `<div class="detail-fact"><span>${label}</span><b title="${escapeHTML(title||value||'')}">${value===''||value==null?'—':value}</b></div>`}
function clarificationOverviewCard(issue){
  const c=issue.clarification||{},source=issue.source==='gongfeng'?'工蜂':issue.source==='tapd'?'TAPD':'LoopForge';
  if(issueClarifying(issue.id)||c.status==='analyzing'){
    return `<div class="clarify-overview"><span>…</span><div><b>${lfT('澄清正在后台分析','Clarification is running in the background')}</b><small>${lfT('关闭网页也不会中断，点查看可回到分析过程','Closing this page will not interrupt it. Click View to follow the progress.')}</small></div><button class="button ghost small" data-start-clarify>${lfT('查看','View')}</button></div>`;
  }
  if(c.status==='ready'&&c.summary){
    const failed=c.writeBackStatus==='failed';
    const pending=c.writeBackStatus==='pending';
    const cls=failed||pending?'failed':'ready';
    const title=failed?'澄清已完成，写回失败':pending?'澄清已完成，待确认写回':`已澄清 · ${c.writeBackStatus==='succeeded'?`已写回 ${source}`:'结论已保存'}`;
    return `<div class="clarify-overview ${cls}"><span>${failed||pending?'!':'✓'}</span><div><b>${title}</b><small>${escapeHTML((c.summary||'').slice(0,120))}${c.summary&&c.summary.length>120?'…':''}</small></div><button class="button ghost small" data-start-clarify>查看</button></div>`;
  }
  if(c.status==='in_progress'){
    return `<div class="clarify-overview"><span>…</span><div><b>澄清尚未完成</b><small>继续回答关键问题，进度已经保存；不影响直接触发 LOOP</small></div><button class="button ghost small" data-start-clarify>继续</button></div>`;
  }
  // New questions belong in the associated chat. Preserve pending and historical work.
  return c.history?.length||c.questions?.length?
    '<button type="button" class="button ghost small" data-view-clarify>'+lfT('查看历史问答','View earlier questions')+'</button>':'';
}
function setIssueClarifyTab(){
  state.issueDetailTab='clarify';
  syncIssueDetailNavigation();
}
const CLARIFY_AUTO_PROMPTS=[
  ['请先检查这张工作项的描述和相关代码，告诉我还缺哪些关键信息。',"Review the work item's description and relevant code, then identify the key information still missing."],
  ['请基于已有澄清结论继续检查，还有哪些重要信息需要补充？','Review the existing clarification and identify any important information still missing.']
];
function clarifyAutoPrompt(index){return lfT(...CLARIFY_AUTO_PROMPTS[index]);}
function isClarifyAutoPrompt(text){return CLARIFY_AUTO_PROMPTS.some(prompt=>prompt.includes(text));}
function clarifyKickoffPending(issue){
  const c=issue?.clarification||{};
  if(c.status==='ready'||c.status==='in_progress')return false;
  return !(c.questions||[]).length;
}
function openIssueClarification(autoStart=false,restart=false){
  const issue=state.issueDetailData?.issue;if(!issue)return;
  setIssueClarifyTab();
  if(issueClarifying(issue.id)&&!restart){
    renderIssueDetailTab();
    restoreIssueClarifyThinking(issue.id);
    attachIssueClarifyStream(issue.id);
    return;
  }
  issue.clarification=issue.clarification||{};
  if(restart||!issue.clarification.status||issue.clarification.status==='needs_user'||issue.clarification.status==='analyzing'){
    if(restart)issue.clarification.questions=[];
  }
  renderIssueDetailTab();
  if(autoStart&&issue.clarification.status==='analyzing')attachIssueClarifyStream(issue.id);
  else if(autoStart&&clarifyKickoffPending(issue))void sendIssueClarification(clarifyAutoPrompt(0));
  else if(restart)void sendIssueClarification(clarifyAutoPrompt(1));
}
function collectIssueClarifyReply(){
  const parts=[];
  $$('.issue-clarify-question').forEach(row=>{
    const question=row.querySelector('b')?.textContent||'';
    const selected=[...row.querySelectorAll('.issue-clarify-option.selected')].map(x=>x.textContent.trim());
    const other=row.querySelector('.issue-clarify-other')?.value.trim();
    const answers=[...selected,...(other?[other]:[])];
    if(answers.length)parts.push(`${question} ${answers.join(lfT('、',', '))}`);
  });
  const extra=$('#issueClarifyInput')?.value.trim();
  if(extra)parts.push(extra);
  return parts.join('\n');
}
function retryIssueClarifyTurn(){
  const issue=state.issueDetailData?.issue;if(!issue)return;
  const last=(issue.clarification?.history||[]).filter(h=>h.role==='user').pop();
  sendIssueClarification(last?.content||clarifyAutoPrompt(0));
}
function issueClarifyThinking(ev,issueId){
  const job=issueId?issueClarifyJobs.get(issueId):null;
  if(job){
    const history=job.thinking;
    if(ev.blockId&&history.at(-1)?.blockId===ev.blockId)history[history.length-1]=ev;
    else history.push(ev);
  }
  const box=$('#issueClarifyThinking');if(!box)return;
  if(issueId&&state.issueDetailData?.issue?.id!==issueId)return;
  const viewport=box.parentElement;
  const follow=viewport.scrollHeight-viewport.clientHeight-viewport.scrollTop<=8;
  appendIssueClarifyThought(box,ev);
  if(follow)viewport.scrollTop=viewport.scrollHeight;
}
function appendIssueClarifyThought(box,ev){
  const last=box.lastElementChild;
  const sameBlock=ev.blockId&&last?.dataset.blockId===String(ev.blockId);
  if(ev.kind!=='tool'&&clarifyThoughtShouldHide(ev.text)){
    if(sameBlock)last.remove();
    return;
  }
  if(sameBlock){
    last.querySelector('.think-text').textContent=ev.text;
    return;
  }
  box.hidden=false;
  const row=document.createElement('div');
  if(ev.blockId)row.dataset.blockId=ev.blockId;
  row.className=`think-row ${ev.kind==='tool'?'think-tool':(ev.kind==='status'?'think-status':'think-idea')}`;
  row.innerHTML=`<span class="think-icon">${ev.kind==='tool'?'🔍':(ev.kind==='status'?'⏳':'💭')}</span><span class="think-text">${escapeHTML(ev.kind==='tool'?`${clarifyToolLabel(ev.tool)}${ev.detail?' · '+ev.detail:''}`:(ev.text||''))}</span>`;
  box.appendChild(row);
}
function restoreIssueClarifyThinking(issueId){
  const job=issueClarifyJobs.get(issueId),box=$('#issueClarifyThinking');
  if(!box)return;
  if(job){
    box.innerHTML='';
    job.thinking.forEach(ev=>appendIssueClarifyThought(box,ev));
    box.parentElement.scrollTop=box.parentElement.scrollHeight;
  }
  const button=$('[data-continue-clarify]'),stop=$('[data-stop-clarify]'),hint=$('#issueClarifyHint');
  if(button){button.disabled=true;button.textContent='分析中…'}
  if(stop)stop.hidden=false;
  if(hint)hint.textContent='正在后台分析，关闭网页也不会中断';
}
function stopIssueClarification(issueId){
  const job=issueClarifyJobs.get(issueId);
  if(job)job.stopping=true;
  api(`/api/issues/${encodeURIComponent(issueId)}/chat-clarify/cancel`,{method:'POST',body:'{}'}).catch(()=>{});
  if(job?.abort)job.abort.abort();
}
async function attachIssueClarifyStream(issueId){
  if(!issueId)return;
  const existing=issueClarifyJobs.get(issueId);
  if(existing?.abort&&!existing.abort.signal.aborted&&existing.attached)return;
  const abort=new AbortController();
  const job={abort,thinking:existing?.thinking||[],attached:true};
  issueClarifyJobs.set(issueId,{...job});
  renderIssues();
  try{
    const resp=await fetch(`/api/issues/${encodeURIComponent(issueId)}/chat-clarify`,{headers:{Accept:'text/event-stream','X-LoopForge-Language':lfLang()},signal:abort.signal});
    if(resp.status===404){
      issueClarifyJobs.delete(issueId);
      return;
    }
    if(!resp.ok){let em=`HTTP ${resp.status}`;try{const d=await resp.json();em=d.error||em}catch{}throw new Error(em)}
    const data=await consumeIssueClarifyStream(resp,issueId);
    await applyIssueClarifyDone(issueId,data);
  }catch(err){
    if(err.name==='AbortError'){
      const current=issueClarifyJobs.get(issueId);
      if(current?.stopping)toast('已停止本轮澄清');
      return;
    }
    toast(`澄清失败：${err.message}`,'err');
    setIssueClarifyLastError(issueId,err.message);
  }finally{
    finishIssueClarifyJob(issueId,abort);
  }
}
function finishIssueClarifyJob(issueId,abort){
  const current=issueClarifyJobs.get(issueId);
  if(current?.abort===abort)issueClarifyJobs.delete(issueId);
  if(state.drawerOpen&&state.issueDetailData?.issue?.id===issueId)renderIssueDetailTab();
  renderIssues();
}
function setIssueClarifyLastError(issueId,message){
  const issue=state.issueDetailData?.issue;
  if(issue?.id!==issueId)return;
  issue.clarification=issue.clarification||{};
  issue.clarification.lastError=message||'';
}
async function applyIssueClarifyDone(issueId,data){
  if(!data||data.error)throw new Error(data?.error||'分析未返回结果');
  let updated=data.issue;
  if(!updated){
    try{const detail=await api(`/api/issues/${encodeURIComponent(issueId)}`);updated=detail.issue}catch{}
  }
  if(updated){
    const idx=(state.data.issues||[]).findIndex(x=>x.id===updated.id);if(idx>=0)state.data.issues[idx]=updated;
    if(state.issueDetailData?.issue?.id===issueId)state.issueDetailData.issue=updated;
  }
  if(state.drawerOpen&&state.issueDetailData?.issue?.id===issueId)renderIssueDetailTab();
  else{
    renderIssues();
    if($('#dashboardView')?.classList.contains('active'))renderDashboard();
  }
  const result=parseClarifyPayload(data);
  if(result.ready){
    const wb=updated?.clarification?.writeBackStatus;
    if(wb==='pending')toast('澄清完成，请确认结论后再写回原单','ok');
    else if(wb==='succeeded')toast('澄清完成，已写回原单','ok');
    else toast('澄清完成，结论已保存','ok');
  }
  else toast('澄清已更新，可以回来继续补充','ok');
}
async function consumeIssueClarifyStream(resp,issueId){
  const reader=resp.body.getReader(),decoder=new TextDecoder();let buffer='',done=null;
  const dispatch=(event,dataStr)=>{let payload={};try{payload=JSON.parse(dataStr)}catch{}if(event==='thought')issueClarifyThinking(payload,issueId);else if(event==='done')done=payload;else if(event==='error')done={error:payload.error||'分析失败'}};
  for(;;){
    const next=await reader.read();if(next.done)break;
    buffer+=decoder.decode(next.value,{stream:true});let idx;
    while((idx=buffer.indexOf('\n\n'))>=0){const chunk=buffer.slice(0,idx);buffer=buffer.slice(idx+2);let event='message',data='';chunk.split('\n').forEach(line=>{if(line.startsWith('event:'))event=line.slice(6).trim();else if(line.startsWith('data:'))data+=line.slice(5).trim()});if(data)dispatch(event,data)}
  }
  return done||{error:'分析未返回结果'};
}
async function sendIssueClarification(initialMessage=''){
  const issue=state.issueDetailData?.issue;if(!issue)return;
  const issueId=issue.id;
  if(issueClarifyJobs.has(issueId)&&issueClarifyJobs.get(issueId)?.attached)return toast(lfT('澄清正在后台进行','Clarification is already running in the background'));
  if(issue.clarification?.status==='analyzing'&&!initialMessage){
    attachIssueClarifyStream(issueId);
    return;
  }
  const picker=$('#issueDetailBody [data-clarify-model]');
  await picker?.modelPickerReady;
  if(state.issueDetailData?.issue?.id!==issueId||issueClarifyJobs.get(issueId)?.attached)return;
  if(picker&&!picker.isConnected&&(!initialMessage||!state.drawerOpen||state.issueDetailTab!=='clarify'))return;
  const model=picker?.querySelector('[data-feature-model]')?.value||undefined;
  if(!model&&!initialMessage)return toast('暂无可选模型，请检查个人配置中的执行器');
  const msg=initialMessage||collectIssueClarifyReply();
  if(!msg)return toast('请先选择或填写答案');
  const c=issue.clarification||(issue.clarification={});
  rememberSubmittedClarifyDraft(issue,msg);
  c.lastError='';
  const prev=c.history||[];
  const last=prev[prev.length-1];
  const history=(last&&last.role==='user'&&last.content===msg)?prev.slice():[...prev,{role:'user',content:msg}];
  c.status='analyzing';
  c.history=history;
  const idxSeed=(state.data.issues||[]).findIndex(x=>x.id===issueId);if(idxSeed>=0)state.data.issues[idxSeed].clarification=c;
  const abort=new AbortController();
  issueClarifyJobs.set(issueId,{abort,thinking:[],attached:true});
  renderIssueDetailTab();
  renderIssues();
  try{
    const resp=await fetch(`/api/issues/${encodeURIComponent(issueId)}/chat-clarify`,{method:'POST',headers:{'Content-Type':'application/json','Accept':'text/event-stream','X-LoopForge-Language':lfLang()},body:JSON.stringify({message:msg,history,model}),signal:abort.signal});
    if(!resp.ok){let em=`HTTP ${resp.status}`;try{const d=await resp.json();em=d.error||em}catch{}throw new Error(em)}
    const data=(resp.headers.get('Content-Type')||'').includes('text/event-stream')?await consumeIssueClarifyStream(resp,issueId):await resp.json();
    await applyIssueClarifyDone(issueId,data);
  }catch(err){
    if(c.status==='analyzing')c.status=(c.questions||[]).length?'in_progress':'needs_user';
    if(err.name==='AbortError'){
      const current=issueClarifyJobs.get(issueId);
      if(current?.stopping)toast('已停止本轮澄清');
      return;
    }
    toast(`澄清失败：${err.message}`,'err');
    setIssueClarifyLastError(issueId,err.message);
  }finally{
    finishIssueClarifyJob(issueId,abort);
  }
}
async function retryIssueClarificationWriteBack(){
  const issue=state.issueDetailData?.issue;if(!issue)return;
  try{
    const updated=await api(`/api/issues/${encodeURIComponent(issue.id)}/clarification`,{method:'POST',body:JSON.stringify({ready:true,retry:true})});
    state.issueDetailData.issue=updated;
    const idx=(state.data.issues||[]).findIndex(x=>x.id===updated.id);
    if(idx>=0)state.data.issues[idx]=updated;
    invalidateIssueSnapshots();
    renderIssueDetailTab();
    renderIssues();
    toast(updated.clarification?.writeBackStatus==='succeeded'?'已写回原单评论，现在可以触发需求了！':updated.clarification?.writeBackStatus==='pending'?'结论已保存，尚未写回原单':`写回仍未成功：${updated.clarification?.writeBackError||'未知错误'}`,updated.clarification?.writeBackStatus==='succeeded'?'ok':'err');
  }catch(e){toast(e.message,'err')}
}
async function closeIssueById(issueId){
  const issue=(state.data.issues||[]).find(i=>i.id===issueId);
  if(!issue)return toast('未找到需求单');
  if(issueManuallyClosed(issue)||issueTrackerClosed(issue))return toast('该需求单已处于关闭状态');
  if(!issueCanClose(issue))return toast(lfT('需求正在澄清或执行 LOOP，请先停止后再关闭','Stop clarification or the active LOOP before closing this requirement'),'err');
  const ok=await afConfirm({
    title:lfT('手动关闭需求','Close requirement'),
    message:lfT(`确定手动关闭需求「${issue.title||issue.id}」？关闭后可在状态里筛「已关闭」。`,`Close requirement “${issue.title||issue.id}”? You can still view it under the Closed status filter.`),
    messageData:true,
    confirmText:lfT('确认关闭','Close')
  });
  if(!ok)return;
  try{
    const updated=await api(`/api/issues/${encodeURIComponent(issueId)}/close`,{method:'POST'});
    const idx=(state.data.issues||[]).findIndex(i=>i.id===issueId);
    if(idx>=0)state.data.issues[idx]=updated;
    invalidateIssueSnapshots();
    if(state.issueDetailData?.issue?.id===issueId){
      state.issueDetailData.issue=updated;
      renderIssueDetailTab();
    }
    renderIssues();
    toast('需求已关闭','ok');
  }catch(err){
    toast(err.message,'err');
  }
}
async function resyncTAPDIssueById(issueId){
  const issue=(state.data.issues||[]).find(i=>i.id===issueId)||state.issueDetailData?.issue;
  if(!issue)return toast('未找到需求单');
  if(issue.source!=='tapd'||!issue.externalRef?.externalId)return toast('仅 TAPD 来源的需求支持重新同步');
  try{
    const updated=await api(`/api/issues/${encodeURIComponent(issueId)}/resync-tapd`,{method:'POST'});
    const idx=(state.data.issues||[]).findIndex(i=>i.id===issueId);
    if(idx>=0)state.data.issues[idx]=updated;
    invalidateIssueSnapshots();
    if(state.issueDetailData?.issue?.id===issueId){
      state.issueDetailData.issue=updated;
      renderIssueDetailTab();
    }
    renderIssues();
    toast('已从 TAPD 同步最新内容','ok');
  }catch(err){
    toast(err.message,'err');
  }
}
function issueProgressActionsHTML(issue,run,{includeIssueActions=false}={}){
  const writable=issueProjectWritable(issue.projectId);
  const workflowActions=[],logActions=[],issueActions=[];
  if(run){
    const runId=escapeHTML(run.id);
    if(writable&&!gongfengIssueClosed(issue)&&!run.pauseRequested)workflowActions.push(refreshRunSOPButtonHTML(run));
    if(writable&&!issueExecutionBlocked(issue)){
      if(run.status==='failed')workflowActions.push(triggerSOPButton(issue,{ghost:true,text:'整条 LOOP 从头触发'}));
    }
    logActions.push(`<button class="button ghost small" data-open-logs="${runId}">查看运行与日志</button>`);
    logActions.push(`<button class="button ghost small" data-export-logs="${runId}">导出全部 Worker 日志</button>`);
  }
  if(includeIssueActions&&writable){
    if(isConnectedTracker(issue)&&issue.externalRef)issueActions.push(`<button class="button ghost small" data-tracker-push>${lfT('预览回写','Preview update to')} ${issueSourceLabel(issue)}</button>`);
    if(!issueManuallyClosed(issue))issueActions.push('<button class="button ghost small" data-edit-issue>编辑需求</button>');
    if(issueCanPushTAPD(issue))issueActions.push(`<button class="button ghost small" data-push-tapd="${escapeHTML(issue.id)}">同步到 TAPD</button>`);
    if(issueCanClose(issue)&&issue.status!=='done'&&!issueManuallyClosed(issue)&&!issueTrackerClosed(issue)&&!deliveryLocked(issue))issueActions.push(`<button class="button ghost small" data-close-issue="${escapeHTML(issue.id)}">关闭需求</button>`);
    issueActions.push(issueDeleteControlHTML(issue));
    if(issue.source==='tapd'&&issue.externalRef?.externalId)issueActions.push(`<button class="button ghost small" data-resync-tapd="${escapeHTML(issue.id)}">从 TAPD 同步</button>`);
  }
  if(includeIssueActions&&issue.externalRef?.externalUrl)issueActions.push(`<a class="button ghost small" href="${escapeHTML(safeURL(issue.externalRef.externalUrl))}" target="_blank" rel="noopener noreferrer">打开外部链接 ↗</a>`);
  const group=(title,items)=>items.some(Boolean)?`<div class="issue-action-group"><span>${title}</span><div class="issue-action-group-buttons">${items.filter(Boolean).join('')}</div></div>`:'';
  const manage=issueActions.some(Boolean)?`<details class="issue-manage"><summary>${lfT('需求管理','Manage requirement')}</summary><div class="issue-action-group-buttons">${issueActions.filter(Boolean).join('')}</div></details>`:'';
  const diagnostics=logActions.length?'<details class="issue-diagnostics"><summary>'+
    lfT('运行与日志','Run and logs')+'</summary><div class="issue-action-group-buttons">'+logActions.join('')+'</div></details>':'';
  const groups=[group('流程处理',workflowActions),diagnostics,manage].filter(Boolean);
  return groups.length?`<div class="issue-action-groups">${groups.join('')}</div>`:'';
}
// 还没有任务和运行时，不能把它写成「直接运行」（从流程设计器或 API 直接启动的运行）。
function issueTriggerLabel(issue,data,convo){
  if(convo)return '对话工作区';
  if(data.task||data.run)return taskTriggerInfo(data.task).label;
  return issueWithoutSOP(issue)?'对话处理':'尚未触发';
}
function bindIssueOverviewAssets(issue,data,host){
  host.querySelector('[data-review-results]')?.addEventListener('click',e=>{
    const target=e.currentTarget.dataset.reviewResults;
    const button=$('#issueDetailSections [data-dtab="'+target+'"]');
    button?.click();
    button?.focus();
  });
  if(typeof enhanceMarkdownHtmlBlocks==='function')enhanceMarkdownHtmlBlocks(host);
  const attachments=Array.isArray(data.attachments)?data.attachments:[];
  const allImages=[
    ...(data.images||[]).map(img=>({kind:'image',name:img.name||'需求图片',url:`/api/issues/${encodeURIComponent(issue.id)}/images/${encodeURIComponent(img.id)}`,downloadUrl:`/api/issues/${encodeURIComponent(issue.id)}/images/${encodeURIComponent(img.id)}`})),
    ...attachments.filter(a=>a.kind==='image').map(att=>({kind:'image',name:att.name||'需求图片',size:att.size,url:issueAttachmentURL(issue.id,att.id),downloadUrl:issueAttachmentURL(issue.id,att.id,{download:'1'})})),
  ];
  host.querySelectorAll('[data-preview-issue-img]').forEach(btn=>{
    btn.onclick=()=>{
      const item=allImages[Number(btn.dataset.previewIssueImg)];
      if(item)openReqAssetPreview(item);
    };
  });
  host.querySelectorAll('[data-select-proto]').forEach(btn=>{
    btn.onclick=()=>{
      state.issueProtoIndex=Number(btn.dataset.selectProto)||0;
      renderIssueDetailTab();
    };
  });
  host.querySelectorAll('[data-expand-issue-att]').forEach(btn=>{
    btn.onclick=()=>{
      const att=attachments.find(a=>a.id===btn.dataset.expandIssueAtt);
      if(!att)return;
      openReqAssetPreview({
        kind:att.kind,
        name:att.name,
        size:att.size,
        url:att.kind==='image'?issueAttachmentURL(issue.id,att.id):'',
        previewUrl:att.kind==='html'?issueAttachmentURL(issue.id,att.id,{preview:'1'}):'',
        textUrl:issueAttachmentURL(issue.id,att.id,{preview:'1'}),
        downloadUrl:issueAttachmentURL(issue.id,att.id,{download:'1'}),
      });
    };
  });
  host.querySelectorAll('[data-delete-issue-att]').forEach(btn=>{
    btn.onclick=async e=>{
      e.stopPropagation();
      const attId=btn.dataset.deleteIssueAtt;
      const att=attachments.find(a=>a.id===attId);
      const ok=await afConfirm({title:'移除需求附件',message:`确定移除「${att?.name||'该附件'}」吗？`,confirmText:'移除',danger:true});
      if(!ok)return;
      try{
        await api(`/api/issues/${encodeURIComponent(issue.id)}/attachments/${encodeURIComponent(attId)}`,{method:'DELETE'});
        data.attachments=attachments.filter(a=>a.id!==attId);
        renderIssueDetailTab();
        toast('已移除附件','ok');
      }catch(err){toast(err.message,'err')}
    };
  });
  const uploadFiles=async files=>{
    const {accepted,error}=validateReqAttachmentAddition(attachments,files);
    if(error)toast(error,'err');
    if(!accepted.length)return;
    const form=new FormData();
    accepted.forEach(item=>form.append('attachments',item.file,item.name||item.file.name||'attachment'));
    await trackIssueAttachmentUpload(issue.id,(async()=>{
      try{
        const added=await api(`/api/issues/${encodeURIComponent(issue.id)}/attachments`,{method:'POST',body:form});
        data.attachments=[...(data.attachments||[]),...(added||[])];
        renderIssueDetailTab();
        toast(`已上传 ${(added||[]).length} 个附件`,'ok');
        return true;
      }catch(err){
        toast(err.message,'err');
        return false;
      }finally{
        accepted.forEach(item=>{if(item.url)URL.revokeObjectURL(item.url)});
      }
    })());
  };
  const fileInput=host.querySelector('#issueDrawerFileInput');
  host.querySelector('[data-drawer-add-att]')?.addEventListener('click',()=>fileInput?.click());
  fileInput?.addEventListener('change',e=>{
    const files=Array.from(e.target.files||[]);
    e.target.value='';
    if(files.length)void uploadFiles(files);
  });
  host.querySelector('[data-drawer-add-html]')?.addEventListener('click',()=>{
    openHtmlPrototypeComposer(file=>void uploadFiles([file]));
  });
}
function overviewPane(issue,data){
  const project=(state.data.projects||[]).find(p=>p.id===issue.projectId),workflow=(state.data.workflows||[]).find(w=>w.id===(issue.workflowId||project?.workflowId)),repos=issueBoundRepositories(issue,project);
  // 对话工作区不是 LOOP 运行：不提供运行、日志和 LOOP 操作入口。
  const convo=conversationWorkspaceIssue(issue,data.run);
  const run=convo?null:data.run,out=issueOutcome(issue),stage=issueCurrentStage(issue),task=data.task;
  const waitingId=run&&waitingNodeId(run);
  const isRunning=(run&&['queued','running','waiting'].includes(run.status))||(task&&['queued','dispatched','running'].includes(task.status));
  let actions='';
  if(convo)actions=conversationSessionButton(issue,data)+deliveryMRButtons(issue)+reopenDeliveredButton(issue,{cls:'button ghost small'});
  else if(issueCanReopen(issue)||deliveryLocked(issue))actions=reopenDeliveredButton(issue)+deliveryMRButtons(issue);
  else if(out.key==='waiting'&&run&&waitingId&&!gongfengIssueClosed(issue))actions=pausedPanelApplies(run)?pausedRunPanelHTML(run):humanDecisionPanelHTML(run.id,waitingId,run.nodes?.[waitingId],run.workflowSnapshot?.nodes?.find(n=>n.id===waitingId),run.workflowSnapshot?.nodes||[]);
  else if(run?.status==='failed')actions=issueExecutionBlocked(issue)?triggerSOPButton(issue):failedResumePanelHTML(run);
  else if(normalizeRunStatus(run?.status)==='cancelled')actions=triggerSOPButton(issue);
  else if(canRetriggerIssue(issue,run))actions=retriggerButton(issue,run,{ghost:run?.status==='succeeded'});
  else if(!isRunning&&out.key!=='active'&&out.key!=='closed')actions=triggerSOPButton(issue);
  if(run?.status==='running')actions+=`<button class="button ghost small" data-pause-run="${escapeHTML(run.id)}">暂停运行</button>`;
  if(run?.status==='succeeded'){
    const hasArtifacts=!!run.artifacts?.length;
    const label=hasArtifacts?lfT('查看交付物','View artifacts'):lfT('查看验收记录','View acceptance');
    actions=`<button type="button" class="button primary small" data-review-results="${hasArtifacts?'artifacts':'acceptance'}">${label}</button>`+actions;
  }
  // Finished work keeps the planner in the delivery pane.
  if(run?.status!=='succeeded'&&typeof issuePlannerEntry==='function')actions+=issuePlannerEntry(issue,data);
  if(issue.id&&issue.projectId&&state.projectFilter===issue.projectId)actions+='<button type="button" class="button ghost small" data-open-squad>'+lfT('小队群聊','Squad chat')+'</button>';
  actions+=issueProgressActionsHTML(issue,run,{includeIssueActions:true});

  const ch=convo?conversationHeadState(issue):null;
  const actionRegion=`<div class="issue-outcome-actions" role="group" aria-label="${lfT('需求操作','Requirement actions')}">${actions}</div>`;
  const banner=ch?`<div class="issue-outcome conv-outcome ${escapeHTML(ch.tone)}"><span class="conv-outcome-kicker">对话交付</span><b>${escapeHTML(ch.label)}</b><p>${escapeHTML(ch.hint||'')}</p>${actionRegion}</div>`
    :`<div class="issue-outcome ${out.key}"><b>${escapeHTML(out.title)}</b><p>${escapeHTML(out.body)}</p>${actionRegion}</div>`;
  const owner=issueAssigneeName(issue)||'未指定';
  const shortOwner=owner.replace(/^(.+?)\s*[(（]\1[)）]$/,'$1');
  const facts=`<h3>${lfT('需求信息','Requirement information')}</h3><div class="detail-grid">${drawerFact('责任人',escapeHTML(shortOwner),owner)}${drawerFact('优先级',issuePriorityLabel(issue.priority))}${drawerFact('来源',issueSourceLabel(issue))}${metricsIssueSource(issue)==='local'?drawerFact(lfT('统计关联 TAPD','TAPD reporting link'),escapeHTML(issue.tapdId||lfT('未绑定（仍参与统计）','Unbound (still counted)'))):''}${drawerFact('触发方式',escapeHTML(issueTriggerLabel(issue,data,convo)))}${drawerFact('关联 LOOP',convo?lfT('无 · 对话里直接改代码','None · edit directly in chat'):(issueWithoutSOP(issue)?'不使用 LOOP':escapeHTML(workflow?.name||run?.workflowSnapshot?.name||'未关联')))}${drawerFact('代码仓库',escapeHTML(repos.map(r=>r.name).join(lfT('、',', '))||'未绑定'))}${convo?drawerFact('工作分支',escapeHTML(conversationWorkBranchNames(issue,data)||'—')):drawerFact('继续开发分支',escapeHTML(storedIssueWorkBranch(issue)||lfT('自动新建','Create a new branch')))}</div>`;
  const description=issue.description?`<div class="markdown-body">${renderRequirementMarkdown(issue.description)}</div>`:'';
  const attachments=Array.isArray(data.attachments)?data.attachments:[];
  const legacyImages=(data.images||[]).map(image=>({
    id:image.id,
    name:image.name||'需求图片',
    url:`/api/issues/${encodeURIComponent(issue.id)}/images/${encodeURIComponent(image.id)}`,
    downloadUrl:`/api/issues/${encodeURIComponent(issue.id)}/images/${encodeURIComponent(image.id)}`,
    isAttachment:false,
  }));
  const attachmentImages=attachments.filter(a=>a.kind==='image').map(att=>({
    id:att.id,
    name:att.name||'需求图片',
    size:att.size,
    url:issueAttachmentURL(issue.id,att.id),
    downloadUrl:issueAttachmentURL(issue.id,att.id,{download:'1'}),
    isAttachment:true,
  }));
  const allImages=[...legacyImages,...attachmentImages];
  const imagesHTML=allImages.map((img,idx)=>{
    const name=escapeHTML(img.name);
    // The description container is translated by exact match only, so these
    // labels carrying a file name have to translate the phrase themselves.
    const del=img.isAttachment?`<button type="button" class="issue-att-del-chip" data-delete-issue-att="${escapeHTML(img.id)}" aria-label="${lfT(`删除图片 ${name}`,`Delete image ${name}`)}">×</button>`:'';
    return `<li class="issue-desc-img-item"><button type="button" class="issue-desc-img-btn" data-preview-issue-img="${idx}" aria-label="${lfT(`预览图片 ${name}`,`Preview image ${name}`)}"><img src="${escapeHTML(img.url)}" alt="${name}" loading="lazy"></button>${del}</li>`;
  }).join('');
  const gallery=imagesHTML?`<ul class="issue-description-images" aria-label="需求图片">${imagesHTML}</ul>`:'';

  const htmlProtos=attachments.filter(a=>a.kind==='html');
  let htmlProtoSection='';
  if(htmlProtos.length){
    const activeIdx=Math.min(Math.max(Number(state.issueProtoIndex)||0,0),htmlProtos.length-1);
    const active=htmlProtos[activeIdx];
    const previewUrl=issueAttachmentURL(issue.id,active.id,{preview:'1'});
    const downloadUrl=issueAttachmentURL(issue.id,active.id,{download:'1'});
    const tabs=htmlProtos.length>1?`<div class="issue-proto-tabs">${htmlProtos.map((p,i)=>`<button type="button" class="button quiet small${i===activeIdx?' is-active':''}" data-select-proto="${i}">${escapeHTML(p.name)}</button>`).join('')}</div>`:'';
    htmlProtoSection=`<section class="issue-proto-section" aria-label="HTML 原型">
      <div class="issue-proto-head">
        <div class="issue-proto-title">
          <span class="req-asset-kind-pill" data-kind="html">HTML 原型</span>
          <b>${escapeHTML(active.name)}</b>
          <span class="req-asset-size">${formatAttachmentSize(active.size)}</span>
        </div>
        <div class="issue-proto-actions">
          <button type="button" class="button ghost small" data-expand-issue-att="${escapeHTML(active.id)}">${lfT('放大预览','Enlarge preview')}</button>
          <a class="button ghost small" href="${escapeHTML(downloadUrl)}" download="${escapeHTML(active.name)}">下载</a>
          <button type="button" class="button ghost small" data-delete-issue-att="${escapeHTML(active.id)}">删除</button>
        </div>
      </div>
      ${tabs}
      <div class="issue-proto-frame-wrap">
        <iframe class="issue-proto-frame" title="${escapeHTML(active.name)}" sandbox="allow-scripts allow-forms" referrerpolicy="no-referrer" src="${escapeHTML(previewUrl)}"></iframe>
      </div>
    </section>`;
  }

  const docAndFileAtts=attachments.filter(a=>a.kind!=='image'&&a.kind!=='html');
  const attRows=docAndFileAtts.map(att=>{
    const name=escapeHTML(att.name);
    const badge=escapeHTML(reqAttachmentBadgeText(att.name,att.kind));
    const canPreview=att.kind==='markdown'||isTextPreviewableAttachment(att.name,att.kind);
    const downloadUrl=issueAttachmentURL(issue.id,att.id,{download:'1'});
    return `<li class="issue-att-row">
      <span class="req-asset-kind-pill" data-kind="${escapeHTML(att.kind)}">${badge}</span>
      <span class="issue-att-row-name" title="${name}">${name}</span>
      <span class="req-asset-size">${formatAttachmentSize(att.size)}</span>
      <div class="issue-att-row-actions">
        ${canPreview?`<button type="button" class="button ghost small" data-expand-issue-att="${escapeHTML(att.id)}">预览</button>`:''}
        <a class="button ghost small" href="${escapeHTML(downloadUrl)}" download="${name}">下载</a>
        <button type="button" class="button ghost small" data-delete-issue-att="${escapeHTML(att.id)}">删除</button>
      </div>
    </li>`;
  }).join('');
  const attachmentsBox=`<section class="issue-attachments-section" aria-label="需求附件">
    <div class="issue-att-sec-head">
      <span>${lfT('需求材料','Attachments')}${attachments.length?lfT(`（${attachments.length}）`,` (${attachments.length})`):''}</span>
      <div class="issue-att-sec-btns">
        <input type="file" id="issueDrawerFileInput" multiple hidden>
        <button type="button" class="button ghost small" data-drawer-add-att>上传附件 / 图片</button>
        <button type="button" class="button ghost small" data-drawer-add-html>添加 HTML 原型</button>
      </div>
    </div>
    ${attRows?`<ul class="issue-att-list">${attRows}</ul>`:''}
  </section>`;

  const content=description||gallery?`<div class="detail-desc issue-description">${description}${gallery}</div>`:'';
  return `<div class="detail-section">${banner}${content}${facts}${issueBreakdownSection(issue)}${htmlProtoSection}${attachmentsBox}${clarificationOverviewCard(issue)}</div>`;
}
// The parent, children and prerequisites of a requirement, each one click
// away, with what still blocks it.
function issueBreakdownSection(issue){
  const all=state.data.issues||[];
  const parent=issue.parentId&&all.find(x=>x.id===issue.parentId&&x.projectId===issue.projectId);
  const children=issueChildren(issue);
  const deps=(issue.dependsOn||[]).map(id=>all.find(x=>x.id===id&&x.projectId===issue.projectId)).filter(Boolean);
  if(!parent&&!children.length&&!deps.length)return'';
  const item=x=>{
    const done=issueStatusCompleted(x),tone=done?'success':x.status==='cancelled'?'neutral':'warn';
    return `<li><button type="button" class="issue-breakdown-link" data-breakdown-issue="${escapeHTML(x.id)}"><span class="issue-breakdown-key">${escapeHTML(issueKeyLabel(x))}</span><span class="issue-breakdown-title" data-i18n-skip>${escapeHTML(x.title||'')}</span></button><span class="hui-badge" data-tone="${tone}"><span class="hui-badge-label">${escapeHTML(issueStatusLabel(x.status||'backlog'))}</span></span></li>`;
  };
  const group=(title,list)=>list.length?`<div class="issue-breakdown-group"><span>${title}</span><ul>${list.map(item).join('')}</ul></div>`:'';
  const finished=children.filter(c=>issueStatusCompleted(c)||c.status==='cancelled').length;
  const reason=issuePrerequisiteBlockReason(issue);
  const note=reason?`<p class="issue-breakdown-note is-blocked">${escapeHTML(reason)}${issue.autoDispatch?escapeHTML(lfT('。全部完成后自动启动 LOOP','. The LOOP starts automatically once they finish')):''}</p>`
    :(children.length||deps.length)?`<p class="issue-breakdown-note">${escapeHTML(issue.autoDispatch&&!latestIssueTask(issue)?lfT('前置需求已全部完成，平台会自动启动 LOOP','All prerequisites finished; the platform starts the LOOP automatically'):lfT('前置需求已全部完成，可以启动 LOOP','All prerequisites finished; the LOOP can start'))}</p>`:'';
  return `<h3 class="issue-breakdown-head">${lfT('需求拆解','Requirement breakdown')}</h3><div class="issue-breakdown">${parent?group(lfT('父需求','Parent requirement'),[parent]):''}${group(lfT(`子需求（已完成 ${finished}/${children.length}）`,`Child requirements (${finished}/${children.length} finished)`),children)}${group(lfT('前置需求（必须先完成）','Prerequisites (must finish first)'),deps)}${note}</div>`;
}
function clarifyHistoryHTML(c){
  const rows=[];
  (c.history||[]).forEach(msg=>{
    const content=(msg.content||'').trim();
    if(!content)return;
    if(msg.role==='assistant'){
      let parsed={};try{parsed=JSON.parse(content)}catch{}
      const questions=(parsed.questions||[]).map(q=>`<li>${escapeHTML(q.question||'')}</li>`).join('');
      if(questions)rows.push(`<div class="clarify-turn ai"><span>问</span><ul>${questions}</ul></div>`);
    }else if(!isClarifyAutoPrompt(content)){
      rows.push(`<div class="clarify-turn me"><span>答</span><p>${escapeHTML(content)}</p></div>`);
    }
  });
  if(!rows.length)return'';
  return `<details class="clarify-history"><summary>澄清过程（${rows.length} 条）</summary><div class="clarify-turns">${rows.join('')}</div></details>`;
}
function clarifyPane(issue,project){
  const chatOnly=issueWithoutSOP(issue);
  const c=recoverClarifyView(issue.clarification||{}),source=issue.source==='gongfeng'?'工蜂 Issue':issue.source==='tapd'?'TAPD 需求':'工作项';
  if(c.status==='ready'&&submittedClarifyDraft?.issueId===issue.id)submittedClarifyDraft=null;
  const writeBack=c.writeBackStatus==='succeeded'?`已写回 ${source}`:c.writeBackStatus==='failed'?'写回失败':c.writeBackStatus==='skipped'?'仅保存到 LoopForge':'';
  if(c.status==='ready'&&c.summary){
    const pending=c.writeBackStatus==='pending'&&(issue.source==='tapd'||issue.source==='gongfeng')&&issue.externalRef;
    const retry=c.writeBackStatus==='failed'?`<button class="button primary small" data-retry-clarify>重试写回原单</button>`:'';
    const confirm=pending?`<button class="button primary small" data-retry-clarify>确认写回原单（追加评论）</button>`:'';
    const external=issue.externalRef?.externalUrl?`<a class="button ghost small" href="${escapeHTML(safeURL(issue.externalRef.externalUrl))}" target="_blank" rel="noopener noreferrer">打开原单 ↗</a>`:'';
    const trigger=!pending&&!issueExecutionBlocked(issue)?triggerSOPButton(issue,{text:'触发需求'}):'';
    const blockedHint=!pending&&issueExecutionBlocked(issue)?(issueTrackerClosed(issue)&&!issueManuallyClosed(issue)?closedTrackerHint(issue):deliveredHint(issue)):'';
    const stepGuide=pending?`<div class="clarify-next-step-callout"><div class="clarify-step-badge active"><span class="step-num">1</span><span>确认写回原单（追加评论）</span></div><span class="clarify-step-arrow">➔</span><div class="clarify-step-badge"><span class="step-num">2</span><span>${chatOnly?'去对话处理':'触发需求执行 LOOP'}</span></div></div>`:'';
    const head=pending
      ?`<div class="clarify-ready-head"><span class="clarify-check warn">!</span><div><b>请确认澄清结论并写回原单</b><small>${chatOnly?lfT('确认后，结论会作为评论追加到原单。','Confirm to add the conclusion as a comment on the original issue.'):'结论已追加到平台说明。确认写回原单（追加评论）后，即可开始触发需求执行 LOOP（不会修改原单描述）'}</small></div></div>${stepGuide}`
      :`<div class="clarify-ready-head"><span class="clarify-check">✓</span><div><b>澄清已完成${c.writeBackStatus==='succeeded'?` · 已写回 ${source} 评论`:''}</b><small class="${c.writeBackStatus==='failed'?'danger':''}">${escapeHTML(writeBack||'结论已保存到平台说明')}${chatOnly?'':'，可直接触发需求执行 LOOP'}</small></div></div>`;
    const actionTip=chatOnly?'':pending
      ?`<div class="clarify-action-hint">确认写回原单（追加评论）后，即可开始触发需求</div>`
      :(trigger?`<div class="clarify-action-hint ok">可直接点击「触发需求」开始执行</div>`:'');
    return `<div class="clarify-workspace">${head}${clarifyVisibleSummary(c.summary)?`<div class="clarify-summary markdown-body">${renderRequirementMarkdown(clarifyVisibleSummary(c.summary))}</div>`:''}${c.writeBackError?`<div class="clarify-error">${escapeHTML(c.writeBackError)}</div>`:''}${clarifyHistoryHTML(c)}<div class="clarify-actions">${confirm}${trigger}${blockedHint}${retry}${external}<button class="button ghost small" data-reclarify>再问一轮</button>${actionTip}</div></div>`;
  }
  const questions=c.questions||[];
  const analyzing=issueClarifying(issue.id);
  const saved=clarifyAnswerDraft(issue);
  const questionHTML=analyzing?'':clarifyQuestionCardsHTML(questions,saved);
  const submittedHTML=analyzing?clarifySubmittedHTML(saved?.reply):'';
  if(c.status!=='in_progress'&&!analyzing){
    const intro=`<div class="clarify-orb">?</div><h3>描述不够清楚？一起问明白</h3><p>${chatOnly?lfT('分析师会根据这张需求和项目代码提出需要确认的问题。','The analyst uses this issue and project code to identify questions that need a decision.'):'可选步骤。分析师只围绕这张单本身，结合本项目代码问清阻塞开工的细节；不澄清也可以直接触发 LOOP。'}</p>`;
    return `<div class="clarify-workspace clarify-empty">${intro}<div class="clarify-start-row">${clarifyModelPickerHTML(false)}<button class="button primary" data-start-clarify>${lfT('开始澄清','Start clarification')}</button></div></div>`;
  }
  const lastError=(!analyzing&&c.lastError)?`<div class="clarify-error req-clarify-retry"><span>${escapeHTML(c.lastError)}</span><button type="button" class="button primary small" data-retry-clarify-turn>重新分析</button></div>`:'';
  const rounds=(c.history||[]).filter(m=>m.role==='assistant').length;
  // Own text node so the sentence matches an English entry; a trailing count does not.
  const roundNote=(!analyzing&&!c.lastError)?`已澄清 ${rounds||0} 轮。`:'';
  const nextHint=analyzing?'正在后台分析，关闭详情不会中断':(c.lastError?'上次分析未完成，可重新分析':chatOnly?lfT('回答后点「继续澄清」查看结论。','Answer the questions and select Continue clarification to see the conclusion.'):'回答后点「继续澄清」。分析师确认够用后会给出结论；也可以随时直接触发 LOOP。');
  const composerInput=analyzing?'':`<textarea id="issueClarifyInput" rows="3" placeholder="${questions.length?'点选上面的答案，或补充说明':'补充你认为重要的信息'}">${escapeHTML(saved?.extra||'')}</textarea>`;
  const [issueZh,issueEn]=issue.source==='gongfeng'?[' Issue','issue']:['需求','requirement'];
  const clarifyHeading=analyzing?lfT(`正在分析这张${issueZh}`,`Analyzing this ${issueEn}`):lfT(`继续完善这张${issueZh}`,`Continue refining this ${issueEn}`);
  const intro=`<div class="clarify-intro"><span>AI</span><div><b>${clarifyHeading}</b><small>${analyzing?'关闭详情不会中断，再打开可继续看过程':'每轮只问最关键的 1–3 个问题，只围绕这张单本身'}</small></div>${clarifyModelPickerHTML(analyzing)}</div>`;
  const transcript=`${clarifyVisibleSummary(c.summary)?`<div class="clarify-summary compact markdown-body">${renderRequirementMarkdown(clarifyVisibleSummary(c.summary))}</div>`:''}${clarifyHistoryHTML(c)}${submittedHTML}${questionHTML}${lastError}<div id="issueClarifyThinking" class="req-thinking-stream" hidden></div>`;
  const composer=`<div class="issue-clarify-composer">${composerInput}<div><span id="issueClarifyHint">${nextHint}${roundNote?` <span>${roundNote}</span>`:''}</span><span><button class="button ghost small" data-stop-clarify ${analyzing?'':'hidden'}>停止</button> <button class="button primary small" data-continue-clarify${analyzing?' disabled':''}>${analyzing?'分析中…':(c.lastError?'重新分析':'继续澄清')}</button></span></div></div>`;
  return `<div class="clarify-workspace${analyzing?' clarify-analyzing':''}">${intro}<div class="clarify-transcript">${transcript}</div>${composer}</div>`;
}
function latestClarifyParsed(c){
  const rows=[...(c?.history||[])].reverse();
  for(const msg of rows){
    if(msg.role!=='assistant')continue;
    try{
      const parsed=JSON.parse(msg.content||'');
      if(parsed&&typeof parsed==='object'&&(parsed.questions||parsed.ready))return parsed;
    }catch{}
  }
  return null;
}
function clarifyVisibleSummary(s){
  const t=String(s||'').trim();
  if(!t)return '';
  const proto=clarifyExtractProtocol(t);
  if(proto&&( 'mcpCalls' in proto||'suggestedTitle' in proto||('summary' in proto&&'questions' in proto))){
    const head=t.charAt(0)==='{'||t.charAt(0)==='['?'':t.slice(0,t.indexOf('{')).trim();
    if(head&&!clarifyThoughtShouldHide(head))return head;
    const inner=String(proto.summary||'').trim();
    return inner&&!clarifyThoughtShouldHide(inner)?inner:'';
  }
  if(clarifyThoughtShouldHide(t))return '';
  return t;
}
function clarifyExtractProtocol(s){
  let t=String(s||'').trim();
  if(!t)return null;
  t=t.replace(/^```json\s*/i,'').replace(/^```\s*/,'').replace(/\s*```$/,'');
  const start=t.indexOf('{'),end=t.lastIndexOf('}');
  if(start<0||end<=start)return null;
  try{
    const m=JSON.parse(t.slice(start,end+1));
    return m&&typeof m==='object'?m:null;
  }catch{return null}
}
function recoverClarifyView(src){
  const c={...(src||{})};
  const proto=clarifyExtractProtocol(c.summary);
  if(proto){
    if(!(c.questions||[]).length&&Array.isArray(proto.questions)){
      c.questions=normalizeClarifyParsed(proto).questions;
    }
    c.summary=clarifyVisibleSummary(c.summary);
  }
  return c;
}
function clarifyThoughtShouldHide(s){
  let t=String(s||'').trim();
  if(!t)return false;
  t=t.replace(/^```json\s*/i,'').replace(/^```\s*/,'').replace(/\s*```$/,'');
  if(t.charAt(0)==='{'||t.charAt(0)==='[')return true;
  if(/"questions"\s*:/.test(t)&&(/"summary"\s*:/.test(t)||/"mcpCalls"\s*:/.test(t)))return true;
  const start=t.indexOf('{'),end=t.lastIndexOf('}');
  if(start<0||end<=start)return false;
  try{
    const m=JSON.parse(t.slice(start,end+1));
    if(!m||typeof m!=='object')return false;
    return 'mcpCalls' in m||'suggestedTitle' in m||('summary' in m&&'questions' in m);
  }catch{return false}
}
function plannedSOPNodes(lane,wf){
  if(lane?.stages?.length)return lane.stages;
  return (wf?.nodes||[]).map(n=>({nodeId:n.id,name:n.name||n.id,status:'pending'}));
}
// 对话需求的「打开会话」：对有权限的项目成员都显示（非创建者只读打开），会话删除后置灰。
function conversationSessionButton(issue,data){
  const conv=data?.requirement?.conversation;
  const id=String(conv?.sessionId||issue.conversationSessionId||'').trim();
  if(!id)return '';
  if(conv?.sessionId&&conv.available===false)return '<button type="button" class="button ghost small" disabled title="创建这个需求的对话已删除">对话已删除</button>';
  return `<a class="button primary small" href="${escapeHTML(issueConversationURL(issue,id))}" target="_blank" rel="noopener" title="不是你创建的对话以只读方式打开">打开会话 ↗</a>`;
}
// 需求快照没加载到时，从运行列表里的对话工作区取仓库与工作分支。
function conversationWorkspaceBranches(issue){
  const seen=new Set(),out=[];
  (state.data.runs||[]).filter(r=>r.kind==='workspace'&&r.executionContext?.issueId===issue.id).forEach(r=>{
    (r.repositories?.length?r.repositories:(r.repository?.name?[r.repository]:[])).forEach(rc=>{
      const key=`${rc.name}\u0000${rc.workBranch||''}`;
      if(!rc.name||seen.has(key))return;
      seen.add(key);out.push({repository:rc.name,webUrl:rc.webUrl,baseBranch:rc.baseBranch,workBranch:rc.workBranch});
    });
  });
  return out;
}
function conversationBranchList(issue,data){
  const conv=data?.requirement?.conversation;
  return conv?.branches?.length?conv.branches:conversationWorkspaceBranches(issue);
}
function conversationWorkBranchNames(issue,data){
  return [...new Set(conversationBranchList(issue,data).map(b=>b.workBranch).filter(Boolean))].join('、');
}
// 分支名保留斜杠（与 GitHub、工蜂自己的链接一致），其他字符照常编码。
function gongfengRefPath(ref){return encodeURIComponent(String(ref||'')).replace(/%2F/gi,'/')}
function conversationRepoIsGitHub(webUrl){try{return new URL(String(webUrl||'')).hostname.toLowerCase()==='github.com'}catch{return false}}
function conversationRepoPlatform(webUrl){return conversationRepoIsGitHub(webUrl)?'GitHub':'工蜂'}
// 仓库网页地址 + 分支 → 分支页；有基线分支时链到对比页，直接看这次改了什么。
function gongfengBranchLinks(webUrl,work,base){
  const root=String(webUrl||'').trim().replace(/\.git$/,'').replace(/\/+$/,'');
  if(!root||!work||safeURL(root)==='#')return{tree:'',compare:''};
  const sep=conversationRepoIsGitHub(root)?'':'/-';
  return{tree:`${root}${sep}/tree/${gongfengRefPath(work)}`,compare:base&&base!==work?`${root}${sep}/compare/${gongfengRefPath(base)}...${gongfengRefPath(work)}`:''};
}
const conversationMRBadgeTone={merged:'success',integrated:'success',opened:'info',reopened:'info',closed:'neutral'};
// 对话需求按仓库汇总：工作分支 → 目标分支、PR/MR 与状态放在同一张卡片里，分支和 PR/MR 都能直接跳到代码平台。
function conversationRepoCards(issue,data){
  const branches=conversationBranchList(issue,data);
  const mrs=deliveryMRList(issue);
  const pathOf=url=>{try{return new URL(url).pathname.replace(/^\/+|\/+$/g,'').replace(/\.git$/,'')}catch{return ''}};
  const lower=s=>String(s||'').toLowerCase();
  const cards=branches.map(b=>({name:b.repository||'仓库',path:pathOf(b.webUrl),webUrl:b.webUrl,work:b.workBranch,base:b.baseBranch,mrs:[]}));
  mrs.forEach(mr=>{
    const project=repoPathLabel(mr.project),repo=lower(mr.repository||project.split('/').pop());
    let card=cards.find(c=>(project&&lower(c.path)===lower(project))||lower(c.name)===repo);
    if(!card){card={name:mr.repository||project.split('/').pop()||'仓库',path:project,webUrl:'',work:'',base:'',mrs:[]};cards.push(card)}
    const rootPattern=deliveryMRIsPR(mr)?/^(https?:\/\/.+?)\/pull\/\d+(?:[/?#]|$)/i:/^(https?:\/\/.+?)(?:\/-)?\/merge_requests\/\d+(?:[/?#]|$)/;
    const mrRoot=String(mr.url||'').match(rootPattern)?.[1];
    if(!card.webUrl&&mrRoot)card.webUrl=mrRoot;
    if(!card.path)card.path=project;
    card.mrs.push(mr);
  });
  if(!cards.length)return '<div class="detail-empty compact">工作区记录已清理，没有仓库和分支信息</div>';
  const directPush=String(issue.status||'').toLowerCase()==='in_review';
  const newTab='target="_blank" rel="noopener noreferrer"';
  return `<div class="conv-repos">${cards.map(c=>{
    const mr=c.mrs[c.mrs.length-1],state=String(mr?.state||'').toLowerCase();
    const target=mr?.targetBranch||c.base||'';
    const links=gongfengBranchLinks(c.webUrl,c.work,target);
    const platform=conversationRepoPlatform(c.webUrl),mrWord=platform==='GitHub'?'PR':'MR';
    const root=safeURL(String(c.webUrl||'').trim().replace(/\.git$/,'').replace(/\/+$/,''));
    const ns=c.path&&lower(c.path).endsWith(`/${lower(c.name)}`)?c.path.slice(0,-c.name.length):'';
    const nameHTML=`${ns?`<span>${escapeHTML(ns)}</span>`:''}<b>${escapeHTML(c.name)}</b>`;
    const repoPath=c.path||c.name;
    const name=root&&root!=='#'?`<a class="conv-repo-name" href="${escapeHTML(root)}" ${newTab} title="${escapeHTML(lfT(`在${platform}打开仓库 ${repoPath}`,`Open repository ${repoPath} in ${platform}`))}">${nameHTML}</a>`:`<div class="conv-repo-name">${nameHTML}</div>`;
    const badge=mr?`<span class="hui-badge" data-size="sm" data-tone="${conversationMRBadgeTone[state]||'neutral'}"><span class="hui-badge-label">${mrWord} ${escapeHTML(deliveryMRStateText[state]||'状态未知')}</span></span>`
      :`<span class="hui-badge" data-size="sm" data-tone="${directPush?'info':'muted'}"><span class="hui-badge-label">${directPush?'已直推':`未提交 ${mrWord}`}</span></span>`;
    const work=c.work?(links.tree?`<a class="conv-branch" href="${escapeHTML(safeURL(links.tree))}" ${newTab} data-i18n-data data-i18n-data-attrs="title" title="${escapeHTML(lfT(`在${platform}打开分支 ${c.work}`,`Open branch ${c.work} in ${platform}`))}">${escapeHTML(c.work)}</a>`:`<span class="conv-branch" data-i18n-data>${escapeHTML(c.work)}</span>`):'<span class="conv-branch is-empty">没有工作分支记录</span>';
    const tail=!target?'':target===c.work?'<span class="conv-flow-note">直接提交在这个分支上</span>':`<span class="conv-arrow" aria-hidden="true">→</span><span class="conv-branch is-base" title="目标分支">${escapeHTML(target)}</span>`;
    const flow=`<div class="conv-repo-flow">${work}${tail}</div>`;
    const acts=[
      ...c.mrs.map(m=>{const ref=deliveryMRRef(m),word=deliveryMRWord(m);return `<a class="button ghost small" href="${escapeHTML(safeURL(m.url))}" ${newTab}>${escapeHTML(ref?`${word} ${ref}`:`打开 ${word}`)} ↗</a>`}),
      links.compare?`<a class="button ghost small" href="${escapeHTML(safeURL(links.compare))}" ${newTab} data-i18n-data-attrs="title" title="${escapeHTML(target)}...${escapeHTML(c.work)}">查看改动 ↗</a>`:''
    ].filter(Boolean).join('');
    return `<div class="conv-repo"><div class="conv-repo-head">${name}${badge}</div>${flow}${acts?`<div class="conv-repo-actions">${acts}</div>`:''}</div>`;
  }).join('')}</div>`;
}
// 对话需求的阶段卡片：合入为绿、进行中为蓝；没合入就关闭的保持中性，不当成交付成功。
function conversationHeadState(issue){
  const st=issueCurrentStage(issue);
  if(issueManuallyClosed(issue))return{tone:'',label:'需求已关闭',hint:'需求已在 LoopForge 中手动关闭，需要继续时先重新打开'};
  if(issueExternalReopened(issue))return{tone:'',label:st.label,hint:issueExecutionBlocked(issue)};
  if(issueTrackerClosed(issue)&&!issueMergedDelivery(issue))return{tone:'',label:st.label,hint:'外部工作项已关闭'};
  if(deliveryLocked(issue)){
    const merged=issueMergedDelivery(issue);
    return{tone:merged?'closed':'',label:st.label,hint:st.label==='已合入基线'?'对话提交的 MR 已合入集成分支，尚未进默认分支':merged?'对话提交的 MR 已合入，需求已交付':'需求已结束，需要继续时先重新打开'};
  }
  const c=conversationIssueStage(issue);
  return{tone:c.ended?'':c.key,label:c.label,hint:c.hint};
}
// 对话里直接改代码的需求没有 LOOP 节点，执行进展展示对话交付：阶段、会话入口、各仓库的分支与 MR。
function conversationDeliveryHTML(issue,data){
  const head0=conversationHeadState(issue);
  const actions=[conversationSessionButton(issue,data),reopenDeliveredButton(issue,{cls:'button ghost small'})].join('');
  const head=`<div class="issue-outcome conv-outcome ${escapeHTML(head0.tone)}"><span class="conv-outcome-kicker">对话交付</span><b>${escapeHTML(head0.label)}</b><p>${escapeHTML(head0.hint||'')}</p>${actions?`<div class="issue-outcome-actions">${actions}</div>`:''}</div>`;
  return `<div class="detail-section">${head}</div><div class="detail-section"><h3>代码交付<span class="sub">对话工作区直接改代码，没有 LOOP 运行</span></h3>${conversationRepoCards(issue,data)}</div>`;
}
// 对话需求的代码交付：与执行进展同一套仓库卡片，交付方式指向会话，不链到没有节点的工作区运行。
function deliveryPane(issue,data){
  if(!conversationWorkspaceIssue(issue,data.run))return sopDeliveryPane(issue,data);
  return `<div class="detail-section"><h3>代码仓库与分支<span class="sub">对话工作区检出的仓库</span></h3>${conversationRepoCards(issue,data)}</div><div class="detail-section"><h3>交付方式<span class="sub">在对话工作区里直接改代码，没有 LOOP 运行</span></h3><div class="issue-outcome-actions">${conversationSessionButton(issue,data)||'<span class="muted">没有关联的会话</span>'}</div></div>`;
}
function noSOPPaneHTML(issue){
  const opts=runnableWorkflowOptions(issue.projectId);
  const blocked=issueExecutionBlocked(issue);
  const picker=opts.length
    ?`<div class="no-sop-switch"><select class="select" data-no-sop-workflow aria-label="选择 LOOP">${opts.map(w=>`<option value="${escapeHTML(w.id)}" data-i18n-skip>${escapeHTML(w.name)}</option>`).join('')}</select><button class="button ghost small" data-no-sop-bind="${escapeHTML(issue.id)}">只绑定</button>${blocked?'':`<button class="button ghost small" data-no-sop-run="${escapeHTML(issue.id)}">绑定并触发</button>`}</div>`
    :'<p class="muted">当前项目还没有可运行的 LOOP。</p>';
  return `<div class="detail-section"><div class="issue-outcome conv-outcome"><span class="conv-outcome-kicker">不使用 LOOP</span><b>这条需求不走 LOOP</b><p>在对话里澄清需求、直接改代码；定时任务不会自动认领它。</p><div class="issue-outcome-actions"><button class="button primary small" data-chat-issue="${escapeHTML(issue.id)}">去对话处理</button></div></div></div><div class="detail-section"><h3>改为按 LOOP 交付<span class="sub">绑定后这条需求按 LOOP 跟进，也会参与定时触发</span></h3>${picker}</div>`;
}
function sopPane(issue,data){
  if(conversationWorkspaceIssue(issue,data.run))return conversationDeliveryHTML(issue,data);
  const planner=typeof issuePlannerEntry==='function'?issuePlannerEntry(issue,data):'';
  if(issueWithoutSOP(issue))return planner+noSOPPaneHTML(issue);
  const snap=data.requirement||{};
  const lanes=snap.lanes||clientIssueLanes(issue);
  const overall=snap.overall||{};
  const out=issueOutcome(issue);
  const run=data.run;
  const workflow=(state.data.workflows||[]).find(w=>w.id===(issue.workflowId||defaultSOPForIssue(issue)));
  const waitingId=run&&waitingNodeId(run);
  const nodes=run?.workflowSnapshot?.nodes||workflow?.nodes||[];
  let actions='';
  if(issueCanReopen(issue)||deliveryLocked(issue))actions=reopenDeliveredButton(issue)+deliveryMRButtons(issue);
  else if(out.key==='waiting'&&waitingId&&!gongfengIssueClosed(issue))actions=pausedPanelApplies(run)?pausedRunPanelHTML(run):humanDecisionPanelHTML(run.id,waitingId,run.nodes?.[waitingId],nodes.find(n=>n.id===waitingId),nodes);
  else if(run?.status==='failed')actions=issueExecutionBlocked(issue)?triggerSOPButton(issue):failedResumePanelHTML(run);
  else if(normalizeRunStatus(run?.status)==='cancelled')actions=triggerSOPButton(issue);
  if(run?.status==='running')actions+=`<button class="button ghost small" data-pause-run="${escapeHTML(run.id)}">暂停运行</button>`;
  actions+=planner+issueProgressActionsHTML(issue,run);
  const overallFacts=`<div class="req-overall ${out.key}"><b>${escapeHTML(out.title)}</b><p>整体 ${overall.runCount||0} 次执行 · ${formatTokens(overall.tokens||0)} tokens · 周期 ${overall.cycleDurationMs?duration(overall.cycleDurationMs):'—'}</p>${actions?`<div class="issue-outcome-actions">${actions}</div>`:''}</div>`;
  const bound=lanes.filter(l=>!l.orphan);
  const orphans=lanes.filter(l=>l.orphan);
  const busy=bound.find(l=>['active','waiting','attention'].includes(l.status));
  const openId=state.issueSOPOpen||busy?.workflowId||bound[0]?.workflowId||issue.workflowId||'';
  const cards=bound.map((lane,idx)=>{
    const wf=(state.data.workflows||[]).find(w=>w.id===lane.workflowId);
    const laneRun=lane.latestRunId?(state.data.runs||[]).find(r=>r.id===lane.latestRunId):null;
    const open=openId===lane.workflowId;
    const stageRows=(stages,depth)=>(stages||[]).map(n=>`<div class="node-progress-row${depth?' is-child-stage':''}"${depth?` style="padding-left:${depth*20}px"`:''}><span class="node-name">${depth?'└ ':''}${escapeHTML(n.name||n.nodeId)}</span><div class="node-progress-track"><i style="width:${['succeeded','failed','skipped'].includes(n.status)?100:n.status==='running'||n.status==='waiting_approval'?55:0}%;background:${n.status==='succeeded'?'#34d399':n.status==='failed'?'#f87171':n.status==='waiting_approval'?'#fbbf24':n.status==='running'?'#5b8cff':'#64748b'}"></i></div><span class="status ${n.status}" style="flex-shrink:0">${statusText(n.status)||'未开始'}</span>${n.childRunId?`<button type="button" class="button ghost small" data-open-run="${escapeHTML(n.childRunId)}" title="查看这个子 LOOP 的运行">查看</button>`:''}${!depth&&!issueManuallyClosed(issue)&&!issueTrackerClosed(issue)&&canRerunFromHere(laneRun,n.nodeId)?`<button type="button" class="button ghost small" data-rerun-from-here="${escapeHTML(n.nodeId)}" data-run="${escapeHTML(lane.latestRunId)}">从这里重跑</button>`:''}</div>${stageRows(n.children,depth+1)}`).join('');
    const nodeRows=stageRows(plannedSOPNodes(lane,wf),0);
    const singleSOP=effectiveIssueSOPBindings(issue).length<=1;
    const actionWorkflow=singleSOP&&String(issue.workflowId||'').trim()?issue.workflowId:lane.workflowId;
    const waitingFor=actionWorkflow&&!lane.started&&issuePrerequisiteBlockReason(issue);
    const canStart=actionWorkflow&&!issueExecutionBlocked(issue)&&!clarificationNeedsConfirm(issue)&&!lane.started;
    const canRetriggerLane=actionWorkflow&&lane.started&&!issueManuallyClosed(issue)&&!issueTrackerClosed(issue)&&!clarificationNeedsConfirm(issue);
    const trigger=waitingFor?prerequisiteWaitHint(issue):canStart?`<button class="button primary small" data-dispatch-issue="${escapeHTML(issue.id)}" data-workflow="${escapeHTML(actionWorkflow)}">触发</button>`:(canRetriggerLane?`<button class="button ghost small" data-retrigger-issue="${escapeHTML(issue.id)}" data-workflow="${escapeHTML(actionWorkflow)}">重新触发</button>`:'');
    const ownerName=userDisplay(userById(lane.assigneeUserId||issue.assigneeUserId))||'需求跟进人';
    const hint=lane.started?`${lane.runCount||0} 次 · ${formatTokens(lane.tokens||0)}`:'展开可看节点';
    return `<article class="req-lane-card req-sop-row ${escapeHTML(lane.status||'')} ${open?'is-open':''}" data-toggle-sop-row="${escapeHTML(lane.workflowId||'')}">
      <div class="req-sop-main">
        <span class="req-sop-idx">${idx+1}</span>
        <div class="req-sop-meta"><b>${escapeHTML(lane.label||lane.workflowName||wf?.name||'LOOP')}</b><small>${escapeHTML(sopLaneLabel(lane.lane))} · ${escapeHTML(laneStatusLabel(lane.status))} · ${escapeHTML(ownerName)} · ${escapeHTML(hint)}</small></div>
        <div class="req-sop-acts">${trigger}${lane.latestRunId?`<button class="button ghost small" data-open-run="${escapeHTML(lane.latestRunId)}">查看</button>`:''}</div>
      </div>
      ${open?`<div class="req-sop-detail">${nodeRows||`<div class="detail-empty">${lane.started?'暂无节点':'这条 LOOP 还没有节点'}</div>`}</div>`:''}
    </article>`;
  }).join('');
  const orphanHtml=orphans.length?`<div class="req-orphan">${orphans.map(lane=>`<div class="req-orphan-row"><span>还跑过 ${escapeHTML(lane.label||lane.workflowName||lane.workflowId)} · ${escapeHTML(laneStatusLabel(lane.status))}</span>${lane.latestRunId?`<button class="button ghost small" data-open-run="${escapeHTML(lane.latestRunId)}">查看</button>`:''}</div>`).join('')}</div>`:'';
  if(!bound.length&&!orphans.length&&!workflow){
    return `<div class="detail-section"><div class="req-sop-empty"><p>这条需求还没有可跑的流程。</p>${planner}</div></div>`;
  }
  return `<div class="detail-section">${overallFacts}<div class="req-sop-list">${cards||''}</div>${orphanHtml}</div>`;
}
function issueAttachmentProtoPreviewHTML(issue,attachments){
  const htmlProtos=(attachments||[]).filter(a=>a.kind==='html');
  if(!htmlProtos.length||!issue?.id)return '';
  const activeIdx=Math.min(Math.max(Number(state.issueProtoIndex)||0,0),htmlProtos.length-1);
  const active=htmlProtos[activeIdx];
  const previewUrl=issueAttachmentURL(issue.id,active.id,{preview:'1'});
  const downloadUrl=issueAttachmentURL(issue.id,active.id,{download:'1'});
  const tabs=htmlProtos.length>1?`<div class="issue-proto-tabs">${htmlProtos.map((p,i)=>`<button type="button" class="button quiet small${i===activeIdx?' is-active':''}" data-select-proto="${i}">${escapeHTML(p.name)}</button>`).join('')}</div>`:'';
  return `<section class="issue-proto-section" aria-label="需求 HTML 原型">
    <div class="issue-proto-head">
      <div class="issue-proto-title">
        <span class="req-asset-kind-pill" data-kind="html">HTML 原型</span>
        <b>${escapeHTML(active.name)}</b>
        <span class="req-asset-size">${formatAttachmentSize(active.size)}</span>
      </div>
      <div class="issue-proto-actions">
        <button type="button" class="button ghost small" data-expand-issue-att="${escapeHTML(active.id)}">${lfT('放大预览','Enlarge preview')}</button>
        <a class="button ghost small" href="${escapeHTML(downloadUrl)}" download="${escapeHTML(active.name)}">下载</a>
      </div>
    </div>
    ${tabs}
    <div class="issue-proto-frame-wrap">
      <iframe class="issue-proto-frame" title="${escapeHTML(active.name)}" sandbox="allow-scripts allow-forms" referrerpolicy="no-referrer" src="${escapeHTML(previewUrl)}"></iframe>
    </div>
  </section>`;
}
function artifactsPane(data){
  const run=data.run;
  const issueProtoHTML=issueAttachmentProtoPreviewHTML(data.issue,data.attachments);
  if((!run||!run.artifacts?.length)&&data.issue&&conversationWorkspaceIssue(data.issue,run))return `${issueProtoHTML}<div class="detail-empty">对话需求在会话里直接改代码，不产出 LOOP 节点产物。<br>改动见「代码交付」，过程见会话记录。</div>`;
  if(!run||!run.artifacts?.length)return `${issueProtoHTML}<div class="detail-empty">该需求尚未产生交付物。执行 LOOP 后，节点按产物契约冻结不可变快照。</div>`;
  const grouped=new Map();
  for(const artifact of run.artifacts){
    if(!grouped.has(artifact.nodeId))grouped.set(artifact.nodeId,[]);
    grouped.get(artifact.nodeId).push(artifact);
  }
  const wf=run.workflowSnapshot;
  const runProtoHTML=typeof runHtmlPrototypePreviewHTML==='function'?runHtmlPrototypePreviewHTML(run,run.artifacts,state.issueRunProtoIndex||0,{selectAttr:'data-select-run-proto',showNodeName:true}):'';
  const protoBlock=runProtoHTML?`<div class="detail-section"><h3>交互原型预览<span class="sub">运行交付的 HTML 原型，支持直接交互与放大查看</span></h3>${runProtoHTML}</div>`:(issueProtoHTML?`<div class="detail-section"><h3>需求阶段 HTML 原型<span class="sub">随需求附带的交互原型</span></h3>${issueProtoHTML}</div>`:'');
  const html=[...grouped].map(([nodeId,list])=>`<div class="detail-section"><h3>${escapeHTML(wf?.nodes?.find(n=>n.id===nodeId)?.name||lfT('交付节点','Delivery step'))}</h3>${nodeArtifactsHTML(list,run.nodes?.[nodeId]||{})}</div>`).join('');
  return protoBlock+html+`<div class="detail-section"><h3>运行信息</h3><div class="delivery-run" data-open-run="${escapeHTML(run.id)}"><span class="dot ${run.status}"></span><div style="flex:1;min-width:0"><div class="strong ellipsis">${escapeHTML(run.workflowSnapshot?.name||run.workflowId)}</div><div class="muted" style="font-size:10.5px">${run.id} · ${runDisplayStatus(run)} · ${duration(run.durationMs)}</div></div><button class="button ghost small">查看运行</button></div></div>`;
}
// 多仓库需求按仓库逐组展示；优先用 Run 冻结的仓库上下文（含工作分支），再补需求绑定的仓库。
function deliveryRepositories(issue,run){
  const catalog=state.data.repositories||[],project=(state.data.projects||[]).find(p=>p.id===issue.projectId);
  const frozen=(run?.repositories?.length?run.repositories:(run?.repository?.repositoryId?[run.repository]:[]));
  const ids=[...new Set([...(issue.repositoryIds||[]),issue.repositoryId,...(issue.referenceRepositoryIds||[]),...frozen.map(r=>r.repositoryId)].filter(Boolean))];
  if(!ids.length&&!issue.skipDefaultRepository&&project?.defaultRepositoryId)ids.push(project.defaultRepositoryId);
  return ids.map(id=>{const repo=catalog.find(r=>r.id===id)||{},rc=frozen.find(r=>r.repositoryId===id)||{};return{id,referenceOnly:rc.repositoryId?!!rc.referenceOnly:(issue.referenceRepositoryIds||[]).includes(id),name:repo.name||rc.name||id,project:repo.gongfengProjectId||rc.gongfengProjectId||'',defaultBranch:repo.defaultBranch||rc.defaultBranch||'',baseBranch:rc.baseBranch||repo.defaultBranch||rc.defaultBranch||'',workBranch:rc.workBranch||(ids.length===1?storedIssueWorkBranch(issue):'')||'',webUrl:repo.webUrl||rc.webUrl||''}});
}
function deliveryRepoFacts(issue,repos){
  if(!repos.length)return `<div class="detail-grid">${drawerFact('仓库','未绑定')}</div>`;
  const mrs=deliveryMRList(issue),multi=repos.length>1;
  return repos.map(r=>{
    const mr=!r.referenceOnly&&mrs.find(m=>(m.repositoryId&&m.repositoryId===r.id)||(r.project&&String(m.project||'').toLowerCase()===r.project.toLowerCase()));
    const ref=mr?deliveryMRRef(mr):'';
    const link=(label,url)=>`<div class="detail-fact"><span>${label}</span><b><a href="${escapeHTML(safeURL(url))}" target="_blank" rel="noopener noreferrer">${escapeHTML(url===mr?.url&&ref?ref:'打开')} ↗</a></b></div>`;
    const grid=`<div class="detail-grid">${multi?'':drawerFact('仓库',escapeHTML(r.name))}${drawerFact('仓库路径',escapeHTML(repoPathLabel(r.project)||'—'))}${drawerFact(lfT('配置主分支','Configured default branch'),escapeHTML(r.defaultBranch||'—'))}${drawerFact(lfT('目标主分支','Target base branch'),escapeHTML(r.baseBranch||'—'))}${drawerFact('工作分支',escapeHTML(r.referenceOnly?lfT('仅参考，不建分支','Reference only, no branch'):r.workBranch||lfT('待新建','To be created')))}${mr?link(`交付 ${deliveryMRWord(mr)}`,mr.url):''}${r.webUrl?link('仓库链接',r.webUrl):''}</div>`;
    return multi?`<div class="delivery-repo"><div class="delivery-repo-name">${escapeHTML(r.name)}</div>${grid}</div>`:grid;
  }).join('');
}
// LOOP 需求的代码交付。
function sopDeliveryPane(issue,data){
  const run=data.run,repos=deliveryRepositories(issue,run),frozen=run?.repositories?.length?run.repositories:(run?.repository?.name?[run.repository]:[]);
  const repoFacts=deliveryRepoFacts(issue,repos);
  const frozenBranches=[...new Set(frozen.map(r=>r.baseBranch).filter(Boolean))];
  const ctx=run?.executionContext;
  const statusLabel=run?runDisplayStatus(run):'—';
  const statusBadge=run?`<span class="status ${escapeHTML(runDisplayStatusClass(run))}">${escapeHTML(statusLabel)}</span>`:'—';
  const clarificationInput={
    included:lfT('含本次运行的澄清结论','Includes a clarification conclusion'),
    not_ready:lfT('发起时结论尚未就绪','Conclusion was pending at launch'),
    missing:lfT('发起时没有结论','No conclusion at launch')
  }[ctx?.clarificationInput?.status];
  const runFacts=`<div class="detail-grid">${drawerFact('Run ID',run?run.id.slice(-14):'—')}${drawerFact('Task ID',data.task?data.task.id.slice(-10):'—')}${drawerFact('触发方式',escapeHTML(taskTriggerInfo(data.task).label))}${drawerFact('状态',statusBadge,statusLabel)}${drawerFact('执行仓库',escapeHTML(frozen.map(r=>r.name).filter(Boolean).join(lfT('、',', '))||'—'))}${drawerFact(lfT('冻结目标主分支','Frozen target branch'),escapeHTML(frozenBranches.join(lfT('、',', '))||'—'))}${clarificationInput?drawerFact(lfT('澄清输入','Clarification input'),clarificationInput):''}${drawerFact('Trace ID',ctx?.traceId?ctx.traceId.slice(-14):'—')}</div>`;
  return `<div class="detail-section"><h3>代码仓库与分支${repos.length>1?`<span class="sub">${repos.length} 个仓库</span>`:''}</h3>${repoFacts}</div><div class="detail-section"><h3>交付运行上下文<span class="sub">发起时冻结的仓库与 Trace 关联</span></h3>${run?runFacts+'<div style="margin-top:10px"><button class="button ghost small" data-open-run="'+escapeHTML(run.id)+'">查看运行详情与产物 →</button></div>':'<div class="detail-empty">尚未发起交付运行</div>'}</div>${run?.input?`<div class="detail-section"><h3>任务输入</h3><div class="detail-desc">${escapeHTML(run.input)}</div></div>`:''}`;
}
// Execution order of a LOOP's nodes, same rule as orderNodesByEdges in
// internal/repo/requirement.go: stable topological sort over the edges, array
// order breaks ties, cycles fall back to array order. The editor appends a node
// added in a later LOOP version to the end of the array, so without this a gate
// inserted mid-flow is listed after the last node.
function nodesInExecutionOrder(wf){
  const nodes=wf?.nodes||[],edges=wf?.edges||[];
  if(nodes.length<2||!edges.length||nodes.some(n=>!n?.id))return nodes;
  const known=new Set(nodes.map(n=>n.id)),indegree=new Map(),children=new Map();
  for(const e of edges){
    if(e.source===e.target||!known.has(e.source)||!known.has(e.target))continue;
    indegree.set(e.target,(indegree.get(e.target)||0)+1);
    children.set(e.source,[...(children.get(e.source)||[]),e.target]);
  }
  const placed=new Set(),out=[];
  while(out.length<nodes.length){
    const next=nodes.find(n=>!placed.has(n.id)&&!(indegree.get(n.id)>0));
    if(!next){for(const n of nodes)if(!placed.has(n.id)){out.push(n);placed.add(n.id)}break}
    out.push(next);placed.add(next.id);
    for(const c of children.get(next.id)||[])indegree.set(c,indegree.get(c)-1);
  }
  return out;
}
// An approval node is itself the human gate and runs no commands; only the
// parts that apply are joined, so no row ends in or repeats a bare separator.
function acceptanceGateSummary(g){
  const n=g.commands;
  return [g.isApproval?lfT('人工门禁','Human gate'):lfT(`${n} 项命令`,`${n} ${n===1?'command':'commands'}`),g.manual?lfT('需人工','Needs human'):'',g.rejectTo?lfT('可打回','Can send back'):''].filter(Boolean).join(' · ');
}
function acceptancePane(issue,data){
  const run=data.run;
  if(conversationWorkspaceIssue(issue,run)){
    const mrs=deliveryMRButtons(issue);
    return `<div class="detail-section"><h3>验收方式<span class="sub">对话需求没有 LOOP 验收门禁</span></h3><div class="detail-desc">${mrs?'在 MR 里评审，合入默认分支后需求自动完成。':String(issue.status||'').toLowerCase()==='in_review'?'改动已直推到共享分支，确认没问题后关闭需求即完成验收。':'在对话里提交 MR 后，评审合入即完成验收。'}</div>${mrs?`<div class="issue-outcome-actions">${mrs}</div>`:''}</div>`;
  }
  if(!run)return '<div class="detail-empty">尚未执行，暂无验收信息。</div>';
  const wf=run.workflowSnapshot||(state.data.workflows||[]).find(w=>w.id===run.workflowId);
  const nodes=wf?.nodes||[];
  const gates=nodesInExecutionOrder(wf).map(n=>{const nr=runNodeForDisplay(run,run.nodes?.[n.id]),agent=(state.data.agents||[]).find(a=>a.id===n.agentId),verif=roleGates(agent);const isApproval=n.type==='approval';const manual=verif.some(g=>g.mode==='manual');const commands=verif.filter(g=>g.mode==='command');let verdict='—';
    if(nr.status==='succeeded')verdict=isApproval?'已批准':(commands.length||manual)?'门禁通过':'完成';
    if(nr.status==='skipped'||nr.status==='cancelled')verdict=statusText(nr.status);
    if(nr.status==='waiting_approval')verdict=turnsExhausted(nr)?'等待确认是否重试':(isApproval?'等待人工判断':'等待人工验收');
    if(nr.status==='failed')verdict='门禁失败';
    if(nr.status==='running')verdict='执行中';
    return {name:n.name||n.id,status:nr.status||'pending',verdict,commands:commands.length,manual,isApproval,rejectTo:n.rejectTo,nodeId:n.id,nr,node:n};
  });
  const rows=gates.map(g=>`<div class="node-progress-row"><span class="node-name">${escapeHTML(g.name)}</span><span class="pill">${acceptanceGateSummary(g)}</span><div style="flex:1"></div><span class="status ${g.status}">${escapeHTML(g.verdict)}</span></div>${g.status==='waiting_approval'?humanDecisionPanelHTML(run.id,g.nodeId,g.nr,g.node,nodes):''}`).join('');
  return `<div class="detail-section"><h3>验收门禁<span class="sub">节点自动验证与人工门禁，失败可打回指定节点</span></h3>${rows||'<div class="detail-empty">该流程没有配置验证门禁</div>'}</div>`;
}
function formatActivityTime(ts){
  const d=new Date(ts);
  if(Number.isNaN(d.getTime()))return '—';
  const p=n=>String(n).padStart(2,'0');
  return `${p(d.getMonth()+1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}
function activityEventLabel(type){
  return ({
    'run.started':'开始执行','run.failed':'执行失败','run.succeeded':'执行完成','run.cancelled':'已取消',
    'run.admission_released':'释放运行名额',
    'node.started':'节点开始','node.failed':'节点失败','node.retry':'准备重试','node.succeeded':'节点完成','node.skipped':'节点已跳过','node.passed':'人工通过节点',
    'task.created':'创建任务','workspace.undelivered_changes':'代码未推送'
  }[type]||String(type||'').replace(/^node\./,'节点 · ').replace(/^run\./,'运行 · '));
}
function issueOperationLabel(action){
  return {create:'创建需求',update:'编辑需求',close:'关闭需求',reopen:'重新打开',dispatch:'触发 LOOP'}[action]||action||'操作';
}
// 聊天 Bot 发起的操作：actor 仍是执行所用的平台账号，这里补出是哪个 IM 用户发起的。
// 渠道报了显示名就用名字，没报（企业微信、飞书只给 ID）就用 ID，后面的平台账号本身带真名。
function issueOperationOrigin(op){
  const sender=(op?.actorSender||'').trim();
  if(!sender)return '';
  const channel={wecom:lfT('企业微信','WeCom'),feishu:lfT('飞书','Feishu'),dingtalk:lfT('钉钉','DingTalk')}[op.actorChannel]||op.actorChannel||'聊天';
  const named=(op.actorSenderName||'').trim();
  return `${channel} ${named?`${named}（${sender}）`:sender}`;
}
function issueOperationKey(op){return `${op.at}:${op.action}`}
function issueOperationEntries(issue){
  const stored=(issue?.operations||[]).map(op=>({
    id:issueOperationKey(op),
    t:new Date(op.at).getTime(),
    action:op.action||'',
    actor:op.actor||'',
    origin:issueOperationOrigin(op),
    label:issueOperationLabel(op.action),
    detail:op.detail||'',
    changes:Array.isArray(op.changes)?op.changes:[]
  })).filter(op=>!Number.isNaN(op.t));
  const inferred=[];
  if(issue?.createdAt&&!stored.some(op=>op.action==='create')){
    inferred.push({t:new Date(issue.createdAt).getTime(),action:'create',actor:'',origin:'',label:'创建需求',detail:'按创建时间补记'});
  }
  if(issueManuallyClosed(issue)&&issue.deliveryUpdatedAt&&!stored.some(op=>op.action==='close')){
    inferred.push({t:new Date(issue.deliveryUpdatedAt).getTime(),action:'close',actor:'',origin:'',label:'关闭需求',detail:'手动关闭'});
  }
  return stored.concat(inferred).filter(op=>!Number.isNaN(op.t)).sort((a,b)=>b.t-a.t);
}
function operationsPane(issue){
  const rows=issueOperationEntries(issue).map(e=>{
    const who=e.origin?(e.actor?lfT(`${e.origin}（平台账号 ${e.actor}）`,`${e.origin} (account ${e.actor})`):e.origin):e.actor;
    if(e.action==='update'&&(e.changes.length||e.detail)){
      const fields=e.changes.map(change=>change.field);
      const changes=e.changes.map(change=>`<div class="issue-audit-field"><b>${escapeHTML(change.field)}</b><div class="issue-audit-values">
        <div><small>${lfT('修改前','Before')}</small><pre data-i18n-skip>${escapeHTML(change.before||lfT('（空）','(Empty)'))}</pre></div>
        <div><small>${lfT('修改后','After')}</small><pre data-i18n-skip>${escapeHTML(change.after||lfT('（空）','(Empty)'))}</pre></div>
      </div>${change.truncated?`<small>${lfT('仅保留变更处的部分内容。','An excerpt around the change was recorded.')}</small>`:''}</div>`).join('');
      const contents=changes||`<p>${lfT('这条历史记录保存的是变更摘要。','This earlier entry contains a change summary.')}</p><p class="issue-operation-detail" data-i18n-skip>${escapeHTML(e.detail)}</p>`;
      return `<div class="activity-row"><time>${formatActivityTime(e.t)}</time><b>${escapeHTML(e.label)}</b><div>${who?`<p>${escapeHTML(who)}</p>`:''}
        <details class="issue-audit-changes" data-issue-operation="${escapeHTML(e.id)}"><summary>${lfT('查看变更','View changes')}${fields.length?` · <span data-i18n-skip>${escapeHTML(fields.join(lfT('、',', ')))}</span>`:''}</summary>${contents}</details></div></div>`;
    }
    const detail=[who,e.detail].filter(Boolean).join(' · ');
    return `<div class="activity-row"><time>${formatActivityTime(e.t)}</time><b>${escapeHTML(e.label)}</b><p class="issue-operation-detail">${escapeHTML(detail||'—')}</p></div>`;
  }).join('');
  return `<div class="detail-section"><h3>操作日志<span class="sub">关闭、重新打开、编辑和触发都会记在这里；聊天发起的操作会标明 IM 用户</span></h3>${rows?`<div class="activity-list">${rows}</div>`:'<div class="detail-empty compact">还没有操作记录</div>'}</div>`;
}
function issueDiscussionWritable(issue){
  if(!state.authRequired||isPlatformAdmin())return true;
  const userId=Number(state.currentUser?.id)||0;
  const project=(state.data.projects||[]).find(item=>item.id===issue.projectId);
  if(!userId||state.currentUser?.isGuest||!project)return false;
  const members=project.members||[];
  return (!Number(project.ownerId)&&!members.length)||Number(project.ownerId)===userId||members.some(member=>Number(member.userId)===userId&&projectMemberRole(member.role)!=='viewer');
}
async function submitIssueComment(id,form){
  if(issueCommentSubmissions.has(id))return;
  const input=form.elements.body,body=input.value.trim(),button=form.querySelector('[type="submit"]'),status=form.querySelector('[role="status"]');
  if(!body){status.textContent=lfT('请填写评论。','Enter a comment.');input.focus();return}
  issueCommentSubmissions.add(id);
  input.readOnly=true;button.disabled=true;status.textContent='';
  const url=`/api/issues/${encodeURIComponent(id)}`;
  try{
    const result=await api(`${url}/comments`,{method:'POST',body:JSON.stringify({body})});
    issueCommentDrafts.delete(id);
    input.value='';
    const data=state.issueDetailData;
    if(data?.issue?.id!==id||!state.drawerOpen)return;
    if(result?.comment)data.comments=[...(data.comments||[]).filter(comment=>comment.id!==result.comment.id),result.comment];
    else{
      const detail=await api(url,{silent:true});
      if(data!==state.issueDetailData||!state.drawerOpen)return;
      data.comments=detail.comments||[];
    }
    issueCommentSubmissions.delete(id);
    if(state.issueDetailTab==='activity')renderIssueDetailTab();
    $('#issueDetailBody [data-issue-comment] textarea')?.focus();
  }catch(error){
    if(form.isConnected)status.textContent=error.message;
    else toast(error.message,'err');
  }finally{
    issueCommentSubmissions.delete(id);
    input.readOnly=false;button.disabled=false;
    const current=state.issueDetailData?.issue?.id===id?$('#issueDetailBody [data-issue-comment]'):null;
    if(current&&current!==form){current.elements.body.readOnly=false;current.querySelector('[type="submit"]').disabled=false}
  }
}
function activityPane(issue,data){
  const comments=data.comments||[],task=data.task,run=data.run;
  const commentHtml=comments.slice().reverse().map(c=>`<div class="comment-row"><div class="muted" data-i18n-skip>${escapeHTML(c.authorType==='agent'?'Agent':c.authorId||lfT('成员','Member'))} · ${new Date(c.createdAt).toLocaleString()}</div><p data-i18n-skip>${escapeHTML(c.body)}</p></div>`).join('')||'<div class="detail-empty compact">暂无讨论</div>';
  const pending=issueCommentSubmissions.has(issue.id)?' disabled':'';
  const commentForm=issueDiscussionWritable(issue)
    ?`<form class="issue-comment-form" data-issue-comment><label for="issueCommentBody">${lfT('添加评论','Add a comment')}</label><textarea id="issueCommentBody" class="input" name="body" rows="3" aria-describedby="issueCommentHint" required${pending?' readonly':''}>${escapeHTML(issueCommentDrafts.get(issue.id)||'')}</textarea><div class="issue-comment-footer"><small id="issueCommentHint">${lfT('评论保存在 LoopForge。','Comments are saved in LoopForge.')}</small><button type="submit" class="button primary small"${pending}>${lfT('发表评论','Post comment')}</button></div><p role="status"></p></form>`
    :`<p class="muted" data-i18n-skip>${lfT('有写入权限的成员可在这里发表评论。','Project members with write access can comment here.')}</p>`;
  const items=[];
  for(const item of [task,data.deletionTask].filter((t,i,all)=>t&&all.findIndex(x=>x?.id===t.id)===i)){
    items.push({t:new Date(item.createdAt).getTime(),type:'task.created',label:item.id===data.deletionTask?.id?'阻止删除的任务':'创建任务',detail:`${taskStatusLabel(item.status)} · ${item.id}${item.agentId?' · '+item.agentId:''}`});
  }
  const recordedSkips=new Set();
  for(const e of run?.events||[]){
    items.push({t:new Date(e.timestamp).getTime(),type:e.type||'',label:activityEventLabel(e.type),detail:e.message||''});
    if(e.type==='node.skipped')recordedSkips.add(e.nodeId);
  }
  const nodeNames=new Map((run?.workflowSnapshot?.nodes||[]).map(node=>[node.id,node.name||node.id]));
  for(const [id,node] of Object.entries(run?.nodes||{})){
    if(node?.status!=='skipped'||!node.finishedAt||recordedSkips.has(id))continue;
    const detail=[nodeNames.get(id)||id,node.skipReason].filter(Boolean).join(' · ');
    items.push({t:new Date(node.finishedAt).getTime(),type:'node.skipped',label:activityEventLabel('node.skipped'),detail});
  }
  items.sort((a,b)=>b.t-a.t);
  const rows=items.map(e=>{
    const fail=/fail|error/i.test(e.type);
    const detail=e.detail.length>180?e.detail.slice(0,180)+'…':e.detail;
    return `<div class="activity-row${fail?' fail':''}"><time>${formatActivityTime(e.t)}</time><b>${escapeHTML(e.label)}</b><p title="${escapeHTML(e.detail)}">${escapeHTML(detail)}</p></div>`;
  }).join('');
  const empty=conversationWorkspaceIssue(issue,run)?'对话需求没有 LOOP 任务，执行过程见会话记录':'尚未创建执行任务';
  return `<div class="detail-section"><h3>讨论与评论</h3>${commentHtml}${commentForm}</div><div class="detail-section"><h3>任务与运行轨迹</h3>${rows?`<div class="activity-list">${rows}</div>`:`<div class="detail-empty compact">${empty}</div>`}</div>`;
}


async function deleteIssueById(issueId){
  if(state.issueBulkDeleting)return toast('正在批量删除需求，请稍候','info');
  const issue=(state.data.issues||[]).find(i=>i.id===issueId)||state.issueDetailData?.issue;
  if(!issue||issue.id!==issueId)return toast('未找到需求单');
  if(!issueCanDelete(issue))return toast(issueDeletionBlock(issue).reason,'err');
  const force=issue.deletionRequiresForce===true;
  const title=force?'强制删除需求':'删除需求';
  const titleEn=force?'Force delete requirement':'Delete requirement';
  const external=issue.source==='tapd'||issue.source==='gongfeng';
  if(!await afConfirm({title:lfT(title,titleEn),message:lfT(`确定${title}「${issue.title||issue.id}」？${issueDeletionWarning(force,external)}`,`${titleEn} "${issue.title||issue.id}"? ${issueDeletionWarningEn(force,external)}`),messageData:true,danger:true,confirmText:force?'确认强制删除':'确认删除'}))return;
  try{
    await api(issueDeletePath(issueId,force),{method:'DELETE'});
    state.data.issues=(state.data.issues||[]).filter(i=>i.id!==issueId);
    invalidateIssueSnapshots();
    state.issueSelection?.delete(issueId);
    if(state.issueDetailData?.issue?.id===issueId){closeIssueDrawer();state.issueDetailData=null;state.selectedIssue=null;}
    state.data.tasks=(state.data.tasks||[]).filter(t=>t.issueId!==issueId);
    await refreshRuns();
    renderIssues();
    toast('需求已删除','ok');
  }catch(err){
    toast(err.message,'err');
    await refreshIssues();
  }
}

// Association does not expose private conversations to other project members.
let issueConversationRequest=0;
async function renderIssueConversations(issue,host){
  const key=issue.id;
  const request=++issueConversationRequest;host.dataset.conversationIssue=key;
  const current=()=>request===issueConversationRequest&&state.issueDetailData?.issue?.id===key&&state.issueDetailTab==='conversations';
  const link=(session)=>issueConversationURL(issue,session);
  host.innerHTML='<div class="detail-empty">正在加载关联会话…</div>';
  try{
    const rows=await api('/api/issues/'+encodeURIComponent(key)+'/conversations',{silent:true});
    if(!current())return;
    host.replaceChildren();
    const header=document.createElement('div');header.className='issue-chat-intro';
    const intro=document.createElement('div');
    const title=document.createElement('h3');title.textContent=lfT('关联会话','Linked chats');
    const note=document.createElement('p');note.className='muted';
    note.textContent=lfT('在对话里补充需求或确认细节。私人会话仅自己可见。','Discuss details in chat. Private chats are visible only to you.');
    intro.append(title,note);
    const start=document.createElement('a');start.className='button primary small';start.href=link('');start.target='_blank';start.rel='noopener';start.textContent=lfT('新建会话','New chat');
    header.append(intro,start);host.append(header);
    if(issue.clarification?.status||issue.clarification?.history?.length){
      const prior=document.createElement('button');prior.type='button';prior.className='button ghost small';
      prior.textContent=lfT('查看历史问答','View earlier questions');
      prior.onclick=()=>{setIssueClarifyTab();renderIssueDetailTab()};host.append(prior);
    }
    if(!rows.length){const empty=document.createElement('p');empty.className='detail-empty';empty.textContent=lfT('发起对话后，可以在这里继续。','Start a chat to continue it here.');host.append(empty)}
    rows.forEach(s=>{const a=document.createElement('a');a.href=link(s.id);a.target='_blank';a.rel='noopener';a.className='issue-conversation-link';a.style.cssText='display:block;padding:12px 0;border-bottom:1px solid var(--border,#eee)';const name=document.createElement('strong');name.textContent=s.title||'新对话';const meta=document.createElement('small');meta.style.cssText='display:block;color:var(--muted)';meta.textContent=(s.shared?'共享运行会话':'私人会话')+' · '+(s.participants||[]).length+' 人发过言';a.append(name,meta);host.append(a)});
  }catch(e){if(current()){
    host.textContent=lfT('加载关联会话失败','Unable to load chats');
    const retry=document.createElement('button');retry.type='button';retry.className='button ghost small';
    retry.textContent=lfT('重试','Retry');retry.onclick=()=>void renderIssueConversations(issue,host);host.append(retry);
  }}
}
