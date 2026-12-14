// Bind once during browser initialization; source-only tests can load these helpers.
function bindAvatarFallbacks(){document.addEventListener('error',event=>{
  const image=event.target;
  if(!(image instanceof HTMLImageElement)||!image.hasAttribute('data-avatar-fallback'))return;
  image.style.display='none';
  const fallback=image.nextElementSibling;
  if(fallback?.classList.contains('user-avatar-text'))fallback.style.display='';
},true)}

// ================= 工作台 =================
function jumpBind(host){if(!host)return;host.querySelectorAll('[data-jump],[data-issue-filter]').forEach(el=>el.onclick=()=>{
  if(el.dataset.issueFilter!=null){setIssueRunFilter(el.dataset.issueFilter,false);return}
  switchView(el.dataset.jump);
})}
function openRunFromId(id,opts={}){
  const issueId=issueIdForRun(id);
  if(!opts.forceRuns&&issueId){openIssueDetail(issueId,opts.tab||'sop');return}
  const navigation=switchView('runs');
  if(navigation?.then)return navigation.then(()=>{if(activeViewName()==='runs')showRunDetail(id)});
  showRunDetail(id);
}
function updateApprovalBadge(){
  const n=approvalItems().length;
  const badge=$('#approvalNavBadge');
  if(!badge)return;
  badge.hidden=!n;
  badge.textContent=n||'';
}

