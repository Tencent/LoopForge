// 访问密钥：访问密钥 的创建、撤销，以及创建后复制 MCP 接入提示词。
function accessMcpClientSpec(client,base,token){
  const json=JSON.stringify({mcpServers:{agentflow:{url:`${base}/mcp`,headers:{Authorization:`Bearer ${token}`}}}},null,2);
  const specs={
    cursor:{label:'Cursor',location:'~/.cursor/mcp.json',codeTitle:'mcp.json',code:json,verify:'在 Cursor 设置的 MCP 列表中确认 agentflow 已连接'},
    claude:{label:'Claude Code',location:'Claude CLI（用户级配置写入 ~/.claude.json）',codeTitle:'Shell',code:`claude mcp add --transport http --scope user agentflow ${base}/mcp \\\n  --header "Authorization: Bearer ${token}"`,verify:'claude mcp get agentflow && claude mcp list'},
    codebuddy:{label:'CodeBuddy',location:'CodeBuddy 用户级 MCP 配置',codeTitle:'mcp.json',code:json,verify:'在 CodeBuddy 的 MCP 管理页确认 agentflow 已连接'},
    codex:{label:'Codex',location:'~/.codex/config.toml',codeTitle:'config.toml',code:`[mcp_servers.agentflow]\nurl = "${base}/mcp"\nhttp_headers = { Authorization = "Bearer ${token}" }`,verify:'codex mcp list'}
  };
  return specs[client]||specs.cursor;
}
function accessMcpAgentPrompt(spec,base,token){
  if(!token||token==='<YOUR_PERSONAL_TOKEN>')return '';
  const guide = `${base}/mcp-setup.txt`;
  const instructions = window.lfT(
    `请为 ${spec.label} 接入 LoopForge 平台 MCP。使用 curl 下载 ${guide}（禁止使用 fetch），按指南中 ${spec.label} 的步骤配置，最后用 tools/list 验证连接。`,
    `Connect ${spec.label} to the LoopForge platform MCP server. Download ${guide} with curl, follow the steps for ${spec.label}, then verify the connection with tools/list.`
  );
  return `${instructions}\n\nAPI_TOKEN = ${token}\nENDPOINT = ${base}/mcp`;
}
// 对外展示的固定接入地址：优先使用部署下发的 APP_DOMAIN，避免硬编码固定域名。
function getPublicBaseURL(){
  const configured = (typeof window !== 'undefined' && (window.__AGENTFLOW_APP_DOMAIN__ || window.__AGENTFLOW_PUBLIC_BASE_URL__))
    || (typeof state !== 'undefined' && state?.appDomain ? state.appDomain : '');
  return accessPublicBaseURL(configured, typeof window !== 'undefined' ? window.location : null);
}
// 接入片段会携带 Bearer Token：配置里显式的协议优先，否则跟随当前页面；
// HTTPS 页面生成的地址不降级为 http://。只有配置显式写了 http:// 和非 443 端口时
// 保留 http，因为把只提供 HTTP 的端口改成 https:// 会指向一个没有 TLS 的端口。
function accessPublicBaseURL(configured, page){
  const secure = page?.protocol === 'https:';
  const fallback = (secure ? 'https:' : 'http:') + '//' + (page?.host || 'loopforge.example.com');
  const raw = String(configured || '').trim();
  if(!raw) return fallback;
  const explicitScheme = /^[a-z][a-z0-9+.-]*:\/\//i.test(raw);
  let url;
  try{ url = new URL(explicitScheme ? raw : (secure ? 'https://' : 'http://') + raw) }catch(_){ return fallback }
  if(!['http:','https:'].includes(url.protocol) || !url.host) return fallback;
  const explicitHTTPPort = explicitScheme && url.protocol === 'http:' && url.port && url.port !== '443';
  if(secure && !explicitHTTPPort) url.protocol = 'https:';
  return url.protocol + '//' + url.host + url.pathname.replace(/\/+$/, '');
}
function accessViewActive(){return !!$('#guideView')?.classList.contains('active')}
let credentialFocusRequest=0;
function cancelCredentialFocus(){credentialFocusRequest++}
function gotoCredential(name,sshRemote){
  const request=++credentialFocusRequest;
  if(!Object.hasOwn(CREDENTIAL_FIELDS,name)&&!credentialKind(name)?.agentCli){switchView('settings');return}
  if(name==='gitSshKey')return openGitSSHKeys(sshRemote);
  if(name==='gitHttpCredentials')return openGitHTTPCredentials();
  switchView('settings');
  const requestedRoute=settingsRouteTransition;
  const focusAfter=performance.now()+150;
  const focusCredential=()=>{
    const transition=settingsRouteTransition;
    if(request!==credentialFocusRequest||(transition&&transition!==requestedRoute))return;
    if(transition&&transition.target!=='settings')return;
    if(activeViewName()!=='settings'){
      // The outgoing workspace drawer closes before settings is mounted.
      // A different route cancels this request instead of stealing focus later.
      if(transition===requestedRoute&&transition?.phase==='closing')requestAnimationFrame(focusCredential);
      return;
    }
    if(performance.now()<focusAfter){requestAnimationFrame(focusCredential);return}
    const panel=document.querySelector('#personalSettingsContent #credentialPanel'),row=panel?.querySelector(`[data-credential-row="${name}"]`);
    if(!panel?.getClientRects().length)return;
    if(name==='executors'){
      const group=panel.querySelector('[data-credential-group="model"]');
      if(matchMedia('(max-width:1000px)').matches)setSettingsSidebarExpanded(false);
      group?.scrollIntoView({block:'nearest',behavior:'instant'});
      const select=group?.querySelector('[data-credential-add-menu]');
      if(select)window.HuiSelect?.enhance(select)?.open();
      return;
    }
    // Missing credentials open the wizard on its fill-in step; configured ones expand in place.
    if(row?.classList.contains('is-configured'))revealCredentialRow(name);
    else openCredentialWizard(name);
  };
  requestAnimationFrame(focusCredential);
}
// Personal credential fields and the errors they cause. Keep the rules in
// sync with chatbot/src/credentials.js.
const CREDENTIAL_FIELDS={executors:'执行器',codeBuddyApiKey:'CodeBuddy API Key',codexApiKey:'Codex API Key',claudeCodeApiKey:'Claude Code API Key',gitToken:'GitHub Git Token',gitSshKey:'Git SSH 密钥',gitHttpCredentials:'Git 访问令牌'};
const CREDENTIAL_RULES=[
  ['executors',/配置至少一个 CLI 的凭据|选择已配置个人凭据的执行器/],
  ['codexApiKey',/Codex[^。\n]{0,64}(?:API Key|\b40[13]\b)|\b40[13]\b[^。\n]{0,64}Codex/i],
  ['claudeCodeApiKey',/Claude Code[^。\n]{0,16}API Key/i],
  ['codeBuddyApiKey',/CodeBuddy[^。\n]{0,20}(API Key|Key|凭据)/i],
  ['gitSshKey',/Git SSH (?:密钥|私钥)/i],
  ['gitToken',/Git Token|工蜂[^。\n]{0,12}令牌|could not read Username|Authentication failed|HTTP Basic: Access denied|terminal prompts disabled|requested URL returned error: 40[13]/i],
];
function credentialHint(text){
  const message=String(text||'');
  if(!message)return null;
  const rule=CREDENTIAL_RULES.find(([,re])=>re.test(message));
  const owner=/责任人|Owner|该账号/i.test(message);
  if(rule)return {field:rule[0],label:CREDENTIAL_FIELDS[rule[0]],owner};
  const cli=CREDENTIAL_KINDS.find(kind=>kind.agentCli&&new RegExp(`\\b${kind.name}[^。\\n]{0,20}API Key`,'i').test(message));
  return cli?{field:cli.key,label:cli.short,owner}:null;
}
function credentialActionHTML(text){
  const hint=credentialHint(text);
  if(!hint)return '';
  return `<div class="credential-action"><button type="button" class="button ghost small" data-goto-credential="${hint.field}">去配置 ${escapeHTML(hint.label)} →</button>${hint.owner?'<small>需由责任人本人在个人配置中配置</small>':''}</div>`;
}
document.addEventListener('click',e=>{
  const button=e.target.closest?.('[data-goto-credential]');
  if(button)gotoCredential(button.dataset.gotoCredential);
});
// renderAll() repaints every page, so only the active 访问密钥 page may fetch
// the token list; Bearer sessions get 401 there and would poison the state.
function renderGuide(openCreate=false){if($('#accessBody')&&accessViewActive())renderAccessTokens(openCreate)}
// loadAccessTokens always settles accessTokensStatus, and only repaints when the
// user is still on 访问密钥, so a slow or failing request can never leave the
// loading placeholder on top of another page.
async function loadAccessTokens(){
  state.accessTokensStatus='loading';state.accessTokensError='';
  try{
    const list=await api('/api/auth/tokens',{silent:true});
    state.accessTokens=Array.isArray(list)?list:[];
    state.accessTokensStatus='ready';
  }catch(e){
    state.accessTokens=[];state.accessTokensStatus='error';state.accessTokensError=e.message||'加载失败';
  }
  if(accessViewActive())renderAccessTokens();
}
function accessTokenSetupHTML(token){
  const clients = [['cursor','Cursor'], ['claude','Claude Code'], ['codebuddy','CodeBuddy'], ['codex','Codex']];
  return `<section class="token-reveal" aria-labelledby="token-setup-title">
    <div class="token-setup-layout">
      <div class="token-setup-intro">
        <div class="token-created">${huiIcon('check')}${lfT('访问密钥已创建','Access key created')}</div>
        <h2 id="token-setup-title" tabindex="-1">${lfT('连接 LoopForge 平台 MCP','Connect to LoopForge MCP')}</h2>
        <p>${lfT('接入后，可以在 AI 对话里查询项目、需求和运行进度。','Once connected, you can query projects, requirements, and run progress in an AI conversation.')}</p>
        <fieldset class="token-client-picker">
          <legend>${lfT('选择 AI 客户端','Choose an AI client')}</legend>
          <div class="token-client-options">
            ${clients.map(([id,label]) => `<label class="token-client-choice">
              <input type="radio" name="token-client" data-native data-revealed-client="${id}" value="${id}">
              <span class="token-client-tile">
                <img class="token-client-icon" data-client="${id}" src="/images/credentials/${id}.svg" width="20" height="20" alt="">
                <span>${label}</span>
                <span class="token-client-indicator" aria-hidden="true"></span>
              </span>
            </label>`).join('')}
          </div>
        </fieldset>
      </div>
      <div class="token-setup-action">
        <div class="token-connection" aria-hidden="true">
          <span class="token-connection-mark"><img src="/images/loopforge-logo.png" width="28" height="28" alt=""></span>
          <span class="token-connection-link">${huiIcon('connector')}</span>
          <span class="token-connection-mark"><img id="token-connection-client" class="token-client-icon" width="23" height="23" alt=""></span>
        </div>
        <div class="token-paste" aria-live="polite">
          <h3 id="token-paste-title"></h3>
          <p id="token-paste-hint"></p>
        </div>
        <button type="button" class="button primary" data-copy-revealed-prompt>${huiIcon('copy')}${lfT('复制 MCP 接入提示词','Copy MCP setup prompt')}</button>
        <p class="token-copy-note">${huiIcon('lock')}${lfT('已包含接入地址和访问密钥','Includes the endpoint and access key')}</p>
      </div>
    </div>
    <div class="token-reveal-footer">
      <details class="token-key-info">
        <summary>
          ${huiIcon('key')}<span>${lfT('查看或复制访问密钥','View or copy the access key')}</span>${huiIcon('chevron-down','token-key-chevron')}
          <small>${lfT('仅显示一次','Shown only once')}</small>
        </summary>
        <div class="token-key-controls">
          <code data-i18n-skip>${escapeHTML(token)}</code>
          <button type="button" class="button ghost small" data-copy-revealed>${lfT('仅复制密钥','Copy key only')}</button>
          <p>${lfT('手动配置 MCP 或调用 REST API 时可使用此密钥。','Use this key to configure MCP manually or call the REST API.')}</p>
        </div>
      </details>
      <button type="button" class="button ghost small" data-close-revealed>${lfT('完成','Done')}</button>
    </div>
  </section>`;
}
function bindAccessTokenSetup(panel,token){
  const base = getPublicBaseURL();
  const clients = [...panel.querySelectorAll('[data-revealed-client]')];
  const copyPrompt = panel.querySelector('[data-copy-revealed-prompt]');
  const clientIcon = panel.querySelector('#token-connection-client');
  const title = panel.querySelector('#token-paste-title');
  const hint = panel.querySelector('#token-paste-hint');
  function selectClient(choice){
    const id = choice.value;
    choice.checked = true;
    state.accessClient = id;
    const spec = accessMcpClientSpec(id,base,token);
    clientIcon.src = choice.closest('label').querySelector('img').src;
    clientIcon.dataset.client = id;
    title.textContent = window.lfT(`在 ${spec.label} 中配置`, `Set up in ${spec.label}`);
    hint.textContent = window.lfT(
      `将提示词粘贴到你自己的 ${spec.label} 对话中并发送，助手会配置并验证连接。`,
      `Paste the prompt into your own ${spec.label} chat and send it. Your assistant will set up and verify the connection.`
    );
    copyPrompt.onclick = () => copyText(accessMcpAgentPrompt(spec,base,token),window.lfT(
      `已复制，请粘贴到 ${spec.label} 对话中并发送`,
      `Prompt copied. Paste it into your ${spec.label} chat and send it.`
    ));
  }
  clients.forEach(choice => choice.onchange = () => selectClient(choice));
  selectClient(clients.find(choice => choice.value === state.accessClient) || clients[0]);
  panel.querySelector('[data-copy-revealed]').onclick = () => copyText(token,lfT('访问密钥已复制','Access key copied'));
  panel.querySelector('[data-close-revealed]').onclick = () => {
    state.revealedToken = '';
    renderAccessTokens();
    $('#accessTokenForm input')?.focus();
  };
}
function renderAccessTokens(openCreate=false){
  const body=$('#accessBody'),user=state.currentUser,isGuest=!user||user.isGuest,tokens=Array.isArray(state.accessTokens)?state.accessTokens:[];
  if(isGuest){
    body.innerHTML=`<div class="access-card access-tokens"><div class="token-empty"><b>${lfT('请先登录','Please sign in')}</b><p>${lfT('访问密钥必须绑定到登录用户。','Access keys must be associated with a signed-in user.')}</p><button type="button" class="button primary" data-access-login>${lfT('登录后申请','Sign in to request a key')}</button></div></div>`;
    body.querySelector('[data-access-login]').onclick=()=>{if(state.loginUrl)location.href=state.loginUrl};
    return;
  }
  if(state.accessTokensStatus==='idle'){loadAccessTokens()}
  if(state.accessTokensStatus==='loading'){body.innerHTML=`<div class="access-card access-tokens"><div class="token-empty">${lfT('正在加载访问密钥…','Loading access keys…')}</div></div>`;return}
  if(state.accessTokensStatus==='error'){
    body.innerHTML=`<div class="access-card access-tokens"><div class="token-empty"><b>${lfT('访问密钥列表加载失败','Failed to load access keys')}</b><p data-i18n-skip>${escapeHTML(state.accessTokensError)}</p><div style="display:flex;gap:8px;justify-content:center"><button type="button" class="button primary small" data-retry-tokens>${lfT('重试','Retry')}</button><button type="button" class="button ghost small" data-access-login>${lfT('重新登录','Sign in again')}</button></div></div></div>`;
    body.querySelector('[data-retry-tokens]').onclick=()=>{state.accessTokensStatus='idle';renderAccessTokens()};
    body.querySelector('[data-access-login]').onclick=()=>{if(state.loginUrl)location.href=state.loginUrl};
    return;
  }
  const reveal = state.revealedToken ? accessTokenSetupHTML(state.revealedToken) : '';
  const now = Date.now();
  const rows = tokens.map(t => {
    const revoked = !!t.revokedAt;
    const expired = t.expiresAt && Date.parse(t.expiresAt) <= now;
    const expiryDate = t.expiresAt ? new Date(t.expiresAt).toLocaleDateString() : '';
    const expiry = expiryDate ? lfT(`有效至 ${expiryDate}`,`Expires ${expiryDate}`) : lfT('长期有效','No expiration');
    return `<div class="token-row${revoked || expired ? ' revoked' : ''}">
      <span class="token-row-icon">${huiIcon('key')}</span>
      <div class="token-row-main"><b data-i18n-skip>${escapeHTML(t.name)}</b><code data-i18n-skip>${escapeHTML(t.prefix)}••••••••</code></div>
      <div class="token-meta">${lfT(`创建 ${relativeTime(t.createdAt)}`,`Created ${relativeTime(t.createdAt)}`)} · ${t.lastUsedAt ? lfT(`最近使用 ${relativeTime(t.lastUsedAt)}`,`Last used ${relativeTime(t.lastUsedAt)}`) : lfT('尚未使用','Never used')} · ${revoked ? lfT('已撤销','Revoked') : expired ? lfT('已过期','Expired') : expiry}</div>
      ${revoked || expired ? '' : `<button type="button" class="button danger-outline small" data-revoke-token="${escapeHTML(t.id)}">${lfT('撤销','Revoke')}</button>`}
    </div>`;
  }).join('');
  const activeCount = tokens.filter(t => !t.revokedAt && (!t.expiresAt || Date.parse(t.expiresAt) > now)).length;
  const form = `<form id="accessTokenForm" class="token-create-form">
    <label>${lfT('密钥名称','Key name')}<input class="input" name="name" required maxlength="128" placeholder="${lfT('例如：我的 Cursor','e.g. My Cursor')}"></label>
    <label>${lfT('有效期','Validity')}<select class="select" name="expiresInDays">
      <option value="30">${lfT('30 天','30 days')}</option><option value="90" selected>${lfT('90 天','90 days')}</option>
      <option value="180">${lfT('180 天','180 days')}</option><option value="365">${lfT('365 天','365 days')}</option>
    </select></label>
    <button type="submit" class="button ${reveal ? 'ghost' : 'primary'}">${lfT('创建访问密钥','Create access key')}</button>
  </form>`;
  body.innerHTML = `${reveal}
    <section class="token-manager" aria-labelledby="token-list-title">
      ${reveal ? '' : form}
      <div class="token-list-heading">
        <h2 id="token-list-title">${lfT('我的访问密钥','My access keys')}</h2>
        <span>${lfT(`${activeCount} 个可用`,`${activeCount} available`)}</span>
      </div>
      <div class="token-list">${rows || `<div class="token-empty">${lfT('还没有访问密钥，创建后即可接入 REST API 和 MCP。','No access keys yet. Create one to connect to the REST API and MCP.')}</div>`}</div>
      ${reveal ? `<details class="token-create-more"><summary class="button ghost small">${huiIcon('plus')}${lfT('创建新密钥','Create new key')}</summary>${form}</details>` : ''}
    </section>`;
  if(reveal) bindAccessTokenSetup(body.querySelector('.token-reveal'),state.revealedToken);
  body.querySelector('#accessTokenForm')?.addEventListener('submit',createPersonalToken);
  body.querySelectorAll('[data-revoke-token]').forEach(b=>b.onclick=()=>revokePersonalToken(b.dataset.revokeToken));
  window.AgentFlowHarnessIcons?.hydrate(body);
}
async function createPersonalToken(e){
  e.preventDefault();const form=e.currentTarget;
  try{
    const result = await api('/api/auth/tokens',{method:'POST',body:JSON.stringify({name:form.elements.name.value.trim(),expiresInDays:Number(form.elements.expiresInDays.value)})});
    state.revealedToken = result.token;
    await loadAccessTokens();
    if(accessViewActive()) $('#token-setup-title')?.focus();
    toast(lfT('访问密钥已创建','Access key created'),'ok');
  }catch(err){toast(err.message,'err')}
}
async function revokePersonalToken(id){
  if(!(await afConfirm({title:lfT('撤销访问密钥','Revoke access key'),message:lfT('撤销后，正在使用这个访问密钥的 API 和 MCP 客户端会立即失效。确定撤销？','API and MCP clients using this key will immediately lose access. Revoke it?'),danger:true,confirmText:lfT('确定撤销','Revoke key')})))return;
  try{await api(`/api/auth/tokens/${encodeURIComponent(id)}`,{method:'DELETE'});await loadAccessTokens();toast(lfT('访问密钥已撤销','Access key revoked'),'ok')}catch(err){toast(err.message,'err')}
}


