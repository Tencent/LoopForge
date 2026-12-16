// 平台 MCP 目录（/api/mcp-market）不再作为独立「市场」页展示，但它仍是
// 通用模板角色的可选 MCP、市场 ID/别名映射和 LOOP 依赖预检的数据来源，
// 所以启动后和进入相关页面时都要保证加载过一次；失败时允许下次重试。
let mcpMarketCatalogRequest=null,mcpFormRevision=0;
function ensureMCPMarketCatalog(){
  if((state.mcpMarket||[]).length)return Promise.resolve(state.mcpMarket);
  if(!mcpMarketCatalogRequest){
    mcpMarketCatalogRequest=api('/api/mcp-market',{silent:true})
      .then(result=>{state.mcpMarket=Array.isArray(result?.items)?result.items:[];return state.mcpMarket})
      .catch(()=>{mcpMarketCatalogRequest=null;return state.mcpMarket||[]});
  }
  return mcpMarketCatalogRequest;
}
async function loadMCPMarket(){
  try{
    const [,servers]=await Promise.all([ensureMCPMarketCatalog(),api('/api/mcp-servers',{silent:true})]);
    state.data.mcpServers=servers;
    renderMCPManagement();
  }catch(e){toast(e.message)}
}
// mcpMarketMatches mirrors the server's sameMarketItem: an installed row
// belongs to a catalog entry by its market ID or any of the entry's aliases.
function mcpMarketMatches(marketId,item){
  const id=String(marketId||'').toLowerCase();
  if(!id||!item)return false;
  return String(item.id||'').toLowerCase()===id||(item.aliases||[]).some(alias=>String(alias).toLowerCase()===id);
}
function mcpMarketAdded(item,installed){
  return (installed||[]).some(row=>mcpMarketMatches(row.marketId,item));
}
// Catalog entries not yet added to the project. Generic templates bind MCPs
// by these aliases, so they stay installable without a separate market tab.
function mcpCatalogSuggestionsHTML(installed,query){
  const items=(state.mcpMarket||[]).filter(item=>!mcpMarketAdded(item,installed)&&mcpMatchesQuery(item,query));
  if(!items.length)return '';
  const cards=items.map(item=>{
    const docs=safeURL(item.detailUrl||'');
    const tools=(item.toolExamples||[]).map(name=>`<code data-i18n-skip>${escapeHTML(name)}</code>`);
    const inventory=tools.length
      ?`<p>${lfT('工具示例','Example tools')} · ${tools.join(' · ')}</p><p>${lfT('实际可调用工具取决于服务配置和凭据权限。','Available tools depend on the service configuration and your credential permissions.')}</p>`
      :`<p>${lfT('目录未登记工具清单。添加后可测试连接。','No tool inventory is listed. Test the connection after adding the service.')}</p>`;
    return `<article class="mcp-catalog-entry"><strong data-i18n-skip>${escapeHTML(item.name)}</strong><p${item.description?' data-i18n-skip':''}>${escapeHTML(item.description||lfT('暂无用途说明','No description available'))}</p><details><summary>${lfT('接入详情','Setup details')}</summary><p><code>${escapeHTML(item.transport||'http')}</code> · ${mcpAuthSummary(item)}</p>${inventory}${docs!=='#'?`<a href="${escapeHTML(docs)}" target="_blank" rel="noopener noreferrer">${lfT('服务方文档','Provider documentation')}</a>`:''}</details><button class="button ghost small" type="button" data-mcp-install="${escapeHTML(item.id)}" aria-label="${escapeHTML(lfT(`添加 ${item.name}`,`Add ${item.name}`))}">${lfT('添加到项目','Add to project')}</button></article>`;
  });
  return `<section class="mcp-catalog-suggest" aria-label="平台目录"><div><b>平台目录</b><span>${lfT('查看用途和凭据要求后，可添加到本项目。','Review each service and its credential requirements before adding it to this project.')}</span></div><div class="mcp-catalog-entries">${cards.join('')}</div></section>`;
}
function mcpAuthSummary(item){
  if(item.authType==='github-token')return lfT('需要个人配置中的 GitHub 授权','Requires GitHub authorization in personal settings');
  if(item.authType==='credential')return escapeHTML(lfT(`需要平台凭据 ${item.credentialKind||''}`,`Requires platform credential ${item.credentialKind||''}`));
  if(Object.keys(item.headers||{}).some(name=>name.toLowerCase()==='authorization'))return lfT('已配置 Authorization 请求头','Authorization header configured');
  return lfT('认证按服务方要求配置','Authentication depends on the service');
}
function mcpProbeSummary(result){
  if(result.code==='ok')return lfT(`连接成功，发现 ${result.toolCount} 个工具。`,`Connected. Found ${result.toolCount} tools.`);
  if(result.code==='credential')return lfT('凭据无法绑定。检查个人授权、平台凭据名或 Authorization 请求头。','Could not bind credentials. Check personal authorization, the platform credential name, or the Authorization header.');
  if(result.code==='egress')return lfT('该地址属于平台禁止访问的特殊地址（如链路本地或云元数据地址）。请改用服务的实际地址。','This address is in a range the platform never dials, such as link-local or cloud metadata addresses. Use the service’s real address.');
  if(result.code==='url')return lfT('URL 无效。请填写服务的 HTTP MCP 地址。','The URL is invalid. Enter the service’s HTTP MCP endpoint.');
  if(result.code==='timeout')return lfT('连接超时。请检查服务状态和平台服务器到该地址的网络。','The connection timed out. Check the service status and network access from the platform server.');
  if(result.code==='response')return lfT('服务返回的不是 MCP JSON-RPC 响应。请确认地址指向 MCP 入口（例如 /mcp），而不是网页或其他接口。','The service did not answer with an MCP JSON-RPC response. Make sure the URL points to the MCP endpoint (for example /mcp), not a web page or another API.');
  if(result.code==='http'){
    const status=Number(result.httpStatus)||0;
    if(status===401||status===403)return lfT(`HTTP ${status} · 请检查令牌和权限。`,`HTTP ${status} · Check the token and its permissions.`);
    if(status===404)return lfT('HTTP 404 · 请检查是否填写了 MCP 入口路径。','HTTP 404 · Check the MCP endpoint path.');
    if(status===405)return lfT('HTTP 405 · 该地址不接受 POST。请确认填写的是 Streamable HTTP MCP 入口。','HTTP 405 · The URL does not accept POST. Make sure it is a Streamable HTTP MCP endpoint.');
    return lfT(`服务返回 HTTP ${status}。`,`The service returned HTTP ${status}.`);
  }
  if(result.code==='protocol')return lfT(`MCP 握手或工具列表请求失败（${result.rpcCode}）。`,`MCP initialization or tool discovery failed (${result.rpcCode}).`);
  if(result.reason==='dns')return lfT('无法解析域名。请检查域名拼写，以及平台服务器能否解析该域名。','The host name could not be resolved. Check the spelling and whether the platform server can resolve it.');
  if(result.reason==='refused')return lfT('连接被拒绝。目标端口没有服务在监听，请检查服务是否启动、端口是否正确。','The connection was refused. Nothing is listening on that port; check that the service is running and the port is correct.');
  if(result.reason==='tls')return lfT('TLS 证书校验失败。请检查证书是否过期、是否由受信任的机构签发，以及域名是否匹配。','TLS certificate verification failed. Check that the certificate is valid, trusted, and matches the host name.');
  if(result.reason==='reset')return lfT('连接被对端中断。请检查服务日志和中间的代理或网关。','The connection was reset by the peer. Check the service logs and any proxy or gateway in between.');
  if(result.reason==='redirect')return lfT('服务重定向到了其他域名，平台不会跟随跨域跳转。请直接填写跳转后的最终地址。','The service redirected to another origin, which the platform does not follow. Enter the final URL directly.');
  return lfT('无法从平台服务器连接。请核对地址、网络和传输协议。','The platform server could not connect. Check the address, network, and transport.');
}
function mcpProbeMessage(result){
  const details=[];
  if(result.stage==='initialize')details.push(lfT('失败阶段：MCP 握手（initialize）','Failed at: MCP handshake (initialize)'));
  else if(result.stage==='tools/list')details.push(lfT('失败阶段：获取工具列表（tools/list）','Failed at: tool discovery (tools/list)'));
  if(result.endpoint)details.push(lfT(`请求地址：${result.endpoint}`,`Endpoint: ${result.endpoint}`));
  return [mcpProbeSummary(result),...details].join('\n');
}
async function probeInstalledMCP(id,button){
  const output=button.closest('article')?.querySelector('[data-mcp-probe-result]');
  if(!output)return;
  button.disabled=true;
  output.textContent=lfT('正在从平台服务器测试…','Testing from the platform server…');
  try{
    const result=await api(`/api/mcp-servers/${encodeURIComponent(id)}/probe`,{method:'POST',silent:true});
    output.textContent=mcpProbeMessage(result);
    output.dataset.result=result.code==='ok'?'ok':'error';
  }catch(error){
    output.textContent=error.message;
    output.dataset.result='error';
  }finally{button.disabled=false}
}
async function installMarketMCP(marketId,button){
  if(!state.projectFilter)return toast('请先选择项目');
  button.disabled=true;const label=button.textContent;button.textContent='添加中…';
  try{
    const saved=await api('/api/mcp-market/install',{method:'POST',body:JSON.stringify({marketId,scope:'project',projectId:state.projectFilter})});
    state.data.mcpServers=[...(state.data.mcpServers||[]).filter(item=>item.id!==saved.id),saved];
    renderMCPManagement();renderAgents();toast('已添加到当前项目','ok');
  }catch(e){toast(e.message,'err');button.disabled=false;button.textContent=label}
}
function scopedMCPInstallations(){
  const uid=state.currentUser&&!state.currentUser.isGuest?Number(state.currentUser.id):0;
  return (state.data?.mcpServers||[]).filter(item=>state.mcpScope==='personal'?item.scope==='personal'&&!item.marketId&&Number(item.ownerUserId)===uid:item.scope==='project'&&item.projectId===state.projectFilter);
}
function mcpSearchHaystack(item){
  return [item.id,item.name,item.description,item.category,item.url,item.marketId,...(item.tags||[]),...(item.aliases||[]),...(item.toolExamples||[])].join(' ').toLowerCase();
}
function mcpMatchesQuery(item,query){
  if(!query)return true;
  const hay=mcpSearchHaystack(item);
  return query.split(/\s+/).every(part=>part&&hay.includes(part));
}
function mcpMarketLogo(item){
  const src=item.marketId||item.official?safeURL(item.iconUrl||''):'#';
  const fallback=`<span class="mcp-logo-fallback">${escapeHTML((item.name||'M')[0])}</span>`;
  return src==='#'?fallback:`<img src="${escapeHTML(src)}" alt="">${fallback}`;
}
function bindMCPLogoFallbacks(root){
  root.querySelectorAll('.mcp-card-logo img').forEach(img=>{
    const fallback=()=>img.parentElement?.classList.add('logo-load-failed');
    img.addEventListener('error',fallback,{once:true});
    if(img.complete&&img.naturalWidth===0)fallback();
  });
}
function mcpImportPlainObject(value){return value&&typeof value==='object'&&!Array.isArray(value)}
function mcpImportStringMap(value,field){
  if(value==null)return {};
  if(!mcpImportPlainObject(value))throw new Error(`${field} 必须是 JSON 对象`);
  const out={};for(const [key,item] of Object.entries(value)){if(item==null)continue;if(typeof item==='object')throw new Error(`${field}.${key} 必须是字符串`);out[key]=String(item)}return out;
}
function mcpImportStringList(value,field){
  if(value==null)return [];
  if(!Array.isArray(value))throw new Error(`${field} 必须是 JSON 数组`);
  return value.map((item,index)=>{if(typeof item!=='string')throw new Error(`${field}[${index}] 必须是字符串`);return item});
}
function mcpImportedURL(value){
  const text=String(value||'').trim(),markdown=text.match(/^\[[^\]]+\]\((https?:\/\/[^)\s]+)\)$/i);return markdown?markdown[1]:text;
}
function mcpNormalizeImportedServer(raw,key=''){
  if(!mcpImportPlainObject(raw))throw new Error('MCP server 配置必须是 JSON 对象');
  const nested=mcpImportPlainObject(raw.stdio)?raw.stdio:(mcpImportPlainObject(raw.http)?raw.http:{}),value={...raw,...nested};
  let transport=String(value.transport||value.type||'').trim().toLowerCase();
  if(['streamable-http','streamable_http','sse'].includes(transport))transport='http';
  if(!transport)transport=value.url?'http':'stdio';
  if(!['http','stdio'].includes(transport))throw new Error(`不支持的 MCP transport：${transport}`);
  const id=String(value.id||key||'').trim(),name=String(value.name||id||'').trim();
  if(!id)throw new Error('mcp.json 中的 server 缺少标识');
  const args=value.args==null?[]:value.args;if(!Array.isArray(args))throw new Error(`${id}.args 必须是数组`);
  const timeout=Number(value.timeoutSec??value.toolTimeoutSec??60);
  if(!Number.isFinite(timeout)||timeout<0||timeout>600)throw new Error(`${id}.timeoutSec 需在 0–600 之间`);
  const server={id,name:name||id,description:String(value.description||''),transport,timeoutSec:timeout,url:mcpImportedURL(value.url),authType:String(value.authType||''),headers:mcpImportStringMap(value.headers,'headers'),command:String(value.command||''),args:args.map(item=>String(item)),installScript:String(value.installScript||''),workingDirectory:String(value.workingDirectory??value.cwd??''),pathEntries:mcpImportStringList(value.pathEntries,'pathEntries'),environment:mcpImportStringMap(value.environment??value.env,'env')};
  if(transport==='http'&&!server.url)throw new Error(`${id} 缺少 HTTP URL`);
  if(transport==='stdio'&&!server.command)throw new Error(`${id} 缺少 command`);
  return server;
}
function mcpImportCandidates(payload){
  if(!mcpImportPlainObject(payload)&&!Array.isArray(payload))throw new Error('mcp.json 顶层必须是对象或数组');
  const root=mcpImportPlainObject(payload)?(payload.mcpServers??payload.servers??payload):payload;
  if(Array.isArray(root)){if(!root.length)throw new Error('mcp.json 中没有 server');return root.map((item,index)=>mcpNormalizeImportedServer(item,item?.id||`server-${index+1}`))}
  if(!mcpImportPlainObject(root))throw new Error('mcpServers / servers 必须是对象或数组');
  if(root.command||root.url||root.stdio||root.http)return [mcpNormalizeImportedServer(root,root.id||'mcp-server')];
  const entries=Object.entries(root).filter(([,item])=>mcpImportPlainObject(item));
  if(!entries.length)throw new Error('mcp.json 中没有可识别的 server');
  return entries.map(([key,item])=>mcpNormalizeImportedServer(item,key));
}
function mcpParseJSONText(raw){
  let text=String(raw||'').replace(/\u00a0/g,' ').trim();if(!text)throw new Error('请先粘贴 mcp.json 配置');
  const fence=text.match(/^```(?:json)?\s*([\s\S]*?)\s*```$/i);if(fence)text=fence[1].trim();
  try{return JSON.parse(text)}catch{}
  const fragment=text.replace(/;\s*$/,'').replace(/,\s*$/,'');
  try{return JSON.parse(`{${fragment}}`)}catch{throw new Error('无法解析配置：请检查 JSON 引号、逗号和括号')}
}
function mcpArgumentsText(args){
  return args.some(arg=>!arg||arg.trim()!==arg||/[\r\n]/.test(arg))?JSON.stringify(args,null,2):args.join('\n');
}
function mcpParseArguments(text){
  if(!text.trim().startsWith('['))return lines(text);
  let args;
  try{args=JSON.parse(text)}catch{throw new Error(lfT('Arguments 的 JSON 字符串数组格式无效','Arguments must be a valid JSON string array'))}
  if(!Array.isArray(args)||args.some(arg=>typeof arg!=='string'))throw new Error(lfT('Arguments 必须是 JSON 字符串数组','Arguments must be a JSON string array'));
  return args;
}
function mcpApplyImportedServer(server){
  const form=$('#customMcpForm');if(!form)return;
  if(!state.editingMCPId)form.elements.id.value=server.id;
  form.elements.name.value=server.name;form.elements.description.value=server.description;form.elements.transport.value=server.transport;form.elements.timeoutSecHttp.value=server.timeoutSec;form.elements.timeoutSecStdio.value=server.timeoutSec;form.elements.url.value=server.url;form.elements.authType.value=server.authType;form.elements.command.value=server.command;form.elements.args.value=mcpArgumentsText(server.args);form.elements.installScript.value=server.installScript;form.elements.workingDirectory.value=server.workingDirectory;form.elements.pathEntries.value=server.pathEntries.join('\n');
  mcpRenderKV('headers',server.headers);mcpRenderKV('environment',server.environment);mcpSetTransport(server.transport);
}
async function importMCPJSONText(text){
  const candidates=mcpImportCandidates(mcpParseJSONText(text));let selected=candidates[0];
  if(candidates.length>1){
    const listing=candidates.map((item,index)=>`${index+1}. ${item.id}（${item.transport}）`).join('；');
    const choice=await afPrompt({title:'选择要导入的 MCP',message:`粘贴内容包含 ${candidates.length} 个 server：${listing}`,label:'输入序号或标识',defaultValue:'1'});
    if(choice==null)return;
    const trimmed=choice.trim(),index=/^\d+$/.test(trimmed)?Number(trimmed)-1:-1;selected=index>=0?candidates[index]:candidates.find(item=>item.id===trimmed);
    if(!selected)throw new Error('没有找到指定的 MCP server');
  }
  mcpApplyImportedServer(selected);toast(`已从 mcp.json 填入 ${selected.name}`,'ok');
}
function openCustomMCPModal(item=null,{importConfig=false}={}){
  const revision=++mcpFormRevision;
  const form=$('#customMcpForm'),editing=Boolean(item?.id);state.editingMCPId=editing?item.id:'';form.reset();
  const jsonImport=$('#mcpJsonImport');if(jsonImport)jsonImport.open=importConfig;
  form.elements.scope.value=editing?item.scope:state.mcpScope;form.elements.id.value=editing?item.id:'';form.elements.name.value=editing?item.name||'':'';form.elements.transport.value=editing?item.transport||'http':'http';form.elements.description.value=editing?item.description||'':'';form.elements.authType.value=editing?item.authType||'':'';form.elements.timeoutSecHttp.value=editing?item.timeoutSec||60:60;form.elements.timeoutSecStdio.value=editing?item.timeoutSec||60:60;form.elements.url.value=editing?item.url||'':'';form.elements.command.value=editing?item.command||'':'';form.elements.args.value=editing?mcpArgumentsText(item.args||[]):'';form.elements.installScript.value=editing?item.installScript||'':'';form.elements.workingDirectory.value=editing?item.workingDirectory||'':'';form.elements.pathEntries.value=editing?(item.pathEntries||[]).join('\n'):'';
  mcpRenderKV('environment',editing?item.environment||{}:{});mcpRenderKV('headers',editing?item.headers||{}:{});mcpSetTransport(form.elements.transport.value);mcpUpdateFileSummary(null,editing?item.fileRefs||[]:[]);
  form.elements.scope.disabled=editing;form.elements.id.disabled=editing;$('#customMcpTitle').textContent=editing?'修改自定义 MCP':'添加自定义 MCP';$('#customMcpSubmit').textContent=editing?'保存修改':'添加 MCP';
  $('#customMcpSubmit').disabled=false;
  const modal=$('#customMcpModal');
  modal.classList.add('open');
  const firstField=importConfig?$('#mcpJsonInput'):form.elements.name;
  setTimeout(()=>{if(revision===mcpFormRevision&&modal.classList.contains('open'))firstField?.focus()},0);
}
function mcpSetTransport(value){
  $$('[data-mcp-http]').forEach(el=>el.hidden=value!=='http');$$('[data-mcp-stdio]').forEach(el=>el.hidden=value!=='stdio');
  const form=$('#customMcpForm');if(!form)return;form.elements.url.required=value==='http';form.elements.command.required=value==='stdio';
}
function mcpEditor(kind){return $(kind==='headers'?'#mcpHeadersEditor':'#mcpEnvironmentEditor')}
function prepareMCPFormHints(){
  const form=$('#customMcpForm'),args=form?.elements?.args,cwd=form?.elements?.workingDirectory,advanced=form?.querySelector('[data-mcp-stdio] details.mcp-advanced');if(!form||!args||!cwd||!advanced)return;
  const localFile=$('#mcpJsonFile');
  if(localFile)localFile.onchange=async()=>{
    const revision=mcpFormRevision;
    const file=localFile.files[0];
    localFile.value='';
    if(!file)return;
    if(file.size>1024*1024)return toast(lfT('MCP 配置文件不能超过 1 MB。','The MCP configuration file must be 1 MB or smaller.'),'err');
    try{const text=await file.text();if(revision===mcpFormRevision&&$('#customMcpModal').classList.contains('open'))$('#mcpJsonInput').value=text}
    catch(error){toast(error.message,'err')}
  };
  const bearer=form.querySelector('[data-mcp-bearer]');
  if(bearer)bearer.onclick=()=>{
    form.elements.authType.value='';
    form.querySelector('[data-mcp-http] details.mcp-advanced').open=true;
    const editor=mcpEditor('headers');
    const existing=[...editor.querySelectorAll('[data-kv-key]')].find(el=>el.value.trim().toLowerCase()==='authorization');
    const value=existing?.parentElement.querySelector('[data-kv-value]')||mcpAddKVRow('headers','Authorization','Bearer ').querySelector('[data-kv-value]');
    value.focus();
    if(value.value==='******')value.select();
  };
  const addHelp=(label,title)=>{if(label?.querySelector('.field-help'))return;const help=document.createElement('span');help.className='field-help';help.tabIndex=0;help.textContent='?';help.title=title;help.setAttribute('aria-label',title);label.append(' ',help)};
  const argsFormat=args.previousElementSibling?.querySelector('small');if(argsFormat)argsFormat.textContent=lfT('每行一个或 JSON 字符串数组','One per line or a JSON string array');
  args.placeholder='server.py\n--stdio';addHelp(args.previousElementSibling,lfT('文件路径相对于上传内容根目录。例如上传根目录中有 server.py，这里填写 server.py。参数含换行、首尾空格或空字符串时，使用 JSON 字符串数组。','File paths are relative to the uploaded root. For example, use server.py for a file at that root. Use a JSON string array for arguments containing line breaks, surrounding spaces or empty strings.'));
  const cwdLabel=cwd.previousElementSibling;cwd.placeholder='通常留空；例如 packages/my-mcp';addHelp(cwdLabel,'通常留空。上传 MCP 时相对于上传内容根目录，仅在入口程序依赖子目录作为当前目录时填写。');
  const envLabel=Array.from(advanced.children).find(el=>el.tagName==='LABEL'&&el.textContent.includes('Environment Variables'));if(!envLabel)return;
  advanced.insertBefore(cwdLabel,envLabel);advanced.insertBefore(cwd,envLabel);let hint=advanced.querySelector('[data-mcp-cwd-hint]');if(!hint){hint=document.createElement('div');hint.className='json-help';hint.dataset.mcpCwdHint='';hint.textContent='上传文件时默认以内容根目录启动；这里填写的目录也相对于该根目录。';advanced.insertBefore(hint,envLabel)}
  if(!form.elements.pathEntries){const label=document.createElement('label');label.textContent='额外 PATH 目录 ';const small=document.createElement('small');small.textContent='每行一个，相对 $PREFIX';label.appendChild(small);const input=document.createElement('textarea');input.name='pathEntries';input.rows=3;input.placeholder='通常留空，例如 tools/bin';const help=document.createElement('div');help.className='json-help';help.textContent='npm、pip、Go、Cargo、Composer、Ruby 等常见目录已由平台自动加入 PATH；只有自定义安装目录才需要填写。';advanced.insertBefore(label,envLabel);advanced.insertBefore(input,envLabel);advanced.insertBefore(help,envLabel)}
}
function mcpRenderKV(kind,values){const root=mcpEditor(kind);if(!root)return;root.innerHTML='';Object.entries(values||{}).forEach(([key,value])=>mcpAddKVRow(kind,key,value));}
function mcpAddKVRow(kind,key='',value=''){const root=mcpEditor(kind);if(!root)return;const row=document.createElement('div');row.className='kv-editor-row';row.innerHTML=`<input data-kv-key placeholder="KEY" value="${escapeHTML(key)}"><input data-kv-value ${kind==='headers'?'type="password" autocomplete="new-password"':''} placeholder="VALUE" value="${escapeHTML(value)}"><button type="button" class="button ghost small" data-mcp-kv-del>删除</button>`;root.appendChild(row);return row;}
function mcpCollectKV(kind){const out={};mcpEditor(kind)?.querySelectorAll('.kv-editor-row').forEach(row=>{const key=row.querySelector('[data-kv-key]')?.value.trim()||'';if(key)out[key]=row.querySelector('[data-kv-value]')?.value||''});return out}
function mcpUpdateFileSummary(files,refs=[]){const count=files?.length||refs.length;const el=$('#mcpFileSummary');if(el)el.textContent=count?`${count} 个文件${files?.length?'待上传':'已保存'}`:'未上传文件';}
async function uploadMCPSelection(id,files){
  const body=new FormData();for(const file of files){body.append('files',file,file.name);body.append('paths',file.webkitRelativePath||file.name)}
  return api(`/api/mcp-servers/${encodeURIComponent(id)}/files`,{method:'POST',body});
}
async function saveCustomMCP(e){
  e.preventDefault();
  const form=e.currentTarget,button=$('#customMcpSubmit'),modal=$('#customMcpModal'),revision=mcpFormRevision;
  if(button.disabled)return;
  const editing=state.data.mcpServers.find(item=>item.id===state.editingMCPId);
  const scope=form.elements.scope.value,projectId=scope==='project'?state.projectFilter:'',transport=form.elements.transport.value;
  const folderFiles=$('#mcpFolderPick').files;
  const files=transport==='stdio'?Array.from(folderFiles.length?folderFiles:$('#mcpZipPick').files):[];
  const sameModal=()=>revision===mcpFormRevision&&modal.classList.contains('open');
  let args=[];
  if(transport==='stdio'){try{args=mcpParseArguments(form.elements.args.value)}catch(err){return toast(err.message,'err')}}
  const server={id:form.elements.id.value.trim(),name:form.elements.name.value.trim(),description:form.elements.description.value.trim(),transport,timeoutSec:Number((transport==='http'?form.elements.timeoutSecHttp:form.elements.timeoutSecStdio).value||60)};
  if(transport==='http')Object.assign(server,{authType:form.elements.authType.value,url:form.elements.url.value.trim(),headers:mcpCollectKV('headers')});
  else Object.assign(server,{command:form.elements.command.value.trim(),args,installScript:form.elements.installScript.value,workingDirectory:form.elements.workingDirectory.value.trim(),pathEntries:lines(form.elements.pathEntries.value),environment:mcpCollectKV('environment')});
  if(editing?.authType==='credential'&&transport==='http'&&!server.authType&&!Object.keys(server.headers||{}).some(key=>key.toLowerCase()==='authorization')){
    Object.assign(server,{authType:editing.authType,credentialKind:editing.credentialKind});
  }
  button.disabled=true;
  button.textContent=editing?lfT('保存中…','Saving…'):lfT('添加中…','Adding…');
  let saved;
  try{
    if(editing){
      Object.assign(server,{id:editing.id,scope:editing.scope,projectId:editing.projectId||'',ownerUserId:editing.ownerUserId||0,marketId:'',iconUrl:''});
      saved=await api('/api/mcp-servers',{method:'PUT',body:JSON.stringify(server)});
    }else{
      saved=await api('/api/mcp-servers/custom',{method:'POST',body:JSON.stringify({server,scope,projectId})});
      if(sameModal())state.mcpScope=scope;
    }
    if(files.length)saved=(await uploadMCPSelection(saved.id,files))||saved;
    if(sameModal()){
      state.editingMCPId='';
      modal.classList.remove('open');
    }
    toast(editing?lfT('自定义 MCP 已更新','Custom MCP updated'):lfT('自定义 MCP 已添加','Custom MCP added'),'ok');
  }catch(err){
    if(saved&&sameModal()){
      state.editingMCPId=saved.id;
      form.elements.id.value=saved.id;
      form.elements.scope.disabled=form.elements.id.disabled=true;
      $('#customMcpTitle').textContent=lfT('修改自定义 MCP','Edit custom MCP');
    }
    toast(saved?lfT(`配置已保存。文件上传失败，请重试。${err.message}`,`Configuration saved. File upload failed. Try again. ${err.message}`):err.message,'err');
  }finally{
    if(revision===mcpFormRevision){
      button.disabled=false;
      button.textContent=state.editingMCPId?lfT('保存修改','Save changes'):lfT('添加 MCP','Add MCP');
    }
    if(saved){
      const index=state.data.mcpServers.findIndex(item=>item.id===saved.id);
      if(index>=0)state.data.mcpServers[index]=saved;
      else state.data.mcpServers.push(saved);
      renderMCPManagement();
      renderAgents();
    }
  }
}
function renderMCPManagement(){
  const grid=$('#mcpMarketGrid'),hint=$('#mcpScopeHint');if(!grid||!hint)return;
  state.mcpTab='installed';
  const personal=state.mcpScope==='personal';
  const importButton=$('#importMcpConfig');
  if(importButton){
    importButton.hidden=!(personal?(state.currentUser&&!state.currentUser.isGuest):state.projectFilter);
    importButton.textContent=lfT('导入 mcp.json','Import mcp.json');
    importButton.onclick=()=>openCustomMCPModal(null,{importConfig:true});
  }
  const scopeSelect=$('#mcpScopeSelect');if(scopeSelect&&scopeSelect.value!==state.mcpScope)scopeSelect.value=state.mcpScope;
  const project=currentProject(),installed=scopedMCPInstallations(),query=state.mcpQuery;
  const matchedInstalled=installed.filter(item=>mcpMatchesQuery(item,query));
  const installedCount=$('#mcpInstalledCount');
  if(installedCount)installedCount.textContent=String(matchedInstalled.length);
  const owner=personal?(userDisplay(state.currentUser)||lfT('当前用户','you')):(project?.name||lfT('未选择项目','no project selected'));
  hint.innerHTML=personal?`<b>个人 MCP</b><span data-i18n-data>${escapeHTML(lfT(`仅 ${owner} 可见。`,`Only visible to ${owner}.`))}</span>`:`<b>项目 MCP</b><span data-i18n-data>${escapeHTML(lfT(`添加到「${owner}」，不会出现在其他项目中。`,`Added to "${owner}"; it won't appear in other projects.`))}</span>`;
  if(personal&&(!state.currentUser||state.currentUser.isGuest)){grid.innerHTML='<div class="mcp-market-empty"><b>登录后才能管理个人 MCP</b><p>项目级 MCP 仍可在当前项目中管理。</p></div>';return}
  const pagedMCP=paginateList('mcp',matchedInstalled);
  const catalog=personal?'':mcpCatalogSuggestionsHTML(installed,query);
  const cards=pagedMCP.items.map(item=>{
    const id=escapeHTML(item.id),http=item.transport==='http';
    const test=http?`<button class="button ghost small" type="button" data-mcp-probe="${id}">${lfT('测试连接','Test connection')}</button>`:'';
    const debug=http?'<p class="mcp-probe-output" data-mcp-probe-result role="status"></p>':`<details class="mcp-stdio-help"><summary>${lfT('如何在沙箱里验证','Verify in a sandbox')}</summary><p>${lfT('绑定到角色或脚本后，在任务沙箱内运行：','Attach to a role or script and run this inside its sandbox:')} <code>agentflow mcp tools ${id}</code></p></details>`;
    return `<article class="mcp-market-card is-installed"><div class="mcp-card-head"><span class="mcp-card-logo">${mcpMarketLogo(item)}</span><div><h3 data-i18n-skip>${escapeHTML(item.name)}</h3><small${personal?'':' data-i18n-skip'}>${personal?'个人专属':escapeHTML(project?.name||item.projectId)}</small></div><span class="mcp-installed-badge ${item.marketId?'is-market':'is-custom'}">${item.marketId?'市场':'自定义'}</span></div><p${item.description?' data-i18n-skip':''}>${escapeHTML(item.description||'暂无说明')}</p><div class="mcp-card-meta"><span>${mcpAuthSummary(item)}</span><span>${escapeHTML(item.transport||'stdio')}</span></div><div class="mcp-card-actions"><div class="mcp-action-buttons">${test}${item.marketId?'':`<button class="button ghost small" type="button" data-mcp-edit="${id}">修改</button>`}<button class="button ghost small danger" type="button" data-mcp-remove="${id}">移除</button></div></div>${debug}</article>`;
  }).join('');
  grid.innerHTML=catalog+(cards||(query?'<div class="mcp-market-empty"><b>没有匹配的 MCP</b><p>换个关键词试试。</p></div>':`<div class="mcp-market-empty"><b>当前范围还没有 MCP</b><p>${lfT(`点击右上角「添加 MCP」，${personal?'创建个人专属配置':'为本项目接入工具'}。`,personal?'Click “Add MCP” in the top right to create a personal MCP configuration.':'Click “Add MCP” in the top right to connect tools for this project.')}</p></div>`));
  if(cards)grid.insertAdjacentHTML('beforeend',pagerHTML('mcp',pagedMCP));
  bindMCPLogoFallbacks(grid);
  grid.querySelectorAll('[data-mcp-install]').forEach(button=>button.onclick=()=>installMarketMCP(button.dataset.mcpInstall,button));
  grid.querySelectorAll('[data-mcp-edit]').forEach(button=>button.onclick=()=>openCustomMCPModal(state.data.mcpServers.find(item=>item.id===button.dataset.mcpEdit)));
  grid.querySelectorAll('[data-mcp-probe]').forEach(button=>button.onclick=()=>probeInstalledMCP(button.dataset.mcpProbe,button));
  grid.querySelectorAll('[data-mcp-remove]').forEach(button=>button.onclick=()=>removeInstalledMCP(button.dataset.mcpRemove,button));
  bindPager(grid);
}
async function removeInstalledMCP(id,button){
  if(!await afConfirm({title:'移除 MCP 确认',message:'移除后，引用这个 MCP 的角色将无法再调用它。确定移除？',confirmText:'确认移除',isDanger:true}))return;
  button.disabled=true;
  try{await api(`/api/mcp-servers?id=${encodeURIComponent(id)}`,{method:'DELETE'});state.data.mcpServers=state.data.mcpServers.filter(item=>item.id!==id);renderMCPManagement();renderAgents();toast('MCP 已移除','ok')}catch(e){toast(e.message,'err');button.disabled=false}
}