// ================= 个人凭证 =================
// One table drives the list rows, the inline editors and the add wizard.
const CREDENTIAL_GROUPS=[
  {id:'platform',name:'Git 配置'},
  {id:'model',name:lfT('模型与执行器','Models and executors')},
];
// Keep a stalled request from trapping a user inside the credential dialog.
// A timed-out write may have reached the server, so never replay it on a timer.
async function credentialRequest(path,options={},timeout=15000){
  const controller=new AbortController();
  const cancel=()=>controller.abort();
  if(options.signal?.aborted)throw options.signal.reason;
  options.signal?.addEventListener('abort',cancel,{once:true});
  const timer=setTimeout(cancel,timeout);
  try{
    // Bound the wait even when a transport ignores an abort while reading a body.
    const stopped=new Promise((_,reject)=>controller.signal.addEventListener('abort',()=>reject(controller.signal.reason),{once:true}));
    const result=await Promise.race([api(path,{...options,signal:controller.signal}),stopped]);
    if(controller.signal.aborted)throw controller.signal.reason;
    return result;
  }
  catch(error){
    if(!controller.signal.aborted||options.signal?.aborted)throw error;
    throw new Error(['PUT','DELETE'].includes(options.method)
      ?lfT('请求超时，暂时无法确认更改。请刷新页面核对后再试。','The request timed out. Refresh to check your changes before trying again.')
      :lfT('请求超时，请检查网络后重试。','The request timed out. Check your connection and retry.'));
  }finally{clearTimeout(timer);options.signal?.removeEventListener('abort',cancel)}
}
// A CodeBuddy key only works on the edition that issued it; the CLI treats unknown values as 国际站.
// Keep in sync with chatbot/src/credentials.js and domain.NormalizeCodeBuddyInternetEnvironment.
const CODEBUDDY_ENVIRONMENTS=[
  {value:'',label:lfT('国际站','International'),site:'codebuddy.ai',keyUrl:'https://www.codebuddy.ai/profile/keys'},
  {value:'internal',label:lfT('国内站','Mainland China'),site:'copilot.tencent.com',keyUrl:'https://copilot.tencent.com/profile/'},
  {value:'ioa',label:'iOA',site:'tencent.sso.copilot.tencent.com',keyUrl:'https://tencent.sso.copilot.tencent.com/profile/keys'},
  {value:'cloudhosted',label:lfT('企业域 · 专享版','Enterprise domain · Dedicated'),enterprise:true},
  {value:'selfhosted',label:lfT('企业域 · 私有化部署','Enterprise domain · Self-hosted'),enterprise:true},
];
const CODEBUDDY_ENVIRONMENT_ALIASES={public:'',intl:'',international:'','国际站':'',china:'internal',cn:'internal','国内站':'internal'};
const CODEBUDDY_SITE_UNSELECTED='__select_site__';
// The CLI receives the stored text as-is, so only the exact values count; returns null for anything else.
function codeBuddyEnvironment(value){
  const key=String(value||'').trim();
  return CODEBUDDY_ENVIRONMENTS.find(env=>env.value===key)||null;
}
// What an old free-text value most likely meant (china → 国内站), used to preselect the fix.
function codeBuddyEnvironmentIntent(value){
  const key=String(value||'').trim().toLowerCase();
  const normalized=Object.prototype.hasOwnProperty.call(CODEBUDDY_ENVIRONMENT_ALIASES,key)?CODEBUDDY_ENVIRONMENT_ALIASES[key]:key;
  return CODEBUDDY_ENVIRONMENTS.find(env=>env.value===normalized)||null;
}
// A stored value the CLI does not take as written; it connects to 国际站 until it is saved again.
function codeBuddyEnvironmentLegacy(value){const raw=String(value||'').trim();return !!raw&&!codeBuddyEnvironment(raw)}
function codeBuddyKeyURL(value){return value===CODEBUDDY_SITE_UNSELECTED?'':((codeBuddyEnvironmentIntent(value)||CODEBUDDY_ENVIRONMENTS[0]).keyUrl||'')}
function codeBuddyEnvironmentLabel(env){return env.site?env.label+' · '+env.site:env.label}
function codeBuddyUsesEnterpriseEndpoint(value){return !!codeBuddyEnvironmentIntent(value)?.enterprise}
function codeBuddyKeyLinkLabel(value){
  if(value===CODEBUDDY_SITE_UNSELECTED)return '';
  const site=(codeBuddyEnvironmentIntent(value)||CODEBUDDY_ENVIRONMENTS[0]).label;
  return lfT(`前往${site}获取 API Key`,`Get an API Key from ${site}`);
}
const CREDENTIAL_KINDS=[
  {key:'gitToken',group:'platform',name:'GitHub',short:'仓库授权',logo:'github',monochrome:true,
    use:'克隆私有仓库、创建任务分支、推送交付产物',
    description:'用于克隆私有仓库、创建任务分支及推送交付产物。',
    guide:[['打开 GitHub「Settings → Developer settings → Personal access tokens」','https://github.com/settings/tokens','前往 GitHub 申请个人访问令牌'],[lfT('新建令牌，为目标仓库授予 <code>Contents</code> 和 <code>Pull requests</code> 的读写权限','Create a token granting read & write access to <code>Contents</code> and <code>Pull requests</code> for target repositories')],['复制令牌粘贴到下方，保存前会自动校验权限']],
    placeholder:'请输入个人访问令牌（PAT）',hint:'保存前会先校验令牌有效性与权限',
    impact:'依赖私有仓库的 LOOP 将无法克隆或推送仓库。'},
  {key:'gitSshKey',group:'platform',name:'Git SSH',short:'Git SSH 密钥',icon:'key',
    use:'SSH 密钥用于克隆和推送；创建 PR/MR 需要访问令牌',dialog:()=>openGitSSHKeys(),action:'管理密钥'},
  {key:'gitHttpCredentials',group:'platform',name:'Git HTTPS',short:'Git 访问令牌',icon:'lock',
    use:'按主机管理 HTTPS 访问令牌，工作区的 git、gh、glab 自动认证',dialog:()=>openGitHTTPCredentials(),action:'管理令牌'},
  {key:'codeBuddyApiKey',group:'model',name:'CodeBuddy',short:'CodeBuddy API Key',logo:'codebuddy',
    use:'AI 对话与 LOOP 的 CodeBuddy 执行器',
    description:'选择 CodeBuddy 的对话和 LOOP 节点使用此 Key。请选择签发 Key 的网络环境。',
    guide:[['选择签发 CodeBuddy API Key 的网络环境'],['登录签发站点，新建 API Key',codeBuddyKeyURL,codeBuddyKeyLinkLabel],['企业域请填写企业提供的服务地址。使用自定义网关时，填写网关的 Base URL 和 API Key']],
    placeholder:lfT('请输入个人 ck_ key','Enter a personal ck_ key'),
    extra:{name:'codeBuddyInternetEnvironment',label:'网络环境',options:CODEBUDDY_ENVIRONMENTS},
    baseURL:'codeBuddyBaseUrl',
    models:{name:'codeBuddyModels',engine:'codebuddy'},
    impact:'CodeBuddy 会使用可用的共享配置。其他 CLI 继续使用各自的凭据。'},
  {key:'codexApiKey',group:'model',name:'Codex',short:'Codex API Key',logo:'codex',monochrome:true,
    use:'AI 对话选择 Codex 执行器，以及以 Codex 运行的 LOOP 节点',
    description:'AI 对话切换到 Codex 后可选用模型目录里的模型，LOOP 在执行机器上以 Codex 运行的节点也使用它。目录为空时，未填 Base URL 使用 Codex 自带模型，填写后跟随服务发布的模型；也可以自己挑选、排序和命名。',
    guide:[['在模型服务商控制台创建 API Key'],['如走代理或私有网关，记下服务地址'],['粘贴 Key，按需填写 Base URL；保存后可在模型目录里挑选 AI 对话的模型']],
    placeholder:'请输入 Codex API Key',
    extra:{name:'codexBaseUrl',label:'Base URL',placeholder:'https://api.openai.com/v1',url:true,clearWithKey:true},
    models:{name:'codexModels',engine:'codex',endpoint:'/models'},
    impact:'以 Codex 运行的 LOOP 节点将无法执行，Base URL 与模型目录一并清空。'},
  {key:'claudeCodeApiKey',group:'model',name:'Claude Code',get short(){return lfT('Claude Code 凭证','Claude Code credential')},logo:'claude',monochrome:true,
    use:'AI 对话选择 Claude 执行器，以及以 Claude Code 运行的 LOOP 节点',
    description:'AI 对话切换到 Claude Code 后可选用模型目录里的模型，LOOP 在执行机器上以 Claude Code 运行的节点也使用它。目录为空时，未填 Base URL 使用 Claude Code 自带模型，填写后跟随服务发布的模型；也可以自己挑选、排序和命名。',
    guide:[['从模型服务商获取 API Key 或 Bearer Token'],['如走代理或私有网关，记下服务地址'],['选择服务要求的认证方式，填入凭证和对应的 Base URL']],
    get secretLabel(){return lfT('密钥或令牌','Key or token')},
    get placeholder(){return lfT('请输入 API Key 或 Token','Enter an API key or token')},
    authMode:'claudeCodeAuthMode',
    extra:{name:'claudeCodeBaseUrl',label:'Base URL',placeholder:'https://api.anthropic.com',url:true,clearWithKey:true},
    models:{name:'claudeCodeModels',engine:'claude-code',endpoint:'/v1/models'},
    impact:'以 Claude Code 运行的 LOOP 节点将无法执行，Base URL 与模型目录一并清空。'},
  agentCliCredentialKind('opencode',{name:'OpenCode',logo:'opencode',baseUrl:'https://api.example.com/v1',required:()=>true,
    note:'OpenCode 没有自己的模型服务，需要填写 Base URL。',protocols:[['chat','Chat Completions'],['responses','Responses'],['messages','Messages（Anthropic）']]}),
  agentCliCredentialKind('cursor',{name:'Cursor CLI',logo:'cursor',monochrome:true,
    note:'Cursor CLI 连接 Cursor 官方服务，可按账号获取模型。',
    guide:[
      ['在 Grok 控制台创建个人 API Key','https://grok.com/dashboard/api-keys','前往 Grok 创建 API Key'],
      ['为新密钥启用 Sign in to the Cursor CLI and SDK 权限'],
      ['粘贴 grok_ 或已有的 crsr_ 个人密钥并保存']]}),
  agentCliCredentialKind('agy',{name:'Antigravity',logo:'antigravity',baseUrl:'https://gateway.example.com/v1',required:protocol=>protocol==='chat',
    note:'默认连接 Gemini 官方服务；选择 OpenAI 兼容网关时需要填写 Base URL。',extraNote:'OpenAI 兼容网关必填',
    extraByProtocol:{gemini:{
      placeholder:'https://generativelanguage.googleapis.com',
      get note(){return lfT('留空直连官方服务 · 代理地址去掉 /v1beta 等接口路径','Leave blank for Google · Omit API paths such as /v1beta')},
    }},
    guide:[['在 Google AI Studio 创建 Gemini API Key，或准备 OpenAI 兼容网关的 Key','https://aistudio.google.com/apikey','前往 Google AI Studio'],['走网关时记下网关地址'],['粘贴 Key，选择协议；保存后可在模型目录里挑选 AI 对话的模型']],
    protocols:[['gemini','Gemini 官方 API'],['chat','OpenAI 兼容网关（Chat Completions）']]}),
  agentCliCredentialKind('kimi',{name:'Kimi Code',logo:'kimi-code.png',baseUrl:'https://api.kimi.com/coding/v1',
    note:'未填写 Base URL 时连接 Kimi Code 官方服务。',protocols:[['chat','Chat Completions'],['responses','Responses'],['messages','Messages（Anthropic）']]}),
  agentCliCredentialKind('pi',{name:'Pi',logo:'pi',baseUrl:'https://api.example.com/v1',required:()=>true,
    note:'Pi 没有自己的模型服务，需要填写 Base URL。',protocols:[['chat','Chat Completions'],['responses','Responses'],['messages','Messages（Anthropic）']]}),
  agentCliCredentialKind('dsh',{name:'DeepSeek Harness',logo:'deepseek',baseUrl:'https://api.deepseek.com',
    note:'未填写 Base URL 时连接 DeepSeek 官方服务。',protocols:[['chat','Chat Completions'],['responses','Responses'],['messages','Messages（Anthropic）']]}),
  agentCliCredentialKind('zcode',{name:'ZCode',logo:'glm',baseUrl:'https://open.bigmodel.cn/api/anthropic',
    note:'未填写 Base URL 时连接智谱 BigModel 的 Anthropic 兼容服务（Messages）。',protocols:[['messages','Messages（Anthropic）'],['chat','Chat Completions'],['responses','Responses']]}),
];
function agentCliCredentialKind(cli,o){
  const field=`agentCli.${cli}.`,configurable=!!o.protocols;
  return {key:`agentCli.${cli}`,agentCli:cli,group:'model',name:o.name,short:`${o.name} API Key`,logo:o.logo,monochrome:!!o.monochrome,
    get use(){return lfT(`AI 对话的 ${o.name} 模型与以 ${o.name} 运行的 LOOP 节点`,`${o.name} models in AI chat and LOOP steps running on ${o.name}`)},
    get description(){const note=o.note?(typeof lfTranslateExact==='function'?lfTranslateExact(o.note):o.note):'';return lfT(`AI 对话切换到 ${o.name} 后可选用它的模型，LOOP 在执行机器上以 ${o.name} 运行的节点也使用它。${o.note||''}`,`Used for ${o.name} models in AI chat and LOOP steps running with ${o.name} on runners.${note?` ${note}`:''}`)},
    guide:o.guide||[['在模型服务商控制台创建 API Key'],['记下服务地址和它提供的接口协议'],['粘贴 Key，按需填写 Base URL 并选择协议；保存后可在模型目录里挑选 AI 对话的模型']],
    get placeholder(){return lfT(`请输入 ${o.name} API Key`,`Enter your ${o.name} API Key`)},
    ...(configurable?{
      extra:{name:field+'baseUrl',label:'Base URL',placeholder:o.baseUrl,url:true,clearWithKey:true,required:o.required,note:o.extraNote||(o.required?'必填':''),byProtocol:o.extraByProtocol},
      protocol:{name:field+'protocol',options:o.protocols},
    }:{}),
    models:{name:field+'models',engine:cli},
    get impact(){return lfT(`AI 对话将不能再切换到 ${o.name}，以 ${o.name} 运行的 LOOP 节点将无法执行${configurable?'，Base URL、协议与模型目录一并清空':''}。`,`AI chat can no longer use ${o.name} and LOOP steps running on ${o.name} will fail${configurable?'; Base URL, protocol, and model catalog will also be cleared':''}.`)}};
}
function credentialValue(user,name){
  const [scope,cli,field]=String(name).split('.');
  return scope==='agentCli'&&field?user?.agentCliCredentials?.[cli]?.[field]:user?.[name];
}
function credentialProtocol(kind,user){
  const options=kind.protocol?.options||[],value=credentialValue(user,kind.protocol?.name||'');
  return options.some(([id])=>id===value)?value:(options[0]?.[0]||'');
}
function credentialProtocolHTML(kind,value){
  return `<label class="credential-field"><span>接口协议<em>Base URL 提供的 API</em></span><div class="credential-input is-plain is-select"><select name="protocol" aria-label="接口协议">${kind.protocol.options.map(([id,label])=>`<option value="${id}"${id===value?' selected':''}>${escapeHTML(id==='messages'?lfT(label,'Messages (Anthropic)'):label)}</option>`).join('')}</select></div></label>`;
}
const CLAUDE_CODE_AUTH_OPTIONS=[['api-key','API Key','x-api-key'],['bearer','Bearer Token','Authorization: Bearer']];
function credentialAuthMode(kind,user){
  if(!kind?.authMode)return '';
  return credentialValue(user,kind.authMode)==='bearer'?'bearer':'api-key';
}
function credentialAuthModeLabel(value){
  return CLAUDE_CODE_AUTH_OPTIONS.find(([id])=>id===value)?.[1]||'';
}
function credentialAuthModeHTML(value){
  const label=escapeHTML(lfT('认证方式','Authentication method'));
  const options=CLAUDE_CODE_AUTH_OPTIONS.map(([id,name,header])=>`<option value="${id}"${id===value?' selected':''}>${name} (${header})</option>`).join('');
  return `<label class="credential-field"><span>${label}</span><div class="credential-input is-plain is-select"><select name="authMode" aria-label="${label}">${options}</select></div></label>`;
}
// The model list behind an Anthropic-style Base URL sits under /v1.
function credentialModelsEndpoint(kind,protocol){
  return kind.models.endpoint||({messages:'/v1/models',gemini:'/v1beta/models'}[protocol]||'/models');
}
// ---- 模型目录（Codex / Claude Code / 可配置 Agent CLI） ----
// A saved catalog is the chat list on the official endpoint and behind a Base URL.
// An empty catalog follows the CLI's built-in models when there is no Base URL
// and the Base URL's published models otherwise.
// Edits stay in the DOM until 保存.
const CREDENTIAL_CATALOG_MAX=100;
let credentialEffortCatalogs,credentialEffortCatalogRequest;
async function loadCredentialEffortCatalogs(){
  if(credentialEffortCatalogs)return;
  if(!credentialEffortCatalogRequest)credentialEffortCatalogRequest=credentialRequest('/api/executor-models?builtin=1',{silent:true}).then(data=>{credentialEffortCatalogs=data}).catch(()=>{}).finally(()=>{credentialEffortCatalogRequest=null});
  await credentialEffortCatalogRequest;
}
function credentialCatalogModels(value){
  return (Array.isArray(value)?value:[]).map(model=>{
    const id=String(model?.id||'').trim(),name=String(model?.name||'').trim();
    const metadata={
      ...(model?.contextWindow!=null?{contextWindow:Number(model.contextWindow)}:{}),
      ...(model?.efforts?{efforts:model.efforts,defaultEffort:model.defaultEffort}:{}),
      ...(Array.isArray(model?.reasoningEfforts)?{reasoningEfforts:model.reasoningEfforts}:{}),
      ...(Array.isArray(model?.discoveredReasoningEfforts)?{discoveredReasoningEfforts:model.discoveredReasoningEfforts}:{}),
    };
    return {id,name:name===id?'':name,...metadata};
  }).filter(model=>model.id||model.name||model.contextWindow!=null);
}
function credentialCatalogStored(models){return credentialCatalogModels(models).map(({name,...model})=>name?{...model,name}:model)}
function credentialCatalogKey(models){
  return JSON.stringify(credentialCatalogModels(models).map(model=>[
    model.id,model.name,
    model.contextWindow??null,
    model.reasoningEfforts?.slice().sort()??null,
    model.discoveredReasoningEfforts?.slice().sort()??null,
    Object.entries(model.efforts||{}).sort(([a],[b])=>a.localeCompare(b)),model.defaultEffort||'',
  ]));
}
function credentialCatalogError(models){
  const seen=new Set();
  if(models.length>CREDENTIAL_CATALOG_MAX)return {index:CREDENTIAL_CATALOG_MAX,error:lfT(`模型目录最多 ${CREDENTIAL_CATALOG_MAX} 个`,`Model catalog supports at most ${CREDENTIAL_CATALOG_MAX} models`)};
  for(const [index,model] of models.entries()){
    const {id='',name=''}=model;
    if(!id)return {index,field:'id',error:'模型 ID 不能为空'};
    if(id.length>128)return {index,field:'id',error:'模型 ID 不能超过 128 个字符'};
    if(/[\s"'`\\\u0000-\u001f\u007f]/.test(id))return {index,field:'id',error:lfT(`模型 ID「${id}」不能包含空格、引号或反斜杠`,`Model ID “${id}” cannot contain spaces, quotes, or backslashes`)};
    if(seen.has(id))return {index,field:'id',error:lfT(`模型 ID「${id}」重复`,`Duplicate model ID “${id}”`)};
    if([...name].length>64)return {index,field:'name',error:'显示名称不能超过 64 个字符'};
    if(model.contextWindow!=null&&(!Number.isInteger(model.contextWindow)||model.contextWindow<1||model.contextWindow>100000000)){
      return {index,field:'contextWindow',error:lfT('上下文大小须为 1 到 100,000,000 之间的整数。','Context size must be a whole number between 1 and 100,000,000.')};
    }
    seen.add(id);
  }
  return null;
}
function credentialCatalogEffortSummary(model){
  if(model.reasoningEfforts)return model.reasoningEfforts.join(' / ')||'仅使用默认';
  if(!model.discoveredReasoningEfforts)return '自动';
  return '自动 · '+(model.discoveredReasoningEfforts.join(' / ')||'仅使用默认');
}
function credentialCatalogEffortHTML(model,engine){
  const available=credentialEffortCatalogs?.[engine==='claude-code'?'claude':engine]?.efforts||[];
  const knownLevels=new Set([...(model.reasoningEfforts||[]),...(model.discoveredReasoningEfforts||[])]);
  const additional=[...knownLevels].filter(value=>!available.some(option=>option.value===value));
  const options=available.concat(additional.map(value=>({value,label:value})));
  if(!options.length&&!model.discoveredReasoningEfforts)return '';
  const custom=Array.isArray(model.reasoningEfforts),selected=model.reasoningEfforts??model.discoveredReasoningEfforts??[];
  return `<details class="credential-catalog-effort"><summary>思考强度<span data-catalog-effort-summary>${escapeHTML(credentialCatalogEffortSummary(model))}</span></summary><label class="credential-catalog-effort-mode">可选强度<select data-catalog-effort-mode aria-label="思考强度配置"><option value="auto"${custom?'':' selected'}>自动</option><option value="custom"${custom?' selected':''}>自定义</option></select></label><div class="credential-catalog-effort-levels" data-catalog-effort-levels${custom?'':' hidden'}>${options.map(({value,label})=>`<label><input type="checkbox" data-catalog-effort="${escapeHTML(value)}"${selected.includes(value)?' checked':''}>${escapeHTML(label)}</label>`).join('')}<small>勾选此模型支持的强度；全部取消时仅使用模型默认强度。</small></div></details>`;
}
function syncCredentialCatalogEfforts(row){
  if(!row)return;
  const mode=row.querySelector('[data-catalog-effort-mode]');if(!mode)return;
  row.querySelector('[data-catalog-effort-levels]').hidden=mode.value!=='custom';
  row.querySelector('[data-catalog-effort-summary]').textContent=credentialCatalogEffortSummary(credentialCatalogRowModel(row));
}
function refreshCredentialCatalogEfforts(catalog){
  if(!catalog?.isConnected)return;
  credentialCatalogRows(catalog).forEach(row=>{
    const html=credentialCatalogEffortHTML(credentialCatalogRowModel(row),catalog.dataset.catalogEngine),levels=row.querySelector('[data-catalog-effort-levels]');
    if(!levels){row.insertAdjacentHTML('beforeend',html);return}
    // Capabilities may arrive after a row was expanded. Add missing choices
    // without replacing focused controls or the user's unsaved selections.
    const holder=document.createElement('div');holder.innerHTML=html;
    const options=[...holder.querySelectorAll('[data-catalog-effort]')];
    const labels=new Map([...levels.querySelectorAll('[data-catalog-effort]')].map(input=>[input.dataset.catalogEffort,input.closest('label')]));
    options.forEach((input,index)=>{
      if(labels.has(input.dataset.catalogEffort))return;
      const next=options.slice(index+1).map(option=>labels.get(option.dataset.catalogEffort)).find(Boolean)||levels.querySelector('small');
      const label=input.closest('label');levels.insertBefore(label,next);labels.set(input.dataset.catalogEffort,label);
    });
  });
}
function credentialCatalogRowHTML(model={},engine='',contextWindow=engine==='codex'){
  const metadata=` data-catalog-metadata="${escapeHTML(JSON.stringify(credentialCatalogModels([model])[0]||{}))}"`;
  const context=contextWindow?`<label class="credential-catalog-context">${lfT('上下文大小（Token）','Context size (tokens)')}<input type="number" class="credential-mono" min="1" max="100000000" step="1" data-catalog-field="contextWindow" value="${escapeHTML(model.contextWindow??'')}" placeholder="${lfT('Codex 默认','Codex default')}"></label>`:'';
  return `<li class="credential-catalog-row" data-catalog-row${metadata}><button type="button" class="credential-catalog-grip" data-catalog-grip aria-label="拖动排序，也可以按 ↑ ↓ 移动">${credentialGlyph('grip',14)}</button><span class="credential-input is-plain"><input class="credential-mono" data-catalog-field="id" value="${escapeHTML(model.id||'')}" placeholder="模型 ID，如 gpt-5.5" aria-label="模型 ID" autocomplete="off" spellcheck="false"></span><span class="credential-input is-plain"><input data-catalog-field="name" value="${escapeHTML(model.name||'')}" placeholder="显示名称（可选）" aria-label="显示名称" autocomplete="off"></span><button type="button" class="credential-btn ghost icon danger credential-ink" data-catalog-act="remove" aria-label="移除模型">${credentialGlyph('trash',14)}</button>${credentialCatalogEffortHTML(model,engine)}${context}</li>`;
}
function credentialCatalogCopy(mode,kind){
  const name=kind?.name||lfT('该 CLI','this CLI');
  if(mode==='runner')return {title:'使用执行机器的账号模型',detail:'获取这台机器的账号模型，或手动添加。',reset:'清空自定义列表',restored:'已清空目录，保存后生效'};
  return mode==='official'
    ?{title:lfT(`使用 ${name} 自带的模型`,`Use built-in ${name} models`),detail:lfT(`目录为空时，AI 对话列出 ${name} 支持的模型。获取可用模型可以改成自己的目录，也可以手动添加。`,`When empty, AI chat lists models supported by ${name}. Fetch models to customize, or add manually.`),reset:'清空目录，改回使用自带的模型',restored:'已恢复默认，保存后使用自带的模型'}
    :{title:'跟随服务发布的模型',reset:'清空目录，改回跟随服务发布的模型',restored:'已恢复默认，保存后跟随服务发布的模型'};
}
function credentialCatalogDetailHTML(mode,kind,protocol){
  if(mode==='enterprise')return escapeHTML(lfT('目录为空时，AI 对话使用企业服务发布的模型。','With an empty catalog, AI chat uses models published by the enterprise service.'));
  const copy=credentialCatalogCopy(mode,kind);
  return mode!=='remote'?escapeHTML(copy.detail):lfT(`目录为空时，AI 对话列出 Base URL 的 <code data-catalog-endpoint>${escapeHTML(credentialModelsEndpoint(kind,protocol))}</code> 返回的模型。`,`When empty, AI chat lists models returned by <code data-catalog-endpoint>${escapeHTML(credentialModelsEndpoint(kind,protocol))}</code> on the Base URL.`);
}
function credentialCatalogHTML(kind,user,{runnerLogin=false,label='模型目录',savedModels=credentialValue(user,kind.models.name)}={}){
  const baseUrl=credentialValue(user,kind.baseURL||(kind.extra?.url?kind.extra.name:'')),protocol=credentialProtocol(kind,user);
  const cursorAutomatic=kind.agentCli==='cursor'&&!user?.agentCliCredentials?.cursor?.modelsCustomized;
  const models=credentialCatalogModels(cursorAutomatic?[]:savedModels),empty=!models.length;
  const enterprise=kind.key==='codeBuddyApiKey'&&codeBuddyUsesEnterpriseEndpoint(user?.codeBuddyInternetEnvironment);
  const mode=runnerLogin?'runner':enterprise?'enterprise':!String(baseUrl||'').trim()?'official':'remote';
  const copy=credentialCatalogCopy(mode,kind);
  return `<section class="credential-catalog" data-credential-catalog data-catalog-engine="${escapeHTML(kind.models.engine)}" data-catalog-mode="${mode}" data-catalog-protocol="${escapeHTML(protocol)}" data-original-key="${escapeHTML(credentialCatalogKey(models))}" data-catalog-source="${escapeHTML(credentialCatalogSource(baseUrl))}" aria-label="模型目录">
    <div class="credential-catalog-body" data-catalog-body>
    <div class="credential-catalog-head"><div>${label?`<b>${escapeHTML(label)}</b>`:''}<small data-catalog-count>${credentialCatalogCountText(models.length)}</small></div><div>${runnerLogin?'':'<button type="button" class="credential-btn secondary credential-ink" data-catalog-act="connection">测试连接</button>'}<button type="button" class="credential-btn secondary credential-ink" data-catalog-act="probe">${credentialGlyph('download',14)}<span>获取可用模型</span></button><button type="button" class="credential-btn secondary credential-ink" data-catalog-act="add"><span class="credential-turn">${credentialGlyph('plus',14)}</span><span>添加模型</span></button></div></div>
    <div class="credential-catalog-probe" data-catalog-probe hidden></div>
    <ol class="credential-catalog-list" data-catalog-list${empty?' hidden':''}>${models.map(model=>credentialCatalogRowHTML(model,kind.models.engine,!runnerLogin&&kind.models.engine==='codex')).join('')}</ol>
    <div class="credential-catalog-empty" data-catalog-empty${empty?'':' hidden'}>${credentialGlyph('layers',16)}<div><b data-catalog-empty-title>${escapeHTML(copy.title)}</b><small data-catalog-empty-detail>${credentialCatalogDetailHTML(mode,kind,protocol)}</small></div></div>
    <div class="credential-catalog-foot" data-catalog-foot${empty?' hidden':''}><button type="button" class="credential-btn link credential-ink" data-catalog-act="reset">${credentialGlyph('undo',13)}<span>恢复默认</span></button><small data-catalog-reset-note>${escapeHTML(copy.reset)}</small></div>
    </div>
    <span class="credential-sr" data-catalog-live role="status" aria-live="polite"></span>
  </section>`;
}
function credentialCatalogSource(baseUrl){return String(baseUrl||'').trim().replace(/\/+$/,'')}
function credentialCatalogCountText(count){return count?`${count} 个模型`:'未自定义'}
function credentialCatalogRows(catalog){return [...catalog.querySelectorAll('[data-catalog-row]')]}
function credentialCatalogRowModel(row){
  const id=row.querySelector('[data-catalog-field="id"]').value,name=row.querySelector('[data-catalog-field="name"]').value;
  const metadata=row.dataset.catalogMetadata?JSON.parse(row.dataset.catalogMetadata):null;
  const model=metadata?.id===id.trim()?{...metadata,id,name}:{id,name},mode=row.querySelector('[data-catalog-effort-mode]');
  if(mode){
    delete model.reasoningEfforts;
    if(mode.value==='custom')model.reasoningEfforts=[...row.querySelectorAll('[data-catalog-effort]:checked')].map(input=>input.dataset.catalogEffort);
  }
  const context=row.querySelector('[data-catalog-field="contextWindow"]');
  if(context){
    delete model.contextWindow;
    if(context.value!=='')model.contextWindow=Number(context.value);
  }
  return model;
}
function credentialCatalogFilledRows(catalog){return credentialCatalogRows(catalog).filter(row=>credentialCatalogModels([credentialCatalogRowModel(row)]).length)}
function readCredentialCatalog(catalog){return credentialCatalogModels(credentialCatalogRows(catalog).map(credentialCatalogRowModel))}
function credentialCatalogMode(catalog){
  const form=catalog?.closest('.credential-editor-form'),extra=form?.querySelector('input[name="baseUrl"], input[name="extra"]');
  if(!extra||catalog.dataset.catalogMode==='runner')return catalog.dataset.catalogMode;
  if(catalog.dataset.catalogEngine==='codebuddy'&&codeBuddyUsesEnterpriseEndpoint(form.querySelector('select[name="extra"]')?.value))return 'enterprise';
  return extra.value.trim()?'remote':'official';
}
function credentialCatalogDirty(catalog){return !!catalog&&credentialCatalogKey(readCredentialCatalog(catalog))!==catalog.dataset.originalKey}
function credentialCatalogPayload(catalog){
  if(!catalog)return undefined;
  return credentialCatalogDirty(catalog)?readCredentialCatalog(catalog):undefined;
}
function syncCredentialCatalog(catalog){
  const mode=credentialCatalogMode(catalog),kind=credentialKind(catalog.closest('[data-credential-row]')?.dataset.credentialRow),protocol=catalog.closest('.credential-editor-form')?.querySelector('select[name="protocol"]')?.value||catalog.dataset.catalogProtocol;
  const copy=credentialCatalogCopy(mode,kind);
  const title=catalog.querySelector('[data-catalog-empty-title]'),detail=catalog.querySelector('[data-catalog-empty-detail]'),note=catalog.querySelector('[data-catalog-reset-note]');
  if(title)title.textContent=copy.title;
  if(detail)detail.innerHTML=credentialCatalogDetailHTML(mode,kind,protocol);
  if(note)note.textContent=copy.reset;
  if(catalog.dataset.catalogMode&&catalog.dataset.catalogMode!==mode&&!catalog.querySelector('[data-catalog-probe]').hidden)closeCredentialCatalogProbe(catalog);
  catalog.dataset.catalogMode=mode;
  const rows=credentialCatalogRows(catalog).length,empty=!rows;
  catalog.querySelector('[data-catalog-count]').textContent=credentialCatalogCountText(rows);
  catalog.querySelector('[data-catalog-list]').hidden=empty;
  catalog.querySelector('[data-catalog-empty]').hidden=!empty;
  catalog.querySelector('[data-catalog-foot]').hidden=empty;
  catalog.querySelector('[data-catalog-act="add"]').disabled=rows>=CREDENTIAL_CATALOG_MAX;
}
function announceCredentialCatalog(catalog,text){const live=catalog.querySelector('[data-catalog-live]');if(live)live.textContent=text}
function credentialCatalogChanged(catalog){
  syncCredentialCatalog(catalog);
  catalog.onCatalogChange?.();
}
function addCredentialCatalogRow(catalog,model={}){
  const list=catalog.querySelector('[data-catalog-list]');
  list.insertAdjacentHTML('beforeend',credentialCatalogRowHTML(model,catalog.dataset.catalogEngine,catalog.dataset.catalogMode!=='runner'&&catalog.dataset.catalogEngine==='codex'));
  const row=list.lastElementChild;
  hydrateCredentialIcons(row);
  credentialCatalogChanged(catalog);
  return row;
}
function removeCredentialCatalogRow(catalog,row){
  const next=row.nextElementSibling||row.previousElementSibling;
  row.remove();
  credentialCatalogChanged(catalog);
  announceCredentialCatalog(catalog,'已移除模型，保存后生效');
  (next?.querySelector('[data-catalog-grip]')||catalog.querySelector('[data-catalog-act="add"]'))?.focus({preventScroll:true});
}
function moveCredentialCatalogRow(catalog,row,step){
  const target=step<0?row.previousElementSibling:row.nextElementSibling;if(!target)return;
  if(step<0)target.before(row);else target.after(row);
  row.querySelector('[data-catalog-grip]')?.focus({preventScroll:true});
  credentialCatalogChanged(catalog);
  announceCredentialCatalog(catalog,lfT(`已移到第 ${credentialCatalogRows(catalog).indexOf(row)+1} 位`,`Moved to position ${credentialCatalogRows(catalog).indexOf(row)+1}`));
}
function startCredentialCatalogDrag(event,grip){
  if(event.button!==0)return;
  const row=grip.closest('[data-catalog-row]'),catalog=grip.closest('[data-credential-catalog]'),list=row?.parentElement;if(!row||!catalog)return;
  event.preventDefault();
  row.classList.add('is-dragging');list.classList.add('is-sorting');
  const move=moveEvent=>{
    if(moveEvent.pointerId!==event.pointerId)return;
    const y=moveEvent.clientY;
    let prev=row.previousElementSibling,next=row.nextElementSibling;
    while(prev&&y<prev.getBoundingClientRect().top+prev.getBoundingClientRect().height/2){prev.before(row);prev=row.previousElementSibling}
    while(next&&y>next.getBoundingClientRect().top+next.getBoundingClientRect().height/2){next.after(row);next=row.nextElementSibling}
  };
  const end=endEvent=>{
    if(endEvent.pointerId!==event.pointerId)return;
    window.removeEventListener('pointermove',move);window.removeEventListener('pointerup',end);window.removeEventListener('pointercancel',end);
    row.classList.remove('is-dragging');list.classList.remove('is-sorting');
    grip.focus({preventScroll:true});
    credentialCatalogChanged(catalog);
  };
  window.addEventListener('pointermove',move);window.addEventListener('pointerup',end);window.addEventListener('pointercancel',end);
}
function credentialCatalogProbeHTML(catalog,kind){
  const probe=catalog.probe,current=new Set(readCredentialCatalog(catalog).map(model=>model.id)),followAll=!current.size;
  const items=probe.models.map(model=>{
    const listed=current.has(model.id),checked=followAll||listed;
    return `<label class="credential-catalog-pick" data-pick="${escapeHTML((model.id+' '+(model.name||'')).toLowerCase())}"><input type="checkbox" value="${escapeHTML(model.id)}"${checked?' checked':''}><code>${escapeHTML(model.id)}</code>${model.name&&model.name!==model.id?`<small>${escapeHTML(model.name)}</small>`:''}${listed?'<em>已在目录</em>':''}</label>`;
  }).join('');
  const protocol=catalog.closest('.credential-editor-form')?.querySelector('select[name="protocol"]')?.value||catalog.dataset.catalogProtocol;
  const sources={builtin:'CLI 内置模型',official:'来自官方服务',runner:'来自这台机器的账号登录',enterprise:lfT('来自企业服务','From the enterprise service')};
  const source=kind?.models?.engine==='codebuddy'&&probe.source==='official'?'来自 CodeBuddy CLI':sources[probe.source]||lfT(`来自 Base URL 的 ${escapeHTML(credentialModelsEndpoint(kind,protocol))}`,`From Base URL ${escapeHTML(credentialModelsEndpoint(kind,protocol))}`);
  return `<div class="credential-catalog-probe-top"><span class="credential-input is-plain is-search">${credentialGlyph('search',14)}<input data-catalog-search placeholder="搜索模型" aria-label="搜索模型" autocomplete="off" spellcheck="false"></span><span class="credential-catalog-picked" data-catalog-picked></span><button type="button" class="credential-btn link credential-ink" data-catalog-act="toggle-all">全选</button></div>
    <div class="credential-catalog-probe-list" role="group" aria-label="可用模型">${items}</div>
    <div class="credential-catalog-probe-foot"><small>${source} · 勾选的模型会加入目录，取消勾选会移出</small><div><button type="button" class="credential-btn ghost credential-ink" data-catalog-act="probe-close">取消</button><button type="button" class="credential-btn primary credential-ink" data-catalog-act="probe-apply">更新列表</button></div></div>`;
}
function syncCredentialCatalogProbe(catalog){
  const panel=catalog.querySelector('[data-catalog-probe]'),query=String(panel.querySelector('[data-catalog-search]')?.value||'').trim().toLowerCase();
  const picks=[...panel.querySelectorAll('.credential-catalog-pick')];
  picks.forEach(pick=>{pick.hidden=!!query&&!pick.dataset.pick.includes(query)});
  const visible=picks.filter(pick=>!pick.hidden),checked=picks.filter(pick=>pick.querySelector('input').checked).length;
  const counter=panel.querySelector('[data-catalog-picked]');if(counter)counter.textContent=`已选 ${checked} / ${picks.length}`;
  const toggle=panel.querySelector('[data-catalog-act="toggle-all"]');
  if(toggle){toggle.textContent=visible.length&&visible.every(pick=>pick.querySelector('input').checked)?'全不选':'全选';toggle.disabled=!visible.length}
}
function closeCredentialCatalogProbe(catalog){
  const panel=catalog.querySelector('[data-catalog-probe]');
  catalog.probeToken=(catalog.probeToken||0)+1;catalog.probe=null;
  panel.hidden=true;panel.innerHTML='';
}
function requestCredentialProbe(kind,{secret='',baseUrl,protocol,authMode,environment,connectOnly=false,model}){
  // CodeBuddy and Cursor can run a CLI probe with a 30-second server deadline.
  const timeout=['codebuddy','cursor'].includes(kind.models.engine)?35000:15000;
  return credentialRequest(`/api/users/${state.currentUser.id}/cli-models/probe`,{method:'POST',body:JSON.stringify({
    engine:kind.models.engine,apiKey:secret,baseUrl,protocol,claudeCodeAuthMode:authMode,model,
    environment:environment===CODEBUDDY_SITE_UNSELECTED?undefined:environment,...(connectOnly?{connectOnly:true}:{})
  }),silent:true},timeout);
}
function credentialErrorMessage(message,secret){
  return secret?String(message).replaceAll(secret,'••••'):String(message);
}
function credentialConnectionMessage(result){
  if(result?.connected){
    const count=result.models?.length;
    const detail=result.error||(count?lfT(`读取到 ${count} 个模型`,`Found ${count} ${count===1?'model':'models'}`):'');
    return [lfT('连接成功','Connected'),detail].filter(Boolean).join(' · ');
  }
  if(result?.error)return result.error;
  if(result?.source==='builtin')return lfT('仅加载了内置模型。请检查执行机器上的 CLI，再通过对话验证连接。','Only built-in models were loaded. Check the CLI on your runner and verify the connection in chat.');
  if(result?.models?.length)return lfT('已读取模型目录，请在对话中验证连接。','Model catalog loaded. Verify the connection in chat.');
  return lfT('尚未验证连接，请在对话中试用模型。','Connection unverified. Try the model in chat.');
}
async function probeCredentialCatalog(row,catalog,button,connectOnly=false){
  const kind=credentialKind(row.dataset.credentialRow),form=row.querySelector('.credential-editor-form'),panel=catalog.querySelector('[data-catalog-probe]');
  const extra=form?.querySelector('input[name="baseUrl"], input[name="extra"]'),secret=form?.querySelector('[name="secret"]')?.value.trim()||'',protocol=form?.querySelector('select[name="protocol"]')?.value,environment=form?.querySelector('select[name="extra"]')?.value;
  const authMode=form?.querySelector('select[name="authMode"]')?.value;
  const extraError=extra?(extra.name==='baseUrl'?credentialBaseURLError(extra.value,environment):credentialExtraError(kind,extra.value,protocol)):'';
  if(extraError){toast(extraError,'err');extra.focus();return}
  const engine=kind?.models?.engine,baseUrl=extra?.value.trim();
  const liveCodeBuddyCheck=connectOnly&&engine==='codebuddy'&&!baseUrl;
  const model=liveCodeBuddyCheck?readCredentialCatalog(catalog)[0]?.id:undefined;
  const token=(catalog.probeToken||0)+1;catalog.probeToken=token;catalog.probe=null;
  panel.hidden=false;
  panel.innerHTML=`<p class="credential-vline is-info" role="status">${credentialSpinner(13)}${connectOnly?'正在测试连接…':'正在获取可用模型…'}</p>`;
  hydrateCredentialIcons(panel);
  setCredentialButtonBusy(button,connectOnly?'测试中':'获取中');
  const started=performance.now();
  let result;
  try{
    result=catalog.probeModels?await catalog.probeModels():await requestCredentialProbe(kind,{secret,baseUrl:extra?.value.trim(),protocol,authMode,environment,connectOnly,model});
  }
  catch(err){result={error:err.message}}
  finally{setCredentialButtonBusy(button,'')}
  if(catalog.probeToken!==token||!catalog.isConnected)return;
  if(result?.error)result={...result,error:credentialErrorMessage(result.error,secret)};
  if(connectOnly){
    const tone=result?.connected?(result.error?'warn':'ok'):result?.error?'err':'warn';
    const detail=credentialConnectionMessage(result)+(result?.connected?` · ${Math.round(performance.now()-started)} ms`:'');
    const checkSource=result?.code==='credential_rejected'?`<button type="button" class="credential-btn ghost credential-ink" data-catalog-act="credential-source">${extra?.value.trim()?lfT('检查网关','Check gateway'):lfT('检查签发站点','Check issuing site')}</button>`:'';
    const actions=result?.error
      ?`${checkSource}<button type="button" class="credential-btn secondary credential-ink" data-catalog-act="connection">${lfT('重试连接','Retry connection')}</button>`:'';
    panel.innerHTML=`<div class="credential-catalog-probe-fail"><p class="credential-vline is-${tone}" role="status">${escapeHTML(detail)}</p><div>${actions}<button type="button" class="credential-btn ghost credential-ink" data-catalog-act="probe-close">关闭</button></div></div>`;
    return;
  }
  if(result?.error||!result?.models?.length){
    const hint=result?.code==='enterprise_catalog_unavailable'
      ?`<p class="credential-vline is-info">${escapeHTML(lfT('平台服务器未能读取企业模型目录。可以点击「添加模型」手动输入模型 ID。','The platform server could not load the enterprise catalog. Use Add model to enter a model ID.'))}</p>`:'';
    panel.innerHTML=`<div class="credential-catalog-probe-fail"><p class="credential-vline is-err" role="alert">${credentialGlyph('alert',13)}${escapeHTML(result?.error||'服务没有返回可用模型')}</p>${hint}<div><button type="button" class="credential-btn ghost credential-ink" data-catalog-act="probe-close">关闭</button><button type="button" class="credential-btn secondary credential-ink" data-catalog-act="probe">${credentialGlyph('refresh',13)}<span>重试</span></button></div></div>`;
    hydrateCredentialIcons(panel);
    return;
  }
  const source=credentialCatalogSource(extra?.value);
  if(extra&&source!==catalog.dataset.catalogSource){
    const cleared=credentialCatalogRows(catalog);
    cleared.forEach(item=>item.remove());
    catalog.dataset.catalogSource=source;
    credentialCatalogChanged(catalog);
    if(cleared.length)announceCredentialCatalog(catalog,'Base URL 已更换，原模型目录已清空，保存后生效');
  }
  catalog.probe=result;
  panel.innerHTML=credentialCatalogProbeHTML(catalog,kind);
  hydrateCredentialIcons(panel);
  syncCredentialCatalogProbe(catalog);
  panel.querySelector('[data-catalog-search]')?.focus({preventScroll:true});
}
function toggleCredentialCatalogProbe(catalog){
  const panel=catalog.querySelector('[data-catalog-probe]'),visible=[...panel.querySelectorAll('.credential-catalog-pick:not([hidden]) input')];
  const on=!visible.every(input=>input.checked);
  visible.forEach(input=>{input.checked=on});
  syncCredentialCatalogProbe(catalog);
}
function applyCredentialCatalogProbe(catalog){
  const probe=catalog.probe;if(!probe)return;
  const picked=new Set([...catalog.querySelectorAll('[data-catalog-probe] input[type="checkbox"]:checked')].map(input=>input.value));
  const offered=new Set(probe.models.map(model=>model.id)),kept=new Set();
  const discovered=new Map(probe.models.map(model=>[model.id,model]));
  let removed=0;
  credentialCatalogRows(catalog).forEach(row=>{
    const id=row.querySelector('[data-catalog-field="id"]').value.trim();
    if(offered.has(id)&&!picked.has(id)){row.remove();removed++}else{
      kept.add(id);
      if(picked.has(id)&&discovered.has(id)){
        const current=credentialCatalogRowModel(row),fresh=discovered.get(id);
        row.outerHTML=credentialCatalogRowHTML({...current,...fresh,name:current.name,reasoningEfforts:current.reasoningEfforts},catalog.dataset.catalogEngine);
      }
    }
  });
  const added=probe.models.filter(model=>picked.has(model.id)&&!kept.has(model.id));
  const room=Math.max(0,CREDENTIAL_CATALOG_MAX-kept.size),list=catalog.querySelector('[data-catalog-list]');
  list.insertAdjacentHTML('beforeend',credentialCatalogModels(added.slice(0,room)).map(model=>credentialCatalogRowHTML(model,catalog.dataset.catalogEngine)).join(''));
  hydrateCredentialIcons(list);
  closeCredentialCatalogProbe(catalog);
  credentialCatalogChanged(catalog);
  const skipped=added.length-Math.min(added.length,room);
  const message=lfT(`模型目录已更新：新增 ${Math.min(added.length,room)} 个，移除 ${removed} 个${skipped?`，超出上限未加入 ${skipped} 个`:''}，保存后生效`,`Model catalog updated: ${Math.min(added.length,room)} added, ${removed} removed${skipped?`, ${skipped} skipped over limit`:''}. Save to apply.`);
  announceCredentialCatalog(catalog,message);
  toast(message,skipped?'err':'ok');
  catalog.querySelector('[data-catalog-act="probe"]')?.focus({preventScroll:true});
}
function credentialCatalogAction(action,row,catalog,button){
  if(action==='add'){addCredentialCatalogRow(catalog).querySelector('[data-catalog-field="id"]').focus({preventScroll:true});return}
  if(action==='remove')return removeCredentialCatalogRow(catalog,button.closest('[data-catalog-row]'));
  if(action==='reset'){
    credentialCatalogRows(catalog).forEach(item=>item.remove());
    credentialCatalogChanged(catalog);
    announceCredentialCatalog(catalog,credentialCatalogCopy(credentialCatalogMode(catalog),credentialKind(row?.dataset.credentialRow)).restored);
    catalog.querySelector('[data-catalog-act="add"]')?.focus({preventScroll:true});
    return;
  }
  if(action==='connection')return probeCredentialCatalog(row,catalog,catalog.querySelector('[data-catalog-act="connection"]'),true);
  if(action==='credential-source'){
    const form=catalog.closest('.credential-editor-form'),base=form?.querySelector('[name="baseUrl"]');
    (base?.value.trim()?base:form?.querySelector('[name="extra"]'))?.focus();
    return;
  }
  if(action==='probe')return probeCredentialCatalog(row,catalog,catalog.querySelector('[data-catalog-act="probe"]'));
  if(action==='probe-close'){closeCredentialCatalogProbe(catalog);catalog.querySelector('[data-catalog-act="probe"]')?.focus({preventScroll:true});return}
  if(action==='toggle-all')return toggleCredentialCatalogProbe(catalog);
  if(action==='probe-apply')return applyCredentialCatalogProbe(catalog);
}
function credentialCatalogKeydown(event){
  const grip=event.target.closest?.('[data-catalog-grip]');
  if(!grip||!['ArrowUp','ArrowDown'].includes(event.key))return;
  event.preventDefault();
  moveCredentialCatalogRow(grip.closest('[data-credential-catalog]'),grip.closest('[data-catalog-row]'),event.key==='ArrowUp'?-1:1);
}
function validateCredentialCatalog(catalog,models){
  const error=models&&credentialCatalogError(models);
  if(!error)return true;
  toast(error.error,'err');
  const input=credentialCatalogFilledRows(catalog)[error.index]?.querySelector(`[data-catalog-field="${error.field||'id'}"]`);
  if(input){
    const box=input.closest('.credential-input');
    box.classList.add('is-bad');
    box.classList.remove('is-shake');
    void box.offsetWidth;
    box.classList.add('is-shake');
    input.focus();
  }
  return false;
}
// Platform features depend on these, in the order people should configure them.
const CREDENTIAL_RECOMMENDED=['gitToken'];
function credentialKind(key){return CREDENTIAL_KINDS.find(kind=>kind.key===key)||null}
// Kinds with a dialog manage several entries there instead of the inline editor.
function credentialDialog(key){return credentialKind(key)?.dialog||null}
function credentialConfigured(kind,user){if(kind.key==='gitToken')return !!user.gitHubCredentialConfigured;return !!credentialValue(user,kind.agentCli?kind.key+'.apiKeyConfigured':kind.key+'Configured')}
function credentialUser(){return userById(state.currentUser?.id)||{}}
function credentialUI(){
  const userId=state.currentUser?.id;
  if(!state.credentialUI||state.credentialUI.userId!==userId)state.credentialUI={userId,catalog:null};
  return state.credentialUI;
}
function credentialGlyph(name,size=16,cls=''){return `<svg class="agent-icon harness-icon${cls?' '+cls:''}" data-icon="${name}" width="${size}" height="${size}" aria-hidden="true" focusable="false"></svg>`}
function credentialSpinner(size=14){return credentialGlyph('arc-spinner',size,'credential-spin')}
function credentialLogo(kind,cls=''){
  const file=kind.logo?.endsWith('.png')?kind.logo:kind.logo+'.svg';
  return `<span class="credential-logo${kind.monochrome?' monochrome':''}${cls?' '+cls:''}">${kind.icon?credentialGlyph(kind.icon,18):`<img src="/images/credentials/${file}" alt="">`}</span>`;
}
function hydrateCredentialIcons(root){if(root)window.AgentFlowHarnessIcons?.hydrate?.(root)}
function credentialSecretError(kind,value,authMode){
  const text=String(value||'').trim();
  if(kind?.authMode&&text){
    const prefixed=/^Bearer(?: |$)/i.test(text);
    const token=prefixed?text.replace(/^Bearer/i,'').trim():text;
    if((prefixed||authMode==='bearer')&&!/^[^ \t\r\n\0]+$/.test(token))
      return lfT('请输入有效的 Bearer Token','Enter a valid Bearer token.');
  }
  return '';
}
// Advisory only: a third-party model key is accepted here but CodeBuddy answers it with 401.
function credentialSecretWarning(kind,value,baseUrl=''){
  const text=String(value||'').trim();
  if(kind?.key!=='codeBuddyApiKey'||String(baseUrl||'').trim()||!text||text.startsWith('ck_'))return '';
  return /^sk-/i.test(text)
    ?'这像是 DeepSeek、OpenAI 等第三方模型的 Key，CodeBuddy 会拒绝；第三方 Key 请改填到 Claude Code 或 Codex 凭证并设置 Base URL'
    :'CodeBuddy API Key 通常以 ck_ 开头，请确认复制的是 CodeBuddy 的 Key';
}
// The value an extra field starts from. An old network environment preselects what it meant (china → 国内站),
// and one that cannot be guessed shows as 国际站, which is what the CLI uses.
function credentialExtraValue(kind,value){
  if(kind?.extra?.options&&value===CODEBUDDY_SITE_UNSELECTED)return value;
  if(kind?.extra?.options)return codeBuddyEnvironmentIntent(value)?.value??'';
  return value||kind?.extra?.fallback||'';
}
function credentialExtraLabel(kind,value){
  if(kind.extra.options)return codeBuddyEnvironmentLabel(codeBuddyEnvironment(value)||CODEBUDDY_ENVIRONMENTS[0]);
  return String(value||'').trim()||(kind.extra.url?'官方地址':kind.extra.fallback||'');
}
function codeBuddyEnvironmentHintHTML(selected,stored=''){
  if(selected===CODEBUDDY_SITE_UNSELECTED)return escapeHTML(lfT('选择签发 Key 的站点。使用自定义网关时可直接填写 Base URL。','Choose the site that issued the key. For a custom gateway, enter its Base URL.'));
  if(codeBuddyUsesEnterpriseEndpoint(selected))return escapeHTML(lfT('使用该企业域签发的 API Key，并填写企业服务地址。测试连接由平台服务器发起。','Use an API key issued by this enterprise domain and enter its service URL. The platform server runs the connection test.'));
  const raw=String(stored||'').trim();
  const legacy=codeBuddyEnvironmentLegacy(raw)?lfT(`原来填写的「${raw}」无法识别，CodeBuddy 实际按国际站连接，点保存改为上面选择的环境。`,`The saved site "${raw}" is unrecognized. CodeBuddy uses the international site until you save a new selection.`):'';
  return `${legacy?`<span data-i18n-skip>${escapeHTML(legacy)}</span>`:''}${lfT('Key 只能在创建它的站点使用','Keys work only on the site that issued them')} · <a href="${escapeHTML(codeBuddyKeyURL(selected))}" target="_blank" rel="noopener noreferrer" data-credential-key-link>${escapeHTML(codeBuddyKeyLinkLabel(selected))} ↗</a>`;
}
function credentialSelectFieldHTML(kind,stored,note=''){
  const selected=credentialExtraValue(kind,stored);
  const placeholder=selected===CODEBUDDY_SITE_UNSELECTED?`<option value="${CODEBUDDY_SITE_UNSELECTED}" disabled selected>${lfT('请选择签发站点','Choose issuing site')}</option>`:'';
  const options=placeholder+kind.extra.options.map(option=>`<option value="${escapeHTML(option.value)}"${option.value===selected?' selected':''}>${escapeHTML(codeBuddyEnvironmentLabel(option))}</option>`).join('');
  return `<label class="credential-field"><span>${escapeHTML(kind.extra.label)}${note?`<em>${escapeHTML(note)}</em>`:''}</span><div class="credential-input is-plain is-select"><select name="extra">${options}</select></div><small class="credential-env-hint" data-credential-env-hint>${codeBuddyEnvironmentHintHTML(selected,stored)}</small></label>`;
}
// Updates the key links and address field for the selected edition.
function refreshCredentialEnvironmentLinks(scope,value,{clearAddressOnEndpointTypeChange=false}={}){
  const hint=scope?.querySelector('[data-credential-env-hint]');if(hint)hint.innerHTML=codeBuddyEnvironmentHintHTML(value);
  const base=scope?.querySelector('input[name="baseUrl"]');
  if(base){
    const field=codeBuddyBaseURLField(value);
    if(clearAddressOnEndpointTypeChange&&base.required!==field.required)base.value='';
    base.required=field.required;
    base.placeholder=field.placeholder;
    const note=base.closest('label')?.querySelector('em');
    if(note)note.textContent=field.note;
  }
  const url=codeBuddyKeyURL(value);
  scope?.querySelectorAll('[data-wizard-link][data-environment-link]').forEach(link=>{link.hidden=!url;if(url)link.href=url;else link.removeAttribute('href');link.textContent=url?`${codeBuddyKeyLinkLabel(value)} ↗`:''});
  return base?.value;
}
function credentialExtraError(kind,value,protocol){
  const text=String(value||'').trim();
  if(!text&&kind.extra?.required?.(protocol))return '请填写 Base URL';
  return kind.extra?.url?credentialBaseURLError(text):'';
}
function credentialExtraFieldOptions(kind,protocol,optionalNote=''){
  const field=kind.extra.byProtocol?.[protocol]||kind.extra;
  return {placeholder:field.placeholder,note:field.note||(kind.extra.url?optionalNote:'')};
}
function refreshCredentialProtocolField(scope,kind,protocol){
  if(!kind?.extra?.byProtocol)return;
  const input=scope.querySelector('input[name="extra"]');
  const {placeholder,note}=credentialExtraFieldOptions(kind,protocol);
  input.placeholder=placeholder;
  input.closest('label').querySelector('em').textContent=note;
}
function credentialBaseURLError(value,environment){
  const text=String(value||'').trim();
  if(!text)return codeBuddyUsesEnterpriseEndpoint(environment)?lfT('请填写 CodeBuddy 企业服务地址','Enter the CodeBuddy enterprise service URL'):'';
  try{
    const url=new URL(text);
    if(/^https?:\/\//i.test(text)&&url.hostname&&!url.username&&!url.password&&!/[?#]/.test(text))return '';
  }catch{}
  return '请填写以 http:// 或 https:// 开头的地址，地址内不可包含账号密码、查询参数或片段';
}
function codeBuddyBaseURLField(environment){
  if(codeBuddyUsesEnterpriseEndpoint(environment))return {required:true,note:lfT('必填 · 企业服务地址','Required · Enterprise service URL'),placeholder:'https://codebuddy.example.com'};
  return {required:false,note:lfT('可选 · 留空使用网络环境的官方地址','Optional · leave blank to use the official endpoint'),placeholder:'https://gateway.example.com/v1'};
}
function credentialBaseURLFieldHTML(value,environment){
  return credentialFieldHTML({label:'Base URL',name:'baseUrl',type:'url',value,...codeBuddyBaseURLField(environment)});
}
// Only the fields of one credential are sent; the server leaves the rest alone.
function credentialSavePayload(kind,values={}){
  if(kind.agentCli){
    const entry={},secret=String(values.secret||'').trim();
    if(secret)entry.apiKey=secret;
    if(kind.extra&&values.extra!==undefined)entry.baseUrl=String(values.extra||'').trim();
    if(kind.protocol&&values.protocol!==undefined)entry.protocol=values.protocol;
    if(kind.models&&values.models!==undefined)entry.models=credentialCatalogStored(values.models);
    return {agentCliCredentials:{[kind.agentCli]:entry}};
  }
  const payload={[kind.key]:String(values.secret||'').trim()};
  if(kind.authMode&&values.authMode!==undefined)payload[kind.authMode]=values.authMode;
  if(kind.extra&&values.extra!==undefined&&values.extra!==CODEBUDDY_SITE_UNSELECTED)payload[kind.extra.name]=String(values.extra||'').trim()||(kind.extra.fallback||'');
  if(kind.baseURL&&values.baseUrl!==undefined)payload[kind.baseURL]=String(values.baseUrl||'').trim();
  if(kind.models&&values.models!==undefined)payload[kind.models.name]=credentialCatalogStored(values.models);
  return payload;
}
function credentialClearPayload(kind){
  if(kind.agentCli){
    const entry={apiKeyClear:true,baseUrl:'',protocol:''};
    if(kind.models)entry.models=[];
    return {agentCliCredentials:{[kind.agentCli]:entry}};
  }
  const payload={[kind.key+'Clear']:true};
  if(kind.extra?.clearWithKey)payload[kind.extra.name]='';
  if(kind.models)payload[kind.models.name]=[];
  return payload;
}
function gitTokenVerifyFor(user){return state.gitTokenVerify&&Number(state.gitTokenVerify.userId)===Number(user?.id)?state.gitTokenVerify:null}
function gitTokenFailure(result){
  if(!result)return '';
  if(result.error)return result.error;
  if(!result.valid)return lfT(`令牌有效但缺少权限：${(result.missing||[]).join('、')}，请在代码托管平台补充授权`,`Token is valid but missing scopes: ${(result.missing||[]).join(', ')}. Grant them on your Git host.`);
  return '';
}
function credentialStatus(kind,user){
  if(!credentialConfigured(kind,user))return 'empty';
  if(kind.group==='model')return 'saved';
  if(kind.key!=='gitToken')return 'ok';
  const verify=gitTokenVerifyFor({id:state.currentUser?.id});
  if(verify?.busy)return 'busy';
  return gitTokenFailure(verify?.result)?'err':'ok';
}
function credentialFieldHTML({label,note='',name,type='password',value='',placeholder='',hint='',hintTone='',id='',multiline=false,required=false}){
  if(multiline)return `<label class="credential-field"><span>${escapeHTML(label)}${note?`<em>${escapeHTML(note)}</em>`:''}</span><div class="credential-input"><textarea${id?` id="${id}"`:''} name="${name}" rows="5" maxlength="16384" spellcheck="false" autocomplete="off" placeholder="${escapeHTML(placeholder)}"></textarea></div><small data-credential-hint="${name}" class="${hintTone?'is-'+hintTone:''}">${escapeHTML(hint)}</small></label>`;
  const secret=type==='password';
  // Secrets are never serialized into markup; callers assign input.value after rendering.
  return `<label class="credential-field"><span>${escapeHTML(label)}${note?`<em>${escapeHTML(note)}</em>`:''}</span><div class="credential-input${secret?'':' is-plain'}${hintTone?' is-'+(hintTone==='err'?'bad':hintTone==='ok'?'good':hintTone):''}"><input${id?` id="${id}"`:''} name="${name}" type="${type}"${required?' required':''} ${secret?'autocomplete="new-password"':'autocomplete="off" spellcheck="false"'}${secret?'':` value="${escapeHTML(value)}"`} placeholder="${escapeHTML(placeholder)}">${secret?`<button type="button" class="credential-eye" data-credential-eye aria-label="显示">${credentialGlyph('eye',15)}</button>`:''}</div>${hint!==null?`<small data-credential-hint="${name}"${hintTone?` class="is-${hintTone}"`:''}>${escapeHTML(hint)}</small>`:''}</label>`;
}
function credentialOAuthHTML(label,note){
  return (typeof githubConnectHTML==='function'?githubConnectHTML():'')+`<div class="credential-oauth" data-gongfeng-oauth${state.gongfengOAuthEnabled?'':' hidden'}><a class="credential-btn secondary credential-ink" href="/api/auth/gongfeng/start" target="_blank" rel="noopener noreferrer">${credentialLogo(credentialKind('gitToken'),'is-mini')}<span>${label}</span></a><small>${note}</small></div>`;
}
function credentialAgo(at){
  const seconds=Math.max(0,Math.round((Date.now()-at)/1000));
  if(seconds<60)return '刚刚';
  if(seconds<3600)return `${Math.floor(seconds/60)} 分钟前`;
  if(seconds<86400)return `${Math.floor(seconds/3600)} 小时前`;
  return `${Math.floor(seconds/86400)} 天前`;
}
function credentialRuntimeStatus(kind) {
  const engine=kind.models?.engine;
  const option=credentialUI().catalog?.engines?.find(item=>item.id===engine);
  if(!option?.serverMissing)return '';
  const next=option.serverInstallable
    ?lfT('可先保存密钥，再到对话中安装，或选用已安装的执行机器。','Save your key, then install the CLI in chat or use a runner with it installed.')
    :lfT('请联系管理员安装，或选用已安装的执行机器。','Ask an administrator to install it or use a runner with it installed.');
  return `<div class="credential-note credential-runtime-note is-warn" role="status">${credentialGlyph('info',14)}<span>${lfT('平台服务器未安装此 CLI。','This CLI is missing on the platform server. ')}${next}</span></div>`;
}
const GIT_ADD_OPTIONS=[
  {id:'gitToken',name:'GitHub',logo:'github',monochrome:true},
  {id:'gitlab',name:'GitLab',logo:'gitlab',monochrome:true},
  {id:'github',name:'GitHub Enterprise',logo:'github',monochrome:true},
  {id:'other',name:'其他 Git',icon:'globe'},
  {id:'gitSshKey',name:'Git SSH',icon:'key'},
];
// The catalog is shared with the runner settings. Scope its imperative DOM
// handlers to this widget and report draft changes back to the React editor.
function mountPersonalCatalog(container,key,changed){
  container.innerHTML=credentialCatalogHTML(credentialKind(key),credentialUser());
  const catalog=container.firstElementChild,row=container.closest('[data-credential-row]');
  hydrateCredentialIcons(container);
  loadCredentialEffortCatalogs().then(()=>refreshCredentialCatalogEfforts(catalog));
  catalog.onCatalogChange=()=>changed(credentialCatalogDirty(catalog));
  catalog.oninput=event=>{
    if(event.target.closest('[data-catalog-probe]'))return syncCredentialCatalogProbe(catalog);
    event.target.closest('.credential-input')?.classList.remove('is-bad');
    syncCredentialCatalogEfforts(event.target.closest('[data-catalog-row]'));
    catalog.onCatalogChange();
  };
  catalog.onclick=event=>{
    const button=event.target.closest('[data-catalog-act]');
    if(button&&!button.disabled)credentialCatalogAction(button.dataset.catalogAct,row,catalog,button);
  };
  catalog.onkeydown=event=>{
    credentialCatalogKeydown(event);
    if(event.key==='Escape'&&event.target.closest('[data-catalog-probe]')){
      event.preventDefault();event.stopPropagation();
      credentialCatalogAction('probe-close',row,catalog);
    }
  };
  catalog.onpointerdown=event=>{
    const grip=event.target.closest('[data-catalog-grip]');
    if(grip)startCredentialCatalogDrag(event,grip);
  };
  return {
    sync(){
      if(!catalog.querySelector('[data-catalog-probe]').hidden)closeCredentialCatalogProbe(catalog);
      syncCredentialCatalog(catalog);
    },
    read(){
      const models=credentialCatalogPayload(catalog);
      return validateCredentialCatalog(catalog,models)?models:false;
    },
    dispose(){
      catalog.probeToken=(catalog.probeToken||0)+1;
      catalog.onCatalogChange=null;
      container.replaceChildren();
    }
  };
}

function personalProvider(kind,user){
  const raw=credentialValue(user,kind.extra?.name);
  const authMode=credentialAuthMode(kind,user);
  const rawSite=kind.extra?.options?String(raw||'').trim():'';
  return {
    key:kind.key,name:kind.name,short:kind.short,impact:kind.impact,secretLabel:kind.secretLabel,
    logo:kind.logo,monochrome:kind.monochrome,group:kind.group,
    configured:credentialConfigured(kind,user),engine:kind.models?.engine,
    status:credentialStatus(kind,user),description:kind.description,use:kind.use,
    initial:{extra:credentialExtraValue(kind,raw),baseUrl:credentialValue(user,kind.baseURL)||'',
      protocol:credentialProtocol(kind,user),authMode},
    rawSite,site:codeBuddyEnvironment(rawSite)?.label,legacy:codeBuddyEnvironmentLegacy(rawSite),
    environments:kind.extra?.options?.map(option=>({id:option.value,name:codeBuddyEnvironmentLabel(option)})),
    protocols:kind.protocol?.options?.map(([id,label])=>({id,name:id==='messages'?lfT(label,'Messages (Anthropic)'):label})),
    hasURL:!!kind.extra?.url,authLabel:credentialAuthModeLabel(authMode),
    count:kind.models?credentialCatalogModels(credentialValue(user,kind.models.name)).length:0,
  };
}

function personalSettingsActions(current){
  return {
    current,t:lfT,translate:text=>typeof lfTranslate==='function'?lfTranslate(text):text,
    request:credentialRequest,hydrate:hydrateCredentialIcons,
    enhance:select=>window.HuiSelect?.enhance(select),
    login:()=>{location.href=state.loginUrl||'/login.html'},
    async localLogin(){
      const result=await credentialRequest('/api/auth/local',{method:'POST',body:'{}'});
      if(!current())return;
      const users=await credentialRequest('/api/users');
      if(!current())return;
      state.currentUser=result.user;
      state.data.users=users;
      window.AgentFlowExecutorModels=null;
      window.AgentFlowAssistantModels?.load?.();
      renderUserBadge();
      await renderPersonalSettings();
      toast('已登录本地验收账号');
    },
    add(key){
      if(!current())return;
      if(key==='gitSshKey')return openGitSSHKeys('',{add:true});
      if(credentialKind(key))return openCredentialWizard(key);
      if(key)openGitHTTPCredentials({platform:key,add:true});
    },
    editGit:(kind,id)=>kind==='ssh'?openGitSSHKeys('',{id}):openGitHTTPCredentials({id}),
    go:target=>target==='chat'?returnToWorkbench({openChat:true}):switchView('sops'),
    verify:()=>refreshGitTokenStatus({announce:true}),
    executors:catalog=>window.AgentFlowAssistantModels.featureExecutors(catalog),
    preferred:(catalog,engine)=>window.AgentFlowAssistantModels.preferredFeatureModel(catalog,engine.id,engine.models),
    publish(catalog,saved){
      if(!current())return;
      credentialUI().catalog=catalog;
      state.data.assistantDefaults=catalog?.preferences||{};
      if(saved)notifyCredentialsChanged();
    },
    mountCatalog:mountPersonalCatalog,
    mountOAuth(container){
      container.innerHTML=credentialOAuthHTML('重新授权','');
      if(typeof hydrateGitHubConnections==='function')hydrateGitHubConnections(container);
      hydrateCredentialIcons(container);
    },
    enterprise:codeBuddyUsesEnterpriseEndpoint,address:codeBuddyBaseURLField,
    siteLink:site=>({url:codeBuddyKeyURL(site),label:codeBuddyKeyLinkLabel(site)}),
    extraField:(key,protocol)=>credentialExtraFieldOptions(credentialKind(key),protocol,'留空使用官方地址'),
    baseError:credentialBaseURLError,
    extraError:(key,value,protocol)=>credentialExtraError(credentialKind(key),value,protocol),
    secretError:(key,value,mode)=>credentialSecretError(credentialKind(key),value,mode),
    warning:(key,value,url)=>credentialSecretWarning(credentialKind(key),value,url),
    async update(key,values){
      if(!current())return;
      if(key!=='gitToken')return saveCredential(key,values);
      const result=await verifyAndSaveGitToken(values.secret);
      if(!result.saved)throw new Error((gitTokenFailure(result.result)||'Git Token 校验未通过')+lfT('（未保存）',' (not saved)'));
    },
    remove:deleteCredential,saved:credentialSaved,
  };
}

function personalSettingsSnapshot(actions){
  const account=state.currentUser,user=credentialUser(),verification=gitTokenVerifyFor(account);
  return {
    ...actions,userId:account?.isGuest?undefined:account?.id,
    configuredSSH:!!user.gitSshKeyConfigured,configuredHTTP:!!user.gitHttpCredentialsConfigured,
    oauth:!!user.gitTokenOAuth,verification:verification?{...verification,ago:verification.checkedAt?credentialAgo(verification.checkedAt):''}:undefined,
    providers:CREDENTIAL_KINDS.filter(kind=>!kind.dialog).map(kind=>personalProvider(kind,user)),
    gitOptions:GIT_ADD_OPTIONS,authOptions:CLAUDE_CODE_AUTH_OPTIONS.map(([id,name,header])=>({id,name:name+' ('+header+')'}))
  };
}

let personalSettingsModule,personalSettingsPage,personalSettingsPending,personalSettingsVersion=0;
function disposePersonalSettings(){
  personalSettingsVersion++;
  personalSettingsPending=null;
  if(credentialWizard)closeCredentialWizard(true);
  personalSettingsPage?.dispose();
  personalSettingsPage=null;
}
function updatePersonalSettings(scope){
  const page=personalSettingsPage;
  if(page?.actions.current())page.render(personalSettingsSnapshot(page.actions),scope);
}
function renderCredentialPanel(){updatePersonalSettings('all')}
function renderCredentialGitGroup(){updatePersonalSettings('platform')}
function repaintCredentialRow(){updatePersonalSettings('none')}
function toggleCredentialRow(key,open){personalSettingsPage?.toggle(key,open)}
function flashCredentialRow(key){
  const row=$(`#credentialPanel [data-credential-row="${key}"]`);if(!row)return;
  row.classList.remove('is-flash');void row.offsetWidth;row.classList.add('is-flash');
  row.querySelector('.credential-status')?.classList.add('is-swap');
}
function setCredentialHint(scope,name,text,tone=''){
  const hint=scope.querySelector(`[data-credential-hint="${name}"]`),box=scope.querySelector(`[name="${name}"]`)?.closest('.credential-input');
  if(hint){hint.textContent=text;hint.className=tone?'is-'+tone:''}
  if(box){box.classList.toggle('is-bad',tone==='err');box.classList.toggle('is-good',tone==='ok');box.classList.toggle('is-warn',tone==='warn');if(tone==='err'){box.classList.remove('is-shake');void box.offsetWidth;box.classList.add('is-shake')}}
}
function setCredentialButtonBusy(button,label){
  if(!button)return;
  if(label){button.dataset.busy='true';button.dataset.label=button.innerHTML;button.disabled=true;button.innerHTML=`${credentialSpinner(14)}<span>${escapeHTML(label)}</span>`;hydrateCredentialIcons(button);return}
  delete button.dataset.busy;button.disabled=false;if(button.dataset.label!=null)button.innerHTML=button.dataset.label;
}
function storeCredentialUser(saved){
  const users=state.data.users||(state.data.users=[]),index=users.findIndex(u=>Number(u.id)===Number(saved.id));
  if(index>=0)users[index]=saved;else users.push(saved);
  updatePersonalSettings('none');
}
function notifyCredentialsChanged(){
  $('#chatNextFrame')?.contentWindow?.postMessage({type:'agentflow-credentials-changed'},location.origin);
  $('#aiOrchestratorFrame')?.contentWindow?.postMessage({type:'agentflow-credentials-changed'},location.origin);
  if(typeof window!=='undefined'){
    window.AgentFlowAssistantModels?.load?.({refresh:true})?.then(()=>{
      if(typeof renderAssistantSettings==='function'&&typeof document!=='undefined'&&document.querySelector('#assistantView.active'))renderAssistantSettings();
    }).catch(()=>{});
  }
}
async function saveCredential(key,values={},options={}){
  const user=state.currentUser,kind=credentialKind(key);
  let saved;
  if(key==='gitToken'){
    const endpoint=`/api/users/${user.id}/git-http-credentials`,credentials=await credentialRequest(endpoint),existing=credentials.find(credential=>credential.host==='github.com');
    if(state.currentUser?.id!==user.id)return;
    const listed=await credentialRequest(endpoint,{method:'PUT',body:JSON.stringify({...(existing?{id:existing.id}:{}),name:'GitHub',platform:'github',host:'github.com',username:'x-access-token',token:values.secret})});
    saved={...credentialUser(),id:user.id,gitHubCredentialConfigured:listed.some(item=>item.host==='github.com'),gitHttpCredentialsConfigured:listed.length>0};
  }else saved=await credentialRequest(`/api/users/${user.id}/credentials`,{method:'PUT',body:JSON.stringify(credentialSavePayload(kind,values))});
  if(state.currentUser?.id!==user.id)return;
  if(key==='gitToken'&&!options.verified)state.gitTokenVerify=null;
  storeCredentialUser(saved);
  notifyCredentialsChanged();
  return saved;
}
async function deleteCredential(key){
  const user=state.currentUser,kind=credentialKind(key);
  let saved;
  if(key==='gitToken'){
    const endpoint=`/api/users/${user.id}/git-http-credentials`,credentials=await credentialRequest(endpoint),existing=credentials.find(credential=>credential.host==='github.com');
    if(state.currentUser?.id!==user.id)return;
    const listed=existing?await credentialRequest(`${endpoint}/${encodeURIComponent(existing.id)}`,{method:'DELETE'}):credentials;
    saved={...credentialUser(),id:user.id,gitHubCredentialConfigured:listed.some(item=>item.host==='github.com'),gitHttpCredentialsConfigured:listed.length>0};
  }else saved=await credentialRequest(`/api/users/${user.id}/credentials`,{method:'PUT',body:JSON.stringify(credentialClearPayload(kind))});
  if(state.currentUser?.id!==user.id)return;
  if(key==='gitToken')state.gitTokenVerify=null;
  storeCredentialUser(saved);
  notifyCredentialsChanged();
  return saved;
}
// Git 令牌必须先校验通过才保存，校验失败时什么都不写入。
async function verifyAndSaveGitToken(token){
  const user=state.currentUser;
  const result=await credentialRequest(`/api/users/${user.id}/git-token/verify`,{method:'POST',body:JSON.stringify({token}),silent:true});
  if(!result?.valid||state.currentUser?.id!==user.id)return {saved:false,result};
  const saved=await saveCredential('gitToken',{secret:token},{verified:true});
  if(state.currentUser?.id!==user.id)return {saved:false,result};
  state.gitTokenVerify={userId:user.id,result,checkedAt:Date.now()};
  return {saved:true,result,user:saved};
}
async function refreshGitTokenStatus(options={}){
  const user=state.currentUser;if(!user||user.isGuest)return null;
  // The previous answer stays alongside busy so the detail keeps its scopes while re-checking.
  const previous=gitTokenVerifyFor(user);
  const checking=state.gitTokenVerify={userId:user.id,busy:true,result:previous?.result,checkedAt:previous?.checkedAt};
  repaintCredentialRow('gitToken');
  let result;
  try{result=await credentialRequest(`/api/users/${user.id}/git-token/verify`,{silent:true})}
  catch(err){result={valid:false,error:err.message}}
  if(state.currentUser?.id!==user.id||checking!==state.gitTokenVerify)return result;
  state.gitTokenVerify={userId:user.id,result,checkedAt:Date.now()};
  repaintCredentialRow('gitToken');
  const announce=options.announce||state.gitTokenAnnounceVerify;
  state.gitTokenAnnounceVerify=false;
  if(announce){const failure=gitTokenFailure(result);toast(failure||'Git 令牌校验通过',failure?'err':'ok')}
  return result;
}
function credentialSaved(key,message){
  const otherOpen=$('#credentialPanel .credential-row.is-open')?.dataset.credentialRow;
  toggleCredentialRow(key,false);
  const group=credentialKind(key)?.group;
  updatePersonalSettings(group);
  flashCredentialRow(key);
  const row=$(`#credentialPanel [data-credential-row="${key}"] .credential-row-main`);
  if(!otherOpen||otherOpen===key)(row||$(`#credentialPanel [data-credential-add-menu="${group}"]`))?.focus({preventScroll:true});
  toast(message,'ok');
}
function toggleCredentialSecret(button){
  const input=button.previousElementSibling,show=input.type==='password';
  input.type=show?'text':'password';
  button.setAttribute('aria-label',show?'隐藏':'显示');
  button.innerHTML=credentialGlyph(show?'eye-off':'eye',15);
  hydrateCredentialIcons(button);
}
// gotoCredential lands here for configured credentials.
function revealCredentialRow(key){
  const panel=$('#credentialPanel'),row=panel?.querySelector(`[data-credential-row="${key}"]`);if(!row)return;
  toggleCredentialRow(key,true);
  if(key!=='gitToken'){
    const focus=document.activeElement;
    setTimeout(()=>{
      if(row.isConnected&&row.classList.contains('is-open')&&document.activeElement===focus&&row.closest('#settingsView.active'))row.querySelector('[name="secret"]')?.focus({preventScroll:true});
    },200);
  }
  row.scrollIntoView({block:'center',behavior:matchMedia('(prefers-reduced-motion: reduce)').matches?'instant':'smooth'});
  row.classList.add('credential-highlight');
  setTimeout(()=>row.classList.remove('credential-highlight'),2400);
}

// ---- 添加凭证向导 ----
let credentialWizard=null;
function credentialWizardDefaults(kind,user){
  if(kind?.key==='codeBuddyApiKey'&&!credentialConfigured(kind,user))return CODEBUDDY_SITE_UNSELECTED;
  return kind?.extra?credentialExtraValue(kind,credentialValue(user,kind.extra.name)):'';
}
function isDirectExecutorForm(wizard=credentialWizard){return wizard?.direct&&wizard.step===2&&credentialKind(wizard.kind)?.group==='model'}
function credentialAddExecutorTitle(kind){return lfT(`新增 ${kind.name}`,`Add ${kind.name}`)}
function openCredentialWizard(key){
  const user=credentialUser();
  if(!state.currentUser||state.currentUser.isGuest||!$('#credentialPanel'))return;
  const dialog=credentialDialog(key);if(dialog)return dialog();
  const preset=key?credentialKind(key):null;
  if(preset&&credentialConfigured(preset,user))return revealCredentialRow(key);
  const kind=preset||CREDENTIAL_RECOMMENDED.map(credentialKind).find(k=>!credentialConfigured(k,user))||null;
  if(credentialWizard)closeCredentialWizard(true);
  toggleCredentialRow(null,false);
  credentialWizard={step:preset?2:1,kind:kind?.key||null,direct:!!preset,secret:'',extra:credentialWizardDefaults(kind,user),baseUrl:credentialValue(user,kind?.baseURL)||'',protocol:credentialProtocol(kind||{},user),authMode:credentialAuthMode(kind,user),saving:false,error:'',done:false,guide:{},returnFocus:document.activeElement};
  let scrim=$('#credentialWizard');
  if(scrim?.closeTimer){clearTimeout(scrim.closeTimer);scrim.closeTimer=0}
  if(!scrim){
    scrim=document.createElement('div');
    scrim.id='credentialWizard';
    scrim.className='credential-scrim';
    scrim.innerHTML=`<section class="credential-dialog" role="dialog" aria-modal="true" aria-label="添加凭证" tabindex="-1"><div class="credential-dialog-top"><div class="credential-dots" aria-hidden="true"><span></span><span></span><span></span></div><div><span data-wizard-step role="status"></span><button type="button" class="credential-btn ghost icon credential-ink" data-wizard-close aria-label="关闭">${credentialGlyph('close',15)}</button></div></div><div class="credential-dialog-body"></div><div class="credential-dialog-foot"></div></section>`;
    document.body.append(scrim);
    scrim.addEventListener('pointerdown',event=>{if(event.target===scrim)closeCredentialWizard()});
    scrim.addEventListener('click',credentialWizardClick);
    scrim.addEventListener('input',credentialWizardInput);
  }
  document.removeEventListener('keydown',credentialWizardKeydown,true);
  document.addEventListener('keydown',credentialWizardKeydown,true);
  $('#personalSettingsContent')?.classList.add('credential-wizard-open');
  paintCredentialWizard(0);
  scrim.querySelector('.credential-dialog').focus({preventScroll:true});
  requestAnimationFrame(()=>scrim.classList.add('is-open'));
  setTimeout(focusCredentialWizard,260);
}
function closeCredentialWizard(immediate=false){
  const wizard=credentialWizard,scrim=$('#credentialWizard');
  if(!wizard||(wizard.saving&&!immediate))return;
  credentialWizard=null;
  wizard.secret='';
  document.removeEventListener?.('keydown',credentialWizardKeydown,true);
  $('#personalSettingsContent')?.classList.remove('credential-wizard-open');
  if(!scrim)return;
  const remove=()=>{scrim.closeTimer=0;scrim.remove()};
  scrim.classList.remove('is-open');
  // The secret input is removed with the dialog so nothing typed stays in the DOM.
  scrim.querySelectorAll('input').forEach(input=>{input.value=''});
  if(immediate)remove();else scrim.closeTimer=setTimeout(remove,260);
  if(wizard.done){
    flashCredentialRow(wizard.kind);
    const row=$('#credentialPanel [data-credential-row="'+wizard.kind+'"] .credential-row-main');
    row?.scrollIntoView?.({block:'nearest'});
    row?.focus({preventScroll:true});
  }else if(wizard.returnFocus?.isConnected)wizard.returnFocus.focus({preventScroll:true});
}
function credentialWizardValid(wizard=credentialWizard){
  const kind=credentialKind(wizard.kind);if(!kind)return {ok:false};
  const secret=String(wizard.secret||'').trim(),error=credentialSecretError(kind,secret,wizard.authMode)||(kind.extra?credentialExtraError(kind,wizard.extra,wizard.protocol):'');
  const baseError=kind.baseURL?credentialBaseURLError(wizard.baseUrl,wizard.extra):'';
  const siteError=kind.key==='codeBuddyApiKey'&&!String(wizard.baseUrl||'').trim()&&wizard.extra===CODEBUDDY_SITE_UNSELECTED
    ?lfT('请选择签发 Key 的站点','Choose the site that issued the key') : '';
  return {ok:!!secret&&!error&&!baseError&&!siteError,error,baseError,siteError};
}
function credentialWizardSecretHint(kind,wizard,validity=credentialWizardValid(wizard)){
  const error=credentialSecretError(kind,wizard.secret,wizard.authMode);if(error)return {text:error,tone:'err'};
  const warning=credentialSecretWarning(kind,wizard.secret,wizard.baseUrl);if(warning)return {text:warning,tone:'warn'};
  if(kind.models)return {text:lfT('测试使用当前密钥，保存后不再显示明文。','The test uses the entered key. Saved keys are never displayed.'),tone:validity.ok?'ok':''};
  return validity.ok?{text:'格式正确',tone:'ok'}:{text:kind.hint||'只在你负责的任务运行时注入，保存后不再明文展示',tone:''};
}
function credentialWizardStepOneHTML(user){
  const wizard=credentialWizard,all=CREDENTIAL_KINDS.every(kind=>credentialConfigured(kind,user));
  const groups=CREDENTIAL_GROUPS.filter(group=>!wizard.direct||group.id==='model').map(group=>`<p class="credential-opt-label">${escapeHTML(group.name)}</p><div class="credential-opts" role="radiogroup" aria-label="${escapeHTML(group.name)}">${CREDENTIAL_KINDS.filter(kind=>kind.group===group.id).map((kind,index)=>{
    const on=credentialConfigured(kind,user),selected=wizard.kind===kind.key;
    return `<button type="button" class="credential-opt${selected?' is-selected':''}" style="--i:${index}" role="radio" aria-checked="${selected}" data-wizard-kind="${kind.key}"${on&&!kind.dialog?' disabled':''}><span class="credential-radio">${credentialGlyph('check',10)}</span>${credentialLogo(kind)}<span class="credential-opt-text"><b>${escapeHTML(kind.name)}</b><small>${escapeHTML(kind.short)}</small></span>${on?'<span class="credential-pill is-ok">已配置</span>':CREDENTIAL_RECOMMENDED.includes(kind.key)?'<span class="credential-pill">推荐</span>':''}</button>`;
  }).join('')}</div>`).join('');
  return `<div class="credential-question">${credentialGlyph('key',16)}<span>要添加哪一项凭证？</span><small>选择一项 · 已配置的可在列表中编辑</small></div>${groups}${all?`<div class="credential-note">${credentialGlyph('check',14)}<span>已全部配置，可在列表中编辑。</span></div>`:''}`;
}
function credentialWizardStepTwoHTML(kind){
  const wizard=credentialWizard;
  // A guide link given as functions follows the selected network environment.
  const guide=kind.guide.map(([text,href,label],index)=>{
    const dynamic=typeof href==='function',url=dynamic?href(wizard.extra):href,name=typeof label==='function'?label(wizard.extra):label;
    return `<li class="${wizard.guide[index]?'is-done':''}" data-wizard-guide="${index}"><span class="credential-guide-no">${wizard.guide[index]?credentialGlyph('check-draw',10):index+1}</span><span>${text}${url||dynamic?`<a ${url?`href="${escapeHTML(url)}"`:'hidden'} target="_blank" rel="noopener noreferrer" data-wizard-link="${index}"${dynamic?' data-environment-link':''}>${url?`${escapeHTML(name)} ↗`:''}</a>`:''}</span></li>`;
  }).join('');
  const github=kind.key==='gitToken';
  const manual=wizard.githubMethod==='manual';
  const methods=github?`<div class="github-methods" role="tablist" aria-label="GitHub 连接方式"><button type="button" role="tab" data-github-method="oauth" aria-selected="${!manual}">GitHub 授权</button><button type="button" role="tab" data-github-method="manual" aria-selected="${manual}">访问令牌</button></div>`:'';
  if(github&&!manual)return `<div class="credential-question">${credentialLogo(kind,'is-mini')}<span>连接 GitHub</span><small class="credential-description">连接后可选择仓库，用于克隆代码、创建分支和推送交付产物。</small></div>${methods}${credentialOAuthHTML('用工蜂授权','')}`;
  const validity=credentialWizardValid();
  const {text:secretHint,tone:secretTone}=credentialWizardSecretHint(kind,wizard,validity);
  const secretField=credentialFieldHTML({label:github?'个人访问令牌（PAT）':kind.secretLabel||kind.short,name:'secret',id:'credentialWizardSecret',placeholder:kind.placeholder,hint:secretHint,hintTone:secretTone});
  const extraField=!kind.extra?''
    :kind.extra.options?credentialSelectFieldHTML(kind,wizard.extra)
    :credentialFieldHTML({label:kind.extra.label,...credentialExtraFieldOptions(kind,wizard.protocol,'可选 · 留空使用官方地址'),name:'extra',type:kind.extra.url?'url':'text',value:wizard.extra,hint:''});
  const protocolField=kind.protocol?credentialProtocolHTML(kind,wizard.protocol||credentialProtocol(kind,{})):'';
  // The network environment decides where the key comes from, so it is chosen first.
  const baseField=kind.baseURL?credentialBaseURLFieldHTML(wizard.baseUrl,wizard.extra):'';
  const connection=kind.models?`<div class="credential-connection"><button type="button" class="credential-btn secondary" data-wizard-test${!validity.ok?' disabled':''}>${lfT('测试连接','Test connection')}</button><button type="button" class="credential-btn ghost" data-wizard-source hidden>${lfT('检查配置','Check configuration')}</button><p role="status" data-wizard-test-result class="credential-vline" hidden></p></div>`:'';
  const authField=kind.authMode?credentialAuthModeHTML(wizard.authMode):'';
  const optionalGateway=isDirectExecutorForm(wizard)&&kind.extra?.url&&!kind.extra.required;
  const endpoint=optionalGateway
    ?`<details class="credential-gateway"${wizard.extra?' open':''}><summary>${lfT('自定义服务地址（Base URL）','Custom endpoint (Base URL)')}</summary>${extraField}</details>`
    :extraField;
  const fields=authField+(kind.extra?.options?extraField+secretField:secretField+protocolField+endpoint)+baseField+connection;
  const runtimeNotice=kind.agentCli==='zcode'?`<div class="credential-note credential-runtime-note" data-credential-runtime role="status">
    ${credentialGlyph('info',14)}<span><b>需要预装 ZCode CLI</b><span>请确认所选执行机器或 Docker 工作区镜像已安装官方 CLI。</span></span>
  </div>`:'';
  if(isDirectExecutorForm(wizard)){
    const error=wizard.error?`<p class="credential-vline is-err" role="alert">${escapeHTML(wizard.error)}</p>`:'';
    return `<div class="credential-direct-heading">${credentialLogo(kind)}<h3>${escapeHTML(credentialAddExecutorTitle(kind))}</h3><button type="button" class="credential-btn ghost" data-wizard-choose-executor${wizard.saving?' disabled':''}>${lfT('更换执行器','Change executor')}</button></div>
      ${runtimeNotice || credentialRuntimeStatus(kind)}
      <fieldset class="credential-fields"${wizard.saving?' disabled':''}>${fields}</fieldset>
      <details class="credential-direct-help"><summary>如何获取密钥</summary><ol class="credential-guide">${guide}</ol></details>${error}`;
  }
  return `<div class="credential-question">${credentialLogo(kind,'is-mini')}<span>${github?'使用访问令牌':'配置 '+escapeHTML(kind.short)}</span><small class="credential-description">${escapeHTML(kind.description)}</small></div>${runtimeNotice}${methods}<ol class="credential-guide">${guide}</ol><div class="credential-fields">
    ${fields}
  </div>`;
}
function credentialWizardStepThreeHTML(kind){
  const wizard=credentialWizard;
  if(wizard.done)return `<div class="credential-saved"><span class="credential-check-big"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12.5l4.2 4.2L19 7"/></svg></span><h4>${escapeHTML(kind.short)} 已保存</h4><p>下一次运行你负责的任务时生效，可随时在列表中展开编辑。</p></div>`;
  const extra=kind.extra&&wizard.extra!==CODEBUDDY_SITE_UNSELECTED?`<dt>${escapeHTML(kind.extra.label)}</dt><dd${kind.extra.url?' class="credential-mono"':''}>${escapeHTML(credentialExtraLabel(kind,wizard.extra))}</dd>`:'';
  const base=kind.baseURL&&wizard.baseUrl?`<dt>Base URL</dt><dd class="credential-mono">${escapeHTML(wizard.baseUrl)}</dd>`:'';
  const authMode=kind.authMode?`<dt>${escapeHTML(lfT('认证方式','Authentication method'))}</dt><dd>${credentialAuthModeLabel(wizard.authMode)}</dd>`:'';
  const warning=credentialSecretWarning(kind,wizard.secret,wizard.baseUrl);
  const line=wizard.error?`<p class="credential-vline is-err" role="alert">${credentialGlyph('alert',13)}${escapeHTML(wizard.error)}</p>`
    :wizard.saving&&kind.key==='gitToken'?`<p class="credential-vline is-info" role="status">${credentialSpinner(13)}${lfT('正在校验令牌有效性与权限…','Verifying token validity and permissions…')}</p>`
    :kind.key==='gitToken'?`<p class="credential-vline git-token-verify-status">${credentialGlyph('lock',13)}${lfT('保存前会先校验令牌有效性与权限','Token validity and permissions are verified before saving')}</p>`
    :warning?`<p class="credential-vline is-warn" role="status">${credentialGlyph('alert',13)}${escapeHTML(warning)}</p>`:'';
  return `<div class="credential-question">${credentialGlyph('check',16)}<span>确认并保存</span><small>密钥只在任务运行时注入，不写入 Agent 资产</small></div><div class="credential-summary"><div>${credentialGlyph('key',14)}${escapeHTML(kind.name)}</div><dl><dt>凭证</dt><dd>${escapeHTML(kind.short)}</dd>${authMode}<dt>密钥</dt><dd class="credential-mask">已填写 ••••••••</dd>${extra}${base}<dt>生效</dt><dd>下一次任务</dd></dl></div>${line}`;
}
function credentialWizardFootHTML(){
  const wizard=credentialWizard;
  if(isDirectExecutorForm(wizard))return `<button type="button" class="credential-btn secondary" data-wizard-close${wizard.saving?' disabled':''}>取消</button><button type="button" class="credential-btn primary" data-wizard-next${!credentialWizardValid().ok||wizard.saving?' disabled':''}>${wizard.saving?lfT('保存中…','Saving…'):lfT('保存执行器','Save executor')}</button>`;
  if(wizard.step===2&&wizard.kind==='gitToken'&&wizard.githubMethod!=='manual')return '<span class="credential-kbd"><kbd>Esc</kbd> 关闭</span><span class="github-private-note">仅为当前账号授权</span>';
  if(wizard.done)return `<span></span><button type="button" class="credential-btn primary credential-ink" data-wizard-done>完成</button>`;
  const back=wizard.step===1||(wizard.direct&&wizard.step===2)
    ?'<span class="credential-kbd"><kbd>Esc</kbd> 关闭</span>'
    :`<button type="button" class="credential-btn ghost credential-ink" data-wizard-back${wizard.saving?' disabled':''}><span class="credential-nudge is-left">${credentialGlyph('arrow-left',13)}</span>上一步</button>`;
  if(wizard.step<3){
    const ok=wizard.step===1?!!wizard.kind&&(!!credentialDialog(wizard.kind)||!credentialConfigured(credentialKind(wizard.kind),credentialUser())):credentialWizardValid().ok;
    return `${back}<button type="button" class="credential-btn secondary credential-ink" data-wizard-next${ok?'':' disabled'}>下一步<span class="credential-nudge">${credentialGlyph('chevron-right',13)}</span></button>`;
  }
  const gongfeng=wizard.kind==='gitToken';
  return `${back}<button type="button" class="credential-btn primary credential-ink" data-wizard-next${wizard.saving?' disabled data-busy="true"':''}>${wizard.saving?credentialSpinner(14)+`<span>${gongfeng?'校验中':'保存中'}</span>`:credentialGlyph('check',14)+`<span>${gongfeng?'校验并保存':'保存凭证'}</span>`}</button>`;
}
function credentialWizardPaneHTML(){
  const wizard=credentialWizard,kind=credentialKind(wizard.kind);
  if(wizard.step===1)return credentialWizardStepOneHTML(credentialUser());
  if(wizard.step===2)return credentialWizardStepTwoHTML(kind);
  return credentialWizardStepThreeHTML(kind);
}
function paintCredentialWizard(direction){
  const scrim=$('#credentialWizard'),wizard=credentialWizard;if(!scrim||!wizard)return;
  scrim.classList.toggle('is-executor-form',isDirectExecutorForm(wizard));
  const body=scrim.querySelector('.credential-dialog-body'),before=body.offsetHeight,old=body.querySelector('.credential-pane:not(.is-leaving)');
  const pane=document.createElement('div');
  pane.className='credential-pane'+(direction>0?' is-forward':direction<0?' is-back':'');
  pane.innerHTML=credentialWizardPaneHTML();
  if(old&&direction){old.className=`credential-pane is-leaving ${direction>0?'is-forward':'is-back'}`;old.querySelectorAll('input,textarea').forEach(input=>{input.value=''});setTimeout(()=>old.remove(),180)}
  else old?.remove();
  body.append(pane);
  const runtimeNotice=pane.querySelector('[data-credential-runtime]');
  if(runtimeNotice)api('/api/assistant/cli-install?engine=zcode',{silent:true}).then(({status})=>{
    const heading=runtimeNotice.querySelector('b'),detail=heading.nextElementSibling;
    if(status==='installed'){
      heading.textContent='平台服务器已检测到 ZCode CLI';
      detail.textContent='使用独立执行机器或 Docker 工作区时，请确认该环境也已预装。';
    }
    if(status==='missing'){
      runtimeNotice.classList.add('is-warn');
      heading.textContent='平台服务器缺少 ZCode CLI';
      detail.textContent='请管理员在任务所用环境安装官方 CLI，并将 zcode 加入 PATH。';
    }
  }).catch(()=>{});
  const secretInput=pane.querySelector('[name="secret"]');if(secretInput)secretInput.value=wizard.secret||'';
  paintCredentialWizardProbe(pane,wizard);
  if(before&&direction){body.style.height=before+'px';requestAnimationFrame(()=>{body.style.height=pane.offsetHeight+'px';setTimeout(()=>{body.style.height=''},300)})}
  scrim.querySelectorAll('.credential-dots span').forEach((dot,index)=>{dot.className=wizard.done||index+1<wizard.step?'is-done':index+1===wizard.step?'is-current':''});
  scrim.querySelector('[data-wizard-step]').textContent=wizard.done?'已完成':`${wizard.step} / 3`;
  scrim.querySelector('[data-wizard-close]').disabled=wizard.saving;
  const dialog=scrim.querySelector('.credential-dialog');
  dialog.setAttribute('aria-label',isDirectExecutorForm(wizard)?credentialAddExecutorTitle(credentialKind(wizard.kind)):lfT('添加凭证','Add credential'));
  scrim.querySelector('.credential-dialog-foot').innerHTML=credentialWizardFootHTML();
  hydrateCredentialIcons(scrim);
  if(typeof hydrateGitHubConnections==='function')hydrateGitHubConnections(pane);
  pane.querySelectorAll('[data-github-method]').forEach(button=>{button.onclick=()=>{wizard.githubMethod=button.dataset.githubMethod;paintCredentialWizard(0);focusCredentialWizard()}});
}
function refreshCredentialWizardFoot(){
  const scrim=$('#credentialWizard');if(!scrim||!credentialWizard)return;
  scrim.querySelector('.credential-dialog-foot').innerHTML=credentialWizardFootHTML();
  hydrateCredentialIcons(scrim.querySelector('.credential-dialog-foot'));
}
function focusCredentialWizard(){
  const pane=$('#credentialWizard .credential-pane:not(.is-leaving)');
  // Deferred calls must not pull focus back once the user is already in this pane, or typing lands in the wrong field.
  if(pane?.contains(document.activeElement))return;
  (pane?.querySelector('input, textarea, .credential-opt.is-selected:not(:disabled), .credential-opt:not(:disabled)')
    ||$('#credentialWizard [data-wizard-next]:not(:disabled), #credentialWizard [data-wizard-done]')
    ||$('#credentialWizard [data-wizard-close]:not(:disabled)')
    ||$('#credentialWizard .credential-dialog'))?.focus({preventScroll:true});
}
function credentialWizardFocusables(){
  const dialog=$('#credentialWizard .credential-dialog');if(!dialog)return [];
  return [...dialog.querySelectorAll('button, a[href], input, select, summary')].filter(el=>!el.matches(':disabled')&&!el.closest('.credential-pane.is-leaving, [hidden]')&&el.getClientRects().length);
}
function markCredentialGuide(index){
  const wizard=credentialWizard;if(!wizard||wizard.guide[index])return;
  wizard.guide[index]=true;
  const item=$(`#credentialWizard .credential-pane:not(.is-leaving) [data-wizard-guide="${index}"]`);if(!item)return;
  item.classList.add('is-done');
  item.querySelector('.credential-guide-no').innerHTML=credentialGlyph('check-draw',10);
  hydrateCredentialIcons(item);
}
function credentialWizardInput(event){
  const wizard=credentialWizard,input=event.target;if(!wizard||!input.name)return;
  const kind=credentialKind(wizard.kind),pane=input.closest('.credential-pane');
  if(input.name==='extra'){
    wizard.extra=input.value;
    if(kind.extra?.options)wizard.baseUrl=refreshCredentialEnvironmentLinks(pane,wizard.extra,{clearAddressOnEndpointTypeChange:true})??wizard.baseUrl;
  }
  if(input.name==='baseUrl')wizard.baseUrl=input.value;
  if(input.name==='protocol'){
    wizard.protocol=input.value;
    refreshCredentialProtocolField(pane,kind,wizard.protocol);
  }
  if(input.name==='authMode')wizard.authMode=input.value;
  if(input.name==='secret')wizard.secret=input.value;
  wizard.connection=null;
  const valid=credentialWizardValid(),hint=credentialWizardSecretHint(kind,wizard,valid);
  setCredentialHint(pane,'secret',hint.text,hint.tone);
  if(kind.extra&&!kind.extra.options){const extraError=credentialExtraError(kind,wizard.extra,wizard.protocol);setCredentialHint(pane,'extra',extraError,extraError?'err':'')}
  if(input.name==='baseUrl'||input.name==='extra'&&kind.extra?.options)setCredentialHint(pane,'baseUrl',valid.baseError,valid.baseError?'err':'');
  if(valid.ok)kind.guide.forEach((_,index)=>markCredentialGuide(index));
  const next=$('#credentialWizard [data-wizard-next]');if(next)next.disabled=!valid.ok;
  paintCredentialWizardProbe(pane,wizard);
}
function paintCredentialWizardProbe(pane,wizard){
  const button=pane?.querySelector('[data-wizard-test]');if(!button)return;
  const result=pane.querySelector('[data-wizard-test-result]'),source=pane.querySelector('[data-wizard-source]');
  const probe=wizard.connection,answer=probe?.answer;
  button.disabled=wizard.saving||!credentialWizardValid(wizard).ok||(!!probe&&!answer);
  button.textContent=probe&&!answer?lfT('测试中…','Testing…'):answer?.error?lfT('重试连接','Retry connection'):lfT('测试连接','Test connection');
  result.hidden=!probe;
  result.className='credential-vline '+(answer?.connected?(answer.error?'is-warn':'is-ok'):answer?.error?'is-err':'is-info');
  result.textContent=answer?credentialConnectionMessage(answer):probe?lfT('正在测试连接…','Testing connection…'):'';
  source.hidden=answer?.code!=='credential_rejected';
}
async function testCredentialWizardConnection(wizard,pane){
  if(wizard.saving||!credentialWizardValid(wizard).ok)return;
  const probe={};wizard.connection=probe;
  const kind=credentialKind(wizard.kind);
  paintCredentialWizardProbe(pane,wizard);
  try{
    probe.answer=await requestCredentialProbe(kind,{
      secret:wizard.secret.trim(),connectOnly:true,
      baseUrl:kind.extra?.url?wizard.extra.trim():wizard.baseUrl.trim(),
      environment:kind.extra?.options?wizard.extra:undefined,
      protocol:kind.protocol?wizard.protocol:undefined,
      authMode:kind.authMode?wizard.authMode:undefined,
    })||{};
  }catch(err){probe.answer={error:err.message}}
  if(credentialWizard!==wizard||wizard.connection!==probe)return;
  if(probe.answer?.error)probe.answer={...probe.answer,error:credentialErrorMessage(probe.answer.error,wizard.secret.trim())};
  paintCredentialWizardProbe($('#credentialWizard .credential-pane:not(.is-leaving)'),wizard);
}
function credentialWizardKeydown(event){
  if(!credentialWizard)return;
  if(event.key==='Escape'){event.preventDefault();event.stopPropagation();closeCredentialWizard();return}
  if(event.key==='Tab'){
    const items=credentialWizardFocusables(),dialog=$('#credentialWizard .credential-dialog');if(!dialog)return;
    if(!items.length){event.preventDefault();dialog.focus({preventScroll:true});return}
    const index=items.indexOf(document.activeElement);
    if(index<0||(event.shiftKey&&index===0)||(!event.shiftKey&&index===items.length-1)){event.preventDefault();items[event.shiftKey?items.length-1:0].focus({preventScroll:true})}
    return;
  }
  if(event.key==='Enter'&&!event.isComposing&&event.keyCode!==229&&event.target.matches?.('#credentialWizard .credential-pane input')){event.preventDefault();advanceCredentialWizard()}
}
function selectCredentialWizardKind(key){
  const wizard=credentialWizard;if(!wizard||wizard.kind===key)return;
  // A secret typed for one kind must never be submitted as another kind's credential.
  wizard.kind=key;wizard.secret='';wizard.guide={};wizard.error='';wizard.connection=null;
  wizard.extra=credentialWizardDefaults(credentialKind(key),credentialUser());
  wizard.baseUrl=credentialValue(credentialUser(),credentialKind(key)?.baseURL)||'';
  wizard.protocol=credentialProtocol(credentialKind(key),credentialUser());
  wizard.authMode=credentialAuthMode(credentialKind(key),credentialUser());
}
function credentialWizardClick(event){
  const wizard=credentialWizard,target=event.target;if(!wizard)return;
  if(target.closest('[data-wizard-close]'))return closeCredentialWizard();
  if(target.closest('[data-wizard-done]'))return closeCredentialWizard();
  const test=target.closest('[data-wizard-test]');if(test&&!test.disabled)return testCredentialWizardConnection(wizard,test.closest('.credential-pane'));
  const source=target.closest('[data-wizard-source]');if(source)return source.closest('.credential-pane').querySelector(wizard.baseUrl.trim()?'[name="baseUrl"]':'[name="extra"]')?.focus();
  if(target.closest('[data-wizard-choose-executor]')&&!wizard.saving){
    wizard.step=1;
    paintCredentialWizard(-1);
    setTimeout(focusCredentialWizard,220);
    return;
  }
  const eye=target.closest('[data-credential-eye]');if(eye)return toggleCredentialSecret(eye);
  const link=target.closest('[data-wizard-link]');if(link)return markCredentialGuide(Number(link.dataset.wizardLink));
  const option=target.closest('[data-wizard-kind]');
  if(option&&!option.disabled){
    selectCredentialWizardKind(option.dataset.wizardKind);
    option.parentElement.closest('.credential-pane').querySelectorAll('[data-wizard-kind]').forEach(item=>{const on=item===option;item.classList.toggle('is-selected',on);item.setAttribute('aria-checked',String(on))});
    refreshCredentialWizardFoot();
    return;
  }
  const back=target.closest('[data-wizard-back]');
  if(back&&!back.disabled){wizard.step--;wizard.error='';paintCredentialWizard(-1);setTimeout(focusCredentialWizard,220);return}
  const next=target.closest('[data-wizard-next]');if(next&&!next.disabled)advanceCredentialWizard();
}
async function advanceCredentialWizard(){
  const wizard=credentialWizard;if(!wizard||wizard.saving||wizard.done)return;
  if(wizard.step===1){
    const dialog=credentialDialog(wizard.kind);
    if(!wizard.kind||(!dialog&&credentialConfigured(credentialKind(wizard.kind),credentialUser())))return;
    if(dialog){
      closeCredentialWizard(true);
      return dialog();
    }
    wizard.step=2;paintCredentialWizard(1);setTimeout(focusCredentialWizard,220);return;
  }
  if(wizard.step===2){
    const validity=credentialWizardValid();
    if(!validity.ok){
      const pane=$('#credentialWizard .credential-pane:not(.is-leaving)');
      if(pane&&validity.siteError){pane.querySelector('[name="extra"]')?.focus();return}
      if(pane)setCredentialHint(pane,validity.baseError?'baseUrl':'secret',validity.baseError||validity.error||'请先填写密钥','err');
      return;
    }
    if(!isDirectExecutorForm(wizard)){wizard.step=3;wizard.error='';paintCredentialWizard(1);setTimeout(focusCredentialWizard,220);return}
  }
  const kind=credentialKind(wizard.kind),secret=String(wizard.secret).trim();
  wizard.saving=true;wizard.error='';paintCredentialWizard(0);focusCredentialWizard();
  try{
    if(kind.key==='gitToken'){
      const outcome=await verifyAndSaveGitToken(secret);
      if(!outcome.saved){wizard.error=credentialErrorMessage(`${gitTokenFailure(outcome.result)||'Git Token 校验未通过'}（未保存）`,secret);return}
    }else await saveCredential(kind.key,{secret,extra:wizard.extra,baseUrl:wizard.baseUrl,protocol:wizard.protocol,authMode:wizard.authMode});
    if(credentialWizard!==wizard)return;
    wizard.done=true;wizard.secret='';
    if(kind.group==='platform')renderCredentialGitGroup();else renderCredentialPanel();
    toast(kind.key==='gitToken'?'Git Token 校验通过，已保存':lfT(`${kind.name} 配置已保存`,`${kind.name} settings saved`),'ok');
  }catch(err){wizard.error=credentialErrorMessage(err.message,secret)}
  finally{
    if(credentialWizard===wizard){
      wizard.saving=false;
      if(wizard.done&&isDirectExecutorForm(wizard))closeCredentialWizard(true);
      else{paintCredentialWizard(0);focusCredentialWizard()}
    }
  }
}

// Gongfeng OAuth completes in its own tab, which broadcasts from gongfeng-oauth-done.js.
// Called once at startup; other views ignore the signal and pick up the grant on their next render.
function listenForGongfengOAuth(){
  if(typeof BroadcastChannel!=='function')return null;
  const channel=new BroadcastChannel('agentflow-gongfeng-oauth');
  channel.onmessage=event=>{
    if(event.data?.type!=='gongfeng-oauth-completed'||activeViewName()!=='settings')return;
    refreshGongfengGrant().catch(()=>{});
  };
  return channel;
}
// Patch only the Gongfeng row: re-rendering the panel would drop inputs typed into other rows.
async function refreshGongfengGrant(){
  const user=state.currentUser,panel=$('#credentialPanel');if(!user||user.isGuest||!panel)return;
  const users=await credentialRequest('/api/users',{silent:true});
  const fresh=(Array.isArray(users)?users:[]).find(u=>Number(u.id)===Number(user.id));
  if(!fresh||panel!==$('#credentialPanel')||state.currentUser?.id!==user.id)return;
  storeCredentialUser(fresh);
  state.gitTokenVerify=null;
  if(credentialWizard?.kind==='gitToken'&&(fresh.gitTokenOAuth||fresh.gitHubCredentialConfigured))closeCredentialWizard(true);
  renderCredentialGitGroup();
  notifyCredentialsChanged();
  if(!fresh.gitHubCredentialConfigured){
    if(fresh.gitTokenOAuth)toast('工蜂授权已保存','ok');
    return;
  }
  state.gitTokenAnnounceVerify=true;
  toast('工蜂授权已保存，正在校验授权有效性…');
  await refreshGitTokenStatus();
}

async function renderPersonalSettings(){
  const host=$('#personalSettingsContent');if(!host)return;
  const account=$('#personalSettingsAccount'),user=state.currentUser;
  const guest=!user||!!user.isGuest;
  if(account){
    account.hidden=guest;
    if(guest)account.replaceChildren();
    else{
      const name=user.chineseName||user.loginName||userDisplay(user);
      const login=user.loginName&&user.loginName!==name?`<small>${escapeHTML(user.loginName)}</small>`:'';
      account.innerHTML=`<span class="credential-avatar">${userAvatarHTML(user,150)}</span><div><b>${escapeHTML(name)}</b>${login}</div>`;
    }
  }
  if(!guest){
    const gongfengInURL=new URLSearchParams(location.search).get('gongfeng')==='ok';
    if(state.gongfengReturned||gongfengInURL){
      state.gongfengReturned=false;
      if(gongfengInURL)history.replaceState(null,'',location.pathname+location.hash);
      state.gitTokenVerify=null;
      state.gitTokenAnnounceVerify=true;
      toast('工蜂授权已保存，正在校验授权有效性…');
    }
  }
  if(!personalSettingsPage?.actions.current()){
    disposePersonalSettings();
    const version=personalSettingsVersion,owner=user?.id;
    const current=()=>version===personalSettingsVersion&&owner===state.currentUser?.id&&guest===(!state.currentUser||!!state.currentUser.isGuest);
    try{
      if(!personalSettingsModule){
        host.textContent=lfT('正在打开…','Opening…');
        personalSettingsPending=import('/chatbot/settings.js');
        const entry=await personalSettingsPending;
        if(!current())return;
        personalSettingsModule=entry;
      }
      const actions=personalSettingsActions(current);
      personalSettingsPage={actions,...personalSettingsModule.mount(host,personalSettingsSnapshot(actions))};
    }catch{
      if(!current())return;
      const retry=document.createElement('button');
      retry.className='button';
      retry.textContent=lfT('页面未能加载，重新打开','Unable to load this page. Reload');
      retry.onclick=()=>location.reload();
      host.replaceChildren(retry);
      return;
    }finally{if(version===personalSettingsVersion)personalSettingsPending=null}
  }else renderCredentialPanel();
  if(guest)return;
  const {current}=personalSettingsPage.actions;
  credentialRequest('/api/auth/gongfeng',{silent:true}).then(capability=>{
    if(!current())return;
    state.gongfengOAuthEnabled=!!capability?.enabled;
    document.querySelectorAll('[data-gongfeng-oauth]').forEach(el=>{el.hidden=!state.gongfengOAuthEnabled});
  }).catch(()=>{});
  if(credentialUser().gitHubCredentialConfigured&&!gitTokenVerifyFor(user))void refreshGitTokenStatus();
}
// 谁能改通用模板是平台级权限，不属于任何一个项目，也不属于个人凭据；
// 只有平台管理员能看到「平台管理」入口。
function renderPlatformNav(){
  const group=$('#platformNavGroup');if(!group)return;
  group.hidden=!isPlatformAdmin();
}
const PLATFORM_TABS=[
  {id:'accounts',zh:'成员账号',en:'Accounts'},
  {id:'admins',zh:'平台管理员',en:'Admins'},
  {id:'sharedKey',zh:'共享模型 Key',en:'Shared Model Key'},
  {id:'gitHostTrust',zh:'Git 主机信任',en:'Git Host Trust'},
  {id:'publicUrl',zh:'外部访问地址',en:'Public Address'},
];
function platformTabsHTML(active){
  return `<div class="pa-tabs-wrap platform-tabs-wrap"><div class="pa-tabs platform-tabs" id="platformTabs" role="tablist" aria-label="平台管理分区">${PLATFORM_TABS.map(t=>{
    const on=t.id===active;
    const extra=t.id==='sharedKey'?'<span class="platform-tab-state" data-platform-tab-state hidden></span>':'<span class="pa-tab-n" data-platform-tab-count hidden></span>';
    return `<button type="button" role="tab" class="pa-tab${on?' on':''}" id="platformTab-${t.id}" data-platform-tab="${t.id}" aria-controls="platformPanel-${t.id}" aria-selected="${on}" tabindex="${on?0:-1}">${lfT(t.zh,t.en)}${extra}</button>`;
  }).join('')}</div></div>`;
}
function platformTabPanel(id,active,body){
  return `<section class="platform-tab-panel" id="platformPanel-${id}" role="tabpanel" aria-labelledby="platformTab-${id}" data-platform-panel="${id}"${id===active?'':' hidden'}>${body}</section>`;
}
function setPlatformTab(host,tab){
  if(!PLATFORM_TABS.some(t=>t.id===tab))tab=PLATFORM_TABS[0].id;
  state.platformTab=tab;
  host.querySelectorAll('[data-platform-tab]').forEach(b=>{const on=b.dataset.platformTab===tab;b.classList.toggle('on',on);b.setAttribute('aria-selected',String(on));b.tabIndex=on?0:-1});
  host.querySelectorAll('[data-platform-panel]').forEach(p=>{p.hidden=p.dataset.platformPanel!==tab});
}
function bindPlatformTabs(host){
  const bar=host.querySelector('#platformTabs');if(!bar)return;
  bar.querySelectorAll('[data-platform-tab]').forEach(b=>b.onclick=()=>setPlatformTab(host,b.dataset.platformTab));
  bar.onkeydown=e=>{
    if(!['ArrowLeft','ArrowRight'].includes(e.key))return;
    const ids=PLATFORM_TABS.map(t=>t.id),i=ids.indexOf(state.platformTab),next=ids[(i+(e.key==='ArrowRight'?1:ids.length-1))%ids.length];
    setPlatformTab(host,next);bar.querySelector(`[data-platform-tab="${next}"]`)?.focus();
  };
}
function setPlatformTabCount(host,tab,n){
  const el=host.querySelector(`[data-platform-tab="${tab}"] [data-platform-tab-count]`);
  if(el){el.textContent=String(n);el.hidden=false}
}
function renderPlatformAdminPanel(){
  const host=$('#platformAdminPanel');if(!host)return;
  if(!isPlatformAdmin()){host.innerHTML='';return}
  const tab=PLATFORM_TABS.some(t=>t.id===state.platformTab)?state.platformTab:PLATFORM_TABS[0].id;
  state.platformTab=tab;
  host.innerHTML=`
    ${platformTabsHTML(tab)}
    ${platformTabPanel('accounts',tab,platformAccountsHTML())}
    ${platformTabPanel('admins',tab,`
    <div class="platform-metric-grid">
      <div class="platform-metric-card">
        <div class="platform-metric-icon blue">
          <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2"><path d="M16 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"/><circle cx="8.5" cy="7" r="4"/><polyline points="17 11 19 13 23 9"/></svg>
        </div>
        <div class="platform-metric-info">
          <span class="platform-metric-label">平台管理员</span>
          <b class="platform-metric-num" id="platformMetricTotal">--</b>
          <small>具有跨项目通用模板与角色编辑权</small>
        </div>
      </div>
      <div class="platform-metric-card">
        <div class="platform-metric-icon amber">
          <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="11" width="18" height="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>
        </div>
        <div class="platform-metric-info">
          <span class="platform-metric-label">系统内置</span>
          <b class="platform-metric-num" id="platformMetricLocked">--</b>
          <small>系统初始预设名单，不可撤销</small>
        </div>
      </div>
      <div class="platform-metric-card">
        <div class="platform-metric-icon purple">
          <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2"><path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M23 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/></svg>
        </div>
        <div class="platform-metric-info">
          <span class="platform-metric-label">界面授权</span>
          <b class="platform-metric-num" id="platformMetricGranted">--</b>
          <small>控制台动态授予，可随时撤销</small>
        </div>
      </div>
      <div class="platform-metric-card">
        <div class="platform-metric-icon green">
          <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
        </div>
        <div class="platform-metric-info">
          <span class="platform-metric-label">生效范围</span>
          <b class="platform-metric-num">全平台通用</b>
          <small>通用模板 · 共享角色 · 门禁规范</small>
        </div>
      </div>
    </div>

    <div class="platform-admin-layout">
      <div class="platform-admin-main-card">
        <div class="platform-admin-head">
          <div class="platform-admin-head-meta">
            <h2>谁可以改通用模板</h2>
            <p>平台管理员能直接编辑通用模板和它打包的角色，改完所有项目下次运行生效。系统内置名单不能在这里撤销。</p>
          </div>
          <span class="platform-admin-count-pill" id="platformAdminCountBadge">-- 位管理员</span>
        </div>

        <div class="platform-add-box">
          <form id="platformAdminForm" class="platform-admin-form">
            <div class="platform-input-wrap">
              <span class="platform-input-icon">
                <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/></svg>
              </span>
              <input name="loginName" placeholder="输入用户名，如 alice" autocomplete="off">
            </div>
            <button class="button primary platform-add-btn" type="submit">添加管理员</button>
          </form>
          <div class="platform-add-hint">
            <svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>
            <span>授权后用户将获得全平台通用 LOOP 模板及公共角色的修改与发布权限，请谨慎授予。</span>
          </div>
        </div>

        <div class="platform-list-toolbar">
          <div class="platform-search-wrap">
            <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>
            <input id="platformAdminSearch" placeholder="搜索姓名或用户名..." autocomplete="off">
          </div>
          <div class="platform-filter-tabs" id="platformFilterTabs">
            <button type="button" class="platform-filter-btn active" data-source-filter="all">全部</button>
            <button type="button" class="platform-filter-btn" data-source-filter="builtin">内置</button>
            <button type="button" class="platform-filter-btn" data-source-filter="granted">已授权</button>
          </div>
        </div>

        <div id="platformAdminList" class="platform-admin-list"></div>
      </div>

      <div class="platform-admin-side">
        <div class="platform-side-card">
          <div class="platform-side-head">
            <span class="platform-side-icon blue">
              <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>
            </span>
            <h3>权限与安全规则</h3>
          </div>
          <ul class="platform-side-list">
            <li>
              <b>通用 LOOP 模板全局编辑</b>
              <p>通用模板面向全平台所有项目共享，由平台管理员统一定义并维护，修改后各项目下次运行即刻生效。</p>
            </li>
            <li>
              <b>公共角色与通用门禁下发</b>
              <p>通用模板中引用的 Agent 角色、执行门禁由平台统一调优升级，项目内默认只读，保障基准质量。</p>
            </li>
            <li>
              <b>系统固化名单安全保护</b>
              <p>系统内置名单具备最高防锁死安全防护，无法通过页面撤销，确保生产管理连续性。</p>
            </li>
          </ul>
        </div>

        <div class="platform-side-card">
          <div class="platform-side-head">
            <span class="platform-side-icon green">
              <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><polygon points="12 2 2 7 12 12 22 7 12 2"/><polyline points="2 17 12 22 22 17"/><polyline points="2 12 12 17 22 12"/></svg>
            </span>
            <h3>通用模板与资产管理</h3>
          </div>
          <p class="platform-side-desc">平台管理员在流程设计或角色定义中维护通用模板后，所有关联项目将在下次运行自动应用最新版本。</p>
          <div class="platform-side-quick-links">
            <button type="button" class="button ghost small platform-quick-link-btn" data-platform-nav="sops">查看 LOOP 流程 ↗</button>
            <button type="button" class="button ghost small platform-quick-link-btn" data-platform-nav="agents">查看角色定义 ↗</button>
          </div>
          <div class="platform-audit-note">
            <svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/></svg>
            <span>管理员授予与撤销操作均实时生效，变更将记录平台审计。</span>
          </div>
        </div>
      </div>
    </div>
    `)}
    ${platformTabPanel('sharedKey',tab,platformSharedKeyHTML())}
    ${platformTabPanel('gitHostTrust',tab,platformSSHHostTrustHTML()+platformHTTPSHostTrustHTML()+platformHTTPHostTrustHTML())}
    ${platformTabPanel('publicUrl',tab,platformPublicURLHTML())}
  `;
  bindPlatformTabs(host);
  loadPlatformAccounts(host);
  loadPlatformSharedKey(host);
  loadPlatformSSHHosts(host);
  loadPlatformHTTPSHosts(host);
  loadPlatformPublicURL(host);
  loadPlatformHTTPHosts(host);
  loadPlatformAdmins(host);
}

// 平台管理 → 成员账号 / 平台共享 CodeBuddy Key.
const PLATFORM_ACCOUNT_PASSWORD_MIN=6;
function platformRandomPassword(){
  const alphabet='ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789';
  const bytes=new Uint32Array(14);window.crypto.getRandomValues(bytes);
  return Array.from(bytes,b=>alphabet[b%alphabet.length]).join('');
}
function sharedModelLabel(id){return id==='deepseek-v4.1-flash'?'Deepseek-V4.1-Flash':String(id||'')}
// The models users without their own CodeBuddy key may use, as announced by bootstrap.
function sharedModelSummary(){
  const models=Array.isArray(state.data?.sponsoredModels)&&state.data.sponsoredModels.length?state.data.sponsoredModels:(state.data?.sponsoredModel?[state.data.sponsoredModel]:[]);
  return models.map(sharedModelLabel).join('、');
}
const PLATFORM_ICON_USER='<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/></svg>';
const PLATFORM_ICON_LOCK='<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="11" width="18" height="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>';
const PLATFORM_ICON_SEARCH='<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>';
function platformAccountsHTML(){
  return `
    <section class="platform-admin-main-card" id="platformAccountsCard">
      <div class="platform-admin-head">
        <div class="platform-admin-head-meta">
          <h2>给同事开账号</h2>
          <p data-account-intro>填好用户名和初始密码，点创建，再把登录信息发给同事。同事忘记密码时可以在下面重置。</p>
        </div>
        <span class="platform-admin-count-pill" id="platformAccountCountBadge">${lfT('-- 个账号','-- accounts')}</span>
      </div>
      <div class="platform-account-create">
        <form id="platformAccountForm" class="platform-account-form" autocomplete="off">
          <div class="platform-input-wrap"><span class="platform-input-icon">${PLATFORM_ICON_USER}</span><input name="loginName" placeholder="用户名，如 alice" aria-label="用户名" maxlength="64" autocomplete="off" spellcheck="false"></div>
          <div class="platform-input-wrap"><span class="platform-input-icon">${PLATFORM_ICON_LOCK}</span><input name="password" placeholder="初始密码，至少 6 位" aria-label="初始密码" maxlength="72" autocomplete="new-password" spellcheck="false"><button type="button" class="button ghost small" data-account-generate>随机生成</button></div>
          <label class="platform-check"><input type="checkbox" name="admin"><span>同时设为平台管理员</span></label>
          <button class="button primary platform-add-btn" type="submit">创建账号</button>
        </form>
        <div class="platform-account-created" data-account-created hidden></div>
      </div>
      <div class="platform-list-toolbar">
        <div class="platform-search-wrap platform-account-search">${PLATFORM_ICON_SEARCH}<input data-account-search placeholder="搜索用户名..." autocomplete="off"></div>
      </div>
      <div id="platformAccountList" class="platform-admin-list platform-account-list"></div>
    </section>`;
}
// The CLIs whose API Key the platform may share. Order matches
// domain.SharedModelProviders.
const SHARED_KEY_PROVIDERS=[
  {id:'codebuddy',label:'CodeBuddy',keyPlaceholder:['ck_ 开头的 CodeBuddy API Key','CodeBuddy API Key starting with ck_']},
  {id:'codex',label:'Codex',keyPlaceholder:['Codex API Key，例如 sk-…','Codex API Key, e.g. sk-…'],baseURLPlaceholder:['留空用官方地址；自建网关如 https://gateway.example.com/v1','Empty keeps the official endpoint; a self-hosted gateway like https://gateway.example.com/v1']},
  {id:'claude-code',label:'Claude Code',keyPlaceholder:['Claude Code API Key','Claude Code API Key'],baseURLPlaceholder:['留空用官方地址；自建网关如 https://gateway.example.com','Empty keeps the official endpoint; a self-hosted gateway like https://gateway.example.com']},
];
function sharedProviderMeta(id){return SHARED_KEY_PROVIDERS.find(p=>p.id===id)||SHARED_KEY_PROVIDERS[0]}
function platformSharedKeyHTML(){
  const envOptions=CODEBUDDY_ENVIRONMENTS.filter(env=>!env.enterprise).map(env=>`<option value="${escapeHTML(env.value)}">${escapeHTML(codeBuddyEnvironmentLabel(env))}</option>`).join('');
  const providers=SHARED_KEY_PROVIDERS.map(p=>`<button type="button" role="tab" class="platform-filter-btn${p.id==='codebuddy'?' active':''}" data-shared-provider="${p.id}" aria-selected="${p.id==='codebuddy'}">${escapeHTML(p.label)}<span class="platform-provider-state" data-shared-provider-state="${p.id}" hidden></span></button>`).join('');
  return `
    <section class="platform-admin-main-card" id="platformSharedKeyCard">
      <div class="platform-admin-head">
        <div class="platform-admin-head-meta">
          <h2>给没配 Key 的成员用</h2>
          <p>成员没配自己的 API Key 时，对话和 LOOP 会用这里对应 CLI 的共享 Key，并且只能用下面勾选的模型。成员配了自己的 Key 就用自己的，不受限制。</p>
        </div>
        <span class="platform-admin-count-pill platform-status-pill" data-shared-key-badge>${lfT('加载中','Loading')}</span>
      </div>
      <div class="platform-filter-tabs platform-shared-key-providers" id="platformSharedKeyProviders" role="tablist" aria-label="共享 Key 对应的 CLI">${providers}</div>
      <form id="platformSharedKeyForm" class="platform-shared-key-form" autocomplete="off">
        <div class="platform-shared-key-grid">
          <div class="platform-shared-key-col">
            <label class="platform-field" data-shared-env-field><span>网络环境</span><select name="internetEnvironment">${envOptions}</select></label>
            <label class="platform-field" data-shared-baseurl-field hidden><span>Base URL</span><input name="baseUrl" autocomplete="off" spellcheck="false" placeholder="留空用官方地址"></label>
            <div class="platform-field-group">
              <label class="platform-field"><span>API Key</span><input name="apiKey" type="password" autocomplete="new-password" spellcheck="false" placeholder="ck_ 开头的 CodeBuddy API Key"></label>
              <a class="platform-shared-key-link" data-shared-key-link target="_blank" rel="noopener noreferrer"></a>
            </div>
            <div class="platform-note is-warn" data-shared-key-warning hidden></div>
            <label class="platform-field"><span>默认模型</span><select name="defaultModel"></select><small class="platform-field-hint">没指定模型时用它；LOOP 角色的模型不在允许范围内时也改用它。</small></label>
          </div>
          <div class="platform-shared-key-col">
            <div class="platform-field">
              <div class="platform-field-head"><span>允许使用的模型</span><small data-shared-models-count></small></div>
              <div class="platform-model-list" data-shared-models><p class="prop-hint">正在读取可用模型…</p></div>
              <button type="button" class="button ghost small platform-shared-key-probe" data-shared-probe hidden>${lfT('获取可用模型','Fetch models')}</button>
            </div>
            <label class="platform-field"><span>列表里没有的模型</span><input name="extraModels" placeholder="模型 ID，多个用逗号分隔" autocomplete="off" spellcheck="false"></label>
          </div>
        </div>
        <div class="platform-shared-key-footer">
          <p class="platform-add-hint" data-shared-key-meta></p>
          <div class="platform-shared-key-actions">
            <button class="button ghost danger" type="button" data-shared-key-clear hidden>停用共享 Key</button>
            <button class="button primary" type="submit">保存</button>
          </div>
        </div>
      </form>
    </section>`;
}
function platformAccountCreatedHTML(action,login,password){
  const who=`<b data-i18n-skip>${escapeHTML(login)}</b>`,secret=`<code>${escapeHTML(password)}</code>`;
  const text=action==='reset'
    ?lfT(`已重置账号 ${who}，新密码 ${secret}。密码只显示这一次，请现在发给对方。`,`Password of ${who} reset to ${secret}. It is shown only once; send it now.`)
    :lfT(`已创建账号 ${who}，初始密码 ${secret}。密码只显示这一次，请现在发给对方。`,`Created ${who} with the initial password ${secret}. It is shown only once; send it now.`);
  return `<div class="platform-note is-ok"><span>${text}</span><button type="button" class="button ghost small" data-copy-login>复制登录信息</button></div>`;
}
const platformPasswordTooShort=()=>lfT(`密码至少 ${PLATFORM_ACCOUNT_PASSWORD_MIN} 位`,`The password needs at least ${PLATFORM_ACCOUNT_PASSWORD_MIN} characters`);
async function loadPlatformAccounts(host){
  const card=host.querySelector('#platformAccountsCard');if(!card)return;
  const list=card.querySelector('#platformAccountList'),form=card.querySelector('#platformAccountForm'),created=card.querySelector('[data-account-created]'),search=card.querySelector('[data-account-search]');
  let accounts=[],query='',resetting=null;
  const platformAccountDisabledTitle=a=>{const at=a.disabledAt?new Date(a.disabledAt):null,when=at&&!isNaN(at)?at.toLocaleString():'';return lfT(`${when?when+' ':''}${a.disabledBy?'由 '+a.disabledBy+' ':''}停用，不能登录`,`Disabled${when?' on '+when:''}${a.disabledBy?' by '+a.disabledBy:''}; cannot sign in`)};
  const showCreated=(action,login,password)=>{
    created.innerHTML=platformAccountCreatedHTML(action,login,password);created.hidden=false;
    created.querySelector('[data-copy-login]').onclick=()=>copyText(lfT(`登录地址：${location.origin}\n用户名：${login}\n密码：${password}`,`Sign in at: ${location.origin}\nLogin: ${login}\nPassword: ${password}`),'已复制登录信息');
  };
  const render=()=>{
    const n=accounts.length,badge=card.querySelector('#platformAccountCountBadge');if(badge)badge.textContent=lfT(`共 ${n} 个账号`,`${n} account${n===1?'':'s'}`);
    setPlatformTabCount(host,'accounts',n);
    const q=query.toLowerCase();
    const rows=accounts.filter(a=>!q||String(a.loginName||'').toLowerCase().includes(q)||String(a.chineseName||'').toLowerCase().includes(q));
    if(!rows.length){list.innerHTML=`<div class="platform-empty-state"><b>${accounts.length?'没有匹配的账号':'还没有账号'}</b></div>`;return}
    list.innerHTML=rows.map(a=>{
      const name=a.chineseName&&a.chineseName.toLowerCase()!==String(a.loginName).toLowerCase()?`${a.loginName}(${a.chineseName})`:a.loginName;
      const badges=[a.disabled?`<span class="platform-source-badge source-disabled" title="${escapeHTML(platformAccountDisabledTitle(a))}">已停用</span>`:'',a.admin?'<span class="platform-source-badge source-builtin">平台管理员</span>':'',a.password?'<span class="platform-source-badge source-default">用户名密码</span>':'<span class="platform-source-badge source-default">GitHub / 网关登录</span>'].join('');
      const editing=resetting===a.userId&&!a.disabled;
      const self=state.currentUser&&(Number(state.currentUser.id)===Number(a.userId)||state.currentUser.loginName===a.loginName);
      const toggle=a.disabled?`<button type="button" class="button ghost small" data-enable-account="${Number(a.userId)}">启用</button>`
        :self?'':`<button type="button" class="button danger-outline small" data-disable-account="${Number(a.userId)}">停用</button>`;
      return `<div class="platform-admin-row platform-account-row${a.disabled?' is-disabled':''}" data-account-row="${Number(a.userId)}">
        <div class="platform-admin-user">
          <div class="platform-admin-avatar">${userAvatarHTML(a.loginName,100)}</div>
          <div class="platform-admin-info"><span class="platform-admin-name" data-i18n-skip>${escapeHTML(name)}</span><div class="platform-admin-meta">${badges}</div></div>
        </div>
        <div class="platform-admin-actions">${a.disabled?'':a.password?(editing?`<form class="platform-account-reset" data-reset-form="${Number(a.userId)}"><input name="password" placeholder="新密码，至少 6 位" aria-label="新密码" maxlength="72" autocomplete="new-password" spellcheck="false"><button type="button" class="button ghost small" data-reset-generate>随机</button><button type="submit" class="button primary small">确认重置</button><button type="button" class="button ghost small" data-reset-cancel>取消</button></form>`:`<button type="button" class="button ghost small" data-reset-account="${Number(a.userId)}">重置密码</button>`):'<span class="platform-locked-tag" title="通过 GitHub 或网关登录的账号没有平台密码">无平台密码</span>'}${editing?'':toggle}</div>
      </div>`;
    }).join('');
    list.querySelectorAll('[data-reset-account]').forEach(btn=>btn.onclick=()=>{resetting=Number(btn.dataset.resetAccount);render();list.querySelector('[data-reset-form] input')?.focus()});
    list.querySelectorAll('[data-disable-account],[data-enable-account]').forEach(btn=>btn.onclick=()=>setDisabled(Number(btn.dataset.disableAccount||btn.dataset.enableAccount),!!btn.dataset.disableAccount,btn));
    const resetForm=list.querySelector('[data-reset-form]');
    if(resetForm){
      resetForm.querySelector('[data-reset-cancel]').onclick=()=>{resetting=null;render()};
      resetForm.querySelector('[data-reset-generate]').onclick=()=>{resetForm.elements.password.value=platformRandomPassword()};
      resetForm.onsubmit=async e=>{
        e.preventDefault();
        const password=resetForm.elements.password.value;
        if(password.length<PLATFORM_ACCOUNT_PASSWORD_MIN)return toast(platformPasswordTooShort(),'err');
        const account=accounts.find(a=>a.userId===resetting);
        resetForm.querySelectorAll('button').forEach(b=>b.disabled=true);
        try{
          await api(`/api/platform/accounts/${encodeURIComponent(resetting)}/password`,{method:'PUT',body:JSON.stringify({password})});
          resetting=null;render();showCreated('reset',account?.loginName||'',password);toast('密码已重置','ok');
        }catch(err){toast(err.message,'err');resetForm.querySelectorAll('button').forEach(b=>b.disabled=false)}
      };
    }
  };
  // 停用 ends the account's sessions and API tokens at once and blocks sign-in;
  // nothing is deleted, and 启用 restores access with the same password.
  const setDisabled=async(id,disabled,btn)=>{
    const account=accounts.find(a=>a.userId===id);if(!account)return;
    const login=account.loginName||'';
    if(disabled&&!await afConfirm({danger:true,title:lfT(`停用账号 ${login}`,`Disable ${login}`),
      message:lfT(`停用后 ${login} 立即退出所有已登录的页面，API Token 同时失效，也不能再登录。账号下的项目、需求、对话和凭据都会保留，之后可以随时启用。`,`${login} is signed out of every page at once, their API tokens stop working, and they can no longer sign in. Their projects, requirements, conversations and credentials are kept, and you can enable the account again at any time.`),
      confirmText:lfT('停用账号','Disable account'),cancelText:lfT('取消','Cancel')}))return;
    if(btn)btn.disabled=true;
    try{
      const saved=await api(`/api/platform/accounts/${encodeURIComponent(id)}/disabled`,{method:'PUT',body:JSON.stringify({disabled})});
      accounts=accounts.map(a=>a.userId===id?{...a,...saved}:a);
      if(resetting===id)resetting=null;
      render();toast(disabled?lfT(`已停用 ${login}`,`${login} disabled`):lfT(`已启用 ${login}`,`${login} enabled`),'ok');
    }catch(err){toast(err.message,'err');if(btn)btn.disabled=false}
  };
  const load=async()=>{
    try{
      const result=await api('/api/platform/accounts');
      accounts=Array.isArray(result?.accounts)?result.accounts:[];
      const intro=card.querySelector('[data-account-intro]');
      if(intro)intro.textContent=result?.signupEnabled
        ?'登录页目前允许自助注册。也可以在这里直接创建账号，再把登录信息发给同事；同事忘记密码时可以在下面重置，离职后可以停用账号。'
        :'登录页的自助注册已关闭，同事的账号要在这里创建：填好用户名和初始密码，点创建，再把登录信息发给对方。忘记密码时可以在下面重置，离职后可以停用账号。';
      render();
    }catch(e){list.innerHTML=`<p class="prop-hint">${escapeHTML(e.message||'加载账号失败')}</p>`}
  };
  if(search)search.oninput=()=>{query=search.value.trim();render()};
  form.querySelector('[data-account-generate]').onclick=()=>{form.elements.password.value=platformRandomPassword()};
  form.onsubmit=async e=>{
    e.preventDefault();
    const loginName=form.elements.loginName.value.trim(),password=form.elements.password.value,admin=form.elements.admin.checked;
    if(!/^[A-Za-z0-9][A-Za-z0-9_.-]{1,63}$/.test(loginName))return toast('用户名需 2–64 位，以字母或数字开头，只能包含字母、数字、_ . -','err');
    if(password.length<PLATFORM_ACCOUNT_PASSWORD_MIN)return toast(platformPasswordTooShort(),'err');
    const submit=form.querySelector('button[type="submit"]');if(submit)submit.disabled=true;
    try{
      const account=await api('/api/platform/accounts',{method:'POST',body:JSON.stringify({loginName,password,admin})});
      form.reset();
      accounts=[...accounts.filter(a=>a.userId!==account?.userId),account].filter(Boolean);
      render();showCreated('create',loginName,password);toast('账号已创建','ok');
      if(admin)loadPlatformAdmins(host);
    }catch(err){toast(err.message,'err')}
    finally{if(submit)submit.disabled=false}
  };
  await load();
}
async function loadPlatformSharedKey(host){
  const card=host.querySelector('#platformSharedKeyCard');if(!card)return;
  const form=card.querySelector('#platformSharedKeyForm');
  const env=form.elements.internetEnvironment,key=form.elements.apiKey,baseURL=form.elements.baseUrl,extra=form.elements.extraModels,defaultSelect=form.elements.defaultModel;
  const modelsHost=card.querySelector('[data-shared-models]'),badge=card.querySelector('[data-shared-key-badge]'),meta=card.querySelector('[data-shared-key-meta]');
  const link=card.querySelector('[data-shared-key-link]'),warning=card.querySelector('[data-shared-key-warning]'),clear=card.querySelector('[data-shared-key-clear]');
  const envField=card.querySelector('[data-shared-env-field]'),baseURLField=card.querySelector('[data-shared-baseurl-field]'),probe=card.querySelector('[data-shared-probe]');
  const modelCount=card.querySelector('[data-shared-models-count]'),tabState=host.querySelector('[data-platform-tab-state]');
  const statuses={};
  let provider='codebuddy',status=null,catalog=[],selected=[];
  const labelOf=id=>sharedProviderMeta(id).label;
  const endpoint=id=>`/api/platform/model-keys/${encodeURIComponent(id)}`;
  const extraIDs=()=>String(extra.value||'').split(/[,，\s]+/).map(s=>s.trim()).filter(Boolean);
  const chosen=()=>{const all=[...selected];for(const id of extraIDs())if(!all.includes(id))all.push(id);return all};
  const renderDefault=()=>{
    const models=chosen(),current=defaultSelect.value;
    if(modelCount)modelCount.textContent=models.length?lfT(`已选 ${models.length} 个`,`${models.length} selected`):'';
    defaultSelect.innerHTML=models.length?models.map(id=>`<option value="${escapeHTML(id)}">${escapeHTML(sharedModelLabel(id))}</option>`).join(''):`<option value="">${lfT('请先勾选模型','Pick a model first')}</option>`;
    defaultSelect.value=models.includes(current)?current:(models[0]||'');
  };
  const renderModels=()=>{
    const listed=catalog.filter(m=>m&&m.id&&m.id!=='default');
    const ids=new Set(listed.map(m=>m.id));
    for(const id of selected)if(!ids.has(id)){listed.push({id,name:id});ids.add(id)}
    const empty=provider==='codebuddy'
      ?lfT('这个网络环境暂时没有读到模型列表，可以在下面直接填模型 ID。','No models read for this network environment yet; type model IDs below.')
      :lfT('还没有读到模型，可以点「获取可用模型」或直接填模型 ID。','No models read yet; fetch them or type model IDs below.');
    modelsHost.innerHTML=listed.length?listed.map(m=>`<label class="platform-check platform-model-option"><input type="checkbox" value="${escapeHTML(m.id)}"${selected.includes(m.id)?' checked':''}><span>${escapeHTML(m.name&&m.name!==m.id?`${m.name}（${m.id}）`:sharedModelLabel(m.id))}</span>${m.credits?`<small>${escapeHTML(m.credits)}</small>`:''}</label>`).join(''):`<p class="prop-hint">${escapeHTML(empty)}</p>`;
    modelsHost.querySelectorAll('input[type="checkbox"]').forEach(box=>box.onchange=()=>{
      selected=box.checked?[...selected.filter(id=>id!==box.value),box.value]:selected.filter(id=>id!==box.value);
      renderDefault();
    });
    renderDefault();
  };
  const renderLink=()=>{link.href=codeBuddyKeyURL(env.value);link.textContent=`${codeBuddyKeyLinkLabel(env.value)} ↗`};
  const renderTabs=()=>{
    card.querySelectorAll('[data-shared-provider]').forEach(btn=>{
      const on=btn.dataset.sharedProvider===provider;
      btn.classList.toggle('active',on);btn.setAttribute('aria-selected',String(on));
      const state=btn.querySelector('[data-shared-provider-state]');
      if(state){const configured=!!statuses[btn.dataset.sharedProvider]?.configured;state.hidden=!configured;state.className='platform-provider-state'+(configured?' is-on':'');state.title=configured?lfT('已配置','Configured'):''}
    });
    const anyConfigured=SHARED_KEY_PROVIDERS.some(p=>statuses[p.id]?.configured);
    const legacy=!!statuses.codebuddy?.legacySponsor;
    const tone=anyConfigured?'on':legacy?'legacy':'off';
    if(tabState){tabState.className=`platform-tab-state is-${tone}`;tabState.title=anyConfigured?lfT('已启用','Enabled'):lfT('未启用','Not enabled');tabState.hidden=false}
  };
  const renderStatus=()=>{
    const active=status||{},on=!!active.configured,legacy=!!active.legacySponsor;
    const tone=on?'on':legacy?'legacy':'off';
    badge.textContent=on?lfT('已启用','Enabled'):legacy?lfT('使用旧配置','Legacy config'):lfT('未启用','Not enabled');
    badge.classList.remove('is-on','is-legacy','is-off');badge.classList.add(`is-${tone}`);
    const parts=[];
    if(on){
      const n=(active.models||[]).length,first=sharedModelLabel(active.models?.[0]),by=active.updatedBy||'';
      const where=provider==='codebuddy'
        ?(CODEBUDDY_ENVIRONMENTS.find(e=>e.value===(active.internetEnvironment||''))||CODEBUDDY_ENVIRONMENTS[0]).label
        :(active.baseUrl||lfT('官方地址','official endpoint'));
      parts.push(lfT(`当前：${where}，${n} 个模型，默认 ${first}${by?`，${by} 最后修改`:''}。`,`Current: ${where}, ${n} model${n===1?'':'s'}, default ${first}${by?`, last changed by ${by}`:''}.`));
    }else{
      parts.push(lfT(`还没有配置 ${labelOf(provider)} 的共享 Key，没配 Key 的成员需要先配自己的 Key 才能用 ${labelOf(provider)} 对话和跑 LOOP。`,`No shared ${labelOf(provider)} key yet; members without their own key must add one before chatting or running LOOPs on ${labelOf(provider)}.`));
    }
    if(provider==='codebuddy'&&legacy){
      const sponsor=active.legacySponsor;
      parts.push(on
        ?lfT(`配置后不再使用环境变量 AGENTFLOW_ASSISTANT_SPONSOR_LOGIN 指定的账号 ${sponsor} 的 Key。`,`The key of ${sponsor} (AGENTFLOW_ASSISTANT_SPONSOR_LOGIN) is no longer used.`)
        :lfT(`现在沿用环境变量 AGENTFLOW_ASSISTANT_SPONSOR_LOGIN 指定的账号 ${sponsor} 的 Key，只能用 ${sharedModelLabel(active.legacySponsorModel)}。`,`For now the key of ${sponsor} (AGENTFLOW_ASSISTANT_SPONSOR_LOGIN) is shared, limited to ${sharedModelLabel(active.legacySponsorModel)}.`));
    }
    meta.textContent=parts.join(lfT('',' '));
  };
  const renderFields=()=>{
    const info=sharedProviderMeta(provider),codeBuddy=provider==='codebuddy',on=!!status?.configured;
    envField.hidden=!codeBuddy;baseURLField.hidden=codeBuddy;probe.hidden=codeBuddy;link.hidden=!codeBuddy;
    if(codeBuddy){renderLink();env.value=status?.internetEnvironment||''}
    else{baseURL.value=status?.baseUrl||'';baseURL.placeholder=lfT(...info.baseURLPlaceholder)}
    key.placeholder=on?(codeBuddy?lfT('已配置，留空保持不变','Configured; leave blank to keep'):lfT('已配置，留空保持不变；改 Base URL 时需重新填写','Configured; leave blank to keep. Re-enter it when changing the Base URL')):lfT(...info.keyPlaceholder);
    clear.hidden=!on;
  };
  const syncBootstrap=()=>{
    if(!state.data)return;
    const cb=statuses.codebuddy;
    const models=cb?.configured?(cb.models||[]):(cb?.legacySponsor?[cb.legacySponsorModel]:[]);
    state.data.sponsoredModels=models;state.data.sponsoredModel=models[0]||'';
  };
  // Tab clicks and environment changes can overlap; only the latest request
  // may fill the form, or a slow reply would show (and save) another CLI's
  // models and Base URL under the current tab.
  let loadSeq=0,loading=false;
  const loadProvider=async(id,{keepSelection=false}={})=>{
    const seq=++loadSeq;loading=true;
    const query=id==='codebuddy'&&env.value!==undefined&&card.dataset.sharedLoaded==='1'?`?environment=${encodeURIComponent(env.value)}`:'';
    const stale=()=>seq!==loadSeq||id!==provider;
    let result;
    // A stale request's failure must not clear the tab a later request filled.
    try{result=await api(endpoint(id)+query)}
    catch(e){if(stale()){renderTabs();return null}throw e}
    finally{if(seq===loadSeq)loading=false}
    statuses[id]=result;
    if(stale()){renderTabs();return null}
    status=result;catalog=Array.isArray(result?.catalog)?result.catalog:[];
    if(!keepSelection){
      selected=result?.configured?[...(result.models||[])]:(id==='codebuddy'&&result?.legacySponsorModel?[result.legacySponsorModel]:[]);
      key.value='';extra.value='';warning.hidden=true;
    }
    return result;
  };
  try{
    const list=await api('/api/platform/model-keys');
    for(const item of (Array.isArray(list?.keys)?list.keys:[]))if(item?.provider)statuses[item.provider]=item;
    await loadProvider(provider);
    card.dataset.sharedLoaded='1';
    renderTabs();renderFields();renderStatus();renderModels();
  }catch(e){
    badge.textContent=lfT('加载失败','Load failed');modelsHost.innerHTML=`<p class="prop-hint">${escapeHTML(e.message||'加载共享 Key 失败')}</p>`;
    return;
  }
  card.querySelectorAll('[data-shared-provider]').forEach(btn=>btn.onclick=async()=>{
    if(provider===btn.dataset.sharedProvider)return;
    const id=provider=btn.dataset.sharedProvider;
    status=statuses[id]||null;catalog=[];selected=[];key.value='';extra.value='';warning.hidden=true;
    renderTabs();renderFields();renderStatus();
    modelsHost.innerHTML='<p class="prop-hint">正在读取可用模型…</p>';
    let result;
    try{result=await loadProvider(id)}catch(e){if(id!==provider)return;status=null;catalog=[];toast(e.message,'err')}
    if(result===null)return;
    renderTabs();renderFields();renderStatus();renderModels();
  });
  env.onchange=async()=>{
    if(provider!=='codebuddy')return;
    renderLink();
    modelsHost.innerHTML='<p class="prop-hint">正在读取可用模型…</p>';
    let result;
    try{result=await loadProvider('codebuddy',{keepSelection:true})}catch(e){if(provider!=='codebuddy')return;catalog=[]}
    if(result===null)return;
    renderStatus();renderModels();
  };
  // Save, stop and probe reply after the request; the tab may have changed
  // meanwhile, so each writes back only to the CLI it was sent for.
  probe.onclick=async()=>{
    const id=provider;
    probe.disabled=true;
    try{
      const result=await api(`${endpoint(id)}/probe`,{method:'POST',body:JSON.stringify({apiKey:key.value.trim(),baseUrl:baseURL.value.trim()})});
      if(id!==provider)return;
      if(result?.error){toast(result.error,'err');return}
      const ids=(result?.models||[]).map(m=>String(m?.id||'')).filter(Boolean);
      if(!ids.length){toast('没有读到模型，可以手动填写模型 ID','err');return}
      const listed=ids.map(id=>({id,name:(result.models.find(m=>m?.id===id)?.name)||id}));
      catalog=[...listed,...catalog.filter(m=>m&&m.id&&!ids.includes(m.id))];
      renderModels();
      toast(lfT(`读到 ${ids.length} 个模型`,`${ids.length} models fetched`),'ok');
    }catch(err){toast(err.message,'err')}
    finally{probe.disabled=false}
  };
  extra.oninput=renderDefault;
  key.oninput=()=>{const text=credentialSecretWarning(credentialKind(provider==='codex'?'codexApiKey':provider==='claude-code'?'claudeCodeApiKey':'codeBuddyApiKey'),key.value);warning.textContent=text;warning.hidden=!text};
  form.onsubmit=async e=>{
    e.preventDefault();
    if(loading)return toast(lfT('正在读取当前 CLI 的配置，请稍候再保存','Still loading this CLI; save again in a moment'),'err');
    const id=provider,models=chosen();
    if(!models.length)return toast('请至少勾选一个允许使用的模型','err');
    if(!status?.configured&&!key.value.trim())return toast(`请填写 ${labelOf(id)} API Key`,'err');
    const first=defaultSelect.value&&models.includes(defaultSelect.value)?defaultSelect.value:models[0];
    const ordered=[first,...models.filter(m=>m!==first)];
    const body={apiKey:key.value.trim(),models:ordered};
    if(id==='codebuddy')body.internetEnvironment=env.value;else body.baseUrl=baseURL.value.trim();
    const submit=form.querySelector('button[type="submit"]');if(submit)submit.disabled=true;
    try{
      const result=await api(endpoint(id),{method:'PUT',body:JSON.stringify(body)});
      statuses[id]=result;
      if(id!==provider){renderTabs();syncBootstrap();toast(lfT(`${labelOf(id)} 的共享 Key 已保存`,`Shared ${labelOf(id)} key saved`),'ok');return}
      status=result;
      key.value='';warning.hidden=true;extra.value='';selected=[...(status.models||ordered)];
      renderTabs();renderFields();renderStatus();renderModels();syncBootstrap();toast('共享 Key 已保存','ok');
    }catch(err){toast(err.message,'err')}
    finally{if(submit)submit.disabled=false}
  };
  clear.onclick=async()=>{
    const id=provider,label=labelOf(id);
    if(!await afConfirm({title:'停用共享 Key',message:`停用后，没配自己 Key 的成员将不能再用 ${label} 的共享 Key 对话和跑 LOOP。确定停用？`,danger:true,confirmText:'停用'}))return;
    try{
      const result=await api(endpoint(id),{method:'DELETE'});
      statuses[id]=result;
      if(id!==provider){renderTabs();syncBootstrap();toast(lfT(`${label} 的共享 Key 已停用`,`Shared ${label} key stopped`),'ok');return}
      status=result;selected=[];
      renderTabs();renderFields();renderStatus();renderModels();syncBootstrap();toast('共享 Key 已停用','ok');
    }catch(err){toast(err.message,'err')}
  };
}
async function loadPlatformAdmins(host){
  const list=host.querySelector('#platformAdminList');
  const form=host.querySelector('#platformAdminForm');
  const searchInput=host.querySelector('#platformAdminSearch');
  const filterTabs=host.querySelectorAll('#platformFilterTabs button');
  if(!list||!form)return;

  host.querySelectorAll('[data-platform-nav]').forEach(btn=>{
    btn.onclick=()=>{
      const target=btn.dataset.platformNav;
      if(target&&typeof switchView==='function'){
        switchView(target);
      }
    };
  });

  const sourceMeta={
    builtin:{label:'内置',className:'source-builtin',icon:'<svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>'},
    granted:{label:'已授权',className:'source-granted',icon:'<svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2"><path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/></svg>'}
  };

  let allRows=[];
  let activeFilter='all';
  let searchQuery='';

  const updateMetrics=rows=>{
    const listArr=rows||[];
    const total=listArr.length;
    const locked=listArr.filter(r=>!r.revocable).length;
    const granted=listArr.filter(r=>r.revocable).length;
    const elTotal=host.querySelector('#platformMetricTotal');
    const elLocked=host.querySelector('#platformMetricLocked');
    const elGranted=host.querySelector('#platformMetricGranted');
    const elBadge=host.querySelector('#platformAdminCountBadge');
    if(elTotal)elTotal.textContent=total;
    if(elLocked)elLocked.textContent=locked;
    if(elGranted)elGranted.textContent=granted;
    if(elBadge)elBadge.textContent=`共 ${total} 位管理员`;
    setPlatformTabCount(host,'admins',total);
  };

  const render=()=>{
    let filtered=allRows||[];
    if(activeFilter==='builtin'){
      filtered=filtered.filter(r=>!r.revocable||r.source==='builtin'||r.source==='env');
    }else if(activeFilter==='granted'){
      filtered=filtered.filter(r=>r.revocable||r.source==='granted');
    }
    if(searchQuery){
      const q=searchQuery.toLowerCase();
      const knownChineseNames = {};
      filtered=filtered.filter(r=>
        (r.chineseName&&String(r.chineseName).toLowerCase().includes(q))||
        (r.loginName&&String(r.loginName).toLowerCase().includes(q))||
        (knownChineseNames[String(r.loginName).toLowerCase()]&&knownChineseNames[String(r.loginName).toLowerCase()].toLowerCase().includes(q))
      );
    }

    if(!filtered.length){
      list.innerHTML=`
        <div class="platform-empty-state">
          <div class="platform-empty-icon">🔍</div>
          <b>未找到符合条件的管理员</b>
          <p>${(allRows&&allRows.length)?'请尝试更换搜索关键字或重置筛选条件。':'还没有配置平台管理员。'}</p>
        </div>
      `;
      return;
    }

    list.innerHTML=filtered.map(row=>{
      const isBuiltin=!row.revocable||row.source==='builtin'||row.source==='env';
      const meta=isBuiltin?sourceMeta.builtin:sourceMeta.granted;
      const userObj=(state.data?.users||[]).find(u=>u.loginName===row.loginName||(row.userId&&Number(u.id)===Number(row.userId)));
      const knownChineseNames = {};
      const lName=row.loginName||'';
      let cName=row.chineseName||userObj?.chineseName||'';
      if(!cName||cName.toLowerCase()===lName.toLowerCase()){
        if(knownChineseNames[lName.toLowerCase()]){
          cName=knownChineseNames[lName.toLowerCase()];
        }
      }
      const displayName=(cName&&cName.toLowerCase()!==lName.toLowerCase())
        ? `${lName}(${cName})`
        : lName;
      return `
        <div class="platform-admin-row ${row.revocable?'is-granted':'is-locked'}">
          <div class="platform-admin-user">
            <div class="platform-admin-avatar">
              ${userAvatarHTML(row.loginName, 100)}
            </div>
            <div class="platform-admin-info">
              <div class="platform-admin-name-row">
                <span class="platform-admin-name">${escapeHTML(displayName)}</span>
              </div>
              <div class="platform-admin-meta">
                <span class="platform-source-badge ${meta.className}">
                  ${meta.icon}<span>${escapeHTML(meta.label)}</span>
                </span>
              </div>
            </div>
          </div>
          <div class="platform-admin-actions">
            ${row.revocable?`
              <button type="button" class="button ghost small platform-revoke-btn" data-revoke-admin="${escapeHTML(row.loginName)}" title="撤销该账号的平台管理员权限">
                <svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
                <span>撤销</span>
              </button>
            `:`
              <span class="platform-locked-tag" title="系统内置名单无法通过界面撤销，保障平台管理连续性">
                <svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="11" width="18" height="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>
                <span>不可撤销</span>
              </span>
            `}
          </div>
        </div>
      `;
    }).join('');

    list.querySelectorAll('[data-revoke-admin]').forEach(btn=>btn.onclick=async()=>{
      const target=btn.dataset.revokeAdmin;
      if(!await afConfirm({
        title:'撤销平台管理员',
        message:`确定撤销 ${target} 的平台管理员权限？撤销后该账号将不再具备通用模板与角色编辑能力。`,
        danger:true,
        confirmText:'撤销权限'
      }))return;
      try{
        const rows=await api('/api/platform/admins',{method:'PUT',body:JSON.stringify({loginName:target,role:''})});
        allRows=rows||[];
        updateMetrics(allRows);
        render();
        toast('已撤销管理员权限','ok');
      }catch(e){toast(e.message,'err')}
    });
  };

  if(searchInput){
    searchInput.oninput=()=>{
      searchQuery=searchInput.value.trim();
      render();
    };
  }

  filterTabs.forEach(btn=>{
    btn.onclick=()=>{
      filterTabs.forEach(b=>b.classList.remove('active'));
      btn.classList.add('active');
      activeFilter=btn.dataset.sourceFilter||'all';
      render();
    };
  });

  try{
    allRows=await api('/api/platform/admins')||[];
    updateMetrics(allRows);
    render();
  }catch(e){
    list.innerHTML=`<p class="prop-hint">${escapeHTML(e.message||'加载管理员列表失败')}</p>`;
  }

  form.onsubmit=async e=>{
    e.preventDefault();
    const login=form.elements.loginName.value.trim();
    if(!login)return toast('请填写用户名');
    const submitBtn=form.querySelector('button[type="submit"]');
    if(submitBtn)submitBtn.disabled=true;
    try{
      const rows=await api('/api/platform/admins',{method:'PUT',body:JSON.stringify({loginName:login,role:'admin'})});
      form.reset();
      allRows=rows||[];
      updateMetrics(allRows);
      render();
      toast('已成功添加平台管理员','ok');
    }catch(err){
      toast(err.message,'err');
    }finally{
      if(submitBtn)submitBtn.disabled=false;
    }
  };
}


function renderUserProfilePopover() {
  const popover = $('#userProfilePopover');
  if (!popover) return;
  const user = state.currentUser;
  const isGuest = !user || user.isGuest;
  const displayName = user?.chineseName || user?.loginName || '访客';
  const initial = (displayName[0] || '访').toUpperCase();
  const version = document.querySelector('meta[name="loopforge-release-version"]')?.content;
  const buildDate = document.querySelector('meta[name="loopforge-build-date"]')?.content;
  const build = $('.loopforge-build');
  const buildLabel = [version, buildDate, build?.textContent].filter(Boolean).join(' · ');
  const versionRow = buildLabel ? `<div class="upp-build" title="${escapeHTML(build?.title||'')}">
    <span>${version?'版本':'构建'}</span><code>${escapeHTML(buildLabel)}</code>
  </div><div class="upp-release" data-platform-release hidden></div>` : '';
  let authErr = null;
  try { authErr = sessionStorage.getItem('agentflow_auth_err'); } catch (_) {}

  if (isGuest) {
    popover.innerHTML = `
      <div class="upp-header">
        <div class="upp-avatar-lg is-guest">${escapeHTML(initial)}</div>
        <div class="upp-user-meta">
          <div class="upp-name-row">
            <span class="upp-name">访客身份</span>
            <span class="upp-badge-tag is-guest">未认证</span>
          </div>
          <div class="upp-login-sub">访客会话 · 未登录</div>
        </div>
      </div>
      <div class="upp-divider"></div>
      <div class="upp-guest-body">
        ${authErr ? `
          <div class="upp-alert-warn">
            <b>⚠️ 认证换票未通过</b><br>此前统一认证票据已失效，请点击下方按钮重新登录。
          </div>
        ` : `
          <p class="upp-guest-desc">登录后可在「个人配置」添加 Git 凭据和执行器。</p>
        `}
      </div>
      <div class="upp-divider"></div>
      ${themeSegmentHTML()}
      ${versionRow}
      <div class="upp-footer">
        <button id="uppLoginBtn" class="button small primary upp-full-btn" type="button">通过账号登录</button>
      </div>
    `;
    const loginBtn = popover.querySelector('#uppLoginBtn');
    if (loginBtn) {
      loginBtn.onclick = () => {
        try { sessionStorage.removeItem('agentflow_auth_err'); } catch (_) {}
        const target = state.loginUrl || '/login.html';
        window.location.href = target;
      };
    }
  } else {
    const storedUser=(state.data?.users||[]).find(u=>Number(u.id)===Number(user.id))||{};
    popover.innerHTML = `
      <div class="upp-header">
        <div class="upp-avatar-lg">${userAvatarHTML(user, 150)}</div>
        <div class="upp-user-meta">
          <div class="upp-name-row">
            <span class="upp-name">${escapeHTML(displayName)}</span>
            <span class="upp-badge-tag">已登录</span>
          </div>
          <div class="upp-login-sub">${escapeHTML(user.loginName || '')}</div>
        </div>
      </div>
      <div class="upp-divider"></div>
      <div class="upp-info-list">
        <div class="upp-info-item">
          <span class="upp-label">显示名称</span>
          <span class="upp-value">${escapeHTML(user.chineseName || displayName)}</span>
        </div>
        <div class="upp-info-item">
          <span class="upp-label">登录账号</span>
          <span class="upp-value">${escapeHTML(user.loginName || '-')}</span>
        </div>
        <div class="upp-info-item">
          <span class="upp-label">用户 ID</span>
          <span class="upp-value">${escapeHTML(user.id ? String(user.id) : '-')}</span>
        </div>
        <div class="upp-info-item">
          <span class="upp-label">所属部门</span>
          <span class="upp-value" title="${escapeHTML(user.deptName || '-')}">${escapeHTML(user.deptName || '-')}</span>
        </div>
        <div class="upp-info-item">
          <span class="upp-label">认证方式</span>
          <span class="upp-value">LoopForge 本地账号</span>
        </div>
      </div>
      <div class="upp-divider"></div>
      ${themeSegmentHTML()}
      ${versionRow}
      <div class="upp-footer">
        <button id="uppLogoutBtn" class="button small ghost upp-btn-danger upp-full-btn" type="button" title="退出当前登录">退出登录</button>
      </div>
    `;
    const logoutBtn = popover.querySelector('#uppLogoutBtn');
    if (logoutBtn) {
      logoutBtn.onclick = async () => {
        try {
          await api('/api/auth/logout', {method: 'POST'});
          location.replace('/login.html');
        } catch (err) {
          toast('退出登录失败: ' + err.message, 'err');
        }
      };
    }
  }
  bindThemeSegment(popover);
  if (version && isPlatformAdmin()) renderAvailablePlatformRelease(popover);
}

let platformReleaseRequest;
async function checkAvailablePlatformRelease() {
  for (let attempt = 0; attempt < 10; attempt++) {
    const release = await api('/api/platform/release', {silent: true});
    if (!release?.checking) return release;
    await new Promise(resolve => setTimeout(resolve, 500));
  }
  return null;
}

function renderAvailablePlatformRelease(popover) {
  const notice = popover.querySelector('[data-platform-release]');
  if (!notice || typeof api !== 'function') return;
  platformReleaseRequest ??= checkAvailablePlatformRelease().catch(() => null);
  platformReleaseRequest.then(release => {
    if (!notice.isConnected || !release?.version || !release?.url) return;
    const label = lfT('新版本可用', 'Update available');
    notice.innerHTML = `<strong data-i18n-data>${escapeHTML(label)} · ${escapeHTML(release.version)}${release.date ? ` · ${escapeHTML(release.date)}` : ''}</strong><div>
      <a href="${escapeHTML(release.url)}" target="_blank" rel="noopener noreferrer" data-i18n-data>${lfT('发布说明', 'Release notes')}</a>
      <a href="https://github.com/Tencent/LoopForge/blob/${encodeURIComponent(release.version)}/docs/deployment.md#container-installation" target="_blank" rel="noopener noreferrer" data-i18n-data>${lfT('升级方式', 'Upgrade instructions')}</a>
    </div>`;
    notice.hidden = false;
    const badge = $('#userBadge');
    if (badge) {
      badge.dataset.platformUpdate = 'true';
      badge.setAttribute('aria-label', `${badge.getAttribute('aria-label')} · ${label}`);
    }
  });
}

const THEME_SEGMENT_OPTIONS = [['light', 'sun', '浅色'], ['dark', 'moon', '深色'], ['system', 'monitor', '跟随系统']];
function themeSegmentHTML() {
  return `
      <div class="upp-theme">
        <span class="upp-label" id="uppThemeLabel">外观</span>
        <div class="upp-theme-seg" role="radiogroup" aria-labelledby="uppThemeLabel">
          ${THEME_SEGMENT_OPTIONS.map(([value, icon, label]) => `<button type="button" role="radio" data-theme-pref="${value}" aria-checked="false" tabindex="-1"><svg class="agent-icon harness-icon" data-icon="${icon}" width="14" height="14" aria-hidden="true" focusable="false"></svg>${label}</button>`).join('')}
        </div>
      </div>`;
}
function bindThemeSegment(popover) {
  window.AgentFlowHarnessIcons?.hydrate(popover);
  const buttons = [...popover.querySelectorAll('[data-theme-pref]')];
  buttons.forEach((button, index) => {
    button.onclick = () => { if (typeof setThemePreference === 'function') setThemePreference(button.dataset.themePref); };
    button.onkeydown = event => {
      const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[event.key];
      if (!step) return;
      event.preventDefault();
      const next = buttons[(index + step + buttons.length) % buttons.length];
      next.click();
      next.focus();
    };
  });
  if (typeof renderThemeSegment === 'function') renderThemeSegment();
}

if (typeof window !== 'undefined' && typeof window.addEventListener === 'function' && !window.__avatarErrBound) {
  window.__avatarErrBound = true;
  window.addEventListener('error', e => {
    if (e.target && e.target.tagName === 'IMG' && e.target.classList?.contains('user-avatar-img')) {
      e.target.remove();
    }
  }, true);
}

function userAvatarHTML(userOrId, spec=100, extraClass=''){
  let user = null;
  if(userOrId && typeof userOrId === 'object'){
    user = userOrId;
  } else if(userOrId != null && userOrId !== '') {
    if(typeof userById === 'function'){
      user = userById(userOrId);
    }
    if(!user){
      user = {loginName: String(userOrId)};
    }
  }
  const isGuest = !user || user.isGuest || user.loginName === 'guest' || !user.loginName;
  const initial = (user?.chineseName || user?.loginName || '用')[0]?.toUpperCase() || '访';
  if(isGuest){
    return `<span class="user-avatar-text">${escapeHTML(initial)}</span>`;
  }
  const specNum = Number(spec) || 100;
  const photoUrl = `/api/auth/photo/${specNum}/${encodeURIComponent(user.loginName)}.png`;
  return `<img class="user-avatar-img ${extraClass}" src="${photoUrl}" alt="" loading="lazy"><span class="user-avatar-text">${escapeHTML(initial)}</span>`;
}

function renderUserBadge(){
  const badge=$('#userBadge'), nameEl=$('#userName'), avatarEl=$('#userAvatarText');
  if(!badge) return;
  const user=state.currentUser;
  const isGuest = !user || user.isGuest;
  const displayName=user?.chineseName||user?.loginName||'访客';
  if(nameEl) nameEl.textContent=displayName;
  if(avatarEl) avatarEl.innerHTML=userAvatarHTML(user, 100);
  let authErr = null;
  try { authErr = sessionStorage.getItem('agentflow_auth_err'); } catch (_) {}
  if(isGuest){
    badge.classList.add('is-guest');
  }else{
    badge.classList.remove('is-guest');
  }
  const tipText = isGuest
    ? (authErr ? '认证换票未通过 · 点击查看个人信息' : '当前为访客身份 · 点击查看个人信息')
    : `${displayName} (${user.loginName||user.staffId||''}) · 点击查看个人信息`;
  badge.title = tipText;
  if(typeof badge.setAttribute === 'function'){
    badge.setAttribute('data-tooltip', tipText);
    badge.setAttribute('aria-label', tipText);
  }
  renderUserProfilePopover();
}
function renderDashboard(){
  const issues=state.data.issues||[];
  const projectIssues=issues.filter(i=>!state.projectFilter||i.projectId===state.projectFilter);
  // One predicate feeds the card, its filter and the list below, so the three always agree.
  const needMe=projectIssues.filter(issueNeedsMe).sort((a,b)=>{const r=i=>({waiting:0,confirm:1}[issueCurrentStage(i).key]??2);return r(a)-r(b)});
  const active=projectIssues.filter(i=>issueMatchesRunFilter(i,'active'));
  const closed=projectIssues.filter(i=>issueRunHealth(i)==='closed');
  updateApprovalBadge();
  const ready=state.issueSnapshotReady,count=value=>ready?value:'—';
  const listBox=(items,emptyText)=>items.length?items.map(row).join(''):`<div class="empty-box"${ready?'':' role="status"'}>${ready?emptyText:lfT('正在加载需求…','Loading requirements…')}</div>`;
  const statCards=[
    {label:'需要介入',value:count(needMe.length),foot:'待审批、待确认结论、失败或已中断',color:'#c63c4b',filter:'attention'},
    {label:'待我确认',value:approvalItems().length,foot:'批准后才会继续跑',color:'#fbbf24',to:'approvals'},
    {label:'正在推进',value:count(active.length),foot:'Agent 正在执行',color:'#5b8cff',filter:'active'},
    {label:'已经完成',value:count(closed.length),foot:'本项目已闭环',color:'#34d399',filter:'closed'},
  ];
  const statsHost=$('#dashStats');
  statsHost.innerHTML=statCards.map(c=>`<div class="stat-card" ${c.filter!=null?`data-issue-filter="${c.filter}"`:`data-jump="${c.to}"`} style="--accent:${c.color}"><div class="label">${c.label}</div><div class="value">${c.value}</div><div class="foot">${c.foot}</div></div>`).join('');
  jumpBind(statsHost);jumpBind($('#dashboardView'));
  const row=(i)=>{
    const p=(state.data.projects||[]).find(x=>x.id===i.projectId),out=issueOutcome(i),stage=issueCurrentStage(i);
    return `<div class="row-item ${out.key}" data-issue="${escapeHTML(i.id)}"><span class="dot ${out.key}"></span><div style="flex:1;min-width:0"><div class="strong ellipsis" data-i18n-data>${escapeHTML(i.title)}</div><div class="muted">${escapeHTML(issueKeyLabel(i))} · ${escapeHTML(stage.label)}</div></div><span class="status ${out.key}">${escapeHTML(out.short)}</span></div>`;
  };
  const bindIssueRows=host=>{host.querySelectorAll('[data-issue]').forEach(el=>el.onclick=()=>openIssueDetail(el.dataset.issue))};
  $('#dashAttention').innerHTML=listBox(needMe.slice(0,8),'没有需要你处理的需求');
  $('#dashActive').innerHTML=listBox(active.slice(0,8),'当前没有进行中的需求');
  const results=closed.filter(i=>!issueManuallyClosed(i)&&!issueTrackerClosed(i)).sort((a,b)=>new Date(b.updatedAt||0)-new Date(a.updatedAt||0)).slice(0,8);
  $('#dashResults').innerHTML=listBox(results,'还没有跑完的需求');
  bindIssueRows($('#dashAttention'));bindIssueRows($('#dashActive'));bindIssueRows($('#dashResults'));
  const cfg=state.data.syncConfig||{},logs=state.data.syncLogs||[];
  const synced=knownTime(cfg.lastSyncAt),syncResult=logs[0]?.status==='success'?lfT('成功','Succeeded'):logs[0]?.status==='failed'?lfT('失败','Failed'):'';
  $('#dashFeedHint').textContent=synced?lfT(`最近同步 ${synced.toLocaleString()}${syncResult?` · ${syncResult}`:''}`,`Last synced ${synced.toLocaleString()}${syncResult?` · ${syncResult}`:''}`):'从未同步';
  const feed=logs.slice(0,8).map(l=>`<div class="tl-item"><div><b>${l.direction==='pull'?'拉取':'推送'} · ${l.source==='github'?'GitHub':l.source==='gongfeng'?'工蜂':l.source==='tapd'?'TAPD':escapeHTML(l.source||'')}</b> <span class="muted">${escapeHTML(l.message||l.action)}</span></div><div class="muted" style="font-size:10.5px;margin-top:2px">${new Date(l.startedAt).toLocaleString()} · ${l.status==='success'?'成功':`失败 ${escapeHTML(l.message||'')}`}</div></div>`).join('');
  $('#dashFeed').innerHTML=feed||'<div class="tl-item"><div class="muted">尚未同步。绑定 GitHub 仓库后，可在「需求列表」里点击「同步 GitHub」。</div></div>';
}