let commandMatches=[],commandSelectedIndex=0;
async function commandInProject(projectId,action){
  if(projectId){
    const project=(state.data.projects||[]).find(p=>p.id===projectId);
    if(!project||project.restricted)return toast(lfT('无法查看此项目','This project is unavailable'),'warn');
    if(projectId!==state.projectFilter&&!await selectProject(projectId))return;
  }
  return action();
}
function commandCatalog(){
  const pages=[['collaboration','AI 工作台','和 AI 对话，派发与跟进任务'],['issues','需求列表','查看进度，触发或重试'],['approvals','待我确认','批准或退回卡住的需求'],['observability','统计','用量分析 · Token 与质量'],['settings','个人配置','账号、模型与执行凭据'],['projects','项目配置','项目、成员和仓库'],['bots','通道管理','企业微信、飞书、钉钉机器人通道'],['sops','流程模板','Issue 修复与需求开发'],['runs','运行记录','查看节点日志和产物'],['aiSchedules','定时任务','提示词任务、LOOP 触发与共享任务'],['agents','角色定义','管理角色和能力资产'],['evolution','RSI工作台','诊断问题、运行记录与修复提案'],['mcp','能力资产 · MCP','添加项目级或个人 MCP'],['rules','能力资产 · 规则','当前项目的行为与执行约束'],['skills','能力资产 · 技能','当前项目的技能和附加文件'],['runners','执行机器','用自己的电脑或 CVM 跑任务'],['sandboxes','沙箱管理','隔离方式、Dockerfile 与环境变量'],['guide','访问密钥','创建和撤销访问密钥']].map(([view,title,meta])=>({kind:'页面',title,meta,workflowShortcut:view==='sops',action:()=>switchView(view)}));
  const pageCopy={
    'AI 工作台':['AI workbench','Chat with AI, dispatch and track tasks'], '需求列表':['Requirements','View progress, trigger or retry'],
    '待我确认':['My approvals','Approve or return blocked requirements'], '统计':['Analytics','Usage, tokens and quality'],
    '个人配置':['Personal settings','Account, models and execution credentials'], '项目配置':['Project settings','Projects, members and repositories'],
    '通道管理':['Channels','WeCom, Feishu and DingTalk bot channels'], '流程模板':['Workflow templates','Issue fixes and feature development'],
    '运行记录':['Run history','View step logs and artifacts'], '定时任务':['Scheduled tasks','Prompt tasks, LOOP triggers and shared tasks'],
    '角色定义':['Roles','Manage roles and capability assets'], 'RSI工作台':['RSI workbench','Diagnostics, runs and repair proposals'],
    '能力资产 · MCP':['Capabilities · MCP','Add project or personal MCP'], '能力资产 · 规则':['Capabilities · Rules','Behavior and execution constraints for this project'],
    '能力资产 · 技能':['Capabilities · Skills','Skills and additional files for this project'], '执行机器':['Execution machines','Run tasks on your computer or CVM'],
    '沙箱管理':['Sandboxes','Isolation, Dockerfiles and environment variables'], '访问密钥':['Access keys','Create and revoke access keys']
  };
  for(const page of pages){const chinese=page.title,copy=pageCopy[chinese];if(copy){page.aliases=[chinese,page.meta];page.title=lfT(chinese,copy[0]);page.meta=lfT(page.meta,copy[1])}}
  const projects=new Map((state.data.projects||[]).map(project=>[project.id,project]));
  const projectName=id=>projects.get(id)?.name||(id?lfT('共享来源项目','Shared source project'):lfT('平台','Platform'));
  const currentOnly=$('#commandScopeFilter')?.value==='project'&&!!state.projectFilter;
  const ownProject=id=>currentOnly?id===state.projectFilter:!id||Boolean(projects.has(id)&&!projects.get(id).restricted);
  const issues=(state.data.issues||[]).filter(i=>ownProject(i.projectId)).map(i=>({kind:'需求',title:i.title,id:i.id,key:issueKeyFor(i,projects.get(i.projectId)),project:projectName(i.projectId),meta:issueStatusText(i),match:q=>issueMatchesQuery(i,projects.get(i.projectId),q),action:()=>commandInProject(i.projectId,()=>openIssueDetail(i.id))}));
  const runs=sopRuns(state.data.runs).filter(r=>ownProject(runProjectId(r))).map(r=>({kind:'运行',title:runIssueTitle(r),id:r.id,key:r.id,project:projectName(runProjectId(r)),meta:`${runDisplayStatus(r)} · ${r.workflowSnapshot?.name||r.workflowId}`,action:()=>commandInProject(runProjectId(r),()=>openRunFromId(r.id,{forceRuns:true}))}));
  const sops=(state.data.workflows||[])
    .filter(w=>catalogGeneric(w)||ownProject(w.projectId)||w.status!=='archived'&&catalogShared(w.projectId,w.shared))
    .map(w=>{
      const builtIn=catalogGeneric(w);
      const source=builtIn?lfT('内置模板','Built-in template'):w.sourceProjectName||projectName(w.projectId);
      const status=w.status==='archived'?lfT('已归档','Archived'):w.status==='published'?lfT('已发布','Published'):lfT('草稿','Draft');
      return {kind:'LOOP',title:w.name,id:w.id,key:w.id,project:source,meta:status,aliases:['sop','sops','loop','loops','流程','流程模板',w.description,...(w.tags||[])],action:()=>{
        if(builtIn)return openGenericTemplateModal(w.id);
        const project=!currentOnly&&!w.shared?w.projectId:'';
        return commandInProject(project,()=>openSOPDesigner(w.id));
      }};
    });
  const agents=(state.data.agents||[]).filter(a=>ownProject(a.projectId)||catalogShared(a.projectId,a.shared)).map(a=>({kind:'Agent',title:a.name,id:a.id,key:a.id,project:projectName(a.projectId),meta:a.description,action:()=>commandInProject(a.shared?'':a.projectId,async()=>{await switchView('agents');if(activeViewName()==='agents')openAgentWizard(a)})}));
  const actions=[
    {kind:'操作',title:lfT('新建 LOOP','New LOOP'),meta:lfT('创建流程草稿','Create a workflow draft'),aliases:['新建 LOOP','创建流程草稿'],workflowShortcut:true,action:openSOPWizard},
    {kind:'操作',title:lfT('搜索会话','Search conversations'),meta:lfT('按标题、项目或消息查找有权查看的会话','Find accessible conversations by title, project or message'),aliases:['搜索会话'],action:openNativeChatSearch}
  ];
  return [...actions,...pages,...issues,...runs,...sops,...agents];
}
let commandOpener,commandLoad;
function loadCommandScope(){
  if(commandLoad)return;
  commandLoad=refreshIssues().finally(()=>{commandLoad=null;if(!$('#commandPalette').hidden)renderCommandResults()});
}
function openCommandPalette(){
  if(!state.data)return;
  const host=$('#commandPalette');
  if(host.hidden)commandOpener=document.activeElement;
  host.hidden=false;
  $('#commandSearch').value='';
  if(!state.issueSnapshotReady)loadCommandScope();
  renderCommandResults();
  requestAnimationFrame(()=>{if(!host.hidden)$('#commandSearch').focus()});
}
function closeCommandPalette(){$('#commandPalette').hidden=true;commandOpener?.focus?.({preventScroll:true})}
function moveCommandSelection(delta){
  if(!commandMatches.length)return;
  commandSelectedIndex=(commandSelectedIndex+delta+commandMatches.length)%commandMatches.length;
  highlightCommandSelection();
}
function highlightCommandSelection(){
  $$('#commandResults [data-command-index]').forEach((el,i)=>{
    el.classList.toggle('selected',i===commandSelectedIndex);
    if(i===commandSelectedIndex)el.scrollIntoView({block:'nearest'});
  });
}
function renderCommandResults(){
  const q=$('#commandSearch').value.normalize('NFKC').trim().toLocaleLowerCase();
  const project=(state.data.projects||[]).find(p=>p.id===state.projectFilter);
  const scope=$('#commandScope');
  const scopeFilter=$('#commandScopeFilter');
  if(scopeFilter){scopeFilter.querySelector('[value="project"]').disabled=!project;if(!project)scopeFilter.value='all'}
  if(scope)scope.textContent=scopeFilter?.value==='project'&&project
    ? lfT(`${project.name||project.id} · 含共享流程和内置模板`,`${project.name||project.id} · Includes shared workflows and built-in templates`)
    : lfT('所有可访问项目 · 含共享流程和内置模板','All accessible projects · Includes shared workflows and built-in templates');
  const catalog=commandCatalog();
  const workflowQuery=/^(?:sops?|loops?|流程)$/.test(q);
  const matched=catalog.filter(x=>{
    if(workflowQuery&&(x.kind==='LOOP'||x.workflowShortcut))return true;
    if(!q||x.match?.(q))return true;
    const searchable=[x.kind,x.title,x.key,x.id,x.project,x.meta,window.lfTranslate?.(x.title),...(x.aliases||[])].filter(Boolean).join(' ').normalize('NFKC').toLocaleLowerCase();
    return searchable.includes(q)||Boolean(x.aliases&&q.split(/\s+/).every(term=>searchable.includes(term)));
  });
  const workflows=workflowQuery?matched.filter(x=>x.kind==='LOOP'):[];
  const results=workflowQuery?[...workflows,...matched.filter(x=>x.kind!=='LOOP').slice(0,12)]:matched.slice(0,12);
  const labels={操作:lfT('操作','Actions'),页面:lfT('页面','Pages'),需求:lfT('需求','Requirements'),运行:lfT('运行','Runs'),LOOP:lfT('LOOP 流程','LOOP workflows'),Agent:lfT('角色','Roles')};
  const groups=new Map();
  for(const item of results){
    if(!groups.has(item.kind))groups.set(item.kind,[]);
    groups.get(item.kind).push(item);
  }
  commandMatches=[...groups.values()].flat();
  commandSelectedIndex=0;
  let index=0;
  const buttons=[...groups.entries()].map(([kind,items])=>`<h3 class="command-group" data-i18n-skip>${labels[kind]}</h3>`+items.map(x=>{
    const i=index++;
    return `<button data-command-index="${i}" type="button" class="${i===0?'selected':''}"><span class="command-kind">${escapeHTML(({操作:lfT('操作','Action'),页面:lfT('页面','Page'),需求:lfT('需求','Requirement'),运行:lfT('运行','Run'),LOOP:'LOOP',Agent:lfT('角色','Role')})[x.kind]||x.kind)}</span><span><b${x.id?' data-i18n-data':''}>${escapeHTML(x.title)}</b><small>${[x.key,x.project,x.meta].filter(Boolean).map(value=>`<span${x.id?' data-i18n-skip':''}>${escapeHTML(value)}</span>`).join(' · ')}</small></span><em aria-hidden="true">↵</em></button>`;
  }).join('')).join('');
  const status=commandLoad
    ?`<p class="command-result-status" role="status" data-i18n-skip>${lfT('正在加载当前范围内的需求与运行…','Loading requirements and runs in this scope…')}</p>`
    :state.issueSnapshotError&&!state.issueSnapshotReady
      ?`<div class="command-result-status"><span role="status" data-i18n-skip>${lfT('无法加载需求和运行','Could not load requirements and runs')}</span><button class="button ghost small" type="button" data-command-retry>${lfT('重试','Retry')}</button></div>`
      :'';
  const noWorkflow=workflowQuery&&!workflows.length?`<p class="command-result-status" data-i18n-skip>${lfT('此范围内没有可查看的流程。','There are no workflows in this scope.')}</p>`:'';
  const empty=buttons||status?'':`<div class="command-empty"><b>${lfT('没有匹配结果','No matching results')}</b><span>${lfT('换一个标题、编号或页面名称试试','Try another title, ID or page name')}</span></div>`;
  $('#commandResults').innerHTML=noWorkflow+buttons+status+empty;
  const retry=$('[data-command-retry]');
  if(retry)retry.onclick=()=>{loadCommandScope();renderCommandResults()};
}
function executeCommand(index){const item=commandMatches[index];if(!item)return;closeCommandPalette();item.action()}
