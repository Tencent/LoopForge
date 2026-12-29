// Project-side import for LoopHub packages. Parse locally, send only portable
// fields, and wait for an explicit confirmation before writing to the catalog.
const LOOP_IMPORT_LIMIT=1024*1024;
const LOOP_NEW_SANDBOX='__loophub_build__';

function parseLoopPackage(text){
  const t=lfT;
  if(new TextEncoder().encode(text).length>LOOP_IMPORT_LIMIT)throw Error(t('模板包不能超过 1 MB。','The package must be at most 1 MB.'));
  let raw;
  try{raw=JSON.parse(text.replace(/^\uFEFF/,''))}
  catch{throw Error(t('JSON 格式有误，请检查括号、引号和逗号。','Invalid JSON. Check the brackets, quotes and commas.'))}
  if(raw?.metadata?.schemaVersion!=null&&raw.metadata.schemaVersion!==1)
    throw Error(t('暂不支持此模板版本。','Unsupported template version.'));
  const w=raw?.Workflow;
  if(!w||!Array.isArray(w.nodes)||!w.nodes.length||!Array.isArray(w.edges)){
    throw Error(t('请选择包含 Workflow、nodes 和 edges 的 LOOP 模板包。','Select a LOOP package with Workflow, nodes and edges.'));
  }
  const valid=v=>typeof v==='string'&&v.trim();
  const fields=(src,keys)=>Object.fromEntries(keys.split(' ').filter(k=>src[k]!=null).map(k=>[k,src[k]]));
  const list=(rows,key,keys)=>{
    const seen=new Set();
    if(!Array.isArray(rows))throw Error(t(`${key} 应为数组。`,`${key} must be an array.`));
    return rows.map(row=>{
      if(!valid(row?.id)||!valid(row.name)||seen.has(row.id))throw Error(t(`${key} 中的标识重复或缺少名称。`,`Check IDs and names in ${key}.`));
      seen.add(row.id);
      return fields(row,'id name '+keys);
    });
  };
  const MCPServers=list(raw.MCPServers??[],'MCPServers','description required type tools');
  for(const m of MCPServers){
    m.tools??=[];
    if(!['standard','business','private'].includes(m.type)||typeof m.required!=='boolean'||!Array.isArray(m.tools)||
      m.tools.some(x=>!valid(x?.name)||!['read','write'].includes(x.access)||x.parameters!=null&&(typeof x.parameters!=='object'||Array.isArray(x.parameters)||!Object.values(x.parameters).every(valid))))
      throw Error(t('请检查 MCP 工具声明。','Invalid MCP declaration.'));
    m.tools=m.tools.map(x=>fields(x,'name access parameters'));
  }
  const box=raw.Sandbox;
  let Sandbox;
  if(box!=null){
    if(!valid(box.name)||box.driver!=='docker'||!Array.isArray(box.tools??[])||!(box.tools??[]).every(valid))
      throw Error(t('请检查 Docker 沙箱声明。','Invalid Docker sandbox.'));
    Sandbox={name:box.name,driver:'docker',tools:box.tools??[]};
    if(box.dockerfile){
      const files=box.dockerfile.files??{};
      if(!valid(box.dockerfile.content)||typeof files!=='object'||Array.isArray(files)||Object.values(files).some(x=>typeof x!=='string'))
        throw Error(t('请检查 Dockerfile 和构建文件。','Invalid Dockerfile or build files.'));
      Sandbox.dockerfile={content:box.dockerfile.content,files};
    }
  }
  const Agents=list(raw.Agents??[],'Agents','prompt description rules skills mcpServers executorId loop verification');
  const Rules=list(raw.Rules??[],'Rules','content priority description');
  const Skills=list(raw.Skills??[],'Skills','content description files');
  if(raw.Skills?.some(s=>s.fileRefs?.length))
    throw Error(t('技能包含外部文件，请提供完整文本或改为绑定项目技能。','Bundle the complete skill text or link a project skill.'));
  for(const s of Skills){
    if(s.files==null)continue;
    if(Array.isArray(s.files)||typeof s.files!=='object'||s.content||!valid(s.files['SKILL.md'])||Object.keys(s.files).length>500||
      Object.entries(s.files).some(([path,body])=>typeof body!=='string'||body.includes('\0')||path!==path.trim()||
        /[:\\\0]/.test(path)||path.split('/').some(x=>!x||x==='.'||x==='..')))
      throw Error(t('技能需要 SKILL.md 和有效的相对文件路径。','Provide SKILL.md and valid relative file paths.'));
  }
  if(Rules.some(r=>!valid(r.content)))throw Error(t('随包规则缺少正文。','Bundled rules must include their content.'));
  if(Skills.some(s=>s.content!=null&&typeof s.content!=='string'))throw Error(t('技能正文必须是文本。','Skill content must be text.'));
  if(raw.Agents?.some(a=>a.hooks?.length||a.interventions?.length)||w.nodes.some(n=>n?.approvers||n?.credentialEnv))
    throw Error(t('包含无法移植的 Hook、审批限制或凭据绑定，请先在原流程中核对。','Review nonportable hooks, approval settings or credentials first.'));
  for(const a of Agents){
    if(a.loop)a.loop=fields(a.loop,'enabled maxIterations exitCondition onExhausted feedbackPrompt');
    if(a.verification!=null){
      if(!Array.isArray(a.verification)||a.verification.some(g=>!valid(g?.name)||g.commands!=null&&(!Array.isArray(g.commands)||!g.commands.every(valid))))
        throw Error(t('请检查角色的门禁命令。','Invalid verification gate.'));
      a.verification=a.verification.map(g=>fields(g,'id name mode stage commands required onFailure executionScope'));
    }
    a.executorId??='';
    if(typeof a.executorId!=='string'||['rules','skills','mcpServers'].some(k=>a[k]!=null&&(!Array.isArray(a[k])||!a[k].every(valid)))){
      throw Error(t(`请检查角色「${a.name}」的执行器和依赖。`,`Check the executor and dependencies of ${a.name}.`));
    }
  }
  if(raw.metadata?.schemaVersion===1&&Agents.some(a=>a.mcpServers?.some(key=>!MCPServers.some(m=>m.id===key))))
    throw Error(t('模板缺少引用的 MCP 声明。','Missing MCP declaration.'));
  const nodes=list(w.nodes,'nodes','type agentId nodePrompt taskPrompt script scriptLanguage executionScope position maxAttempts maxReworks rejectTo artifactOutputs onFailure retryStrategy joinRule defaultTarget');
  const ids=new Set(nodes.map(n=>n.id)),roles=new Set(Agents.map(a=>a.id));
  for(const n of nodes){
    if(!['agent','approval','script'].includes(n.type))throw Error(t(`暂不支持「${n.name}」的节点类型。`,`Unsupported node type for ${n.name}.`));
    if(n.type==='agent'&&!roles.has(n.agentId))throw Error(t(`节点「${n.name}」缺少对应的角色定义。`,`Missing role for ${n.name}.`));
    if(n.type==='script'&&!valid(n.script))throw Error(t(`「${n.name}」缺少脚本。`,`Missing script for ${n.name}.`));
    if(n.rejectTo&&!ids.has(n.rejectTo))throw Error(t(`「${n.name}」的打回目标不存在。`,`Unknown rework target for ${n.name}.`));
  }
  const targets=new Map(nodes.map(n=>[n.id,[]])),degree=new Map(nodes.map(n=>[n.id,0]));
  const edges=w.edges.map(edge=>{
    if(!ids.has(edge?.source)||!ids.has(edge?.target))throw Error(t('连线引用了不存在的节点。','An edge references a missing node.'));
    targets.get(edge.source).push(edge.target);
    degree.set(edge.target,degree.get(edge.target)+1);
    return fields(edge,'id source target when condition');
  });
  const ordered=[...ids].filter(id=>!degree.get(id));
  for(const id of ordered){
    for(const target of targets.get(id)){
      degree.set(target,degree.get(target)-1);
      if(!degree.get(target))ordered.push(target);
    }
  }
  if(ordered.length!==nodes.length)throw Error(t('流程连线不能成环，请使用 rejectTo 指定打回节点。','Use rejectTo for rework instead of a cycle.'));
  return {Workflow:{...fields(w,'name description tags'),nodes,edges},Agents,Rules,Skills,MCPServers,Sandbox,
    metadata:raw.metadata?.schemaVersion===1?{schemaVersion:1}:undefined};
}

