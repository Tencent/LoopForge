// Flow designer chrome: line icon set, node palette and the LOOP switcher.
const flowPalette=(()=>{
  const COLLAPSE_KEY='agentflow.flowPaletteCollapsed',MIME='application/x-agentflow-node';
  const ICONS={
    search:'<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>',
    chev:'<path d="m6 9 6 6 6-6"/>',chevr:'<path d="m9 6 6 6-6 6"/>',
    workflow:'<rect x="3" y="3" width="7" height="7" rx="2"/><rect x="14" y="14" width="7" height="7" rx="2"/><path d="M6.5 10v3a2 2 0 0 0 2 2H14"/>',
    box:'<path d="M21 8 12 3 3 8v8l9 5 9-5z"/><path d="m3 8 9 5 9-5M12 13v8"/>',
    plus:'<path d="M12 5v14M5 12h14"/>',minus:'<path d="M5 12h14"/>',
    history:'<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5M12 7v5l3 2"/>',
    sliders:'<path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12"/><circle cx="16" cy="6" r="2"/><circle cx="10" cy="12" r="2"/><circle cx="18" cy="18" r="2"/>',
    check:'<path d="M20 6 9 17l-5-5"/>',upload:'<path d="M12 15V4M7 9l5-5 5 5M5 20h14"/>',
    panel:'<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M9 4v16"/>',
    hand:'<path d="M18 11V6a2 2 0 0 0-4 0M14 10V4a2 2 0 0 0-4 0v2M10 10.5V6a2 2 0 0 0-4 0v8"/><path d="M18 8a2 2 0 1 1 4 0v6a8 8 0 0 1-8 8h-2c-2.8 0-4.5-.9-6-2.4l-3.6-3.6a2 2 0 0 1 2.8-2.8L7 15"/>',
    bot:'<rect x="4" y="8" width="16" height="12" rx="3"/><path d="M12 8V4M9 13v2M15 13v2M2 14h2M20 14h2"/>',
    terminal:'<path d="m5 7 5 5-5 5M12 17h7"/>',
    layers:'<path d="m12 3 9 5-9 5-9-5z"/><path d="m3 13 9 5 9-5"/>',
    eye:'<path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
    shield:'<path d="M12 21s7.5-3.6 7.5-9.5V5.5L12 3 4.5 5.5v6C4.5 17.4 12 21 12 21z"/><path d="m9 12 2 2 4-4"/>',
    grip:'<circle cx="9" cy="6" r="1"/><circle cx="15" cy="6" r="1"/><circle cx="9" cy="12" r="1"/><circle cx="15" cy="12" r="1"/><circle cx="9" cy="18" r="1"/><circle cx="15" cy="18" r="1"/>',
    more:'<circle cx="5" cy="12" r="1.2"/><circle cx="12" cy="12" r="1.2"/><circle cx="19" cy="12" r="1.2"/>',
    undo:'<path d="M9 14 4 9l5-5"/><path d="M4 9h10.5a5.5 5.5 0 0 1 0 11H11"/>',
    redo:'<path d="m15 14 5-5-5-5"/><path d="M20 9H9.5a5.5 5.5 0 0 0 0 11H13"/>',
    fit:'<path d="M8 3H5a2 2 0 0 0-2 2v3M16 3h3a2 2 0 0 1 2 2v3M3 16v3a2 2 0 0 0 2 2h3M21 16v3a2 2 0 0 1-2 2h-3"/>',
    layout:'<rect x="3" y="4" width="6" height="5" rx="1.5"/><rect x="15" y="4" width="6" height="5" rx="1.5"/><rect x="9" y="15" width="6" height="5" rx="1.5"/><path d="M6 9v2a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2V9M12 13v2"/>',
    map:'<path d="m3 6 6-2 6 2 6-2v14l-6 2-6-2-6 2z"/><path d="M9 4v14M15 6v14"/>',
    sparkles:'<path d="M12 3.5 13.8 9 19.5 11 13.8 13 12 18.5 10.2 13 4.5 11 10.2 9z"/><path d="M19 3v3M17.5 4.5h3"/>',
    trash:'<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>',
    x:'<path d="M18 6 6 18M6 6l12 12"/>',
    pencil:'<path d="M4 20h4L19 9a2.8 2.8 0 0 0-4-4L4 16z"/>',
    type:'<path d="M5 7V5h14v2M9 19h6M12 5v14"/>',
    copy:'<rect x="9" y="9" width="11" height="11" rx="2.5"/><path d="M5 15a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2"/>',
    stop:'<rect x="6" y="6" width="12" height="12" rx="2.5"/>',
    rotate:'<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/>',
    info:'<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h0"/>',
    link:'<path d="M7 17 17 7M9 7h8v8"/>',
    file:'<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/>',
    code:'<path d="m8 8-4 4 4 4M16 8l4 4-4 4"/>',
    arrowUp:'<path d="M12 19V5M6 11l6-6 6 6"/>'
  };
  function icon(name,size=16,stroke=1.8){
    return `<svg class="fd-ic" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${stroke}" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name]||''}</svg>`;
  }
  function paint(root){
    (root||document).querySelectorAll('[data-fd-ic]').forEach(el=>{
      if(el.dataset.fdPainted===el.dataset.fdIc)return;
      el.querySelector(':scope>svg.fd-ic')?.remove();
      el.insertAdjacentHTML('afterbegin',icon(el.dataset.fdIc,Number(el.dataset.s)||16));
      el.dataset.fdPainted=el.dataset.fdIc;
    });
  }
  // Stable per-role tint so the same role keeps its colour across nodes.
  const ROLE_TINTS=['79 107 255','236 72 153','16 163 127','217 119 6','139 92 246','14 165 233','220 38 38','101 163 13'];
  function roleTint(id){let h=0;for(const ch of String(id||''))h=(h*31+ch.charCodeAt(0))>>>0;return ROLE_TINTS[h%ROLE_TINTS.length]}
  const initial=name=>(Array.from(String(name||'?').trim())[0]||'?').toUpperCase();
  const matches=(q,...texts)=>!q||texts.join(' ').toLowerCase().includes(q);

  const PAGE_SIZE=6;
  const byId=id=>document.getElementById(id);
  const normalize=value=>String(value||'').normalize('NFKC').toLowerCase().trim();
  const words=value=>normalize(value).split(/\s+/).filter(Boolean);
  const containsWords=(value,terms)=>terms.every(term=>value.includes(term));
  const baseNodes={
    script:['脚本','Script','运行 Shell 或 Python 命令','Run a Shell or Python command'],
    sop:['子 LOOP','Sub-LOOP','跑完另一条流程再继续','Run another workflow before continuing'],
    preview:['预览构建','Preview','构建静态站点并归档','Build and archive a static site'],
    approval:['人工门禁','Approval','停下等待人工确认','Pause for human approval'],
  };
  let activeWorkflow='',scope='all',page=0,usage='';
  function usageKey(){return JSON.stringify((state.workflow?.nodes||[]).filter(n=>n.agentId).map(n=>[n.agentId,n.name]))}
  function refreshUsage(){if(usage!==usageKey())render()}
  function labelled(button,text){
    button.setAttribute('aria-label',text);
    button.title=text;
  }
  function syncCollapse(){
    const collapsed=byId('flowPalette').classList.contains('collapsed'),btn=byId('flowPaletteCollapse');
    btn.dataset.tip=collapsed?lfT('展开节点库','Open node library'):lfT('收起节点库','Collapse node library');
    btn.setAttribute('aria-expanded',String(!collapsed));
    btn.setAttribute('aria-label',btn.dataset.tip);
  }
  function roleResults(available,terms){
    const generic=catalogGeneric(state.workflow),projectId=state.workflow?.projectId||state.projectFilter||'';
    const used=new Set((state.workflow?.nodes||[]).map(n=>n.agentId).filter(Boolean));
    const owners=agentOwnerLabels(available);
    const executors=new Map((state.data?.executors||[]).map(x=>[x.id,x]));
    const projects=new Map((state.data?.projects||[]).map(p=>[p.id,p.name]));
    const nodes=terms.length?agentReferenceNodes():new Map();
    const choices=available.map(a=>{
      const id=a.id,name=a.name||id,exec=executors.get(a.executorId);
      const model=a.model||exec?.model||exec?.name||lfT('未选模型','No model');
      const local=generic||a.projectId===projectId;
      const origin=generic?lfT('通用模板','Template'):local?lfT('本项目','Project'):projects.get(a.projectId)||a.projectId;
      const owner=owners.get(id);
      const shared=local?'':lfT('共享自 ','Shared by ')+origin;
      const detail=owner?[owner,model,shared].filter(Boolean).join(' · '):a.description?.trim()||model;
      const info=[name,owner,a.description,model,origin,id].filter(Boolean);
      const searchable=terms.length?normalize([...info,a.executorId,exec?.name,...(nodes.get(id)||[]).map(n=>n.name||n.id)].join(' ')):'';
      return {id,name,local,origin,detail,owner,used:used.has(id),searchable,
        tip:owner?name+' · '+detail:name,
        tooltip:[...new Set([name,owner,model,shared,a.description,id].filter(Boolean))].join(' · ')};
    });
    const filters=[['all',lfT('全部','All')]];
    if(choices.some(role=>role.used))filters.push(['used',lfT('已用','In use')]);
    if(choices.some(role=>!role.local)){
      if(choices.some(role=>role.local))filters.push(['local',lfT('本项目','Project')]);
      filters.push(['shared',lfT('共享','Shared')]);
    }
    if(!filters.some(([key])=>scope===key))scope='all';
    const roles=choices.filter(role=>containsWords(role.searchable,terms)&&
      (scope==='all'||(scope==='used'?role.used:scope==='shared'?!role.local:role.local)));
    // Prefer an exact name or ID, then the roles already in this draft.
    const query=terms.join(' ');
    function rank(role){
      if(query&&(normalize(role.name)===query||normalize(role.id)===query))return 0;
      if(query&&normalize(role.name).startsWith(query))return 1;
      return role.used?2:role.local?3:4;
    }
    for(const role of roles)role.rank=rank(role);
    roles.sort((a,b)=>a.rank-b.rank);
    return {filters,roles};
  }
  function roleCard(role){
    const {id,name,detail,owner,used,local,origin,tip,tooltip}=role;
    const source=local||owner?'':`<span class="fd-source" data-i18n-skip>${escapeHTML(origin)}</span>`;
    const marker=used?`<span class="fd-in-use" aria-label="${lfT('当前流程已使用','Used in this workflow')}">${icon('workflow',13)}</span>`:'';
    return `<div class="fd-pal-item" role="button" tabindex="0" draggable="true" data-add="agent" data-agent-id="${escapeHTML(id)}" data-tip="${escapeHTML(tip)}" title="${escapeHTML(tooltip)}" aria-label="${escapeHTML(tooltip)}">
      <span class="fd-tile" data-i18n-skip style="--tint:${roleTint(id)}">${escapeHTML(initial(name))}</span>
      <div class="fd-pal-text"><b data-i18n-skip>${escapeHTML(name)}</b><small data-i18n-skip${owner?' class="fd-pal-disambiguation"':''}>${escapeHTML(detail)}</small></div>
      ${source}${marker}<span class="fd-grip">${icon('grip',14)}</span></div>`;
  }
  function canCreateRole(){
    return !!state.workflow&&!flowReadOnly()&&!catalogGeneric(state.workflow)&&state.projectFilter===state.workflow.projectId;
  }
  function emptyRoles(canCreate){
    const loading=workflowRolesLoading(),generic=catalogGeneric(state.workflow);
    const title=loading?lfT('正在读取角色…','Loading roles…'):!state.workflow?lfT('先选择一条 LOOP','Select a LOOP first'):generic?
      lfT('模板中没有角色','No roles in this template'):lfT('还没有可用角色','No roles available');
    const create=canCreate&&!loading?`<p>${lfT('创建角色后，点击或拖入画布。','Create a developer, tester or reviewer to add to your workflow.')}</p>
      <button type="button" class="fd-btn sm" data-pal-new>${icon('plus',14)}${lfT('创建角色','Create role')}</button>`:'';
    return `<div class="fd-pal-none"><span class="fd-tile t-agent">${icon('bot',18)}</span><b>${title}</b>${create}</div>`;
  }
  function render(){
    const host=byId('flowPaletteRoles');if(!host)return;
    const input=byId('flowPaletteQ'),key=JSON.stringify([state.projectFilter,state.workflow?.id]);
    if(activeWorkflow!==key){scope='all';page=0;input.value='';activeWorkflow=key}
    usage=usageKey();
    const terms=words(input.value),available=workflowAgents(),{filters,roles}=roleResults(available,terms);
    const pal=byId('flowPalette'),readonly=flowReadOnly(),canCreate=canCreateRole();
    pal.classList.toggle('readonly',readonly);
    pal.setAttribute('aria-label',lfT('节点库','Node library'));
    syncCollapse();
    byId('flowPaletteTitle').textContent=lfT('节点库','Node library');
    byId('flowPaletteBase').textContent=lfT('基础节点','Basic nodes');
    byId('flowPaletteRoleLabel').textContent=lfT('AI 角色','AI roles');
    input.placeholder=lfT('搜索节点、角色或模型','Find nodes, roles, models');
    input.setAttribute('aria-label',input.placeholder);
    const scopes=byId('flowPaletteScopes'),prevScope=scopes.contains(document.activeElement)?document.activeElement.dataset.scope:null;
    scopes.hidden=filters.length<2;
    scopes.setAttribute('aria-label',lfT('筛选角色','Filter roles'));
    const scopeHTML=filters.map(([key,title])=>`<button type="button" data-scope="${key}" aria-pressed="${scope===key}">${title}</button>`).join('');
    if(scopes.innerHTML!==scopeHTML)scopes.innerHTML=scopeHTML;
    if(filters.some(([key])=>key===prevScope)&&!scopes.hidden)scopes.querySelector(`[data-scope="${prevScope}"]`)?.focus({preventScroll:true});
    const add=byId('flowPaletteNew');add.hidden=!canCreate||!available.length;
    labelled(add,lfT('创建角色','Create role'));
    labelled(byId('flowPaletteFind'),lfT('查找 AI 角色','Find AI roles'));
    const pages=Math.ceil(roles.length/PAGE_SIZE);
    page=Math.max(0,Math.min(page,pages-1));
    byId('flowPaletteRoleCount').textContent=String(roles.length);
    host.innerHTML=available.length?roles.slice(page*PAGE_SIZE,(page+1)*PAGE_SIZE).map(roleCard).join(''):terms.length?'':emptyRoles(canCreate);
    const pager=byId('flowPalettePages');
    pager.hidden=pages<=1;
    const jump=byId('flowPalettePage');
    jump.value=String(page+1);
    jump.max=String(Math.max(1,pages));
    labelled(jump,lfT('跳转到角色页','Go to role page'));
    pager.querySelector('output').textContent='/ '+pages;
    pager.querySelectorAll('button').forEach((button,index)=>{
      button.disabled=index===0?page===0:page+1>=pages;
      labelled(button,index===0?lfT('上一页角色','Previous roles'):lfT('下一页角色','Next roles'));
    });
    let controls=0;
    pal.querySelectorAll('.fd-pal-grid .fd-pal-item').forEach(item=>{
      const copy=baseNodes[item.dataset.add];
      const name=lfT(copy[0],copy[1]);
      item.querySelector('b').textContent=name;
      labelled(item,name+' · '+lfT(copy[2],copy[3]));
      item.hidden=!containsWords(normalize(copy.join(' ')),terms);
      if(!item.hidden)controls++;
    });
    pal.querySelector('[data-pal-group="control"]').hidden=!controls;
    pal.querySelector('[data-pal-group="role"]').hidden=!!terms.length&&!roles.length&&scope==='all'&&!!controls;
    const empty=byId('flowPaletteEmpty');
    empty.hidden=!!roles.length||(!terms.length&&scope==='all')||!!controls&&scope==='all';
    pal.querySelector('[data-pal-group="role"]').classList.toggle('no-match',!empty.hidden);
    const label=scope==='all'?lfT(`没有匹配“${input.value}”的节点或角色`,`No nodes match “${input.value}”`):lfT('当前分类没有匹配的角色','No matching roles in this filter');
    empty.innerHTML=empty.hidden?'':`<span data-i18n-skip>${escapeHTML(label)}</span><button type="button" data-pal-reset class="fd-link">${lfT('清除筛选','Clear filters')}</button>`;
    pal.querySelectorAll('.fd-pal-item').forEach(item=>{
      item.setAttribute('aria-disabled',String(readonly));item.draggable=!readonly;
    });
    pal.querySelector('.fd-pal-foot span:last-child').textContent=readonly?lfT('当前流程只读','Read-only workflow'):lfT('点击添加，或拖到画布','Click to add or drag to canvas');
  }
  function payload(el){return el.dataset.agentId?{type:'agent',agentId:el.dataset.agentId}:{type:el.dataset.add}}
  function setCollapsed(on){
    const pal=byId('flowPalette'),tight=byId('flowBody').classList.contains('fd-narrow')||byId('flowStageWrap').classList.contains('has-drawer');
    pal.classList.toggle('floating',!on&&tight);
    pal.classList.toggle('collapsed',on);
    if(!tight)localStorage.setItem(COLLAPSE_KEY,on?'1':'0');
    if(on&&byId('flowPaletteQ').value){byId('flowPaletteQ').value='';page=0;render()}
    syncCollapse();
    if(!tight)flowViewport.paletteToggled();
    setTimeout(()=>flowViewport.layoutTight(),220);
  }
  function dismissOverlay(){
    if(byId('flowPalette').classList.contains('floating'))setCollapsed(true);
  }
  function insert(item,at){
    if(flowReadOnly()){toast(flowReadOnlyReason());return}
    if(item?.type==='agent'){
      if(!workflowAgents().some(a=>a.id===item.agentId))return;
    }else if(!Object.hasOwn(baseNodes,item?.type))return;
    dismissOverlay();
    addNode(item.type,{agentId:item.type==='agent'?item.agentId:undefined,at});
  }
  function bindDrop(){
    const c=document.getElementById('canvas');if(!c)return;
    const accepts=e=>[...(e.dataTransfer?.types||[])].includes(MIME)&&!flowReadOnly();
    c.addEventListener('dragover',e=>{if(!accepts(e))return;e.preventDefault();e.dataTransfer.dropEffect='copy';c.classList.add('dragover')});
    c.addEventListener('dragleave',e=>{if(!c.contains(e.relatedTarget))c.classList.remove('dragover')});
    c.addEventListener('drop',e=>{
      c.classList.remove('dragover');
      const raw=e.dataTransfer?.getData(MIME);if(!raw)return;
      e.preventDefault();
      let item;try{item=JSON.parse(raw)}catch{return}
      const w=flowViewport.toWorld(e.clientX,e.clientY);
      insert(item,{x:w.x-122,y:w.y-28});
    });
  }
  function bind(){
    const body=document.getElementById('flowPaletteBody');if(!body||body.dataset.bound)return;
    body.dataset.bound='1';
    const pal=document.getElementById('flowPalette');
    if(localStorage.getItem(COLLAPSE_KEY)==='1')pal?.classList.add('collapsed');
    const input=byId('flowPaletteQ');
    function refresh(){render();byId('flowPaletteRoles').scrollTop=0;body.scrollTop=0}
    function reset(){input.value='';scope='all';page=0;refresh();input.focus()}
    input.addEventListener('input',()=>{page=0;refresh()});
    const jump=byId('flowPalettePage');
    function goToPage(){
      const previous=page;
      if(Number.isInteger(jump.valueAsNumber))page=Math.max(0,Math.min(Number(jump.max),jump.valueAsNumber)-1);
      jump.value=String(page+1);
      if(previous!==page)refresh();
    }
    jump.addEventListener('change',goToPage);
    jump.addEventListener('keydown',e=>{
      if(e.key==='Enter'&&!e.isComposing&&e.keyCode!==229){e.preventDefault();goToPage();jump.select()}
    });
    byId('flowPaletteCollapse').addEventListener('click',()=>setCollapsed(!pal.classList.contains('collapsed')));
    byId('flowPaletteFind').addEventListener('click',()=>{setCollapsed(false);input.focus()});
    document.addEventListener('pointerdown',e=>{if(!pal.contains(e.target))dismissOverlay()});
    body.addEventListener('click',e=>{
      if(e.target.closest('[data-pal-new]')){
        if(canCreateRole()){dismissOverlay();openAgentWizard()}
        return;
      }
      if(e.target.closest('[data-pal-reset]'))return reset();
      const filter=e.target.closest('[data-scope]');
      if(filter){scope=filter.dataset.scope;page=0;refresh();return}
      const turn=e.target.closest('[data-page]');
      if(turn){
        page+=Number(turn.dataset.page);refresh();
        if(turn.disabled)byId('flowPaletteRoles').querySelector('.fd-pal-item')?.focus();
        return;
      }
      const item=e.target.closest('.fd-pal-item');if(item)insert(payload(item));
    });
    pal.addEventListener('keydown',e=>{
      if(e.isComposing||e.keyCode===229||e.altKey||e.metaKey||e.ctrlKey)return;
      if(e.key==='Escape'){
        if(pal.classList.contains('collapsed'))return;
        if(input.value||scope!=='all')reset();
        else if(pal.classList.contains('floating')){dismissOverlay();byId('flowPaletteFind').focus()}
        else return;
        e.preventDefault();e.stopPropagation();return;
      }
      const item=e.target.closest('.fd-pal-item');
      if(item&&(e.key==='Enter'||e.key===' ')){e.preventDefault();item.click();return}
      if(!item&&e.target!==input)return;
      if(!['ArrowUp','ArrowDown','Home','End','Enter'].includes(e.key))return;
      if(!item&&(e.key==='Home'||e.key==='End'))return;
      const items=[...body.querySelectorAll('.fd-pal-item')].filter(el=>el.getClientRects().length);
      if(!items.length)return;
      e.preventDefault();e.stopPropagation();
      if(e.key==='Enter'&&input.value.trim()){items[0].click();return}
      const i=items.indexOf(item),last=items.length-1;
      if(e.key==='ArrowUp'&&i===0&&!pal.classList.contains('collapsed')){input.focus();return}
      const index=e.key==='Home'?0:e.key==='End'?last:e.key==='ArrowUp'?(i<=0?last:i-1):Math.min(last,i+1);
      items[index].focus();
    });
    body.addEventListener('dragstart',e=>{
      const item=e.target.closest('.fd-pal-item');if(!item)return;
      if(flowReadOnly()){e.preventDefault();toast(flowReadOnlyReason());return}
      e.dataTransfer.setData(MIME,JSON.stringify(payload(item)));
      e.dataTransfer.effectAllowed='copy';
    });
    bindDrop();
    bindSwitcher();
    paint(document.getElementById('flowView'));
    render();
  }

  // ---- LOOP switcher ----
  function workflowStatus(w){
    if(catalogGeneric(w))return {cls:'ro',label:'只读模板'};
    if(catalogForeign(w.projectId))return {cls:'ro',label:'共享 · 只读'};
    if(w.status==='published')return {cls:'ok',label:'已发布'};
    if(w.status==='archived')return {cls:'ro',label:'已归档'};
    return {cls:'draft',label:'草稿'};
  }
  function switcherGroups(){
    const wf=state.workflow,listed=catalogWorkflows(),generic=(state.data?.workflows||[]).filter(catalogGeneric);
    const own=listed.filter(w=>!catalogForeign(w.projectId)),shared=listed.filter(w=>catalogForeign(w.projectId));
    if(wf&&!listed.some(w=>w.id===wf.id)&&!generic.some(w=>w.id===wf.id))own.unshift(wf);
    return [{title:'本项目',items:own},{title:'共享给本项目',items:shared},{title:'通用模板 · 只读',items:generic}];
  }
  function renderSwitcher(){
    const host=document.getElementById('flowSwitchList');if(!host)return;
    const q=(document.getElementById('flowSwitchQ')?.value||'').trim().toLowerCase(),cur=state.workflow?.id;
    host.innerHTML=switcherGroups().map(g=>{
      const items=g.items.filter(w=>matches(q,w.name||'',w.id||''));
      if(!items.length)return '';
      return `<div class="fd-pop-gh">${escapeHTML(g.title)}</div>`+items.map(w=>{
        const status=workflowStatus(w),current=w.id===cur,name=w.name||'未命名 LOOP';
        const meta=[status.label,workflowVersionLabel(w),`${(w.nodes||[]).length} 步`].filter(Boolean).join(' · ');
        return `<button type="button" class="fd-pop-item ${current?'cur':''}" role="option" aria-selected="${current}" data-switch-workflow="${escapeHTML(w.id)}"><span class="fd-sd ${status.cls}"></span><span class="fd-pop-text"><span class="fd-pop-title"><b${w.name?' data-i18n-skip':''}>${escapeHTML(name)}</b><span class="fd-pop-copy" role="button" tabindex="0" data-copy-sop-name="${escapeHTML(name)}" aria-label="复制 LOOP 名称" title="复制 LOOP 名称">${icon('copy',14,1.7)}</span></span><small>${escapeHTML(meta)}</small></span>${current?`<span class="fd-ck">${icon('check',15,2.2)}</span>`:''}</button>`;
      }).join('');
    }).join('')||`<div class="fd-pal-empty">没有匹配的 LOOP</div>`;
  }
  function isSwitcherOpen(){const p=document.getElementById('flowSwitchPop');return !!p&&!p.hidden}
  function setSwitcher(open){
    const pop=document.getElementById('flowSwitchPop');if(!pop)return false;
    const was=!pop.hidden;pop.hidden=!open;
    document.getElementById('flowIdent')?.classList.toggle('open',open);
    document.getElementById('flowSwitch')?.setAttribute('aria-expanded',String(open));
    if(open){const q=document.getElementById('flowSwitchQ');if(q)q.value='';renderSwitcher();setTimeout(()=>q?.focus(),0)}
    return was!==open;
  }
  function closeSwitcher(){return isSwitcherOpen()&&setSwitcher(false)}
  function bindSwitcher(){
    const ident=document.getElementById('flowIdent');if(!ident)return;
    ident.addEventListener('click',e=>{if(e.target.closest('#sandboxChip,#copyWorkflowName'))return;setSwitcher(!isSwitcherOpen())});
    document.getElementById('copyWorkflowName')?.addEventListener('click',e=>{
      e.preventDefault();e.stopPropagation();
      const name=(state.workflow?.name||'').trim()||'未命名流程';
      if(!state.workflow||typeof copyText!=='function')return;
      copyText(name,'LOOP 名称已复制');
    });
    const q=document.getElementById('flowSwitchQ');
    q?.addEventListener('input',renderSwitcher);
    q?.addEventListener('keydown',e=>{if(e.key==='Enter'&&!e.isComposing&&e.keyCode!==229){e.preventDefault();document.querySelector('#flowSwitchList [data-switch-workflow]')?.click()}});
    document.getElementById('flowSwitchList')?.addEventListener('click',e=>{
      const copy=e.target.closest('[data-copy-sop-name]');
      if(copy){
        e.preventDefault();e.stopPropagation();
        const name=(copy.getAttribute('data-copy-sop-name')||'').trim()||'未命名流程';
        if(typeof copyText==='function')copyText(name,'LOOP 名称已复制');
        return;
      }
      const item=e.target.closest('[data-switch-workflow]');if(!item)return;
      setSwitcher(false);
      if(item.dataset.switchWorkflow!==state.workflow?.id)switchFlowWorkflow(item.dataset.switchWorkflow);
    });
    document.getElementById('flowSwitchList')?.addEventListener('keydown',e=>{
      const copy=e.target.closest?.('[data-copy-sop-name]');
      if(!copy||(e.key!=='Enter'&&e.key!==' '))return;
      e.preventDefault();e.stopPropagation();
      copy.click();
    });
    document.getElementById('newSOPFromFlow')?.addEventListener('click',()=>{
      setSwitcher(false);openSOPWizard();
      const blank=document.querySelector('#sopTemplateChoices input[value="blank"]');
      if(blank){blank.checked=true;blank.dispatchEvent(new Event('change'))}
    });
    document.getElementById('flowFromTemplate')?.addEventListener('click',()=>{setSwitcher(false);openSOPWizard()});
    document.addEventListener('pointerdown',e=>{if(isSwitcherOpen()&&!e.target.closest('#flowSwitchPop,#flowIdent'))setSwitcher(false)});
  }
  return {icon,paint,render,bind,refreshUsage,syncCollapse,roleTint,initial,renderSwitcher,closeSwitcher,isSwitcherOpen,setSwitcher,switcherGroups,MIME};
})();
