// RSI owns its drawer. A response can update it only while its sequence is current.
const evoDrawerState={seq:0,opener:null};

// ---------- 行级辅助：返回 HTML 字符串，调用方负责转义传入内容 ----------
function kbRow(main,side='',opt={}){
  const go=!!opt.go;
  return `<div class="kb-row${opt.cls?` ${opt.cls}`:''}${go?' kb-go':''}"${go?' role="button" tabindex="0"':''}${opt.attrs?` ${opt.attrs}`:''}>${opt.icon?`<span class="kb-row-icon" aria-hidden="true">${huiIcon(opt.icon)}</span>`:''}<div class="kb-row-main">${main}</div>${side}${go?'<span class="kb-chev" aria-hidden="true">›</span>':''}</div>`;
}
// head 为面板头内部 HTML；label 用于 aria-label。
function kbPanel(head,body,opt={}){return `<section class="kb-panel"${opt.label?` aria-label="${escapeHTML(opt.label)}"`:''}${opt.attrs?` ${opt.attrs}`:''}><div class="kb-panel-head${opt.headCls?` ${opt.headCls}`:''}">${head}</div>${body}</section>`}
function kbPanelTitle(title,meta=''){return `<h3>${title}</h3>${meta?`<span class="kb-panel-meta">${meta}</span>`:''}`}
// tone 取 ok|warn|err，空值为中性灰。
const KB_BADGE_TONES={ok:'success',warn:'warn',err:'error',info:'info'};
function kbBadge(label,tone='',title=''){return `<span class="hui-badge" data-size="sm" data-tone="${KB_BADGE_TONES[tone]||'neutral'}"${title?` title="${escapeHTML(title)}"`:''}><span class="hui-badge-label">${label}</span></span>`}
function kbText(title,desc=''){return `<div class="kb-row-title">${title}</div>${desc?`<div class="kb-row-desc">${desc}</div>`:''}`}
function kbValue(html,cls='',title=''){return `<span class="kb-row-value${cls?` ${cls}`:''}"${title?` title="${escapeHTML(title)}"`:''}>${html}</span>`}
function kbCaption(text,cls=''){return `<div class="kb-cap${cls?` ${cls}`:''}">${text}</div>`}

// ---------- 通用右侧抽屉 ----------
function kbDrawerIsOpen(){return !!$('#kbDrawer')?.classList.contains('open')}

// sub、body、foot 为 HTML；返回本次打开的序号，异步填充前用它判断抽屉是否已被替换或关闭。
function kbDrawerOpen(title,sub,body,foot='',opt={}){
  const drawer=$('#kbDrawer');
  if(!drawer)return 0;
  const wasOpen=kbDrawerIsOpen();
  if(!wasOpen)evoDrawerState.opener=opt.opener||document.activeElement;
  $('#kbDrawerTitle').textContent=title||'';
  $('#kbDrawerSub').innerHTML=sub||'';
  const host=$('#kbDrawerBody');host.innerHTML=body||'';host.scrollTop=0;
  const footer=$('#kbDrawerFoot');footer.hidden=!foot;footer.innerHTML=foot||'';
  drawer.inert=false;drawer.removeAttribute('inert');
  drawer.classList.add('open');drawer.setAttribute('aria-hidden','false');
  $('#kbScrim')?.classList.add('open');
  if(!drawer.contains(document.activeElement))$('#kbDrawerClose').focus({preventScroll:true});
  return ++evoDrawerState.seq;
}

function kbDrawerClose(){
  const drawer=$('#kbDrawer');
  if(!drawer||!kbDrawerIsOpen())return;
  evoDrawerState.seq++;
  drawer.classList.remove('open','evo-owned','evo-wide');drawer.setAttribute('aria-hidden','true');drawer.inert=true;drawer.setAttribute('inert','');
  $('#kbScrim')?.classList.remove('open');
  const {opener}=evoDrawerState;
  evoDrawerState.opener=null;
  if(opener?.isConnected&&opener!==document.body)opener.focus?.({preventScroll:true});
}

document.addEventListener('click',e=>{
  if(e.target.closest('#kbDrawerClose')||e.target.id==='kbScrim')return kbDrawerClose();
  const run=e.target.closest('#kbDrawer [data-kb-run]');
  if(run){e.preventDefault();const id=run.dataset.kbRun;kbDrawerClose();switchView('runs');showRunDetail(id)}
});
document.addEventListener('keydown',e=>{
  if(e.key==='Escape'&&kbDrawerIsOpen()){e.preventDefault();kbDrawerClose();return}
  if((e.key==='Enter'||e.key===' ')&&e.target.matches?.(':is(#evolutionView,#kbDrawer) .kb-go')){e.preventDefault();e.target.click()}
});
