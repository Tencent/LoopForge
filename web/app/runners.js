function runnerUICopy(zh,vi){return typeof window!=='undefined'&&window.lfLang?.()==='vi'?vi:zh}
function runnerVI(){return typeof window!=='undefined'&&window.lfLang?.()==='vi'}
function syncRunModalKnowledgeSummary(){
  const summary=$('#runKnowledgeRefsSummary'),reset=$('#runKnowledgeRefsResetBtn');
  const override=state.runModalKnowledgeRefs;
  if(summary){
    if(override===null||override===undefined)summary.textContent=lfT('默认按节点或角色配置','Defaults to each step or role');
    else if(override.length)summary.textContent=lfT(`本次覆盖：已选 ${override.length} 个连接器`,`Override for this run: ${override.length} ${override.length===1?'connector':'connectors'} selected`, `Ghi đè cho lượt chạy này: đã chọn ${override.length} đầu nối`);
    else summary.textContent=lfT('本次覆盖：不挂载知识库','Override for this run: no knowledge base', "Ghi đè cho lượt chạy này: không gắn kho tri thức");
  }
  if(reset)reset.hidden=override===null||override===undefined;
}
function runWorkflowOptionHTML(w,selectedId){
  const name=(typeof sopDisplayName==='function'?sopDisplayName(w):w.name)||w.id;
  return `<option value="${escapeHTML(w.id)}" ${w.id===selectedId?'selected':''} data-i18n-skip>${escapeHTML(name)}</option>`;
}
function renderGroupedWorkflowOptions(workflows,selectedId){
  if(!workflows.length)return '<option value="">暂无可运行 LOOP</option>';
  const groups={main:[],starter:[],sub:[],project:[]};
  for(const w of workflows){
    if(typeof catalogGeneric==='function'&&!catalogGeneric(w)){groups.project.push(w);continue}
    const tier=typeof sopCatalogTier==='function'?sopCatalogTier(w):(String(w?.id||'').startsWith('lf-pipeline-')?'main':'sub');
    (groups[tier]||groups.sub).push(w);
  }
  const sections=[
    [lfT('★ 主流程 · 端到端交付','★ Main Flows · End-to-End','★ Flow chính · End-to-End'),groups.main],
    [lfT('轻量平台模板','Lightweight Starters','Mẫu nền tảng gọn nhẹ'),groups.starter],
    [lfT('项目自建 LOOP','Project LOOPs','LOOP của dự án'),groups.project],
    [lfT('子流程 · 单阶段 SOP','Sub-LOOPs · Single-Stage','Sub-LOOP · Công đoạn'),groups.sub],
  ];
  return sections.filter(([,items])=>items.length).map(([label,items])=>`<optgroup label="${escapeHTML(label)}">${items.map(w=>runWorkflowOptionHTML(w,selectedId)).join('')}</optgroup>`).join('');
}
function openRunModal(workflowId,{dependenciesOnly=false,projectId=state.projectFilter||currentProject()?.id||'',repositoryId,initialInput}={}){
  const select=$('#runWorkflowChoice'),workflows=runnableWorkflowOptions();
  const chosen=(state.data?.workflows||[]).find(w=>w.id===workflowId)||state.workflow?.id===workflowId&&state.workflow;
  if(chosen&&!workflows.some(w=>w.id===chosen.id)&&(dependenciesOnly||!chosen.revision))workflows.unshift(chosen);
  select.innerHTML=renderGroupedWorkflowOptions(workflows,workflowId);
  select.disabled=dependenciesOnly;
  const project=(state.data?.projects||[]).find(p=>p.id===projectId);
  const repository=$('#runRepositoryChoice');
  repository.innerHTML=`<option value="">${lfT('使用任务工作区','Use task workspace','Dùng không gian làm việc của tác vụ')}</option>`+(state.data?.repositories||[]).filter(r=>r.projectId===projectId).map(r=>`<option value="${escapeHTML(r.id)}" data-i18n-skip>${escapeHTML(r.name||r.id)}</option>`).join('');
  repository.value=repositoryId??project?.defaultRepositoryId??'';
  if(!repository.value)repository.value='';
  $('#runModalTitle').textContent=dependenciesOnly?lfT('运行依赖','Run dependencies'):lfT('发起流程运行','Start a workflow run');
  $('#runModalTaskFields').hidden=dependenciesOnly;
  $('#confirmRun').hidden=dependenciesOnly;
  state.runModalProjectId=projectId;
  state.runModalDependenciesOnly=dependenciesOnly;
  state.runModalKnowledgeRefs=null;
  syncRunModalKnowledgeSummary();
  const refBtn=$('#runKnowledgeRefsBtn');
  if(refBtn)refBtn.onclick=()=>{
    if(typeof window.editKnowledgeRefs!=='function')return toast(lfT('知识库选择器尚未加载','The knowledge base picker has not loaded yet', "Bộ chọn kho tri thức chưa tải xong"));
    window.editKnowledgeRefs(currentProject()?.id||state.projectFilter||'',state.runModalKnowledgeRefs||[],refs=>{
      state.runModalKnowledgeRefs=refs;
      syncRunModalKnowledgeSummary();
    });
  };
  const resetBtn=$('#runKnowledgeRefsResetBtn');
  if(resetBtn)resetBtn.onclick=()=>{state.runModalKnowledgeRefs=null;syncRunModalKnowledgeSummary()};
  if(!dependenciesOnly){
    if(typeof initialInput==='string'){
      const input=$('#runInput');
      if(input)input.value=initialInput;
    }
  }
  $('#runModal').classList.add('open');
  select.onchange=repository.onchange=syncRunModalPreflight;
  syncRunModalPreflight();
  setTimeout(()=>(dependenciesOnly?$('#runModal .modal-close'):$('#runInput'))?.focus(),0);
}
function syncRunModalPreflight(){
  const workflowId=$('#runWorkflowChoice').value,repositoryId=$('#runRepositoryChoice').value;
  const current=state.workflow?.id===workflowId&&$('#flowView').classList.contains('active');
  const workflow=current?state.workflow:(state.data?.workflows||[]).find(w=>w.id===workflowId);
  const button=$('#confirmRun'),host=$('#runWorkflowReadiness');
  button.disabled=true;
  if(!workflow){
    host.workflowPreflightRequest=null;
    host.textContent=lfT('暂无可运行 LOOP','No runnable LOOPs');
    return;
  }
  renderWorkflowStartPreflight(host,workflow,{
    projectId:state.runModalProjectId,
    repositoryId,
    showSteps:true,
    draft:current&&!flowReadOnly(workflow)&&(state.workflowDirty||!workflow.revision),
    onSaved:state.runModalDependenciesOnly?undefined:syncRunModalPreflight,
    onResult:ready=>{
      if(button.getAttribute('aria-busy')!=='true')button.disabled=!ready||state.runModalDependenciesOnly;
    }
  });
}

