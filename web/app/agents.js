function agentVI(){return typeof window!=='undefined'&&window.lfLang?.()==='vi'}
function agentCopy(zh,vi){return agentVI()?vi:zh}
function agentTr(zh,en,vi){
  return typeof window.lfT==='function'?window.lfT(zh,en,vi):agentCopy(zh,vi);
}
// The public seed's display name is platform copy; other names belong to users.
function agentPublicRoleDisplayName(a){
  if(!a?.projectId&&a?.id==='baseline-align-resolver'&&(a?.name==='基线对齐执行员'||a?.name==='Tác tử đồng bộ baseline')){
    return window.lfT('基线对齐执行员','Baseline alignment executor','Tác tử đồng bộ baseline');
  }
  return typeof sopSeedRoleDisplayName==='function'?sopSeedRoleDisplayName(a):(a?.name||'');
}
// The editor may display the public seed in Vietnamese while the stored name
// remains Chinese. Only an actual input edit authorizes replacing that name.
function agentNameForSave(f,creating){
  const entered=f.elements.name?.value?.trim()||'';
  if(!creating&&!state.agentSeedNameEdited&&state.agentSeedNameOriginal&&
     entered===agentPublicRoleDisplayName({id:f.elements.id?.value,
       name:state.agentSeedNameOriginal,projectId:state.agentSeedProjectId||''})){
    return state.agentSeedNameOriginal;
  }
  return entered;
}
function agentEffortLabel(id,source){
  const labels={
    low:'Thấp (low)',medium:'Trung bình (medium)',high:'Cao (high)',
    xhigh:'Rất cao (xhigh)',max:'Tối đa (max)'
  };
  return agentVI()&&Object.prototype.hasOwnProperty.call(labels,id)?labels[id]:(source||id);
}
function renderAgentsLegacy(){
  const list=$('#agentList');list.innerHTML=state.data.agents.map(a=>`<div class="agent-card ${state.selectedAgent===a.id?'active':''}" data-id="${a.id}"><div class="agent-card-top"><h3>${escapeHTML(agentPublicRoleDisplayName(a))}</h3><span class="pill">v${a.version}</span></div><p>${escapeHTML(a.description||'暂无说明')}</p><div class="chips"><span class="chip">${a.rules?.length||0} rules</span><span class="chip">${a.skills?.length||0} skills</span><span class="chip">${a.mcpServers?.length||0} MCP</span></div></div>`).join('');
  list.querySelectorAll('.agent-card').forEach(el=>el.onclick=()=>selectAgent(state.data.agents.find(a=>a.id===el.dataset.id)));
  if(!state.selectedAgent&&state.data.agents[0])selectAgent(state.data.agents[0],false);
}
function renderAgents(){
  const list=$('#agentList');if(!list)return;renderCatalogScopes();
  const query=($('#agentSearch')?.value||'').trim().toLowerCase(),agents=scopedAgents().filter(a=>!query||`${agentPublicRoleDisplayName(a)} ${a.name} ${a.id} ${a.description} ${(a.rules||[]).join(' ')} ${(a.skills||[]).join(' ')}`.toLowerCase().includes(query));
  const used=new Map();(state.data.workflows||[]).forEach(w=>(w.nodes||[]).forEach(n=>{if(n.agentId)used.set(n.agentId,(used.get(n.agentId)||0)+1)}));
  const referenced=agentReferenceWorkflows(),colliding=agentsNeedingOwnerLabel(agents);
  const usageLine=(a,uses)=>{
    const owners=referenced.get(a.id)||[];
    if(!uses||!owners.length)return '';
    const names=owners.slice(0,2).map(w=>w.name||w.id);
    if(owners.length>2)names.push(`+${owners.length-2}`);
    return `<em data-i18n-skip title="${escapeHTML(owners.map(w=>w.name||w.id).join('、'))}">${escapeHTML(names.join('、'))}</em>`;
  };
  $('#agentCatalogStats').innerHTML=`<span><b>${agents.length}</b> 个${state.agentScope==='shared'?'共享':'项目'}角色</span><span><b>${agents.reduce((n,a)=>n+(a.skills?.length||0),0)}</b> 项技能绑定</span><span><b>${agents.reduce((n,a)=>n+(a.mcpServers?.length||0),0)}</b> 个 MCP 连接</span>`;
  const sharing=state.agentScope==='shared';
  const empty=sharing?lfT('还没有共享给当前项目的角色。','No roles have been shared with this project.','Chưa có vai trò nào được chia sẻ với dự án này.'):lfT('当前项目还没有角色。','This project has no roles yet.','Dự án này chưa có vai trò nào.');
  const firstRole=sharing?lfT('共享后的角色会显示在这里，可以复制到当前项目。','Shared roles appear here and can be copied into this project.','Các vai trò được chia sẻ sẽ xuất hiện ở đây và có thể sao chép vào dự án này.'):lfT('先为角色写一项职责，例如审查代码，再选择执行器和模型。保存后，在 LOOP 设计器的 Agent 节点选用它，或在项目对话中用 @ 引用。','Give the role a responsibility such as reviewing code, then select its executor and model. Once saved, assign it to an Agent node in the LOOP designer or mention it with @ in a project chat.','Hãy mô tả trách nhiệm của vai trò, chẳng hạn rà soát mã, rồi chọn trình thực thi và mô hình. Sau khi lưu, hãy gán vai trò vào node Agent trong trình thiết kế LOOP hoặc nhắc đến bằng @ trong hội thoại dự án.');
  closeAgentRowMenu();
  state.agentUsage=used;
  const rows=agents.map(a=>{const exec=(state.data.executors||[]).find(x=>x.id===a.executorId);const model=a.model||exec?.model||exec?.name||'';const uses=used.get(a.id)||0;return`<div class="agent-row" role="button" tabindex="0" data-agent-id="${escapeHTML(a.id)}" title="${escapeHTML(`${a.id} · v${a.version||1}`)}"><div class="agent-row-who"><div><b data-i18n-skip>${escapeHTML(agentPublicRoleDisplayName(a))}</b>${agentRowTag(a)}${agentOwnerTag(a,colliding,referenced)}<small data-i18n-skip>${escapeHTML(a.description||window.lfT('未填写职责','No role description','Chưa mô tả trách nhiệm'))}</small></div></div><div class="agent-row-model${model?'':' none'}" data-i18n-skip>${escapeHTML(model||window.lfT('未选模型','No model','Chưa chọn mô hình'))}</div><div class="agent-row-config agent-col-config">${agentConfigSummary(a)}</div><div class="agent-row-uses agent-col-uses${uses?'':' zero'}">${uses?agentCopy(`${uses} 个节点`,`${uses} bước`)+usageLine(a,uses):agentCopy('未使用','Chưa dùng')}</div><div class="agent-row-more"><button type="button" class="agent-more-btn" data-agent-more="${escapeHTML(a.id)}" aria-label="更多操作" aria-haspopup="menu" aria-expanded="false"><svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="1.6"/><circle cx="12" cy="12" r="1.6"/><circle cx="19" cy="12" r="1.6"/></svg></button></div></div>`}).join('');
  const head='<div class="agent-row agent-row-head" aria-hidden="true"><div>角色</div><div>模型</div><div class="agent-col-config">配置</div><div class="agent-col-uses">引用</div><div></div></div>';
  const noMatch=query&&scopedAgents().length;
  const emptyAction=noMatch
    ? ['clear',lfT('清除搜索','Clear search','Xóa tìm kiếm')]
    : sharing?['project',lfT('查看本项目角色','View project roles','Xem vai trò của dự án')]:['shared',lfT('浏览共享角色','Browse shared roles','Duyệt vai trò được chia sẻ')];
  list.innerHTML=rows?head+rows:`<div class="catalog-empty"><b data-i18n-data>${noMatch?lfT('没有匹配的角色','No matching roles','Không có vai trò phù hợp'):empty}</b>${noMatch?'':`<p data-i18n-data>${firstRole}</p>`}<button type="button" class="button ghost small catalog-empty-action" data-agent-empty-action="${emptyAction[0]}" data-i18n-data>${emptyAction[1]}</button></div>`;
  const emptyButton=list.querySelector('[data-agent-empty-action]');
  if(emptyButton)emptyButton.onclick=()=>{
    const search=$('#agentSearch');
    if(search)search.value='';
    if(emptyButton.dataset.agentEmptyAction==='clear'){renderAgents();search?.focus();return}
    $('#agentsView [data-scope-for="agent"] [data-scope="'+emptyButton.dataset.agentEmptyAction+'"]')?.click();
    $('#agentsView [data-scope-for="agent"] .active')?.focus();
  };
  list.querySelectorAll('[data-agent-more]').forEach(btn=>btn.onclick=e=>{e.stopPropagation();openAgentRowMenu(btn,state.data.agents.find(a=>a.id===btn.dataset.agentMore))});
  list.querySelectorAll('.agent-row[data-agent-id]').forEach(row=>{
    const open=()=>openAgentWizard(state.data.agents.find(a=>a.id===row.dataset.agentId));
    row.onclick=open;
    row.onkeydown=e=>{if(e.target===row&&(e.key==='Enter'||e.key===' ')){e.preventDefault();open()}};
  });
  syncTabIndicator($('#agentsView [data-scope-for="agent"]'));
}
function agentRowTag(a){
  if(catalogOwned(a.projectId))return a.shared?`<span class="agent-row-tag shared">${agentCopy('已共享','Đã chia sẻ')}</span>`:'';
  const owner=(state.data.projects||[]).find(p=>p.id===a.projectId)?.name||a.projectId;
  return `<span class="agent-row-tag" data-i18n-skip>${!a.projectId?agentTr('平台','Platform','Nền tảng'):`${agentTr('来自','From','Từ dự án')} ${escapeHTML(owner)}`}</span>`;
}
// Only same-named roles need an owner label; the 引用 column already names the
// LOOPs that use a role, so this badge is reserved for the unreferenced case.
function agentOwnerTag(a,colliding,referenced){
  if(!a||!colliding||!colliding.has(normalizeRoleName(a.name)))return '';
  const owners=(referenced||agentReferenceWorkflows()).get(a.id)||[];
  if(owners.length)return '';
  return '<span class="agent-row-tag agent-owner-tag" data-i18n-skip>'+agentCopy('未被 LOOP 引用','Chưa được LOOP tham chiếu')+'</span>';
}
function agentConfigSummary(a){
  const parts=[];
  if(a?.loop?.enabled)parts.push(`<span class="loop">${agentCopy(`${a.loop.maxIterations||1} 轮 Loop`,`${a.loop.maxIterations||1} lượt lặp`)}</span>`);
  [[a?.artifactOutputs?.length,'产物','sản phẩm'],[a?.verification?.length,'门禁','bước kiểm tra'],[a?.rules?.length,'规则','quy tắc'],[a?.skills?.length,'技能','kỹ năng'],[a?.mcpServers?.length,'MCP','MCP'],[a?.hooks?.length,'Hook','hook']].forEach(([n,zh,vi])=>{if(n)parts.push(agentCopy(`${n} ${zh}`,`${n} ${vi}`))});
  return parts.length?parts.join(' · '):'<span class="empty">未配置</span>';
}
function agentDeleteBlockReason(a){
  if(a.shared)return agentCopy('共享状态的角色不能删除，请先取消共享','Không thể xóa vai trò đang chia sẻ; hãy ngừng chia sẻ trước');
  if(state.agentUsage?.get(a.id)){
    const owners=(agentReferenceWorkflows().get(a.id)||[]).map(w=>w.name||w.id);
    const suffix=owners.length?' ('+owners.slice(0,2).join('、')+(owners.length>2?agentCopy(' 等 '+owners.length+' 条 LOOP',' và '+(owners.length-2)+' LOOP khác'):'')+')':'';
    return agentCopy('角色仍被流程引用，请先解除引用','Vai trò đang được quy trình tham chiếu; hãy gỡ liên kết trước')+suffix;
  }
  return '';
}
function openAgentRowMenu(btn,a){
  const menu=$('#agentRowMenu');if(!menu||!a)return;
  const wasOpen=state.agentMenuFor===a.id&&!menu.hidden;
  closeAgentRowMenu();
  if(wasOpen)return;
  const id=escapeHTML(a.id);
  if(catalogOwned(a.projectId)){
    const why=agentDeleteBlockReason(a),safeWhy=escapeHTML(why);
    menu.innerHTML=`<button type="button" role="menuitem" data-agent-act="edit">编辑</button><button type="button" role="menuitem" data-agent-act="clone">复制</button><button type="button" role="menuitem" data-agent-act="share">${a.shared?'取消共享':'共享给其他项目'}</button><hr><button type="button" role="menuitem" class="danger" data-agent-act="delete" ${why?`disabled title="${safeWhy}"`:''}>删除</button>${why?`<small>${safeWhy}</small>`:''}`;
  }else{
    menu.innerHTML=`<button type="button" role="menuitem" data-agent-act="edit">查看</button><button type="button" role="menuitem" data-agent-act="clone">复制到本项目</button>`;
  }
  menu.dataset.agentId=a.id;state.agentMenuFor=a.id;
  menu.hidden=false;btn.setAttribute('aria-expanded','true');btn.closest('.agent-row')?.classList.add('menu-open');
  const r=btn.getBoundingClientRect(),h=menu.offsetHeight,w=menu.offsetWidth;
  let top=r.bottom+4;if(top+h>window.innerHeight-8)top=r.top-h-4;
  menu.style.top=`${Math.max(8,top)}px`;menu.style.left=`${Math.max(8,Math.min(r.right-w,window.innerWidth-w-8))}px`;
  menu.querySelectorAll('[data-agent-act]').forEach(item=>item.onclick=e=>{
    e.stopPropagation();if(item.disabled)return;
    const agent=state.data.agents.find(x=>x.id===menu.dataset.agentId);closeAgentRowMenu();if(!agent)return;
    const act=item.dataset.agentAct;
    if(act==='edit')openAgentWizard(agent);
    else if(act==='clone')cloneAgent(agent.id);
    else if(act==='share')toggleShare('agent',agent.id);
    else if(act==='delete')deleteAgent(agent.id);
  });
  if(!state.agentMenuBound){
    state.agentMenuBound=true;
    document.addEventListener('click',e=>{const m=$('#agentRowMenu');if(m&&!m.hidden&&!m.contains(e.target))closeAgentRowMenu()});
    document.addEventListener('keydown',e=>{if(e.key==='Escape')closeAgentRowMenu()});
    window.addEventListener('scroll',e=>{const m=$('#agentRowMenu');if(m&&!m.hidden&&!m.contains(e.target))closeAgentRowMenu()},true);
    window.addEventListener('resize',()=>closeAgentRowMenu());
  }
  menu.querySelector('button:not([disabled])')?.focus({preventScroll:true});
}
function closeAgentRowMenu(){
  const menu=$('#agentRowMenu');if(!menu)return;
  menu.hidden=true;state.agentMenuFor='';
  $$('#agentList [data-agent-more][aria-expanded="true"]').forEach(b=>{b.setAttribute('aria-expanded','false');b.closest('.agent-row')?.classList.remove('menu-open')});
}
const AGENT_TAB_INSET=10;
function syncTabIndicator(container){
  if(!container)return;
  let ind=container.querySelector(':scope > .agent-tab-ind');
  if(!ind){ind=document.createElement('span');ind.className='agent-tab-ind';ind.setAttribute('aria-hidden','true');container.appendChild(ind)}
  const tabs=[...container.querySelectorAll(':scope > .agent-tab')],active=tabs.find(t=>t.classList.contains('on'));
  tabs.forEach(t=>{t.setAttribute('aria-selected',t===active?'true':'false');t.tabIndex=t===active?0:-1});
  if(typeof ResizeObserver==='function'){
    state.agentTabObserver=state.agentTabObserver||new ResizeObserver(entries=>{const seen=new Set();entries.forEach(en=>{const c=en.target.closest('.agent-tabs');if(c&&!seen.has(c)){seen.add(c);syncTabIndicator(c)}})});
    [container,...tabs].forEach(el=>{if(!el._agentTabObserved){el._agentTabObserved=true;state.agentTabObserver.observe(el)}});
  }
  if(!active||!active.offsetWidth){ind.style.opacity='0';return}
  ind.style.opacity='1';
  ind.style.width=`${Math.max(0,active.offsetWidth-AGENT_TAB_INSET*2)}px`;
  ind.style.transform=`translateX(${active.offsetLeft+AGENT_TAB_INSET}px)`;
}
function bindAgentTabKeys(container){
  if(!container||container._agentTabKeys)return;
  container._agentTabKeys=true;
  container.addEventListener('keydown',e=>{
    if(!['ArrowLeft','ArrowRight','Home','End'].includes(e.key))return;
    const tabs=[...container.querySelectorAll(':scope > .agent-tab')].filter(t=>!t.disabled&&t.offsetWidth);
    const i=tabs.indexOf(document.activeElement);if(i<0||!tabs.length)return;
    e.preventDefault();
    const next=e.key==='Home'?tabs[0]:e.key==='End'?tabs[tabs.length-1]:tabs[(i+(e.key==='ArrowRight'?1:-1)+tabs.length)%tabs.length];
    next.click();next.focus();
  });
}
function bindAgentModalInputs(){
  const f=$('#agentForm');if(!f)return;
  f.elements.name?.addEventListener('input',()=>{state.agentSeedNameEdited=true;if(f.elements.name.value.trim())$('#agentNameError').hidden=true;syncAgentSlug()});
  f.elements.id?.addEventListener('input',()=>{state.agentIdAuto=false;$('#agentIdError').hidden=true;syncAgentSlug()});
  $('#agentIdEdit')?.addEventListener('click',()=>{showAgentIdField('');f.elements.id.focus()});
  f.addEventListener('invalid',e=>{if(state.agentModalMode==='edit'&&e.target.closest('[data-agent-pane="identity"]')&&state.agentTab!=='identity'){setAgentTab('identity');setTimeout(()=>e.target.reportValidity(),0)}},true);
  $$('#agentsView .agent-tabs, #agentModal .agent-tabs').forEach(bindAgentTabKeys);
}
function syncAgentTabIndicators(){$$('#agentsView .agent-tabs, #agentModal .agent-tabs').forEach(syncTabIndicator)}
if(typeof document!=='undefined'&&document.fonts?.ready)document.fonts.ready.then(()=>syncAgentTabIndicators()).catch(()=>{});
function pickerHTML(items,selected,prefix){return `<input class="input picker-filter" data-picker-filter="${prefix}" placeholder="筛选名称或说明…">${(items||[]).map(x=>`<label class="asset-check"><input type="checkbox" name="${prefix}" value="${x.id}" ${(selected||[]).includes(x.id)?'checked':''}><span>${escapeHTML(x.name)}<small>${escapeHTML(x.description||x.id)}</small></span></label>`).join('')||'<span class="type-label">暂无可用资产，请先到对应的资产管理页面添加</span>'}`}
function bindPickerFilters(root){(root||document).querySelectorAll('[data-picker-filter]').forEach(input=>input.oninput=()=>{const q=input.value.trim().toLowerCase();input.parentElement.querySelectorAll('.asset-check').forEach(row=>row.hidden=!!q&&!row.textContent.toLowerCase().includes(q))})}
function executorOptions(selected){
  const executors=state.data.executors||[];
  const items=executors.filter(executor=>executorConfigured(executor.id));
  const inheritedLabel=selected||items.length
    ?agentTr('跟随责任人默认执行器','Follow the assignee’s default executor','Dùng trình thực thi mặc định của người phụ trách')
    :executorModelCatalogRequest
      ?agentTr('检查配置中…','Checking configuration…','Đang kiểm tra cấu hình…')
      :agentTr('无可用执行器','No available executor','Không có trình thực thi khả dụng');
  const inherited=`<option value="" ${selected?'':'selected'}>${escapeHTML(inheritedLabel)}</option>`;
  const saved=executors.find(executor=>executor.id===selected);
  const savedName=saved?saved.name||selected:agentTr(`历史执行器 ${selected}`,`Historical executor ${selected}`,`Trình thực thi cũ ${selected}`);
  const unavailableLabel=executorModelCatalogRequest
    ?agentTr(`${savedName}（检查配置中）`,`${savedName} (checking configuration)`,`${savedName} (đang kiểm tra cấu hình)`)
    :agentTr(`${savedName}（未配置）`,`${savedName} (not configured)`,`${savedName} (chưa cấu hình)`);
  const unavailable=selected&&!items.some(executor=>executor.id===selected)
    ?`<option value="${escapeHTML(selected)}" selected disabled data-i18n-skip>${escapeHTML(unavailableLabel)}</option>`:'';
  return inherited+unavailable+items.map(executor=>`<option value="${escapeHTML(executor.id)}" ${executor.id===selected?'selected':''} data-i18n-skip>${escapeHTML(executor.name||executor.id)}</option>`).join('');
}
function paintExecutorSelect(select,selected,readOnly=false){
  select.innerHTML=executorOptions(selected);
  const loading=!!executorModelCatalogRequest;
  const hasConfigured=[...select.options].some(option=>option.value&&!option.disabled);
  select.disabled=loading||readOnly||(!selected&&!hasConfigured);
  const status=document.getElementById(select.getAttribute('aria-describedby'));
  if(status){
    status.hidden=loading||hasConfigured;
    status.textContent=selected
      ?agentTr('无可用执行器','No available executor','Không có trình thực thi khả dụng')
      :agentTr('运行时跟随责任人默认执行器','Uses the assignee’s default executor at runtime','Dùng trình thực thi mặc định của người phụ trách khi chạy');
  }
}
function storedAgentExecutorId(agent){
  return agent?.executorId||(agent?.model||agent?.effort?'codebuddy':'');
}
const AGENT_CUSTOM_MODEL='__custom__';
let executorModelCatalogUser, executorModelCatalogRequest, agentModelRevision=0;
// A project SOP runs on the user's project default machine, so the catalog is
// scoped to the signed-in user and the current project.
function executorModelCatalogKey(){
  const user=state.currentUser?.id;
  return user==null?user:`${user}\n${state.projectFilter||''}`;
}
function executorModelCatalogs(){
  return executorModelCatalogUser===executorModelCatalogKey()?(window.AgentFlowExecutorModels||{}):{};
}
function executorConfigured(id){
  return !executorModelCatalogRequest&&executorModelCatalogs()[id]?.configured===true;
}
function loadExecutorModelCatalogs(){
  const user=executorModelCatalogKey(),project=state.projectFilter||'';
  if(executorModelCatalogRequest&&executorModelCatalogRequest.user===user)return executorModelCatalogRequest.pending;
  if(executorModelCatalogUser!==user)window.AgentFlowExecutorModels=null;
  executorModelCatalogUser=user;
  const request={user};
  request.pending=api(`/api/executor-models${project?`?projectId=${encodeURIComponent(project)}`:''}`,{silent:true}).catch(()=>null).then(data=>{
    if(executorModelCatalogRequest===request&&executorModelCatalogKey()===user){
      window.AgentFlowExecutorModels=data;
    }
  }).finally(()=>{
    if(executorModelCatalogRequest===request)executorModelCatalogRequest=null;
  });
  executorModelCatalogRequest=request;
  return request.pending;
}
function agentModelAPI(){return window.AgentFlowAssistantModels}
function currentAgentExecutorId(){return $('#agentForm')?.elements?.executorId?.value||''}
function agentModelItems(executorId,current){
  const cat=executorModelCatalogs()[executorId]||{},items=(cat.models||[]).filter(item=>item.id!=='default');
  if(current&&current!=='default'&&current!==AGENT_CUSTOM_MODEL&&!items.some(m=>m.id===current))items.push({id:current,name:`${current}（历史模型）`,family:'other'});
  if(cat.customModel)items.push({id:AGENT_CUSTOM_MODEL,name:'手动输入模型 ID…',icon:false});
  return items;
}
function agentEffortItems(executorId){
  const cat=executorModelCatalogs()[executorId]||{};
  const choice=$('#agentModelPicker [name="modelChoice"]')?.value,model=choice===AGENT_CUSTOM_MODEL?$('#agentModelCustomField input[name="model"]')?.value:choice;
  const selected=(cat.models||[]).find(item=>item.id===model),efforts=Array.isArray(selected?.efforts)?selected.efforts:(cat.efforts||[]);
  return [{id:'',name:agentCopy('默认','Mặc định'),icon:false}].concat(efforts.map(e=>({id:e.value,name:agentEffortLabel(e.value,e.label),icon:false})));
}
function paintAgentPicker(pickerId,item){
  const picker=$(pickerId);if(!picker)return;
  const toggle=picker.querySelector('[data-model-toggle]');
  agentModelAPI()?.paintItem?.(toggle,item);
  toggle?.querySelector('.ai-model-icon')?.toggleAttribute('hidden',!item||item.icon===false);
  // Only a clipped label needs the hover hint.
  const label=toggle?.querySelector('[data-model-label]');
  if(toggle&&label&&label.scrollWidth<=label.clientWidth){toggle.removeAttribute('title');toggle.removeAttribute('data-hui-title')}
}
function renderAgentModelPicker(){
  const picker=$('#agentModelPicker');if(!picker)return;
  const current=picker.querySelector('[name="modelChoice"]').value;
  const items=agentModelItems(currentAgentExecutorId(),current);
  const menu=picker.querySelector('.ai-model-menu');
  agentModelAPI()?.renderOptions?.(menu,items,current,id=>{
    picker.querySelector('[name="modelChoice"]').value=id;
    syncAgentModelCustomField();
    paintAgentPicker('#agentModelPicker',items.find(x=>x.id===id));
    renderAgentEffortPicker(id!==current);
    menu.hidden=true;picker.querySelector('[data-model-toggle]').setAttribute('aria-expanded','false');
  });
  syncAgentModelCustomField();
  paintAgentPicker('#agentModelPicker',items.find(x=>x.id===current));
}
function syncAgentModelCustomField(){
  const picker=$('#agentModelPicker'),field=$('#agentModelCustomField');
  if(!picker||!field)return;
  field.hidden=picker.querySelector('[name="modelChoice"]').value!==AGENT_CUSTOM_MODEL;
}
function renderAgentEffortPicker(modelChanged=false){
  const picker=$('#agentEffortPicker');if(!picker)return;
  const items=agentEffortItems(currentAgentExecutorId());
  const field=picker.querySelector('[name="effort"]');
  if(modelChanged&&executorModelCatalogs()[currentAgentExecutorId()]&&!items.some(item=>item.id===field.value))field.value='';
  const current=field.value;
  const menu=picker.querySelector('.ai-model-menu');
  agentModelAPI()?.renderOptions?.(menu,items,current,id=>{
    picker.querySelector('[name="effort"]').value=id;
    paintAgentPicker('#agentEffortPicker',items.find(x=>x.id===id));
    menu.hidden=true;picker.querySelector('[data-model-toggle]').setAttribute('aria-expanded','false');
  });
  paintAgentPicker('#agentEffortPicker',items.find(x=>x.id===current)||{id:current,name:current,icon:false});
}
function applyAgentModelUI(executorId,model,effort,pickFirst=false){
  const picker=$('#agentModelPicker'),effortPicker=$('#agentEffortPicker');if(!picker||!effortPicker)return;
  const editable=executorConfigured(executorId);
  for(const control of [picker,effortPicker]){
    const toggle=control.querySelector('[data-model-toggle]');
    if(!toggle)continue;
    toggle.disabled=!editable;
    if(!editable){
      control.querySelector('.ai-model-menu').hidden=true;
      toggle.setAttribute('aria-expanded','false');
    }
  }
  const cat=executorModelCatalogs()[executorId]||{};
  let choice=executorId?(model||(pickFirst&&editable?(cat.models||[]).find(item=>item.id!=='default')?.id:'')||''):'';
  if(editable&&choice&&choice!=='default'&&!(cat.models||[]).some(m=>m.id===choice)&&cat.customModel)choice=AGENT_CUSTOM_MODEL;
  picker.querySelector('[name="modelChoice"]').value=choice;
  const customInput=$('#agentModelCustomField')?.querySelector('input[name="model"]');
  if(customInput&&choice===AGENT_CUSTOM_MODEL)customInput.value=model||'';
  renderAgentModelPicker();
  effortPicker.querySelector('[name="effort"]').value=executorId?effort||'':'';
  renderAgentEffortPicker();
}
function bindAgentPicker(pickerId,render){
  const picker=$(pickerId);if(!picker||picker.dataset.bound)return;
  picker.dataset.bound='1';
  picker.querySelector('[data-model-toggle]').onclick=e=>{
    e.stopPropagation();
    const menu=picker.querySelector('.ai-model-menu'),toggle=picker.querySelector('[data-model-toggle]');
    const open=menu.hidden;menu.hidden=!open;
    toggle.setAttribute('aria-expanded',open?'true':'false');
    if(open){render();placeAgentPickerMenu(toggle,menu);toggle.removeAttribute('title');toggle.removeAttribute('data-hui-title')}
  };
}
// The wizard body (.as-main) scrolls and clips its children, so the menu opens
// toward whichever side of the trigger has more room and never grows past it.
function placeAgentPickerMenu(toggle,menu){
  const box=toggle.closest('.as-main')?.getBoundingClientRect(),at=toggle.getBoundingClientRect();
  if(!box)return;
  const gap=6,margin=8;
  const above=at.top-box.top-gap-margin,below=box.bottom-at.bottom-gap-margin;
  const down=below>=above;
  menu.style.setProperty('top',down?`calc(100% + ${gap}px)`:'auto','important');
  menu.style.setProperty('bottom',down?'auto':`calc(100% + ${gap}px)`,'important');
  menu.style.setProperty('max-height',`${Math.max(120,Math.min(320,Math.floor(down?below:above)))}px`,'important');
}
function agentEffectiveModel(f){
  const choice=f?.elements?.modelChoice?.value;
  if(choice==null)return (f?.elements?.model?.value||'').trim();
  return choice===AGENT_CUSTOM_MODEL?(f?.elements?.model?.value||'').trim():choice;
}
function selectAgent(a,rerender=true){
  state.selectedAgent=a.id;state.agentDraft=null;
  state.agentSeedNameOriginal=agentPublicRoleDisplayName(a)!==a.name?a.name:null;
  state.agentSeedProjectId=a.projectId||'';
  state.agentSeedNameEdited=false;
  const f=$('#agentForm');
  ['id','name','description'].forEach(k=>{if(f.elements[k])f.elements[k].value=k==='name'?agentPublicRoleDisplayName(a):(a[k]||'')});
  if(f.elements.shared)f.elements.shared.checked=!!a.shared;
  const prefs=state.data.assistantDefaults;
  const preferredId=prefs?.executor==='claude-code'?'claude':prefs?.executor;
  const selectedId=storedAgentExecutorId(a)||(!a.id?preferredId:'')||'';
  const executor=f.elements.executorId;
  const modelRevision=++agentModelRevision;
  const modelUser=state.currentUser?.id;
  const refreshModels=loadExecutorModelCatalogs();
  if(executor)paintExecutorSelect(executor,selectedId);
  const personalModel=!a.id&&preferredId===selectedId&&!a.model?prefs?.model:'';
  const model=a.model||personalModel||'';
  const effort=a.effort||(personalModel?prefs.effort:'');
  applyAgentModelUI(selectedId,model,effort);
  refreshModels.then(()=>{
    if(modelRevision!==agentModelRevision||modelUser!==state.currentUser?.id)return;
    const id=a.id||executorConfigured(selectedId)?selectedId:'';
    if(executor)paintExecutorSelect(executor,id);
    applyAgentModelUI(id,model,effort,!a.id);
    if(state.agentModalMode==='create'&&state.agentCreateStep===3)renderAgentCreateReview();
  });
  if(f.elements.id)f.elements.id.readOnly=!!a.id;
  renderAgentPresets();renderAgentTaskBook(a);renderAgentGovernance(a);renderAgentAssetsPanel(a);renderAgentSummary();
  $('#agentVersion').textContent=`v${a.version||1}`;
  const idShow=$('#agentIdShow');if(idShow)idShow.value=a.id||'';
  const agentTitle=$('#agentWizardTitle'),language=window.lfLang?.();
  if(language!=='zh')agentTitle.setAttribute('data-i18n-skip','');else agentTitle.removeAttribute?.('data-i18n-skip');
  const displayName=agentPublicRoleDisplayName(a);
  agentTitle.textContent=agentWizardForeign(a)?window.lfT(`查看 ${displayName}`,`View role “${displayName}”`,`Xem vai trò “${displayName}”`):(a.id?window.lfT(`编辑 ${displayName}`,`Edit role “${displayName}”`,`Sửa vai trò “${displayName}”`):window.lfT('新建角色','New role','Tạo vai trò'));
  syncAgentOwnershipUI(a);
  if(rerender)renderAgents();
}
function roleSharingImpact(role){
  const skills=(state.data?.skills||[]).filter(skill=>skill.projectId===role.projectId&&(role.skills||[]).includes(skill.id));
  const sharing=skills.filter(skill=>!skill.shared).map(skill=>skill.name||skill.id).join(lfT('、', ', ', ', '));
  const shared=skills.filter(skill=>skill.shared).map(skill=>skill.name||skill.id).join(lfT('、', ', ', ', '));
  const scope=lfT('其他项目可在共享角色中选用此角色。随角色共享的技能将装入平台上所有用户的对话和定时任务，包括其他项目和未选项目的对话。', 'Other projects can select this role. Sharing its skills loads them for conversations and scheduled tasks across the platform, including other projects and conversations without a project.', 'Dự án khác có thể sử dụng vai trò được chia sẻ. Kỹ năng đi cùng vai trò sẽ được nạp vào cuộc trò chuyện và tác vụ định kỳ trên toàn nền tảng, kể cả dự án khác hoặc cuộc trò chuyện không chọn dự án.');
  const skillsToShare=sharing?lfT(`将同时共享的技能：${sharing}。`,`Skills this will share: ${sharing}.`,`Kỹ năng sẽ được chia sẻ cùng: ${sharing}.`):lfT('没有新增的随角色共享技能。','There are no additional skills to share.','Không có kỹ năng bổ sung nào được chia sẻ.');
  const existing=shared?lfT(`已共享的绑定技能：${shared}。`,`Already shared skills: ${shared}.`,`Kỹ năng đã chia sẻ: ${shared}.`):'';
  const unshare=lfT('撤回角色后，其他项目将不能再选用它。请检查已引用它的流程。已共享的技能仍由能力资产中的共享状态控制，技能更新影响后续载入。','Unsharing removes the role from other projects’ choices. Review workflows already using it. Shared skills follow the sharing setting in Capability assets, and updates apply the next time they load.','Bỏ chia sẻ sẽ khiến dự án khác không thể chọn vai trò này. Hãy kiểm tra các quy trình đang tham chiếu. Những kỹ năng đã chia sẻ vẫn tuân theo trạng thái chia sẻ trong Tài sản năng lực; bản cập nhật sẽ áp dụng ở lần nạp sau.');
  return {sharing,description:[scope,skillsToShare,existing,unshare].filter(Boolean).join(' '),unshare};
}
function confirmRoleSharing(next,previous){
  const impact=roleSharingImpact(next),wasShared=!!previous?.shared;
  if(wasShared===next.shared&&(!next.shared||!impact.sharing))return true;
  return afConfirm({
    title:next.shared?lfT('共享角色','Share role','Chia sẻ vai trò'):lfT('撤回共享角色','Unshare role','Bỏ chia sẻ vai trò'),
    message:next.shared?impact.description:impact.unshare,
    messageLocalized:true,
    confirmText:next.shared?lfT('共享','Share','Chia sẻ'):lfT('取消共享','Unshare','Bỏ chia sẻ')
  });
}
function syncAgentOwnershipUI(a){
  const generic=catalogGeneric(state.workflow);
  const foreign=agentWizardForeign(a);
  const save=$('#agentSave'),cloneBtn=$('#agentClone');
  if(save)save.hidden=foreign;
  if(cloneBtn)cloneBtn.hidden=generic||!foreign;
  const share=$('#agentForm')?.elements?.shared;
  if(share){
    share.disabled=foreign;
    const form=share.form,label=share.closest('label')?.querySelector('small');
    const refresh=()=>{
      if(label){
        label.setAttribute('data-i18n-skip','');
        label.textContent=roleSharingImpact({...a,skills:[...form.querySelectorAll('input[name="skills"]:checked')].map(input=>input.value)}).description;
      }
    };
    if(form.roleSharingListener)form.removeEventListener('change',form.roleSharingListener);
    form.roleSharingListener=event=>{if(event.target.name==='skills')refresh()};
    form.addEventListener('change',form.roleSharingListener);
    refresh();
  }
}
// 「选起点」模板：项目里直接创建，不需要平台先建共享角色再复制。
const agentPresets=[{id:'developer',name:'开发实现',title:'研发工程师',desc:'根据任务书完成代码变更、验证和产物交付',prompt:'你是生产研发工程师。先读取规则、任务输入、上游冻结产物和相关源码；实施最小且完整的变更；运行构建、静态检查和测试；按节点产物契约提交真实证据。不得用自述代替磁盘产物和命令退码。'},{id:'reviewer',name:'独立评审',title:'独立代码审查员',desc:'独立检查正确性、安全性、兼容性和回归风险',prompt:'你是独立审查员，不是实现者。基于代码差异、上游产物和真实验证证据进行审查，明确阻断项、风险和结论；发现问题必须给出具体文件、原因与可执行修复建议。'},{id:'tester',name:'独立测试',title:'独立测试工程师',desc:'覆盖正常、边界、错误和回归路径',prompt:'你是独立测试工程师。根据需求与验收标准设计正常、边界、错误和回归用例，运行真实测试并记录命令、结果、覆盖率与数据清理证据。'},{id:'coordinator',name:'交付协调',title:'交付协调员',desc:'核对 PR、Checkers、Pipeline、验收与关闭证据',prompt:'你是交付协调员。只根据可核验的外部状态和冻结产物推进交付，确保 PR、Checkers、Pipeline、验收和关闭证据完整；任何关键事实缺失时停止并报告。'}];
const AGENT_TABS=['identity','task','gov','assets'];
function setAgentModalMode(mode){
  state.agentModalMode=mode==='create'?'create':'edit';
  const f=$('#agentForm');if(f)f.dataset.agentMode=state.agentModalMode;
}
function closeAgentWizard(){
  $('#agentModal').classList.remove('open');
  if(agentRouteId())history.replaceState(null,'','#/agents');
}
function openAgentWizard(agent=null,initialStep=1,{loaded=false}={}){
  const open=a=>{
    const presetHost=$('#agentPresetHost');if(presetHost)presetHost.dataset.ready='';
    setAgentModalMode(a?.id?'edit':'create');
    if(state.agentModalMode==='create'){state.agentCreatePreset='blank';state.agentIdAuto=true;state.agentIdSuffix=agentSlugSuffix()}
    const preference=state.data.assistantDefaults||{};
    const executorId=preference.executor==='claude-code'?'claude':preference.executor;
    selectAgent(a||{id:'',name:'',version:1,projectId:state.projectFilter||'',shared:false,description:'',prompt:'',executorId,model:preference.model,effort:preference.effort,rules:[],skills:[],mcpServers:[],hooks:[],loop:{enabled:false,maxIterations:3,onExhausted:'fail'},interventions:[],artifactOutputs:[],verification:[]},false);
    resetAgentIdentityErrors();
    if(state.agentModalMode==='create'){syncAgentSlug();setAgentCreateStep(1)}
    else setAgentTab(AGENT_TABS[Math.max(1,Math.min(4,Number(initialStep)||1))-1]);
    $('#agentModal').classList.add('open');
    syncAgentTabIndicators();requestAnimationFrame(()=>syncAgentTabIndicators());
    if(catalogGeneric(state.workflow))loadMCPMarket().then(()=>{const current=workflowAgent(state.selectedAgent)||state.agentDraft||a;if(current){renderAgentAssetsPanel(current);renderAgentSummary()}});
  };
  if(agent?.id && !agent.prompt && !loaded && !catalogGeneric(state.workflow)){
    api(`/api/agents/${encodeURIComponent(agent.id)}`).then(full=>{const i=state.data.agents.findIndex(x=>x.id===full.id);if(i>=0)state.data.agents[i]=full;open(full)}).catch(e=>{toast(e.message,'err');open(agent)});
    return;
  }
  open(agent);
}
function agentSlugSuffix(){return Math.random().toString(36).slice(2,6).padEnd(4,'0')}
function agentSlugFromName(name,suffix){
  const base=String(name||'').toLowerCase().replace(/[^a-z0-9]+/g,'-').replace(/^-+|-+$/g,'').slice(0,32).replace(/-+$/,'')||'role';
  return `${base}-${suffix||agentSlugSuffix()}`;
}
function agentIdTaken(id){
  const key=String(id||'').trim();
  return !!key&&[...(state.data?.agents||[]),...(state.genericTemplateAgents||[])].some(a=>a.id===key);
}
function syncAgentSlug(){
  const f=$('#agentForm');if(!f||state.agentModalMode!=='create')return;
  if(state.agentIdAuto){
    let id=agentSlugFromName(f.elements.name.value,state.agentIdSuffix);
    for(let i=0;i<20&&agentIdTaken(id);i++){state.agentIdSuffix=agentSlugSuffix();id=agentSlugFromName(f.elements.name.value,state.agentIdSuffix)}
    f.elements.id.value=id;
  }
  const preview=$('#agentIdPreview');if(preview)preview.textContent=f.elements.id.value.trim()||'—';
}
function showAgentIdField(message){
  const line=$('#agentIdLine'),field=$('#agentIdField'),err=$('#agentIdError');
  if(line)line.hidden=true;
  if(field)field.hidden=false;
  if(err){err.textContent=message||'';err.hidden=!message}
}
function resetAgentIdentityErrors(){
  const create=state.agentModalMode==='create';
  const line=$('#agentIdLine'),field=$('#agentIdField');
  if(line)line.hidden=!create;
  if(field)field.hidden=true;
  ['#agentNameError','#agentIdError'].forEach(sel=>{const el=$(sel);if(el)el.hidden=true});
}
const agentPresetsVi={
  "developer": {
    "title": "Kỹ sư phần mềm",
    "desc": "Triển khai thay đổi mã, kiểm chứng và bàn giao theo mô tả tác vụ",
    "prompt": "Bạn là kỹ sư phát triển phần mềm production. Đọc quy tắc, đầu vào tác vụ, sản phẩm đầu ra đã chốt từ các bước trước và mã nguồn liên quan. Thực hiện thay đổi tối thiểu nhưng đầy đủ; chạy build, kiểm tra tĩnh và kiểm thử; nộp bằng chứng thực tế theo hợp đồng sản phẩm đầu ra của bước. Không dùng lời tự báo cáo thay cho sản phẩm trên đĩa và mã thoát của lệnh."
  },
  "reviewer": {
    "title": "Chuyên viên rà soát mã độc lập",
    "desc": "Kiểm tra độc lập tính đúng đắn, bảo mật, tương thích và nguy cơ hồi quy",
    "prompt": "Bạn là chuyên viên rà soát độc lập, không phải người triển khai. Rà soát dựa trên diff mã, sản phẩm đầu ra của các bước trước và bằng chứng xác minh thực tế; xác định rõ vấn đề cản trở, rủi ro và kết luận. Khi phát hiện vấn đề, nêu tệp cụ thể, nguyên nhân và đề xuất sửa có thể thực hiện."
  },
  "tester": {
    "title": "Kỹ sư kiểm thử độc lập",
    "desc": "Kiểm thử luồng chuẩn, trường hợp biên, lỗi và hồi quy",
    "prompt": "Bạn là kỹ sư kiểm thử độc lập. Dựa trên yêu cầu và tiêu chí nghiệm thu, thiết kế ca kiểm thử cho luồng chuẩn, trường hợp biên, lỗi và hồi quy. Chạy kiểm thử thực tế, ghi lại lệnh, kết quả, độ phủ và bằng chứng dọn dẹp dữ liệu."
  },
  "coordinator": {
    "title": "Điều phối viên bàn giao",
    "desc": "Kiểm tra PR, các bước kiểm tra, pipeline và bằng chứng nghiệm thu, kết thúc",
    "prompt": "Bạn là điều phối viên bàn giao. Chỉ dựa trên trạng thái bên ngoài có thể xác minh và sản phẩm đầu ra đã chốt để thúc đẩy bàn giao. Đảm bảo đầy đủ bằng chứng về PR, các bước kiểm tra, pipeline, nghiệm thu và kết thúc. Nếu thiếu bất kỳ dữ kiện quan trọng nào, dừng và báo cáo."
  }
};
function agentPresetForLocale(p){
  return p&&window.lfLang?.()==='vi'?{...p,...agentPresetsVi[p.id]}:p;
}
function applyAgentPreset(id){
  const f=$('#agentForm');if(!f)return;
  const prev=agentPresetForLocale(agentPresets.find(x=>x.id===state.agentCreatePreset)),p=agentPresetForLocale(agentPresets.find(x=>x.id===id));
  if(id!=='blank'&&!p)return;
  const fill=(key,next,old)=>{const el=f.elements[key];if(el&&(p||!el.value||el.value===old))el.value=next};
  fill('name',p?.title||'',prev?.title);fill('description',p?.desc||'',prev?.desc);const draft=state.agentDraft;if(draft&&(p||!draft.prompt||draft.prompt===prev?.prompt)){draft.prompt=p?.prompt||'';renderAgentTaskBook(draft)}
  state.agentCreatePreset=id;
  $$('[data-agent-preset]').forEach(b=>{const on=b.dataset.agentPreset===id;b.classList.toggle('active',on);b.setAttribute('aria-pressed',on?'true':'false')});
  if(f.elements.name.value.trim())$('#agentNameError')&&($('#agentNameError').hidden=true);
  syncAgentSlug();renderAgentSummary();
  if(p){const name=window.lfTranslate?.(p.name)||p.name;toast(window.lfLang?.()==='vi'?`Đã áp dụng mẫu “${name}”. Bạn có thể lưu hoặc chỉnh sửa tiếp.`:`已套用「${p.name}」模板，可直接保存或继续调整`)}
}
function showAgentPane(name){
  $('#agentForm')?.querySelectorAll('.wizard-pane').forEach(p=>p.classList.toggle('active',p.dataset.agentPane===name));
  const main=$('#agentForm .as-main');if(main)main.scrollTop=0;
}
function setAgentTab(tab){
  if(!AGENT_TABS.includes(tab))tab='identity';
  state.agentTab=tab;
  state.agentWizardStep=AGENT_TABS.indexOf(tab)+1;
  showAgentPane(tab);
  $$('[data-wizard-steps="agent"] [data-agent-tab]').forEach(b=>b.classList.toggle('on',b.dataset.agentTab===tab));
  if(tab==='gov'&&!$('#agentGovPanel')?.children.length&&state.selectedAgent)renderAgentGovernance(agentWizardSubject());
  syncAgentModalChrome();
  syncTabIndicator($('#agentForm [data-wizard-steps="agent"]'));
}
function validateAgentCreateIdentity(){
  const f=$('#agentForm'),name=f.elements.name.value.trim(),id=f.elements.id.value.trim();
  if(!name){const err=$('#agentNameError');if(err)err.hidden=false;f.elements.name.focus();return false}
  if(!id){showAgentIdField('标识不能为空');f.elements.id.focus();return false}
  if(agentIdTaken(id)){showAgentIdField('标识已存在，请换一个');f.elements.id.focus();return false}
  const idProblem=resourceIdProblem(id);if(idProblem){showAgentIdField(idProblem);f.elements.id.focus();return false}
  return true;
}
function setAgentCreateStep(step){
  let n=Math.max(1,Math.min(3,Number(step)||1));
  if(n===3&&!validateAgentCreateIdentity())n=2;
  state.agentCreateStep=n;
  showAgentPane(n===1?'create-template':n===2?'identity':'create-review');
  $$('[data-wizard-steps="agent-create"] [data-create-step]').forEach(b=>{
    const k=Number(b.dataset.createStep);
    b.classList.toggle('on',k===n);b.classList.toggle('done',k<n);b.disabled=k>n+1;
    const num=b.querySelector('.agent-tab-num');if(num)num.textContent=k<n?'✓':String(k);
  });
  if(n===3)renderAgentCreateReview();
  syncAgentModalChrome();
  syncTabIndicator($('#agentForm [data-wizard-steps="agent-create"]'));
}
function setAgentWizardStep(step){
  if(state.agentModalMode==='create')return setAgentCreateStep(step);
  setAgentTab(AGENT_TABS[Math.max(1,Math.min(4,Number(step)||1))-1]);
}
function renderAgentCreateReview(){
  const host=$('#agentCreateReview'),f=$('#agentForm');if(!host||!f)return;
  const preset=agentPresets.find(x=>x.id===state.agentCreatePreset);
  const executor=f.elements.executorId;
  const cli=executor?.value?(executor.selectedOptions[0]?.textContent||executor.value):'跟随责任人默认执行器';
  const effort=(f.elements.effort?.value||'').trim();
  const rows=[['名称',f.elements.name.value.trim()],['标识',f.elements.id.value.trim()],['起点',preset?.name||'空白'],['CLI · 模型',`${cli} · ${agentEffectiveModel(f)||'未选模型'}${effort?` · ${effort}`:''}`],['职责',f.elements.description.value.trim()||window.lfT('未填写职责','No responsibility entered','Chưa nhập trách nhiệm')]];
  host.innerHTML=rows.map(([k,v])=>`<div><dt>${k}</dt><dd${['名称','标识','职责'].includes(k)?' data-i18n-skip':''}>${escapeHTML(v)}</dd></div>`).join('');
}
function syncAgentModalChrome(){
  const create=state.agentModalMode==='create',step=state.agentCreateStep||1;
  const save=$('#agentSave'),next=$('#agentNext'),prev=$('#agentPrev');
  const foreign=agentWizardForeign(agentWizardSubject());
  if(save){save.hidden=create||foreign;save.textContent='保存'}
  const cloneBtn=$('#agentClone');
  if(cloneBtn)cloneBtn.hidden=catalogGeneric(state.workflow)||!foreign;
  if(next){next.hidden=!create;next.textContent=step===3?'创建':'下一步'}
  if(prev){prev.hidden=!create||step===1;prev.disabled=false}
  const hint=$('#agentStepHint');if(hint)hint.textContent=create?(window.lfLang?.()==='vi'?`Bước ${step}/3`:`第 ${step} 步，共 3 步`):'';
  renderAgentSummary();
}
function agentWizardNext(){
  if(state.agentModalMode!=='create')return;
  if(state.agentCreateStep<3)return setAgentCreateStep(state.agentCreateStep+1);
  if(!validateAgentCreateIdentity())return setAgentCreateStep(2);
  persistAgent($('#agentForm'));
}
function agentWizardPrev(){if(state.agentModalMode==='create')setAgentCreateStep(state.agentCreateStep-1)}
function showCreatedAgent(a){
  setAgentModalMode('edit');
  const presetHost=$('#agentPresetHost');if(presetHost)presetHost.dataset.ready='';
  selectAgent(a,false);
  resetAgentIdentityErrors();
  setAgentTab('task');
  syncAgentTabIndicators();
}
function saveAgent(e){
  e.preventDefault();
  if(state.agentModalMode==='create')return agentWizardNext();
  return persistAgent(e.currentTarget);
}
async function persistAgent(f){
  const creating=state.agentModalMode==='create';
  const executorId=currentAgentExecutorId();
  const changedExecutor=executorId!==storedAgentExecutorId(agentWizardSubject());
  if(executorId&&(creating||changedExecutor)&&!executorConfigured(executorId)){
    toast(executorModelCatalogRequest?'正在检查执行器配置，请稍后再试':'请选用已配置的执行器','err');
    if(creating)setAgentCreateStep(2);
    else setAgentTab('identity');
    return null;
  }
  const model=agentEffectiveModel(f);
  if(executorId&&(creating||changedExecutor||f.elements.modelChoice?.value===AGENT_CUSTOM_MODEL)&&(!model||model==='default')){
    toast('请选择模型或填写模型 ID','err');
    if(creating)setAgentCreateStep(2);
    else setAgentTab('identity');
    return null;
  }
  if(state.agentSaving)return null;
  state.agentSaving=true;
  try{return await persistAgentRequest(f,creating)}finally{state.agentSaving=false}
}
// MR gates are checked by the platform and carry no commands; every other
// gate is saved as a command gate and dropped while it has no command.
function agentGatesForSave(gates){return (gates||[]).map((gate,i)=>{const base={id:gate.id||`gate-${i+1}`,name:gate.name||`门禁 ${i+1}`,stage:'after_execution',required:true,onFailure:['loop','reject','fail','human'].includes(gate.onFailure)?gate.onFailure:'loop'};return gate.mode==='mr'?{...base,mode:'mr'}:{...base,mode:'command',commands:(gate.commands||[]).map(c=>String(c||'').trim()).filter(Boolean),executionScope:gate.executionScope==='repositories'?'repositories':'run'}}).filter(g=>g.mode==='mr'||g.commands.length)}
async function persistAgentRequest(f,creating){const existing=state.data.agents.find(a=>a.id===f.elements.id.value);if(!catalogGeneric(state.workflow)&&existing&&catalogForeign(existing.projectId))return toast('这是其他项目的共享角色，请先复制到本项目再改');if(!catalogGeneric(state.workflow)&&agentPlatformLocked(existing))return toast(agentTr('这是平台角色，只有平台管理员可以修改，请先复制到本项目再改','This is a platform role. Only platform administrators can edit it; copy it into this project first.','Đây là vai trò nền tảng, chỉ quản trị viên nền tảng mới có thể chỉnh sửa. Hãy sao chép vào dự án này trước.'));const checked=name=>[...f.querySelectorAll(`input[name="${name}"]:checked`)].map(x=>x.value);const draft=readAgentDraft(f);const artifacts=draft.artifactOutputs.map((x,i)=>({name:x.name||`artifact-${i+1}`,path:x.path||'result.md',mediaType:x.path?.endsWith('.json')?'application/json':(x.mediaType||'text/markdown'),required:!!x.required})),verification=agentGatesForSave(draft.verification),hooks=(draft.hooks||[]).map((h,i)=>({id:String(h.id||`hook-${i+1}`).trim(),name:String(h.name||`Hook ${i+1}`).trim(),event:h.event||'PreToolUse',matcher:String(h.matcher||'').trim(),language:h.language==='python'?'python':'shell',script:String(h.script||'').trim(),timeoutSec:Number(h.timeoutSec)||10,executionScope:h.executionScope==='repositories'?'repositories':'run'})).filter(h=>h.script),interventions=[];if(f.elements.interventionAfter?.checked)interventions.push({id:'human-review',name:'人工结果复核',stage:'after_execution',required:true});if(f.elements.interventionPublish?.checked)interventions.push({id:'publish-approval',name:'产物发布确认',stage:'before_publish',required:true});const a={id:f.elements.id.value.trim(),name:agentNameForSave(f,creating),version:(existing?.version||0)+1,projectId:existing?(existing.projectId||state.projectFilter||''):(state.projectFilter||''),shared:!!f.elements.shared?.checked,description:f.elements.description.value,prompt:draft.prompt,executorId:f.elements.executorId?.value||'',model:agentEffectiveModel(f),effort:f.elements.effort?.value||'',rules:checked('rules'),skills:checked('skills'),mcpServers:checked('mcpServers'),platformMcp:!!f.elements.platformMcp?.checked,knowledgeBase:!!f.elements.knowledgeBase?.checked,hooks,loop:{enabled:!!f.elements.loopEnabled?.checked,maxIterations:Number(f.elements.loopMaxIterations?.value)||1,exitCondition:'all_gates_pass',onExhausted:f.elements.loopOnExhausted?.value||'fail',feedbackPrompt:f.elements.loopFeedbackPrompt?.value||''},interventions,artifactOutputs:artifacts,verification};if(!a.id||!a.name)return toast('标识和名称不能为空');if(catalogGeneric(state.workflow)){if(!isPlatformAdmin())return toast('只有平台管理员可以编辑通用模板角色');const bundled=workflowAgent(a.id);if(!bundled)return toast('该角色不属于当前通用模板');a.projectId='';a.shared=false;a.rules=bundled.rules||[];a.skills=bundled.skills||[];a.mcpServers=f.querySelectorAll('input[name="mcpServers"]').length?checked('mcpServers'):(bundled.mcpServers||[]);a.hooks=Array.isArray(bundled.hooks)?bundled.hooks:a.hooks;a.version=bundled.version||0;try{const saved=await api(`/api/workflows/${encodeURIComponent(state.workflow.id)}/agents`,{method:'PUT',body:JSON.stringify(a)});const list=state.genericTemplateAgents||[];const gi=list.findIndex(x=>x.id===saved.id);if(gi>=0)list[gi]=saved;else list.push(saved);state.genericTemplateAgents=list;state.selectedAgent=saved.id;state.agentDraft=null;$('#agentModal').classList.remove('open');renderCanvas();renderProperties();toast('通用模板角色已保存，所有项目下次运行生效');}catch(err){toast(err.message)}return;}try{await api('/api/agents',{method:'PUT',body:JSON.stringify(a)});const i=state.data.agents.findIndex(x=>x.id===a.id);if(i>=0)state.data.agents[i]=a;else state.data.agents.push(a);if(a.shared){(state.data.rules||[]).forEach(item=>{if(a.rules.includes(item.id)&&item.projectId===a.projectId)item.shared=true});(state.data.skills||[]).forEach(item=>{if(a.skills.includes(item.id)&&item.projectId===a.projectId)item.shared=true})}state.selectedAgent=a.id;state.agentDraft=null;if(creating){state.agentScope='project';renderAgents();renderWorkflowMeta();renderCanvas();toast('Agent 新版本已保存');showCreatedAgent(a);return a}closeAgentWizard();renderAgents();renderCanvas();toast('Agent 新版本已保存');return a}catch(err){toast(err.message)}return null}
async function deleteAgent(id){
  const a=(state.data.agents||[]).find(x=>x.id===id);
  if(!a)return toast('角色不存在或已删除');
  if(!await afConfirm({title:agentCopy('删除角色确认','Xác nhận xóa vai trò'),messageLocalized:agentVI(),message:agentCopy(`确认删除角色「${a.name}」？此操作不可恢复。`,`Xóa vai trò “${a.name}”? Thao tác này không thể hoàn tác.`),confirmText:agentCopy('确认删除','Xác nhận xóa'),isDanger:true}))return;
  try{
    await api(`/api/agents/${encodeURIComponent(id)}`,{method:'DELETE'});
    state.data.agents=state.data.agents.filter(x=>x.id!==id);
    if(state.selectedAgent===id)state.selectedAgent=null;
    if(state.agentDraft&&state.agentDraft.id===id)state.agentDraft=null;
    renderAgents();renderCanvas();
    toast('角色已删除')
  }catch(e){toast(e.message||'删除失败')}
}
async function cloneAgent(id){
  const src=id?(state.data.agents||[]).find(a=>a.id===id):state.data.agents.find(a=>a.id===state.selectedAgent);
  if(!src?.id)return toast('先选择一个角色');
  const name=await afPrompt({title:agentCopy('复制角色','Sao chép vai trò'),message:agentCopy('请输入复制后的角色名称：','Nhập tên vai trò mới:'),defaultValue:agentCopy(`${src.name} - 副本`,`${agentPublicRoleDisplayName(src)} - Bản sao`)});
  if(!name)return;
  try{
    const copied=await api(`/api/agents/${encodeURIComponent(src.id)}/clone`,{method:'POST',body:JSON.stringify({id:uid('agent'),name,projectId:state.projectFilter||''})});
    const [mcps,rules,skills]=await Promise.all([api('/api/mcp-servers',{silent:true}),api('/api/rules',{silent:true}),api('/api/skills',{silent:true})]);state.data.mcpServers=mcps;state.data.rules=rules;state.data.skills=skills;
    const i=state.data.agents.findIndex(a=>a.id===copied.id);
    if(i>=0)state.data.agents[i]=copied;else state.data.agents.unshift(copied);
    state.agentScope='project';
    renderAgents();
    openAgentWizard(copied);
    toast('已复制到本项目，可继续改');
  }catch(e){toast(e.message)}
}
