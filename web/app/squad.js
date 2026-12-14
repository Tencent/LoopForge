function bindSquadForm(){
  const modal=$('#squadModal'),form=$('#squadForm'),project=$('#squadProject'),roster=$('#squadMembers');
  const first=$('#squadFirst'),submit=$('#startAgentSquad'),hint=$('#squadHint');
  const search=$('#squadRoleSearch'),empty=$('#squadNoResults'),count=$('#squadRoleCount');
  const options=items=>items.map(item=>new Option(item.name||item.id,item.id));
  let entries=[];
  const selected=()=>entries.filter(entry=>entry.input.checked).map(entry=>entry.role);
  function filterRoles(){
    const query=search.value.trim().toLowerCase();
    let matches=0;
    for(const {label,key} of entries){
      label.hidden=!key.includes(query);
      if(!label.hidden)matches++;
    }
    empty.hidden=matches>0||!entries.length;
  }
  function updateMembers(){
    const members=selected(),previous=first.value;
    first.replaceChildren(...options(members));
    if(members.some(m=>m.id===previous))first.value=previous;
    const size=members.length;
    count.textContent=lfT('已选 '+size+' / 12',size+' / 12 selected');
    for(const {input} of entries)input.disabled=!input.checked&&size>=12;
    submit.disabled=size<2||size>12||form.getAttribute('aria-busy')==='true';
    hint.textContent=entries.length<2
      ?lfT('请先在角色定义中创建或共享至少两个项目角色。','Create or share at least two roles in this project.')
      :size<2?lfT('请选择 2 至 12 位成员。','Choose 2 to 12 members.')
      :lfT('首位成员先处理目标，再决定交给谁或提交结果。','The first member starts, then hands off or submits the result.');
  }
  function updateProject(){
    const visible=item=>item.projectId===project.value||item.shared;
    const roles=(state.data.agents||[]).filter(role=>role.projectId&&visible(role));
    search.value='';
    search.disabled=!roles.length;
    search.placeholder=lfT('搜索角色','Search roles');
    search.setAttribute('aria-label',search.placeholder);
    empty.textContent=lfT('没有匹配的角色，请换个关键词。','No matching roles. Try another search.');
    entries=roles.map(role=>{
      const label=document.createElement('label'),input=document.createElement('input');
      input.type='checkbox';input.value=role.id;
      const name=role.name||role.id;
      label.title=name;
      label.append(input,document.createTextNode(name));
      return {role,label,input,key:(name+' '+role.id).toLowerCase()};
    });
    roster.replaceChildren(...entries.map(entry=>entry.label));
    filterRoles();
    const sandboxes=(state.data.sandboxes||[]).filter(box=>!box.projectId||visible(box));
    $('#squadSandbox').replaceChildren(new Option(lfT('自动选择','Auto select'),''),...options(sandboxes));
    updateMembers();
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
  search.oninput=filterRoles;
  project.onchange=updateProject;
  roster.onchange=updateMembers;
  form.onsubmit=async event=>{
    event.preventDefault();
    if(submit.disabled||form.getAttribute('aria-busy')==='true')return;
    const opening=first.value;
    const ids=selected().map(member=>member.id);
    if(!ids.includes(opening)||ids.length<2||ids.length>12)return;
    const memberIds=[opening,...ids.filter(id=>id!==opening)];
    const payload={projectId:project.value,input:$('#squadGoal').value.trim(),squad:{memberIds,maxTurns:Number($('#squadLimit').value),sandboxProfileId:$('#squadSandbox').value}};
    if(!payload.input){hint.textContent=lfT('请填写小队目标。','Enter a squad goal.');return}
    form.setAttribute('aria-busy','true');submit.disabled=true;
    try{
      const run=await api('/api/runs',{method:'POST',body:JSON.stringify(payload)});
      close();
      state.data.runs=sortRunsDescending([run,...(state.data.runs||[]).filter(item=>item.id!==run.id)]);
      showRunDetail(run.id);
    }catch(err){hint.textContent=err.message}
    finally{form.removeAttribute('aria-busy');const n=selected().length;submit.disabled=n<2||n>12}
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
