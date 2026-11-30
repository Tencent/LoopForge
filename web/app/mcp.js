// 平台 MCP 目录（/api/mcp-market）不再作为独立「市场」页展示，但它仍是
// 通用模板角色的可选 MCP、市场 ID/别名映射和 LOOP 依赖预检的数据来源，
// 所以启动后和进入相关页面时都要保证加载过一次；失败时允许下次重试。
// UI diagnostics are locale-specific; protocol identifiers and imported values remain unchanged.
function mcpCopy(zh,vi){return typeof window!=='undefined'&&window.lfLang?.()==='vi'?vi:zh}
function mcpVI(){return typeof window!=='undefined'&&window.lfLang?.()==='vi'}
let mcpMarketCatalogRequest=null;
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
  return `<section class="mcp-catalog-suggest" aria-label="平台目录"><div><b>平台目录</b><span>通用模板按名称绑定这些 MCP，添加到本项目后即可使用。</span></div><div class="mcp-catalog-actions">${items.map(item=>`<button class="button ghost small" type="button" data-mcp-install="${escapeHTML(item.id)}">＋ <span data-i18n-skip>${escapeHTML(item.name)}</span></button>`).join('')}</div></section>`;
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
  return [item.id,item.name,item.description,item.category,item.url,item.marketId,...(item.tags||[]),...(item.aliases||[])].join(' ').toLowerCase();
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
  if(!mcpImportPlainObject(value))throw new Error(mcpCopy(`${field} 必须是 JSON 对象`,`${field} phải là đối tượng JSON`));
  const out={};for(const [key,item] of Object.entries(value)){if(item==null)continue;if(typeof item==='object')throw new Error(mcpCopy(`${field}.${key} 必须是字符串`,`${field}.${key} phải là chuỗi`));out[key]=String(item)}return out;
}
function mcpImportStringList(value,field){
  if(value==null)return [];
  if(!Array.isArray(value))throw new Error(mcpCopy(`${field} 必须是 JSON 数组`,`${field} phải là mảng JSON`));
  return value.map((item,index)=>{if(typeof item!=='string')throw new Error(mcpCopy(`${field}[${index}] 必须是字符串`,`${field}[${index}] phải là chuỗi`));return item});
}
function mcpImportedURL(value){
  const text=String(value||'').trim(),markdown=text.match(/^\[[^\]]+\]\((https?:\/\/[^)\s]+)\)$/i);return markdown?markdown[1]:text;
}
function mcpNormalizeImportedServer(raw,key=''){
  if(!mcpImportPlainObject(raw))throw new Error(mcpCopy('MCP server 配置必须是 JSON 对象','Cấu hình MCP server phải là đối tượng JSON'));
  const nested=mcpImportPlainObject(raw.stdio)?raw.stdio:(mcpImportPlainObject(raw.http)?raw.http:{}),value={...raw,...nested};
  let transport=String(value.transport||value.type||'').trim().toLowerCase();
  if(['streamable-http','streamable_http','sse'].includes(transport))transport='http';
  if(!transport)transport=value.url?'http':'stdio';
  if(!['http','stdio'].includes(transport))throw new Error(mcpCopy(`不支持的 MCP transport：${transport}`,`MCP không hỗ trợ phương thức truyền: ${transport}`));
  const id=String(value.id||key||'').trim(),name=String(value.name||id||'').trim();
  if(!id)throw new Error(mcpCopy('mcp.json 中的 server 缺少标识','Server trong mcp.json thiếu ID'));
  const args=value.args==null?[]:value.args;if(!Array.isArray(args))throw new Error(mcpCopy(`${id}.args 必须是数组`,`${id}.args phải là mảng`));
  const timeout=Number(value.timeoutSec??value.toolTimeoutSec??60);
  if(!Number.isFinite(timeout)||timeout<0||timeout>600)throw new Error(mcpCopy(`${id}.timeoutSec 需在 0–600 之间`,`${id}.timeoutSec phải nằm trong khoảng 0–600`));
  const server={id,name:name||id,description:String(value.description||''),transport,timeoutSec:timeout,url:mcpImportedURL(value.url),authType:String(value.authType||''),headers:mcpImportStringMap(value.headers,'headers'),command:String(value.command||''),args:args.map(item=>String(item)),installScript:String(value.installScript||''),workingDirectory:String(value.workingDirectory??value.cwd??''),pathEntries:mcpImportStringList(value.pathEntries,'pathEntries'),environment:mcpImportStringMap(value.environment??value.env,'env')};
  if(transport==='http'&&!server.url)throw new Error(mcpCopy(`${id} 缺少 HTTP URL`,`${id} thiếu HTTP URL`));
  if(transport==='stdio'&&!server.command)throw new Error(mcpCopy(`${id} 缺少 command`,`${id} thiếu command`));
  return server;
}
function mcpImportCandidates(payload){
  if(!mcpImportPlainObject(payload)&&!Array.isArray(payload))throw new Error(mcpCopy('mcp.json 顶层必须是对象或数组','Dữ liệu gốc mcp.json phải là đối tượng hoặc mảng'));
  const root=mcpImportPlainObject(payload)?(payload.mcpServers??payload.servers??payload):payload;
  if(Array.isArray(root)){if(!root.length)throw new Error(mcpCopy('mcp.json 中没有 server','mcp.json không có server'));return root.map((item,index)=>mcpNormalizeImportedServer(item,item?.id||`server-${index+1}`))}
  if(!mcpImportPlainObject(root))throw new Error(mcpCopy('mcpServers / servers 必须是对象或数组','mcpServers / servers phải là đối tượng hoặc mảng'));
  if(root.command||root.url||root.stdio||root.http)return [mcpNormalizeImportedServer(root,root.id||'mcp-server')];
  const entries=Object.entries(root).filter(([,item])=>mcpImportPlainObject(item));
  if(!entries.length)throw new Error(mcpCopy('mcp.json 中没有可识别的 server','Không tìm thấy server hợp lệ trong mcp.json'));
  return entries.map(([key,item])=>mcpNormalizeImportedServer(item,key));
}
function mcpParseJSONText(raw){
  let text=String(raw||'').replace(/\u00a0/g,' ').trim();if(!text)throw new Error(mcpCopy('请先粘贴 mcp.json 配置','Hãy dán cấu hình mcp.json trước'));
  const fence=text.match(/^```(?:json)?\s*([\s\S]*?)\s*```$/i);if(fence)text=fence[1].trim();
  try{return JSON.parse(text)}catch{}
  const fragment=text.replace(/;\s*$/,'').replace(/,\s*$/,'');
  try{return JSON.parse(`{${fragment}}`)}catch{throw new Error(mcpCopy('无法解析配置：请检查 JSON 引号、逗号和括号','Không phân tích được cấu hình: hãy kiểm tra dấu nháy, dấu phẩy và dấu ngoặc JSON'))}
}
function mcpApplyImportedServer(server){
  const form=$('#customMcpForm');if(!form)return;
  if(!state.editingMCPId)form.elements.id.value=server.id;
  form.elements.name.value=server.name;form.elements.description.value=server.description;form.elements.transport.value=server.transport;form.elements.timeoutSecHttp.value=server.timeoutSec;form.elements.timeoutSecStdio.value=server.timeoutSec;form.elements.url.value=server.url;form.elements.authType.value=server.authType;form.elements.command.value=server.command;form.elements.args.value=server.args.join('\n');form.elements.installScript.value=server.installScript;form.elements.workingDirectory.value=server.workingDirectory;form.elements.pathEntries.value=server.pathEntries.join('\n');
  mcpRenderKV('headers',server.headers);mcpRenderKV('environment',server.environment);mcpSetTransport(server.transport);
}
async function importMCPJSONText(text){
  const candidates=mcpImportCandidates(mcpParseJSONText(text));let selected=candidates[0];
  if(candidates.length>1){
    const listing=candidates.map((item,index)=>mcpCopy(`${index+1}. ${item.id}（${item.transport}）`,`${index+1}. ${item.id} (${item.transport})`)).join(mcpCopy('；','; '));
    const choice=await afPrompt({title:mcpCopy('选择要导入的 MCP','Chọn MCP cần nhập'),messageLocalized:mcpVI(),message:mcpCopy(`粘贴内容包含 ${candidates.length} 个 server：${listing}`,`Nội dung đã dán có ${candidates.length} server: ${listing}`),label:mcpCopy('输入序号或标识','Nhập số thứ tự hoặc ID'),defaultValue:'1'});
    if(choice==null)return;
    const trimmed=choice.trim(),index=/^\d+$/.test(trimmed)?Number(trimmed)-1:-1;selected=index>=0?candidates[index]:candidates.find(item=>item.id===trimmed);
    if(!selected)throw new Error(mcpCopy('没有找到指定的 MCP server','Không tìm thấy MCP server đã chọn'));
  }
  mcpApplyImportedServer(selected);toast(mcpCopy(`已从 mcp.json 填入 ${selected.name}`,`Đã điền cấu hình ${selected.name} từ mcp.json`),'ok',2600,mcpVI());
}
function openCustomMCPModal(item=null){
  const form=$('#customMcpForm'),editing=Boolean(item?.id);state.editingMCPId=editing?item.id:'';form.reset();
  const jsonImport=$('#mcpJsonImport');if(jsonImport)jsonImport.open=false;
  form.elements.scope.value=editing?item.scope:state.mcpScope;form.elements.id.value=editing?item.id:'';form.elements.name.value=editing?item.name||'':'';form.elements.transport.value=editing?item.transport||'http':'http';form.elements.description.value=editing?item.description||'':'';form.elements.authType.value=editing?item.authType||'':'';form.elements.timeoutSecHttp.value=editing?item.timeoutSec||60:60;form.elements.timeoutSecStdio.value=editing?item.timeoutSec||60:60;form.elements.url.value=editing?item.url||'':'';form.elements.command.value=editing?item.command||'':'';form.elements.args.value=editing?(item.args||[]).join('\n'):'';form.elements.installScript.value=editing?item.installScript||'':'';form.elements.workingDirectory.value=editing?item.workingDirectory||'':'';form.elements.pathEntries.value=editing?(item.pathEntries||[]).join('\n'):'';
  mcpRenderKV('environment',editing?item.environment||{}:{});mcpRenderKV('headers',editing?item.headers||{}:{});mcpSetTransport(form.elements.transport.value);mcpUpdateFileSummary(null,editing?item.fileRefs||[]:[]);
  form.elements.scope.disabled=editing;form.elements.id.disabled=editing;$('#customMcpTitle').textContent=editing?'修改自定义 MCP':'添加自定义 MCP';$('#customMcpSubmit').textContent=editing?'保存修改':'添加 MCP';$('#customMcpModal').classList.add('open');setTimeout(()=>form.elements.name.focus(),0)
}
function mcpSetTransport(value){
  $$('[data-mcp-http]').forEach(el=>el.hidden=value!=='http');$$('[data-mcp-stdio]').forEach(el=>el.hidden=value!=='stdio');
  const form=$('#customMcpForm');if(!form)return;form.elements.url.required=value==='http';form.elements.command.required=value==='stdio';
}
function mcpEditor(kind){return $(kind==='headers'?'#mcpHeadersEditor':'#mcpEnvironmentEditor')}
function prepareMCPFormHints(){
  const form=$('#customMcpForm'),args=form?.elements?.args,cwd=form?.elements?.workingDirectory,advanced=form?.querySelector('[data-mcp-stdio] details.mcp-advanced');if(!form||!args||!cwd||!advanced)return;
  const addHelp=(label,title)=>{if(label?.querySelector('.field-help'))return;const help=document.createElement('span');help.className='field-help';help.tabIndex=0;help.textContent='?';help.title=title;help.setAttribute('aria-label',title);label.append(' ',help)};
  args.placeholder='server.py\n--stdio';addHelp(args.previousElementSibling,'文件路径相对于上传内容根目录。例如上传根目录中有 server.py，这里填写 server.py。');
  const cwdLabel=cwd.previousElementSibling;cwd.placeholder='通常留空；例如 packages/my-mcp';addHelp(cwdLabel,'通常留空。上传 MCP 时相对于上传内容根目录，仅在入口程序依赖子目录作为当前目录时填写。');
  const envLabel=Array.from(advanced.children).find(el=>el.tagName==='LABEL'&&el.textContent.includes('Environment Variables'));if(!envLabel)return;
  advanced.insertBefore(cwdLabel,envLabel);advanced.insertBefore(cwd,envLabel);let hint=advanced.querySelector('[data-mcp-cwd-hint]');if(!hint){hint=document.createElement('div');hint.className='json-help';hint.dataset.mcpCwdHint='';hint.textContent='上传文件时默认以内容根目录启动；这里填写的目录也相对于该根目录。';advanced.insertBefore(hint,envLabel)}
  if(!form.elements.pathEntries){const label=document.createElement('label');label.textContent='额外 PATH 目录 ';const small=document.createElement('small');small.textContent='每行一个，相对 $PREFIX';label.appendChild(small);const input=document.createElement('textarea');input.name='pathEntries';input.rows=3;input.placeholder='通常留空，例如 tools/bin';const help=document.createElement('div');help.className='json-help';help.textContent='npm、pip、Go、Cargo、Composer、Ruby 等常见目录已由平台自动加入 PATH；只有自定义安装目录才需要填写。';advanced.insertBefore(label,envLabel);advanced.insertBefore(input,envLabel);advanced.insertBefore(help,envLabel)}
}
function mcpRenderKV(kind,values){const root=mcpEditor(kind);if(!root)return;root.innerHTML='';Object.entries(values||{}).forEach(([key,value])=>mcpAddKVRow(kind,key,value));}
function mcpAddKVRow(kind,key='',value=''){const root=mcpEditor(kind);if(!root)return;const row=document.createElement('div');row.className='kv-editor-row';row.innerHTML=`<input data-kv-key placeholder="KEY" value="${escapeHTML(key)}"><input data-kv-value placeholder="VALUE" value="${escapeHTML(value)}"><button type="button" class="button ghost small" data-mcp-kv-del>删除</button>`;root.appendChild(row);}
function mcpCollectKV(kind){const out={};mcpEditor(kind)?.querySelectorAll('.kv-editor-row').forEach(row=>{const key=row.querySelector('[data-kv-key]')?.value.trim()||'';if(key)out[key]=row.querySelector('[data-kv-value]')?.value||''});return out}
function mcpUpdateFileSummary(files,refs=[]){const count=files?.length||refs.length;const el=$('#mcpFileSummary');if(el)el.textContent=count?`${count} 个文件${files?.length?'待上传':'已保存'}`:'未上传文件';}
async function uploadMCPSelection(id){
  const folder=$('#mcpFolderPick'),zip=$('#mcpZipPick'),files=folder?.files?.length?folder.files:zip?.files;if(!files?.length)return null;
  const body=new FormData();for(const file of files){body.append('files',file,file.name);body.append('paths',file.webkitRelativePath||file.name)}
  return api(`/api/mcp-servers/${encodeURIComponent(id)}/files`,{method:'POST',body});
}
async function saveCustomMCP(e){
	e.preventDefault();const form=e.currentTarget,button=form.querySelector('button[type="submit"]'),wasEditing=Boolean(state.editingMCPId);button.disabled=true;button.textContent=wasEditing?'保存中…':'添加中…';
  try{
    const transport=form.elements.transport.value,server={id:form.elements.id.value.trim(),name:form.elements.name.value.trim(),description:form.elements.description.value.trim(),transport,timeoutSec:Number((transport==='http'?form.elements.timeoutSecHttp:form.elements.timeoutSecStdio).value||60)};
    if(transport==='http')Object.assign(server,{authType:form.elements.authType.value,url:form.elements.url.value.trim(),headers:mcpCollectKV('headers')});
    else Object.assign(server,{command:form.elements.command.value.trim(),args:lines(form.elements.args.value),installScript:form.elements.installScript.value,workingDirectory:form.elements.workingDirectory.value.trim(),pathEntries:lines(form.elements.pathEntries.value),environment:mcpCollectKV('environment')});
    const editing=state.editingMCPId&&state.data.mcpServers.find(item=>item.id===state.editingMCPId);
    let saved;
    if(editing){Object.assign(server,{id:editing.id,scope:editing.scope,projectId:editing.projectId||'',ownerUserId:editing.ownerUserId||0,marketId:'',iconUrl:''});saved=await api('/api/mcp-servers',{method:'PUT',body:JSON.stringify(server)});toast('自定义 MCP 已更新','ok')}
    else{const scope=form.elements.scope.value;saved=await api('/api/mcp-servers/custom',{method:'POST',body:JSON.stringify({server,scope,projectId:scope==='project'?state.projectFilter:''})});state.mcpScope=scope;state.mcpTab='installed';toast('自定义 MCP 已添加','ok')}
    if(transport==='stdio'){const uploaded=await uploadMCPSelection(saved.id);if(uploaded)saved=uploaded}
    const index=state.data.mcpServers.findIndex(item=>item.id===saved.id);if(index>=0)state.data.mcpServers[index]=saved;else state.data.mcpServers.push(saved);
    state.editingMCPId='';$('#customMcpModal').classList.remove('open');renderMCPManagement();renderAgents()
	}catch(err){toast(err.message,'err')}finally{button.disabled=false;button.textContent=wasEditing?'保存修改':'添加 MCP'}
}
// Translate complete UI sentences at the rendering boundary; never translate project/user names.
function mcpScopeDescription(personal, name){
  if(typeof window!=='undefined'&&window.lfLang?.()==='vi')return personal?`Chỉ ${name} có thể xem.`:`Được thêm vào dự án “${name}”; không xuất hiện ở dự án khác.`;
  return personal?`仅 ${name} 可见。`:`添加到「${name}」，不会出现在其他项目中。`;
}
// Keep user-supplied project names verbatim; only the no-project state is UI copy.
function mcpProjectScopeHint(project){
  if(!project)return window.lfT('未选择项目，请先选择项目以添加 MCP。','No project selected. Choose a project before adding MCP.','Chưa chọn dự án. Hãy chọn dự án trước khi thêm MCP.');
  return mcpScopeDescription(false,project.name||project.id);
}
function mcpEmptyDescription(personal){
  if(typeof window!=='undefined'&&window.lfLang?.()==='vi')return personal?'Nhấp “Thêm MCP” ở góc trên bên phải để tạo cấu hình cá nhân.':'Nhấp “Thêm MCP” ở góc trên bên phải để kết nối công cụ cho dự án này.';
  return `点击右上角「添加 MCP」，${personal?'创建个人专属配置':'为本项目接入工具'}。`;
}
function renderMCPManagement(){
  const grid=$('#mcpMarketGrid'),hint=$('#mcpScopeHint');if(!grid||!hint)return;
  state.mcpTab='installed';
  const personal=state.mcpScope==='personal';
  const scopeSelect=$('#mcpScopeSelect');if(scopeSelect&&scopeSelect.value!==state.mcpScope)scopeSelect.value=state.mcpScope;
  const project=currentProject(),installed=scopedMCPInstallations(),query=state.mcpQuery;
  const matchedInstalled=installed.filter(item=>mcpMatchesQuery(item,query));
  const installedCount=$('#mcpInstalledCount');
  if(installedCount)installedCount.textContent=String(matchedInstalled.length);
  const owner=personal?(userDisplay(state.currentUser)||lfT('当前用户','you','bạn')):(project?.name||lfT('未选择项目','no project selected','chưa chọn dự án'));
  hint.innerHTML=personal?`<b>个人 MCP</b><span data-i18n-data>${escapeHTML(lfT(`仅 ${owner} 可见。`,`Only visible to ${owner}.`,`Chỉ ${owner} có thể xem.`))}</span>`:`<b>项目 MCP</b><span data-i18n-data>${escapeHTML(lfT(`添加到「${owner}」，不会出现在其他项目中。`,`Added to "${owner}"; it won't appear in other projects.`,`Thêm vào “${owner}”; không hiển thị ở dự án khác.`))}</span>`;
  if(personal&&(!state.currentUser||state.currentUser.isGuest)){grid.innerHTML='<div class="mcp-market-empty"><b>登录后才能管理个人 MCP</b><p>项目级 MCP 仍可在当前项目中管理。</p></div>';return}
  const pagedMCP=paginateList('mcp',matchedInstalled);
  const catalog=personal?'':mcpCatalogSuggestionsHTML(installed,query);
  const cards=pagedMCP.items.map(item=>`<article class="mcp-market-card is-installed"><div class="mcp-card-head"><span class="mcp-card-logo">${mcpMarketLogo(item)}</span><div><h3 data-i18n-skip>${escapeHTML(item.name)}</h3><small${personal?'':' data-i18n-skip'}>${personal?window.lfT('个人专属','Personal','Cá nhân'):escapeHTML(project?.name||item.projectId)}</small></div><span class="mcp-installed-badge ${item.marketId?'is-market':'is-custom'}">${item.marketId?'市场':'自定义'}</span></div><p${item.description?' data-i18n-skip':''}>${escapeHTML(item.description||window.lfT('暂无说明','No description','Chưa có mô tả'))}</p><div class="mcp-card-meta">${item.authType==='github-token'?'<span>GitHub 令牌认证</span>':'<span>自定义认证</span>'}<span>${escapeHTML(item.transport||'http')}</span></div><div class="mcp-card-actions"><div class="mcp-action-buttons">${item.marketId?'':`<button class="button ghost small" type="button" data-mcp-edit="${escapeHTML(item.id)}">修改</button>`}<button class="button ghost small danger" type="button" data-mcp-remove="${escapeHTML(item.id)}">移除</button></div></div></article>`).join('');
  grid.innerHTML=catalog+(cards||(query?'<div class="mcp-market-empty"><b>没有匹配的 MCP</b><p>换个关键词试试。</p></div>':`<div class="mcp-market-empty"><b>当前范围还没有 MCP</b><p>点击右上角「添加 MCP」，${personal?'创建个人专属配置':'为本项目接入工具'}。</p></div>`));
  if(cards)grid.insertAdjacentHTML('beforeend',pagerHTML('mcp',pagedMCP));
  bindMCPLogoFallbacks(grid);
  grid.querySelectorAll('[data-mcp-install]').forEach(button=>button.onclick=()=>installMarketMCP(button.dataset.mcpInstall,button));
  grid.querySelectorAll('[data-mcp-edit]').forEach(button=>button.onclick=()=>openCustomMCPModal(state.data.mcpServers.find(item=>item.id===button.dataset.mcpEdit)));
  grid.querySelectorAll('[data-mcp-remove]').forEach(button=>button.onclick=()=>removeInstalledMCP(button.dataset.mcpRemove,button));
  bindPager(grid);
}
async function removeInstalledMCP(id,button){
  if(!await afConfirm({title:'移除 MCP 确认',message:'移除后，引用这个 MCP 的角色将无法再调用它。确定移除？',confirmText:'确认移除',isDanger:true}))return;
  button.disabled=true;
  try{await api(`/api/mcp-servers?id=${encodeURIComponent(id)}`,{method:'DELETE'});state.data.mcpServers=state.data.mcpServers.filter(item=>item.id!==id);renderMCPManagement();renderAgents();toast('MCP 已移除','ok')}catch(e){toast(e.message,'err');button.disabled=false}
}
