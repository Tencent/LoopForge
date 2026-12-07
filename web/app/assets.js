function assetVI(){return typeof window!=='undefined'&&window.lfLang?.()==='vi'}
function assetUICopy(zh,vi){return assetVI()?vi:zh}
const ASSET_CREATE_VI={rules:'Quy tắc mới',skills:'Kỹ năng mới',dockerfiles:'Dockerfile mới',environments:'Tập lệnh cài đặt mới',sandboxes:'Sandbox mới'};
const ASSET_KIND_VI={rules:'quy tắc',skills:'kỹ năng',dockerfiles:'Dockerfile',environments:'tập lệnh cài đặt',sandboxes:'sandbox'};
function assetCreateLabel(){return assetUICopy(`新建${assetKindLabel()}`,ASSET_CREATE_VI[state.assetType]||'Tạo tài nguyên mới')}
function assetVIKind(){return ASSET_KIND_VI[state.assetType]||'tài nguyên'}
function assetUILabel(text){return assetVI()?(window.lfTranslate?.(text)??text):text}
const SKILL_FILE_MAX_BYTES=10*1024*1024;

function assetScopeKey(type){return ({rules:'ruleScope',skills:'skillScope',sandboxes:'sandboxScope'})[type]||'ruleScope'}
function isProjectSharedAsset(type){return ['rules','skills','sandboxes'].includes(type)}
function assetPageCopy(type=state.assetType){
  return ({
    rules:{group:'Agent 能力',page:'能力资产',tab:'规则',desc:'维护当前项目的行为约束和执行规则。',create:'新建规则'},
    skills:{group:'Agent 能力',page:'能力资产',tab:'技能',desc:lfT('可从本地导入 SKILL.md、文件夹或 ZIP，再把技能绑定到本项目的角色。', 'Import a local SKILL.md file, folder or ZIP, then attach the skill to project roles.', 'Có thể nhập SKILL.md, thư mục hoặc tệp ZIP từ máy, sau đó gắn kỹ năng vào các vai trò của dự án.'),create:'新建技能'},
    sandboxes:{group:'运行环境',page:'沙箱管理',crumb:'沙箱管理',tab:'沙箱',desc:'维护当前项目的运行沙箱：隔离方式、Dockerfile 和环境变量。',create:'新建沙箱'}
  })[type]||{group:'运行环境',page:'沙箱管理',crumb:'沙箱管理',tab:'沙箱',desc:'维护当前项目的运行沙箱：隔离方式、Dockerfile 和环境变量。',create:'新建沙箱'};
}
function assetSharedDescription(type=state.assetType){return type==='rules'?'查看其他项目共享的规则；共享规则只读，可直接绑定到本项目角色。':type==='skills'?lfT('共享技能的 SKILL.md 会加载到平台上的个人对话、各项目对话和定时任务。引用或绑定时才加载其他文件。', 'Shared SKILL.md files load in personal chats, project chats and scheduled tasks across this platform. Referencing or attaching the skill loads the other files.', 'Tệp SKILL.md của kỹ năng dùng chung sẽ được nạp vào cuộc trò chuyện cá nhân, dự án và tác vụ theo lịch trên nền tảng. Các tệp khác chỉ nạp khi được tham chiếu hoặc gắn kèm.'):'查看其他项目共享的沙箱；共享沙箱只读，可直接用于本项目。'}
function assetIconName(type=state.assetType){return ({rules:'gate',skills:'skills',sandboxes:'server'})[type]||'layers'}
function assetRefIconName(type=state.assetType){return ({rules:'robot',skills:'robot',sandboxes:'workflow'})[type]||'layers'}
function assetScopeItems(scope){return (state.data[state.assetType]||[]).filter(item=>scope==='shared'?catalogShared(item.projectId,item.shared):catalogOwned(item.projectId))}
function assetMatchesQuery(a,query){const q=String(query||'').trim().toLowerCase();if(!q)return true;return [a?.name,a?.id,a?.description].some(v=>String(v||'').toLowerCase().includes(q))}
function assetFilteredItems(){return assetScopeItems(state[assetScopeKey(state.assetType)]).filter(a=>assetMatchesQuery(a,state.assetQuery))}
// Owned assets win over a same-id shared copy so the editable one opens.
function assetFindVisible(id){if(!id)return null;const owned=assetScopeItems('project').find(x=>x.id===id);if(owned)return {asset:owned,scope:'project'};const shared=assetScopeItems('shared').find(x=>x.id===id);return shared?{asset:shared,scope:'shared'}:null}
// Platform-owned assets (projectId "platform", e.g. generic-docker) have no
// project entry; they read as 平台 rather than the raw id.
function assetOwnerProjectName(a){return (state.data.projects||[]).find(p=>p.id===a?.projectId)?.name||(a?.projectId&&a.projectId!=='platform'?a.projectId:'')}
function assetProjectName(a){return assetOwnerProjectName(a)||'平台'}
// Names people typed stay as typed in English mode (data-i18n-skip): even a
// whole-string dictionary hit would rename a project called 「测试」 to Testing.
// Only the 平台 fallback is product copy and still translates.
function assetProjectNameHTML(a){const name=assetOwnerProjectName(a);return name?`<span data-i18n-skip>${escapeHTML(name)}</span>`:'平台'}
function assetUserDataAttr(value){return value?' data-i18n-skip':''}
// Translate only unedited platform seed names; never rewrite saved resource data.
const ASSET_SEED_NAMES={
  'rules:public-engineering':['工程与验证约束','Engineering and verification rules','Quy tắc kỹ thuật và xác minh'],
  'dockerfiles:generic-backend':['公共开发环境','Shared development environment','Môi trường phát triển dùng chung'],
  'sandboxes:generic-docker':['Docker 隔离沙箱','Docker sandbox','Sandbox cách ly bằng Docker','Môi trường Docker cách ly'],
  'sandboxes:local':['本地执行（仅可信任务）','Local execution (trusted tasks only)','Thực thi cục bộ (chỉ tác vụ đáng tin cậy)']
};
function assetDisplayName(a,type=state.assetType){
  const seed=ASSET_SEED_NAMES[`${type}:${a?.id||''}`];
  if(seed&&(!a?.projectId||a.projectId==='platform')&&
     (a?.name===seed[0]||a?.name===seed[2]||(seed.length>3&&a?.name===seed[3]))){
    return window.lfT(seed[0],seed[1],a?.name===seed[3]?seed[3]:seed[2]);
  }
  return a?.name||a?.id||'';
}