// ---------- 执行机器 ----------
let runnerRefreshTimer=null;
let runnerRefreshRequest=0;
const runnerRuntimeTests=new Set();
// A probe result describes this page's last check, never an assumed login.
const runnerGrokAuth=new Map();
const runnerAuthChanges=new Map();
const runnerMaintenancePending=new Set();
const runnerWorkspaceRootPending=new Set();
const runnerRenamePending=new Set();
const runnerPrivilegedSandboxPending=new Map();
let runnerRuntimeMenu=null,runnerRuntimeTrigger=null;
async function refreshRunners(silent){
  const request=++runnerRefreshRequest;
  const projectId=currentProject()?.id||'';
  const query=projectId?`?projectId=${encodeURIComponent(projectId)}`:'';
  if(state.runnerProjectId!==projectId)renderRunnersView();
  void ensureRunnerBindCode(silent);
  try{
    const [runners,def]=await Promise.all([
      api('/api/runners'+(query||'?mine=1'),{silent:true}),
      api('/api/runners/default'+query,{silent:true})
    ]);
    if(request!==runnerRefreshRequest||projectId!==(currentProject()?.id||''))return;
    state.runners=runners||[];
    state.runnerProjectId=projectId;
    state.defaultRunnerId=def?.runnerId||'';
    state.personalDefaultRunnerId=def?.personalRunnerId??state.defaultRunnerId;
    state.projectDefaultRunnerId=def?.projectRunnerId||'';
    state.projectRunnerMode=def?.projectRunnerMode||'';
    state.platformRunner=def?.platformRunner||null;
    state.cloudPool=def?.cloudPool||null;
    state.minRunnerVersion=def?.minRunnerVersion||'';
    state.minPrivilegedSandboxRunnerVersion=def?.minPrivilegedSandboxRunnerVersion||'';
    renderRunnersView();
  }catch(e){if(!silent)toast(e.message,'info',2600,{apiError:true})}
}
// 接入命令携带一次性绑定码（10 分钟有效）：复制即用，无需先创建访问密钥。
async function ensureRunnerBindCode(silent,force=false){
  const cached=state.runnerBindCode;
  if(!force&&cached&&new Date(cached.expiresAt).getTime()>Date.now()+60_000)return;
  const refreshBtn=$('#refreshBindCode');
  if(refreshBtn&&force)refreshBtn.disabled=true;
  try{
    const out=await api('/api/runners/bind-codes',{method:'POST',silent:true,body:'{}'});
    if(out?.code){
      state.runnerBindCode=out;
      renderRunnersView();
      if(force)toast(lfT('已生成新的绑定码（10 分钟有效）','Generated a new bind code (valid for 10 minutes)','Đã tạo mã liên kết mới (hiệu lực 10 phút)'),'info',2200);
    }
  }catch(e){if(!silent)toast(e.message,'info',2600,{apiError:true})}
  finally{if(refreshBtn&&force)refreshBtn.disabled=false}
}
function runnerConcurrencyLabel(runner){
  const limit=Number(runner?.runLimit)||0;
  return limit>0?lfT(`最多同时运行 ${limit} 条`,`Up to ${limit} concurrent ${limit===1?'run':'runs'}`,`Tối đa ${limit} lượt chạy đồng thời`):lfT('不限同时运行数','No concurrency limit','Không giới hạn số lượt chạy đồng thời');
}
function runnerRunLimitHTML(runner,platform=false){
  if(platform?!runner.canEditLimit:!(Number(runner?.ownerUserId)>0))return '';
  const limit=Number(runner?.runLimit)||0;
  const scope=platform
    ?lfT('默认 10 条，平台所有项目共用此名额。按顶层 LOOP 计数。','Defaults to 10, shared by every project on the platform. Counts top-level LOOPs. ','Mặc định 10, dùng chung giữa mọi dự án trên nền tảng. Tính LOOP cấp cao nhất. ')
    :lfT('新绑定机器默认 10 条。按顶层 LOOP 计数，共享项目共用机器名额。','Newly bound machines default to 10. Counts top-level LOOPs; shared projects share the machine\'s slots. ','Máy mới liên kết mặc định 10. Tính LOOP cấp cao nhất; các dự án chia sẻ dùng chung suất máy. ');
  const tip=scope+lfT('超出名额后排队。失败、暂停、待确认的 LOOP 空闲 1 小时后自动归档并回收工作区，释放名额。继续或重试时自动恢复工作区。输入 0 或留空表示不限。','Runs over the limit queue. Failed, paused and awaiting-confirmation LOOPs idle for 1 hour are archived and their workspaces reclaimed to free slots; continuing or retrying restores the workspace. Enter 0 or leave blank for no limit.','Lượt chạy vượt hạn mức sẽ xếp hàng. LOOP thất bại, tạm dừng hoặc chờ xác nhận không hoạt động trong 1 giờ sẽ tự lưu trữ và thu hồi workspace để giải phóng suất; tiếp tục hoặc thử lại sẽ khôi phục workspace. Nhập 0 hoặc để trống nếu không giới hạn.');
  const id=platform?'runLimit-platform-runner':`runLimit-${escapeHTML(runner.id)}`;
  const control=platform?'data-platform-run-limit':`data-runner-run-limit="${escapeHTML(runner.id)}"`;
  return `<div class="runner-run-limit"><label for="${id}">${lfT('最多同时运行','Max concurrent','Tối đa chạy đồng thời')}<input id="${id}" type="number" inputmode="numeric" min="0" step="1" placeholder="${lfT('不限','Unlimited','Không giới hạn')}" value="${limit>0?limit:''}" ${control} data-i18n-data aria-label="${escapeHTML(platform?platformRunnerLabel():runner.name||runner.id)} ${lfT('最多同时运行条数','max concurrent runs')}">${lfT('条','runs','lượt')}</label><span class="runner-tip" tabindex="0" role="note" aria-label="${tip}" data-tip="${tip}">?</span></div>`;
}
async function saveRunnerRunLimit(runnerId,raw,platform=false){
  const text=String(raw??'').trim();
  const value=text===''?0:Number(text);
  if(!Number.isSafeInteger(value)||value<0){toast(lfT('请输入非负整数，0 或留空表示不限','Enter a non-negative integer; 0 or blank means no limit', "Nhập số nguyên không âm; 0 hoặc để trống là không giới hạn"));refreshRunners(true);return}
  try{
    const target=platform?'platform':encodeURIComponent(runnerId);
    const projectId=platform?currentProject()?.id||'':'';
    const query=projectId?`?projectId=${encodeURIComponent(projectId)}`:'';
    const runner=await api(`/api/runners/${target}/run-limit${query}`,{method:'PUT',body:JSON.stringify({runLimit:value})});
    if(platform){
      if(state.runnerProjectId===projectId)state.platformRunner=runner;
    }else{
      const i=(state.runners||[]).findIndex(r=>r.id===runnerId);
      if(i>=0&&runner?.id)state.runners[i]={...state.runners[i],...runner};
    }
    toast(value>0?lfT(`已设置：最多同时运行 ${value} 条`,`Saved: up to ${value} concurrent ${value===1?'run':'runs'}`,`Đã thiết lập: tối đa ${value} lượt chạy đồng thời`):lfT('已设为不限','Set to unlimited','Đã bỏ giới hạn số lượt chạy đồng thời'),'ok');renderRunnersView();
    void refreshRunners(true);
  }catch(err){toast(err.message,'info',2600,{apiError:true});refreshRunners(true)}
}
function runnerPrivilegedSandboxHTML(runner,canEdit,platform=false){
  const allowed=runner.allowPrivilegedSandbox;
  if(typeof allowed!=='boolean')return '';
  const target=platform?'platform':runner.id;
  const minVersion=state.minPrivilegedSandboxRunnerVersion;
  const supported=platform||minVersion&&runnerVersionAtLeast(runner.runnerVersion,minVersion);
  const pending=runnerPrivilegedSandboxPending.get(target);
  const editable=canEdit&&supported;
  const status=supported?(allowed?lfT('已允许','Allowed', "Đã cho phép"):lfT('已关闭','Off')):lfT('需升级 Runner','Runner upgrade required', "Cần nâng cấp Runner");
  const help=lfT('只影响后续启动的特权容器。特权容器可以访问宿主机设备。','Applies to future starts. Privileged containers can access host devices.', "Chỉ áp dụng cho container đặc quyền khởi động sau này. Container đặc quyền có thể truy cập thiết bị của máy chủ.");
  const toggle=editable?`<input type="checkbox" role="switch" data-runner-privileged-sandbox="${escapeHTML(target)}" ${(pending??allowed)?'checked':''} ${pending!==undefined?'disabled':''}>`:'';
  const label=toggle?`<label>${toggle}<span>${lfT('允许特权 Docker 沙箱','Allow privileged Docker sandboxes', "Cho phép sandbox Docker đặc quyền")}</span></label>`:`<span>${lfT('特权 Docker 沙箱','Privileged Docker sandboxes', "Sandbox Docker đặc quyền")}</span>`;
  return `<div class="runner-privileged-sandbox">
    ${label}
    ${editable?'':`<span class="runner-privileged-state">${status}</span>`}
    <span class="runner-tip" tabindex="0" role="note" aria-label="${help}" data-tip="${help}">?</span>
  </div>`;
}
async function saveRunnerPrivilegedSandbox(target,allowed){
  if(runnerPrivilegedSandboxPending.has(target))return;
  runnerPrivilegedSandboxPending.set(target,allowed);
  renderRunnersView();
  try{
    await api(`/api/runners/${encodeURIComponent(target)}/privileged-sandbox`,{method:'PUT',body:JSON.stringify({allowed}),silent:true});
    const runner=target==='platform'?state.platformRunner:(state.runners||[]).find(r=>r.id===target);
    if(runner)runner.allowPrivilegedSandbox=allowed;
    toast(lfT('特权 Docker 沙箱设置已保存','Privileged Docker sandbox setting saved', "Đã lưu cài đặt sandbox Docker đặc quyền"),'ok');
    await refreshRunners(true);
  }catch(err){
    toast(err.message,'err',2600,{apiError:true});
  }finally{
    runnerPrivilegedSandboxPending.delete(target);
    renderRunnersView();
  }
}
function runnerLoadHTML(runner){
  const parts=[];
  const limit=Number(runner.runLimit)||0;
  if(runner.load){
    parts.push(`${lfT('运行中','Running')} ${Number(runner.load.runningRuns)||0}`);
    parts.push(limit>0?`${lfT('已占','Occupied', "Đang chiếm")} ${Number(runner.load.occupiedRuns)||0} / ${limit}`:lfT('不限','Unlimited'));
    if(runner.load.queuedRuns>0)parts.push(`${lfT('排队','Queued')} ${Number(runner.load.queuedRuns)}`);
  }
  if(runner.cloudPool)parts.push(lfT(`云端池 ${Number(runner.cloudPoolOnline)||0} 台在线`,`Cloud pool: ${Number(runner.cloudPoolOnline)||0} online`, `Nhóm máy đám mây: ${Number(runner.cloudPoolOnline)||0} máy trực tuyến`));
  return parts.length?`<small class="runner-load">${parts.join(' · ')}</small>`:'';
}
function runnerStatusLabel(status,lastSeen){
  const label=status==='online'?lfT('在线','Online'):status==='offline'?lfT('离线','Offline'):(status||lfT('未知','Unknown'));
  const style=status==='online'?' online':status==='offline'?' offline':'';
  const seen=lastSeen?` title="${escapeHTML(runnerLastSeen(lastSeen))}"`:'';
  return `<span class="runner-status${style}"${seen}><i aria-hidden="true"></i>${escapeHTML(label)}</span>`;
}
const runnerCLILabels={'claude-code':'Claude Code','codex':'Codex','codebuddy':'CodeBuddy',opencode:'OpenCode',cursor:'Cursor CLI',grok:'Grok Build',agy:'Antigravity',kimi:'Kimi Code',pi:'Pi',dsh:'DeepSeek Harness',zcode:'ZCode'};
// Getters: the page language is read when the copy is shown, not when this file loads.
const runnerAuthLabel={get local(){return lfT('账号登录','Account login')},personal:'API Key'};
const runnerAuthDescription={
  get local(){return lfT('Claude Code、Codex 和 Antigravity 可以使用运行 Runner 的系统账号在这台机器上的已有登录，对话与 LOOP 的 native、Docker 沙箱均可复用。共享对话中，只有机器所有者发言时会使用此登录。','Claude Code, Codex and Antigravity can reuse the login of the system user running the Runner, in both native and Docker sandboxes for chats and LOOPs. In a shared chat, that login applies to messages from the machine owner.', "Claude Code, Codex và Antigravity có thể dùng lại phiên đăng nhập của tài khoản hệ điều hành chạy Runner trên máy này, trong cả sandbox native và Docker của trò chuyện và LOOP. Trong cuộc trò chuyện chia sẻ, chỉ dùng phiên đăng nhập đó khi chủ máy gửi tin.")},
  get personal(){return lfT('读取「个人配置」中保存的 API Key。对话使用当前发言人的 Key，LOOP 使用运行责任人的 Key。Antigravity 的 Gemini API Key 按 API 单独计费。','Uses the API Key saved in Personal settings. Chats use the current speaker\'s key; LOOPs use the run owner\'s key. Antigravity\'s Gemini API Key is billed separately per API call.', "Dùng API Key lưu trong cài đặt cá nhân. Trò chuyện dùng Key của người đang gửi tin; LOOP dùng Key của người chịu trách nhiệm lượt chạy. Gemini API Key của Antigravity được tính phí API riêng.")},
};
const runnerOSLabels={darwin:'macOS',linux:'Linux',windows:'Windows'};
function runnerKeyDescription(provider){
  if(provider==='zcode')return lfT('GLM Coding Plan 的 API Key 配合套餐专用地址可使用订阅额度，请在「个人配置」中填写。Start Plan 额度需要登录 ZCode 账号，无法通过 API Key 使用。','Enter the GLM Coding Plan API key and its dedicated endpoint in Personal Settings to use your subscription allowance. Start Plan allowance requires signing in to ZCode.');
  return lfT('该 CLI 支持 API Key。使用服务商订阅套餐提供的 Key，执行用量会计入对应的套餐额度。请在「个人配置」中填写 API Key。','This CLI supports API keys. With a key included in your provider\'s subscription, usage counts toward that plan\'s allowance. Enter the API key in Personal Settings.');
}
function runnerPersonalCredentialConfigured(provider){
  const user=userById(state.currentUser?.id)||{};
  if(provider==='codex')return !!user.codexApiKeyConfigured;
  if(provider==='claude-code')return !!user.claudeCodeApiKeyConfigured;
  if(provider==='codebuddy')return !!user.codeBuddyApiKeyConfigured;
  return !!user.agentCliCredentials?.[provider]?.apiKeyConfigured;
}
function runnerRuntimeSupportsLogin(runtime){
  return runtime.provider==='codex'||runtime.provider==='claude-code'||runtime.provider==='agy';
}
function runnerRuntimeAuthMode(runtime){
  return runnerRuntimeSupportsLogin(runtime)&&runtime.authMode!=='personal'?'local':'personal';
}
function runnerAuthHTML(runtime,key,busy,shared){
  const supportsLogin=runnerRuntimeSupportsLogin(runtime);
  const mode=shared?'personal':runnerAuthChanges.get(key)||runnerRuntimeAuthMode(runtime);
  const missing=mode==='personal'&&!runnerPersonalCredentialConfigured(runtime.provider);
  const title=missing?` title="${lfT('请在个人配置中填写 API Key','Enter an API Key in Personal settings')}"`:'';
  if(!shared&&supportsLogin)return `<select class="runner-auth-select${mode==='personal'?' is-personal':''}" data-runner-auth="${escapeHTML(key)}" aria-label="${runnerCLILabels[runtime.provider]} ${lfT('认证方式','authentication')}"${title} ${busy?'disabled':''}>
    <option value="local" ${mode==='local'?'selected':''}>${runnerAuthLabel.local}</option>
    <option value="personal" ${mode==='personal'?'selected':''}>${runnerAuthLabel.personal}</option>
  </select>`;
  const keyHelp=supportsLogin?'':`<button class="runner-auth-tip" type="button" data-runner-key-help="${runtime.provider}" aria-label="${runnerCLILabels[runtime.provider]} ${lfT('API Key 说明','API Key help')}" aria-haspopup="dialog" title="${escapeHTML(runnerKeyDescription(runtime.provider))}"><span aria-hidden="true">?</span></button>`;
  return `<span class="runner-auth-fixed"${title}><span>${runnerAuthLabel[mode]}</span>${keyHelp}</span>`;
}
function runnerRuntimeHTML(runner,runtime,shared){
  const provider=runtime.provider,label=runnerCLILabels[provider];
  if(runtime.capabilities?.includes('detected_only')){
    if(provider==='grok'&&runtime.capabilities.includes('grok_account_probe')){
      const key=runner.id+'|grok',safeKey=escapeHTML(key);
      const busy=runnerRuntimeTests.has(key);
      const chatSupported=runtime.capabilities.includes('grok_text');
      const workspaceSupported=runtime.capabilities.includes('grok_acp_workspace');
      const capabilityText=workspaceSupported
        ?lfT('个人 Runner 文本对话和已停止的 LOOP ACP 工作区','Personal Runner text chat and stopped LOOP ACP workspace','Chat văn bản và ACP workspace của LOOP đã dừng trên Runner cá nhân')
        :chatSupported
        ?lfT('仅支持个人 Runner 文本对话','Personal Runner text chat only','Chỉ chat văn bản trên Runner cá nhân')
        :lfT('仅账号及模型测试','Account and model test only','Chỉ kiểm tra tài khoản và LLM');
      const verified=runnerGrokAuth.get(key);
      const authStatus=runner.status!=='online'?lfT('离线','Offline','Ngoại tuyến')
        :busy?lfT('检查中…','Checking…','Đang kiểm tra…')
        :verified===true?lfT('已验证','Verified','Đã xác minh')
        :verified===false?lfT('未登录','Not signed in','Chưa đăng nhập')
        :lfT('尚未检查','Not checked','Chưa kiểm tra');
      return `<div class="runner-runtime-row runner-grok-probe">
        <span class="runner-runtime-label"><span class="runner-runtime-leading" aria-hidden="true"></span><span class="runner-runtime-icon grok" aria-hidden="true"><img src="/images/credentials/xai.svg" alt=""></span><span class="runner-runtime-name"><b title="${escapeHTML(capabilityText)}">Grok Build</b><small title="${escapeHTML(runtime.binaryPath||'')}">${escapeHTML(runtime.version||runtime.binaryPath||lfT('已发现','Detected','Đã phát hiện'))}</small></span></span>
        <span class="runner-auth-fixed"><span class="runner-grok-auth"><span>OAuth</span>${shared?'':`<small title="${escapeHTML(authStatus)}" aria-live="polite">${escapeHTML(authStatus)}</small>`}</span></span>
        ${shared?'':`<button class="runner-more" type="button" data-runner-runtime-menu="${safeKey}" aria-label="${label} ${lfT('更多操作','more actions','Thao tác khác')}" aria-haspopup="menu" aria-expanded="false" aria-busy="${busy}">${huiIcon(busy?'arc-spinner':'more-horizontal')}</button>`}
      </div>`;

    }
    return `<div class="runner-runtime-row off">
      <span class="runner-runtime-label"><span class="runner-runtime-name"><b>${label}</b><small title="${escapeHTML(runtime.binaryPath||'')}">${escapeHTML(runtime.version||lfT('已发现','Detected','Đã phát hiện'))}</small></span></span>
      <span class="runner-auth-fixed">${lfT('暂不支持执行','Execution not supported yet','Chưa hỗ trợ thực thi')}</span>
    </div>`;
  }
  const key=`${runner.id}|${provider}`,safeKey=escapeHTML(key);
  const testing=runnerRuntimeTests.has(key),updating=runnerMaintenancePending.has(key);
  const busy=testing||updating||runnerAuthChanges.has(key);
  const disabled=runtime.status==='disabled';
  const icon=window.AgentFlowAssistantModels?.cliIcon(provider);
  return `<div class="runner-runtime-row ${disabled?'off':''}">
    <label class="runner-runtime-label">
      <input type="checkbox" data-runner-cli="${safeKey}" ${disabled?'':'checked'} ${shared?'disabled':''} aria-label="${lfT('启用','Enable')} ${label}">
      <span class="runner-runtime-icon ${provider}" aria-hidden="true">${icon?`<img src="${icon}" alt="">`:''}</span>
      <span class="runner-runtime-name"><b>${label}</b><small title="${escapeHTML(runtime.binaryPath||'')}">${escapeHTML(runtime.version||runtime.binaryPath||lfT('已发现','Detected'))}</small></span>
    </label>
    ${runnerAuthHTML(runtime,key,busy,shared)}
    ${shared?'':`<button class="runner-more" type="button" data-runner-runtime-menu="${safeKey}" aria-label="${label} ${lfT('更多操作','more actions')}" aria-haspopup="menu" aria-expanded="false" aria-busy="${testing||updating}">${huiIcon(testing||updating?'arc-spinner':'more-horizontal')}</button>`}
  </div>`;
}
function runnerLastSeen(value){
  if(!value)return lfT('尚无心跳','No heartbeat yet');
  const seconds=Math.max(0,Math.round((Date.now()-new Date(value).getTime())/1000));
  if(seconds<60)return lfT(`${seconds} 秒前`,`${seconds}s ago`,`${seconds} giây trước`);
  if(seconds<3600)return lfT(`${Math.floor(seconds/60)} 分钟前`,`${Math.floor(seconds/60)} min ago`,`${Math.floor(seconds/60)} phút trước`);
  return new Date(value).toLocaleString();
}
function runnerFallbackCopyText(text,trigger){
  if(typeof document.execCommand!=='function')return false;
  const field=document.createElement('textarea');
  field.value=text;
  field.readOnly=true;
  field.tabIndex=-1;
  field.setAttribute('aria-hidden','true');
  field.style.cssText='position:fixed;top:0;left:0;width:1px;height:1px;padding:0;border:0;opacity:0;pointer-events:none;font-size:16px';
  const previousFocus=document.activeElement;
  const container=trigger?.closest?.('dialog[open]')||trigger?.parentNode||document.body;
  container.appendChild(field);
  try{
    field.focus({preventScroll:true});
    field.select();
    field.setSelectionRange?.(0,field.value.length);
    return !!document.execCommand('copy');
  }catch{
    return false;
  }finally{
    field.remove();
    const restore=trigger?.isConnected?trigger:previousFocus;
    restore?.focus?.({preventScroll:true});
  }
}
function runnerSelectCommand(el,text){
  if(!el||!window.getSelection||!document.createRange)return false;
  try{
    const range=document.createRange();
    range.selectNodeContents(el);
    const selection=window.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    return selection.toString().trim()===text;
  }catch{return false}
}
function runnerCopyCommand(btn,text,message,sourceEl){
  const done=()=>{
    toast(message,'ok');
    if(!btn.classList.contains('copied'))btn.dataset.label=btn.textContent;
    btn.textContent=lfT('已复制','Copied','Đã sao chép');btn.classList.add('copied');
    clearTimeout(btn._copiedTimer);
    btn._copiedTimer=setTimeout(()=>{
      if(btn.dataset.label!==undefined){btn.textContent=btn.dataset.label;delete btn.dataset.label}
      btn.classList.remove('copied');
    },1400);
  };
  const failed=()=>{
    const selected=text&&runnerSelectCommand(sourceEl,text);
    toast(selected?lfT('命令已选中，请按 Ctrl+C 或 ⌘+C 复制','Command selected. Press Ctrl+C or ⌘+C to copy.','Đã chọn lệnh. Nhấn Ctrl+C hoặc ⌘+C để sao chép.')
      :lfT('复制失败，请手动选择复制','Copy failed. Select the text and copy it manually.','Sao chép thất bại. Hãy chọn văn bản và sao chép thủ công.'));
  };
  const fallback=()=>{
    if(runnerFallbackCopyText(text,btn)){done();return}
    failed();
  };
  if(!text){failed();return}
  if(window.isSecureContext&&navigator.clipboard?.writeText){
    navigator.clipboard.writeText(text).then(done).catch(fallback);
    return;
  }
  fallback();
}
function runnerShellQuote(value){
  return "'"+String(value).replaceAll("'","'\"'\"'")+"'";
}
function runnerWorkspacePathValid(path){
  return path.startsWith('/')&&!/[\x00-\x1f\x7f-\x9f]/.test(path);
}
function runnerProfileValid(profile){
  return /^[A-Za-z0-9][A-Za-z0-9._-]{0,47}$/.test(profile);
}
function runnerNoControlChars(value){
  return !/[\x00-\x1f\x7f-\x9f]/.test(value);
}
function runnerNextProfileSuggestion(){
  const existing=new Set((state.runners||[]).map(r=>String(r.name||'').trim().toLowerCase()));
  for(let idx=Math.max(1,(state.runners||[]).length+1);idx<=99;idx++){
    const candidate=`acc-${idx}`;
    if(!existing.has(candidate)&&!existing.has(`agy-${candidate}`)&&!existing.has(`runner-${candidate}`))return idx;
  }
  return (state.runners||[]).length+1;
}
function runnerProjectWritable(project){
  const userId=Number(state.currentUser?.id)||0;
  return !!(userId>0&&project&&!project.archivedAt&&(Number(project.ownerId)===userId||
    project.members?.some(m=>Number(m.userId)===userId&&String(m.role||'').trim().toLowerCase()!=='viewer')));
}
// The server always names the platform runner domain.PlatformRunnerName; show it in the page language.
function platformRunnerLabel(){
  return lfT('平台执行机器（云端）','Platform runner (cloud)', "Máy thực thi nền tảng (đám mây)");
}
function platformRunnerCardHTML(runner,isDefault,canSetDefault){
  const name=escapeHTML(platformRunnerLabel());
  const limit=runner.canEditLimit?runnerRunLimitHTML(runner,true):`<span class="runner-limit-label">${runnerConcurrencyLabel(runner)}</span>`;
  return `<article class="runner-card runner-platform-card panel ${isDefault?'is-default':''}">
    <div class="runner-platform-main">
      <span class="runner-machine-icon" aria-hidden="true">${huiIcon('server')}</span>
      <div class="runner-card-title">
        <div class="runner-card-name"><b title="${name}">${name}</b><span class="runner-tag">${lfT('平台自带','Built-in','Tích hợp sẵn')}</span>${isDefault?`<span class="runner-tag default">${lfT('此项目默认','Project default', "Mặc định dự án")}</span>`:''}</div>
        ${runnerLoadHTML(runner)}
      </div>
    </div>
    <div class="runner-platform-controls">
      ${runnerStatusLabel(runner.status)}
      <span class="runner-platform-sep" aria-hidden="true"></span>
      ${limit}
      ${runnerPrivilegedSandboxHTML(runner,runner.canEditLimit,true)}
      ${canSetDefault?`<button type="button" class="button small ${isDefault?'ghost':'hui-btn-soft'}" data-runner-platform-default>${isDefault?'清除项目默认':'设为项目默认'}</button>`:''}
    </div>
  </article>`;
}
function renderRunnersView(){
  const list=$('#runnersList');if(!list)return;
  const origin=location.origin.replaceAll("'", "'\"'\"'");
  const installerURL=`${origin}/runners/install.sh`;
  const bindInstallURL=$('#bindInstallURL'),bindServerURL=$('#bindServerURL');
  if(bindInstallURL)bindInstallURL.textContent=installerURL;
  if(bindServerURL)bindServerURL.textContent=origin;
  const tokenSpan=$('#bindToken');
  if(tokenSpan)tokenSpan.textContent=state.runnerBindCode?.code||lfT('生成中…','Generating…');
  const copyBtn=$('#copyBindCommand');
  const refreshCodeBtn=$('#refreshBindCode');
  const nameInput=$('#bindRunnerName'),nameError=$('#bindRunnerNameError');
  const concInput=$('#bindConcurrency'),concError=$('#bindConcurrencyError');
  const modeSelect=$('#bindRunMode'),modeArg=$('#bindModeArg');
  const profileInput=$('#bindProfile'),profileError=$('#bindProfileError');
  const profileHomeInput=$('#bindProfileHome'),profileHomeError=$('#bindProfileHomeError');
  const labelsInput=$('#bindLabels'),labelsError=$('#bindLabelsError');
  const noAutoUpdateCheck=$('#bindNoAutoUpdate');
  const noReuseSandboxCheck=$('#bindNoReuseSandbox');
  const advancedDetails=$('#bindAdvancedDetails');
  const extraArgsSpan=$('#bindExtraArgs');
  const workspaceInput=$('#bindWorkspaceRoot');
  const workspaceArg=$('#bindWorkspaceArg');
  const workspaceError=$('#bindWorkspaceError');
  const uninstallProfileArg=$('#uninstallProfileArg');
  const presetBtns=[...document.querySelectorAll('[data-runner-preset]')];
  const setPresetActive=(key)=>presetBtns.forEach(b=>b.classList.toggle('is-active',b.dataset.runnerPreset===key));
  const syncBindCommand=()=>{
    const nameVal=nameInput?nameInput.value.trim():'';
    const nameOK=!nameVal||runnerNoControlChars(nameVal);
    if(nameInput&&nameError){
      nameInput.setAttribute('aria-invalid',String(!nameOK));
      nameError.hidden=nameOK;
    }
    const rawConc=concInput?concInput.value.trim():'1';
    const concNum=rawConc===''?1:Number(rawConc);
    const concOK=Number.isInteger(concNum)&&concNum>=1&&concNum<=32;
    if(concInput&&concError){
      concInput.setAttribute('aria-invalid',String(!concOK));
      concError.hidden=concOK;
    }
    const profileVal=profileInput?profileInput.value.trim():'';
    const profileOK=!profileVal||runnerProfileValid(profileVal);
    if(profileInput&&profileError){
      profileInput.setAttribute('aria-invalid',String(!profileOK));
      profileError.hidden=profileOK;
    }
    const homeVal=profileHomeInput&&profileHomeInput.value.trim()?profileHomeInput.value.trim():'';
    const homeOK=!homeVal||runnerWorkspacePathValid(homeVal);
    if(profileHomeInput&&profileHomeError){
      profileHomeInput.setAttribute('aria-invalid',String(!homeOK));
      profileHomeError.hidden=homeOK;
    }
    const labelsVal=labelsInput?labelsInput.value.trim():'';
    const labelsOK=!labelsVal||runnerNoControlChars(labelsVal);
    if(labelsInput&&labelsError){
      labelsInput.setAttribute('aria-invalid',String(!labelsOK));
      labelsError.hidden=labelsOK;
    }
    const wsVal=workspaceInput&&workspaceInput.value.trim()?workspaceInput.value:'';
    const wsOK=!wsVal||runnerWorkspacePathValid(wsVal);
    if(workspaceInput&&workspaceError){
      workspaceInput.setAttribute('aria-invalid',String(!wsOK));
      workspaceError.hidden=wsOK;
    }
    const mode=modeSelect?modeSelect.value:'service';
    if(modeArg){
      modeArg.textContent=mode==='service'?' --service':mode==='install-only'?' --no-start':'';
    }
    const extra=[];
    if(nameVal&&nameOK)extra.push(`--name ${runnerShellQuote(nameVal)}`);
    if(concOK&&concNum>1)extra.push(`--concurrency ${concNum}`);
    if(profileVal&&profileOK)extra.push(`--profile ${runnerShellQuote(profileVal)}`);
    if(homeVal&&homeOK)extra.push(`--home ${runnerShellQuote(homeVal)}`);
    if(labelsVal&&labelsOK)extra.push(`--labels ${runnerShellQuote(labelsVal)}`);
    if(noAutoUpdateCheck?.checked)extra.push('--no-auto-update');
    if(noReuseSandboxCheck?.checked)extra.push('--no-reuse-sandbox');
    if(extraArgsSpan){
      extraArgsSpan.textContent=extra.length?' '+extra.join(' '):'';
    }
    if(workspaceArg){
      workspaceArg.textContent=wsVal&&wsOK?` --workspace ${runnerShellQuote(wsVal)}`:'';
    }
    if(uninstallProfileArg){
      uninstallProfileArg.textContent=profileVal&&profileOK?` --profile ${runnerShellQuote(profileVal)}`:'';
    }
    if(copyBtn)copyBtn.disabled=!(nameOK&&concOK&&profileOK&&homeOK&&labelsOK&&wsOK);
  };
  const applyPreset=(key)=>{
    setPresetActive(key);
    if(key==='standard'){
      if(nameInput)nameInput.value='';
      if(concInput)concInput.value='1';
      if(modeSelect)modeSelect.value='service';
      if(profileInput)profileInput.value='';
      if(workspaceInput)workspaceInput.value='';
      if(profileHomeInput)profileHomeInput.value='';
      if(labelsInput)labelsInput.value='';
      if(noAutoUpdateCheck)noAutoUpdateCheck.checked=false;
      if(noReuseSandboxCheck)noReuseSandboxCheck.checked=false;
    }else if(key==='multi'){
      const n=runnerNextProfileSuggestion();
      if(nameInput)nameInput.value=`agy-acc-${n}`;
      if(concInput)concInput.value='4';
      if(modeSelect)modeSelect.value='service';
      if(profileInput)profileInput.value=`acc-${n}`;
      if(profileHomeInput)profileHomeInput.value=`/home/ubuntu/agy-profiles/acc-${n}`;
      if(workspaceInput)workspaceInput.value=`/home/ubuntu/agy-profiles/acc-${n}/workspace`;
      if(labelsInput)labelsInput.value=`acc-${n}`;
      if(noAutoUpdateCheck)noAutoUpdateCheck.checked=true;
      if(noReuseSandboxCheck)noReuseSandboxCheck.checked=false;
      if(advancedDetails)advancedDetails.open=true;
    }else if(key==='high'){
      if(nameInput)nameInput.value='';
      if(concInput)concInput.value='4';
      if(modeSelect)modeSelect.value='service';
      if(profileInput)profileInput.value='';
      if(workspaceInput)workspaceInput.value='';
      if(profileHomeInput)profileHomeInput.value='';
      if(labelsInput)labelsInput.value='high-cpu';
      if(noAutoUpdateCheck)noAutoUpdateCheck.checked=false;
      if(noReuseSandboxCheck)noReuseSandboxCheck.checked=false;
    }else if(key==='debug'){
      if(nameInput)nameInput.value='';
      if(concInput)concInput.value='1';
      if(modeSelect)modeSelect.value='foreground';
      if(profileInput)profileInput.value='';
      if(workspaceInput)workspaceInput.value='';
      if(profileHomeInput)profileHomeInput.value='';
      if(labelsInput)labelsInput.value='debug';
      if(noAutoUpdateCheck)noAutoUpdateCheck.checked=true;
      if(noReuseSandboxCheck)noReuseSandboxCheck.checked=false;
    }
    syncBindCommand();
  };
  presetBtns.forEach(btn=>{btn.onclick=()=>applyPreset(btn.dataset.runnerPreset)});
  for(const el of [nameInput,concInput,profileInput,profileHomeInput,labelsInput,workspaceInput]){
    if(el)el.oninput=()=>{setPresetActive('');syncBindCommand()};
  }
  for(const el of [modeSelect,noAutoUpdateCheck,noReuseSandboxCheck]){
    if(el)el.onchange=()=>{setPresetActive('');syncBindCommand()};
  }
  syncBindCommand();
  if(refreshCodeBtn)refreshCodeBtn.onclick=()=>void ensureRunnerBindCode(false,true);
  if(copyBtn)copyBtn.onclick=()=>{
    const pre=$('#bindCliCommand');
    const text=(pre?.textContent||'').trim();
    runnerCopyCommand(copyBtn,text,lfT('已复制，10 分钟内有效','Copied; valid for 10 minutes','Đã sao chép; có hiệu lực 10 phút'),pre);
  };
  const uninstallInstallURL=$('#uninstallInstallURL');
  if(uninstallInstallURL)uninstallInstallURL.textContent=installerURL;
  const copyUnBtn=$('#copyUninstallCommand');
  if(copyUnBtn)copyUnBtn.onclick=()=>{
    const pre=$('#uninstallCliCommand');
    const text=(pre?.textContent||'').trim();
    runnerCopyCommand(copyUnBtn,text,lfT('已复制卸载命令','Uninstall command copied'),pre);
  };
  const project=currentProject();
  const projectId=project?.id||'';
  const projectLoaded=state.runnerProjectId===projectId;
  const canSetMode=projectLoaded&&!!projectId&&runnerProjectWritable(project);
  const projectMode=projectLoaded?state.projectRunnerMode||'':'';
  const platform=projectLoaded?state.platformRunner:null;
  const own=r=>r.ownerUserId===state.currentUser?.id;
  const runners=(state.runners||[]).filter(r=>own(r)||projectLoaded);
  const personalDefaultId=state.personalDefaultRunnerId??state.defaultRunnerId??'';
  const projectDefaultId=projectLoaded?state.projectDefaultRunnerId||'':'';
  const defaultId=projectLoaded?state.defaultRunnerId||'':'';
  $('#runnerCount').textContent=String(runners.length);
  const dispatchBar=$('#runnerDispatchBar');
  if(dispatchBar)dispatchBar.classList.toggle('is-auto',projectMode==='auto');
  const dispatchLabel=$('#runnerDispatchLabel');
  if(dispatchLabel)dispatchLabel.textContent=projectId?lfT('本项目执行调度','Project dispatch'):lfT('当前执行调度','Execution dispatch');
  const dispatchHint=$('#runnerDispatchHint');
  if(dispatchHint){
    dispatchHint.hidden=!canSetMode;
    dispatchHint.textContent=!canSetMode?'':projectMode==='auto'
      ?lfT('已开启自动分配：新建顶层 LOOP 将在「平台机器」和兼容的「可用机器」间自动调度。','Auto-assign is on: new top-level LOOPs are scheduled across the platform machine and compatible available runners.')
      :lfT('开启「自动分配」后，新建顶层 LOOP 将在「平台机器」和兼容的「可用机器」间自动调度；也可在下方指定单台机器为项目默认。','Turn on Auto-assign to schedule new top-level LOOPs across the platform machine and compatible available runners, or set a single runner below as the project default.');
  }
  const autoAssign=$('#runnerAutoAssign');
  if(autoAssign){
    const active=projectMode==='auto';
    autoAssign.hidden=!canSetMode;
    autoAssign.classList.toggle('hui-btn-soft',active);
    autoAssign.classList.toggle('ghost',!active);
    autoAssign.setAttribute('aria-pressed',String(active));
    autoAssign.textContent=active?lfT('已开启自动分配','Auto-assign on', "Đã bật tự phân bổ"):lfT('自动分配','Auto-assign');
    autoAssign.title=lfT('自动分配涵盖平台机器与兼容的可用机器','Auto-assign covers the platform machine and compatible available runners');
    autoAssign.onclick=()=>setDefaultRunner('',projectId,active?'':'auto');
  }
  const poolStatus=$('#runnerPoolStatus');
  if(poolStatus){
    const def=runners.find(r=>r.id===defaultId),pool=state.cloudPool;
    let text='',warn=false;
    if(projectMode==='auto'){
      const usable=runners.filter(r=>r.canUseInProject&&!runnerDefaultBlocker(r)).length+(platform?.status==='online'?1:0);
      text=lfT(`此项目 LOOP 自动分配 · ${usable} 台在线机器可用`,`Project LOOPs auto-assigned · ${usable} online ${usable===1?'runner':'runners'} available`,`Tự phân bổ LOOP của dự án · ${usable} máy trực tuyến khả dụng`);
      warn=usable===0;
    }else if(projectMode==='platform'){
      text=`${lfT('此项目默认','Project default','Mặc định dự án')} · ${platformRunnerLabel()}`;
      warn=platform?.status==='offline';
    }else if(def){
      warn=def.status!=='online';
      const label=projectDefaultId?lfT('此项目默认','Project default','Mặc định dự án'):lfT('个人默认','Personal default','Mặc định cá nhân');
      text=warn?lfT(`${label}执行机器已离线，请启动机器或更改默认`,`${label} runner is offline; start it or change the default`,`Máy mặc định đã ngoại tuyến (${label}); hãy khởi động máy hoặc đổi mặc định`):`${label} · ${def.name||def.id}`;
    }else if(platform){
      warn=platform.status!=='online';
      text=warn?lfT('平台执行机器离线','Platform runner offline','Máy thực thi nền tảng ngoại tuyến'):lfT('在平台云端执行','Runs in the platform cloud','Thực thi trên đám mây nền tảng');
    }else if(pool?.configured){
      warn=!pool.online;
      text=pool.online?lfT(`云端执行 · ${pool.online} 台在线`,`Cloud execution · ${pool.online} online`,`Thực thi đám mây · ${pool.online} máy trực tuyến`):lfT('云端暂无在线机器，新任务最多等待 10 分钟','No cloud runner online; new tasks wait up to 10 minutes','Hiện không có máy đám mây trực tuyến; tác vụ mới sẽ chờ tối đa 10 phút.');
    }else{
      text=lfT('在平台云端执行','Runs in the platform cloud','Thực thi trên đám mây của nền tảng');
    }
    if(runnerVI())poolStatus.setAttribute?.('data-i18n-skip','');else poolStatus.removeAttribute?.('data-i18n-skip');
    poolStatus.textContent=text;poolStatus.classList.toggle('warn',warn);
  }
  const focusedMenu=document.activeElement?.dataset.runnerRuntimeMenu;
  const focusedUpdate=document.activeElement?.dataset.runnerCheckUpdate;
  const focusedShare=document.activeElement?.dataset.runnerShare;
  const focusedWorkspaceRoot=document.activeElement?.dataset.runnerWorkspaceRoot;
  const focusedRename=document.activeElement?.dataset.runnerRename;
  const focusedPrivilege=document.activeElement?.dataset.runnerPrivilegedSandbox;
  const focusedPlatform=document.activeElement?.hasAttribute('data-runner-platform-default');
  closeRunnerRuntimeMenu();
  const platformSection=$('#platformRunnerSection');
  const platformHost=$('#platformRunnerHost');
  if(platformSection&&platformHost){
    platformSection.hidden=!platform;
    platformHost.innerHTML=platform?platformRunnerCardHTML(platform,projectMode==='platform',canSetMode):'';
  }
  const runnerCards=runners.map(r=>{
    const isDefault=r.id===defaultId;
    const discoveredCLIs=(r.runtimes||[]).filter(rt=>runnerCLILabels[rt.provider]);
    const shared=!own(r);
    const isPersonalDefault=r.id===personalDefaultId;
    const isProjectDefault=r.id===projectDefaultId;
    const canSetProjectDefault=projectLoaded&&projectId&&r.canUseInProject&&!isProjectDefault;
    const cliRows=discoveredCLIs.map(rt=>runnerRuntimeHTML(r,rt,shared)).join('');
    const cliSection=cliRows||`<div class="runner-runtime-empty">${lfT('未发现支持的 Agent CLI','No supported Agent CLI found')}</div>`;
    const osLabel=runnerOSLabels[r.os]||r.os||'?';
    const defaultBlocker=runnerDefaultBlocker(r);
    const checking=runnerMaintenancePending.has(r.id);
    const name=escapeHTML(r.name||r.id);
    const rename=shared?'':`<button class="runner-card-rename" type="button" data-runner-rename="${escapeHTML(r.id)}" data-i18n-data data-i18n-aria-skip title="${escapeHTML(lfT('重命名','Rename','Đổi tên'))}" aria-label="${escapeHTML(lfT(`重命名 ${r.name||r.id}`,`Rename ${r.name||r.id}`,`Đổi tên ${r.name||r.id}`))}" aria-haspopup="dialog">${huiIcon('edit')}</button>`;
    const settingsItems=[
      shared?`<span class="runner-limit-label">${runnerConcurrencyLabel(r)}</span>`:runnerRunLimitHTML(r),
      runnerPrivilegedSandboxHTML(r,!shared)
    ].filter(Boolean).join('');
    const toolButtons=[
      shared?'':`<button class="button ghost small" type="button" data-runner-workspace-root="${escapeHTML(r.id)}" aria-haspopup="dialog" ${r.status==='online'?'':'disabled'}>${huiIcon('folder')}<span>${lfT('工作区目录','Workspace root','Thư mục workspace')}</span></button>`,
      shared?'':`<button class="button ghost small" type="button" data-runner-share="${escapeHTML(r.id)}" aria-haspopup="dialog">${huiIcon('users')}<span>${lfT('共享项目','Shared projects','Dự án dùng chung')}${r.sharedProjectIds?.length?lfT(`（${r.sharedProjectIds.length}）`,` (${r.sharedProjectIds.length})`,` (${r.sharedProjectIds.length})`):''}</span></button>`,
      shared||r.status==='online'?'':`<button class="button danger-outline small" type="button" data-remove-runner="${escapeHTML(r.id)}" title="机器已不再使用时移除绑定">${huiIcon('trash')}<span>移除</span></button>`
    ].filter(Boolean).join('');
    const defaultButtons=[
      isPersonalDefault?'<button class="button ghost small" type="button" data-set-default="">清除个人默认</button>':'',
      !shared&&!isPersonalDefault?`<button class="button hui-btn-soft small" type="button" ${defaultBlocker?`disabled title="${escapeHTML(defaultBlocker)}"`:''} data-set-default="${escapeHTML(r.id)}">设为个人默认</button>`:'',
      isProjectDefault?'<button class="button ghost small" type="button" data-set-project-default="">清除项目默认</button>':'',
      canSetProjectDefault?`<button class="button hui-btn-soft small" type="button" ${defaultBlocker?`disabled title="${escapeHTML(defaultBlocker)}"`:''} data-set-project-default="${escapeHTML(r.id)}">设为项目默认</button>`:''
    ].filter(Boolean).join('');
    return `<article class="runner-card panel ${isDefault?'is-default':''}">
      <div class="runner-card-head">
        <span class="runner-machine-icon" aria-hidden="true">${huiIcon('monitor')}</span>
        <div class="runner-card-title">
          <div class="runner-card-name"><span class="runner-card-name-line"><b title="${name}" data-i18n-skip>${name}</b>${rename}</span>${isProjectDefault?`<span class="runner-tag default">${lfT('此项目默认','Project default', "Mặc định dự án")}</span>`:isPersonalDefault?`<span class="runner-tag default">${lfT('个人默认','Personal default', "Mặc định cá nhân")}</span>`:''}${shared?`<span class="runner-tag">${lfT('项目共享','Shared with project', "Chia sẻ với dự án")}</span>`:''}</div>
          <small>${escapeHTML(osLabel)} · ${escapeHTML(r.arch||'?')} · Runner ${escapeHTML(r.runnerVersion||lfT('未知','unknown'))}</small>
          ${runnerLoadHTML(r)}
        </div>
        <div class="runner-head-actions">${runnerStatusLabel(r.status,r.lastSeenAt)}${shared?'':`<button class="button ghost runner-check-update" type="button" data-runner-check-update="${escapeHTML(r.id)}" ${r.status!=='online'?'disabled':checking?'aria-disabled="true"':''}>${huiIcon(checking?'arc-spinner':'refresh')}${checking?lfT('处理中…','Working…'):lfT('检查更新','Check for updates')}</button>`}</div>
      </div>
      <div class="runner-runtime-list${shared?' is-shared':''}">
        ${cliRows?`<div class="runner-runtime-heading"><span>CLI</span><button class="runner-auth-help" type="button" data-runner-auth-help aria-label="${lfT('模型认证说明','Model authentication help')}" aria-haspopup="dialog">${lfT('模型认证','Model auth')} ${huiIcon('info')}</button></div>`:''}
        ${cliSection}
      </div>
      <div class="runner-card-foot">
        <div class="runner-card-settings">${settingsItems}</div>
        ${toolButtons||defaultButtons?`<div class="runner-card-action">${toolButtons?`<div class="runner-card-tools">${toolButtons}</div>`:''}${defaultButtons?`<div class="runner-card-defaults">${defaultButtons}</div>`:''}</div>`:''}
      </div>
    </article>`;
  }).join('');
  list.innerHTML=runnerCards||`<div class="runner-empty"><b>${lfT('还没有机器','No runners yet')}</b><span>${lfT('执行上方命令后自动出现','Runners appear here after you run the command above')}</span></div>`;
  const platformDefault=platformHost?.querySelector('[data-runner-platform-default]');
  if(platformDefault){
    platformDefault.onclick=()=>setDefaultRunner('',projectId,projectMode==='platform'?'':'platform');
    if(focusedPlatform)platformDefault.focus({preventScroll:true});
  }
  // Bind click handlers via JS (CSP blocks inline onclick attributes).
  list.querySelectorAll('[data-set-default]').forEach(btn=>btn.onclick=()=>{
    setDefaultRunner(btn.dataset.setDefault||'');
  });
  list.querySelectorAll('[data-set-project-default]').forEach(btn=>{
    btn.onclick=()=>setDefaultRunner(btn.dataset.setProjectDefault,projectId);
  });
  list.querySelectorAll('[data-runner-rename]').forEach(button=>{
    button.onclick=()=>editRunnerName(runners.find(r=>r.id===button.dataset.runnerRename));
    if(button.dataset.runnerRename===focusedRename)button.focus({preventScroll:true});
  });
  list.querySelectorAll('[data-runner-workspace-root]').forEach(button=>{
    button.onclick=()=>editRunnerWorkspaceRoot(button.dataset.runnerWorkspaceRoot);
    if(!button.disabled&&button.dataset.runnerWorkspaceRoot===focusedWorkspaceRoot)button.focus({preventScroll:true});
  });
  list.querySelectorAll('[data-runner-share]').forEach(btn=>{
    btn.onclick=()=>editRunnerSharing(runners.find(r=>r.id===btn.dataset.runnerShare));
    if(btn.dataset.runnerShare===focusedShare)btn.focus({preventScroll:true});
  });
  list.querySelectorAll('[data-remove-runner]').forEach(btn=>btn.onclick=()=>removeRunner(btn.dataset.removeRunner));
  list.querySelectorAll('[data-runner-cli]').forEach(cb=>cb.onchange=()=>{
    cb.closest('.runner-runtime-row')?.classList.toggle('off',!cb.checked);
    const [runnerId,provider]=cb.dataset.runnerCli.split('|');
    toggleRunnerRuntime(runnerId,provider,cb.checked);
  });
  for(const scope of [platformHost,list]){
    scope?.querySelectorAll('[data-runner-run-limit],[data-platform-run-limit]').forEach(input=>{
      input.onchange=()=>saveRunnerRunLimit(input.dataset.runnerRunLimit,input.value,input.hasAttribute('data-platform-run-limit'));
      input.onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();input.blur()}};
    });
    scope?.querySelectorAll('[data-runner-privileged-sandbox]').forEach(input=>{
      input.onchange=()=>saveRunnerPrivilegedSandbox(input.dataset.runnerPrivilegedSandbox,input.checked);
      if(input.dataset.runnerPrivilegedSandbox===focusedPrivilege&&!input.disabled)input.focus({preventScroll:true});
    });
  }
  list.querySelectorAll('[data-runner-auth]').forEach(select=>{
    select.onchange=()=>{
      const [runnerId,provider]=select.dataset.runnerAuth.split('|');
      setRunnerRuntimeAuth(runnerId,provider,select.value);
    };
    window.enhanceSelect?.(select)?.refresh?.();
  });
  list.querySelectorAll('[data-runner-auth-help]').forEach(btn=>btn.onclick=()=>afAlert({
    title:lfT('模型认证方式','Model authentication'),
    message:`${runnerAuthLabel.local}\n${runnerAuthDescription.local}\n\n${runnerAuthLabel.personal}\n${runnerAuthDescription.personal}`
  }));
  list.querySelectorAll('[data-runner-key-help]').forEach(btn=>btn.onclick=()=>{
    const provider=btn.dataset.runnerKeyHelp;
    return afAlert({
      title:`${runnerCLILabels[provider]} ${lfT('API Key 说明','API Key help')}`,
      message:runnerKeyDescription(provider)
    });
  });
  list.querySelectorAll('[data-runner-runtime-menu]').forEach(btn=>{
    btn.onclick=()=>showRunnerRuntimeMenu(btn);
    btn.onkeydown=e=>{if(e.key==='ArrowDown'||e.key==='ArrowUp'){e.preventDefault();showRunnerRuntimeMenu(btn,e.key==='ArrowUp')}};
    if(btn.dataset.runnerRuntimeMenu===focusedMenu)btn.focus({preventScroll:true});
  });
  list.querySelectorAll('[data-runner-check-update]').forEach(btn=>{
    btn.onclick=()=>checkRunnerUpdate(btn.dataset.runnerCheckUpdate);
    if(!btn.disabled&&btn.dataset.runnerCheckUpdate===focusedUpdate)btn.focus({preventScroll:true});
  });
  [platformHost,list].forEach(el=>el&&window.AgentFlowHarnessIcons?.hydrate?.(el));
  if(!runnerRefreshTimer)runnerRefreshTimer=setInterval(()=>{
    if(!document.hidden&&activeViewName()==='runners'&&!runnerRuntimeTrigger&&!$('#confirmModal.open')&&!$('#runnerCliLoginModal.open')&&!$('.hui-select-trigger[aria-expanded="true"]')&&!document.activeElement?.matches?.('[data-runner-run-limit],[data-platform-run-limit],[data-runner-auth],[data-runner-key-help],#runnersView .hui-select-trigger'))refreshRunners(true);
  },15000);
}
async function editRunnerName(runner){
  if(!runner||runnerRenamePending.has(runner.id))return;
  runnerRenamePending.add(runner.id);
  const original=runner.name||runner.id;
  let name=original;
  let message='';
  try{
    for(;;){
      const value=await afPrompt({
        title:lfT('重命名执行机器','Rename execution machine','Đổi tên máy thực thi'),label:lfT('显示名称','Display name','Tên hiển thị'),
        message,defaultValue:name,confirmText:lfT('保存','Save')
      });
      if(value===null)return;
      name=value.trim();
      if(name===original)return;
      if(name&&[...name].length<=120&&!/[\x00-\x1f\x7f-\x9f]/.test(name))break;
      message=lfT('执行机器名称须为 1 到 120 个字符，且不能包含控制字符','Use 1 to 120 characters without control characters','Tên máy thực thi phải có từ 1 đến 120 ký tự và không chứa ký tự điều khiển.');
    }
    await api(`/api/runners/${encodeURIComponent(runner.id)}/name`,{method:'PUT',body:JSON.stringify({name})});
    toast(lfT('执行机器名称已更新','Execution machine renamed','Đã đổi tên máy thực thi.'),'ok');
    await refreshRunners(true);
  }catch(err){toast(err.message,'err',2600,{apiError:true})}
  finally{runnerRenamePending.delete(runner.id)}
}
async function editRunnerWorkspaceRoot(runnerId){
  if(runnerWorkspaceRootPending.has(runnerId))return;
  runnerWorkspaceRootPending.add(runnerId);
  const endpoint=`/api/runners/${encodeURIComponent(runnerId)}/workspace-root`;
  try{
    const {path:current}=await api(endpoint,{silent:true});
    let value=current;
    let message=lfT('保存后，新建工作区使用此目录。已有工作区沿用各自的路径。','New workspaces use this folder after saving. Existing workspaces keep their paths.','Sau khi lưu, workspace mới sẽ dùng thư mục này. Các workspace hiện có vẫn giữ đường dẫn cũ.');
    for(;;){
      value=await afPrompt({
        title:lfT('更改工作区根目录','Change workspace root','Đổi thư mục gốc workspace'),
        label:lfT('执行机器上的绝对路径','Absolute path on the execution machine','Đường dẫn tuyệt đối trên máy thực thi'),
        message,defaultValue:value,confirmText:lfT('保存','Save')
      });
      if(value===null||value===current)return;
      if(!runnerWorkspacePathValid(value)){
        message=lfT('请输入执行机器上的绝对路径。','Enter an absolute path on the execution machine.');
        continue;
      }
      try{
        await api(endpoint,{method:'PUT',body:JSON.stringify({path:value}),silent:true});
        toast(lfT('工作区根目录已更新','Workspace root updated','Đã cập nhật thư mục gốc workspace'),'ok');
        return;
      }catch(err){message=err.message}
    }
  }catch(err){
    toast(err.code==='runner_workspace_root_upgrade_required'
      ?lfT('请先更新 Runner，再在线修改工作区根目录','Update the Runner to change its workspace root online','Hãy cập nhật Runner trước khi đổi thư mục gốc workspace trực tuyến')
      :err.message,'err');
  }finally{
    runnerWorkspaceRootPending.delete(runnerId);
  }
}
async function editRunnerSharing(runner){
  const projects=(state.data.projects||[]).filter(runnerProjectWritable);
  const shared=new Set(runner.sharedProjectIds||[]);
  const projectIds=await afOpenDialog(modal=>{
    $('#confirmTitle').innerHTML=`${lfT('共享','Share')} <span data-i18n-skip>${escapeHTML(runner.name||runner.id)}</span>`;
    $('#confirmMessage').textContent=projects.length
      ?lfT('所选项目的可写成员可以在这台机器上运行代码，执行时使用各自的凭据。','Members with write access to the selected projects can run code on this machine, each with their own credentials.', "Thành viên có quyền ghi của dự án đã chọn có thể chạy mã trên máy này bằng thông tin xác thực riêng.")
      :lfT('加入项目并获得写权限后，即可共享这台机器。','Join a project with write access to share this machine with it.', "Tham gia dự án và có quyền ghi để chia sẻ máy này.");
    const ok=$('#confirmOkBtn');
    ok.textContent='保存';
    ok.className='button primary';
    $('#confirmCancelBtn').textContent='取消';
    setConfirmIcon('info','monitor');
    const fields=document.createElement('fieldset');
    fields.className='runner-share-projects';
    fields.setAttribute('aria-label',lfT('共享项目','Shared projects', "Dự án chia sẻ"));
    fields.innerHTML=projects.map(p=>`<label><input type="checkbox" value="${escapeHTML(p.id)}" ${shared.has(p.id)?'checked':''}> <span data-i18n-skip>${escapeHTML(p.name||p.id)}</span></label>`).join('');
    if(projects.length)modal.querySelector('.confirm-modal-footer').before(fields);
    return {focus:fields.querySelector('input')||ok,value:accepted=>{
      fields.remove();
      return accepted?[...fields.querySelectorAll('input:checked')].map(input=>input.value):null;
    }};
  });
  if(!projectIds)return;
  try{
    await api(`/api/runners/${encodeURIComponent(runner.id)}/shared-projects`,{method:'PUT',body:JSON.stringify({projectIds})});
    toast(lfT('已更新共享项目','Shared projects updated', "Đã cập nhật dự án chia sẻ"),'ok');
    await refreshRunners(true);
  }catch(err){toast(err.message,'err',2600,{apiError:true})}
}
async function removeRunner(runnerId){
  const runner=(state.runners||[]).find(r=>r.id===runnerId);
  if(!await afConfirm({title:lfT('移除执行机器','Remove runner','Gỡ máy thực thi'),message:lfT(`确定移除 ${runner?.name||runnerId}？之后如需再用这台机器，重新复制接入命令执行即可。`,`Remove ${runner?.name||runnerId}? To use this machine again later, copy and run the connect command again.`,`Gỡ máy thực thi “${runner?.name||runnerId}”? Để sử dụng lại, sao chép và chạy lại lệnh kết nối.`),confirmText:lfT('移除','Remove','Gỡ'),isDanger:true}))return;
  try{
    await api(`/api/runners/${encodeURIComponent(runnerId)}`,{method:'DELETE'});
    toast('已移除','ok');refreshRunners(true);
  }catch(err){toast(err.message,'info',2600,{apiError:true})}
}
// Mirrors domain.Runner.DefaultSelectionBlocker so the page and
// PUT /api/runners/default refuse the same machines with the same reason.
function runnerVersionAtLeast(have,want){
  const parse=v=>{const parts=String(v||'').trim().replace(/^v/,'').split('.');return parts.every(p=>/^\d+$/.test(p))?parts.map(Number):null};
  const h=parse(have),w=parse(want);
  if(!w)return true;
  if(!h)return false;
  for(let i=0;i<w.length;i++){const hv=h[i]||0;if(hv!==w[i])return hv>w[i]}
  return true;
}
function runnerDefaultBlocker(r){
  if(r.status!=='online')return lfT('机器离线','Runner offline','Máy ngoại tuyến');
  const min=state.minRunnerVersion||'';
  if(min&&!runnerVersionAtLeast(r.runnerVersion,min))return lfT(`执行机器版本 ${r.runnerVersion||'未知'} 过低，需升级至 ${min} 及以上`,`Runner version ${r.runnerVersion||'unknown'} is too old; upgrade to ${min} or later`,`Phiên bản máy thực thi ${r.runnerVersion||'không rõ'} quá cũ; cần nâng lên ${min} trở lên`);
  return '';
}
let runnerPreferenceSaving=false;
async function setDefaultRunner(runnerId,projectId='',mode=''){
  if(runnerPreferenceSaving)return;
  runnerPreferenceSaving=true;
  try{
    const query=projectId?`?projectId=${encodeURIComponent(projectId)}`:'';
    const out=await api('/api/runners/default'+query,{method:'PUT',body:JSON.stringify(mode?{mode}:{runnerId,mode})});
    toast(out?.message||'已更新','ok');await refreshRunners(true);
  }catch(err){toast(err.message,'info',2600,{apiError:true})}
  finally{runnerPreferenceSaving=false}
}
function toggleRunnerRuntime(runnerId,provider,enabled){
  return runnerRuntimeRequest(runnerId,provider,enabled?'online':'disabled');
}
async function runnerRuntimeRequest(runnerId,provider,status){
  try{
    await api('/api/runners/runtimes',{method:'PUT',body:JSON.stringify({runnerId,provider,status})});
    toast(status==='online'?lfT(`${runnerCLILabels[provider]||provider} 已启用`,`${runnerCLILabels[provider]||provider} enabled`,`${runnerCLILabels[provider]||provider} đã bật`):lfT(`${runnerCLILabels[provider]||provider} 已停用`,`${runnerCLILabels[provider]||provider} disabled`,`${runnerCLILabels[provider]||provider} đã tắt`),'ok');refreshRunners(true);
  }catch(err){toast(err.message,'info',2600,{apiError:true});refreshRunners(true)}
}
async function setRunnerRuntimeAuth(runnerId,provider,authMode){
  const key=`${runnerId}|${provider}`;
  runnerAuthChanges.set(key,authMode);
  renderRunnersView();
  try{
    await api('/api/runners/runtimes',{method:'PUT',body:JSON.stringify({runnerId,provider,authMode})});
    const ready=runnerPersonalCredentialConfigured(provider);
    toast(authMode==='personal'
      ?(ready?lfT('将使用「个人配置」中的 API Key','Will use the API Key from Personal settings'):lfT('已切换，请先到「个人配置」补充该 CLI 的 API Key','Switched; add an API Key for this CLI in Personal settings'))
      :lfT('将使用这台机器上已登录的 CLI 账号','Will use the CLI account signed in on this machine'),ready||authMode!=='personal'?'ok':undefined);
  }catch(err){toast(err.message,'err',2600,{apiError:true})}
  finally{
    await refreshRunners(true);
    runnerAuthChanges.delete(key);
    renderRunnersView();
  }
}
function grokAccountLoginCommand(){
  return 'profile="$HOME/.loopforge-grok-account"\n(umask 077; mkdir -p "$profile/.grok") && cd "$profile" && env -i HOME="$profile" GROK_HOME="$profile/.grok" PATH="$PATH" LANG=C.UTF-8 GROK_DISABLE_AUTOUPDATER=1 grok login --device-auth';
}
function showGrokLogin(){
  return afAlert({
    title:'Grok Build — OAuth',
    message:lfT('在 Runner 的系统账户下运行以下命令。使用独立登录目录，不读取已有 CLI 密钥。','Run these commands as the Runner OS user. A dedicated profile keeps your existing CLI login separate.','Chạy các lệnh sau bằng tài khoản hệ điều hành của Runner. Hồ sơ đăng nhập riêng không dùng phiên CLI hiện có.')+'\n\n'+grokAccountLoginCommand()
  });
}
// Translate platform-owned probe errors, never provider diagnostics.
function runnerGrokErrorText(text){
  switch(text){
    case 'Unsupported Grok probe action':return lfT('不支持的 Grok 检查操作',text,'Thao tác kiểm tra Grok không được hỗ trợ');
    case 'Update Runner to check Grok account':return lfT('请升级 Runner 以检查 Grok 账号',text,'Hãy cập nhật Runner để kiểm tra tài khoản Grok');
    case 'Grok account/model check failed on the execution machine':return lfT('执行机器上的 Grok 账号或模型检查失败',text,'Không thể kiểm tra tài khoản/mô hình Grok trên máy thực thi');
    case 'Invalid Grok probe response':return lfT('Grok 检查响应无效',text,'Phản hồi kiểm tra Grok không hợp lệ');
    default:return text;
  }
}
async function probeGrokAccount(runnerId,action){
  const key=runnerId+'|grok';
  if(runnerRuntimeTests.has(key))return;
  runnerRuntimeTests.add(key);renderRunnersView();
  try{
    const out=await api('/api/runners/runtimes/test',{method:'POST',silent:true,body:JSON.stringify({runnerId,provider:'grok',action})});
    if(typeof out?.authenticated==='boolean')runnerGrokAuth.set(key,out.authenticated);
    else runnerGrokAuth.delete(key);
    if(!out?.authenticated){toast(lfT('请先登录 Grok','Sign in to Grok first','Chưa đăng nhập Grok. Hãy dùng nút Đăng nhập.'),'err',5000);return}
    if(action==='models'){
      const models=Array.isArray(out.models)?out.models:[];
      if(!models.length){toast(lfT('没有可用模型','No available models','Không có model khả dụng'),'err');return}
      const runner=(state.runners||[]).find(item=>item.id===runnerId);
      const grokRuntime=(runner?.runtimes||[]).find(item=>item.provider==='grok');
      const chatSupported=!!grokRuntime?.capabilities?.includes('grok_text');
      const workspaceSupported=!!grokRuntime?.capabilities?.includes('grok_acp_workspace');
      const chatNote=workspaceSupported
        ?lfT('支持已停止的 LOOP ACP 工作区；终端在隔离的临时快照中运行','Stopped LOOP ACP workspace is available; terminal runs on an isolated temporary snapshot','Hỗ trợ ACP workspace của LOOP đã dừng; terminal chạy trên snapshot cách ly tạm thời')
        :chatSupported
        ?lfT('模型可在 Chat 中使用；仅支持个人 Runner 文本对话','Models are available in Chat; text chat runs on your personal Runner','Model dùng được trong Chat; chỉ chat văn bản trên Runner cá nhân')
        :lfT('当前 Runner 版本暂不支持 Chat 执行，请升级 Runner','Chat execution requires a newer Runner version','Runner hiện tại chưa hỗ trợ Chat; hãy nâng cấp Runner');
      afAlert({title:'Grok Build — '+lfT('可用模型','Available models','Model khả dụng'),message:models.map(id=>String(id)+(id===out.defaultModel?' ('+lfT('默认','Default','Mặc định')+')':'')).join('\n')+'\n\n'+chatNote});
      return
    }
    if(action==='test'&&!out.modelVerified){toast(lfT('模型未验证','Model not verified','Chưa xác minh LLM'),'err');return}
    toast(action==='test'?lfT('Grok OAuth 模型测试通过','Grok OAuth model test passed','Kiểm thử Grok OAuth thành công'):lfT('Grok 账号已登录','Grok account signed in','Đã đăng nhập tài khoản Grok'),'ok');
  }catch(err){runnerGrokAuth.delete(key);toast(lfT('Grok 检查失败','Grok check failed','Kiểm tra Grok thất bại')+' — '+runnerGrokErrorText(err.message),'err',5000,{data:true})}
  finally{runnerRuntimeTests.delete(key);renderRunnersView()}
}
async function testRunnerRuntime(runnerId,provider){
  const key=`${runnerId}|${provider}`;
  if(runnerRuntimeTests.has(key)||runnerAuthChanges.has(key))return;
  runnerRuntimeTests.add(key);
  renderRunnersView();
  try{
    await api('/api/runners/runtimes/test',{method:'POST',silent:true,body:JSON.stringify({runnerId,provider})});
    toast(lfT(`${runnerCLILabels[provider]} 测试通过`,`${runnerCLILabels[provider]} test passed`, `${runnerCLILabels[provider]} kiểm thử thành công`),'ok');
  }catch(err){toast(`${runnerCLILabels[provider]}${lfT('：',': ',': ')}${lfServerErrorText(err.message)}`,'err',5000)}
  finally{
    runnerRuntimeTests.delete(key);
    renderRunnersView();
  }
}

