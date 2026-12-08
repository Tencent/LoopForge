function sopVI(){return typeof window!=='undefined'&&window.lfLang?.()==='vi'}
function sopUICopy(zh,vi){return sopVI()?vi:zh}
function renderCatalogScopes(){
  const workflows=state.data?.workflows||[],agents=state.data?.agents||[];
  const owned=workflows.filter(w=>!catalogGeneric(w)&&catalogOwned(w.projectId));
  const sopArchived=owned.filter(w=>w.status==='archived').length;
  const sopShared=workflows.filter(w=>!catalogGeneric(w)&&w.status!=='archived'&&catalogShared(w.projectId,w.shared)).length;
  const sopGeneric=workflows.filter(w=>catalogGeneric(w)).length;
  const agentProject=agents.filter(a=>catalogOwned(a.projectId)).length;
  const agentShared=agents.filter(a=>catalogShared(a.projectId,a.shared)).length;
  const set=(id,n)=>{const el=document.querySelector(`[data-scope-count="${id}"]`);if(el)el.textContent=n};
  set('sop-project',owned.length-sopArchived);set('sop-shared',sopShared);set('sop-generic',sopGeneric);set('sop-archived',sopArchived);set('agent-project',agentProject);set('agent-shared',agentShared);
  document.querySelectorAll('[data-scope-for]').forEach(bar=>{
    const current=bar.dataset.scopeFor==='agent'?state.agentScope:state.sopScope;
    bar.querySelectorAll('[data-scope]').forEach(btn=>btn.classList.toggle('on',btn.dataset.scope===current));
  });
}
async function catalogItemFull(kind,id){
  return api(kind==='workflow'?`/api/workflows/${encodeURIComponent(id)}`:`/api/agents/${encodeURIComponent(id)}`);
}
function replaceCatalogItem(kind,saved){
  const list=kind==='workflow'?state.data.workflows:state.data.agents;
  const i=list.findIndex(x=>x.id===saved.id);
  if(i>=0)list[i]=saved;else list.unshift(saved);
  if(kind==='workflow'&&state.workflow?.id===saved.id)state.workflow=clone(saved);
  if(kind==='agent'&&state.selectedAgent===saved.id)state.selectedAgent=saved.id;
}
async function toggleShare(kind,id,targetShared){
  const list=kind==='workflow'?state.data.workflows:state.data.agents;
  const item=list.find(x=>x.id===id);
  if(!item||!catalogOwned(item.projectId))return toast('只能共享本项目的内容');
  if(kind==='workflow'&&state.workflow?.id===id&&state.workflowDirty)return toast(lfT('请先保存或放弃画布修改','Save or discard your canvas changes first', 'Hãy lưu hoặc hủy các thay đổi trên sơ đồ trước'));
  try{
    const full=await catalogItemFull(kind,id);
    if(!catalogOwned(full.projectId))return toast('只能共享本项目的内容');
    if(targetShared!==undefined&&targetShared===Boolean(full.shared))return;
    if(kind==='workflow'&&!(await afConfirm({
      title:full.shared?lfT('撤回共享 LOOP','Unshare LOOP', 'Ngừng chia sẻ LOOP'):lfT('共享 LOOP','Share LOOP', 'Chia sẻ LOOP'),
      message:full.shared
        ?lfT('其他项目将不能再从团队共享里选择这条 LOOP。已经复制的版本由各自项目独立维护。','Other projects will lose access through Team shared. Existing copies remain independent.', 'Các dự án khác sẽ không thể chọn LOOP này từ mục Chia sẻ nhóm nữa. Các bản đã sao chép vẫn được từng dự án bảo trì độc lập.')
        :lfT('平台内其他项目将能在「流程模板 → 团队共享」查看、运行和复制这条 LOOP。你可以从本项目撤回共享，已经复制的版本由各自项目独立维护。','Other projects on this platform can find, run, and copy this LOOP under LOOP templates → Team shared. You can unshare it from this project. Existing copies remain independent.', 'Các dự án khác trên nền tảng có thể xem, chạy và sao chép LOOP này tại Mẫu SOP → Chia sẻ nhóm. Bạn có thể ngừng chia sẻ từ dự án này; các bản đã sao chép vẫn độc lập.'),
      confirmText:full.shared?lfT('取消共享','Unshare'):lfT('共享','Share')
    })))return;
    if(kind==='agent'&&!full.shared&&(full.skills||[]).length)state.data.skills=await api('/api/skills',{silent:true});
    if(kind==='agent'&&!await confirmRoleSharing({...full,shared:!full.shared},full))return;
    const saved=await api(kind==='workflow'?'/api/workflows':'/api/agents',{method:'PUT',body:JSON.stringify({...full,shared:!full.shared})});
    replaceCatalogItem(kind,saved);
    if(kind==='agent'&&saved.shared){(state.data.rules||[]).forEach(item=>{if((saved.rules||[]).includes(item.id)&&item.projectId===saved.projectId)item.shared=true});(state.data.skills||[]).forEach(item=>{if((saved.skills||[]).includes(item.id)&&item.projectId===saved.projectId)item.shared=true})}
    if(kind==='workflow'&&saved.shared){const roleIDs=new Set((saved.nodes||[]).filter(n=>n.type==='agent'&&n.agentId).map(n=>n.agentId));(state.data.agents||[]).forEach(agent=>{if(!roleIDs.has(agent.id)||agent.projectId!==saved.projectId)return;agent.shared=true;(state.data.rules||[]).forEach(item=>{if((agent.rules||[]).includes(item.id)&&item.projectId===agent.projectId)item.shared=true});(state.data.skills||[]).forEach(item=>{if((agent.skills||[]).includes(item.id)&&item.projectId===agent.projectId)item.shared=true})})}
    kind==='workflow'?renderSOPCatalog():renderAgents();
    if(kind==='workflow'&&saved.shared){
      toast(lfT(`「${saved.name}」已共享。其他项目可在「流程模板 → 团队共享」中找到。`,`“${saved.name}” is available to other projects under LOOP templates → Team shared.`, `Đã chia sẻ “${saved.name}”. Các dự án khác có thể tìm thấy tại Mẫu SOP → Chia sẻ nhóm.`),'ok',10000,{data:true,action:{label:lfT('撤回共享','Unshare', 'Ngừng chia sẻ'),run:()=>toggleShare('workflow',id,false)}});
    }else{
      toast(saved.shared?'已共享，其他项目可在共享页看到':lfT('已撤回共享','Unshared', 'Đã ngừng chia sẻ'));
    }
  }catch(e){toast(e.message)}
}
// --- 通用模板：依赖预检与复制 -------------------------------------------------
// Generic templates are platform blueprints. Their 发起 MR node needs a 工蜂 Git
// Token to push and a 工蜂 MCP to create the merge
// request, so the catalog surfaces that dependency before adoption.
const GENERIC_REQUIREMENT_CHECKS={
  'gongfeng-git-token':{label:'Git 访问令牌',fix:'settings',fixLabel:'配置个人凭证',check:()=>!!(userById(state.currentUser?.id)||{}).gitHttpCredentialsConfigured},
  'gongfeng-mcp':{label:'工蜂 MCP',fix:'mcp',fixLabel:'去能力资产添加',check:()=>gongfengMCPInstalled()},
  'tapd-mcp':{label:'TAPD MCP',fix:'mcp',fixLabel:'去能力资产添加',check:()=>tapdMCPInstalled()}
};
function genericRequirementEffect(key){
  switch(key){
    case 'gongfeng-git-token':return lfT('没有目标主机的访问凭证时，私有仓库检出和推送会受阻。','Checkout of private repositories and pushes require a credential for the target host.', 'Thiếu thông tin xác thực cho máy chủ đích sẽ không thể checkout kho mã riêng tư hoặc push mã.');
    case 'gongfeng-mcp':return lfT('未安装时无法通过工蜂 MCP 创建 MR。复制后可安装并在交付角色中绑定。','The Gongfeng MCP cannot create an MR until it is installed. Bind it to the delivery role in your project copy.', 'Khi chưa cài đặt, không thể tạo MR qua Gongfeng MCP. Sau khi sao chép, bạn có thể cài và gắn vào vai trò bàn giao.');
    case 'tapd-mcp':return lfT('流程可继续运行。验收结论保留为产物，由人工回写 TAPD。','The run can continue with an acceptance artifact for manual write-back to TAPD.', 'Quy trình vẫn chạy tiếp. Kết luận nghiệm thu được lưu làm sản phẩm bàn giao để cập nhật thủ công lên TAPD.');
    default:return lfT('请在试运行前核对依赖，具体影响由使用它的步骤决定。','Verify this dependency before starting. The effect depends on the step that uses it.', 'Hãy kiểm tra điều kiện phụ thuộc này trước khi chạy thử; mức ảnh hưởng tùy thuộc vào bước sử dụng nó.');
  }
}
function gongfengMarketItem(){
  return (state.mcpMarket||[]).find(item=>(item.aliases||[]).includes('gongfeng')||/gongfeng/i.test(item.url||''))||null;
}
// With the catalog loaded, a market-installed row is recognised by its market
// ID or alias even when that ID does not mention the service. Rows without a
// market ID (custom MCPs) and installs made before the catalog loads fall back
// to name/URL matching. Kept self-contained: genericRequirementRows swallows
// errors, so a missing helper from another file would silently read as "not installed".
function projectMCPInstalled(market,pattern){
  const keys=market?[market.id,...(market.aliases||[])].map(key=>String(key||'').toLowerCase()).filter(Boolean):[];
  return (state.data?.mcpServers||[]).some(item=>{
    if(item.scope!=='project'||item.projectId!==state.projectFilter)return false;
    if(keys.length&&item.marketId&&keys.includes(String(item.marketId).toLowerCase()))return true;
    return pattern.test(`${item.name||''} ${item.url||''} ${item.marketId||''}`);
  });
}
function gongfengMCPInstalled(){return projectMCPInstalled(gongfengMarketItem(),/gongfeng|工蜂/i)}
function tapdMarketItem(){
  return (state.mcpMarket||[]).find(item=>(item.aliases||[]).includes('tapd')||/tapd/i.test(item.url||''))||null;
}
function tapdMCPInstalled(){return projectMCPInstalled(tapdMarketItem(),/tapd/i)}
function genericRequirementRows(w){
  return (w?.requirements||[]).map(req=>{
    const meta=GENERIC_REQUIREMENT_CHECKS[req.key]||{};
    let ok=false;
    try{ok=typeof meta.check==='function'?!!meta.check():false}catch(e){ok=false}
    return {key:req.key,label:req.label||meta.label||req.key,hint:req.hint||'',effect:ok?'':genericRequirementEffect(req.key),nodeId:req.nodeId||'',ok,fix:meta.fix||'',fixLabel:meta.fixLabel||'去处理'};
  });
}
function workflowNodeName(w,id){return (w?.nodes||[]).find(n=>n.id===id)?.name||id}
function genericRequirementChips(w){
  const rows=genericRequirementRows(w);
  if(!rows.length)return '';
  return `<div class="sop-requirements">${rows.map(r=>sopBadge(r.label,r.ok?'success':'warn',r.ok?'check':'alert',r.hint)).join('')}</div>`;
}
// This preflight follows the selected project's execution route, never the
// Docker availability of a different host. A runner's omitted flag is unknown.
function sopDockerRequirement(){
  const base={key:'run-docker',label:'Docker'};
  const unknown=(status,hint)=>({...base,ok:false,status,hint});
  const route=state.sopRunnerRoute;
  if(!route||route.projectId!==(state.projectFilter||'')||route.userId!==(state.currentUser?.id??null)||route.loading){
    return unknown(lfT('正在检查 Docker','Checking Docker','Đang kiểm tra Docker'),lfT('正在检查当前项目的执行机器。','Checking the selected project’s execution machine.','Đang kiểm tra máy thực thi của dự án đã chọn.'));
  }
  const defaults=route.defaults;
  const unverified=()=>unknown(lfT('Docker 尚未验证','Docker not verified','Chưa xác minh Docker'),lfT('无法确认当前执行机器的 Docker 状态。刷新后重试。','Could not verify Docker on the selected execution machine. Refresh to retry.','Chưa xác minh Docker trên máy thực thi đã chọn. Hãy làm mới để thử lại.'));
  if(!defaults||typeof defaults.runnerId!=='string')return unverified();
  const readyHint=lfT('在隔离的 Docker 沙箱里运行，首次运行会构建镜像，需要几分钟。','Runs in an isolated Docker sandbox. Building the image on first use may take a few minutes.','Chạy trong sandbox Docker cô lập. Lần đầu có thể mất vài phút để build image.');
  if(defaults.runnerId){
    const runner=defaults.runner;
    if(defaults.online!==true||runner?.id!==defaults.runnerId||runner.status!=='online'||typeof runner.dockerReady!=='boolean'){
      return unknown(lfT('Runner Docker 尚未验证','Runner Docker not verified','Chưa xác minh Docker trên Runner'),lfT('Runner 离线或尚未报告 Docker 状态。请检查执行机器并刷新。','The Runner is offline or has not reported Docker readiness. Check that execution machine and refresh.','Runner đang ngoại tuyến hoặc chưa báo cáo trạng thái Docker. Hãy kiểm tra Runner và làm mới.'));
    }
    return {...base,ok:runner.dockerReady,hint:runner.dockerReady?readyHint:lfT('所选 Runner 连不上 Docker。请检查该机器上的 Docker 服务及访问权限。','The selected Runner cannot reach Docker. Check its Docker service and access permissions.','Runner đã chọn không kết nối được Docker. Hãy kiểm tra dịch vụ Docker và quyền truy cập trên Runner.')};
  }
  // Automatic assignment or a cloud pool may select a machine at run time.
  // The default endpoint cannot certify the eventual execution target.
  if(defaults.projectRunnerMode==='auto'||defaults.cloudPool?.configured===true){
    return unknown(lfT('Docker 在运行时检查','Docker checked at run time','Docker được kiểm tra khi chạy'),lfT('启动时分配执行机器，Docker 状态尚未验证。','The execution machine is assigned at run time; Docker readiness is not yet verified.','Máy thực thi được phân bổ khi chạy; chưa xác minh trạng thái Docker.'));
  }
  if(defaults.cloudPool?.configured!==false||!['','platform',undefined].includes(defaults.projectRunnerMode))return unverified();
  const docker=state.data?.capabilities?.docker;
  if(typeof docker!=='boolean')return unverified();
  return {...base,ok:docker,hint:docker?readyHint:lfT('平台连不上 Docker，这个 LOOP 现在跑不了。重新运行 scripts/install.sh 会自动安装并挂载 Docker。','The platform cannot reach Docker. Re-run scripts/install.sh to install and mount Docker.','Nền tảng không kết nối được Docker. Chạy lại scripts/install.sh để cài đặt và gắn Docker.')};
}
function sopResourceRequirements(w){
  const project=(state.data?.projects||[]).find(p=>p.id===(w?.projectId||state.projectFilter))||(state.data?.projects||[]).find(p=>p.id===state.projectFilter);
  const driver=((state.data?.sandboxes||[]).find(sb=>sb.id===w?.sandboxProfileId)||{}).driver||(/docker/i.test(w?.sandboxProfileId||'')?'docker':'');
  const usesRepo=(catalogGeneric(w)||(w?.tags||[]).some(t=>String(t).startsWith('generic-source:')))&&!!project?.defaultRepositoryId;
  const rows=[];
  if(usesRepo)rows.push({key:'run-repo',label:'GitHub 仓库（已绑定）',ok:true,hint:'使用项目已绑定的仓库。访问私有仓库或推送代码时需要在个人配置中配置 GitHub Token；未绑定仓库时可在任务工作区直接运行。'});
  if(w?.autoSelectSandbox)rows.push({key:'run-sandbox',label:'由 Agent 选择沙箱',ok:true,hint:'启动时按项目和任务选择运行沙箱。'});
  else if(driver==='docker')rows.push(sopDockerRequirement());
  return rows;
}
function sopRunRequirements(w){
  const nodes=w?.nodes||[],user=userById(state.currentUser?.id)||{};
  const resources=sopResourceRequirements(w);
  if(catalogGeneric(w)||(w?.tags||[]).some(tag=>tag.startsWith('generic-source:')))return resources;
  const rows=[];
  const executorIds=nodes.filter(n=>n.type==='agent'&&!isPreviewBuildNode(n.id)).map(node=>{
    const role=(state.data?.agents||[]).find(a=>a.id===node.agentId);
    return role?.executorId||node.executorId;
  });
  if(w?.preview?.enabled)executorIds.push(workflowPreviewExecutor(w));
  const providers=new Set();
  for(const id of executorIds){
    const kind=(state.data?.executors||[]).find(e=>e.id===id)?.kind||id;
    if(['codebuddy','codex','claude','claude-code','opencode','cursor','agy','kimi','pi','dsh','zcode'].includes(kind))providers.add(kind==='claude'?'claude-code':kind);
  }
  const agentLabels={opencode:'OpenCode',cursor:'Cursor CLI',agy:'Antigravity',kimi:'Kimi Code',pi:'Pi',dsh:'DeepSeek Harness',zcode:'ZCode'};
  for(const kind of providers){
    const known={codebuddy:['CodeBuddy','codeBuddyApiKey','codeBuddyApiKeyConfigured'],codex:['Codex','codexApiKey','codexApiKeyConfigured'],'claude-code':['Claude Code','claudeCodeApiKey','claudeCodeApiKeyConfigured']}[kind];
    const [label,field,flag]=known||[agentLabels[kind]||kind,'agentCli.'+kind,'agentCliConfigured'];
    if(!known){
      rows.push({key:'run-key-'+kind,field,fix:'settings',fixLabel:'去个人配置配置',label:label+' API Key',ok:!!user.agentCliCredentials?.[kind]?.apiKeyConfigured,hint:lfT('Agent 节点使用 '+label+'，请在个人配置里配置对应 API Key。','Agent nodes use '+label+'. Configure its API key in Settings.','Bước Agent dùng '+label+'. Hãy cấu hình API Key tương ứng trong Cài đặt cá nhân.')});
      continue;
    }
    rows.push({key:'run-key-'+kind,field,fix:'settings',fixLabel:'去个人配置配置',label:label+' API Key',ok:!!user[flag]||!!window.AgentFlowAssistantModels?.catalog().engines?.find(engine=>engine.id===kind&&engine.configured),hint:lfT('Agent 节点使用 '+label+'，请在个人配置里配置对应 API Key。','Agent nodes use '+label+'. Configure its API key in Settings.','Bước Agent dùng '+label+'. Hãy cấu hình API Key tương ứng trong Cài đặt cá nhân.')});
  }
  return [...rows,...resources];
}
function sopRunRequirementChips(w){
  const rows=sopRunRequirements(w);
  if(!rows.length)return '';
  const required=window.lfLang?.()==='vi'?'Cần: ':'需要 ';
  return `<div class="sop-requirements" aria-label="运行条件">${rows.map(r=>sopBadge(r.status||(r.ok?'':required)+r.label,r.status?'neutral':r.ok?'success':'warn',r.status?'circle':r.ok?'check':'alert',r.hint)).join('')}</div>`;
}
// --- 流程模板卡片 -------------------------------------------------------------
// Each card exposes one primary action; the rest live in the ⋯ popover.
const SOP_HEALTH_TONES={'运行中':{tone:'info',icon:'lamp'},'待确认':{tone:'warn',icon:'user-hold'},'有节点失败':{tone:'error',icon:'alert'},'已闭环':{tone:'success',icon:'check'},'有阻塞':{tone:'error',icon:'alert'},'未闭环':{tone:'error',icon:'alert'},'从未运行':{tone:'neutral',icon:'circle'}};
function sopHealthTone(health){return SOP_HEALTH_TONES[health?.label]||{tone:'neutral',icon:'circle'}}
function sopBadge(label,tone,icon,title){
  const mark=icon==='lamp'?'<span class="sop-lamp" aria-hidden="true"><i></i></span>':icon?huiIcon(icon):'';
  return `<span class="sop-badge tone-${tone}"${title?` title="${escapeHTML(title)}"`:''}>${mark}<span class="sop-badge-label">${escapeHTML(label)}</span></span>`;
}
function sopHealthBadge(health){
  const {tone,icon}=sopHealthTone(health);
  const english={'运行中':'Running','待确认':'Awaiting confirmation','有节点失败':'A step failed','已闭环':'Completed','有阻塞':'Blocked','未闭环':'Incomplete','从未运行':'Never run'};
  const vietnamese={'运行中':'Đang chạy','待确认':'Chờ xác nhận','有节点失败':'Có bước thất bại','已闭环':'Đã hoàn tất','有阻塞':'Bị chặn','未闭环':'Chưa khép kín','从未运行':'Chưa từng chạy'};
  return sopBadge(lfT(health.label,english[health.label]||health.label,vietnamese[health.label]||english[health.label]||health.label),tone,icon);
}
function workflowVersionLabel(w){
  return w.publishedRevision||w.status==='published' ? `v${w.version||1}` : '';
}
function sopStatusBadge(w){
  if(catalogGeneric(w))return sopBadge('通用','accent','layers');
  if(w?.status==='published')return sopBadge('已发布','success','check');
  if(w?.status==='archived')return sopBadge('已归档','neutral','circle');
  return sopBadge('草稿','neutral','edit');
}
function sopCardHead(left,hint,right){return `<div class="sop-card-head"><div>${left}<span class="sop-card-hint">${escapeHTML(hint||'')}</span></div>${right}</div>`}
function sopCardTitle(w){const display=escapeHTML(sopDisplayName(w));return `<div class="sop-card-title"><span class="sop-card-tile">${huiIcon('workflow')}</span><h3 data-i18n-skip title="${display}">${display}</h3></div>`}
function sopCardPrimary(attr,id,label,icon='',title=''){return `<button type="button" class="sop-card-primary" ${attr}="${escapeHTML(id)}" data-hover-ink-control${title?` title="${escapeHTML(title)}"`:''}>${icon?huiIcon(icon):''}${escapeHTML(label)}</button>`}
function sopCardMoreButton(w){if(catalogGeneric(w)&&!issueProjectWritable(state.projectFilter))return '';return `<button type="button" class="sop-card-more" data-sop-menu="${escapeHTML(w.id)}" data-hover-ink-control aria-haspopup="menu" aria-expanded="false" aria-label="更多操作" title="更多操作">${huiIcon('more-horizontal')}</button>`}
function sopRunCounts(runs){
  const counts={active:0,waiting:0,failing:0};
  for(const run of runs){const key=runLiveState(run);if(key==='failedstep')counts.failing++;else if(key)counts[key]++}
  return counts;
}
function sopWaitingKpi(w,count){
  const label=lfT('待确认','Awaiting confirmation','chờ xác nhận');
  return count
    ?`<button type="button" class="sop-kpi-link" data-sop-waiting="${escapeHTML(w.id)}" data-i18n-aria-skip aria-label="${escapeHTML(lfT(`查看 ${sopDisplayName(w)} 的 ${count} 条待确认运行`,`View ${count} runs awaiting confirmation for ${sopDisplayName(w)}`,`Xem ${count} lượt chạy đang chờ xác nhận của ${sopDisplayName(w)}`))}"><b>${count}</b>${label}</button>`
    :`<span><b>0</b>${label}</span>`;
}
function sopFailingKpi(w,count){
  if(!count)return '';
  return `<button type="button" class="sop-kpi-link is-bad" data-sop-failing="${escapeHTML(w.id)}" aria-label="${escapeHTML(lfT(`查看 ${w.name} 的 ${count} 条有节点失败的运行`,`View ${count} runs of ${w.name} with a failed step`,`Xem ${count} lượt chạy bị lỗi bước của ${w.name}`))}"><b>${count}</b>${lfT('有节点失败','Step failed','lỗi bước')}</button>`;
}
function sopRunKpis(w,m,{active,waiting,failing=0}){
  return `<div class="sop-kpis sop-run-kpis${failing?' has-failing':''}"><span><b>${m.totalRuns||0}</b>${lfT('累计运行','All runs','lượt chạy')}</span><span><b>${m.succeededRuns||0}</b>${lfT('成功','Succeeded','thành công')}</span><span${m.failedRuns>0?' class="is-bad"':''}><b>${m.failedRuns||0}</b>${lfT('失败','Failed','thất bại')}</span><span><b>${active}</b>${lfT('执行中','Running','đang chạy')}</span>${sopWaitingKpi(w,waiting)}${sopFailingKpi(w,failing)}</div>`;
}
function workflowStepGroups(w){
  const nodes=w?.nodes||[],pending=new Map(nodes.map(node=>[node.id,node]));
  const incoming=new Map(nodes.map(node=>[node.id,0])),outgoing=new Map();
  for(const edge of w?.edges||[]){
    if(!pending.has(edge.source)||!pending.has(edge.target))continue;
    incoming.set(edge.target,incoming.get(edge.target)+1);
    if(!outgoing.has(edge.source))outgoing.set(edge.source,[]);
    outgoing.get(edge.source).push(edge.target);
  }
  const groups=[];
  let ready=nodes.filter(node=>incoming.get(node.id)===0);
  while(ready.length){
    groups.push(ready);
    const next=[];
    for(const node of ready){
      pending.delete(node.id);
      for(const target of outgoing.get(node.id)||[]){
        incoming.set(target,incoming.get(target)-1);
        if(incoming.get(target)===0)next.push(pending.get(target));
      }
    }
    ready=next;
  }
  if(pending.size)groups.push([...pending.values()]);
  return groups;
}
function workflowStepLabel(node,workflow){
  const name=(typeof sopSeedNodeDisplayName==='function'?sopSeedNodeDisplayName(node,workflow):node.name)||node.id||lfT('未命名步骤','Unnamed step', 'Bước chưa đặt tên');
  return node.type==='approval'?`${name} (${lfT('人工确认','human confirmation','xác nhận thủ công')})`:name;
}
function sopStepPreview(w){
  const steps=workflowStepGroups(w).flat();
  if(!steps.length)return '';
  const text=steps.slice(0,3).map(node=>workflowStepLabel(node,w)).join(' · ')+(steps.length>3?` · ${lfT(`等 ${steps.length} 步`,`${steps.length} steps total`,`tổng cộng ${steps.length} bước`)}`:'');
  return `<div class="sop-step-preview" data-i18n-skip title="${escapeHTML(text)}">${escapeHTML(text)}</div>`;
}
function workflowStepsHTML(workflow){
  const groups=workflowStepGroups(workflow);
  if(!groups.length)return `<p>${lfT('还没有步骤','No steps yet')}</p>`;
  return `<ol class="sop-readiness-steps">${groups.map(group=>`<li data-i18n-skip>${escapeHTML(group.map(node=>workflowStepLabel(node,workflow)).join(lfT('、',', ', ', ')))}${group.length>1?` <small>${lfT('同一阶段','same stage', 'cùng giai đoạn')}</small>`:''}</li>`).join('')}</ol>`;
}
function workflowReadinessDetails(workflow,check){
  const target={automatic:lfT('项目自动分配','Project automatic assignment', 'Tự phân bổ theo dự án'),runner:check.machine,cloud:lfT('平台端','Platform server', 'Máy chủ nền tảng'),cloud_pool:lfT('平台执行机器池','Platform execution machine pool', 'Nhóm máy thực thi nền tảng')}[check.target];
  const location=check.machine&&['automatic','cloud_pool'].includes(check.target)
    ?lfT(`${target} · 本次核验 ${check.machine}`,`${target} · Checked on ${check.machine}`, `${target} · Lần kiểm tra này: ${check.machine}`):target;
  const repositories=Array.isArray(check.repositories)
    ?check.repositories.join(lfT('、',', ', ', '))||lfT('无绑定仓库，使用任务工作区','No repository bound. Uses the task workspace.', 'Chưa gắn kho mã, dùng không gian làm việc của tác vụ.')
    :'';
  const sandbox=check.autoSandbox?lfT(`运行时自动选择，当前可用沙箱为「${check.sandbox}」`,`The run selects a sandbox automatically. ${check.sandbox} is currently available.`, `Tự động chọn khi chạy; sandbox khả dụng hiện tại là “${check.sandbox}”.`):check.sandbox;
  const rows=[
    [lfT('凭据核验身份','Credentials checked for', 'Danh tính kiểm tra thông tin xác thực'),check.responsibleUser||lfT('身份待核验','Identity to verify', 'Danh tính chờ xác minh')],
    [lfT('执行位置','Execution location', 'Vị trí thực thi'),location],
    [lfT('运行沙箱','Run sandbox'),sandbox],
    [lfT('代码仓库','Repository'),repositories]
  ].filter(([,value])=>value);
  const warnings=check.warnings||[];
  const requirementKey=row=>`${row.key}:${row.nodeId||''}`;
  const statusByRequirement=new Map((check.requirementChecks||[]).map(row=>[requirementKey(row),row.status]));
  const requirements=genericRequirementRows(workflow).map(row=>({...row,status:statusByRequirement.get(requirementKey(row))||'pending'}));
  const configuredText=lfT('已配置','Configured'),missingText=lfT('未配置','Missing'),pendingText=lfT('待核验','To verify', 'Chờ xác minh');
  const credentialLabel=ex=>({
    personal:lfT('个人凭据','Personal credentials'),
    platform_shared:lfT('平台共享 CodeBuddy Key','Platform CodeBuddy key', 'CodeBuddy Key dùng chung nền tảng'),
    runner_login:lfT('Runner 本机登录','Runner account sign-in', 'Đăng nhập trên máy Runner')
  })[ex?.credentialSource]||'';
  const settingsButton=(key,label)=>`<button type="button" class="button ghost small" data-fix-requirement="${escapeHTML(key)}">${escapeHTML(label)}</button>`;
  const executors=(check.executors||[]).map(ex=>{
    const name=ex.name||ex.kind||lfT('责任人的默认执行器','Responsible user’s default executor', 'Bộ thực thi mặc định của người phụ trách');
    return `<li class="req-row"><div><b>${escapeHTML(lfT(`执行器 · ${name}`,`Executor · ${name}`, `Bộ thực thi · ${name}`))}</b>${credentialLabel(ex)?`<p>${credentialLabel(ex)}</p>`:''}</div><span>${ex.configured?configuredText:missingText}</span> ${ex.configured?'':settingsButton('run-executor',lfT('配置执行器','Configure executor'))}</li>`;
  });
  const declared=requirements.map(row=>{
    const step=row.nodeId&&workflowNodeName(workflow,row.nodeId);
    const effect=row.status==='configured'?'':genericRequirementEffect(row.key);
    const status=row.status==='configured'?configuredText:row.status==='missing'?missingText:pendingText;
    return `<li class="req-row"><div><b>${escapeHTML(row.label)}${step?` · ${escapeHTML(step)}`:''}</b>${row.hint?`<p>${escapeHTML(row.hint)}</p>`:''}${effect?`<p>${escapeHTML(effect)}</p>`:''}</div><span>${status}</span>${row.status!=='configured'&&row.fix?settingsButton(row.key,row.fixLabel):''}</li>`;
  });
  const stepDetails=(check.steps||[]).filter(step=>step.type==='agent').map(step=>{
    const executor=step.executor?.name||step.executor?.kind||lfT('责任人的默认执行器','Responsible user’s default executor', 'Bộ thực thi mặc định của người phụ trách');
    const status=step.executor?(step.executor.configured?configuredText:missingText):pendingText;
    return `<li data-i18n-skip>${escapeHTML([workflowStepLabel(step,workflow),step.role,executor,status,credentialLabel(step.executor)].filter(Boolean).join(' · '))}</li>`;
  });
  const pending=warnings.length||requirements.some(row=>row.status!=='configured')||!check.responsibleUser;
  return `${check.blocker?`<p class="sop-readiness-blocker"><b>${lfT('无法启动','Cannot start', 'Không thể khởi chạy')}</b> ${escapeHTML(check.blocker)}</p>`:`<p><b>${pending?lfT('可以发起，仍有条件待核对','Can start with conditions to verify', 'Có thể khởi chạy, nhưng còn điều kiện cần xác minh'):lfT('已通过运行前配置检查','Pre-run configuration check passed', 'Đã vượt qua kiểm tra cấu hình trước khi chạy')}</b></p>`}
    <dl>${rows.map(([label,value])=>`<div><dt>${escapeHTML(label)}</dt><dd data-i18n-skip>${escapeHTML(value)}</dd></div>`).join('')}</dl>
    ${[...executors,...declared].length?`<ul class="sop-readiness-dependencies">${[...executors,...declared].join('')}</ul>`:''}
    ${warnings.length?`<ul>${warnings.map(warning=>`<li>${escapeHTML(warning)}</li>`).join('')}</ul>`:''}
    ${stepDetails.length?`<details class="sop-readiness-roles"><summary>${lfT('各步骤的角色与执行器','Roles and executors by step', 'Vai trò và bộ thực thi theo từng bước')}</summary><ul>${stepDetails.join('')}</ul></details>`:''}`;
}
async function renderWorkflowStartPreflight(host,workflow,options={}){
  if(!host)return;
  const request=Symbol('workflow preflight');
  host.workflowPreflightRequest=request;
  const projectId=options.projectId??(options.draft&&workflow.projectId?workflow.projectId:state.projectFilter??'');
  const project=(state.data?.projects||[]).find(p=>p.id===projectId);
  const repositoryId=options.repositoryId??project?.defaultRepositoryId??'';
  const steps=options.hideSteps?'':`<details class="sop-readiness-graph" ${options.showSteps?'open':''}><summary>${lfT('流程步骤','Workflow steps')}</summary><div data-preflight-steps>${workflowStepsHTML(workflow)}</div></details>`;
  host.innerHTML=`<h2>${escapeHTML(options.heading||lfT('本次运行条件','Run requirements', 'Điều kiện chạy lần này'))}</h2><div data-preflight-result></div>${steps}`;
  const result=host.querySelector('[data-preflight-result]');
  const current=()=>host.isConnected&&host.workflowPreflightRequest===request;
  options.onResult?.(false);
  const status=document.createElement('div');
  status.className='sop-readiness-status';
  result.append(status);
  if(options.draft){
    result.insertAdjacentHTML('afterbegin',`<p>${lfT('正在核对未保存的画布，检查不会保存草稿。','This check uses the unsaved canvas without saving it.', 'Đang kiểm tra trên sơ đồ chưa lưu; bước này không lưu bản nháp.')}</p>${options.onSaved?`<button type="button" class="button ghost small" data-check-save>${lfT('保存草稿后准备运行','Save draft to prepare a run', 'Lưu bản nháp để sẵn sàng chạy')}</button>`:''}`);
    const save=result.querySelector('[data-check-save]');
    if(save)save.onclick=async()=>{
      save.disabled=true;
      try{
        const saved=await saveWorkflow();
        if(current())options.onSaved?.(saved);
      }catch{
        if(current())save.disabled=false;
      }
    };
  }
  status.textContent=lfT('正在检查当前配置…','Checking current configuration…', 'Đang kiểm tra cấu hình hiện tại…');
  try{
    let check;
    if(options.loadCheck){
      check=await options.loadCheck();
    }else{
      const payload={workflowId:workflow.id,projectId,repositoryId};
      if(options.draft)payload.draft=workflow;
      check=await api('/api/runs/preflight',{method:'POST',silent:true,body:JSON.stringify(payload)});
    }
    if(!current())return;
    const selected=options.draft?workflow:(state.data?.workflows||[]).find(w=>w.id===check.workflowId)||workflow;
    const stepList=host.querySelector('[data-preflight-steps]');
    if(stepList)stepList.innerHTML=workflowStepsHTML(Array.isArray(check.steps)?{...selected,nodes:check.steps,edges:check.edges}:selected);
    status.innerHTML=workflowReadinessDetails(selected,check);
    status.querySelectorAll('[data-fix-requirement]').forEach(button=>button.onclick=()=>{
      const modal=button.closest('#genericTemplateModal,#runModal');
      modal?.classList.remove('open');
      openGenericRequirementTarget(button.dataset.fixRequirement);
    });
    options.onResult?.(!check.blocker&&!options.draft,check);
  }catch(error){
    if(!current())return;
    const message=error.message
      ?(window.lfServerErrorText?.(error.message)??error.message)
      :lfT('未能检查运行条件','Could not check run requirements','Không thể kiểm tra điều kiện chạy');
    status.innerHTML=`<p class="sop-readiness-blocker" data-i18n-skip>${escapeHTML(message)}</p><button type="button" class="button ghost small" data-check-retry>${lfT('重新检查','Check again')}</button>`;
    status.querySelector('[data-check-retry]').onclick=()=>renderWorkflowStartPreflight(host,workflow,options);
  }
}
function sopRunCardBody(w,m,counts){
  const health=metricHealth(m,counts.active,counts.waiting,counts.failing);
  const hint=m.totalRuns&&!['active','waiting','failing'].includes(health.key)?lfT(`${percent(m.successRate)} 成功率`,`${percent(m.successRate)} success rate`,`Tỷ lệ thành công ${percent(m.successRate)}`):health.hint;
  const description=w.description?sopCatalogDescription(w):lfT('暂无流程说明','No workflow description','Chưa có mô tả quy trình');
  return `${sopCardHead(sopHealthBadge(health),hint,sopStatusBadge(w))}${sopCardTitle(w)}<p title="${escapeHTML(description)}" data-i18n-skip>${escapeHTML(description)}</p>${sopStepPreview(w)}${sopRunRequirementChips(w)}${genericRequirementChips(w)}${sopRunKpis(w,m,counts)}`;
}
function openWorkflowDependencies(id,context={}){openRunModal(id,{...context,dependenciesOnly:true})}
// Only the four canonical descriptions shipped with the opt-in public catalog
// are UI copy (legacy Chinese or current Vietnamese). Preserve admin edits.
const SOP_SEED_DESCRIPTION_COPY={
  'generic-backend-delivery': [
    '后端需求从需求定型到独立评审与交付。',
    'Take backend requirements from scoping through independent review to delivery.',
    'Đưa yêu cầu backend từ bước làm rõ đến rà soát độc lập và bàn giao.'
  ],
  'generic-frontend-delivery': [
    '前端需求从页面设计到交互与回归验证。',
    'Take frontend requirements from page design through interaction and regression verification.',
    'Đưa yêu cầu frontend từ thiết kế giao diện đến kiểm chứng tương tác và hồi quy.'
  ],
  'generic-product-delivery': [
    '完成需求分析、产品方案文档与独立验收；无需代码仓库或 Git Token。',
    'Complete requirements analysis, a product proposal, and independent acceptance; no repository or Git token is required.',
    'Hoàn thành phân tích yêu cầu, tài liệu đề xuất sản phẩm và nghiệm thu độc lập; không cần kho mã hay Git Token.'
  ],
  'issue-fix-production': [
    '先复现，再修复，独立评审并回归。',
    'Reproduce the issue, fix it, independently review it, then run regression tests.',
    'Tái hiện lỗi, sửa lỗi, rà soát độc lập rồi kiểm thử hồi quy.'
  ]
};
function sopCatalogDescription(w){
  const description=w?.description;
  if(!description)return lfT('平台提供的通用流程模板','A general workflow template provided by the platform','Mẫu quy trình chung do nền tảng cung cấp');
  const tag=(w.tags||[]).find(t=>typeof t==='string'&&t.startsWith('generic-source:'));
  const templateId=catalogGeneric(w)?w.id:tag?.slice('generic-source:'.length);
  const seed=SOP_SEED_DESCRIPTION_COPY[templateId];
  // Copied, unchanged platform descriptions are default UI copy. User edits are data.
  return seed&&(description===seed[0]||description===seed[2])?lfT(...seed):description;
}
function sopDisplayName(w){
  // This file is also loaded in isolation by the catalogue/description harness.
  return typeof sopSeedWorkflowDisplayName==='function'?sopSeedWorkflowDisplayName(w):(w?.name||'');
}
function sopCardAriaLabel(w,generic=false,readOnly=false){
  const prefix=generic&&readOnly
    ?lfT('查看通用模板：','View built-in template: ','Xem mẫu chung: ')
    :generic?lfT('使用通用模板：','Use generic template: ','Sử dụng mẫu chung: ')
    :lfT('打开流程设计器：','Open LOOP designer: ','Mở trình thiết kế LOOP: ');
  return escapeHTML(prefix+sopDisplayName(w));
}
function projectSOPCard(w,m={},counts={active:0,waiting:0,failing:0}){
  const recent=formatTimestamp(m.lastRunAt);
  const meta=[w.owner||'未分配负责人',workflowVersionLabel(w),recent?`最近 ${recent}`:'尚未运行'].filter(Boolean).join(' · ');
  const copied=(w.tags||[]).some(tag=>tag.startsWith('generic-source:'));
  const recovery=copied?`<button type="button" class="sop-status-link sop-dependency-link" data-workflow-dependencies="${escapeHTML(w.id)}">${lfT('查看运行依赖','View run dependencies', 'Xem phụ thuộc khi chạy')}</button>`:'';
  const shared=w.shared&&issueProjectWritable(w.projectId)?`<button type="button" class="sop-status-link sop-dependency-link" data-revoke-sop-share="${escapeHTML(w.id)}" data-i18n-data>${lfT('已共享 · 撤回','Shared · Unshare','Đã chia sẻ · Thu hồi')}</button>`:'';
  return `<article class="sop-card" data-sop="${escapeHTML(w.id)}" tabindex="0" role="button" data-i18n-aria-skip aria-label="${sopCardAriaLabel(w)}">${sopRunCardBody(w,m,counts)}${recovery}${shared}<div class="sop-card-foot"><span class="sop-card-meta" title="${escapeHTML(meta)}">${escapeHTML(meta)}</span>${sopCardPrimary('data-open-sop',w.id,'打开')}${sopCardMoreButton(w)}</div></article>`;
}
function sharedSOPCard(w,m={},counts={active:0,waiting:0,failing:0}){
  const source=w.sourceProjectName||(state.data.projects||[]).find(p=>p.id===w.projectId)?.name||w.projectId;
  const from=source?lfT(`来自 ${source}`,`From ${source}`,`Từ ${source}`):lfT('平台','Platform','Nền tảng');
  const maintainer=w.owner?lfT(`维护人 ${w.owner}`,`Maintainer ${w.owner}`,`Người phụ trách ${w.owner}`):lfT('未分配维护人','Maintainer unassigned','Chưa phân công người phụ trách');
  const sharer=w.sharing?.by?lfT(`由 ${w.sharing.by} 分享`,`Shared by ${w.sharing.by}`,`Được ${w.sharing.by} chia sẻ`):lfT('分享者未记录','Sharer unrecorded','Chưa ghi nhận người chia sẻ');
  const sharedAt=formatTimestamp(w.sharing?.at);
  const provenance=[from,sharer,sharedAt].filter(Boolean).join(' · ');
  const updated=formatTimestamp(w.updatedAt);
  const meta=[maintainer,workflowVersionLabel(w),updated&&lfT(`更新于 ${updated}`,`Updated ${updated}`,`Cập nhật ${updated}`)].filter(Boolean).join(' · ');
  return `<article class="sop-card" data-sop="${escapeHTML(w.id)}" tabindex="0" role="button" data-i18n-aria-skip aria-label="${sopCardAriaLabel(w)}">${sopRunCardBody(w,m,counts)}<div class="sop-share-provenance" data-i18n-data>${escapeHTML(provenance)}</div><div class="sop-card-foot"><span class="sop-card-meta" title="${escapeHTML(meta)}">${escapeHTML(meta)}</span>${issueProjectWritable(state.projectFilter)?sopCardPrimary('data-clone-workflow',w.id,'复制到本项目','copy'):''}</div></article>`;
}
function genericProjectCopy(w){return (state.data?.workflows||[]).find(x=>!catalogGeneric(x)&&x.status!=='archived'&&x.projectId===state.projectFilter&&(x.tags||[]).includes(`generic-source:${w.id}`))}
function genericVersionComparison(w,copy=genericProjectCopy(w)){
  const platform=`v${w.version||1}`;
  const labels=[lfT(`平台版 ${platform}`,`Platform ${platform}`, `Bản nền tảng ${platform}`)];
  if(copy){
    const version=workflowVersionLabel(copy);
    labels.push(version?lfT(`项目副本 ${version}`,`Project copy ${version}`, `Bản sao dự án ${version}`):lfT('项目副本草稿','Project copy draft', 'Bản nháp bản sao dự án'));
    if(copy.sourceTemplateVersion>0)labels.push(lfT(`复制自平台 v${copy.sourceTemplateVersion}`,`Copied from platform v${copy.sourceTemplateVersion}`, `Sao chép từ bản nền tảng v${copy.sourceTemplateVersion}`));
  }else labels.push(lfT('尚无项目副本','No project copy', 'Chưa có bản sao dự án'));
  return labels.join(' · ');
}
function sopCatalogTier(w){
  const id=String(w?.id||'');
  const tags=w?.tags||[];
  const nodes=w?.nodes||[];
  if(id.startsWith('lf-pipeline-')||tags.includes('pipeline')||nodes.some(n=>n.type==='sop'))return 'main';
  if(['generic-backend-delivery','generic-frontend-delivery','generic-product-delivery','issue-fix-production'].includes(id))return 'starter';
  return 'sub';
}
function sopHasPublishPR(w){
  return (w?.nodes||[]).some(n=>n.id==='publish-pr'||n.id==='mr');
}
function sopTierBadgeHTML(w){
  const tier=sopCatalogTier(w),hasPR=sopHasPublishPR(w);
  if(tier==='main'){
    const label=hasPR?lfT('★ 主流程 · 含PR','★ Main Flow · PR','★ Flow chính · Mở PR'):lfT('★ 主流程 · 端到端','★ Main Flow · E2E','★ Flow chính · End-to-End');
    return `<span class="sop-tier-badge main" data-i18n-data>${escapeHTML(label)}</span>`;
  }
  if(tier==='starter'){
    return `<span class="sop-tier-badge starter" data-i18n-data>${escapeHTML(lfT('轻量模板','Lightweight','Mẫu gọn nhẹ'))}</span>`;
  }
  const label=hasPR?lfT('子流程 · 含PR','Sub-LOOP · PR','Sub-LOOP · Mở PR'):lfT('子流程 · 单阶段','Sub-LOOP · Stage','Sub-LOOP · Công đoạn');
  return `<span class="sop-tier-badge ${hasPR?'sub-pr':'sub'}" data-i18n-data>${escapeHTML(label)}</span>`;
}
function genericSOPCard(w,m={},counts={active:0,waiting:0,failing:0}){
  const nodes=w.nodes||[],agentCount=nodes.filter(n=>n.type==='agent').length,gates=nodes.filter(n=>n.type==='approval').length;
  const copy=genericProjectCopy(w);
  const writable=issueProjectWritable(state.projectFilter);
  const primary=copy
    ?sopCardPrimary('data-open-sop',copy.id,'查看项目副本','eye')
    :writable
      ?sopCardPrimary('data-adopt-generic',w.id,'复制到本项目','copy','复制后归本项目所有、可自由修改，不再跟随平台更新')
      :sopCardPrimary('data-view-generic',w.id,lfT('查看模板','View template','Xem mẫu'),'eye');
  const label=sopCardAriaLabel(w,true,!writable);
  const tags=(w.tags||[]).filter(t=>!t.startsWith('generic-source:')).join(' · ')||'通用模板';
  const versions=genericVersionComparison(w,copy);
  const maintainer=w.owner||lfT('平台维护','Platform maintained');
  const description=sopCatalogDescription(w);
  const purpose=description.trim().match(/^[^。！？\n]+[。！？]|^[^\n]+?[.!?](?=\s|$)/u)?.[0]||description;
  const kpis=m.totalRuns||counts.active||counts.waiting||counts.failing?sopRunKpis(w,m,counts):`<div class="sop-kpis"><span><b>${nodes.length}</b>节点</span><span><b>${agentCount}</b>角色节点</span><span><b>${gates}</b>人工门禁</span><span><b>v${w.version||1}</b>版本</span></div>`;
  return `<article class="sop-card generic" data-generic-id="${escapeHTML(w.id)}" data-sop-tier-card="${sopCatalogTier(w)}" tabindex="0" role="button" data-i18n-aria-skip aria-label="${label}">${sopCardHead(sopStatusBadge(w)+sopTierBadgeHTML(w),versions,'')}${sopCardTitle(w)}<p title="${escapeHTML(description)}" data-i18n-skip>${escapeHTML(purpose)}</p>${sopStepPreview(w)}${sopRunRequirementChips(w)}${genericRequirementChips(w)}${kpis}<div class="sop-card-foot"><span class="sop-card-meta" title="${escapeHTML(`${maintainer} · ${tags}`)}"><span class="sop-card-tag">${escapeHTML(maintainer)}</span>${escapeHTML(tags)}</span>${primary}${sopCardMoreButton(w)}</div></article>`;
}
function sopCatalogCard(w,metrics,live){
  const m=metrics.get(w.id)||{},counts=sopRunCounts(live.filter(r=>r.workflowId===w.id));
  if(catalogGeneric(w))return genericSOPCard(w,m,counts);
  return catalogOwned(w.projectId)?projectSOPCard(w,m,counts):sharedSOPCard(w,m,counts);
}
// --- 流程模板卡片 · ⋯ 菜单 -----------------------------------------------------
const SOP_MENU_ACTIONS={
  share:{hook:'data-share-workflow',run:id=>toggleShare('workflow',id)},
  archive:{hook:'data-archive-workflow',run:id=>changeWorkflowArchive(id,true)},
  restore:{hook:'data-restore-workflow',run:id=>changeWorkflowArchive(id,false)},
  dependencies:{hook:'data-workflow-dependencies',run:id=>openWorkflowDependencies(id)},
  delete:{hook:'data-delete-workflow',run:id=>deleteWorkflow(id)},
  run:{hook:'data-run-generic',run:id=>openRunModal(id)},
  edit:{hook:'data-edit-generic',run:id=>openGenericTemplateEditor(id)}
};
function sopCardMenuItems(w){
  if(!w)return [];
  if(catalogGeneric(w)){
    if(!issueProjectWritable(state.projectFilter))return [];
    return [{action:'run',label:'直接运行',icon:'play'},...(isPlatformAdmin()?[{action:'edit',label:'编辑模板',icon:'edit'}]:[])];
  }
  if(!catalogOwned(w.projectId))return [];
  const actions=[{action:'dependencies',label:lfT('查看运行依赖','View run dependencies', 'Xem phụ thuộc khi chạy'),icon:'check'}];
  if(!issueProjectWritable(w.projectId))return actions;
  if(w.status==='archived')actions.push({action:'restore',label:lfT('恢复为草稿','Restore as draft', 'Khôi phục thành bản nháp'),icon:'refresh'});
  else actions.push(
    {action:'share',label:w.shared?'取消共享':'共享给其他项目',icon:w.shared?'close':'arrow-up'},
    {action:'archive',label:lfT('归档','Archive'),icon:'layers'});
  return [...actions,'-',{action:'delete',label:'删除',icon:'trash',danger:true}];
}
async function changeWorkflowArchive(id,archive){
  if(state.workflow?.id===id&&state.workflowDirty)return toast(lfT('请先保存或放弃画布修改','Save or discard your canvas changes first', 'Hãy lưu hoặc hủy các thay đổi trên sơ đồ trước'));
  try{
    const workflow=await catalogItemFull('workflow',id);
    if(!catalogOwned(workflow.projectId)||(workflow.status==='archived')===archive)return;
    if(!(await afConfirm({
      title:archive?lfT('归档 LOOP','Archive LOOP', 'Lưu trữ LOOP'):lfT('恢复 LOOP','Restore LOOP', 'Khôi phục LOOP'),
      message:archive
        ?lfT('归档后将停止接受新运行，历史运行会保留。可以在「已归档」中恢复。','Archiving prevents new runs and keeps run history. You can restore this LOOP from Archived.', 'Sau khi lưu trữ, LOOP sẽ ngừng nhận lượt chạy mới và vẫn giữ lịch sử chạy. Có thể khôi phục tại mục Đã lưu trữ.')
        :lfT('恢复为草稿后可以继续编辑和运行。','Restore this LOOP as a draft to edit or run it again.', 'Sau khi khôi phục thành bản nháp, bạn có thể tiếp tục chỉnh sửa và chạy.'),
      confirmText:archive?lfT('归档','Archive'):lfT('恢复','Restore', 'Khôi phục')
    })))return;
    const saved=await api('/api/workflows',{method:'PUT',body:JSON.stringify({...workflow,status:archive?'archived':'draft'})});
    replaceCatalogItem('workflow',saved);
    if(state.workflow?.id===id){markWorkflowClean();renderWorkflowMeta();renderCanvas();renderProperties()}
    renderSOPCatalog();
    toast(archive?lfT('LOOP 已归档','LOOP archived', 'Đã lưu trữ LOOP'):lfT('LOOP 已恢复为草稿','LOOP restored as a draft', 'Đã khôi phục LOOP thành bản nháp'));
  }catch(error){toast(error.message)}
}
function sopCardMenuHTML(w){
  return sopCardMenuItems(w).map(item=>item==='-'?'<span class="sop-popover-sep" role="separator"></span>':`<button type="button" role="menuitem" tabindex="-1" class="issue-popover-item${item.danger?' danger':''}" data-sop-action="${item.action}" ${SOP_MENU_ACTIONS[item.action].hook}="${escapeHTML(w.id)}">${huiIcon(item.icon,'popover-icon')}${escapeHTML(item.label)}</button>`).join('');
}
let sopMenuPopover=null,sopMenuTrigger=null;
function ensureSOPMenuPopover(){
  if(sopMenuPopover)return sopMenuPopover;
  const menu=document.createElement('div');
  menu.id='sopActionPopover';
  menu.className='issue-action-popover sop-action-popover';
  menu.setAttribute('role','menu');
  menu.setAttribute('aria-label','LOOP 更多操作');
  menu.hidden=true;
  document.body.appendChild(menu);
  menu.addEventListener('click',e=>{
    const item=e.target.closest('[data-sop-action]');if(!item)return;
    e.stopPropagation();
    const action=SOP_MENU_ACTIONS[item.dataset.sopAction],id=item.getAttribute(action?.hook||'');
    hideSOPCardMenu(true);
    if(action&&id)action.run(id);
  });
  menu.addEventListener('keydown',e=>{
    const items=[...menu.querySelectorAll('[role="menuitem"]')],i=items.indexOf(document.activeElement);
    if(e.key==='ArrowDown'||e.key==='ArrowUp'){
      e.preventDefault();
      const n=items.length,down=e.key==='ArrowDown';if(!n)return;
      items[i<0?(down?0:n-1):(i+(down?1:n-1))%n].focus();
    }
    else if(e.key==='Home'||e.key==='End'){e.preventDefault();items[e.key==='Home'?0:items.length-1]?.focus()}
    else if(e.key==='Escape'||e.key==='Tab'){e.preventDefault();e.stopPropagation();hideSOPCardMenu(true)}
  });
  document.addEventListener('click',e=>{
    if(menu.hidden||menu.contains(e.target)||e.target.closest?.('[data-sop-menu]'))return;
    hideSOPCardMenu();
  });
  document.addEventListener('keydown',e=>{if(e.key==='Escape'&&!menu.hidden)hideSOPCardMenu(true)});
  window.addEventListener('resize',()=>hideSOPCardMenu(),{passive:true});
  window.addEventListener('scroll',e=>{if(!menu.contains(e.target))hideSOPCardMenu()},{passive:true,capture:true});
  sopMenuPopover=menu;
  return menu;
}
function hideSOPCardMenu(restoreFocus=false){
  if(!sopMenuPopover||sopMenuPopover.hidden)return;
  const trigger=sopMenuTrigger;
  sopMenuPopover.hidden=true;
  sopMenuPopover.innerHTML='';
  sopMenuTrigger=null;
  trigger?.setAttribute('aria-expanded','false');
  if(restoreFocus&&trigger?.isConnected)trigger.focus({preventScroll:true});
}
function positionSOPCardMenu(){
  const menu=sopMenuPopover,trigger=sopMenuTrigger;if(!menu||!trigger)return;
  const r=trigger.getBoundingClientRect(),w=menu.offsetWidth||188,h=menu.offsetHeight||88;
  const left=Math.max(8,Math.min(r.right-w,window.innerWidth-w-8));
  let top=r.bottom+6;
  if(top+h>window.innerHeight-8)top=Math.max(8,r.top-h-6);
  menu.style.left=`${Math.round(left)}px`;
  menu.style.top=`${Math.round(top)}px`;
}
function showSOPCardMenu(trigger){
  const menu=ensureSOPMenuPopover();
  if(!menu.hidden&&sopMenuTrigger===trigger)return hideSOPCardMenu(true);
  hideSOPCardMenu();
  if(typeof hideIssueActionMenu==='function')hideIssueActionMenu();
  const w=(state.data?.workflows||[]).find(x=>x.id===trigger.dataset.sopMenu);
  const html=w?sopCardMenuHTML(w):'';
  if(!html)return;
  menu.innerHTML=html;
  window.AgentFlowHarnessIcons?.hydrate?.(menu);
  menu.hidden=false;
  sopMenuTrigger=trigger;
  trigger.setAttribute('aria-expanded','true');
  positionSOPCardMenu();
  menu.querySelector('[role="menuitem"]')?.focus({preventScroll:true});
}
// A metrics refresh replaces the card markup; keep an open menu attached to the new ⋯.
function syncSOPCardMenu(root){
  if(!sopMenuPopover||sopMenuPopover.hidden||sopMenuTrigger?.isConnected)return;
  const id=sopMenuTrigger?.dataset.sopMenu;
  const next=[...root.querySelectorAll('.sop-card:not(.is-leaving) [data-sop-menu]')].find(b=>b.dataset.sopMenu===id);
  if(!next)return hideSOPCardMenu();
  sopMenuTrigger=next;
  next.setAttribute('aria-expanded','true');
  positionSOPCardMenu();
}
// --- 流程模板卡片 · 动效 -------------------------------------------------------
// Cards enter once per reveal context (view activation + scope + filter + sort);
// content refreshes inside the same context only move cards whose slot changed.
const sopCatalogMotion=(()=>{
  const seen=new Set(),entering=new Map();
  const reduced=typeof window!=='undefined'&&typeof window.matchMedia==='function'?window.matchMedia('(prefers-reduced-motion: reduce)'):{matches:false};
  const now=()=>typeof performance!=='undefined'?performance.now():Date.now();
  const enterMs=550,stepMs=30,maxIndex=10;
  let activation=0,played=-1,context=null;
  const keyOf=el=>el.dataset.sop?`sop:${el.dataset.sop}`:el.dataset.genericId?`generic:${el.dataset.genericId}`:'';
  const liveCards=root=>[...root.querySelectorAll('.sop-card:not(.is-leaving)')];
  const visible=root=>root.getClientRects().length>0;
  function snapshot(root){
    const cards=new Map();
    if(!visible(root))return {cards,visible:false};
    liveCards(root).forEach(el=>{const key=keyOf(el);if(key)cards.set(key,{el,rect:el.getBoundingClientRect()})});
    return {cards,host:root.getBoundingClientRect(),visible:true};
  }
  function enter(el,key,index,elapsed=0){
    el.style.setProperty('--card-index',String(index));
    if(elapsed)el.style.animationDelay=`${Math.min(index,maxIndex)*stepMs-elapsed}ms`;
    el.classList.add('is-entering');
    el.addEventListener('animationend',function done(e){if(e.target!==el)return;el.classList.remove('is-entering');el.style.animationDelay='';entering.delete(key);el.removeEventListener('animationend',done)});
  }
  function flip(el,dx,dy){
    el.style.transition='none';
    el.style.transform=`translate(${dx}px, ${dy}px)`;
    requestAnimationFrame(()=>requestAnimationFrame(()=>{
      if(!el.isConnected)return;
      el.style.transition='transform .58s var(--hui-ease-flow), box-shadow .4s var(--hui-ease-flow), border-color .3s var(--hui-ease-flow)';
      el.style.transform='';
      setTimeout(()=>{if(!el.style.transform)el.style.transition=''},640);
    }));
  }
  function leave(root,before,keep){
    before.cards.forEach((prev,key)=>{
      if(keep.has(key))return;
      const ghost=prev.el;
      ghost.classList.remove('is-entering');
      ghost.classList.add('is-leaving');
      ghost.setAttribute('aria-hidden','true');
      ghost.setAttribute('inert','');
      ghost.removeAttribute('tabindex');
      Object.assign(ghost.style,{left:`${prev.rect.left-before.host.left}px`,top:`${prev.rect.top-before.host.top}px`,width:`${prev.rect.width}px`,height:`${prev.rect.height}px`,transform:'',transition:'',animationDelay:''});
      root.appendChild(ghost);
      const remove=()=>ghost.remove();
      ghost.addEventListener('animationend',remove,{once:true});
      setTimeout(remove,260);
    });
  }
  function play(root,before,revealKey){
    const ctx=`${activation}|${revealKey}`,replay=ctx!==context;
    context=ctx;
    if(replay){seen.clear();entering.clear()}
    // Cards left over from before the view was re-entered are not on screen to move from.
    if(played!==activation)before={cards:new Map(),visible:false};
    played=activation;
    const cards=liveCards(root);
    if(reduced.matches||!visible(root)){
      if(visible(root))cards.forEach(el=>seen.add(keyOf(el)));
      return;
    }
    const t=now(),keep=new Set(cards.map(keyOf));
    let index=0;
    cards.forEach(el=>{
      const key=keyOf(el),prev=before.visible?before.cards.get(key):null,running=entering.get(key);
      if(prev&&running&&t-running.start<enterMs+Math.min(running.index,maxIndex)*stepMs){
        enter(el,key,running.index,t-running.start);
      }else if(prev){
        entering.delete(key);
        const r=el.getBoundingClientRect(),dx=prev.rect.left-r.left,dy=prev.rect.top-r.top;
        if(Math.abs(dx)>.5||Math.abs(dy)>.5)flip(el,dx,dy);
      }else if(!seen.has(key)){
        entering.set(key,{start:t,index});
        enter(el,key,index++);
      }
      seen.add(key);
    });
    if(before.visible)leave(root,before,keep);
  }
  return {snapshot,play,reset(){activation++;seen.clear();entering.clear()},get reduced(){return reduced.matches}};
})();
function sopCatalogFocus(root){
  const el=document.activeElement;
  if(!el||!root.contains(el))return null;
  const card=el.closest('.sop-card');if(!card)return null;
  const part=el===card?'':['[data-sop-menu]','[data-sop-waiting]','[data-sop-failing]','[data-workflow-dependencies]','.sop-card-primary'].find(selector=>el.matches(selector));
  return {sop:card.dataset.sop||'',generic:card.dataset.genericId||'',part};
}
function restoreSOPCatalogFocus(root,focus){
  if(!focus)return;
  const card=liveSOPCards(root).find(c=>(focus.sop&&c.dataset.sop===focus.sop)||(focus.generic&&c.dataset.genericId===focus.generic));
  (card&&focus.part?card.querySelector(focus.part):card)?.focus({preventScroll:true});
}
function liveSOPCards(root){return [...root.querySelectorAll('.sop-card:not(.is-leaving)')]}
function openSOPDesigner(id,missing='LOOP 不存在或已删除'){
  const wf=(state.data.workflows||[]).find(x=>x.id===id);
  if(!wf){toast(missing);return false}
  if(state.workflow?.id!==id){
    if(state.workflowDirty)return switchFlowWorkflow(id).then(switched=>{
      if(switched)switchView('flow');
      return switched;
    });
    state.workflow=clone(wf);
    state.selectedNode=null;
    if(typeof markWorkflowClean==='function')markWorkflowClean();
    if(typeof flowHistory!=='undefined')flowHistory.clear();
  }
  switchView('flow');
  if(!state.workflowDirty&&typeof syncWorkflowFromServer==='function')void syncWorkflowFromServer(id);
  return true;
}
function activateSOPCard(card){
  if(card.dataset.genericId)openGenericTemplateModal(card.dataset.genericId);
  else if(card.dataset.sop)openSOPDesigner(card.dataset.sop);
}
function bindSOPCatalogEvents(root){
  if(root.dataset.sopEvents)return;
  root.dataset.sopEvents='1';
  root.addEventListener('click',e=>{
    const tierBtn=e.target.closest('[data-sop-tier]');
    if(tierBtn){
      e.stopPropagation();
      state.sopTierFilter=tierBtn.dataset.sopTier||'all';
      renderSOPCatalog();
      return;
    }
    const card=e.target.closest('.sop-card');
    if(!card||card.classList.contains('is-leaving'))return;
    const btn=e.target.closest('button');
    if(btn){
      e.stopPropagation();
      if(btn.dataset.sopMenu)return showSOPCardMenu(btn);
      hideSOPCardMenu();
      if(btn.dataset.openSop)openSOPDesigner(btn.dataset.openSop,'项目副本不存在或已删除');
      else if(btn.dataset.sopWaiting)openScopedRunList('waiting',btn.dataset.sopWaiting);
      else if(btn.dataset.sopFailing)openScopedRunList('failedstep',btn.dataset.sopFailing);
      else if(btn.dataset.workflowDependencies)openWorkflowDependencies(btn.dataset.workflowDependencies);
      else if(btn.dataset.revokeSopShare)toggleShare('workflow',btn.dataset.revokeSopShare,false);
      else if(btn.dataset.cloneWorkflow)cloneWorkflow(btn.dataset.cloneWorkflow);
      else if(btn.dataset.adoptGeneric||btn.dataset.viewGeneric)openGenericTemplateModal(btn.dataset.adoptGeneric||btn.dataset.viewGeneric);
      return;
    }
    hideSOPCardMenu();
    activateSOPCard(card);
  });
  root.addEventListener('keydown',e=>{
    if((e.key!=='Enter'&&e.key!==' ')||!e.target.matches?.('.sop-card:not(.is-leaving)'))return;
    e.preventDefault();
    hideSOPCardMenu();
    activateSOPCard(e.target);
  });
}
async function openGenericTemplateEditor(id){
  const w=(state.data?.workflows||[]).find(x=>x.id===id&&catalogGeneric(x));
  if(!w)return toast('通用模板不存在或已下架');
  if(!isPlatformAdmin())return toast('只有平台管理员可以编辑通用模板');
  if(await openSOPDesigner(id))await refreshGenericWorkflowRoles();
}
async function openGenericTemplateModal(id){
  const w=(state.data?.workflows||[]).find(x=>x.id===id&&catalogGeneric(x));
  if(!w)return toast('通用模板不存在或已下架');
  state.genericTemplateId=id;
  const writable=issueProjectWritable(state.projectFilter);
  $('#confirmGenericTemplate').hidden=!writable;
  $('#runGenericTemplateDirect').hidden=!writable;
  $('#genericTemplateActionHint').hidden=!writable;
  const name=sopDisplayName(w),title=$('#genericTemplateTitle');
  title.setAttribute?.('data-i18n-skip','');
  title.textContent=writable
    ?lfT(`使用「${name}」`,`Use “${name}”`,`Sử dụng “${name}”`)
    :lfT(`查看「${name}」`,`View “${name}”`,`Xem “${name}”`);
  const intro=$('#genericTemplateIntro');
  intro.setAttribute?.('data-i18n-skip','');
  intro.textContent=sopCatalogDescription(w);
  const nodes=w.nodes||[],agentCount=nodes.filter(n=>n.type==='agent').length,gates=nodes.filter(n=>n.type==='approval').length;
  $('#genericTemplateStructure').innerHTML=`<span>${escapeHTML(genericVersionComparison(w))}</span><span>${nodes.length} ${lfT('个节点','steps','bước')}</span><span>${agentCount} ${lfT('个角色节点','role nodes','bước vai trò')}</span><span>${gates} ${lfT('个人工门禁','approval gates','cổng phê duyệt')}</span>${nodes.some(n=>n.id==='mr')?`<span class="highlight">${lfT('含「发起 MR」节点','Includes a “Create Merge Request” step','Có bước “Tạo Merge Request”')}</span>`:''}`;
  $('#genericTemplateModal').classList.add('open');
  await renderWorkflowStartPreflight($('#genericTemplateRequirements'),w,{heading:lfT('直接运行的条件','Requirements for running the template', 'Điều kiện để chạy trực tiếp mẫu này')});
}
function openGenericRequirementTarget(key){
  if(key==='run-executor'){
    $('#genericTemplateModal').classList.remove('open');
    return gotoCredential('executors');
  }
  const meta=GENERIC_REQUIREMENT_CHECKS[key];if(!meta)return;
  $('#genericTemplateModal').classList.remove('open');
  if(key==='gongfeng-git-token')return gotoCredential('gitHttpCredentials');
  if(meta.fix==='mcp'){
    const query=key==='tapd-mcp'?'tapd':'gongfeng';
    state.mcpScope='project';state.mcpQuery=query;
    const input=$('#mcpMarketSearch');if(input)input.value=query;
    switchView('mcp');
    toast(query==='tapd'?'在「能力资产 › MCP」添加 TAPD MCP，添加后回到通用模板查看状态':'在「能力资产 › MCP」添加 Gongfeng MCP，添加后回到通用模板查看状态');
    return;
  }
  switchView('settings');
  toast('在「个人凭证」中配置后，重新打开通用模板即可看到最新状态');
}
async function adoptGenericTemplate(){
  const src=(state.data?.workflows||[]).find(w=>w.id===state.genericTemplateId&&catalogGeneric(w));
  if(!src)return toast('通用模板不存在或已下架');
  if(!state.projectFilter)return toast('请先在顶部选择一个项目');
  if(!issueProjectWritable(state.projectFilter))return toast(lfT('此项目仅可查看','Read-only access to this project','Bạn chỉ có quyền xem dự án này'));
  const button=$('#confirmGenericTemplate');button.disabled=true;button.textContent='复制中…';
  try{
    const copied=await api(`/api/workflows/${encodeURIComponent(src.id)}/clone`,{method:'POST',body:JSON.stringify({id:uid('sop'),name:src.name.replace(/^通用/,''),owner:src.owner||'',projectId:state.projectFilter})});
    prepareWorkflowCopy(copied,true);
    state.workflow=clone(copied);state.selectedNode=null;state.sopScope='project';markWorkflowClean();
    $('#genericTemplateModal').classList.remove('open');
    renderAll();switchView('flow');
    notifyWorkflowCopy(await reloadCopiedWorkflowRoles(copied),copied);
  }catch(e){toast(e.message||'复制通用模板失败')}
  finally{button.disabled=false;button.textContent='复制到本项目'}
}
function sopCatalogEmptyMessage(scope, writable, hasDefault){
  if(scope==='generic')return lfT('通用模板暂时不可用。','Built-in templates are temporarily unavailable.','Mẫu quy trình chung tạm thời không khả dụng.');
  if(scope==='shared')return lfT('还没有共享给当前项目的 LOOP。其他项目共享的模板会显示在这里。','No LOOPs have been shared with this project. Templates shared by other projects will appear here.','Chưa có LOOP nào được chia sẻ với dự án này. Các mẫu từ dự án khác sẽ hiển thị tại đây.');
  if(scope==='archived')return lfT('本项目没有已归档的 LOOP。','This project has no archived LOOPs.','Dự án này chưa có LOOP lưu trữ.');
  if(!writable){
    return hasDefault
      ?lfT('本项目没有自建或复制的 LOOP。可以查看上方默认 LOOP。','This project has no custom LOOPs. View the default LOOP above.','Dự án này chưa có LOOP riêng. Bạn có thể xem LOOP mặc định phía trên.')
      :lfT('本项目还没有可查看的 LOOP。','This project has no LOOPs to view yet.','Dự án này chưa có LOOP nào để xem.');
  }
  return hasDefault
    ?lfT('本项目还没有自建或复制的 LOOP。可以使用上方默认 LOOP，也可以复制一个模板开始。','This project has no custom LOOPs. Use the default above or copy a template to get started.','Dự án này chưa có LOOP riêng. Hãy dùng LOOP mặc định phía trên hoặc sao chép một mẫu để bắt đầu.')
    :lfT('当前项目还没有 LOOP。可以新建，或从共享模板 / 通用模板复制一份。','Create a LOOP or copy a shared or built-in template to get started.','Dự án này chưa có LOOP. Hãy tạo mới hoặc sao chép từ mẫu chia sẻ hay mẫu chung.');
}
function renderSOPCatalog(){
  const writable=issueProjectWritable(state.projectFilter);
  const create=$('#newSOP');if(create)create.hidden=!writable;
  renderCatalogScopes();
  let workflows=scopedWorkflows();
  const metrics=new Map((state.data.workflowMetrics||[]).map(m=>[m.workflowId,m]));
  const live=liveRuns();
  const all=[...metrics.values()],totalRuns=all.reduce((n,m)=>n+(m.totalRuns||0),0),succeeded=all.reduce((n,m)=>n+(m.succeededRuns||0),0),failed=all.reduce((n,m)=>n+(m.failedRuns||0),0),tokens=all.reduce((n,m)=>n+(m.totalTokens||0),0);
  const {active,waiting,failing}=sopRunCounts(live);
  const scopeLabels={project:['项目','project','của dự án'],shared:['共享','shared','được chia sẻ'],generic:['通用','built-in','dùng chung'],archived:['已归档','archived','đã lưu trữ']};
  const [scopeZh,scopeEn,scopeVi]=scopeLabels[state.sopScope]||scopeLabels.project;
  const scopeCount=workflows.length;
  const scopeSummary=lfT(`${scopeCount} 条${scopeZh} LOOP`,`${scopeCount} ${scopeEn} ${scopeCount===1?'LOOP':'LOOPs'}`,`${scopeCount} LOOP ${scopeVi}`);
  $('#sopOverview').innerHTML=`<div class="overview-metric primary"><span>${lfT('本项目运行','Project runs','Lượt thực thi dự án')}</span><b>${totalRuns}</b><small>${scopeSummary}</small></div><div class="overview-metric success"><span>${lfT('已闭环','Completed','Đã hoàn tất')}</span><b>${succeeded}</b><small>${totalRuns?percent(succeeded*100/totalRuns):lfT('暂无运行','No runs','Chưa có lượt thực thi')}</small></div><div class="overview-metric live"><span>${lfT('执行中','Running')}</span><b>${active}</b></div><div class="overview-metric"><span>${lfT('待确认','Awaiting confirmation')}</span><b>${waiting}</b>${waiting?`<button type="button" class="sop-status-link" data-project-waiting>${lfT('查看待确认运行','View runs awaiting confirmation', 'Xem các lượt chạy chờ xác nhận')}</button>`:''}</div><div class="overview-metric danger${failed>0||failing>0?' is-bad':''}"><span>${lfT('失败运行','Failed runs','Lượt thực thi thất bại')}</span><b>${failed}</b><small>${totalRuns?percent(failed*100/totalRuns):'0%'}</small></div><div class="overview-metric"><span>${lfT('Token 消耗','Token usage','Token đã dùng')}</span><b>${formatTokens(tokens)}</b><small>${lfT('当前项目累计','Current project total','Tổng của dự án hiện tại')}</small></div>`;
  const waitingLink=$('#sopOverview [data-project-waiting]');
  if(waitingLink)waitingLink.onclick=()=>openScopedRunList('waiting');
  ['#sopHealthFilter','#sopSort'].forEach(sel=>window.enhanceSelect?.($(sel))?.refresh?.());
  const filter=$('#sopHealthFilter')?.value||'all',sort=$('#sopSort')?.value||'recent';
  if(filter!=='all')workflows=workflows.filter(w=>{
    const counts=sopRunCounts(live.filter(r=>r.workflowId===w.id));
    if(['active','waiting','failing'].includes(filter))return counts[filter]>0;
    return metricHealth(metrics.get(w.id),counts.active,counts.waiting,counts.failing).key===filter;
  });
  workflows.sort((a,b)=>{const x=metrics.get(a.id)||{},y=metrics.get(b.id)||{};if(sort==='runs')return (y.totalRuns||0)-(x.totalRuns||0);if(sort==='closure')return (y.closureRate||0)-(x.closureRate||0);if(sort==='failures')return (y.failedRuns||0)-(x.failedRuns||0);return new Date(y.lastRunAt||0)-new Date(x.lastRunAt||0)});
  $('#sopStats').innerHTML=`<span class="issue-stat">${lfT(`${workflows.length} 条 LOOP`,`${workflows.length} ${workflows.length===1?'LOOP':'LOOPs'}`,`${workflows.length} LOOP`)}</span><span class="issue-stat">${workflows.filter(w=>w.status==='published').length} ${lfT('已发布','published','đã phát hành')}</span><span class="issue-stat">${new Set(workflows.map(w=>w.owner).filter(Boolean)).size} ${lfT('负责人','owners','người phụ trách')}</span>`;
  const defaultHost=$('#sopProjectDefault');
  const project=(state.data?.projects||[]).find(p=>p.id===state.projectFilter);
  const projectDefault=(state.data?.workflows||[]).find(w=>w.id===project?.workflowId);
  if(defaultHost){
    defaultHost.hidden=!projectDefault;
    defaultHost.textContent=projectDefault?lfT(`项目默认 LOOP · ${projectDefault.name}`,`Project default LOOP · ${projectDefault.name}`, `LOOP mặc định dự án · ${projectDefault.name}`):'';
    defaultHost.onclick=()=>catalogGeneric(projectDefault)?openGenericTemplateModal(projectDefault.id):openSOPDesigner(projectDefault.id);
  }
  const empty=sopCatalogEmptyMessage(state.sopScope, writable, !!projectDefault);
  const emptyText=filter!=='all'&&scopedWorkflows().length?'当前筛选下没有 LOOP。可以切换健康状态查看全部。':empty;
  const sopCatalog=$('#sopCatalog');
  bindSOPCatalogEvents(sopCatalog);
  const before=sopCatalogMotion.snapshot(sopCatalog),focus=sopCatalogFocus(sopCatalog);
  let catalogHTML='';
  const showTiers=state.sopScope==='generic'||workflows.some(w=>sopCatalogTier(w)==='main');
  if(workflows.length&&showTiers){
    const byTier={main:[],starter:[],sub:[]};
    for(const w of workflows)byTier[sopCatalogTier(w)].push(w);
    byTier.sub.sort((a,b)=>Number(sopHasPublishPR(b))-Number(sopHasPublishPR(a)));
    const activeTier=['all','main','starter','sub'].includes(state.sopTierFilter)?state.sopTierFilter:'all';
    const filterTabs=[
      ['all',lfT(`全部 (${workflows.length})`,`All (${workflows.length})`,`Tất cả (${workflows.length})`)],
      ['main',lfT(`★ 主流程 · 端到端 (${byTier.main.length})`,`★ Main Flows (${byTier.main.length})`,`★ Flow chính · End-to-End (${byTier.main.length})`)],
      ['starter',lfT(`轻量模板 (${byTier.starter.length})`,`Lightweight (${byTier.starter.length})`,`Mẫu gọn nhẹ (${byTier.starter.length})`)],
      ['sub',lfT(`子流程 · 单阶段 (${byTier.sub.length})`,`Sub-LOOPs (${byTier.sub.length})`,`Sub-LOOP · Công đoạn (${byTier.sub.length})`)],
    ].filter(([k])=>k==='all'||byTier[k].length>0);
    const tierBar=`<div id="sopTierBar" class="sop-tier-bar" role="tablist" aria-label="${escapeHTML(lfT('流程层级筛选','Filter workflow tier','Lọc tầng quy trình'))}">${filterTabs.map(([key,label])=>`<button type="button" class="sop-tier-pill${activeTier===key?' active':''}" data-sop-tier="${key}" role="tab" aria-selected="${activeTier===key}" data-i18n-data>${escapeHTML(label)}</button>`).join('')}</div>`;
    const renderSection=(title,subtitle,items)=>items.length?`<section class="sop-catalog-section"><div class="sop-section-head"><div><h2 data-i18n-data>${escapeHTML(title)}</h2><p data-i18n-data>${escapeHTML(subtitle)}</p></div><span class="sop-section-count" data-i18n-data>${items.length}</span></div><div class="sop-catalog-grid">${items.map(w=>sopCatalogCard(w,metrics,live)).join('')}</div></section>`:'';
    if(activeTier==='all'){
      catalogHTML=tierBar
        +renderSection(
          lfT('★ 主流程 · 端到端交付（推荐）','★ Main Flows · End-to-End Delivery','★ Flow chính · End-to-End (Khuyên dùng)'),
          lfT('多阶段串联（需求→规划→实现→评审→测试→PR），产出完整可合并的 PR。','Multi-stage pipelines connecting requirements, planning, coding, review, testing, and PR creation.','Quy trình đầy đủ nối nhiều chặng từ phân tích, lập plan đến code, review, test và mở Pull Request GitHub.'),
          byTier.main
        )
        +renderSection(
          lfT('轻量 nền tảng模板','Lightweight Starters','Mẫu nền tảng gọn nhẹ'),
          lfT('单层精简流程，适合日常快速交付、节省 Token。','Single-layer compact workflows for fast day-to-day delivery.','Quy trình 1 tầng chạy nhanh hằng ngày, ít tốn token.'),
          byTier.starter
        )
        +renderSection(
          lfT('子流程 · 单阶段 SOP','Sub-LOOPs · Single-Stage SOPs','Sub-LOOP · Công đoạn chuyên biệt'),
          lfT('独立专业阶段模块（含 PR 的独立交付流排在前面，其余常作为主流程子阶段）。','Standalone stage modules (code-delivery SOPs with publish-pr appear first).','Các SOP đơn lẻ theo từng công đoạn (nhóm có bước mở PR xếp trước; còn lại thường làm chặng con trong Flow chính).'),
          byTier.sub
        );
    }else{
      const shown=byTier[activeTier]||[];
      catalogHTML=tierBar+(shown.length?`<div class="sop-catalog-grid">${shown.map(w=>sopCatalogCard(w,metrics,live)).join('')}</div>`:`<div class="empty-properties sop-empty">${huiIcon('workflow-empty')}<b>${emptyText}</b></div>`);
    }
  }else{
    catalogHTML=workflows.map(w=>sopCatalogCard(w,metrics,live)).join('')||`<div class="empty-properties sop-empty">${huiIcon('workflow-empty')}<b>${emptyText}</b></div>`;
  }
  sopCatalog.innerHTML=catalogHTML;
  window.AgentFlowHarnessIcons?.hydrate?.(sopCatalog);
  sopCatalogMotion.play(sopCatalog,before,[state.projectFilter,state.sopScope,filter,sort].join('|'));
  restoreSOPCatalogFocus(sopCatalog,focus);
  syncSOPCardMenu(sopCatalog);
}
async function refreshWorkflowMetrics(){
  const opt={silent:true},query=projectQuery();
  const route={projectId:state.projectFilter||'',userId:state.currentUser?.id??null,loading:true,defaults:null};
  state.sopRunnerRoute=route;
  const current=()=>state.sopRunnerRoute===route&&route.projectId===(state.projectFilter||'')&&route.userId===(state.currentUser?.id??null);
  // The default-machine GET is read-only. Do not call refreshRunners(), which
  // also creates a binding code; use the same project context as the metrics.
  const routeCheck=(route.projectId&&route.userId!=null
    ?api('/api/runners/default'+query,opt).catch(()=>null)
    :Promise.resolve(null)).then(defaults=>{route.loading=false;route.defaults=defaults});
  route.completion=routeCheck;
  try{
    const [metrics,runs,workflows]=await Promise.all([api('/api/workflow-metrics'+query,opt),api('/api/runs',opt),api('/api/workflows',opt).catch(()=>null),routeCheck]);
    if(!current())return;
    state.data.workflowMetrics=metrics;
    if(Array.isArray(workflows)){
      state.data.workflows=workflows;
      if(state.workflow?.id&&!state.workflowDirty){
        const fresh=workflows.find(w=>w.id===state.workflow.id);
        if(fresh&&(fresh.revision||0)>(state.workflow.revision||0)){state.workflow=clone(fresh);state.workflowSaved=clone(fresh)}
      }
    }
    state.data.runs=runs;updateApprovalBadge();renderSOPCatalog();
  }catch(e){
    if(current())toast(e.message);
    await routeCheck;
    if(current())renderSOPCatalog();
  }
}