function assetSharedReadonlyNotice(){return lfT('共享资产只读','Shared assets are read-only','Tài nguyên được chia sẻ chỉ có quyền đọc')}
function assetIsBuiltin(a,type=state.assetType){return type==='sandboxes'&&a?.id==='generic-docker'}
function assetStatusHTML(a){
  if(!catalogOwned(a.projectId))return `<span class="asset-status is-from"><i></i>${assetVI()?assetOwnerProjectName(a)?'Từ dự án '+assetProjectNameHTML(a):'Từ nền tảng':'来自 '+assetProjectNameHTML(a)}</span>`;
  return `<span class="asset-status ${a.shared?'is-on':''}"><i></i>${a.shared?assetUICopy('已共享','Đã chia sẻ'):assetUICopy('未共享','Chưa chia sẻ')}</span>`;
}
function assetMetaHTML(a){
  const item=(icon,text)=>`<span${assetVI()?' data-i18n-skip':''}>${huiIcon(icon)}${escapeHTML(text)}</span>`;const meta=[];
  if(state.assetType==='rules'){meta.push(item('priority-bolt',assetUICopy(`优先级 ${a.priority||0}`,`Ưu tiên ${a.priority||0}`)));if(a.global){const bound=(a.workflowIds||[]).length;meta.push(item('globe',bound?assetUICopy(`全局 · ${bound} 个 LOOP`,`Toàn cục · ${bound} LOOP`):assetUICopy('全局','Toàn cục')))}}
  if(state.assetType==='skills'){
    meta.push(item('doc',assetUICopy(`${Object.keys(a.files||{}).length+(a.fileRefs||[]).length} 个文件`,`${Object.keys(a.files||{}).length+(a.fileRefs||[]).length} tệp`)));
    const src=assetSkillSource(a);
    if(src){const latest=assetSkillLatest(src);meta.push(latest&&latest!==src.version?`<span class="hui-badge" data-tone="warn" data-size="sm"><span class="hui-lamp"><i></i></span><span class="hui-badge-label">SkillHub v${escapeHTML(src.version)} · 可更新</span></span>`:`<span class="hui-badge" data-tone="accent" data-size="sm">${huiIcon('sparkles')}<span class="hui-badge-label">SkillHub v${escapeHTML(src.version)}</span></span>`)}
  }
  if(state.assetType==='sandboxes'){
    const driver=sandboxDriverOption(a.driver);meta.push(item('server',lfT(sandboxDriverLabel(driver),driver==='native'?'Lightweight system isolation':'Docker',driver==='native'?'Cô lập nhẹ ở cấp hệ điều hành':'Docker')));
    if(driver==='docker'&&a.dockerfile?.content){const lines=a.dockerfile.content.trimEnd().split('\n').length;meta.push(item('layers',lfT(`Dockerfile ${lines} 行`,`Dockerfile · ${lines} ${lines===1?'line':'lines'}`,`Dockerfile · ${lines} dòng`)))}
  }
  const refs=assetReferenceNames(a).length;
  meta.push(item(assetRefIconName(),refs?lfT(`${refs} 个${assetRefKindLabel()}引用`,`Used by ${refs} ${assetRefKindLabelEn(refs)}`,`${refs} lượt tham chiếu ${assetUILabel(assetRefKindLabel())}`):assetUICopy('未被引用','Chưa được tham chiếu')));
  return meta.join('');
}
function assetCardHTML(a){
  const readonly=!catalogOwned(a.projectId);const go=readonly?'查看':'编辑';
  const name=assetDisplayName(a),label=lfT(`${go}${assetKindLabel()}「${name}」`,`${readonly?'View':'Edit'} ${assetKindLabelEn()} "${name}"`,`${readonly?'Xem':'Sửa'} ${assetUILabel(assetKindLabel())} “${name}”`);
  return `<article class="asset-card" role="link" tabindex="0" data-asset-id="${escapeHTML(a.id)}" aria-label="${escapeHTML(label)}" data-i18n-data-attrs="aria-label" data-i18n-aria-skip><div class="asset-card-top"><span class="asset-tile">${huiIcon(assetIconName())}</span><div class="asset-card-name"><h3 data-i18n-skip>${escapeHTML(name)}</h3><code class="asset-mono">${escapeHTML(a.id)}</code></div></div><p class="asset-card-desc"${assetUserDataAttr(a.description)}>${escapeHTML(a.description||lfT('暂无说明','No description','Chưa có mô tả'))}</p><div class="asset-meta">${assetMetaHTML(a)}</div><div class="asset-card-foot">${assetStatusHTML(a)}<span class="asset-card-go">${lfT(go,readonly?'View':'Edit',readonly?'Xem':'Sửa')}${huiIcon('chevron-right')}</span></div></article>`;
}
function assetGridEmptyHTML(){
  const kind=assetKindLabel(),copy=assetPageCopy();
  if(String(state.assetQuery||'').trim())return `<div class="asset-empty"><b data-i18n-data>${escapeHTML(lfT(`没有匹配「${state.assetQuery.trim()}」的${kind}`,`No ${assetKindLabelEn()} matches "${state.assetQuery.trim()}"`,`Không tìm thấy ${assetUILabel(kind)} phù hợp với “${state.assetQuery.trim()}”`))}</b><p>${lfT('换个关键词试试。','Try another keyword.','Hãy thử từ khóa khác.')}</p></div>`;
  if(state[assetScopeKey(state.assetType)]==='shared'){
    const roleAsset=['rules','skills'].includes(state.assetType);
    const heading=lfT(`其他项目还没有共享${kind}`,`No ${assetKindLabelEn(true)} shared by other projects yet`,`Chưa có ${assetKindLabelVi().toLowerCase()} nào được dự án khác chia sẻ`);
    const hint=roleAsset
      ?lfT('请在资产所属项目中共享，或共享一个引用它的角色。','Share this asset from its owning project, or share a role that references it.','Hãy chia sẻ tài sản từ dự án sở hữu hoặc chia sẻ một vai trò đang tham chiếu tài sản đó.')
      :lfT('请在沙箱所属项目中共享。','Share a sandbox from the project that owns it.','Hãy chia sẻ sandbox từ dự án sở hữu.');
    return `<div class="asset-empty"><b data-i18n-skip>${escapeHTML(heading)}</b><p>${escapeHTML(hint)}</p></div>`;
  }
  return `<div class="asset-empty"><b>当前项目还没有${/^[A-Za-z]/.test(kind)?' ':''}${escapeHTML(kind)}</b><p>${assetEmptyHint()}</p><button type="button" class="button primary" data-empty-new>${huiIcon('plus')}${escapeHTML(copy.create)}</button></div>`;
}
function renderAssetGrid(){
  const list=$('#assetList');if(!list)return;
  const scope=state[assetScopeKey(state.assetType)];
  const items=assetFilteredItems();
  const count=$('#assetCount');if(count){if(assetVI())count.setAttribute?.('data-i18n-skip','');else count.removeAttribute?.('data-i18n-skip');count.innerHTML=assetUICopy(`${escapeHTML(lfT(`${scope==='shared'?'共享':'本项目'}${assetKindLabel()}`,scope==='shared'?`Shared ${assetKindLabelEn(true)}`:`${assetKindLabelEn(true).replace(/^./,c=>c.toUpperCase())} in this project`, `${assetKindLabelVi()} ${scope==='shared'?'được chia sẻ':'trong dự án này'}`))}<b>${items.length}</b>`,`${scope==='shared'?'Được chia sẻ':'Dự án này'} · ${escapeHTML(assetUILabel(assetKindLabel()))} <b>${items.length}</b>`)};
  list.innerHTML=items.map(assetCardHTML).join('')||assetGridEmptyHTML();
  const emptyAction=list.querySelector('[data-empty-new]');
  if($('#newAsset'))$('#newAsset').hidden=scope!=='project'||!!emptyAction;
  emptyAction?.addEventListener('click',()=>openAssetDetail('__new__'));
  list.querySelectorAll('[data-asset-id]').forEach(card=>{
    card.onclick=()=>openAssetDetail(card.dataset.assetId);
    card.onkeydown=e=>{if(e.key==='Enter'&&e.target===card){e.preventDefault();openAssetDetail(card.dataset.assetId)}};
  });
}
function renderAssetListChrome(){
  const scope=state[assetScopeKey(state.assetType)],copy=assetPageCopy();
  if($('#assetPageEyebrow'))$('#assetPageEyebrow').textContent=copy.group;
  if($('#assetPageTitle'))$('#assetPageTitle').textContent=copy.page;
  if($('#assetPageDescription'))$('#assetPageDescription').textContent=scope==='skillhub'?'从 SkillHub 搜索公开技能，查看质量评测与安全认证后安装到本项目。':scope==='shared'?assetSharedDescription():copy.desc;
  if($('#newAssetLabel'))$('#newAssetLabel').textContent=copy.create;
  if($('#newAsset'))$('#newAsset').hidden=scope!=='project';
  if(typeof skillhubSyncChrome==='function')skillhubSyncChrome();
  if(typeof capabilityPackSyncChrome==='function')capabilityPackSyncChrome();
  $$('[data-asset-scope]').forEach(btn=>btn.classList.toggle('active',btn.dataset.assetScope===scope));
  $$('[data-asset-scope-count]').forEach(el=>el.textContent=String(assetScopeItems(el.dataset.assetScopeCount).length));
  const search=$('#assetSearch');if(search&&search.value!==(state.assetQuery||''))search.value=state.assetQuery||'';
}
function resetAssetDetailState(){state.assetCreateDefaults={};state.selectedAsset=null;state.assetDirty=false;state.assetDetailKey='';state.assetTab=null;closeAssetMenu()}
function renderAssets(){
  if(!$('#assetsView')||!state.data)return;
  const selected=state.selectedAsset;
  if(selected&&selected!=='__new__'&&state.data[state.assetType]){
    const hit=assetFindVisible(selected);
    if(!hit){
      // Project switch or a remote delete removed the open asset.
      resetAssetDetailState();
      if(routePart(0)===state.assetType&&assetRouteId())history.replaceState(null,'',assetViewHash(state.assetType));
    }else state[assetScopeKey(state.assetType)]=hit.scope;
  }
  renderAssetListChrome();
  const detail=!!state.selectedAsset;
  if($('#assetListPane'))$('#assetListPane').hidden=detail;
  if($('#assetDetailPane'))$('#assetDetailPane').hidden=!detail;
  if(detail)renderAssetDetail();
  else{state.assetDetailKey='';if(state.assetType==='skills'&&state.skillScope==='skillhub'&&typeof renderSkillHubMarket==='function')renderSkillHubMarket();else renderAssetGrid()}
}
function assetCurrent(){
  if(state.selectedAsset==='__new__')return {id:'',name:'',description:'',...state.assetCreateDefaults};
  return assetFindVisible(state.selectedAsset)?.asset||null;
}
function assetDetailHeadHTML(a,{creating=false,dirty=false}={}){
  const kind=assetKindLabel(),copy=assetPageCopy(),readonly=!creating&&!catalogOwned(a.projectId);
  const badge=creating?'':readonly?`<span class="asset-badge is-from">来自 ${assetProjectNameHTML(a)}</span>`:`<span class="asset-badge ${a.shared?'is-on':''}">${a.shared?'已共享':'未共享'}</span>`;
  const title=creating?assetUICopy(`新建${kind}`,`${assetVIKind().replace(/^./,c=>c.toUpperCase())} mới`):(a.name||a.id);
  const desc=creating?(state.assetType==='skills'
    ?lfT('填写标识和名称并创建后，在「文件」里上传本地技能。', 'Enter an ID and name, then open Files to upload the local skill.', 'Sau khi nhập mã và tên để tạo mới, hãy mở mục “Tệp” để tải kỹ năng từ máy lên.')
    :assetUICopy('填写标识和名称后创建。','Nhập mã định danh và tên trước khi tạo.')):(a.description||'暂无说明');
  let actions;
  if(creating)actions=`<button type="button" class="button" data-asset-cancel>取消</button><button type="submit" form="assetForm" class="button primary" data-asset-save>${huiIcon('plus')}${escapeHTML(assetUICopy(`创建${kind}`,`Tạo ${assetVIKind()}`))}</button>`;
  else if(readonly)actions=`<span class="asset-badge is-ro">${huiIcon('lock')}只读 · 可直接在本项目使用</span>`;
  else{
    const blocked=assetDeleteBlocked(a);
    actions=`<span class="asset-dirty" data-asset-dirty ${dirty?'':'hidden'}><i></i>未保存</span>`+
      `<button type="button" class="button" data-asset-share>${huiIcon(a.shared?'close':'arrow-up')}${a.shared?'取消共享':'共享给其他项目'}</button>`+
      `<div class="asset-more"><button type="button" class="button hui-icon-button" id="assetMoreBtn" aria-haspopup="menu" aria-expanded="false" aria-controls="assetMoreMenu" aria-label="更多操作" title="更多操作">${huiIcon('more-horizontal')}</button>`+
      `<div id="assetMoreMenu" class="hui-menu asset-menu" role="menu" inert><button type="button" role="menuitem" class="hui-menu-item is-danger" data-asset-delete ${blocked?'disabled aria-disabled="true"':''}>${huiIcon('trash')}<span class="hui-menu-label">删除${escapeHTML(kind)}</span></button>${blocked?`<p class="asset-menu-reason" data-asset-delete-reason data-i18n-data>${escapeHTML(blocked)}</p>`:''}</div></div>`+
      (assetMetaLocked(a)?`<span class="asset-badge is-ro">${huiIcon('lock')}来自 SkillHub · 只读</span>`:`<button type="submit" form="assetForm" class="button primary" data-asset-save>${huiIcon('save')}保存修改</button>`);
  }
  return `<div class="asset-dtitle"><button type="button" class="button hui-icon-button asset-back" data-asset-back aria-label="返回${escapeHTML(copy.page)}" title="返回${escapeHTML(copy.page)}">${huiIcon('arrow-left')}</button><div class="asset-dtitle-text"><h1><span class="asset-dname"${creating?'':' data-i18n-skip'}>${escapeHTML(title)}</span>${badge}</h1><p${creating?'':assetUserDataAttr(a.description)}>${escapeHTML(desc)}</p></div></div><div class="asset-acts">${actions}</div>`;
}
function renderAssetDetailHead(a){
  const creating=state.selectedAsset==='__new__',copy=assetPageCopy();
  const crumbs=$('#assetCrumbs');
  if(crumbs)crumbs.innerHTML=`<a href="${assetViewHash(state.assetType)}" data-asset-back>${escapeHTML(copy.crumb||`${copy.page} · ${copy.tab}`)}</a>${huiIcon('chevron-right')}<span class="is-current"${creating?'':' data-i18n-skip'}>${escapeHTML(creating?assetCreateLabel():(a.name||a.id))}</span>`;
  const head=$('#assetDetailHead');if(!head)return;
  closeAssetMenu();
  head.innerHTML=assetDetailHeadHTML(a,{creating,dirty:!!state.assetDirty});
  $$('#assetDetailPane [data-asset-back], #assetDetailPane [data-asset-cancel]').forEach(el=>el.onclick=e=>{e.preventDefault();closeAssetDetail()});
  const share=head.querySelector('[data-asset-share]');if(share)share.onclick=()=>toggleAssetShare(a.id);
  const more=$('#assetMoreBtn');if(more)more.onclick=e=>{e.stopPropagation();$('#assetMoreMenu')?.classList.contains('is-open')?closeAssetMenu(true):openAssetMenu()};
  const del=head.querySelector('[data-asset-delete]');if(del)del.onclick=()=>{if(del.disabled)return;closeAssetMenu();deleteAsset(a.id)};
  bindAssetDetailChrome();
  updateAssetStuck();
}
function openAssetMenu(){
  const menu=$('#assetMoreMenu'),btn=$('#assetMoreBtn');if(!menu||!btn)return;
  window.HuiSelect?.closeAll?.();
  menu.inert=false;menu.classList.add('is-open');btn.setAttribute('aria-expanded','true');
  menu.querySelector('[role="menuitem"]:not(:disabled)')?.focus();
}
function closeAssetMenu(focusTrigger=false){
  const menu=$('#assetMoreMenu'),btn=$('#assetMoreBtn');if(!menu||!menu.classList.contains('is-open'))return;
  menu.classList.remove('is-open');menu.inert=true;btn?.setAttribute('aria-expanded','false');
  if(focusTrigger)btn?.focus();
}
let assetDetailChromeBound=false;
function bindAssetDetailChrome(){
  if(assetDetailChromeBound)return;assetDetailChromeBound=true;
  document.addEventListener('pointerdown',e=>{if(!(e.target instanceof Element)||!e.target.closest('.asset-more'))closeAssetMenu()});
  document.addEventListener('keydown',e=>{if(e.key==='Escape'&&$('#assetMoreMenu')?.classList.contains('is-open')){e.preventDefault();closeAssetMenu(true)}});
  document.addEventListener('scroll',updateAssetStuck,{capture:true,passive:true});
}
function updateAssetStuck(){
  const head=$('#assetDetailHead'),sentinel=$('#assetStickSentinel');
  if(!head||!sentinel||$('#assetDetailPane')?.hidden)return;
  head.classList.toggle('is-stuck',sentinel.getBoundingClientRect().top<head.getBoundingClientRect().top-1);
}
function assetRefsCardHTML(a){
  const refs=assetReferenceNames(a),kind=assetRefKindLabel();
  return `<h4>被引用<span class="asset-side-count">${refs.length}</span></h4><ul class="asset-refs">${refs.length?refs.map(name=>`<li>${huiIcon(assetRefIconName())}<span data-i18n-skip>${escapeHTML(name)}</span></li>`).join(''):`<li class="is-none">还没有${kind}引用这个${escapeHTML(assetKindLabel())}</li>`}</ul>`;
}
function assetSkillSource(a){const s=a?.source;return state.assetType==='skills'&&s&&s.provider==='skillhub'?s:null}
// An installed SkillHub skill is read-only apart from sharing: files, name and
// description come from the installed version (the server refuses edits too).
function assetMetaLocked(a){return !!assetSkillSource(a)}
function assetSkillLatest(src){return typeof skillhubLatestFor==='function'?skillhubLatestFor(src):''}
function assetSkillSourceRowsHTML(a){
  const src=assetSkillSource(a);if(!src)return '';
  const latest=assetSkillLatest(src),homepage=/^https?:\/\//i.test(src.homepage||'')?src.homepage:'';
  const date=v=>{const d=new Date(v);return v&&!Number.isNaN(d.getTime())?d.toLocaleDateString('zh-CN'):'—'};
  return `<dt>来源</dt><dd>${homepage?`<a href="${escapeHTML(homepage)}" target="_blank" rel="noopener noreferrer">SkillHub · ${escapeHTML(src.slug)}</a>`:`SkillHub · ${escapeHTML(src.slug)}`}</dd><dt>版本</dt><dd>v${escapeHTML(src.version)}${latest&&latest!==src.version?` · 最新 v${escapeHTML(latest)}`:''}</dd><dt>安装于</dt><dd>${escapeHTML(date(src.installedAt))}</dd>${src.updatedAt&&src.updatedAt!==src.installedAt?`<dt>更新于</dt><dd>${escapeHTML(date(src.updatedAt))}</dd>`:''}`;
}
function assetSkillSourceActionHTML(a){
  const src=assetSkillSource(a);if(!src||!catalogOwned(a.projectId))return '';
  const latest=assetSkillLatest(src);
  return latest&&latest!==src.version?`<button type="button" class="button primary asset-source-btn" data-skillhub-source-update>${huiIcon('refresh')}更新到 v${escapeHTML(latest)}</button>`:`<button type="button" class="button hui-btn-soft asset-source-btn" data-skillhub-source-check>${huiIcon('refresh')}检查更新</button>`;
}
function assetOverviewCardHTML(a){
  const readonly=!catalogOwned(a.projectId);
  return `<h4>概览</h4><dl class="asset-kv"><dt>归属</dt><dd>${readonly?assetProjectNameHTML(a):'本项目'}</dd><dt>共享</dt><dd>${readonly?'其他项目共享':a.shared?'已共享':'未共享'}</dd>${assetIsBuiltin(a)?'<dt>类型</dt><dd>内置</dd>':''}${assetSkillSourceRowsHTML(a)}</dl>${assetSkillSourceActionHTML(a)}`;
}
function bindAssetSourceActions(a){
  const card=$('#assetForm [data-asset-overview]');if(!card||!assetSkillSource(a))return;
  const up=card.querySelector('[data-skillhub-source-update]');if(up)up.onclick=()=>typeof openSkillhubUpdate==='function'&&openSkillhubUpdate(a,{latest:assetSkillLatest(a.source),opener:up});
  const check=card.querySelector('[data-skillhub-source-check]');if(check)check.onclick=()=>typeof checkSkillhubUpdate==='function'&&checkSkillhubUpdate(a,check);
}
function refreshAssetAside(a){
  const refs=$('#assetForm [data-asset-refs]');if(refs)refs.innerHTML=assetRefsCardHTML(a);
  const overview=$('#assetForm [data-asset-overview]');if(overview){overview.innerHTML=assetOverviewCardHTML(a);bindAssetSourceActions(a)}
  if(state.assetType==='skills'){refreshSkillFileTree();const summary=$('#assetForm [data-skill-summary]');if(summary)summary.innerHTML=skillFileSummary(a)}
}
function renderAssetDetail({force=false}={}){
  const a=assetCurrent();if(!a)return;
  const key=`${state.assetType}:${state.selectedAsset}`,same=key===state.assetDetailKey;
  renderAssetDetailHead(a);
  if(same&&state.assetDirty&&!force){refreshAssetAside(a);return}
  state.assetDetailKey=key;
  renderAssetForm(a);
}
function markAssetDirty(){
  if(!state.selectedAsset||(state.selectedAsset!=='__new__'&&!catalogOwned(assetCurrent()?.projectId)))return;
  state.assetDirty=true;$('#assetDetailHead [data-asset-dirty]')?.removeAttribute('hidden');
}
function scrollAssetTop(){
  for(let el=$('#assetsView');el;el=el.parentElement)if(el.scrollTop)el.scrollTop=0;
  window.scrollTo?.(0,0);
}
async function confirmAssetLeave(){
  if(!state.selectedAsset||!state.assetDirty||!isProjectSharedAsset(activeViewName()))return true;
  const ok=await afConfirm({title:lfT('未保存的修改','Unsaved changes'),message:lfT(`当前${assetKindLabel()}有未保存修改，离开将放弃这些修改。继续？`,`This ${assetKindLabelEn()} has unsaved changes. Leaving discards them. Continue?`, `${assetKindLabelVi()} này có thay đổi chưa lưu. Rời đi sẽ bỏ các thay đổi. Tiếp tục?`),confirmText:'放弃并离开',danger:true});
  if(ok)state.assetDirty=false;
  return ok;
}
async function createConversationSandbox(projectId){
  if(!(state.data.projects||[]).some(project=>project.id===projectId))return;
  if(!await confirmAssetLeave())return;
  if(state.projectFilter!==projectId){
    const select=$('#projectSwitcher');
    select.value=projectId;
    await select.onchange({target:select});
    if(state.projectFilter!==projectId)return;
  }
  switchView('sandboxes');
  openAssetDetail('__new__',{driver:'docker'});
}
function openAssetDetail(id,defaults={}){
  if(!id||state.selectedAsset===id)return;
  const type=state.assetType;
  if(id==='__new__'){state[assetScopeKey(type)]='project';state.assetCreateDefaults=defaults}
  state.selectedAsset=id;state.assetDirty=false;state.assetTab=null;state.assetDetailKey='';state.skillUploadStatus='';
  const next=assetViewHash(type,id);
  if(location.hash!==next)history.pushState({assetFrom:assetViewHash(type)},'',next);
  renderAssets();
  scrollAssetTop();
}
async function closeAssetDetail({force=false}={}){
  if(!state.selectedAsset)return true;
  if(!force&&!(await confirmAssetLeave()))return false;
  const type=state.assetType,list=assetViewHash(type);
  const fromList=history.state?.assetFrom===list&&routePart(0)===type&&!!assetRouteId();
  resetAssetDetailState();
  if(fromList)history.back();
  else if(location.hash!==list)history.replaceState(null,'',list);
  renderAssets();
  scrollAssetTop();
  return true;
}
// A shared skill is installed into every conversation and scheduled task on
// the platform, not only offered for binding, so sharing one asks first.
const SHARED_SKILL_NOTICE='共享后，这个技能会自动装入平台上所有用户的对话和定时任务（包括其他项目和无项目的对话），模型可以直接调用。继续？';
function sharedSkillUnshareNotice(){
  return lfT(
    '取消共享后，后续对话和定时任务不再自动加载此技能。技能仍留在原项目；如有共享角色或共享定时任务引用，请先解除引用。',
    'After unsharing, future chats and scheduled tasks will stop loading this skill automatically. The skill stays in its project. Remove references from shared roles and scheduled tasks before unsharing.');
}
async function toggleAssetShare(id){
  const item=(state.data[state.assetType]||[]).find(x=>x.id===id);
  if(!item||!catalogOwned(item.projectId))return toast('只能共享本项目的资产');
  if(state.assetType==='skills'&&!(await afConfirm(item.shared
    ?{title:lfT('取消共享技能', 'Unshare skill', 'Hủy chia sẻ kỹ năng'),message:sharedSkillUnshareNotice(),confirmText:lfT('取消共享','Unshare')}
    :{title:'共享技能',message:SHARED_SKILL_NOTICE,confirmText:'共享'})))return;
  try{
    const saved={...item,shared:!item.shared};
    await api(`/api/${state.assetType}`,{method:'PUT',body:JSON.stringify(saved)});
    Object.assign(item,saved);
    if(state.selectedAsset===id){renderAssetDetailHead(item);refreshAssetAside(item)}
    else renderAssets();
    const agent=state.data.agents.find(a=>a.id===state.selectedAgent)||state.agentDraft;if(agent)renderAgentAssetsPanel(agent);
    toast(saved.shared?(state.assetType==='skills'?'已共享，所有对话和定时任务会自动装入':'已共享，其他项目可绑定'):'已取消共享');
  }catch(e){toast(e.message)}
}
function assetEmptyHint(){return ({rules:'规则是写给 Agent 的行为约束，例如编码规范、禁止事项。建好后在「角色定义」里绑定到角色。',skills:'技能是 Agent 可按需加载的说明和附加文件，例如某个框架的操作手册。建好后在「角色定义」里绑定到角色。',sandboxes:'沙箱决定 LOOP 节点和对话工作区在什么隔离环境里执行：docker 沙箱自带 Dockerfile，native 沙箱使用执行机器上已安装的工具。建好后在流程设置里选用；也可以直接用「共享」里的现成配置。'})[state.assetType]||''}
function assetKindLabel(){return ({rules:'规则',skills:'技能',sandboxes:'沙箱'})[state.assetType]||'资产'}
function assetKindLabelVi(){return ({rules:'Quy tắc',skills:'Kỹ năng',sandboxes:'Sandbox'})[state.assetType]||'Tài sản'}
function assetRefKindLabelVi(){return state.assetType==='sandboxes'?'LOOP':'vai trò'}
function assetKindLabelEn(plural=false){return (plural?{rules:'rules',skills:'skills',sandboxes:'sandboxes'}:{rules:'rule',skills:'skill',sandboxes:'sandbox'})[state.assetType]||(plural?'assets':'asset')}
function assetRefKindLabel(){return ({rules:'角色',skills:'角色',sandboxes:'流程'})[state.assetType]||'引用'}
function assetRefKindLabelEn(n){return n===1?(state.assetType==='sandboxes'?'LOOP':'role'):(state.assetType==='sandboxes'?'LOOPs':'roles')}
function assetReferenceNames(a){
  if(!a?.id)return [];
  if(state.assetType==='rules')return (state.data.agents||[]).filter(x=>(x.rules||[]).includes(a.id)).map(x=>x.name||x.id);
  if(state.assetType==='skills')return (state.data.agents||[]).filter(x=>(x.skills||[]).includes(a.id)).map(x=>x.name||x.id);
  if(state.assetType==='sandboxes')return (state.data.workflows||[]).filter(x=>!catalogGeneric(x)&&x.sandboxProfileId===a.id).map(x=>x.name||x.id);
  return [];
}
function assetDeleteBlocked(a){
  if(!a?.id)return '无法删除';
  if(state.assetType==='sandboxes'&&a.id==='generic-docker')return `内置沙箱 ${a.id} 不能删除`;
  if(a.shared)return lfT(`共享状态的${assetKindLabel()}不能删除，请先取消共享`,`A shared ${assetKindLabelEn()} can't be deleted. Stop sharing it first`, `Không thể xóa ${assetKindLabelVi().toLowerCase()} đang chia sẻ. Hãy ngừng chia sẻ trước.`);
  const refs=assetReferenceNames(a);
  if(refs.length)return lfT(`${assetKindLabel()}仍被 ${refs.length} 个${assetRefKindLabel()}引用（${refs.join('、')}），请先解除引用`,`This ${assetKindLabelEn()} is still used by ${refs.length} ${assetRefKindLabelEn(refs.length)} (${refs.join(', ')}). Remove those references first`, `${assetKindLabelVi()} này vẫn được ${refs.length} ${assetRefKindLabelVi()} tham chiếu (${refs.join(', ')}). Hãy gỡ các tham chiếu trước.`);
  return '';
}
async function deleteAsset(id){
  const item=(state.data[state.assetType]||[]).find(x=>x.id===id);
  if(!item)return toast('资产不存在或已删除');
  if(!catalogOwned(item.projectId))return toast('只能删除本项目的资产');
  const blocked=assetDeleteBlocked(item);
  if(blocked)return toast(blocked);
  const label=assetKindLabel();
  if(!await afConfirm({title:lfT(`删除${label}确认`,`Delete ${assetKindLabelEn()}`, `Xóa ${assetKindLabelVi().toLowerCase()}`),message:lfT(`确认删除${label}「${item.name}」？此操作不可恢复。`,`Delete ${assetKindLabelEn()} "${item.name}"? This can't be undone.`, `Xóa ${assetKindLabelVi().toLowerCase()} “${item.name}”? Không thể hoàn tác.`),messageData:true,confirmText:'确认删除',danger:true}))return;
  try{
    await api(`/api/${state.assetType}?id=${encodeURIComponent(id)}`,{method:'DELETE'});
    state.data[state.assetType]=(state.data[state.assetType]||[]).filter(x=>x.id!==id);
    if(state.selectedAsset===id)await closeAssetDetail({force:true});
    else renderAssets();
    toast(lfT(`${label}已删除`,`${assetKindLabelEn().replace(/^./,c=>c.toUpperCase())} deleted`, `Đã xóa ${assetKindLabelVi().toLowerCase()}`));
  }catch(e){toast(e.message||'删除失败')}
}
function assetKind(){return assetKindLabel()}
function ruleGlobalFields(a){const on=!!a.global;return `<div class="rule-global-block"><label class="rule-global-row"><span><b>作为全局规则</b><small>开启后选择要生效的 LOOP。该 LOOP 的每个节点执行时都会带上这条规则。</small></span><input name="global" type="checkbox" class="rule-global-input" role="switch" ${on?'checked':''}></label><div id="ruleSOPPickerWrap" class="rule-global-sops" ${on?'':'hidden'}><label>应用到 LOOP</label><div id="ruleSOPPicker" class="repo-picker"></div><div class="json-help">从下拉框添加，点击标签移除。选中的 LOOP 在运行时，其全部节点都会注入本规则。</div></div></div>`}
function ruleSOPChoices(){return runnableWorkflowOptions()}
function selectedRuleWorkflowIds(){try{const ids=JSON.parse($('#ruleSOPPicker')?.dataset.ids||'[]');return Array.isArray(ids)?ids:[]}catch{return []}}
function setRuleWorkflowIds(ids){const host=$('#ruleSOPPicker');if(!host)return;const known=new Set(ruleSOPChoices().map(w=>w.id));host.dataset.ids=JSON.stringify([...new Set((ids||[]).map(id=>String(id||'').trim()).filter(id=>id&&known.has(id)))]);renderRuleSOPPicker();markAssetDirty()}
function renderRuleSOPPicker(){
  const host=$('#ruleSOPPicker');if(!host)return;
  const sops=ruleSOPChoices(),selected=selectedRuleWorkflowIds(),chosen=new Set(selected);
  const leftover=sops.filter(w=>!chosen.has(w.id));
  const label=(workflow,id)=>{
    const name=workflow?.name||id,count=workflow?.nodes?.length||0;
    if(!count)return name;
    return `${name}${lfT(` · ${count} 个节点`,` · ${count} ${count===1?'step':'steps'}`,` · ${count} bước`)}`;
  };
  const removeTitle=escapeHTML(lfT('点击移除','Click to remove','Nhấn để xóa'));
  const tags=selected.map(id=>{
    const workflow=sops.find(w=>w.id===id);
    return `<button type="button" class="repo-picker-tag" data-remove-rule-sop="${escapeHTML(id)}" data-i18n-skip title="${removeTitle}">${escapeHTML(label(workflow,id))}<span aria-hidden="true">×</span></button>`;
  }).join('');
  const options=leftover.map(w=>`<option value="${escapeHTML(w.id)}" data-i18n-skip>${escapeHTML(label(w,w.id))}</option>`).join('');
  const placeholder=!sops.length?'暂无可选 LOOP':(!leftover.length?'已全部选择':'＋ 添加 LOOP…');
  host.innerHTML=`<div class="repo-picker-field">${tags}<select class="repo-picker-select"${leftover.length?'':' disabled'}><option value="">${placeholder}</option>${options}</select></div>`;
  host.querySelectorAll('[data-remove-rule-sop]').forEach(b=>b.onclick=()=>setRuleWorkflowIds(selected.filter(id=>id!==b.dataset.removeRuleSop)));
  const select=host.querySelector('select');
  if(select)select.onchange=()=>{if(select.value)setRuleWorkflowIds([...selected,select.value])};
}
function bindRuleGlobalPicker(a){const host=$('#ruleSOPPicker');if(!host)return;const known=new Set(ruleSOPChoices().map(w=>w.id));host.dataset.ids=JSON.stringify((Array.isArray(a.workflowIds)?a.workflowIds:[]).filter(id=>known.has(id)));const toggle=document.querySelector('#assetForm [name="global"]');const wrap=$('#ruleSOPPickerWrap');const sync=()=>{if(wrap)wrap.hidden=!(toggle&&toggle.checked)};if(toggle)toggle.onchange=sync;sync();renderRuleSOPPicker()}
// seatbelt / bwrap are the per-OS forms of native; rows saved before the merge still carry them.
// Rows saved as local before it was removed read as native.
function sandboxDriverOption(driver){return ['seatbelt','bwrap','native','local'].includes(driver)?'native':'docker'}
function sandboxDriverLabel(driver){return sandboxDriverOption(driver)==='native'?'系统轻量隔离':'Docker'}
function syncSandboxDriverFields(select){
  const driver=select?.value||'docker';
  select?.form?.querySelectorAll('[data-sandbox-drivers]').forEach(fields=>{
    fields.hidden=!fields.dataset.sandboxDrivers.split(' ').includes(driver);
    fields.querySelectorAll('input,textarea').forEach(input=>{input.disabled=fields.hidden||select.disabled});
  });
}
function resolveAssetSaveIdentity(items,selectedID,requestedID){if(selectedID!=='__new__'){const existing=(items||[]).find(item=>item.id===selectedID);return existing?{id:existing.id,existing,created:false}:{error:'选中的资产已不存在，请刷新后重试'}}if((items||[]).some(item=>item.id===requestedID))return {error:'该标识已存在，请换一个标识，或回到列表打开已有资产修改'};return {id:requestedID,existing:null,created:true}}
function assetPaneTabs(type=state.assetType){return ({rules:[['edit','编辑'],['preview','预览']],skills:[['files','文件']],sandboxes:[['setup','配置']]})[type]||[['edit','编辑']]}
function assetPaneHint(type=state.assetType){return ({rules:lfT('支持 Markdown','Markdown supported'),skills:'每次上传都会完整替换现有文件',sandboxes:'隔离方式决定沙箱在哪里、怎样执行'})[type]||''}
function assetFieldLabel(text,help,forId=''){return `<div class="asset-field-label">${forId?`<label for="${forId}">${escapeHTML(text)}</label>`:`<span>${escapeHTML(text)}</span>`}${help?`<button type="button" class="field-help" aria-label="${escapeHTML(/说明$/.test(text)?text:`${text}说明`)}" title="${escapeHTML(help)}">?</button>`:''}</div>`}
function sandboxContextFileHTML(path='',content=''){
  return `<div class="sandbox-context-file" data-context-file><div><input class="asset-input is-mono" data-context-path aria-label="${lfT('相对路径', 'Relative path', 'Đường dẫn tương đối')}" value="${escapeHTML(path)}" placeholder="packages.txt" spellcheck="false"><button class="button ghost small" type="button" data-context-remove>${lfT('移除文件', 'Remove file', 'Xóa tệp')}</button></div><textarea class="asset-editor is-compact" rows="3" data-context-content aria-label="${lfT('文件内容', 'File contents', 'Nội dung tệp')}" spellcheck="false">\n${escapeHTML(content)}</textarea></div>`;
}
function sandboxContextFiles(form){
  const files=new Map();
  for(const row of form.querySelectorAll('[data-context-file]')){
    const input=row.querySelector('[data-context-path]');
    const path=input.value.trim(),content=row.querySelector('[data-context-content]').value;
    if(!path&&!content)continue;
    if(!path||path.includes(':')||path.includes('\\')||path.split('/').some(part=>!part||part==='.'||part==='..')){
      input.focus();
      throw new Error(lfT('请输入构建上下文中的相对文件路径，例如 scripts/setup.sh。', 'Enter a relative path inside the build context, such as scripts/setup.sh.', 'Nhập đường dẫn tệp tương đối trong build context, ví dụ scripts/setup.sh.'));
    }
    if(files.has(path)){
      input.focus();
      throw new Error(lfT(`文件路径「${path}」重复。`, `The file path "${path}" is duplicated.`, `Đường dẫn tệp “${path}” bị trùng lặp.`));
    }
    files.set(path,content);
  }
  return Object.fromEntries(files);
}
function sandboxSetupHTML(a){
  const driver=sandboxDriverOption(a.driver);
  const privilegeHelp=lfT('执行机器须允许特权沙箱。容器内进程可访问宿主机设备，并可能控制执行机器。','The execution machine must allow privileged sandboxes. Processes in the container can access host devices and may take control of the machine.','Máy thực thi phải cho phép sandbox đặc quyền. Tiến trình trong container có thể truy cập thiết bị máy chủ và có khả năng kiểm soát máy thực thi.');
  return `<div class="sandbox-setup">
  <section class="sandbox-card">
    <div class="sandbox-card-head">
      <div><h3>运行环境与工具链</h3><p>选择隔离方式并说明沙箱预装的语言、工具与版本。</p></div>
    </div>
    <div class="sandbox-env-grid">
      <div class="sandbox-field">
        ${assetFieldLabel('隔离方式','Docker 在 OCI 容器里执行；系统轻量隔离按执行机器的系统自动选择 seatbelt（macOS）或 bwrap（Linux），可以在用户的执行机器、云端 Runner 或平台本机上运行。')}
        <select name="driver" class="asset-select" aria-label="隔离方式"><option value="docker" ${driver==='docker'?'selected':''}>${sandboxDriverLabel('docker')}</option><option value="native" ${driver==='native'?'selected':''}>${sandboxDriverLabel('native')}</option></select>
      </div>
      <div class="sandbox-field">
        ${assetFieldLabel('工具链说明','Agent 自动选择沙箱时参考这些工具和版本。','assetSandboxToolchain')}
        <input id="assetSandboxToolchain" name="toolchain" class="asset-input" maxlength="500" value="${escapeHTML(a.toolchain||'')}" placeholder="例如 Python 3.12、uv、PostgreSQL 客户端">
      </div>
    </div>
  </section>
  <section class="sandbox-card" data-sandbox-drivers="docker">
    <div class="sandbox-card-head">
      <div><h3>容器构建与安全限制</h3><p>使用标准 Dockerfile 构建隔离镜像；内容相同的沙箱自动复用镜像缓存。</p></div>
    </div>
    <div class="sandbox-field">
      ${assetFieldLabel('Dockerfile','保存在这个沙箱里。沙箱初始化时用它 docker build 出镜像；内容相同的沙箱共用同一个镜像。不要指向仓库目录或现成镜像名。','assetDockerfile')}
      <textarea id="assetDockerfile" name="dockerfileContent" class="asset-editor is-dockerfile" rows="9" spellcheck="false" placeholder="FROM node:22-bookworm-slim">${escapeHTML(a.dockerfile?.content||'')}</textarea>
    </div>
    <div class="sandbox-field">
      ${assetFieldLabel(lfT('构建上下文文件','Build context files'),lfT('使用相对路径。内容随 Dockerfile 保存，可在 Dockerfile 中用 COPY 引用。', 'Use relative paths. These files are saved with the Dockerfile and can be referenced with COPY.', 'Dùng đường dẫn tương đối. Nội dung được lưu cùng Dockerfile và có thể tham chiếu bằng lệnh COPY.'))}
      <div class="sandbox-context-files" data-context-files>${Object.entries(a.dockerfile?.files||{}).map(([path,content])=>sandboxContextFileHTML(path,content)).join('')}</div>
      <button class="button ghost small" type="button" data-context-add>${huiIcon('plus')}${lfT('添加文件', 'Add file', 'Thêm tệp')}</button>
    </div>
    <div class="asset-switch-row">
      <label for="assetReadOnlyRootFS"><b>容器根文件系统只读</b><small>开启后系统目录只读、/tmp 使用内存盘，仅工作区 /workspace 可写；默认建议关闭。</small></label>
      <span class="asset-switch-controls">
        <button type="button" class="field-help" aria-label="容器根文件系统只读说明" title="开启后 /usr、/etc 等系统目录只读，/tmp 使用临时内存盘，缺少的 CLI 无法在容器内自动安装；工作区 /workspace 仍可写。默认建议关闭。">?</button>
        <input id="assetReadOnlyRootFS" name="readOnlyRootFS" type="checkbox" class="asset-switch" role="switch" ${a.readOnlyRootFS?'checked':''}>
      </span>
    </div>
    <div class="asset-switch-row">
      <label for="assetDependencyCache"><b>${lfT('保留依赖下载缓存', 'Keep dependency download cache', 'Giữ bộ nhớ đệm tải phụ thuộc')}</b><small>${lfT('同一工作区在平台机器上恢复时可复用下载。需要联网、根文件系统可写，并关闭特权模式。', 'Reuse downloads when the same workspace is restored on the platform host. Requires network access, a writable root filesystem and unprivileged mode.', 'Tái sử dụng các gói đã tải khi khôi phục cùng workspace trên máy chủ nền tảng. Yêu cầu có mạng, hệ thống tệp gốc ghi được và tắt chế độ đặc quyền.')}</small></label>
      <input id="assetDependencyCache" name="dependencyCache" type="checkbox" class="asset-switch" role="switch" ${a.dependencyCache?'checked':''}>
    </div>
    <details class="sandbox-advanced">
      <summary>${lfT('高级设置','Advanced settings')}</summary>
      <div class="sandbox-advanced-body">
        <div class="sandbox-resource-fields">
          <div>
            <label for="assetSandboxCPU" class="asset-field-label">CPU 上限（核）</label>
            <input id="assetSandboxCPU" name="cpuCores" class="asset-input" type="number" inputmode="decimal" min="0.01" max="9223372036.854" step="0.001" aria-describedby="assetSandboxResourceHint" value="${a.cpuMillicores?a.cpuMillicores/1000:''}" placeholder="默认不限">
          </div>
          <div>
            <label for="assetSandboxMemory" class="asset-field-label">内存上限（MiB）</label>
            <input id="assetSandboxMemory" name="memoryMiB" class="asset-input" type="number" inputmode="numeric" min="6" max="8796093022207" step="1" aria-describedby="assetSandboxResourceHint" value="${escapeHTML(a.memoryMiB||'')}" placeholder="默认不限">
          </div>
          <div>
            <label for="assetSandboxStorage" class="asset-field-label">${lfT('存储上限（MiB）','Storage limit (MiB)', "Giới hạn lưu trữ (MiB)")}</label>
            <input id="assetSandboxStorage" name="storageMiB" class="asset-input" type="number" inputmode="numeric" min="1" max="8796093022207" step="1" aria-describedby="assetSandboxResourceHint" value="${escapeHTML(a.storageMiB||'')}" placeholder="${lfT('默认不限','Unlimited by default')}">
          </div>
        </div>
        <div id="assetSandboxResourceHint" class="asset-field-hint">${lfT('留空使用执行机器配置。两处都配置上限时，较低值生效。存储上限作用于容器可写层，执行机器不支持时自动跳过。','Leave blank to inherit the execution machine settings. The lower configured limit applies. The storage limit covers the container writable layer and is skipped on unsupported machines.', "Để trống để dùng cấu hình máy thực thi. Khi cả hai nơi đều đặt giới hạn, áp dụng giá trị thấp hơn. Giới hạn áp dụng cho lớp ghi của container; tự bỏ qua nếu máy không hỗ trợ.")}</div>
        <div class="asset-switch-row">
          <label for="assetPrivileged"><b>${lfT('特权模式','Privileged mode', "Chế độ đặc quyền")}</b><small>容器可访问宿主机设备，需执行机器开启特权许可。</small></label>
          <span class="asset-switch-controls">
            <button type="button" class="field-help" aria-label="${lfT('特权模式说明','About privileged mode', "Giới thiệu chế độ đặc quyền")}" title="${escapeHTML(privilegeHelp)}">?</button>
            <input id="assetPrivileged" name="privileged" type="checkbox" class="asset-switch" role="switch" ${a.privileged?'checked':''}>
          </span>
        </div>
      </div>
    </details>
  </section>
  <section class="sandbox-card sandbox-native-card" data-sandbox-drivers="native">
    <div class="sandbox-native-callout">
      <span class="sandbox-native-icon" aria-hidden="true">${huiIcon('server')}</span>
      <div>
        <b>系统轻量隔离</b>
        <p>系统轻量隔离直接使用执行机器上已安装的语言和工具，系统目录只读，只有工作区可写。需要的设置（如 JAVA_HOME、代理）写进下面的环境变量。仓库从执行机器的仓库缓存共享克隆，不重复下载。</p>
      </div>
    </div>
  </section>
  <section class="sandbox-card">
    <div class="sandbox-field">
      ${assetFieldLabel('环境变量',assetUICopy('JSON 对象，叠加到沙箱基础环境并随资产保存；不要在这里保存凭证。平台凭证、HOME/TMPDIR 和遥测变量优先级更高。','Đối tượng JSON bổ sung vào môi trường cơ sở của sandbox và lưu cùng tài nguyên; không lưu thông tin xác thực ở đây. Thông tin xác thực nền tảng, HOME/TMPDIR và biến đo từ xa có độ ưu tiên cao hơn.'),'assetSandboxEnv')}
      <textarea id="assetSandboxEnv" name="environment" class="asset-editor is-env" rows="4" spellcheck="false" placeholder='{"NAME":"value"}'>${escapeHTML(JSON.stringify(a.environment||{},null,2))}</textarea>
    </div>
  </section>
</div>`}
function assetMainPanesHTML(a,{creating,readonly}){
  const pane=(key,body)=>`<div class="asset-tabpanel" data-asset-pane="${key}" role="tabpanel">${body}</div>`;
  if(state.assetType==='rules')return pane('edit',`<textarea name="content" class="asset-editor" rows="18" placeholder="写入必须遵守的行为和约束">${escapeHTML(a.content||'')}</textarea>`)+pane('preview',`<div class="asset-md markdown-body" data-asset-preview></div>`);
  if(state.assetType==='skills'){
    if(creating)return pane('files',`<div class="asset-empty is-inline"><b>先创建技能，再上传文件</b><p>支持文件夹、.zip 压缩包或单独的 SKILL.md。</p></div>`);
    const src=assetSkillSource(a),locked=readonly||!!src;
    return pane('files',`<div class="skill-upload-block">
    ${src?`<div class="asset-source-note">${huiIcon('lock')}<span>文件来自 SkillHub v${escapeHTML(src.version)}，只读；如需新版本请点更新。</span></div>`:''}
    <div class="skill-upload-actions"${locked?' hidden':''}>
      <input type="file" id="skillFolderPick" webkitdirectory multiple style="display:none">
      <input type="file" id="skillZipPick" accept=".zip,application/zip,application/x-zip-compressed" style="display:none">
      <input type="file" id="skillMdPick" accept=".md,.markdown,text/markdown" style="display:none">
      <button type="button" class="button skill-upload-btn" id="skillFolderBtn">${huiIcon('folder')}选择文件夹</button>
      <button type="button" class="button skill-upload-btn" id="skillZipBtn">${huiIcon('download')}上传 .zip 压缩包</button>
      <button type="button" class="button skill-upload-btn skill-upload-btn-overwrite" id="skillMdBtn">${huiIcon('doc')}上传 SKILL.md</button>
    </div>
    <div id="skillUploadStatus" class="skill-upload-status">${state.skillUploadStatus||''}</div>
    ${skillFileRowsHTML(a)}
    ${locked?'':`<div class="json-help">每次上传都是<b>完全替换</b>：文件夹 / zip 替换为整批文件；单独上传 SKILL.md 会先弹出确认，然后该技能<b>只保留这一份 SKILL.md</b>${escapeHTML(lfT("。单文件 ≤10MB，最多 500 个，单技能 ≤64MB。", ". Each file ≤10MB, up to 500 files, each skill ≤64MB.", ". Mỗi tệp ≤10MB, tối đa 500 tệp, mỗi skill ≤64MB."))}<b>zip 自动解包并保留可执行位</b>；markdown / 代码 / 图片可直接预览。</div>`}
  </div>`);
  }
  if(state.assetType==='sandboxes')return pane('setup',sandboxSetupHTML(a));
  return '';
}
function assetBasicFieldsHTML(a,{creating}){
  const kind=assetKindLabel();
  let html=`<label class="asset-field-label" for="assetFieldName">名称</label><input id="assetFieldName" name="name" class="asset-input" value="${escapeHTML(a.name||'')}" required placeholder="${escapeHTML(assetUICopy(`给${kind}起个名字`,`Đặt tên cho ${assetVIKind()}`))}"><label class="asset-field-label" for="assetFieldId">标识</label><input id="assetFieldId" name="id" class="asset-input is-mono" value="${escapeHTML(a.id||'')}" required ${creating?'placeholder="如 loopforge-core"':'readonly aria-readonly="true"'}><div class="asset-field-hint">${creating?assetUICopy('创建后不可修改，用于资产引用。','Không thể thay đổi sau khi tạo; dùng để tham chiếu đến tài nguyên.'):assetUICopy('标识用于资产引用，创建后不可修改。','Mã định danh dùng để tham chiếu đến tài nguyên và không thể thay đổi sau khi tạo.')}</div><label class="asset-field-label" for="assetFieldDesc">描述</label><input id="assetFieldDesc" name="description" class="asset-input" value="${escapeHTML(a.description||'')}" placeholder="${assetUICopy('一句话说明用途','Mô tả mục đích trong một câu')}">`;
  if(state.assetType==='rules')html+=`<label class="asset-field-label" for="assetFieldPriority">优先级</label><input id="assetFieldPriority" name="priority" class="asset-input" type="number" value="${a.priority||100}"><div class="asset-field-hint">数值越大越先注入。</div>${ruleGlobalFields(a)}`;
  return html;
}
function assetAsideHTML(a,{creating}){
  return `<section class="asset-side-card"><h4>基本信息</h4>${assetBasicFieldsHTML(a,{creating})}</section>${creating?'':`<section class="asset-side-card" data-asset-refs>${assetRefsCardHTML(a)}</section><section class="asset-side-card" data-asset-overview>${assetOverviewCardHTML(a)}</section>`}`;
}
function setAssetTab(key){
  const f=$('#assetForm');if(!f)return;
  const tabs=assetPaneTabs();if(!tabs.some(([k])=>k===key))key=tabs[0][0];
  state.assetTab=key;
  f.querySelectorAll('[data-asset-tab]').forEach(b=>{const on=b.dataset.assetTab===key;b.classList.toggle('active',on);b.setAttribute('aria-selected',String(on))});
  f.querySelectorAll('[data-asset-pane]').forEach(p=>p.hidden=p.dataset.assetPane!==key);
  if(key==='preview'){const host=f.querySelector('[data-asset-preview]');const text=f.elements.content?.value||'';if(host)host.innerHTML=text.trim()?renderMarkdown(text):'<p class="asset-md-empty">还没有内容</p>'}
}
function renderAssetForm(a){
  const f=$('#assetForm');if(!f||!a)return;
  const creating=state.selectedAsset==='__new__',readonly=!creating&&!catalogOwned(a.projectId);
  const tabs=assetPaneTabs(),kind=assetKindLabel();
  const summary=state.assetType==='skills'&&!creating?`<span data-skill-summary>${skillFileSummary(a)}</span>`:'';
  const save=readonly||(!creating&&assetMetaLocked(a))?'':`<div class="asset-panel-foot"><button type="submit" class="button primary">${creating?`${huiIcon('plus')}创建${escapeHTML(kind)}`:`${huiIcon('save')}保存修改`}</button></div>`;
  f.innerHTML=`<section class="asset-panel asset-main"><div class="asset-panel-head"><div class="asset-pane-tabs" role="tablist" aria-label="${escapeHTML(kind)}内容">${tabs.map(([k,label])=>`<button type="button" role="tab" data-asset-tab="${k}">${escapeHTML(label)}</button>`).join('')}</div><span class="asset-panel-hint">${summary||escapeHTML(assetPaneHint())}</span></div><div class="asset-stage">${assetMainPanesHTML(a,{creating,readonly})}</div>${save}</section><aside class="asset-aside">${assetAsideHTML(a,{creating})}</aside>`;
  f.querySelectorAll('[data-asset-tab]').forEach(b=>b.onclick=()=>setAssetTab(b.dataset.assetTab));
  setAssetTab(state.assetTab||tabs[0][0]);
  if(state.assetType==='rules')bindRuleGlobalPicker(a);
  if(state.assetType==='sandboxes'){
    f.elements.driver.onchange=()=>syncSandboxDriverFields(f.elements.driver);
    syncSandboxDriverFields(f.elements.driver);
    const advanced=f.querySelector('.sandbox-advanced');
    advanced?.addEventListener('invalid',()=>{advanced.open=true},true);
    f.querySelectorAll('.field-help').forEach(button=>button.addEventListener('click',event=>window.HuiTooltip?.show(event.currentTarget)));
    const cache=f.elements.dependencyCache;
    if(cache){
      const security=[f.elements.readOnlyRootFS,f.elements.privileged];
      const syncCache=()=>{
        cache.disabled=readonly||security.some(input=>input.checked);
        if(cache.disabled&&!readonly)cache.checked=false;
      };
      security.forEach(input=>input.addEventListener('change',syncCache));
      syncCache();
    }
    const files=f.querySelector('[data-context-files]'),add=f.querySelector('[data-context-add]');
    if(add){
      add.disabled=readonly;
      add.onclick=()=>{
        files.insertAdjacentHTML('beforeend',sandboxContextFileHTML());
        files.lastElementChild.querySelector('[data-context-path]').focus();
        markAssetDirty();
      };
    }
    files?.addEventListener('click',event=>{
      const remove=event.target.closest('[data-context-remove]');
      if(readonly||!remove)return;
      remove.closest('[data-context-file]').remove();
      markAssetDirty();
    });
    if(readonly)files?.querySelectorAll('[data-context-remove]').forEach(button=>button.disabled=true);
  }
  f.querySelectorAll('select.asset-select').forEach(sel=>window.enhanceSelect?.(sel));
  if(readonly)f.querySelectorAll('input,textarea,select,.repo-picker-tag').forEach(el=>{if(el.type!=='file')el.disabled=true});
  else if(!creating&&assetMetaLocked(a))['name','description'].forEach(name=>{const el=f.elements[name];if(el){el.readOnly=true;el.setAttribute('aria-readonly','true');el.title='来自 SkillHub，只读'}});
  if(state.assetType==='skills'&&!creating){skillUploadButtons(readonly||!!assetSkillSource(a));bindAssetSourceActions(a)}
}
function fmtBytes(n){n=Number(n)||0;if(n<1024)return n+' B';if(n<1024*1024)return (n/1024).toFixed(1)+' KB';return (n/1024/1024).toFixed(1)+' MB'}
function skillFileSummaryText(skill){
  const refs=skill.fileRefs||[];
  const totalBytes=refs.reduce((total,file)=>total+(file.size||0),0);
  return `${refs.length} 个文件 · ${fmtBytes(totalBytes)}`;
}
function skillFileSummary(skill){
  return `<span class="chip">${skillFileSummaryText(skill)}</span>`;
}
function skillFileIcon(path){
  const ext=path.toLowerCase().split('.').pop()||'';
  if(['md','markdown'].includes(ext))return 'MD';
  if(['png','jpg','jpeg','gif','webp','svg'].includes(ext))return 'IMG';
  if(['json','yaml','yml','toml','xml'].includes(ext))return '{}';
  if(['sh','bash','py','js','ts','go','rs','css','html','sql','lua','rb','java','c','cpp','h'].includes(ext))return '<>';
  if(['zip','tar','gz','tgz','bz2','xz'].includes(ext))return 'ZIP';
  return '📄';
}
function skillFilePreviewable(path){
  const ext=path.toLowerCase().split('.').pop()||'';
  return ['md','markdown','txt','log','json','yaml','yml','xml','sh','bash','py','js','ts','go','rs','css','html','sql','lua','rb','java','c','cpp','h','png','jpg','jpeg','gif','webp','svg'].includes(ext);
}
function skillFileLang(path){
  const ext=path.toLowerCase().split('.').pop()||'';
  const m={sh:'bash',bash:'bash',py:'python',js:'javascript',ts:'typescript',go:'go',rs:'rust',rb:'ruby',lua:'lua',java:'java',c:'c',cpp:'cpp',h:'c',yaml:'yaml',yml:'yaml',toml:'toml',xml:'xml',json:'json',sql:'sql',md:'markdown',markdown:'markdown',html:'html',css:'css',svg:'xml'};
  return m[ext]||'TEXT';
}
function selectedSkill(){return (state.data.skills||[]).find(x=>x.id===state.selectedAsset)||null}
function skillWriteBlocked(){const skill=selectedSkill();return !skill||catalogForeign(skill.projectId)||!!assetSkillSource(skill)}
function refreshSkillFileTree(){
  const skill=selectedSkill();
  const host=$('#skillFileTree')||$('#assetForm .skill-upload-block > .empty-inline');
  if(!host||!skill)return;
  host.outerHTML=skillFileRowsHTML(skill);
}
function skillFileRowsHTML(a){
  const refs=a.fileRefs||[];
  if(!refs.length)return '<p class="empty-inline">还没有文件。选择文件夹或 zip 后自动上传。</p>';
  const base=`/api/skills/${encodeURIComponent(a.id)}/files`;
  const readonly=catalogForeign(a.projectId)||!!assetSkillSource(a);
  if(!(state.skillTreeCollapsed instanceof Set))state.skillTreeCollapsed=new Set();
  // 构建 VS Code 风格文件树：目录可折叠，文件带预览/下载；本项目技能才显示删除
  const root={dirs:{},files:[]};
  refs.forEach(r=>{
    const segs=r.path.split('/');
    let node=root;
    for(let i=0;i<segs.length-1;i++){
      const seg=segs[i];
      if(!node.dirs[seg])node.dirs[seg]={dirs:{},files:[]};
      node=node.dirs[seg];
    }
    node.files.push(r);
  });
  const countFiles=node=>{
    let n=node.files.length;
    Object.values(node.dirs).forEach(d=>n+=countFiles(d));
    return n;
  };
  const html=[];
  (function render(node,depth,prefix){
    Object.keys(node.dirs).sort((x,y)=>x.localeCompare(y)).forEach(d=>{
      const child=node.dirs[d];
      const full=prefix+d;
      const collapsed=state.skillTreeCollapsed.has(full);
      html.push(`<div class="skill-tree-row" data-tree-toggle="${escapeHTML(full)}" style="padding-left:${depth*14+4}px"><span class="skill-tree-caret">${collapsed?'▸':'▾'}</span><span class="skill-file-icon">📁</span><code class="skill-tree-dirname">${escapeHTML(d)}/</code><span class="chip">${countFiles(child)}</span></div>`);
      if(!collapsed){
        html.push('<div class="skill-tree-children">');
        render(child,depth+1,full+'/');
        html.push('</div>');
      }
    });
    node.files.sort((x,y)=>x.path.localeCompare(y.path)).forEach(r=>{
      const name=r.path.split('/').pop();
      const url=`${base}/${r.path.split('/').map(encodeURIComponent).join('/')}`;
      const canPreview=skillFilePreviewable(r.path);
      html.push(`<div class="skill-file-row" style="padding-left:${depth*14+18}px" title="${escapeHTML(r.path)}"><span class="skill-file-icon">${skillFileIcon(r.path)}</span><code class="skill-file-path">${escapeHTML(name)}</code><span class="chip">${fmtBytes(r.size)}</span>${(r.mode&0o111)?'<span class="chip">可执行</span>':''}<button type="button" class="skill-file-preview" data-skill-file-preview="${escapeHTML(r.path)}" title="预览" ${canPreview?'':'disabled'}>预览</button><a href="${url}" download title="下载">下载</a>${readonly?'':`<button type="button" class="skill-file-del" data-skill-file-del="${escapeHTML(r.path)}" title="删除">×</button>`}</div>`);
    });
  })(root,0,'');
  return `<div id="skillFileTree" class="skill-file-list skill-file-tree">${html.join('')}</div>`;
}
function setSkillUploadStatus(html){
  state.skillUploadStatus=html||'';
  const el=$('#skillUploadStatus');
  if(el)el.innerHTML=state.skillUploadStatus;
}
function skillUploadButtons(disabled){
  ['skillFolderBtn','skillZipBtn','skillMdBtn','skillFolderPick','skillZipPick','skillMdPick'].forEach(id=>{
    const el=$('#'+id); if(el)el.disabled=!!disabled;
  });
}
// Only platform-owned Skill upload validation wrappers are localized here.
// Captured filenames/paths remain opaque user data and are HTML-escaped at display.
function skillUploadErrorText(message){
  const raw=String(message??'');
  const local=(en,vi)=>lfT(raw,en,vi);
  if(raw==='解压后总量超过 64MB 限制')return local('Total uncompressed size exceeds the 64 MB limit.','Tổng dung lượng sau giải nén vượt giới hạn 64 MB.');
  if(raw==='SkillHub 来源技能的文件只读，请使用更新')return local('SkillHub skill files are read-only. Use Update.','Tệp kỹ năng từ SkillHub chỉ được đọc. Hãy dùng chức năng Cập nhật.');
  const templates=[
    [/^上传中存在重复路径 (.+)$/s,m=>local(`Duplicate upload path: ${m[1]}`,`Đường dẫn tải lên bị trùng: ${m[1]}`)],
    [/^zip 内含无效路径 (.+)$/s,m=>local(`ZIP contains an invalid path: ${m[1]}`,`ZIP chứa đường dẫn không hợp lệ: ${m[1]}`)],
    [/^zip 内文件 (.+) 超过 (\d+)MB 限制$/s,m=>local(`File ${m[1]} in ZIP exceeds the ${m[2]} MB limit.`,`Tệp ${m[1]} trong ZIP vượt giới hạn ${m[2]} MB.`)],
    [/^zip 内含非常规文件条目 (.+)$/s,m=>local(`ZIP contains a non-regular entry: ${m[1]}`,`ZIP chứa mục không phải tệp thông thường: ${m[1]}`)],
    [/^(.+) 不是有效的 zip 文件$/s,m=>local(`${m[1]} is not a valid ZIP file.`,`${m[1]} không phải tệp ZIP hợp lệ.`)],
    [/^路径 (.+) 与文本附加文件冲突$/s,m=>local(`Path ${m[1]} conflicts with an attached text file.`,`Đường dẫn ${m[1]} xung đột với tệp văn bản đính kèm.`)],
    [/^无效文件路径 (.+)$/s,m=>local(`Invalid file path: ${m[1]}`,`Đường dẫn tệp không hợp lệ: ${m[1]}`)],
    [/^无法读取上传文件 (.+)$/s,m=>local(`Could not read uploaded file: ${m[1]}`,`Không đọc được tệp tải lên: ${m[1]}`)],
    [/^无法读取 zip (.+)$/s,m=>local(`Could not read ZIP: ${m[1]}`,`Không đọc được ZIP: ${m[1]}`)],
    [/^无法解压 (.+)$/s,m=>local(`Could not extract: ${m[1]}`,`Không giải nén được: ${m[1]}`)],
    [/^文件 (.+) 超过 (\d+)MB 限制$/s,m=>local(`File ${m[1]} exceeds the ${m[2]} MB limit.`,`Tệp ${m[1]} vượt giới hạn ${m[2]} MB.`)],
    [/^zip (.+) 中没有可用的文件$/s,m=>local(`ZIP ${m[1]} contains no usable files.`,`ZIP ${m[1]} không có tệp sử dụng được.`)],
  ];
  for(const [pattern,render] of templates){
    const match=raw.match(pattern);
    if(match)return render(match);
  }
  return raw;
}
let skillUploadLastStart=0;
async function uploadSkillFiles(input){
  const now=Date.now();
  if(now-skillUploadLastStart<800)return; // change + 轮询双触发去重
  skillUploadLastStart=now;
  const files=[...(input.files||[])];
  if(input)input.value='';
  if(!files.length)return toast('没有读取到任何文件，请重新选择');
  const id=state.selectedAsset;
  if(state.selectedAsset==='__new__')return toast('先保存技能，再上传文件');
  if(skillWriteBlocked())return toast(assetSharedReadonlyNotice());
  const totalBytes=files.reduce((s,f)=>s+f.size,0);
  const totalLabel=fmtBytes(totalBytes);
  skillUploadButtons(true);

  // 取消控制：读文件阶段用标志位，fetch 阶段用 AbortController
  let cancelled=false;
  const ctrl=new AbortController();
  const cancelBtnHTML='<button type="button" class="skill-upload-cancel">取消</button>';
  const renderRow=(label,pct)=>`<div class="skill-upload-progress"><span>${label}</span><div class="skill-upload-bar ${pct<0?'indeterminate':''}"><i style="width:${Math.max(0,pct<0?30:pct)}%"></i></div><b class="skill-upload-pct">${pct<0?'···':`${pct}%`}</b>${cancelBtnHTML}</div>`;
  const bindCancel=()=>{const b=$('#skillUploadStatus .skill-upload-cancel');if(b)b.onclick=()=>{cancelled=true;ctrl.abort();toast('已取消上传')}};
  const setStatusRow=(label,pct)=>{setSkillUploadStatus(renderRow(label,pct));bindCancel()};

  const buildFd=parts=>{
    const fd=new FormData();
    // 相对路径走并行 paths 字段：multipart 的 filename 会被服务端只保留 basename。
    parts.forEach(p=>{fd.append('paths',p.path);fd.append('files',p.blob,p.path.split('/').pop())});
    return fd;
  };
  const finishOk=data=>{
    const i=(state.data.skills||[]).findIndex(x=>x.id===id);
    if(i>=0)state.data.skills[i]=data;else state.data.skills.push(data);
    // Success summarizes the files persisted by the server, not the uploaded ZIP.
    const refs=data.fileRefs||[];
    const savedBytes=fmtBytes(refs.reduce((sum,file)=>sum+(file.size||0),0));
    const count=refs.length;
    const summary=lfT(`已替换为 ${count} 个文件 · ${savedBytes}`,`Replaced with ${count} ${count===1?'file':'files'} · ${savedBytes}`,`Đã thay thế bằng ${count} tệp · ${savedBytes}`);
    setSkillUploadStatus(`<div class="skill-upload-ok" data-i18n-skip>✓ ${escapeHTML(summary)}（${new Date().toLocaleTimeString()}）</div>`);
    renderAssets();renderProperties();
    toast(summary,'ok');
  };
  const showFail=err=>{
    const shown=skillUploadErrorText(err.message);
    const unchanged=lfT('现有文件未改动。','Existing files were not changed.','Các tệp hiện có không bị thay đổi.');
    setSkillUploadStatus(`<div class="skill-upload-err" data-i18n-skip>✕ ${escapeHTML(shown)} · ${escapeHTML(unchanged)}</div>`);
    toast(shown,'err',8000,{data:true});
  };

  // ===== 方式 A：先逐文件读入内存（8 并发，单文件 3s 超时） =====
  const parts=new Array(files.length);
  let done=0, readBytes=0, readErr=null;
  const queue=files.map((_,idx)=>idx);
  setStatusRow(`正在读取 0/${files.length} 个文件`,-1);
  const readWithTimeout=async(f,ms)=>{
    let timer;
    const timeoutP=new Promise((_,rej)=>{timer=setTimeout(()=>rej(new Error('__read_timeout__')),ms)});
    const buf=await Promise.race([f.arrayBuffer(),timeoutP]).finally(()=>clearTimeout(timer));
    return buf;
  };
  const workers=Array.from({length:Math.min(8,files.length)},async()=>{
    while(queue.length&&!cancelled&&!readErr){
      const idx=queue.shift();
      const f=files[idx];
      const rel=f.webkitRelativePath||f.name;
      let buf;
      try{
                buf=await readWithTimeout(f,3000);
      }catch(err){
        if(err.message==='__read_timeout__'){
          readErr=new Error(`读取文件超时：${rel}。浏览器读取文件内容被系统/安全软件阻断，将尝试流式直传。`);
        }else{
          readErr=new Error(`读取文件失败：${rel}（${err.message}）`);
        }
        return;
      }
      parts[idx]={path:rel,blob:new Blob([buf])};
      done++;readBytes+=buf.byteLength;

      setStatusRow(`正在读取 ${done}/${files.length} 个文件 · 已读取 ${fmtBytes(readBytes)}`,-1);
    }
  });
  try{await Promise.all(workers)}
  catch(err){if(!readErr)readErr=new Error(`读取过程异常：${err.message}`)}
  if(cancelled){
    setSkillUploadStatus('<div class="skill-upload-err">已取消上传，现有文件未改动。</div>');
    skillUploadButtons(false);
    return;
  }

  let fetchP=null;
  if(!readErr){
    const fd=buildFd(parts);
    fetchP=fetch(`/api/skills/${encodeURIComponent(id)}/files`,{method:'POST',body:fd,signal:ctrl.signal});
  }else{
    // ===== 方式 B（降级）：流式直传原始 File，由浏览器网络进程读取 =====
    setStatusRow(`读取受阻，正在尝试流式直传 ${files.length} 个文件…`,-1);
    const fd=buildFd(files.map(f=>({path:f.webkitRelativePath||f.name,blob:f})));
    fetchP=fetch(`/api/skills/${encodeURIComponent(id)}/files`,{method:'POST',body:fd,signal:ctrl.signal});
  }

  // ===== 上传等待：模拟进度 + 看门狗 15s 必给结论 =====
  let fakePct=8;
  const ticker=setInterval(()=>{
    fakePct=Math.min(88,fakePct+Math.random()*10+4);
    setStatusRow(`上传中 ${Math.round(fakePct)}% · ${files.length} 个文件 · ${totalLabel}`,Math.round(fakePct));
  },220);
  const watchdog=setTimeout(()=>{
    ctrl.abort();
    setSkillUploadStatus('<div class="skill-upload-err">✕ 上传超过 15 秒未完成，已中止。浏览器读取/发送文件被环境阻断（常见于安全管控软件）。现有文件未改动。</div>');
  },15000);
  try{
    const res=await fetchP;
    clearTimeout(watchdog);clearInterval(ticker);

    const data=await res.json().catch(()=>({}));
    if(!res.ok)throw new Error(data.error||`HTTP ${res.status}`);
    finishOk(data);
  }catch(err){
    clearTimeout(watchdog);clearInterval(ticker);
    if(cancelled||err.name==='AbortError'){
      if(!cancelled)setSkillUploadStatus('<div class="skill-upload-err">✕ 上传超过 15 秒未完成，已中止。浏览器读取/发送文件被环境阻断（常见于安全管控软件）。现有文件未改动。</div>');
      else setSkillUploadStatus('<div class="skill-upload-err">已取消上传，现有文件未改动。</div>');
    }else{
      showFail(err);
    }
  }finally{
    skillUploadButtons(false);
  }
}
let skillMdUploadLastStart=0;
async function uploadSkillMd(input){
  const now=Date.now();
  if(now-skillMdUploadLastStart<800)return;
  skillMdUploadLastStart=now;
  const files=[...(input.files||[])];
  if(input)input.value='';
  if(!files.length)return toast('没有读取到任何文件，请重新选择');
  const file=files[0];
  const lower=(file.name||'').toLowerCase();
  if(!lower.endsWith('.md')&&!lower.endsWith('.markdown'))return toast('请选择 SKILL.md 或 .md 文件');
  if(file.size>SKILL_FILE_MAX_BYTES)return toast('SKILL.md 超过 10MB 限制','err');
  const id=state.selectedAsset;
  if(!id||id==='__new__')return toast('先保存技能，再上传文件');
  if(skillWriteBlocked())return toast(assetSharedReadonlyNotice());
  const skill=(state.data.skills||[]).find(x=>x.id===id)||{};
  const extra=(skill.fileRefs||[]).length;
  const ok=await afConfirm({
    title:'覆盖性更改',
    message:extra
      ?`这是覆盖性更改：上传后该技能将只保留 SKILL.md，现有的 ${extra} 个文件（含 scripts、文档和其他资源）全部删除。此操作不可撤销。`
      :'这是覆盖性更改：上传后该技能将只保留这一份 SKILL.md。此操作不可撤销。',
    confirmText:'确认覆盖',
    cancelText:'取消',
    danger:true
  });
  if(!ok)return;
  skillUploadButtons(true);
  setSkillUploadStatus('<div class="skill-upload-progress"><span>正在覆盖为仅 SKILL.md…</span><div class="skill-upload-bar indeterminate"><i></i></div><b class="skill-upload-pct">···</b></div>');
  try{
    const fd=new FormData();
    fd.append('paths','SKILL.md');
    fd.append('files',file,'SKILL.md');
    const res=await fetch(`/api/skills/${encodeURIComponent(id)}/files`,{method:'POST',body:fd});
    const data=await res.json().catch(()=>({}));
    if(!res.ok)throw new Error(data.error||`HTTP ${res.status}`);
    const i=(state.data.skills||[]).findIndex(x=>x.id===id);
    if(i>=0)state.data.skills[i]=data;else state.data.skills.push(data);
    setSkillUploadStatus(`<div class="skill-upload-ok">✓ 已覆盖为仅 SKILL.md · ${fmtBytes(file.size)}（${new Date().toLocaleTimeString()}）</div>`);
    renderAssets();renderProperties();
    toast('已覆盖为仅 SKILL.md','ok');
  }catch(err){
    setSkillUploadStatus(`<div class="skill-upload-err">✕ ${escapeHTML(err.message)}。现有文件未改动。</div>`);
    toast(err.message,'err',8000);
  }finally{
    skillUploadButtons(false);
  }
}
async function deleteSkillFile(path){
  if(!path)return;
  if(!await afConfirm({title:'删除文件',
    message:lfT(`确定删除 ${path} 吗？此操作不可恢复。`,`Delete ${path}? This action cannot be undone.`,`Xóa ${path}? Thao tác này không thể hoàn tác.`),
    messageLocalized:true,confirmText:'确认删除',danger:true}))return;
  const id=state.selectedAsset;
  try{
    const res=await fetch(`/api/skills/${encodeURIComponent(id)}/files/${path.split('/').map(encodeURIComponent).join('/')}`,{method:'DELETE'});
    const data=await res.json().catch(()=>({}));
    if(!res.ok)throw new Error(data.error||`HTTP ${res.status}`);
    const i=(state.data.skills||[]).findIndex(x=>x.id===id);
    if(i>=0)state.data.skills[i]=data;
    renderAssets();renderProperties();
    toast('文件已删除','ok');
  }catch(err){toast(err.message,'err')}
}
async function openSkillFilePreview(skill, path, opener){
  if(!path)return toast('无法预览：缺少文件路径','err');
  if(!skill)return toast('无法预览：未选中技能','err');
  const ref=(skill.fileRefs||[]).find(r=>r.path===path)||{};
  const url=`/api/skills/${encodeURIComponent(skill.id)}/files/${path.split('/').map(encodeURIComponent).join('/')}`;
  const host=$('#artifactPreview');
  if(!host)return toast('预览窗口不可用','err');
  const signal=openArtifactPreview({
    title:path.split('/').pop(),icon:skillFileIcon(path),details:[path],
    url,action:'下载',download:true,loading:'正在加载文件…',opener,
  });
  try{
    const res=await fetch(url,{signal});
    if(!res.ok)throw new Error(`HTTP ${res.status}`);
    const blob=await res.blob();
    const ext=(path.split('.').pop()||'').toLowerCase();
    const isImg=['png','jpg','jpeg','gif','webp','svg'].includes(ext);
    const isMd=['md','markdown'].includes(ext);
    let viewMode=isMd?'preview':'source';
    const text=isImg?'':await blob.text();
    if(signal.aborted)return;
    const objectURL=isImg?URL.createObjectURL(blob):'';
    if(objectURL)signal.addEventListener('abort',()=>URL.revokeObjectURL(objectURL),{once:true});
    const lang=skillFileLang(path);
    function renderModal(){
      const body=isImg
        ? `<div class="artifact-body"><img src="${objectURL}" alt="${escapeHTML(path)}" style="max-width:100%"></div>`
        : viewMode==='preview'
          ? `<div class="artifact-body"><div class="markdown-body">${renderMarkdown(text)}</div></div>`
          : `<div class="artifact-body"><pre class="artifact-content">${highlightCode(text, lang)}</pre></div>`;
      host.innerHTML=`<div class="artifact-preview-toolbar"><div class="artifact-toolbar-left">${isMd?`<div class="artifact-view-mode"><button type="button" class="artifact-mode-btn ${viewMode==='preview'?'active':''}" data-mode="preview">渲染预览</button><button type="button" class="artifact-mode-btn ${viewMode==='source'?'active':''}" data-mode="source">源码</button></div>`:''}<div class="artifact-evidence-badges"><span>SHA-256: <code>${escapeHTML((ref.sha256||'—').slice(0,16))}${(ref.sha256||'').length>16?'…':''}</code></span><span>${fmtBytes(ref.size||blob.size||0)}</span></div></div></div>${body}`;
      host.querySelectorAll('.artifact-mode-btn').forEach(btn=>btn.onclick=()=>{
        viewMode=btn.dataset.mode;
        renderModal();
        host.querySelector('.artifact-mode-btn.active').focus();
      });
    }
    renderModal();
  }catch(err){
    if(signal.aborted)return;
    host.innerHTML=`<div class="artifact-loading">预览失败：${escapeHTML(err.message)}</div>`;
    toast(err.message,'err');
  }
}
async function saveAsset(e){e.preventDefault();const f=e.currentTarget,items=state.data[state.assetType]||[],projectScoped=isProjectSharedAsset(state.assetType),identity=resolveAssetSaveIdentity(items,state.selectedAsset,f.elements.id.value.trim());if(identity.error)return toast(identity.error);const existing=identity.existing;if(existing&&projectScoped&&catalogForeign(existing.projectId))return toast(assetSharedReadonlyNotice());if(existing&&assetMetaLocked(existing))return toast('来自 SkillHub 的技能只读；如需新版本请点更新');let value={id:identity.id,name:f.elements.name.value.trim(),description:f.elements.description.value,projectId:existing?(existing.projectId||''):(state.projectFilter||''),shared:projectScoped&&!!existing?.shared};if(!value.id||!value.name)return toast('标识和名称不能为空');try{
  if(state.assetType==='rules'){const global=!!f.elements.global?.checked;Object.assign(value,{priority:Number(f.elements.priority.value),content:f.elements.content.value,global,workflowIds:global?selectedRuleWorkflowIds():[]})}
  if(state.assetType==='skills'){/* 文件经独立上传接口承载；此处只提交元数据。服务端会强制保留 Content/Files/FileRefs。 */}
  if(state.assetType==='sandboxes'){
    const driver=f.elements.driver.value;
    const sandbox={driver,toolchain:f.elements.toolchain.value.trim(),environment:JSON.parse(f.elements.environment.value||'{}')};
    if(driver==='docker'){
      sandbox.dockerfile={content:f.elements.dockerfileContent.value,files:sandboxContextFiles(f)};
      sandbox.readOnlyRootFS=f.elements.readOnlyRootFS.checked;
      if(f.elements.dependencyCache?.checked&&!f.elements.dependencyCache.disabled)sandbox.dependencyCache=true;
      sandbox.privileged=f.elements.privileged.checked;
      if(f.elements.cpuCores.value)sandbox.cpuMillicores=Math.round(Number(f.elements.cpuCores.value)*1000);
      if(f.elements.memoryMiB.value)sandbox.memoryMiB=Number(f.elements.memoryMiB.value);
      if(f.elements.storageMiB.value)sandbox.storageMiB=Number(f.elements.storageMiB.value);
    }
    Object.assign(value,sandbox);
  }
  const endpoints={rules:'rules',skills:'skills',sandboxes:'sandboxes'};await api(`/api/${endpoints[state.assetType]}`,{method:'PUT',body:JSON.stringify(value)});const i=items.findIndex(x=>x.id===value.id);if(state.assetType==='skills'&&existing)value={...existing,...value,fileRefs:existing.fileRefs||[],content:existing.content||'',files:existing.files||{}};if(i>=0)items[i]=value;else items.push(value);state.selectedAsset=value.id;state.assetDirty=false;
  if(identity.created){history.replaceState(history.state,'',assetViewHash(state.assetType,value.id));state.assetDetailKey='';renderAssets()}
  else{renderAssetDetailHead(value);refreshAssetAside(value)}
  renderWorkflowMeta();renderProperties();toast(identity.created?'资产已创建':'资产修改已保存');
  }catch(err){toast(err.message)}
}
