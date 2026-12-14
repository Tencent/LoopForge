// The card list refreshes independently. Keep the operator's selection tied to
// a single sample and never silently carry it over to another machine.
(()=>{
  const panel=document.querySelector('#runnerResources');
  if(!panel)return;
  const t=lfT,esc=escapeHTML;
  const fmt=n=>n==null?'—':n<1024?`${n} B`:n<1048576?`${(n/1024).toFixed(1)} KiB`:n<1073741824?`${(n/1048576).toFixed(1)} MiB`:`${(n/1073741824).toFixed(2)} GiB`;
  const date=v=>v&&Date.parse(v)>0?new Date(v).toLocaleString():'—';
  const cpu=v=>v==null?'—':v.toFixed(1)+'%';
  const sum=(list,key)=>list.length&&list.every(c=>c[key]!=null)?list.reduce((n,c)=>n+c[key],0):null;
  const labels={
    containers:t('容器','Containers'),workspaces:t('工作区','Workspaces'),events:t('回收记录','History'),
    release:t('仅回收容器','Release containers'),archive:t('归档并清理','Archive & clean'),discard:t('强制清理','Discard files'),
    leased:t('已分配','Leased'),queued:t('等待调度','Queued'),running:t('执行中','Running'),waiting:t('等待中','Waiting'),
    succeeded:t('成功','Succeeded'),cancelled:t('取消','Cancelled'),failed:t('失败','Failed'),paused:t('暂停','Paused'),
    cleanup:t('工作区清理','Workspace cleanup'),success:t('已完成','Completed'),canceled:t('已取消','Canceled'),busy:t('使用中','Busy'),unknown:t('未匹配','Unmatched'),pending:t('处理中','Pending'),
    completed:t('已完成','Completed'),unconfirmed:t('未确认','Unconfirmed'),idle:t('空闲','Idle'),exited:t('已停止','Exited')
  };
  const failures={limit:t('归档超限','Archive too large'),count:t('文件数超限','Too many files'),disk:t('磁盘空间不足','Out of disk space'),permission:t('归档权限不足','Permission denied'),timeout:t('归档超时','Archive timeout'),offline:t('执行机器不可用','Runner offline'),checkpoint:t('归档失败','Archive failed')};
  const label=v=>esc(labels[v]||v||labels.unknown);
  const button=(key,text,extra='')=>`<button type="button" class="button small ghost" data-rc="${key}" ${extra}>${text}</button>`;
  const options=entries=>entries.map(([key,v])=>`<option value="${esc(key)}">${esc(v)}</option>`).join('');
  const el=key=>panel.querySelector('[data-rc="'+key+'"]');
  let generation=0,tab,rows=[],selected=new Set(),data,path,working=false;
  const current=()=>rows.filter(w=>selected.has(w.runId));
  function close(){
    generation++;
    panel.hidden=true;
    panel.replaceChildren();
    data=null;rows=[];selected.clear();
  }
  function message(value){if(el('status'))el('status').textContent=value}
  async function open(id){
    if(working)return;
    close();
    const ticket=generation;
    tab='containers';
    panel.hidden=false;
    panel.innerHTML=`<div class="rc-head"><h2>${t('资源管理','Resources')}</h2>
      <select data-rc="machine" aria-label="${t('执行机器','Runner')}"></select>
      <span role="status" data-rc="status"></span>
      ${button('refresh',t('刷新','Refresh'))}${button('sizes',t('扫描磁盘大小','Measure disk usage'))}${button('close',t('收起','Close'))}</div>
      <div data-rc="body"></div>`;
    panel.scrollIntoView?.({block:'nearest'});
    try{
      const machines=id?[state.runners.find(r=>r.id===id)].filter(Boolean):await api('/api/runners/resource-machines');
      if(ticket!==generation)return;
      const machineName=m=>m.id==='platform-local'?t('本地工作区','Local worker'):(m.name||m.id);
      el('machine').innerHTML=options(machines.map(m=>[m.id,machineName(m)+(m.status==='online'?'':' · '+t('离线','Offline'))]));
      if(!machines.length){message(t('没有可查询的执行机器','No machines available'));return}
      // The platform card opens the shared list: prefer a machine that can
      // answer rather than an offline Runner's card.
      if(!id){const pick=machines.find(m=>m.status==='online')||machines.find(m=>m.id==='platform-local')||machines[0];el('machine').value=pick.id}
      await refresh();
    }catch(err){if(ticket===generation)message(err.message)}
  }
  async function refresh(sizes=false,result=''){
    const machine=el('machine')?.value;
    if(!machine||working)return;
    const ticket=++generation;
    path='/api/runners/'+encodeURIComponent(machine)+'/resources';
    selected.clear();rows=[];data=null;
    el('body').replaceChildren();
    message(sizes?t('正在测量磁盘占用…','Measuring disk usage…'):t('正在采样…','Sampling…'));
    try{
      const response=await api(path+(sizes?'?sizes=1':''));
      if(ticket!==generation)return;
      data=response;
      for(const w of data.machine.workspaces||[]){
        const s=data.runs[w.runId]||{};
        const cs=w.containers||[];
        const used=Date.parse(s.lastUsed);
        const minutes=used>0?Math.max(0,Math.floor((Date.parse(data.machine.at)-used)/60000)):null;
        const user=state.data?.users?.find(u=>u.id===s.user);
        rows.push({...w,...s,containers:cs,minutes,owner:user?.loginName||s.user||'—',
          activity:w.busy?'busy':s.task||s.status||'unknown',memory:sum(cs,'memory'),cpu:sum(cs,'cpu'),writable:sum(cs,'writable')});
      }
      message([result,date(data.machine.at),data.machine.partial?t('部分指标不可用','Partial sample'):''].filter(Boolean).join(' · '));
      render();
    }catch(err){
      if(ticket!==generation)return;
      message(err.message);
      try{
        const events=await api(path+'?history=1');
        if(ticket===generation){data={events};el('body').innerHTML=history()}
      }catch{}
    }
  }
  function render(){
    const m=data.machine,q=data.tasks||{},used=(q.running||0)+(q.leased||0);
    const stats=[
      [t('任务并发','Task slots'),data.limit?`${used} / ${data.limit}`:'—',t('等待调度','Queued')+' '+(q.queued||0)+' · '+t('清理','Cleanup')+' '+(q.cleanup||0)],
      [t('容器','Containers'),rows.reduce((n,r)=>n+r.containers.length,0),t('可回收候选','Candidates')+' '+rows.filter(r=>r.release).reduce((n,r)=>n+r.containers.length,0)],
      ['CPU',cpu(m.cpu),m.cores+t(' 核',' cores')+' · '+(m.load||'—')],
      [t('可用内存','Free memory'),m.memory?fmt(m.available):'—',t('总计 ','Total ')+fmt(m.memory||null)],
      [t('可用磁盘','Free disk'),m.disk?fmt(m.free):'—',t('总计 ','Total ')+fmt(m.disk||null)]
    ];
    el('body').innerHTML=`<div class="rc-stats">${stats.map(([k,v,h])=>`<div><small>${esc(k)}</small><b>${esc(String(v))}</b><small>${esc(h)}</small></div>`).join('')}</div>
      <div class="rc-tabs">${['containers','workspaces','events'].map(k=>button(k,labels[k],`aria-pressed="${tab===k}"`)).join('')}</div>
      ${tab==='events'?history():`<div class="rc-filters">
       <input type="search" data-rc="search" placeholder="${t('项目、用户、Run 或容器','Project, user, run or container')}" aria-label="${t('搜索资源','Search resources')}">
       <select data-rc="filter" aria-label="${t('状态','Status')}">${options([['',t('全部状态','All states')],['error',t('归档失败','Archive failed')],['eligible',t('可回收候选','Reclaimable')],...Array.from(new Set(rows.map(w=>w.activity)),k=>[k,labels[k]||k])])}</select>
       <select data-rc="sort" aria-label="${t('排序','Sort')}">${options([['memory',t('内存','Memory')],['cpu','CPU'],[tab==='containers'?'writable':'bytes',t('磁盘','Disk')],['minutes',t('空闲时间','Idle time')]].map(([k,v])=>[k,v+' ↓']))}</select>
       <label>${t('空闲 ≥','Idle ≥')} <input type="number" min="0" data-rc="idle"> min</label></div>
       <div class="rc-bulk" data-rc="bulk"></div><div class="rc-scroll" data-rc="table"></div>`}`;
    if(tab!=='events')table();
  }
  function history(){
    return grid([t('时间','Time'),t('操作人','Operator'),'Run',t('操作','Action'),t('结果','Outcome')],(data.events||[]).map(e=>{
      const user=state.data?.users?.find(u=>u.id===e.userId);
      return `<tr><td>${date(e.at)}</td><td>${e.userId?esc(user?.loginName||String(e.userId)):t('执行机器','Runner')}</td><td>${esc(e.runId)}</td><td>${label(e.action)}</td><td>${label(e.outcome)}</td></tr>`;
    }));
  }
  function grid(cols,lines){
    return `<div class="rc-grid"><table><thead><tr>${cols.map(c=>`<th>${c}</th>`).join('')}</tr></thead><tbody>${lines.join('')||`<tr><td colspan="${cols.length}">${t('暂无记录','No records')}</td></tr>`}</tbody></table></div>`;
  }
  function visible(){
    const value=el('search').value.toLowerCase(),filter=el('filter').value,sort=el('sort').value,idle=+el('idle').value;
    return rows.filter(w=>(tab==='containers'?w.containers.length:w.exists)&&
      (!idle||w.minutes>=idle&&w.activity!=='busy'&&w.activity!=='running')&&
      (!filter||filter===w.activity||filter==='error'&&w.failure||filter==='eligible'&&w[tab==='containers'?'release':'archive'])&&
      [w.project,w.owner,w.issue,w.runId,...w.containers.flatMap(c=>[c.name,c.id])].join(' ').toLowerCase().includes(value))
      .sort((a,b)=>(b[sort]??-1)-(a[sort]??-1));
  }
  function table(){
    const containers=tab==='containers',action=containers?'release':'archive';
    const cols=[t('项目 / Run','Project / Run'),t('状态','Status'),t('空闲 / 分钟','Idle / min'),...(containers?[t('容器 / Docker 状态','Container / Docker state'),'CPU',t('内存','Memory'),t('可写层','Writable')]:[t('文件大小','File size'),t('最近使用','Last used'),t('归档','Checkpoint')]),t('操作','Action')];
    el('table').innerHTML=grid(cols,visible().map(w=>{
      const run=esc(w.runId),id=`data-id="${run}"`;
      const name=esc(w.project||'')+(w.issue?' #'+Number(w.issue):'');
      const first=`<label><input type="checkbox" data-pick="${run}" ${selected.has(w.runId)?'checked':''} ${w[action]?'':'disabled'}> ${name}</label>
        <a href="#/runs/${encodeURIComponent(w.runId)}">${run}</a><small>${t('用户','User')} · ${esc(String(w.owner))}</small>`;
      const actions=(w[action]?button(action,labels[action],id):'')+(!containers&&w.discard?button('discard',labels.discard,id):'');
      const items=containers?w.containers:[null];
      return items.map((c,i)=>{
        const span=`rowspan="${items.length}"`;
        const status=failures[w.failure]||date(w.saved);
        return `<tr>${i?'':`<td ${span}>${first}</td><td ${span}><span class="rc-state">${label(w.activity)}</span>${containers&&w.failure?`<small>${failures[w.failure]}</small>`:''}</td><td ${span}>${['running','busy'].includes(w.activity)?'—':w.minutes??'—'}</td>`}
          ${c?`<td><b>${c.name.endsWith('-browser')?t('浏览器','Browser'):c.name.endsWith('-scripts')?t('脚本','Scripts'):t('主容器','Main')} · ${esc(c.name)}</b><small>${esc(c.state)} · ${esc(c.id.slice(0,12))} · ${date(c.created)}</small></td><td>${cpu(c.cpu)}</td><td>${fmt(c.memory)}</td><td>${fmt(c.writable)}</td>`:
          `<td>${fmt(w.bytes)}</td><td>${date(w.lastUsed)}</td><td>${status}</td>`}
          ${i?'':`<td ${span}>${actions||'—'}</td>`}</tr>`;
      }).join('');
    }));
    bulk();
  }
  function bulk(){
    const list=current(),cs=list.flatMap(w=>w.containers),key=tab==='containers'?'release':'archive';
    el('bulk').innerHTML=button('select',t('选择可回收项','Select eligible'))+button('clear',t('清空','Clear'))+
      button(key,labels[key]+' ('+list.length+')',list.length?'':'disabled')+
      `<small>${t('选中资源估算','Selected estimate')} · ${t('内存','Memory')} ${fmt(sum(cs,'memory'))} · ${t('磁盘','Disk')} ${fmt(key==='release'?sum(cs,'writable'):sum(list,'bytes'))}</small>`;
  }
  async function act(action,id){
    const list=id?rows.filter(r=>r.runId===id):current(),target=path;
    if(!list.length||working)return;
    const ticket=generation;
    const warning=action==='release'?t('将移除此组全部容器。保留工作区文件，容器可写层和浏览器会话将丢失。','Remove all containers in each group. Workspace files stay. Writable layers and browser sessions will be lost.'):
      action==='archive'?t('仅在归档成功并满足空闲条件后删除工作区。','Remove idle workspaces only after successful archival.'):
      t('跳过归档，永久删除未保存的工作区文件，无法撤销。','Skip archival and permanently delete unsaved workspace files.');
    const names=list.map(w=>w.runId).join(', ');
    if(!await afConfirm({title:labels[action]+' ('+list.length+')',message:warning+' '+names,isDanger:true,confirmText:labels[action]}))return;
    if(action==='discard'&&await afPrompt({title:labels.discard,label:t('输入 Run ID 确认','Enter run ID to confirm'),message:id})!==id)return;
    if(ticket!==generation||working)return;
    working=true;
    panel.inert=true;
    let ok=0,queued=0,reason='';
    try{
      for(const [index,w] of list.entries()){
        message(`${labels[action]} · ${index+1} / ${list.length}`);
        try{
          const res=await api(target,{method:'POST',body:JSON.stringify({action,runId:w.runId,revision:w.revision,ids:w.containers.map(c=>c.id),confirm:action==='discard'?id:''})});
          if(res.outcome==='queued')queued++;else ok++;
        }catch(err){reason=err.message}
      }
    }finally{working=false;panel.inert=false}
    if(ticket===generation)await refresh(false,`${labels.completed} ${ok} · ${labels.queued} ${queued} · ${labels.unconfirmed} ${list.length-ok-queued} ${reason}`);
  }
  document.addEventListener('click',e=>{
    const trigger=e.target.closest?.('[data-resources]');
    if(trigger&&trigger.closest('#runnersView'))void open(trigger.dataset.resources);
  });
  panel.onclick=e=>{
    const b=e.target.closest('[data-rc]');
    if(!b||working)return;
    const key=b.dataset.rc;
    if(key==='close')close();
    if(key==='refresh'||key==='sizes')void refresh(key==='sizes');
    if(['containers','workspaces','events'].includes(key)){tab=key;selected.clear();render()}
    if(key==='clear'||key==='select'){selected=new Set(key==='clear'?[]:visible().filter(w=>w[tab==='containers'?'release':'archive']).map(w=>w.runId));table()}
    if(['release','archive','discard'].includes(key))void act(key,b.dataset.id);
  };
  panel.oninput=e=>{
    if(e.target.dataset.pick){
      if(e.target.checked)selected.add(e.target.dataset.pick);else selected.delete(e.target.dataset.pick);
      bulk();
    }else if(['search','idle','filter','sort'].includes(e.target.dataset.rc)){selected.clear();table()}
  };
  panel.onchange=e=>{if(e.target===el('machine'))void refresh()};
})();