// Each node owns its choice even if two nodes share the same role or CLI.
// Unassigned roles stay available in the role reader.
function loopImportRows(pkg,data,previous=[]){
  const roles=new Map(pkg.Agents.map(a=>[a.id,a]));
  const unused=new Set(roles.keys());
  const saved=new Map(previous.filter(r=>r.nodeId).map(row=>[row.nodeId,row]));
  const spare=new Map(previous.filter(r=>!r.nodeId).map(row=>[row.roleId,row]));
  function row(roleId,nodeId){
    const prior=saved.get(nodeId);
    if(prior&&prior.roleId===roleId)return prior;
    if(spare.has(roleId))return {...spare.get(roleId),nodeId};
    const key=roles.get(roleId).executorId;
    const match=data.executors.find(e=>e.id===key||e.kind===key);
    return {id:match?.id||'',model:'',roleId,nodeId};
  }
  const rows=pkg.Workflow.nodes.filter(n=>n.type==='agent').map(n=>{
    unused.delete(n.agentId);
    return row(n.agentId,n.id);
  });
  for(const id of unused)rows.push(row(id));
  return rows;
}

// The v1 API resolves an opaque executor key on each imported role. Keep
// original keys and IDs whenever possible. Only split a role when two of its
// nodes actually require different runtime settings.
function loopImportPlan(pkg,rows){
  const roles=new Map(pkg.Agents.map(a=>[a.id,a]));
  const nodes=new Map(pkg.Workflow.nodes.map(n=>[n.id,n]));
  const choices=new Map(),variants=new Map(),bindings=new Map(),aliases=new Map();
  const used=new Set(pkg.Agents.flatMap(a=>[a.id,a.executorId]));
  let serial=0;
  const unique=()=>{
    let id;
    do{id='loop-import-'+(++serial)}while(used.has(id));
    used.add(id);
    return id;
  };
  for(const row of rows){
    const role=roles.get(row.roleId),model=row.model.trim();
    const signature=JSON.stringify([role.executorId,row.id,model]);
    let key=aliases.get(signature);
    if(key===undefined){
      key=choices.has(role.executorId)?unique():role.executorId;
      choices.set(key,{id:row.id,model});
      aliases.set(signature,key);
    }
    if(!variants.has(role.id))variants.set(role.id,new Map());
    const list=variants.get(role.id);
    if(!list.has(key)){
      const copy=list.size?{id:unique(),name:role.name+' · '+nodes.get(row.nodeId).name}:{};
      list.set(key,{...role,...copy,executorId:key});
    }
    if(row.nodeId)bindings.set(row.nodeId,list.get(key).id);
  }
  const Agents=pkg.Agents.flatMap(a=>[...variants.get(a.id).values()]);
  const Workflow={...pkg.Workflow,nodes:pkg.Workflow.nodes.map(n=>n.type==='agent'?{...n,agentId:bindings.get(n.id)}:n)};
  return {package:{...pkg,Agents,Workflow},executors:Object.fromEntries(choices)};
}

function loopImportResources(pkg,projectId,data){
  const choices=type=>(data[type]||[]).filter(x=>type==='mcpServers'
    ?x.scope==='project'&&x.projectId===projectId
    :!x.projectId||x.projectId===projectId||x.shared);
  const executors=loopImportRows(pkg,data);
  const resources=[];
  for(const type of ['mcpServers','skills','rules']){
    const options=choices(type);
    const included=type==='skills'?pkg.Skills:type==='rules'?pkg.Rules:[];
    const bundled=new Map(included.map(x=>[x.id,x]));
    for(const key of new Set(pkg.Agents.flatMap(a=>a[type]||[]))){
      const asset=bundled.get(key);
      if(asset?.content?.trim()||asset?.files?.['SKILL.md'])continue;
      const spec=type==='mcpServers'?pkg.MCPServers.find(m=>m.id===key):null;
      const candidates=options.filter(x=>x.id===key||x.marketId===key||type==='mcpServers'&&x.marketId===key.replace(/-mcp$/,''));
      const manual=type==='mcpServers'&&(!spec||spec.type!=='standard'||spec.tools.some(tool=>tool.access==='write'));
      const same=!manual&&candidates.length===1?candidates[0]:null;
      resources.push({type,key,name:spec?.name||asset?.name||key,options,id:same?.id||'',spec});
    }
  }
  return {executors,resources,sandboxes:choices('sandboxes').filter(s=>!pkg.Sandbox||s.driver===pkg.Sandbox.driver)};
}

function loopImportPayload(draft){
  const {pkg,projectId,name,sandbox,executors,resources}=draft;
  const bindings={rules:Object.create(null),skills:Object.create(null),mcpServers:Object.create(null)};
  for(const row of resources)bindings[row.type][row.key]=row.id;
  const createSandbox=sandbox===LOOP_NEW_SANDBOX;
  return {...loopImportPlan(pkg,executors),projectId,name:name.trim(),sandboxProfileId:createSandbox?'':sandbox,bindings,
    createSandbox,reviewed:!!draft.reviewed,confirmedWrites:!!draft.confirmedWrites};
}