function closeRunnerRuntimeMenu(restoreFocus=false){
  if(!runnerRuntimeTrigger)return;
  const trigger=runnerRuntimeTrigger;
  runnerRuntimeTrigger=null;
  runnerRuntimeMenu.hidden=true;
  trigger.setAttribute('aria-expanded','false');
  window.HuiPopover?.release(closeRunnerRuntimeMenu);
  if(restoreFocus&&trigger.isConnected)trigger.focus({preventScroll:true});
}
function showRunnerRuntimeMenu(trigger,last=false){
  if(runnerRuntimeTrigger===trigger)return closeRunnerRuntimeMenu(true);
  closeRunnerRuntimeMenu();
  const [id,provider]=trigger.dataset.runnerRuntimeMenu.split('|'),key=trigger.dataset.runnerRuntimeMenu;
  const runner=(state.runners||[]).find(item=>item.id===id);
  const runtime=runner?.runtimes?.find(item=>item.provider===provider);
  if(!runtime)return;
  if(!runnerRuntimeMenu){
    runnerRuntimeMenu=document.createElement('div');
    runnerRuntimeMenu.className='issue-action-popover runner-runtime-menu';
    runnerRuntimeMenu.setAttribute('role','menu');
    document.body.appendChild(runnerRuntimeMenu);
  }
  const menu=runnerRuntimeMenu;
  const testBusy=runnerRuntimeTests.has(key),updateBusy=runnerMaintenancePending.has(key);
  const grok=provider==='grok'&&runtime.capabilities?.includes('grok_account_probe');
  const offline=runner.status!=='online';
  const actions=grok?[
    {label:lfT('网页登录 OAuth','Web OAuth Login','Đăng nhập OAuth trên web'),icon:'terminal',disabled:testBusy||offline,run:()=>openRunnerCLILogin(runner,runtime)},
    {label:lfT('OAuth 登录','Sign in with OAuth','Đăng nhập OAuth'),icon:'user',disabled:testBusy,run:showGrokLogin},
    {label:lfT('检查账号','Check account','Kiểm tra tài khoản'),icon:'check',disabled:testBusy||offline,run:()=>probeGrokAccount(id,'status')},
    ...(runtime.capabilities.includes('grok_model_catalog')?[{label:lfT('获取模型列表','Load models','Tải danh sách mô hình'),icon:'layers',disabled:testBusy||offline,run:()=>probeGrokAccount(id,'models')}]:[]),
    {label:lfT('测试模型','Test LLM','Kiểm thử LLM'),icon:'flask',title:lfT('可能消耗账号额度','May consume account quota','Có thể sử dụng hạn mức tài khoản'),disabled:testBusy||offline,run:()=>probeGrokAccount(id,'test')}
  ]:[
    ...(runnerProviderSupportsWebLogin(provider)?[{label:lfT('网页登录 CLI','Web CLI Login','Đăng nhập CLI trên web'),icon:'terminal',disabled:testBusy||runnerAuthChanges.has(key)||offline,run:()=>openRunnerCLILogin(runner,runtime)}]:[]),
    {label:testBusy?lfT('测试中…','Testing…'):lfT('测试','Test'),icon:'flask',disabled:testBusy||runnerAuthChanges.has(key)||runner.status!=='online'||runtime.status==='disabled',run:()=>testRunnerRuntime(id,provider)},
    {label:updateBusy?lfT('更新中…','Updating…'):lfT('更新','Update'),icon:'download',disabled:updateBusy||runner.status!=='online',run:()=>updateRunnerCLI(runner,runtime)},
    {label:lfT('模型列表','Models'),icon:'layers',disabled:runnerAuthChanges.has(key),run:()=>showRunnerModels(runner,runtime)}
  ];
  menu.innerHTML=actions.map((action,index)=>`<button type="button" role="menuitem" tabindex="-1" class="issue-popover-item" data-action="${index}" ${action.title?`title="${escapeHTML(action.title)}"`: ''} ${action.disabled?'disabled':''}>${huiIcon(action.icon)}${action.label}</button>`).join('');
  menu.setAttribute('aria-label',`${runnerCLILabels[provider]} ${lfT('更多操作','more actions')}`);
  menu.hidden=false;
  runnerRuntimeTrigger=trigger;
  trigger.setAttribute('aria-expanded','true');
  const enabled=[...menu.querySelectorAll('button:not(:disabled)')];
  menu.onclick=e=>{
    const item=e.target.closest('[data-action]');
    if(!item||item.disabled)return;
    closeRunnerRuntimeMenu(true);
    actions[Number(item.dataset.action)].run();
  };
  menu.onkeydown=e=>{
    const at=enabled.indexOf(document.activeElement),step=e.key==='ArrowUp'?-1:1;
    if(e.key==='Escape'){e.preventDefault();e.stopPropagation();closeRunnerRuntimeMenu(true)}
    else if(e.key==='Tab'){closeRunnerRuntimeMenu(true)}
    else if(e.key==='ArrowDown'||e.key==='ArrowUp'){
      e.preventDefault();enabled[(at+step+enabled.length)%enabled.length]?.focus();
    }else if(e.key==='Home'||e.key==='End'){
      e.preventDefault();enabled[e.key==='Home'?0:enabled.length-1]?.focus();
    }
  };
  window.HuiPopover?.claim(closeRunnerRuntimeMenu,target=>menu.contains(target)||trigger.contains(target));
  window.HuiPopover?.place(trigger,menu,{width:grok?228:220,align:'end'});
  window.AgentFlowHarnessIcons?.hydrate?.(menu);
  (last?enabled.at(-1):enabled[0])?.focus({preventScroll:true});
}
function showRunnerModels(runner,runtime){
  const provider=runtime.provider,local=runnerRuntimeAuthMode(runtime)==='local';
  const separateCatalog=local&&(provider==='codex'||provider==='claude-code');
  const kind=CREDENTIAL_KINDS.find(item=>item.models?.engine===provider);
  if(!kind)return;
  return afOpenDialog(modal=>{
    $('#confirmTitle').textContent=`${runnerCLILabels[provider]} ${lfT('模型列表','models')}`;
    const keySource=kind.extra?.url?lfT('API Key 和服务地址','API Key and service URL'):kind.extra?lfT('API Key 和网络环境','API Key and network environment'):'API Key';
    $('#confirmMessage').textContent=separateCatalog
      ?lfT('用于这台机器的账号登录。清空目录后使用 CLI 自带的模型。','Used with this machine\'s account login. Clear the list to use the CLI\'s built-in models.', "Dùng cho đăng nhập tài khoản trên máy này. Xóa danh sách để dùng mô hình mặc định của CLI.")
      :local
      ?lfT('与个人配置共用模型目录。获取时使用这台机器的账号登录。','Shares the model list with Personal settings. Fetching uses this machine\'s account login.')
      :lfT(`与个人配置共用模型目录。获取时使用个人配置里的 ${keySource}。`,`Shares the model list with Personal settings. Fetching uses the ${keySource} from Personal settings.`, `Dùng chung danh mục mô hình với cài đặt cá nhân. Khi tải, sử dụng ${keySource} trong cài đặt cá nhân.`);
    const ok=$('#confirmOkBtn'),cancel=$('#confirmCancelBtn'),card=modal.querySelector('.confirm-modal-card');
    const panel=document.createElement('div');
    panel.className='credential-panel runner-model-editor';
    panel.dataset.credentialRow=kind.key;
    const savedModels=separateCatalog?runner.loginModels?.[provider]||[]:undefined;
    panel.innerHTML=credentialCatalogHTML(kind,credentialUser(),{runnerLogin:local,label:local?runnerAuthLabel.local:'API Key',savedModels});
    modal.querySelector('.confirm-modal-footer').before(panel);
    card.classList.add('runner-model-card');
    const catalog=panel.querySelector('[data-credential-catalog]');
    loadCredentialEffortCatalogs().then(()=>refreshCredentialCatalogEfforts(catalog));
    if(local){
      catalog.probeModels=()=>api(`/api/runners/${encodeURIComponent(runner.id)}/models/probe`,{
        method:'POST',body:JSON.stringify({provider}),silent:true
      });
    }
    ok.textContent='保存';ok.className='button primary';ok.disabled=true;
    cancel.textContent='取消';
    setConfirmIcon('info','layers');
    let saving=false;
    const syncSave=()=>{if(!saving)ok.disabled=!credentialCatalogDirty(catalog)};
    catalog.onCatalogChange=syncSave;
    catalog.oninput=event=>{
      if(event.target.closest('[data-catalog-probe]'))return syncCredentialCatalogProbe(catalog);
      event.target.closest('.credential-input')?.classList.remove('is-bad');
      syncCredentialCatalogEfforts(event.target.closest('[data-catalog-row]'));
      syncSave();
    };
    catalog.onclick=event=>{
      const button=event.target.closest('[data-catalog-act]');
      if(button&&!button.disabled)credentialCatalogAction(button.dataset.catalogAct,panel,catalog,button);
    };
    catalog.onpointerdown=event=>{
      const grip=event.target.closest('[data-catalog-grip]');
      if(grip)startCredentialCatalogDrag(event,grip);
    };
    catalog.onkeydown=event=>{
      credentialCatalogKeydown(event);
      if(event.key==='Enter'&&event.target.tagName==='INPUT'){
        // Enter that picks an IME candidate stays in the field and must not
        // reach the dialog, which would confirm it.
        event.stopPropagation();
        if(event.isComposing||event.keyCode===229)return;
        event.preventDefault();
        if(event.target.matches('[data-catalog-field]')&&!ok.disabled)ok.click();
      }
    };
    const submit=async event=>{
      event.stopImmediatePropagation();
      if(saving)return;
      const models=credentialCatalogPayload(catalog);
      if(!models||!validateCredentialCatalog(catalog,models))return;
      saving=true;
      ok.disabled=true;
      cancel.disabled=true;
      ok.textContent='保存中…';
      catalog.inert=true;
      try{
        if(separateCatalog){
          const updated=await api(`/api/runners/${encodeURIComponent(runner.id)}/models`,{
            method:'PUT',body:JSON.stringify({provider,models})
          });
          state.runners=(state.runners||[]).map(item=>item.id===runner.id?{...updated,canUseInProject:item.canUseInProject}:item);
          $('#chatNextFrame')?.contentWindow?.postMessage({type:'agentflow-environments-changed'},location.origin);
        }else{
          await saveCredential(kind.key,{models});
        }
        toast(lfT('模型列表已保存','Model list saved'),'ok');
        if(panel.isConnected)confirmPromiseResolve?.(true);
      }catch(err){
        if(panel.isConnected){
          toast(err.message,'err');
          ok.textContent='保存';ok.disabled=false;cancel.disabled=false;catalog.inert=false;
        }
      }finally{saving=false}
    };
    hydrateCredentialIcons(panel);
    ok.addEventListener('click',submit,true);
    return {focus:catalog.querySelector('[data-catalog-act="probe"]'),value:()=>{
      ok.removeEventListener('click',submit,true);
      ok.disabled=false;cancel.disabled=false;
      panel.remove();
      card.classList.remove('runner-model-card');
    }};
  });
}
function runnerMaintenancePath(id,provider,status=false){
  const params=new URLSearchParams();
  if(provider)params.set('provider',provider);
  if(status)params.set('status','1');
  return `/api/runners/${encodeURIComponent(id)}/maintenance${params.size?'?'+params.toString():''}`;
}
async function checkRunnerUpdate(id){
  if(runnerMaintenancePending.has(id))return;
  runnerMaintenancePending.add(id);
  renderRunnersView();
  try{
    const result=await api(runnerMaintenancePath(id),{silent:true});
    if(result.status==='updating'||result.status==='restarting'){
      await followRunnerUpdate(id);
    }else if(result.status==='available'&&result.canUpdate){
      const confirmed=await afConfirm({title:lfT('Runner 有可用更新','Runner update available','Runner có bản cập nhật'),message:lfT(`当前版本 ${result.current||'未知'}。更新会重启空闲的 Runner。`,`Current version ${result.current||'unknown'}. Updating restarts the Runner when it is idle.`, `Phiên bản hiện tại ${result.current||'không rõ'}. Cập nhật sẽ khởi động lại Runner khi rảnh.`),confirmText:lfT('立即更新','Update now','Cập nhật ngay'),info:true});
      if(confirmed){
        await api(runnerMaintenancePath(id),{method:'POST',silent:true});
        await followRunnerUpdate(id);
      }
    }else if(result.status==='current'){
      toast(lfT(`Runner ${result.current||''} 已是平台当前版本`,`Runner ${result.current||''} is already the platform version`,`Runner ${result.current||''} đã ở phiên bản hiện tại của nền tảng`).replace('  ',' '),'ok');
    }else{
      toast(result.message||lfT('暂时无法检查更新','Cannot check for updates right now'),'err',5000);
    }
  }catch(err){toast(err.message,'err',5000)}
  finally{
    runnerMaintenancePending.delete(id);
    renderRunnersView();
  }
}
async function updateRunnerCLI(runner,runtime){
  const id=runner.id,provider=runtime.provider,label=runnerCLILabels[provider],key=`${id}|${provider}`;
  if(!runtime.capabilities?.some(capability=>capability==='native_update'||capability==='managed_update')){
    await afAlert({title:lfT(`更新 ${label}`,`Update ${label}`, `Cập nhật ${label}`),message:lfT('请在这台执行机器上使用原来的安装方式更新。更新后刷新机器列表即可看到版本。','Update it on this runner the way it was installed, then refresh the runner list to see the new version.')});
    return;
  }
  if(runnerMaintenancePending.has(key))return;
  runnerMaintenancePending.add(key);
  renderRunnersView();
  try{
    await api(runnerMaintenancePath(id,provider),{method:'POST',silent:true});
    await followRunnerUpdate(id,provider);
  }catch(err){toast(err.message,'err',5000)}
  finally{
    runnerMaintenancePending.delete(key);
    renderRunnersView();
  }
}
async function followRunnerUpdate(id,provider){
  const label=provider?runnerCLILabels[provider]:'Runner';
  const deadline=Date.now()+(provider?45:8)*60000;
  while(Date.now()<deadline){
    await new Promise(resolve=>setTimeout(resolve,3000));
    const result=await api(runnerMaintenancePath(id,provider,true),{silent:true}).catch(()=>null);
    if(!result||result.status==='updating'||result.status==='restarting')continue;
    if(result.status==='current'||result.status==='updated'){
      const version=result.version||result.current;
      toast(lfT(`${label}${version?' '+version:''} 已就绪`,`${label}${version?' '+version:''} is ready`, `${label}${version?' '+version:''} đã sẵn sàng`),'ok');
      await refreshRunners(true);
    }else if(provider&&result.status==='manual'){
      await afAlert({title:lfT(`更新 ${label}`,`Update ${label}`, `Cập nhật ${label}`),message:result.message||lfT('请在执行机器上使用该 CLI 原来的安装方式更新','Update this CLI on the runner the way it was installed')});
    }else if(result.status==='ready'){
      toast(lfT(`${label} 更新状态已中断，请刷新确认版本`,`${label} update status was interrupted; refresh to confirm the version`, `Trạng thái cập nhật ${label} bị gián đoạn; hãy làm mới để kiểm tra phiên bản`),'err',5000);
    }else{
      toast(result.message||lfT(`${label} 还有可用更新，请再次检查`,`${label} still has an update available; check again`, `${label} vẫn có bản cập nhật; hãy kiểm tra lại`),result.status==='failed'?'err':'info',5000);
    }
    return;
  }
  toast(lfT(`等待 ${label} 更新超时，请稍后检查版本`,`Timed out waiting for the ${label} update; check the version later`, `Hết thời gian chờ cập nhật ${label}; hãy kiểm tra phiên bản sau`),'err',5000);
}
function runnerProviderSupportsWebLogin(provider){
  return ['agy','claude-code','codex','codebuddy','cursor','grok','opencode'].includes(provider);
}
function decodeRunnerTerminalBytes(b64,decoder){
  if(!b64)return '';
  const bin=atob(b64),bytes=new Uint8Array(bin.length);
  for(let i=0;i<bin.length;i++)bytes[i]=bin.charCodeAt(i);
  return decoder.decode(bytes,{stream:true});
}
function sanitizeRunnerTerminalChunk(text){
  return String(text||'')
    .replace(/\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g,'')
    .replace(/\x1b\[[0-?]*[ -/]*[@-~]/g,'')
    .replace(/\x1b[@-Z\\-_]/g,'')
    .replace(/\r\n/g,'\n')
    .replace(/\r/g,'\n')
    .replace(/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]/g,'');
}
function extractRunnerTerminalOSC8URLs(raw){
  const found=[];
  const re=/\x1b\]8;[^;\x07\x1b]*;(https:\/\/[^\x07\x1b\s]+)(?:\x07|\x1b\\)/g;
  let m;
  while((m=re.exec(String(raw||'')))!==null){
    const url=m[1].replace(/[.,;!?]+$/,'');
    if(url.length>12)found.push(url);
  }
  return found;
}
let runnerXtermPromise=null;
function ensureRunnerXterm(){
  if(window.Terminal)return Promise.resolve(window.Terminal);
  if(runnerXtermPromise)return runnerXtermPromise;
  runnerXtermPromise=new Promise(resolve=>{
    if(!document.querySelector('link[data-runner-xterm-css]')){
      const link=document.createElement('link');
      link.rel='stylesheet';
      link.href='/vscode-web/node_modules/@xterm/xterm/css/xterm.css';
      link.setAttribute('data-runner-xterm-css','1');
      document.head.appendChild(link);
    }
    const existing=document.querySelector('script[data-runner-xterm-js]');
    if(existing){
      existing.addEventListener('load',()=>resolve(window.Terminal||null),{once:true});
      existing.addEventListener('error',()=>{runnerXtermPromise=null;resolve(null)},{once:true});
      return;
    }
    const script=document.createElement('script');
    script.src='/vscode-web/node_modules/@xterm/xterm/lib/xterm.js';
    script.setAttribute('data-runner-xterm-js','1');
    script.onload=()=>resolve(window.Terminal||null);
    script.onerror=()=>{runnerXtermPromise=null;resolve(null)};
    document.head.appendChild(script);
  });
  return runnerXtermPromise;
}
function isRunnerLoginUtilityURL(raw){
  try{
    const u=new URL(raw);
    const host=u.hostname.toLowerCase();
    const path=u.pathname.replace(/\/+$/,'')||'/';
    if(host==='antigravity.google'&&(path==='/terms'||path==='/privacy'))return true;
    if(host==='policies.google.com'&&(path==='/privacy'||path==='/terms'))return true;
  }catch{}
  return false;
}
function mergeRunnerLoginURL(list,candidate){
  const url=String(candidate||'').replace(/[.,;!?]+$/,'');
  if(url.length<=12||isRunnerLoginUtilityURL(url))return false;
  for(let i=0;i<list.length;i++){
    if(list[i]===url)return false;
    if(list[i].startsWith(url))return false;
    if(url.startsWith(list[i])){list[i]=url;return true}
  }
  list.push(url);
  if(list.length>5)list.shift();
  return true;
}
let activeRunnerCliLogin=null;
function closeRunnerCLILogin(){
  const session=activeRunnerCliLogin;
  activeRunnerCliLogin=null;
  if(session){
    session.closed=true;
    clearTimeout(session.timer);
    clearTimeout(session.resizeTimer);
    session.resizeObserver?.disconnect();
    session.resizeObserver=null;
    try{session.term?.dispose()}catch{}
    session.term=null;
    if(session.onKeyDown){
      document.removeEventListener('keydown',session.onKeyDown);
      session.onKeyDown=null;
    }
    if(session.id&&!session.exited){
      api(`/api/runners/${encodeURIComponent(session.runnerId)}/cli-login`,{
        method:'POST',silent:true,
        body:JSON.stringify({provider:session.provider,operation:'close',id:session.id})
      }).catch(()=>{});
    }
    refreshRunners(true);
  }
  const modal=$('#runnerCliLoginModal');
  if(modal){
    modal.classList.remove('open');
    modal.setAttribute('aria-hidden','true');
  }
}
async function openRunnerCLILogin(runner,runtime){
  if(!runner||!runtime||!runnerProviderSupportsWebLogin(runtime.provider))return;
  closeRunnerCLILogin();
  const modal=$('#runnerCliLoginModal'),title=$('#runnerCliLoginTitle'),sub=$('#runnerCliLoginSubtitle');
  const statusEl=$('#runnerCliLoginStatus'),notice=$('#runnerCliLoginNotice'),urlsHost=$('#runnerCliLoginUrls');
  const outputEl=$('#runnerCliLoginOutput'),keysEl=$('#runnerCliLoginKeys'),form=$('#runnerCliLoginForm');
  const inputEl=$('#runnerCliLoginInput'),sendBtn=$('#runnerCliLoginSend');
  const closeBtn=$('#runnerCliLoginClose'),doneBtn=$('#runnerCliLoginDone');
  const termMetaEl=$('#runnerCliLoginTermMeta'),pasteBtn=$('#runnerCliLoginPasteBtn'),restartBtn=$('#runnerCliLoginRestartBtn');
  if(!modal||!outputEl)return;

  const label=runnerCLILabels[runtime.provider]||runtime.provider;
  const runnerLabel=runner.name||runner.id;
  const session={
    runnerId:runner.id,provider:runtime.provider,id:'',closed:false,exited:false,
    timer:null,resizeTimer:null,resizeObserver:null,term:null,fallbackEl:null,
    cols:96,rows:26,inputQueue:[],flushingInput:false,
    rawBuffer:'',buffer:'',urls:[],decoder:new TextDecoder('utf-8',{stream:true})
  };
  activeRunnerCliLogin=session;

  title.textContent=lfT(`${label} 网页登录`,`${label} Web Login`,`Đăng nhập ${label} trên web`);
  sub.textContent=`${runnerLabel} (${runner.id})${runtime.binaryPath?' · '+runtime.binaryPath:''}`;
  notice.textContent=lfT(
    '仅运行白名单允许的 CLI 官方登录流程并绑定该执行机器自己的账户目录（不开放任意主机 Shell）。可直接点击终端窗口使用方向键 / Tab / Space / Enter 交互，或打开下方授权链接后再粘贴回调地址或授权码。',
    'Runs only the whitelisted CLI sign-in command inside this Runner profile HOME. Click the terminal below to interact directly (Arrows, Tab, Space, Enter), or open an OAuth URL below and paste the callback URL or code.',
    'Chỉ chạy lệnh đăng nhập CLI chính thức trong hồ sơ máy thực thi này. Có thể nhấp trực tiếp vào màn hình terminal bên dưới để điều hướng (Mũi tên, Tab, Space, Enter), hoặc mở liên kết OAuth rồi dán URL callback / mã xác nhận.'
  );
  inputEl.placeholder=lfT('输入回调 URL、授权码或文本并回车发送…','Paste callback URL, auth code, or text and press Enter…','Dán URL callback, mã xác nhận hoặc lệnh rồi nhấn Enter để gửi…');
  sendBtn.textContent=lfT('发送','Send','Gửi');
  doneBtn.textContent=lfT('关闭','Close','Đóng');
  if(pasteBtn)pasteBtn.textContent=lfT('粘贴','Paste','Dán');
  if(restartBtn)restartBtn.textContent=lfT('重启会话','Restart','Khởi động lại');
  if(termMetaEl)termMetaEl.textContent='xterm-256color';

  const setStatus=(mode,text)=>{
    statusEl.className='runner-cli-login-status'+(mode?' is-'+mode:'');
    statusEl.textContent=text;
  };
  const renderUrls=()=>{
    if(!session.urls.length){urlsHost.hidden=true;urlsHost.innerHTML='';return}
    urlsHost.hidden=false;
    urlsHost.innerHTML=session.urls.map((url,idx)=>`<div class="runner-cli-login-url-row"><a class="runner-cli-login-url-text" href="${escapeHTML(url)}" target="_blank" rel="noopener noreferrer" title="${escapeHTML(url)}">${escapeHTML(url)}</a><span class="runner-cli-login-url-actions"><a class="button primary small" href="${escapeHTML(url)}" target="_blank" rel="noopener noreferrer">${escapeHTML(lfT('打开链接','Open link','Mở liên kết'))}</a><button type="button" class="button ghost small" data-cli-login-copy="${idx}">${escapeHTML(lfT('复制','Copy','Sao chép'))}</button></span></div>`).join('');
  };
  const extractUrls=(rawChunk)=>{
    if(rawChunk){
      session.rawBuffer+=rawChunk;
      if(session.rawBuffer.length>120000)session.rawBuffer=session.rawBuffer.slice(-100000);
      const clean=sanitizeRunnerTerminalChunk(rawChunk);
      if(clean){
        session.buffer+=clean;
        if(session.buffer.length>120000)session.buffer=session.buffer.slice(-100000);
      }
    }
    let changed=false;
    for(const oscUrl of extractRunnerTerminalOSC8URLs(session.rawBuffer)){
      if(mergeRunnerLoginURL(session.urls,oscUrl))changed=true;
    }
    const matches=session.buffer.match(/https:\/\/[^\s<>"'`)\]]+/g)||[];
    for(const rawUrl of matches){
      if(mergeRunnerLoginURL(session.urls,rawUrl))changed=true;
    }
    if(changed)renderUrls();
  };
  const writeTerminal=(rawChunk)=>{
    if(!rawChunk)return;
    if(session.term){
      session.term.write(rawChunk);
    }else if(session.fallbackEl){
      session.fallbackEl.textContent+=sanitizeRunnerTerminalChunk(rawChunk);
      session.fallbackEl.scrollTop=session.fallbackEl.scrollHeight;
    }
    extractUrls(rawChunk);
  };
  const clamp=(n,min,max)=>Math.max(min,Math.min(max,n));
  const computeTerminalSize=()=>{
    const rect=outputEl.getBoundingClientRect();
    const cs=getComputedStyle(outputEl);
    const padX=(parseFloat(cs.paddingLeft)||0)+(parseFloat(cs.paddingRight)||0);
    const padY=(parseFloat(cs.paddingTop)||0)+(parseFloat(cs.paddingBottom)||0);
    let cellW=7.8,cellH=17;
    const xtermCell=session.term?._core?._renderService?.dimensions?.css?.cell;
    if(xtermCell?.width>2&&xtermCell?.height>4){
      cellW=xtermCell.width;
      cellH=xtermCell.height;
    }else{
      const probe=document.createElement('span');
      probe.className='runner-cli-term-probe';
      probe.style.position='absolute';
      probe.style.visibility='hidden';
      probe.style.pointerEvents='none';
      probe.style.whiteSpace='pre';
      probe.style.font='13px/1.25 ui-monospace,SFMono-Regular,Menlo,Monaco,Consolas,"Liberation Mono",monospace';
      probe.textContent='MMMMMMMMMM\nMMMMMMMMMM';
      outputEl.appendChild(probe);
      const pr=probe.getBoundingClientRect();
      probe.remove();
      if(pr.width>20)cellW=pr.width/10;
      if(pr.height>10)cellH=pr.height/2;
    }
    const usableW=Math.max(320,(rect.width||760)-padX-14);
    const usableH=Math.max(200,(rect.height||380)-padY);
    return {
      cols:clamp(Math.floor(usableW/cellW),44,180),
      rows:clamp(Math.floor(usableH/cellH),16,46)
    };
  };
  const updateTermMeta=(cols,rows)=>{
    if(termMetaEl)termMetaEl.textContent=`xterm-256color · ${cols}×${rows}`;
  };

  let poll=()=>{};
  const schedulePoll=(delayMs)=>{
    if(session.closed||activeRunnerCliLogin!==session||session.exited||!session.id)return;
    clearTimeout(session.timer);
    session.timer=setTimeout(poll,delayMs);
  };
  const flushInputs=async()=>{
    if(session.flushingInput)return;
    session.flushingInput=true;
    try{
      while(session.inputQueue.length&&!session.closed&&session.id&&activeRunnerCliLogin===session){
        const batch=session.inputQueue.splice(0).join('');
        if(!batch)continue;
        await api(`/api/runners/${encodeURIComponent(session.runnerId)}/cli-login`,{
          method:'POST',silent:true,
          body:JSON.stringify({provider:session.provider,operation:'input',id:session.id,data:batch})
        });
      }
      if(!session.closed&&session.id&&activeRunnerCliLogin===session&&!session.exited){
        schedulePoll(60);
      }
    }catch(err){
      if(!session.closed&&activeRunnerCliLogin===session)toast(err.message,'err',4000);
    }finally{
      session.flushingInput=false;
      if(session.inputQueue.length&&!session.closed&&session.id&&activeRunnerCliLogin===session){
        flushInputs();
      }
    }
  };
  const enqueueInput=(data)=>{
    if(session.closed||!session.id||session.exited||!data)return;
    session.inputQueue.push(data);
    flushInputs();
  };
  poll=async()=>{
    if(session.closed||!session.id||activeRunnerCliLogin!==session)return;
    try{
      const res=await api(`/api/runners/${encodeURIComponent(session.runnerId)}/cli-login`,{
        method:'POST',silent:true,
        body:JSON.stringify({provider:session.provider,operation:'read',id:session.id})
      });
      if(session.closed||activeRunnerCliLogin!==session)return;
      const rawChunk=decodeRunnerTerminalBytes(res.data,session.decoder);
      writeTerminal(rawChunk);
      if(res.exited){
        session.exited=true;
        const tail=session.decoder.decode();
        if(tail)writeTerminal(tail);
        setStatus('exited',lfT('已退出（可执行“检查/刷新”）','Exited (credentials saved if completed)','Đã thoát (nếu hoàn tất OAuth, phiên đã được lưu)'));
        refreshRunners(true);
        return;
      }
      schedulePoll(rawChunk?140:320);
    }catch(err){
      if(session.closed||activeRunnerCliLogin!==session)return;
      setStatus('error',lfT('连接中断','Disconnected','Mất kết nối'));
      writeTerminal(`\r\n[Error: ${err.message}]\r\n`);
    }
  };

  session.rawBuffer='';session.buffer='';session.urls=[];session.exited=false;
  outputEl.innerHTML=`<pre class="runner-cli-login-fallback">${escapeHTML(lfT('正在加载终端引擎并连接执行机器…','Loading terminal and connecting to Runner…','Đang khởi tạo terminal và kết nối tới máy thực thi…'))}</pre>`;
  session.fallbackEl=outputEl.querySelector('.runner-cli-login-fallback');
  renderUrls();
  setStatus('running',lfT('正在启动…','Starting…','Đang khởi động…'));

  const keyDefs=[
    {id:'space',label:'Space',data:' '},
    {id:'tab',label:'Tab',data:'\t'},
    {id:'left',label:'←',data:'\x1b[D'},
    {id:'up',label:'↑',data:'\x1b[A'},
    {id:'down',label:'↓',data:'\x1b[B'},
    {id:'right',label:'→',data:'\x1b[C'},
    {id:'enter',label:'Enter',data:'\r'},
    {id:'esc',label:'Esc',data:'\x1b'},
    {id:'ctrlc',label:'Ctrl+C',data:'\x03'}
  ];
  keysEl.innerHTML=keyDefs.map(k=>`<button type="button" class="runner-cli-keycap" data-cli-key="${k.id}">${escapeHTML(k.label)}</button>`).join('')
    +`<span class="runner-cli-key-hint">${escapeHTML(lfT('点击终端直接输入键盘','Click terminal to type directly','Nhấp terminal để gõ phím trực tiếp'))}</span>`;

  closeBtn.onclick=doneBtn.onclick=()=>closeRunnerCLILogin();
  modal.onclick=e=>{if(e.target===modal)closeRunnerCLILogin()};
  session.onKeyDown=e=>{
    if(e.key==='Escape'&&activeRunnerCliLogin===session&&!outputEl.contains(document.activeElement)){
      e.preventDefault();
      closeRunnerCLILogin();
    }
  };
  document.addEventListener('keydown',session.onKeyDown);
  inputEl.onkeydown=e=>{
    if((e.key==='ArrowUp'||e.key==='ArrowDown')&&!inputEl.value){
      e.preventDefault();
      enqueueInput(e.key==='ArrowUp'?'\x1b[A':'\x1b[B');
    }
  };
  urlsHost.onclick=e=>{
    const copyBtn=e.target.closest('[data-cli-login-copy]');
    if(!copyBtn)return;
    const url=session.urls[Number(copyBtn.dataset.cliLoginCopy)];
    if(url)navigator.clipboard?.writeText(url).then(()=>toast(lfT('已复制链接','Link copied','Đã sao chép liên kết'),'ok'));
  };
  keysEl.onclick=e=>{
    const btn=e.target.closest('[data-cli-key]');
    if(!btn)return;
    const def=keyDefs.find(k=>k.id===btn.dataset.cliKey);
    if(!def)return;
    enqueueInput(def.data);
    session.term?.focus();
  };
  if(pasteBtn){
    pasteBtn.onclick=async()=>{
      try{
        const text=await navigator.clipboard?.readText?.();
        if(text){
          enqueueInput(text);
          toast(lfT('已粘贴到终端','Pasted to terminal','Đã dán vào terminal'),'ok');
        }
        session.term?.focus();
      }catch{
        inputEl.focus({preventScroll:true});
        toast(lfT('浏览器限制自动读取剪贴板，请在下方输入框按 Ctrl+V 发送','Clipboard access blocked; paste below with Ctrl+V','Trình duyệt chặn đọc clipboard trực tiếp; hãy dán vào ô bên dưới'),'info',4000);
      }
    };
  }
  if(restartBtn){
    restartBtn.onclick=()=>openRunnerCLILogin(runner,runtime);
  }
  form.onsubmit=e=>{
    e.preventDefault();
    const val=inputEl.value;
    inputEl.value='';
    enqueueInput(val+'\r');
    session.term?.focus();
  };

  modal.classList.add('open');
  modal.removeAttribute('aria-hidden');

  const XTerm=await ensureRunnerXterm();
  if(session.closed||activeRunnerCliLogin!==session)return;
  if(!outputEl.clientWidth)await new Promise(r=>requestAnimationFrame(()=>r()));
  if(session.closed||activeRunnerCliLogin!==session)return;

  let size=computeTerminalSize();
  session.cols=size.cols;session.rows=size.rows;
  if(XTerm){
    outputEl.innerHTML='';
    session.fallbackEl=null;
    const term=new XTerm({
      cols:size.cols,rows:size.rows,cursorBlink:true,cursorStyle:'block',scrollback:2000,
      fontSize:13,lineHeight:1.25,
      fontFamily:'ui-monospace,SFMono-Regular,Menlo,Monaco,Consolas,"Liberation Mono",monospace',
      linkHandler:{
        activate:(_ev,uri)=>{if(/^https?:\/\//i.test(uri))window.open(uri,'_blank','noopener,noreferrer')}
      },
      theme:{
        background:'#0d1117',foreground:'#e6edf3',cursor:'#58a6ff',cursorAccent:'#0d1117',
        selectionBackground:'rgba(88,166,255,0.32)',
        black:'#484f58',red:'#ff7b72',green:'#3fb950',yellow:'#d29922',
        blue:'#58a6ff',magenta:'#bc8cff',cyan:'#39c5cf',white:'#b1bac4',
        brightBlack:'#6e7681',brightRed:'#ffa198',brightGreen:'#56d364',brightYellow:'#e3b341',
        brightBlue:'#79c0ff',brightMagenta:'#d2a8ff',brightCyan:'#56d4dd',brightWhite:'#f0f6fc'
      }
    });
    session.term=term;
    term.open(outputEl);
    size=computeTerminalSize();
    if(size.cols!==session.cols||size.rows!==session.rows){
      session.cols=size.cols;session.rows=size.rows;
      term.resize(size.cols,size.rows);
    }
    term.attachCustomKeyEventHandler(ev=>{
      if(ev.type!=='keydown')return true;
      if((ev.ctrlKey||ev.metaKey)&&!ev.altKey&&ev.key.toLowerCase()==='c'){
        if(term.hasSelection()){
          navigator.clipboard?.writeText(term.getSelection()).then(()=>toast(lfT('已复制选中文本','Selection copied','Đã sao chép văn bản đã chọn'),'ok')).catch(()=>{});
          ev.preventDefault();
          return false;
        }
      }
      return true;
    });
    term.onData(data=>enqueueInput(data));
    outputEl.onclick=()=>{if(!term.hasSelection())term.focus()};
    if(typeof ResizeObserver==='function'){
      session.resizeObserver=new ResizeObserver(()=>{
        clearTimeout(session.resizeTimer);
        session.resizeTimer=setTimeout(()=>{
          if(session.closed||!session.term||activeRunnerCliLogin!==session)return;
          const next=computeTerminalSize();
          if(next.cols===session.cols&&next.rows===session.rows)return;
          session.cols=next.cols;session.rows=next.rows;
          session.term.resize(next.cols,next.rows);
          updateTermMeta(next.cols,next.rows);
          if(session.id&&!session.exited){
            api(`/api/runners/${encodeURIComponent(session.runnerId)}/cli-login`,{
              method:'POST',silent:true,
              body:JSON.stringify({provider:session.provider,operation:'resize',id:session.id,cols:next.cols,rows:next.rows})
            }).catch(()=>{});
          }
        },160);
      });
      session.resizeObserver.observe(outputEl);
    }
  }else if(session.fallbackEl){
    session.fallbackEl.textContent='';
  }
  updateTermMeta(session.cols,session.rows);

  try{
    const opened=await api(`/api/runners/${encodeURIComponent(session.runnerId)}/cli-login`,{
      method:'POST',silent:true,
      body:JSON.stringify({provider:session.provider,operation:'open',cols:session.cols,rows:session.rows})
    });
    if(session.closed||activeRunnerCliLogin!==session){
      if(opened?.id){
        api(`/api/runners/${encodeURIComponent(session.runnerId)}/cli-login`,{
          method:'POST',silent:true,
          body:JSON.stringify({provider:session.provider,operation:'close',id:opened.id})
        }).catch(()=>{});
      }
      return;
    }
    session.id=opened.id;
    setStatus('running',lfT('会话运行中','Session active','Phiên đang chạy'));
    session.term?.focus();
    schedulePoll(80);
  }catch(err){
    if(session.closed||activeRunnerCliLogin!==session)return;
    setStatus('error',lfT('启动失败','Failed to start','Khởi động thất bại'));
    writeTerminal(`\r\n[Error: ${err.message}]\r\n`);
    toast(err.message,'err',5000);
  }
}
