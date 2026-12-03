// 访问密钥：访问密钥的创建、撤销，以及通用 MCP 接入提示词复制。
function accessMcpAgentPrompt(base,token){
  const endpoint = `${base}/mcp`;
  const rawToken = String(token || '').trim();
  const hasToken = !!rawToken && rawToken !== '<YOUR_PERSONAL_TOKEN>' && rawToken !== '<API_TOKEN>';
  const tokenValue = hasToken ? rawToken : '<API_TOKEN>';
  if(hasToken){
    return window.lfT(
      `请为当前客户端接入 LoopForge 平台 MCP（Streamable HTTP，服务名建议 loopforge），并验证连通性。\n\n连接参数：\n- ENDPOINT: ${endpoint}\n- API_TOKEN: ${tokenValue}\n- 请求头: Authorization: Bearer ${tokenValue}\n\n要求：\n1. 按你当前 CLI / 客户端自身的用户级 MCP 配置方式新增或更新该服务，保留现有其他 MCP 配置，不要写入项目仓库。\n2. 上方参数已包含完整接入地址与访问密钥，直接使用即可，不要遗留占位符。\n3. 配置完成后通过 tools/list 或客户端 MCP 检查确认可正常获取工具列表；回复时请对密钥脱敏。`,
      `Connect your current CLI/client to the LoopForge platform MCP server (Streamable HTTP, suggested server name: loopforge) and verify the connection.\n\nConnection details:\n- ENDPOINT: ${endpoint}\n- API_TOKEN: ${tokenValue}\n- Header: Authorization: Bearer ${tokenValue}\n\nRequirements:\n1. Add or update this server in your user-level MCP configuration using your client's native method, preserving existing MCP servers and never writing credentials into project repositories.\n2. The endpoint and access key above are ready to use; do not ask for them again or leave placeholders.\n3. Verify the connection (for example via tools/list or your client's MCP check) and mask the key in your final reply.`
    );
  }
  return window.lfT(
    `请为当前客户端接入 LoopForge 平台 MCP（Streamable HTTP，服务名建议 loopforge），并验证连通性。\n\n连接参数：\n- ENDPOINT: ${endpoint}\n- API_TOKEN: <API_TOKEN>\n- 请求头: Authorization: Bearer <API_TOKEN>\n\n要求：\n1. 按你当前 CLI / 客户端自身的用户级 MCP 配置方式新增或更新该服务，保留现有其他 MCP 配置，不要写入项目仓库。\n2. 当前 API_TOKEN 为占位符；写入配置前请先向我索取真实的访问密钥（可在 LoopForge「设置 → 访问密钥」获取或新建），切勿将占位符直接写入配置。\n3. 配置完成后通过 tools/list 或客户端 MCP 检查确认可正常获取工具列表；回复时请对密钥脱敏。`,
    `Connect your current CLI/client to the LoopForge platform MCP server (Streamable HTTP, suggested server name: loopforge) and verify the connection.\n\nConnection details:\n- ENDPOINT: ${endpoint}\n- API_TOKEN: <API_TOKEN>\n- Header: Authorization: Bearer <API_TOKEN>\n\nRequirements:\n1. Add or update this server in your user-level MCP configuration using your client's native method, preserving existing MCP servers and never writing credentials into project repositories.\n2. API_TOKEN is currently a placeholder; ask me for a real access key (from LoopForge Settings -> Access keys) before writing the config, and never save the placeholder literally.\n3. Verify the connection (for example via tools/list or your client's MCP check) and mask the key in your final reply.`
  );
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
function gotoCredential(name,sshRemote,target){
  const request=++credentialFocusRequest;
  if(name===REPO_ACCOUNT_FIELD)return gotoRepoAccount(target);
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
// Repository-level GitHub account selection shares the credential jump targets
// but lives on the project page, not in 个人配置. Keep in sync with
// chatbot/src/credentials.js.
const REPO_ACCOUNT_FIELD='githubRepoAccount',REPO_ACCOUNT_LABEL='我的账号';
// gotoRepoAccount opens 我的账号 for one repository. A run issue carries the
// project and repository ids; without a project the personal credentials page
// is still the closest place to fix the account.
function gotoRepoAccount(target={}){
  const projectId=String(target?.projectId||'');
  if(!projectId)return openGitHTTPCredentials();
  const repositoryId=String(target.repositoryId||''),repoPath=String(target.repoPath||'').toLowerCase();
  switchView('projects');
  openProjectAdminDetail(projectId,'repos');
  const repo=(state.data?.repositories||[]).find(item=>item.id===repositoryId)
    ||{id:repositoryId,projectId,provider:'github',gongfengProjectId:repoPath?`github:${repoPath}`:''};
  if(typeof openRepoAccountDialog==='function')openRepoAccountDialog(repo);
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
  // GitHub account problems name the account and the repository instead of a
  // token, so they must be matched before the generic Git token rule.
  ['gitHttpCredentials',/GitHub 账号 .{1,80} 授权已过期|未连接可用的 GitHub 账号/],
  ['gitHttpCredentials',/GitHub 账号 .{1,80} 无权访问 [\w.-]+\/[\w.-]+/],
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
// credentialIssueTarget picks the page that fixes a run's GitHub account
// problem. Only the machine-readable code decides; an unknown code or a run
// recorded before the field existed falls back to the text rules below so the
// button never disappears from a historical run.
function credentialIssueTarget(issue,fallbackText){
  const code=issue&&typeof issue==='object'?String(issue.code||''):'';
  if(code==='no_access'&&issue.repositoryId&&issue.projectId)
    return {field:REPO_ACCOUNT_FIELD,label:REPO_ACCOUNT_LABEL,owner:false,kind:'repoAccount',
      projectId:String(issue.projectId),repositoryId:String(issue.repositoryId),repoPath:String(issue.repoPath||'')};
  // Without the project and repository ids the repository page cannot be
  // opened, so the account list in 个人配置 is the page that can still fix it.
  if(code==='no_access')
    return {field:'gitHttpCredentials',label:CREDENTIAL_FIELDS.gitHttpCredentials,owner:true};
  if(code==='no_account'||code==='expired')
    return {field:'gitHttpCredentials',label:CREDENTIAL_FIELDS.gitHttpCredentials,owner:true};
  return credentialHint(fallbackText);
}
// credentialResponsibleUserId is the person whose GitHub account the run used;
// null when the run does not say (older runs, or a caller without a run).
function credentialResponsibleUserId(run){
  const id=run?.executionContext?.responsibleUserId;
  return id===undefined||id===null||id===''?null:(Number(id)||0);
}
function credentialActionHTML(text,issue,run){
  const hint=credentialIssueTarget(issue,text);
  if(!hint)return '';
  const ownerId=credentialResponsibleUserId(run);
  // Someone else's account cannot be fixed from here.
  if(ownerId&&ownerId!==Number(state.currentUser?.id))return `<div class="credential-action"><small>需由责任人本人在个人配置中配置</small></div>`;
  const attrs=hint.field===REPO_ACCOUNT_FIELD
    ? ` data-goto-credential="${hint.field}" data-goto-project="${escapeHTML(hint.projectId)}" data-goto-repository="${escapeHTML(hint.repositoryId)}" data-goto-repo-path="${escapeHTML(hint.repoPath)}"`
    : ` data-goto-credential="${hint.field}"`;
  const note=hint.owner&&!ownerId?'<small>需由责任人本人在个人配置中配置</small>':'';
  return `<div class="credential-action"><button type="button" class="button ghost small"${attrs}>去配置 ${escapeHTML(hint.label)} →</button>${note}</div>`;
}
document.addEventListener('click',e=>{
  const button=e.target.closest?.('[data-goto-credential]');
  if(!button)return;
  const {gotoProject='',gotoRepository='',gotoRepoPath=''}=button.dataset;
  const target=gotoProject||gotoRepository||gotoRepoPath
    ?{projectId:gotoProject,repositoryId:gotoRepository,repoPath:gotoRepoPath}
    :undefined;
  gotoCredential(button.dataset.gotoCredential,button.dataset.gotoSshRemote||undefined,target);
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
const accessRevealedSecrets=new Map();
function resetAccessViewDraft(){accessRevealedSecrets.clear()}
function isAccessTokenSelectable(t){
  return !!(t && (t.retrievable || (state.revealedToken && t.id === state.revealedTokenId) || accessRevealedSecrets.has(t.id)));
}
async function resolveAccessTokenSecret(id){
  if(!id)return '';
  if(state.revealedToken && id === state.revealedTokenId){
    accessRevealedSecrets.set(id, state.revealedToken);
    return state.revealedToken;
  }
  if(accessRevealedSecrets.has(id))return accessRevealedSecrets.get(id);
  const ownerId = state.currentUser?.id;
  const res = await api(`/api/auth/tokens/${encodeURIComponent(id)}/reveal`, {method:'POST', silent:true});
  const plain = String(res?.token || '').trim();
  if(!plain)throw new Error(window.lfT('未能获取访问密钥明文','Could not retrieve the access key'));
  if(accessViewActive() && state.currentUser?.id === ownerId){
    accessRevealedSecrets.set(id, plain);
  }
  return plain;
}
async function copyMcpPromptForToken(base, tokenId, button){
  const direct = (tokenId && (accessRevealedSecrets.get(tokenId) || (tokenId === state.revealedTokenId ? state.revealedToken : '')))
    || (!tokenId && state.revealedToken) || '';
  const okMsg = window.lfT('已复制，请粘贴到 AI CLI 对话中并发送', 'Prompt copied. Paste it into your AI CLI chat and send it.');
  if(direct){
    return copyText(accessMcpAgentPrompt(base, direct), okMsg);
  }
  if(!tokenId){
    return copyText(
      accessMcpAgentPrompt(base, ''),
      window.lfT('已复制提示词模板，发送前请将 <API_TOKEN> 替换为你的访问密钥', 'Prompt template copied. Replace <API_TOKEN> with your access key before sending.')
    );
  }
  if(button) button.disabled = true;
  try{
    if(typeof ClipboardItem === 'function' && typeof navigator.clipboard?.write === 'function' && window.isSecureContext){
      let revealErr = null;
      const textBlobPromise = resolveAccessTokenSecret(tokenId).then(
        secret => new Blob([accessMcpAgentPrompt(base, secret)], {type:'text/plain'}),
        err => { revealErr = err; throw err; }
      );
      try{
        await navigator.clipboard.write([new ClipboardItem({'text/plain': textBlobPromise})]);
        toast(okMsg);
        return;
      }catch(clipErr){
        if(revealErr) throw revealErr;
        const secret = await resolveAccessTokenSecret(tokenId);
        return copyText(accessMcpAgentPrompt(base, secret), okMsg);
      }
    }
    const secret = await resolveAccessTokenSecret(tokenId);
    return copyText(accessMcpAgentPrompt(base, secret), okMsg);
  }catch(err){
    toast(err.message || window.lfT('读取访问密钥失败','Failed to load access key'), 'err');
  }finally{
    if(button && button.isConnected) button.disabled = false;
  }
}
function accessTokenSetupHTML({base,token,activeTokens,selectableTokens,selectedId}){
  const endpoint = `${base}/mcp`;
  const revealed = !!token;
  const hasSelected = !!(selectedId && selectableTokens.some(t => t.id === selectedId)) || revealed;
  const badge = revealed
    ? `<div class="token-created">${huiIcon('check')}访问密钥已创建</div>`
    : `<div class="token-setup-badge">${huiIcon('connector')}通用 MCP 接入</div>`;
  const note = revealed
    ? ''
    : selectableTokens.length > 0
      ? `<p class="token-setup-note">在右侧直接选择已有访问密钥即可复制完整接入提示词，无需手动填写或修改占位符。</p>`
      : activeTokens.length > 0
        ? `<p class="token-setup-note">当前仅有旧版密钥（创建时未保存可取回密文）。请在下方创建新密钥以支持直接选用，或先复制含 API_TOKEN 占位符的模板。</p>`
        : `<p class="token-setup-note">当前还没有可用密钥。在下方创建访问密钥后即可直接选择并复制完整提示词，也可先复制含 API_TOKEN 占位符的模板。</p>`;
  const keySelector = activeTokens.length > 0
    ? `<label class="token-select-field">
        <span>选择访问密钥</span>
        <select class="select" data-mcp-token-select>
          ${selectableTokens.length === 0 ? `<option value="" selected disabled>${escapeHTML(window.lfT('暂无可直接选用的密钥（请新建）','No selectable keys yet (create one below)'))}</option>` : ''}
          ${activeTokens.map(t => {
            const canPick = isAccessTokenSelectable(t);
            const isSelected = canPick && t.id === selectedId;
            const meta = canPick
              ? `${t.prefix}••••`
              : window.lfT(`${t.prefix}•••• · 旧密钥请新建`, `${t.prefix}•••• · legacy`);
            return `<option value="${escapeHTML(t.id)}" data-i18n-skip data-option-icon="key" data-meta="${escapeHTML(meta)}"${isSelected ? ' selected' : ''}${canPick ? '' : ' disabled'}>${escapeHTML(t.name)} (${escapeHTML(t.prefix)}••••)</option>`;
          }).join('')}
        </select>
      </label>`
    : '';
  const footer = revealed
    ? `<div class="token-reveal-footer">
      <details class="token-key-info">
        <summary>
          ${huiIcon('key')}<span>查看或复制访问密钥</span>${huiIcon('chevron-down','token-key-chevron')}
          <small>仅显示一次</small>
        </summary>
        <div class="token-key-controls">
          <code>${escapeHTML(token)}</code>
          <button type="button" class="button ghost small" data-copy-revealed>仅复制密钥</button>
          <p>手动配置 MCP 或调用 REST API 时可使用此密钥。</p>
        </div>
      </details>
      <button type="button" class="button ghost small" data-close-revealed>隐藏密钥</button>
    </div>`
    : '';
  return `<section class="token-reveal${revealed ? ' is-revealed' : ''}${hasSelected ? ' has-token' : ''}" data-revealed="${revealed ? '1' : '0'}" aria-labelledby="token-setup-title">
    <div class="token-setup-layout">
      <div class="token-setup-intro">
        ${badge}
        <h2 id="token-setup-title" tabindex="-1">连接 LoopForge 平台 MCP</h2>
        <p>接入后，可在任意 AI CLI 或客户端对话中查询项目、需求和运行进度，无需区分客户端类型。</p>
        <div class="token-endpoint-box">
          <div class="token-endpoint-head">
            <span>MCP 接入地址</span>
            <span class="token-endpoint-proto">Streamable HTTP</span>
          </div>
          <div class="token-endpoint-row">
            <code>${escapeHTML(endpoint)}</code>
            <button type="button" class="button ghost small" data-copy-endpoint aria-label="复制接入地址">${huiIcon('copy')}<span>复制地址</span></button>
          </div>
        </div>
        ${note}
      </div>
      <div class="token-setup-action">
        <div class="token-connection" aria-hidden="true">
          <span class="token-connection-mark"><img src="/favicon.svg?v=2" width="28" height="28" alt=""></span>
          <span class="token-connection-link">${huiIcon('connector')}</span>
          <span class="token-connection-mark token-connection-cli">${huiIcon('terminal')}</span>
        </div>
        <div class="token-paste" aria-live="polite">
          <h3 id="token-paste-title">在 AI CLI 中配置</h3>
          <p id="token-paste-hint"></p>
        </div>
        ${keySelector}
        <button type="button" class="button ${revealed ? 'primary' : 'hui-btn-soft'}" data-copy-mcp-prompt>${huiIcon('copy')}复制 MCP 接入提示词</button>
        <p class="token-copy-note" id="token-copy-note"></p>
      </div>
    </div>
    ${footer}
  </section>`;
}
function bindAccessTokenSetup(panel,base,token,selectedId){
  const endpoint = `${base}/mcp`;
  const copyPrompt = panel.querySelector('[data-copy-mcp-prompt]');
  const copyEndpoint = panel.querySelector('[data-copy-endpoint]');
  const tokenSelect = panel.querySelector('[data-mcp-token-select]');
  const hint = panel.querySelector('#token-paste-hint');
  const copyNote = panel.querySelector('#token-copy-note');
  function currentTokenId(){
    if(tokenSelect) return tokenSelect.value || '';
    return selectedId || '';
  }
  function syncPromptState(){
    const activeId = currentTokenId();
    const hasToken = !!activeId || !!token;
    panel.classList.toggle('has-token', hasToken);
    hint.textContent = hasToken
      ? window.lfT(
        '将提示词粘贴到你的 AI CLI 对话中并发送，CLI 会自动按自身方式完成配置并验证连接。',
        'Paste the prompt into your AI CLI chat and send it. The CLI will configure and verify the connection on its own.'
      )
      : window.lfT(
        '在下方创建并选择一个访问密钥后即可直接复制完整提示词；也可先复制含占位符的提示词模板。',
        'Create and select an access key below to copy a ready-to-use prompt, or copy the template with a placeholder first.'
      );
    copyNote.innerHTML = hasToken
      ? `${huiIcon('lock')}${escapeHTML(window.lfT('已包含接入地址和所选访问密钥', 'Includes endpoint and the selected access key'))}`
      : `${huiIcon('key')}${escapeHTML(window.lfT('已包含接入地址，发送前需填入访问密钥', 'Includes endpoint; provide your access key before sending'))}`;
    window.AgentFlowHarnessIcons?.hydrate(copyNote);
    copyPrompt.onclick = () => copyMcpPromptForToken(base, activeId, copyPrompt);
  }
  syncPromptState();
  if(copyEndpoint){
    copyEndpoint.onclick = () => copyText(endpoint, window.lfT('接入地址已复制', 'MCP endpoint copied'));
  }
  if(tokenSelect){
    tokenSelect.addEventListener('change', () => {
      state.selectedMcpTokenId = tokenSelect.value || '';
      syncPromptState();
      if(state.selectedMcpTokenId){
        resolveAccessTokenSecret(state.selectedMcpTokenId).catch(() => {});
      }
    });
  }
  const copyRaw = panel.querySelector('[data-copy-revealed]');
  if(copyRaw) copyRaw.onclick = () => copyText(token,'访问密钥已复制');
  const closeRevealed = panel.querySelector('[data-close-revealed]');
  if(closeRevealed) closeRevealed.onclick = () => {
    state.revealedToken = '';
    state.revealedTokenId = '';
    renderAccessTokens();
    $('#accessTokenForm input')?.focus();
  };
  return { syncPromptState, tokenSelect };
}
function renderAccessTokens(openCreate=false){
  const body=$('#accessBody'),user=state.currentUser,isGuest=!user||user.isGuest,tokens=Array.isArray(state.accessTokens)?state.accessTokens:[];
  if(isGuest){
    state.revealedToken='';state.revealedTokenId='';state.selectedMcpTokenId='';resetAccessViewDraft();
    body.innerHTML=`<div class="access-card access-tokens"><div class="token-empty"><b>请先登录</b><p>访问密钥必须绑定到登录用户。</p><button type="button" class="button primary" data-access-login>登录后申请</button></div></div>`;
    body.querySelector('[data-access-login]').onclick=()=>{if(state.loginUrl)location.href=state.loginUrl};
    return;
  }
  if(state.accessTokensStatus==='idle'){loadAccessTokens()}
  if(state.accessTokensStatus==='loading'){body.innerHTML='<div class="access-card access-tokens"><div class="token-empty">正在加载访问密钥…</div></div>';return}
  if(state.accessTokensStatus==='error'){
    body.innerHTML=`<div class="access-card access-tokens"><div class="token-empty"><b>访问密钥列表加载失败</b><p>${escapeHTML(state.accessTokensError)}</p><div style="display:flex;gap:8px;justify-content:center"><button type="button" class="button primary small" data-retry-tokens>重试</button><button type="button" class="button ghost small" data-access-login>重新登录</button></div></div></div>`;
    body.querySelector('[data-retry-tokens]').onclick=()=>{state.accessTokensStatus='idle';renderAccessTokens()};
    body.querySelector('[data-access-login]').onclick=()=>{if(state.loginUrl)location.href=state.loginUrl};
    return;
  }
  const prevForm = body.querySelector('#accessTokenForm');
  const draftName = prevForm?.elements?.name?.value || '';
  const draftDays = prevForm?.elements?.expiresInDays?.value || '';
  const prevReveal = body.querySelector('.token-reveal');
  const reveal = state.revealedToken || '';
  const sameRevealMode = prevReveal && prevReveal.dataset.revealed === (reveal ? '1' : '0');
  const keyInfoOpen = sameRevealMode && !!prevReveal.querySelector('.token-key-info')?.open;
  const createMoreOpen = !!body.querySelector('.token-create-more')?.open;
  const activeElement = document.activeElement;
  const restoreFocusSelector = activeElement && body.contains(activeElement)
    ? (activeElement.matches('[data-mcp-token-select]') ? '[data-mcp-token-select]' : activeElement.closest('#accessTokenForm') && activeElement.name === 'name' ? '#accessTokenForm [name="name"]' : '')
    : '';
  const base = getPublicBaseURL();
  const now = Date.now();
  const activeTokens = tokens.filter(t => !t.revokedAt && (!t.expiresAt || Date.parse(t.expiresAt) > now));
  const selectableTokens = activeTokens.filter(isAccessTokenSelectable);
  let selectedId = state.selectedMcpTokenId || '';
  if(!selectableTokens.some(t => t.id === selectedId)){
    selectedId = (state.revealedTokenId && selectableTokens.some(t => t.id === state.revealedTokenId))
      ? state.revealedTokenId
      : (selectableTokens[0]?.id || '');
  }
  state.selectedMcpTokenId = selectedId;
  const rows = tokens.map(t => {
    const revoked = !!t.revokedAt;
    const expired = t.expiresAt && Date.parse(t.expiresAt) <= now;
    const expiry = t.expiresAt ? `有效至 ${new Date(t.expiresAt).toLocaleDateString()}` : '长期有效';
    const canCopyRow = !revoked && !expired && isAccessTokenSelectable(t);
    return `<div class="token-row${revoked || expired ? ' revoked' : ''}">
      <span class="token-row-icon">${huiIcon('key')}</span>
      <div class="token-row-main"><b>${escapeHTML(t.name)}</b><code>${escapeHTML(t.prefix)}••••••••</code></div>
      <div class="token-meta">创建 ${relativeTime(t.createdAt)} · ${t.lastUsedAt ? `最近使用 ${relativeTime(t.lastUsedAt)}` : '尚未使用'} · ${revoked ? '已撤销' : expired ? '已过期' : expiry}</div>
      ${revoked || expired ? '' : `<div class="token-row-actions">
        ${canCopyRow ? `<button type="button" class="button ghost small" data-copy-token-prompt="${escapeHTML(t.id)}">${huiIcon('copy')}<span>复制提示词</span></button>` : ''}
        <button type="button" class="button danger-outline small" data-revoke-token="${escapeHTML(t.id)}">撤销</button>
      </div>`}
    </div>`;
  }).join('');
  const activeCount = activeTokens.length;
  const setupCard = accessTokenSetupHTML({base, token: reveal, activeTokens, selectableTokens, selectedId});
  const form = `<form id="accessTokenForm" class="token-create-form">
    <label>密钥名称<input class="input" name="name" required maxlength="128" placeholder="例如：我的 AI CLI"></label>
    <label>有效期<select class="select" name="expiresInDays">
      <option value="30">${lfT('30 天','30 days')}</option><option value="90" selected>${lfT('90 天','90 days')}</option>
      <option value="180">${lfT('180 天','180 days')}</option><option value="365">${lfT('365 天','365 days')}</option>
    </select></label>
    <button type="submit" class="button ${reveal ? 'ghost' : 'primary'}">创建访问密钥</button>
  </form>`;
  body.innerHTML = `${setupCard}
    <section class="token-manager" aria-labelledby="token-list-title">
      ${reveal ? '' : form}
      <div class="token-list-heading">
        <h2 id="token-list-title">我的访问密钥</h2>
        <span>${activeCount} 个可用</span>
      </div>
      <div class="token-list">${rows || '<div class="token-empty">还没有访问密钥，创建后即可接入 REST API 和 MCP。</div>'}</div>
      ${reveal ? `<details class="token-create-more"><summary class="button ghost small">${huiIcon('plus')}创建新密钥</summary>${form}</details>` : ''}
    </section>`;
  const nextForm = body.querySelector('#accessTokenForm');
  if(nextForm){
    if(draftName) nextForm.elements.name.value = draftName;
    if(draftDays && [...nextForm.elements.expiresInDays.options].some(o => o.value === draftDays)) nextForm.elements.expiresInDays.value = draftDays;
  }
  if(keyInfoOpen){
    const info = body.querySelector('.token-key-info');
    if(info) info.open = true;
  }
  if(createMoreOpen){
    const more = body.querySelector('.token-create-more');
    if(more) more.open = true;
  }
  const setupBinding = bindAccessTokenSetup(body.querySelector('.token-reveal'), base, reveal, selectedId);
  body.querySelector('#accessTokenForm')?.addEventListener('submit',createPersonalToken);
  body.querySelectorAll('[data-copy-token-prompt]').forEach(b=>b.onclick=()=>{
    const id=b.dataset.copyTokenPrompt;
    state.selectedMcpTokenId=id;
    if(setupBinding?.tokenSelect && [...setupBinding.tokenSelect.options].some(o=>o.value===id&&!o.disabled)){
      setupBinding.tokenSelect.value=id;
      setupBinding.syncPromptState();
    }
    copyMcpPromptForToken(base,id,b);
  });
  body.querySelectorAll('[data-revoke-token]').forEach(b=>b.onclick=()=>revokePersonalToken(b.dataset.revokeToken));
  window.AgentFlowHarnessIcons?.hydrate(body);
  if(restoreFocusSelector){
    body.querySelector(restoreFocusSelector)?.focus?.({preventScroll:true});
  }
}
async function createPersonalToken(e){
  e.preventDefault();const form=e.currentTarget;
  const submit=form.querySelector('button[type="submit"]');
  if(submit)submit.disabled=true;
  try{
    const result = await api('/api/auth/tokens',{method:'POST',body:JSON.stringify({name:form.elements.name.value.trim(),expiresInDays:Number(form.elements.expiresInDays.value)})});
    form.elements.name.value='';
    const createdId = result.metadata?.id || '';
    if(createdId && result.token){
      accessRevealedSecrets.set(createdId, result.token);
      state.selectedMcpTokenId = createdId;
    }
    state.revealedToken = result.token;
    state.revealedTokenId = createdId;
    await loadAccessTokens();
    if(accessViewActive()) $('#token-setup-title')?.focus();
    toast('访问密钥已创建','ok');
  }catch(err){toast(err.message,'err')}
  finally{if(submit&&submit.isConnected)submit.disabled=false}
}
async function revokePersonalToken(id){
  if(!(await afConfirm({title:'撤销访问密钥',message:'撤销后，正在使用这个访问密钥的 API 和 MCP 客户端会立即失效。确定撤销？',danger:true,confirmText:'确定撤销'})))return;
  try{
    await api(`/api/auth/tokens/${encodeURIComponent(id)}`,{method:'DELETE'});
    accessRevealedSecrets.delete(id);
    if(id && id === state.revealedTokenId){
      state.revealedToken = '';
      state.revealedTokenId = '';
    }
    if(id && id === state.selectedMcpTokenId){
      state.selectedMcpTokenId = '';
    }
    await loadAccessTokens();
    toast('访问密钥已撤销','ok');
  }catch(err){toast(err.message,'err')}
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
      const status=w.status==='archived'?'已归档':w.status==='published'?'已发布':'草稿';
      return {kind:'LOOP',title:w.name,id:w.id,key:w.id,project:source,meta:status,aliases:['sop','sops','loop','loops','流程','流程模板',w.description,...(w.tags||[])],action:()=>{
        if(builtIn)return openGenericTemplateModal(w.id);
        const project=!currentOnly&&!w.shared?w.projectId:'';
        return commandInProject(project,()=>openSOPDesigner(w.id));
      }};
    });
  const agents=(state.data.agents||[]).filter(a=>ownProject(a.projectId)||catalogShared(a.projectId,a.shared)).map(a=>({kind:'Agent',title:a.name,id:a.id,key:a.id,project:projectName(a.projectId),meta:a.description,action:()=>commandInProject(a.shared?'':a.projectId,async()=>{await switchView('agents');if(activeViewName()==='agents')openAgentWizard(a)})}));
  const actions=[
    {kind:'操作',title:'新建 LOOP',meta:'创建流程草稿',workflowShortcut:true,action:openSOPWizard},
    {kind:'操作',title:'搜索会话',meta:'按标题、项目或消息查找有权查看的会话',action:openNativeChatSearch}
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
    return `<button data-command-index="${i}" type="button" class="${i===0?'selected':''}"><span class="command-kind">${escapeHTML(x.kind)}</span><span><b${x.id?' data-i18n-data':''}>${escapeHTML(x.title)}</b><small>${[x.key,x.project,x.meta].filter(Boolean).map((value,at)=>`<span${x.id&&at<2?' data-i18n-skip':''}>${escapeHTML(value)}</span>`).join(' · ')}</small></span><em aria-hidden="true">↵</em></button>`;
  }).join('')).join('');
  const status=commandLoad
    ?`<p class="command-result-status" role="status" data-i18n-skip>${lfT('正在加载当前范围内的需求与运行…','Loading requirements and runs in this scope…')}</p>`
    :state.issueSnapshotError&&!state.issueSnapshotReady
      ?`<div class="command-result-status"><span role="status" data-i18n-skip>${lfT('无法加载需求和运行','Could not load requirements and runs')}</span><button class="button ghost small" type="button" data-command-retry>重试</button></div>`
      :'';
  const noWorkflow=workflowQuery&&!workflows.length?`<p class="command-result-status" data-i18n-skip>${lfT('此范围内没有可查看的流程。','There are no workflows in this scope.')}</p>`:'';
  const empty=buttons||status?'':'<div class="command-empty"><b>没有匹配结果</b><span>换一个标题、编号或页面名称试试</span></div>';
  $('#commandResults').innerHTML=noWorkflow+buttons+status+empty;
  const retry=$('[data-command-retry]');
  if(retry)retry.onclick=()=>{loadCommandScope();renderCommandResults()};
}
function executeCommand(index){const item=commandMatches[index];if(!item)return;closeCommandPalette();item.action()}