// The login form returns to the home page. Retain only the import route for
// this tab, never the template, and consume it once on return from login.
function restoreLoopImportRoute(){
  const key='loopforge.pendingImport';
  try{
    const pending=JSON.parse(sessionStorage.getItem(key)||'null');
    sessionStorage.removeItem(key);
    if(!location.hash&&pending?.until>Date.now()&&/^#\/sops\/import(?:\?|$)/.test(pending.hash)){
      history.replaceState(history.state,'',location.pathname+location.search+pending.hash);
    }
  }catch{/* Manual file import remains available without session storage. */}
}
function rememberLoopImportRoute(){
  if(!/^#\/sops\/import(?:\?|$)/.test(location.hash))return;
  try{sessionStorage.setItem('loopforge.pendingImport',JSON.stringify({hash:location.hash,until:Date.now()+120000}))}catch{}
}

// Only the selected document is mounted. Navigation and canvas positions
// stay local to the wizard and never enter the payload.
function loopImportPreview(draft,checks,controls){
  const {pkg}=draft;
  const {Agents,Workflow:workflow,Skills,Rules:rules,MCPServers}=pkg;
  const {edges}=workflow;
  const nodes=nodesInExecutionOrder(workflow);
  const t=lfT,esc=escapeHTML,icon=huiIcon;
  // A role can appear at several nodes. Keep one entry at its first use,
  // followed by any unassigned roles, without reordering the imported data.
  const assignments=new Map(),roles=[],rowIndices=new Map();
  const byId=new Map(Agents.map(role=>[role.id,role]));
  function indexRoles(){
    assignments.clear();
    rowIndices.clear();
    draft.executors.forEach((row,i)=>{if(row.nodeId)rowIndices.set(row.nodeId,i)});
    for(const node of nodes){
      if(node.type!=='agent')continue;
      if(!assignments.has(node.agentId))assignments.set(node.agentId,[]);
      assignments.get(node.agentId).push(node);
    }
    roles.length=0;
    for(const id of new Set([...assignments.keys(),...byId.keys()]))roles.push(byId.get(id));
  }
  indexRoles();
  const rowFor=n=>rowIndices.get(n.id)??-1;
  const skills=Skills.flatMap(skill=>{
    const files=skill.files||(skill.content?.trim()?{'SKILL.md':skill.content}:null);
    if(!files)return [{skill,name:skill.name}];
    return ['SKILL.md',...Object.keys(files).filter(path=>path!=='SKILL.md')]
      .map(name=>({skill,name,body:files[name]}));
  });
  const groups={
    nodes:{label:t('流程图','Flow'),icon:'workflow',items:nodes},
    roles:{label:t('角色','Roles'),icon:'users',items:roles},
    skills:{label:t('技能','Skills'),icon:'skills',items:skills,count:Skills.length},
    rules:{label:t('规则','Rules'),icon:'gate',items:rules},
    checks:{label:t('待审阅','Review'),icon:'terminal',items:checks}
  };
  const tabs=Object.keys(groups).filter(key=>groups[key].items.length);
  const positions=Object.fromEntries(tabs.map(key=>[key,0]));
  positions.nodes=Math.max(0,nodes.findIndex(n=>n.type==='agent'));
  let group='nodes',raw=false;

  function glyph(item){
    if(group==='skills')return item.body==null?'connector':'doc';
    return groups[group].icon;
  }
  function roleSubtitle(role){
    const assigned=assignments.get(role.id)||[];
    if(!assigned.length)return t('未分配节点','No assigned node');
    if(assigned.length>1)return t(`负责 ${assigned.length} 个节点`,`${assigned.length} nodes`);
    const [node]=assigned;
    const outputs=Array.isArray(node.artifactOutputs)?node.artifactOutputs:[];
    if(outputs.length>1)return t(`${outputs.length} 个交付物`,`${outputs.length} outputs`);
    return outputs[0]?.path||outputs[0]?.name||(node.name!==role.name?node.name:'');
  }
  function indexHTML(){
    const {items,label}=groups[group];
    return `<div class="li-index" role="group" aria-label="${label}">${items.map((item,i)=>{
      const folder=item.skill&&item.body!=null&&item.skill!==items[i-1]?.skill;
      const roleRow=group==='roles'?draft.executors.find(row=>row.roleId===item.id):null;
      const marker=roleRow?controls.logo(roleRow.id):icon(glyph(item));
      const subtitle=group==='roles'?roleSubtitle(item):'';
      return `${folder?`<div class="li-folder">${icon('folder')}${esc(item.skill.name)}</div>`:''}
        <button type="button" data-item="${i}" aria-pressed="${positions[group]===i}" aria-controls="li-reader" tabindex="-1">
          <span class="li-glyph" aria-hidden="true">${marker}</span>
          <span class="li-entry"><span>${esc(item.name)}</span>${subtitle?`<small>${esc(subtitle)}</small>`:''}</span>
          ${icon('chevron-right')}
        </button>`;
    }).join('')}</div>`;
  }
  function link(key,i,label){
    return `<button type="button" class="li-ref" data-jump="${key}" data-to="${i}">${icon(groups[key].icon)}${esc(label||groups[key].items[i].name)}${icon('chevron-right')}</button>`;
  }
  const refs=(key,filter)=>groups[key].items.map((item,i)=>filter(item)?link(key,i):'').join('');
  const field=(label,html)=>html?`<div><dt>${label}</dt><dd>${html}</dd></div>`:'';
  function assets(role,key){
    return (role[key]||[]).map(id=>{
      const i=groups[key]?.items.findIndex(r=>(r.skill||r).id===id)??-1;
      if(i>=0)return link(key,i,groups[key].items[i].skill?.name);
      const text=key==='mcpServers'?MCPServers.find(m=>m.id===id)?.name||id:id;
      return `<span class="li-external">${icon('connector')}${esc(text)}</span>`;
    }).join('');
  }
  function roleFields(role){
    return field(t('节点','Nodes'),refs('nodes',n=>n.type==='agent'&&n.agentId===role.id))
      +field(t('技能','Skills'),assets(role,'skills'))
      +field(t('规则','Rules'),assets(role,'rules'))
      +field('MCP',assets(role,'mcpServers'))
      +field(t('门禁','Checks'),refs('checks',c=>c.agentId===role.id));
  }
  function nodeInfo(n){
    if(n.type==='script')return {logo:icon('terminal'),name:n.scriptLanguage==='python'?'Python':'Shell'};
    if(n.type==='approval')return {logo:icon('user-hold'),name:t('人工审批','Approval')};
    const {id}=draft.executors[rowFor(n)];
    return {logo:controls.logo(id),name:controls.name(id)};
  }
  const ordinal=i=>String(i+1).padStart(2,'0');
  function nodeHTML(n,i){
    const {logo,name}=nodeInfo(n);
    return `<span class="li-node-top">
      <span class="li-symbol">${logo}</span>
      <span class="li-node-agent">${esc(name)}</span>${n.type==='agent'?icon('chevron-down'):''}
      <span class="li-node-warn">${icon('alert')}</span><span class="li-number">${ordinal(i)}</span>
    </span><span class="li-node-name">${esc(n.name)}</span>`;
  }
  function quickPicker(select,node){
    const i=rowFor(node),row=draft.executors[i];
    select.dataset.row=i;
    select.innerHTML=controls.options(row);
    select.parentElement.querySelector('button').classList.toggle('li-incomplete',controls.missing(row));
  }
  function inspect(node,i){
    const row=rowFor(node),role=byId.get(node.agentId);
    const output=Array.isArray(node.artifactOutputs)?node.artifactOutputs:[];
    const script=node.type==='script';
    const {logo,name}=nodeInfo(node);
    const adjacent=(step,label,glyph)=>`<button type="button" aria-label="${label}" data-jump="nodes" data-to="${i+step}"${nodes[i+step]?'':' disabled'}>${icon(glyph)}</button>`;
    const head=`<div class="li-node-heading">
      <span class="li-order">${ordinal(i)}</span><h4 id="li-doc-name">${esc(node.name)}</h4>
      <div>${adjacent(-1,t('上一节点','Previous node'),'chevron-left')}${adjacent(1,t('下一节点','Next node'),'chevron-right')}</div>
    </div>`;
    const outputs=field(t('交付物','Outputs'),output.map(o=>`<code>${esc(o?.path||o?.name)}</code>`).join(''));
    const routes=edges.filter(e=>e.source===node.id);
    const next=routes.map(e=>{
      const target=nodes.findIndex(n=>n.id===e.target);
      const when=e.condition||e.when!=='success'&&e.when;
      const label=when?(typeof when==='string'?when:JSON.stringify(when)):node.defaultTarget===e.target?t('默认','Default'):'';
      return `${label?`<span>${esc(label)}</span>`:''}${link('nodes',target)}`;
    }).join('');
    const incoming=new Set(edges.filter(e=>e.target===node.id).map(e=>e.source));
    const meta=outputs+(row<0?'':field(t('技能','Skills'),assets(role,'skills'))+
      field(t('规则','Rules'),assets(role,'rules'))+field('MCP',assets(role,'mcpServers'))+
      field(t('门禁','Checks'),refs('checks',c=>c.agentId===role.id)))+
      field(t('打回至','Rework'),refs('nodes',n=>n.id===node.rejectTo))+
      field(t('上游','From'),refs('nodes',n=>incoming.has(n.id)))+
      field(t('下游','Next'),next);
    const text=script?node.script:node.type==='approval'?node.taskPrompt:node.nodePrompt||role.prompt||role.description;
    const caption=script?t('脚本','Script'):node.type==='approval'?t('审批要求','Instructions'):
      node.nodePrompt?t('节点任务','Task'):t('角色指令','Role instructions');
    const doc=text?`<div class="li-copy"><div class="li-caption">${caption}
      ${script?'':`<button class="li-raw" type="button" data-raw>${icon(raw?'eye':'doc')}${raw?t('预览','Preview'):t('原文','Source')}</button>`}</div>
      ${script||raw?`<pre>${esc(text)}</pre>`:`<div class="li-prose">${renderMarkdown(text,{copyCode:false})}</div>`}</div>`:'';
    const type=`<div class="li-kind" data-kind="${node.type}"><span class="li-symbol">${logo}</span>${esc(name)}</div>`;
    return head+(row<0?type:controls.settings(row,roles,roles.indexOf(role)))+
      (row<0?doc:'')+`<dl class="li-fields">${meta}</dl>`+(row<0?'':doc);
  }
  function readerHTML(){
    const item=groups[group].items[positions[group]];
    let meta='',body='',caption='',brand='',markdown=true;
    if(group==='roles'){
      const rows=draft.executors.filter(row=>row.roleId===item.id);
      brand=[...new Set(rows.map(r=>r.id))].map(id=>`<span class="li-runtime">${controls.logo(id)}${esc(controls.name(id))}</span>`).join('');
      meta=roleFields(item);
      if(!rows[0].nodeId)meta+=field(t('未分配节点','Unassigned'),controls.runtime(draft.executors.indexOf(rows[0])));
      caption=t('角色指令','Role instructions');
      body=item.prompt||item.description||t('未设置角色指令。','No role instructions.');
    }else if(group==='nodes'){
      return inspect(item,positions.nodes);
    }else if(group==='skills'){
      meta=field(t('所属技能','Skill'),esc(item.skill.name))
        +field(t('使用角色','Used by'),refs('roles',a=>a.skills?.includes(item.skill.id)));
      if(item.body==null)meta+=field(t('来源','Source'),t('在下一步绑定项目技能','Link a project skill in the next step'));
      markdown=/\.md$/i.test(item.name);
      body=item.body;
    }else if(group==='rules'){
      meta=field(t('使用角色','Used by'),refs('roles',a=>a.rules?.includes(item.id)));
      caption=t('规则内容','Rule text');
      body=item.content;
    }else{
      body=item.body;
      markdown=false;
    }
    const toggle=markdown&&body?`<button type="button" class="li-raw" data-raw>${icon(raw?'eye':'doc')}${raw?t('预览','Preview'):t('原文','Source')}</button>`:'';
    const text=group==='skills'&&markdown&&!raw?skillhubSplitFrontMatter(body).body:body;
    return `<div class="li-reading-head"><h4 id="li-doc-name">${esc(item.name)}</h4>${brand}${!caption?toggle:''}</div>
      ${meta?`<dl class="li-fields">${meta}</dl>`:''}
      ${body?`<div class="li-copy">${caption?`<div class="li-caption">${caption}${toggle}</div>`:''}
        ${markdown&&!raw?`<div class="li-prose">${renderMarkdown(text,{copyCode:false})}</div>`:`<pre>${esc(body)}</pre>`}</div>`:''}`;
  }

  function reveal(el){
    const scroller=el.parentNode;
    const box=el.getBoundingClientRect(),frame=scroller.getBoundingClientRect();
    if(el===scroller.firstElementChild)scroller.scrollLeft=0;
    else if(box.left<frame.left||box.right>frame.right)
      scroller.scrollLeft+=box.left-frame.left+(box.width-frame.width)/2;
    if(box.top<frame.top||box.bottom>frame.bottom)
      scroller.scrollTop+=box.top-frame.top+(box.height-frame.height)/2;
  }
  function mount(host){
    host.innerHTML=`<div class="li-nav" role="tablist" aria-label="${t('模板内容','Template contents')}">${tabs.map(key=>{
      const {label,icon:name,items,count}=groups[key];
      return `<button type="button" role="tab" data-group="${key}" aria-controls="li-pane" id="li-${key}">${icon(name)}${label}<span>${count??items.length}</span></button>`;
    }).join('')}</div><div id="li-pane" role="tabpanel"></div>`;
    const pane=host.querySelector('#li-pane');
    let graph;
    function select(key,i,focus){
      const changed=key!==group;
      group=key;
      positions[key]=i;
      const tab=host.querySelector(`[data-group="${key}"]`);
      if(changed||!pane.children.length){
        for(const el of host.querySelectorAll('[data-group]')){
          el.setAttribute('aria-selected',el===tab);
          el.tabIndex=el===tab?0:-1;
        }
        pane.setAttribute('aria-labelledby',tab.id);
        pane.dataset.section=key;
        graph?.dispose();
        pane.classList.remove('li-expanded');
        pane.innerHTML=(key==='nodes'?loopGraphHTML(nodes):indexHTML())+`<section id="li-reader" tabindex="0" aria-labelledby="li-doc-name"></section>`;
        graph=key==='nodes'?mountLoopGraph(pane,nodes,edges,nodeHTML,quickPicker):null;
      }
      const selected=pane.querySelector(`[data-item="${i}"]`);
      const previous=pane.querySelector('[data-item][aria-pressed=true]');
      if(previous){
        previous.tabIndex=-1;
        previous.setAttribute('aria-pressed','false');
      }
      selected.setAttribute('aria-pressed','true');
      selected.tabIndex=0;
      const reader=pane.querySelector('#li-reader');
      reader.innerHTML=readerHTML();
      controls.update();
      // Keep pasted Markdown read-only. In particular, links cannot navigate away.
      for(const a of reader.querySelectorAll('a'))a.removeAttribute('href');
      reader.scrollTop=0;
      window.AgentFlowHarnessIcons?.hydrate(pane);
      const target=focus==='tab'?tab:focus==='item'?selected:focus==='raw'?reader.querySelector('[data-raw]'):null;
      target?.focus({preventScroll:true});
      reveal(tab);
      if(graph)graph.select(i);
      else reveal(selected);
    }
    host.onfocusin=e=>{
      if(!e.target.hasAttribute('data-quick'))return;
      const i=Number(e.target.dataset.quick);
      if(positions.nodes!==i){raw=false;select('nodes',i)}
    };
    host.onclick=e=>{
      const btn=e.target.closest('button');
      if(!btn||btn.disabled||btn.hasAttribute('data-action'))return;
      if(btn.dataset.graph)return graph.control(btn.dataset.graph);
      const {group:key,item,jump,to}=btn.dataset;
      if(item!=null&&pane.classList.contains('li-expanded'))graph.control('expand');
      if(btn.hasAttribute('data-raw')){
        raw=!raw;
        return select(group,positions[group],'raw');
      }
      raw=false;
      if(key)select(key,positions[key],'tab');
      else if(jump)select(jump,Number(to),'item');
      else if(item!=null)select(group,Number(item),'item');
    };
    host.onkeydown=e=>{
      if(e.key==='Escape'&&pane.classList.contains('li-expanded')){
        e.stopPropagation();graph.control('expand');return;
      }
      const tab=e.target.hasAttribute('data-group');
      if(!tab&&!e.target.hasAttribute('data-item'))return;
      const n=tab?tabs.length:groups[group].items.length;
      const i=tab?tabs.indexOf(group):positions[group];
      const dest={Home:0,End:n-1,ArrowLeft:(i+n-1)%n,ArrowRight:(i+1)%n};
      if(!tab){dest.ArrowDown=dest.ArrowRight;dest.ArrowUp=dest.ArrowLeft}
      if(!Object.hasOwn(dest,e.key))return;
      e.preventDefault();
      raw=false;
      const key=tab?tabs[dest[e.key]]:group;
      select(key,tab?positions[key]:dest[e.key],tab?'tab':'item');
    };
    select(group,positions[group]);
    const observer=window.ResizeObserver&&new ResizeObserver(()=>{
      if(!host.isConnected)return;
      reveal(host.querySelector('[aria-selected=true]'));
      if(!graph)reveal(pane.querySelector('[data-item][aria-pressed=true]'));
    });
    observer?.observe(host);
    return {
      dispose(){graph?.dispose();observer?.disconnect()},
      refresh(quick){
        if(quick!=null)positions.nodes=Number(quick);
        indexRoles();
        if(graph)graph.refresh(positions.nodes);
        else pane.replaceChildren();
        select(group,positions[group]);
      }
    };
  }
  mount.show=row=>{
    group=row.nodeId?'nodes':'roles';
    positions[group]=groups[group].items.findIndex(v=>v.id===(row.nodeId||row.roleId));
    raw=false;
  };
  return mount;
}


function openLoopImport(link=''){
  if($('#loopImport'))return;
  const t=lfT,esc=escapeHTML,icon=huiIcon;
  const projects=(state.data.projects||[]).filter(p=>issueProjectWritable(p.id));
  const previous=document.activeElement;
  const steps=[t('流程与 Agent','Flow & agents'),t('配置环境','Setup'),t('确认导入','Review')];
  const draft={step:0,mode:'paste',text:'',pkg:null,projectId:projects.find(p=>p.id===state.projectFilter)?.id||(projects.length===1?projects[0].id:''),
    name:'',sandbox:'',saving:false,saved:null,resourceVersion:0,models:null};
  const root=document.createElement('div');
  root.id='loopImport';
  root.innerHTML=`<div class="li-dialog" role="dialog" aria-modal="true" aria-label="${t('导入 LOOP','Import LOOP')}" data-i18n-skip>
    <div class="li-top">
      <h2><span class="li-brand">${icon('workflow')}</span>${t('导入 LOOP','Import LOOP')}</h2>
      <ol aria-label="${t('导入进度','Import progress')}"></ol>
      <button type="button" class="li-close" aria-label="${t('关闭','Close')}" data-action="close">${icon('close')}</button>
    </div>
    <section class="li-main">
      <div class="li-scroll"><div class="li-page"></div></div>
      <div class="li-error" role="alert" hidden></div>
      <footer></footer>
    </section>
  </div>`;
  document.body.appendChild(root);
  const find=q=>root.querySelector(q),page=find('.li-page');
  const button=(action,label,glyph='',cls='')=>`<button type="button" class="${cls}" data-action="${action}">${label}${glyph?icon(glyph):''}</button>`;
  const options=(list,id)=>list.map(x=>`<option value="${esc(x.id)}"${x.id===id?' selected':''}>${esc(x.name||x.id)}</option>`).join('');
  const input=(label,control,hint='')=>`<label class="li-input"><span>${esc(label)}</span>${control}${hint?`<small>${esc(hint)}</small>`:''}</label>`;
  const note=(text,kind='info')=>`<div class="li-note ${kind}">${icon(kind==='warn'?'alert':'info')}<span>${text}</span></div>`;
  const error=message=>{const el=find('.li-error');el.textContent=message||'';el.hidden=!message};
  const project=()=>projects.find(p=>p.id===draft.projectId);
  const fallback=t('跟随负责人','Use owner defaults');
  const later=t('稍后配置','Set up later');
  const automatic=t('由 Agent 选择沙箱','Choose automatically');
  const requiredModel=id=>['opencode','kimi','pi'].includes(id);
  const bundledSkills=()=>draft.pkg.Skills.filter(s=>s.content?.trim()||s.files);
  const skillEntries=s=>Object.entries(s.files||{'SKILL.md':s.content});
  const listItem=(label,value)=>`<div><dt>${esc(label)}</dt><dd>${esc(value)}</dd></div>`;
  const details=({name,body})=>`<details><summary>${icon('terminal')}<span>${esc(name)}</span>${icon('chevron-down')}</summary><pre>${esc(body)}</pre></details>`;
  let mountPreview,viewer;
  let readVersion=0;
  function close(){
    if(draft.saving)return;
    viewer?.dispose();
    readVersion++;
    draft.resourceVersion++;
    window.HuiPopover?.closeAll();
    window.removeEventListener('focus',refreshModels);
    root.remove();
    previous?.focus?.({preventScroll:true});
  }
  function chooseProject(id,fresh=false){
    const existing=fresh?null:draft.executors;
    draft.projectId=id;
    draft.sandbox='';
    draft.models=null;
    Object.assign(draft,loopImportResources(draft.pkg,id,state.data));
    if(existing)draft.executors=existing;
    loadModels();
  }
  function loadModels(){
    const id=draft.projectId,version=++draft.resourceVersion;
    if(!id||!draft.executors.length)return;
    api('/api/executor-models?projectId='+encodeURIComponent(id),{silent:true})
      .then(data=>{
        if(version!==draft.resourceVersion)return;
        draft.models=data;
        if(draft.step<2){
          updateCredentialHint();
          for(const box of root.querySelectorAll('[data-model-box]')){
            if(!box.contains(document.activeElement))box.innerHTML=modelControl(Number(box.dataset.modelBox));
          }
        }
      }).catch(()=>{}); // A draft can still be saved when credential status is unavailable.
  }
  function refreshModels(){
    if(draft.pkg&&draft.step<2)loadModels();
  }
  window.addEventListener('focus',refreshModels);
  function accept(text,filename){
    let pkg;
    try{pkg=parseLoopPackage(text)}
    catch(err){error(err.message);return false}
    if(!draft.pkg||text!==draft.sourceText){
      draft.pkg=pkg;
      draft.sourceText=text;
      draft.filename=filename;
      draft.name=typeof pkg.Workflow.name==='string'?pkg.Workflow.name:'';
      chooseProject(draft.projectId,true);
      draft.initial=new Map(draft.executors.filter(r=>r.nodeId).map(row=>[row.nodeId,{...row}]));
      mountPreview=loopImportPreview(draft,reviewItems(),{
        settings:nodeSettings,runtime:runtimeControl,logo:executorLogo,name:executorName,update:updateNodeStatus,options:importAgentOptions,missing:missingModel
      });
    }
    return true;
  }
  async function readFiles(files){
    const version=++readVersion;
    const file=files[0];
    if(!file)return;
    if(files.length!==1||!file.name.toLowerCase().endsWith('.json'))return error(t('请一次选择一个 .json 文件。','Choose a single .json file.'));
    if(file.size>LOOP_IMPORT_LIMIT)return error(t('请选择小于 1 MB 的 JSON 文件。','Choose a JSON file up to 1 MB.'));
    try{
      const text=await file.text();
      if(version!==readVersion)return;
      if(accept(text,file.name))render();
    }catch{error(t('文件读取失败，请重新选择。','Unable to read the file. Choose it again.'))}
  }
  function sourcePage(){
    if(draft.pkg){
      const w=draft.pkg.Workflow;
      return `<div class="li-heading">
        <div><h3 tabindex="-1">${esc(w.name||t('未命名 LOOP','Untitled LOOP'))}</h3>
          ${w.description?`<p>${esc(w.description)}</p>`:''}</div>
        <div class="li-origin"><span>${esc(draft.filename)}</span>${button('reset',icon('swap')+t('更换模板','Replace'))}</div>
      </div><div class="li-preview"></div>`;
    }
    const paste=draft.mode==='paste';
    const shortcut=/Mac|iPhone|iPad/.test(navigator.platform)?'⌘ V':'Ctrl + V';
    return `<p class="li-intro">${t('在 LoopHub 点击「复制模板」，回到这里粘贴。','Click Copy template in LoopHub, then paste it here.')}</p>
      <div class="li-tabs" role="group" aria-label="${t('导入方式','Import method')}">
        <button type="button" data-action="paste" aria-pressed="${paste}">${icon('copy')}${t('粘贴模板','Paste template')}</button>
        <button type="button" data-action="file" aria-pressed="${!paste}">${icon('folder')}${t('上传文件','Upload file')}</button>
      </div>
      ${paste?`<label class="li-paste">
        <textarea id="li-json" aria-label="${t('粘贴 LOOP 模板','Paste LOOP template')}" spellcheck="false" autocapitalize="off" placeholder=" ">${esc(draft.text)}</textarea>
        <span><span class="li-paper"><span>${icon('workflow')}</span></span>
        <strong>${t('在这里粘贴模板','Paste your template here')}</strong>
        <small><kbd>${shortcut}</kbd> · ${t('或长按粘贴，最大 1 MB','or long press to paste, up to 1 MB')}</small></span>
      </label>`:
        `<input type="file" accept=".json,application/json" id="li-file" hidden>
         <button type="button" class="li-drop" data-action="browse">
          <span class="li-paper" aria-hidden="true"><span>{ }</span></span>
          <strong>${t('拖放文件到这里，或','Drop a file here or')} <em>${t('选择文件','browse files')}</em></strong>
          <small>.loop.json / .json · ${t('最大 1 MB','Up to 1 MB')}</small>
         </button>`}
      ${note(t('先在浏览器中解析模板，确认导入后才会写入项目。','Parsed locally in your browser. Nothing is saved until you confirm.'))}`;
  }
  function reviewItems(){
    const scripts=draft.pkg.Workflow.nodes.filter(n=>n.type==='script').map(n=>({name:n.name,body:n.script}));
    for(const a of draft.pkg.Agents)for(const g of a.verification||[]){
      if(g.commands?.length)scripts.push({name:a.name+' · '+g.name,body:g.commands.join('\n'),agentId:a.id});
    }
    for(const s of bundledSkills())for(const [path,text] of skillEntries(s)){
      if(!/\.(md|txt)$/.test(path))scripts.push({name:s.name+' · '+path,body:text});
    }
    if(draft.sandbox===LOOP_NEW_SANDBOX){
      const docker=draft.pkg.Sandbox.dockerfile;
      scripts.push({name:'Dockerfile',body:docker.content},...Object.entries(docker.files).map(([name,body])=>({name,body})));
    }
    return scripts;
  }
  function columns(left,right){
    return right?`<div class="li-columns"><section>${left}</section><section>${right}</section></div>`:left;
  }
  function projectPage(){
    const repos=(state.data.repositories||[]).filter(r=>r.projectId===draft.projectId);
    const box=draft.pkg.Sandbox;
    const boxes=[{id:'',name:automatic},...draft.sandboxes];
    if(box?.dockerfile)boxes.push({id:LOOP_NEW_SANDBOX,name:t('使用模板新建沙箱 · ','Create from template · ')+box.name});
    const repo=repos.find(r=>r.id===project()?.defaultRepositoryId);
    const location=`<h4 class="li-section">${icon('server')}${t('项目与沙箱','Project and sandbox')}</h4>
    <div class="li-pair">${input(t('LOOP 名称 *','LOOP name *'),`<input required id="li-name" maxlength="128" value="${esc(draft.name)}" autocomplete="off">`)}
    ${input(t('目标项目 *','Project *'),`<select required id="li-project">${options(draft.projectId?projects:[{id:'',name:t('请选择项目','Select project')},...projects],draft.projectId)}</select>`)}</div>
    ${!projects.length?note(t('没有可写项目，请先创建项目或申请编辑权限。','Create a writable project or request edit access.'),'warn'):''}
    ${!project()?'':`${input(t('运行沙箱','Sandbox'),`<select id="li-sandbox">${options(boxes,draft.sandbox)}</select>`,
      [box?[box.name,'Docker',...box.tools].join(' · '):'',repo?t('默认仓库 · ','Default repository · ')+repo.name:''].filter(Boolean).join(' / '))}
    ${draft.sandbox===LOOP_NEW_SANDBOX?note(t('确认后新建项目沙箱，首次运行时才会构建。','A project sandbox will be created. It builds only at run time.')):''}
    `}`;
    const agents=draft.executors.length?`<h4 class="li-section">${icon('workflow')}${t('节点 Agent','Node agents')}<small>${t('选择节点可修改配置','Select a node to edit')}</small></h4>${agentSummary(true)}
      ${project()?`<div class="li-credentials" aria-live="polite"></div>`:''}`:'';
    const assets=project()&&draft.resources.length?toolPage():'';
    return columns(location+(assets?agents:''),assets||agents);
  }
  const executorName=id=>state.data.executors.find(e=>e.id===id)?.name||fallback;
  const missingModel=row=>requiredModel(row.id)&&(!row.model.trim()||row.model.trim()==='default');
  const executorIcon=id=>window.AgentFlowAssistantModels?.cliIcon(state.data.executors.find(e=>e.id===id)?.kind||id);
  function executorLogo(id){
    const url=executorIcon(id);
    return url?`<img class="li-logo" alt="" src="${esc(url)}">`:icon('robot');
  }
  function importAgentOptions(row){
    const list=[{id:'',name:fallback},...state.data.executors];
    return list.map(({id,name})=>{
      const brand=executorIcon(id)?.split('/').pop();
      const monochrome=['codex.svg','cursor.svg','opencode.svg','glm.svg'].includes(brand);
      const logo=brand?.replace(/\.svg$/,'');
      return credentialOptionHTML({id,name,logo,monochrome,icon:brand?'':'robot'},row.id);
    }).join('');
  }
  function runtimeControl(i){
    const row=draft.executors[i];
    const items=importAgentOptions(row);
    return `<div class="li-runtime-fields">
      ${input('Agent',`<span class="li-brand-field">${executorLogo(row.id)}<select data-executor="${i}">${items}</select></span>`)}
      <div data-model-box="${i}">${modelControl(i)}</div>
    </div>`;
  }
  function nodeSettings(i,roles,roleIndex){
    const row=draft.executors[i];
    const roleLink=`<button type="button" class="li-raw" data-jump="roles" data-to="${roleIndex}">${t('查看角色','View role')}${icon('chevron-right')}</button>`;
    return `<div class="li-settings">
      <div class="li-role-control">
        ${input(t('执行角色','Role'),`<select data-role="${i}">${options(roles,row.roleId)}</select>`)}
        ${roleLink}
      </div>
      ${runtimeControl(i)}
      <button type="button" class="li-restore" data-action="restore" data-index="${i}" hidden>${icon('undo')}${t('恢复模板配置','Restore defaults')}</button>
    </div>`;
  }
  function updateNodeStatus(){
    const reset=find('.li-restore');
    if(!reset)return;
    const row=draft.executors[reset.dataset.index],initial=draft.initial.get(row.nodeId);
    reset.hidden=row.id===initial.id&&row.roleId===initial.roleId&&!row.model&&!row.custom;
    find('.li-node[aria-pressed=true]')?.classList.toggle('li-incomplete',missingModel(row));
  }
  function changeRole(i,roleId,restore){
    const {nodeId}=draft.executors[i];
    draft.pkg.Workflow.nodes.find(n=>n.id===nodeId).agentId=roleId;
    draft.executors=loopImportRows(draft.pkg,state.data,draft.executors);
    if(restore)draft.executors[i]={...draft.initial.get(nodeId)};
    viewer.refresh();
    find(`[data-role="${i}"]`).focus({preventScroll:true});
  }
  function editNode(i){
    mountPreview.show(draft.executors[i]);
    draft.step=0;
    render(-1);
    find(`[data-executor="${i}"]`)?.focus({preventScroll:true});
  }
  function agentSummary(editable){
    const order=nodesInExecutionOrder(draft.pkg.Workflow);
    const nodes=new Map(order.map((node,rank)=>[node.id,{node,rank}]));
    const roles=new Map(draft.pkg.Agents.map(role=>[role.id,role]));
    const items=draft.executors.map(({nodeId,roleId,id,model},i)=>{
      const {node,rank}=nodes.get(nodeId)||{rank:order.length};
      const role=roles.get(roleId);
      const title=node?.name||role.name;
      const subtitle=node?role.name:t('未分配节点','Unassigned');
      const info=`<span class="li-row-name">${esc(title)}${subtitle!==title?`<small>${esc(subtitle)}</small>`:''}</span>
        <span class="li-runtime">${executorLogo(id)}<span>${esc(executorName(id))}${model?`<small>${esc(model)}</small>`:''}</span></span>`;
      const html=editable?`<button type="button" data-action="edit-node" data-index="${i}">${info}${icon('chevron-right')}</button>`:`<div>${info}</div>`;
      return {html,rank};
    });
    return items.length?`<div class="li-agents">${items.sort((a,b)=>a.rank-b.rank).map(x=>x.html).join('')}</div>`:'';
  }
  const credentials=()=>[...new Set(draft.executors.map(x=>x.id).filter(id=>id&&!draft.models?.[id]?.configured))];
  function updateCredentialHint(){
    const box=find('.li-credentials');
    if(!box)return;
    const ids=credentials();
    const settings=`?projectId=${encodeURIComponent(draft.projectId)}#/settings/executors`;
    box.innerHTML=ids.length?note(esc(ids.map(executorName).join(t('、',', ')))+
      t(' 的凭据尚未确认，运行前请检查',' credentials are unverified. Before running, check ')+
      `<a href="${settings}" target="_blank" rel="noopener">${t('个人配置','Personal settings')}</a>`,'warn'):'';
    window.AgentFlowHarnessIcons?.hydrate(box);
  }
  function modelControl(i){
    const {id,model,custom}=draft.executors[i];
    if(!id)return '';
    const models=(draft.models?.[id]?.models||[]).filter(m=>m.id&&m.id!=='default');
    const need=requiredModel(id);
    const placeholder=need?t('请选择模型','Select model'):t('使用默认模型','Use default');
    const free=custom||model&&!models.some(m=>m.id===model);
    const choices=[{id:'',name:placeholder},...models,{id:AGENT_CUSTOM_MODEL,name:t('输入模型 ID…','Custom model ID…')}];
    const picker=input(t('模型','Model')+(need?' *':''),`<select data-model-choice="${i}">${options(choices,free?AGENT_CUSTOM_MODEL:model)}</select>`);
    if(!free&&(!need||models.length))return picker;
    return (models.length||!need?picker:'')+input(t('模型 ID','Model ID')+(need?' *':''),`<input data-model="${i}" value="${esc(model)}" placeholder="${need?t('必填','Required'):placeholder}" autocomplete="off">`);
  }
  function toolPage(){
    const labels={mcpServers:'MCP',skills:t('技能','Skill'),rules:t('规则','Rule')};
    const kinds={business:t('业务 MCP','Business MCP'),private:t('私有 MCP','Private MCP'),standard:t('通用 MCP','Standard MCP')};
    const refs=draft.resources.map(({type,name,options:assets,id,spec,status},i)=>{
      const control=`<select data-resource="${i}">${options([{id:'',name:later},...assets],id)}</select>`;
      if(type!=='mcpServers')return input(labels[type]+' · '+name,control);
      const probe=id&&spec?.tools.length&&assets.find(x=>x.id===id)?.transport==='http';
      return `<section class="li-card">
        <h4>${icon('connector')}${esc(name)}<small>${kinds[spec?.type]||kinds.private} · ${spec?.required!==false?t('必需','Required'):t('可选','Optional')}</small></h4>
        <p>${esc(spec?.description||'')}</p>
        ${(spec?.tools||[]).map(tool=>`<code class="li-tool">${esc(loopToolLabel(tool))}</code>`).join('')}
        ${input(t('项目服务','Project service'),control,assets.length?'':t('项目尚无服务，可以先导入草稿。','No project services yet. Save a draft first.'))}
        ${probe?`<button type="button" data-action="probe" data-index="${i}" class="li-link">${t('检查工具兼容性','Check tool compatibility')}</button>`:''}
        <p role="status" data-check="${i}">${esc(status||'')}</p></section>`;
    }).join('');
    const settings=`?projectId=${encodeURIComponent(draft.projectId)}#/`;
    return `<h4 class="li-section">${icon('layers')}${t('项目资源','Project resources')}</h4>
      <p>${t('可在导入后补充连接。运行前请绑定必需的 MCP。','You can add connections later. Bind required MCP services before running.')}</p>${refs}
      ${draft.resources.some(r=>r.type==='mcpServers')?`<a class="li-link" href="${settings}mcp" target="_blank" rel="noopener">${t('管理项目 MCP','Manage project MCP')}${icon('arrow-right')}</a>`:''}`;
  }
  async function probeTools(btn){
    const i=btn.dataset.index,row=draft.resources[i],id=row.id;
    const status=find(`[data-check="${i}"]`);
    const unknown=t('未能验证，请手动核对接口。','Unverified. Check the interface manually.');
    btn.disabled=true;
    status.textContent=t('正在读取工具列表…','Listing tools…');
    let result;
    try{
      result=await api('/api/mcp-servers/'+encodeURIComponent(id)+'/probe',{method:'POST',body:JSON.stringify({tools:row.spec.tools}),silent:true});
    }catch{/* Missing credentials and unavailable endpoints are not a match. */}
    if(row!==draft.resources[i]||row.id!==id||!root.isConnected||!btn.isConnected)return;
    const checks=result?.checks||[];
    const bad=row.spec.tools.filter((_,j)=>['missing','parameters'].includes(checks[j]));
    row.mismatch=bad.length>0;
    row.status=row.mismatch?t('工具或参数不匹配 · ','Incompatible tools or parameters · ')+bad.map(x=>x.name).join(', '):
      checks.length!==row.spec.tools.length||checks.includes('unknown')?unknown:
      checks.includes('name')?t('工具名称匹配，参数请手动核对。','Names match. Verify parameters manually.'):t('工具名称和参数匹配。','Tool names and parameters match.');
    status.textContent=row.status;
    btn.disabled=false;
  }
  function summaryPage(){
    const {pkg,saved}=draft;
    const count=loopImportPlan(pkg,draft.executors).package.Agents.length;
    const scripts=reviewItems();
    const writes=draft.resources.filter(r=>r.id).flatMap(r=>(r.spec?.tools||[]).filter(x=>x.access==='write').map(x=>r.name+' · '+x.name));
    const blocked=draft.resources.some(r=>r.type==='mcpServers'&&!r.id&&r.spec?.required!==false);
    const todo=draft.resources.filter(r=>!r.id&&r.spec?.required!==false).map(r=>r.name);
    const pending=[...credentials().map(id=>executorName(id)+t(' 凭据',' credentials')),...todo];
    const destination=draft.sandbox===LOOP_NEW_SANDBOX?t('新建 · ','Create · ')+pkg.Sandbox.name:draft.sandboxes.find(x=>x.id===draft.sandbox)?.name||automatic;
    const intro=`<p class="li-intro">${saved?t('已保存为项目草稿。你可以先检查流程，再决定何时发布。','Saved as a draft. Review the workflow before publishing.'):t('将创建独立的项目草稿，保留已有流程和角色。','A private draft will be created. Existing workflows and roles stay unchanged.')}</p>`;
    const summary=`<h4 class="li-section">${icon('layers')}${t('草稿信息','Draft details')}</h4><dl class="li-summary">
      ${listItem(t('LOOP 名称','LOOP name'),draft.name.trim())}
      ${listItem(t('目标项目','Project'),project()?.name)}
      ${listItem(t('沙箱','Sandbox'),destination)}
      ${listItem(t('新建内容','New assets'),t(`${count} 个角色 · ${pkg.Rules.length} 条规则 · ${bundledSkills().length} 个技能`,`${count} roles · ${pkg.Rules.length} rules · ${bundledSkills().length} skills`))}
      ${draft.resources.filter(r=>r.id).map(r=>listItem(r.name,r.options.find(o=>o.id===r.id)?.name)).join('')}
      </dl>`;
    const agents=`${draft.executors.length?`<h4 class="li-section">${icon('workflow')}${t('节点 Agent','Node agents')}</h4>`:''}
      ${agentSummary(false)}
      ${count>pkg.Agents.length?note(t('同一角色使用了不同的 Agent 或模型，将分别保存为独立角色。','Different agents or models for the same role will be saved as separate roles.')):''}
    `;
    const warnings=`${pending.length?note(`<b>${t('运行前待配置','Before running')} · ${esc(pending.join(' · '))}</b>`+
        (blocked?t('请在角色的「能力资产」中绑定必需的 MCP。','Link required MCP services in the role’s assets.'):''),'warn'):''}
    `;
    const review=`${!saved&&scripts.length?`<h4 class="li-section">${icon('terminal')}${t('审阅文件与命令','Review files and commands')}</h4><div class="li-details">${scripts.map(details).join('')}</div>
       <label class="li-review"><input type="checkbox" id="li-review">${t('已审阅上述文件和命令，确认来源可信','I reviewed and trust these files and commands')}</label>`:''}
      ${!saved&&writes.length?`<label class="li-review"><input type="checkbox" id="li-write">${t('已核对写入操作 · ','I reviewed write operations · ')}${esc(writes.join(', '))}</label>`:''}
      ${saved&&!draft.reloaded?note(t('角色目录刷新失败，请刷新页面后查看。','Reload the page to refresh roles.'),'warn'):''}`;
    return intro+columns(summary+warnings,agents.trim()+review.trim());
  }
  function render(direction=1,focus=true){
    const {step,saved}=draft;
    viewer?.dispose();
    error('');
    find('ol').innerHTML=steps.map((title,i)=>{
      const done=saved||i<step;
      return `<li ${done?'class="done"':i===step?'aria-current="step"':''}><span>${done?icon('check'):i+1}</span>${title}</li>`;
    }).join('');
    const preview=step===0&&draft.pkg;
    root.classList.toggle('li-workspace',!!draft.pkg);
    page.classList.toggle('li-browsing',!!preview);
    const title=saved?t('导入成功','LOOP imported'):step===0?t('导入模板','Import template'):
      step===1?t('配置环境','Set up environment'):t('确认导入','Review import');
    page.innerHTML=`${saved?`<span class="li-success">${icon('check')}</span>`:''}
      ${preview?'':`<h3 tabindex="-1">${title}</h3>`}${[sourcePage,projectPage,summaryPage][step]()}`;
    viewer=preview?mountPreview(find('.li-preview')):null;
    const hint=preview?t('配置仅保存在本次导入中','Changes apply only to this import'):t('仅保存为草稿，不会自动运行','Save as draft without running');
    find('footer').innerHTML=saved
      ?button('close',t('返回列表','Back to list'))+button('open',t('打开流程设计','Open designer'),'arrow-right','primary')
      :`<p class="li-footnote">${icon('lock')}${hint}</p>`+
        button(step?'back':'close',step?t('上一步','Back'):t('取消','Cancel'))+
        button('next',step===2?t('确认导入','Import draft'):!draft.pkg&&draft.mode==='paste'?t('解析模板','Preview'):preview?t('配置环境','Set up environment'):t('下一步','Next'),step===2?'download':'arrow-right','primary');
    if(!saved)find('[data-action="next"]').disabled=step===0&&!draft.pkg&&(draft.mode==='file'||!draft.text.trim())||step===1&&!projects.length;
    if(step===1)updateCredentialHint();
    window.AgentFlowHarnessIcons?.hydrate(root);
    if(focus){
      find('.li-scroll').scrollTop=0;
      (matchMedia('(pointer:fine)').matches&&find('#li-json')||find('h3')).focus({preventScroll:true});
      if(!matchMedia('(prefers-reduced-motion: reduce)').matches)
        page.animate([{opacity:.35,transform:`translateX(${direction*13}px)`},{opacity:1,transform:'translateX(0)'}],{duration:240,easing:'cubic-bezier(.16,1,.3,1)'});
    }
  }
  async function submit(){
    if(draft.saving||draft.saved)return;
    if(find('#li-review')&&!find('#li-review').checked){
      find('#li-review').focus();
      return error(t('请检查文件和命令的来源。','Review the files and commands before importing.'));
    }
    if(find('#li-write')&&!find('#li-write').checked){
      find('#li-write').focus();
      return error(t('请先确认 MCP 写入操作。','Review MCP writes before importing.'));
    }
    draft.reviewed=!!find('#li-review')?.checked;
    draft.confirmedWrites=!!find('#li-write')?.checked;
    const next=find('[data-action="next"]');
    draft.saving=true;
    error('');
    root.setAttribute('aria-busy','true');
    root.querySelectorAll('button').forEach(b=>b.disabled=true);
    next.textContent=t('正在导入…','Importing…');
    try{
      const saved=await api('/api/workflows/import',{method:'POST',body:JSON.stringify(loopImportPayload(draft))});
      if(!saved?.id||saved.projectId!==draft.projectId)throw Error(t('未收到导入结果，请先刷新列表核对。','No confirmation received. Refresh the list to check.'));
      draft.saved=saved;
      draft.reloaded=await reloadCatalogAfterAdoption(saved);
      state.sopScope='project';
      $('#sopHealthFilter').value='all';
      renderSOPCatalog();
      render();
    }catch(err){
      if(draft.saved)render();
      else{
        next.textContent=t('确认导入','Import draft');
        error(err instanceof TypeError?t('连接中断，请刷新列表核对是否已导入。','Connection interrupted. Check the list before trying again.'):err.message);
      }
    }finally{
      draft.saving=false;
      root.removeAttribute('aria-busy');
      root.querySelectorAll('button').forEach(b=>b.disabled=false);
    }
  }
  function nextStep(){
    if(!draft.pkg){
      if(draft.mode==='paste'&&accept(draft.text,t('来自剪贴板','From clipboard')))render();
      return;
    }
    if(draft.step<2){
      const i=draft.executors.findIndex(missingModel);
      if(i>=0){
        editNode(i);
        (find(`[data-model="${i}"]`)||find(`[data-model-choice="${i}"]`))?.focus();
        return error(t('请为此 Agent 指定模型。','Choose a model for this agent.'));
      }
    }
    if(draft.step===1){
      if(!draft.name.trim()){find('#li-name').focus();return error(t('请输入 LOOP 名称。','Enter a LOOP name.'))}
      if(!project()||!issueProjectWritable(draft.projectId))return error(t('请选择可写项目。','Choose a writable project.'));
      if(draft.resources.some(r=>r.mismatch))return error(t('请更换不兼容的 MCP 或选择稍后配置。','Replace incompatible MCP services or defer setup.'));
      if(find('[data-action="probe"]:disabled'))return error(t('请等待检查完成。','Wait for the check to finish.'));
    }
    if(draft.step===2)return submit();
    draft.step++;
    render();
  }
  root.addEventListener('click',async e=>{
    if(draft.saving)return;
    const action=e.target.closest('[data-action]')?.dataset.action;
    if(!action)return;
    if(action==='close'||action==='open'){
      close();
      if(draft.saved){
        if(draft.projectId!==state.projectFilter&&!await selectProject(draft.projectId))return;
        if(action==='open')openSOPDesigner(draft.saved.id);
      }
      return;
    }
    if(action==='next')return nextStep();
    if(action==='edit-node')return editNode(Number(e.target.closest('button').dataset.index));
    if(action==='restore'){
      const i=Number(e.target.closest('button').dataset.index);
      return changeRole(i,draft.initial.get(draft.executors[i].nodeId).roleId,true);
    }
    if(action==='probe')return probeTools(e.target.closest('button'));
    if(action==='back'){draft.step--;return render(-1)}
    if(action==='browse')return find('#li-file').click();
    readVersion++;
    if(action==='reset'){
      draft.pkg=null;
      mountPreview=null;
      draft.text='';
      draft.resourceVersion++;
      return render(-1);
    }
    draft.mode=action;
    render();
    if(action==='paste')find('#li-json').focus();
  });
  root.addEventListener('input',e=>{
    error('');
    const el=e.target;
    if(el.id==='li-json'){
      draft.text=el.value;
      find('[data-action="next"]').disabled=!draft.text.trim();
      if(e.inputType==='insertFromPaste'&&draft.text.trim())nextStep();
    }
    if(el.id==='li-name')draft.name=el.value;
    if(el.hasAttribute('data-model')){
      draft.executors[el.dataset.model].model=el.value;
      updateNodeStatus();
    }
  });
  root.addEventListener('change',e=>{
    const el=e.target;
    if(el.id==='li-file'){
      readFiles(el.files);
      el.value='';
      return;
    }
    if(el.hasAttribute('data-resource')){
      const i=el.dataset.resource;
      Object.assign(draft.resources[i],{id:el.value,status:'',mismatch:false});
      render(1,false);
      find(`[data-resource="${i}"]`).focus({preventScroll:true});
      return;
    }
    if(el.hasAttribute('data-role'))return changeRole(Number(el.dataset.role),el.value);
    if(el.hasAttribute('data-model-choice')){
      const i=el.dataset.modelChoice,custom=el.value===AGENT_CUSTOM_MODEL;
      Object.assign(draft.executors[i],{custom,model:custom?'':el.value});
      find(`[data-model-box="${i}"]`).innerHTML=modelControl(i);
      updateNodeStatus();
      find(custom?`[data-model="${i}"]`:`[data-model-choice="${i}"]`).focus();
      return;
    }
    if(el.id==='li-project')chooseProject(el.value);
    else if(el.id==='li-sandbox')draft.sandbox=el.value;
    else if(el.hasAttribute('data-executor')||el.hasAttribute('data-quick')){
      const i=el.dataset.executor??el.dataset.row;
      Object.assign(draft.executors[i],{id:el.value,model:'',custom:false});
      viewer.refresh(el.dataset.quick);
      if(el.dataset.quick==null)find(`[data-executor="${i}"]`)?.focus({preventScroll:true});
      return;
    }else return;
    render(1,false);
    find('#'+el.id)?.focus({preventScroll:true});
  });
  root.ondragover=e=>{e.preventDefault();find('.li-drop')?.classList.add('over')};
  root.ondragleave=e=>{if(!root.contains(e.relatedTarget))find('.li-drop')?.classList.remove('over')};
  root.ondrop=e=>{
    e.preventDefault();
    if(find('.li-drop')){
        find('.li-drop').classList.remove('over');
      readFiles(e.dataTransfer.files);
    }
  };
  root.onpointerdown=e=>{if(e.target===root)close()};
  root.onkeydown=e=>{
    if(e.isComposing)return;
    if(e.key==='Escape'){e.stopPropagation();e.preventDefault();close();return}
    if(e.ctrlKey||e.metaKey)e.stopPropagation();
    if(e.key!=='Tab')return;
    const items=[...root.querySelectorAll('button,input,select,textarea,summary,a')].filter(x=>!x.disabled&&x.getClientRects().length);
    const first=items[0],last=items.at(-1);
    if(!first||e.shiftKey&&e.target===first||!e.shiftKey&&e.target===last){
      e.preventDefault();
      (e.shiftKey?last:first)?.focus();
    }
  };
  render();

  if(link)history.replaceState(history.state,'',location.pathname+location.search+'#/sops');
}

function loopToolLabel(tool){
  const args=Object.entries(tool.parameters||{}).map(([k,kind])=>k+': '+kind).join(', ');
  return tool.name+'('+args+') · '+(tool.access==='write'?lfT('写入','Write'):lfT('读取','Read'));
}

// A deferred requirement stays attached to a role. Only services already
// available to the project can satisfy the requirement on a later edit.
function renderImportedMCPBindings(head,draft,host){
  if(!head)return;
  const needs=draft.mcpRequirements,esc=escapeHTML;
  const choices=state.data.mcpServers.filter(x=>x.scope==='project'&&x.projectId===draft.projectId);
  head.insertAdjacentHTML('afterend',needs.map((m,i)=>`<label class="li-binding">
    <strong>${esc(m.name)} · ${m.required?lfT('必需','Required'):lfT('可选','Optional')}</strong>
    <small>${esc((m.tools||[]).map(loopToolLabel).join(' / '))}</small>
    <select data-binding="${i}">
      <option value="">${lfT('暂未绑定','Not linked')}</option>
      ${choices.map(x=>`<option value="${esc(x.id)}"${x.id===m.serverId?' selected':''}>${esc(x.name)}</option>`).join('')}
    </select></label>`).join(''));
  const checks=[...host.querySelectorAll('input[name="mcpServers"]')];
  const bindings=host.querySelectorAll('.li-binding select');
  bindings.forEach((el,i)=>el.onchange=()=>{
    const old=needs[i].serverId;
    needs[i].serverId=el.value;
    for(const check of checks){
      if(check.value===el.value)check.checked=true;
      if(check.value===old&&!needs.some(m=>m.serverId===old))check.checked=false;
    }
    renderAgentSummary();
    dirty();
  });
  checks.forEach(check=>check.addEventListener('change',()=>{
    if(!check.checked)needs.forEach((m,i)=>{
      if(m.serverId===check.value)m.serverId=bindings[i].value='';
    });
  }));
}
