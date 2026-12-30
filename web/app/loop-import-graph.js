// A read-only graph of the actual edges. Fold a single chain into rows to
// keep long templates legible. Branches keep their own lanes within each rank.
function loopGraphLayout(nodes,edges,width,height){
  const index=new Map(nodes.map((n,i)=>[n.id,i]));
  const links=edges.map(e=>({from:index.get(e.source),to:index.get(e.target)}));
  const count=nodes.length;
  const chain=links.length===count-1&&links.every(l=>l.from+1===l.to)&&new Set(links.map(l=>l.from)).size===links.length;
  const narrow=width<655||height<335;
  const dense=narrow&&height<335&&count>6;
  const w=narrow?166:198,h=dense?62:narrow?78:96;
  const gapX=narrow?38:56,gapY=dense?28:narrow?39:78;
  const cells=[];
  let cols,rows;
  if(chain){
    // Prefer a balanced two- or three-row overview, even on short screens.
    const short=count===8&&width>800&&height<440;
    const columns=short?4:count===4||width<490?2:3;
    cols=Math.min(count,columns);
    rows=Math.ceil(count/cols);
    for(let i=0;i<count;i++){
      const row=Math.floor(i/cols);
      cells.push({col:row%2?cols-1-i%cols:i%cols,row});
    }
  }else{
    const parents=nodes.map(()=>[]);
    for(const {from,to} of links)parents[to].push(from);
    const ranks=[];
    for(let i=0;i<count;i++){
      const rank=parents[i].reduce((r,j)=>Math.max(r,cells[j].rank+1),0);
      (ranks[rank]??=[]).push(i);
      cells[i]={rank};
    }
    const lanes=ranks.reduce((max,items)=>Math.max(max,items.length),0);
    cols=narrow?lanes:ranks.length;
    rows=narrow?ranks.length:lanes;
    for(const list of ranks)list.forEach((i,j)=>{
      const lane=j+(lanes-list.length)/2,rank=cells[i].rank;
      Object.assign(cells[i],narrow?{col:lane,row:rank}:{col:rank,row:lane});
    });
  }
  for(const [i,n] of nodes.entries()){
    if(n.rejectTo)links.push({from:i,to:index.get(n.rejectTo),reject:true});
  }
  const padX=narrow?14:32,padY=dense?14:narrow?19:38;
  const positions=cells.map(({col,row})=>({x:padX+col*(w+gapX),y:padY+row*(h+gapY)}));
  const graphWidth=cols*w+(cols-1)*gapX+2*padX;
  const graphHeight=rows*h+(rows-1)*gapY+2*padY;
  // Rounded orthogonal detours use the gutters, never the body of a node.
  function path(points){
    let d='M'+points[0];
    for(let i=1;i<points.length-1;i++){
      const [x,y]=points[i];
      const toward=([a,b])=>{
        const dx=a-x,dy=b-y,k=Math.min(.5,14/(Math.hypot(dx,dy)||1));
        return [x+dx*k,y+dy*k];
      };
      d+=' L'+toward(points[i-1])+' Q'+points[i]+' '+toward(points[i+1]);
    }
    return d+' L'+points.at(-1);
  }
  for(const l of links){
    const a=positions[l.from],b=positions[l.to];
    const x=a.x+w/2,y=a.y+h/2,u=b.x+w/2,v=b.y+h/2;
    const dx=Math.sign(u-x),dy=Math.sign(v-y);
    if(l.reject||(!chain&&cells[l.to].rank>cells[l.from].rank+1)){
      // Offset return ports from the main route, including opposite edges
      // between the same two nodes. Longer jumps run around the outside.
      const sx=x+(dx||-1)*w*.24,tx=u-(dx||-1)*w*.24;
      const dir=dy||-1;
      const sy=y+dir*h/2,ty=v+(dy?-dir:dir)*h/2;
      const gy=Math.max(7,sy+dir*gapY*.46);
      const end=ty+(dy?-dir:dir)*5;
      if(chain&&(!dy||Math.abs(a.y-b.y)<=h+gapY)){
        l.d=dx?path([[sx,sy],[sx,gy],[tx,gy],[tx,end]]):path([[sx,sy],[sx,end]]);
        if(dx&&gy>12&&Math.abs(tx-sx)>76)l.label={x:(sx+tx)/2,y:gy};
      }else if(narrow||chain){
        const rail=x+u<graphWidth?padX*.28:graphWidth-padX*.28;
        const by=ty-dir*gapY*.46;
        l.d=path([[sx,sy],[sx,gy],[rail,gy],[rail,by],[tx,by],[tx,end]]);
      }else{
        const dirX=dx||1,ax=x+dirX*w/2,bx=u-dirX*w/2;
        const ay=y-h*.22,by=v-h*.22,p=ax+dirX*gapX*.42,q=bx-dirX*gapX*.42;
        l.d=path([[ax,ay],[p,ay],[p,10],[q,10],[q,by],[bx-dirX*4,by]]);
      }
    }else if(chain?dx:!narrow){
      const mid=(x+u)/2;
      l.d=`M${x+dx*w/2},${y} C${mid},${y} ${mid},${v} ${u-dx*(w/2+4)},${v}`;
    }else{
      const mid=(y+v)/2;
      l.d=`M${x},${y+dy*h/2} C${x},${mid} ${u},${mid} ${u},${v-dy*(h/2+4)}`;
    }
  }
  return {positions,links,w,h,width:graphWidth,height:graphHeight,narrow,dense};
}

function loopGraphHTML(nodes){
  const t=lfT,icon=huiIcon;
  const control=(id,label,glyph)=>`<button type="button" data-graph="${id}" aria-label="${label}" data-tip="${label}">${glyph}</button>`;
  return `<div class="li-graph">
    <div class="li-viewport" role="group" aria-label="${t('LOOP 流程图','LOOP graph')}">
      <div class="li-stage"><svg class="li-lines" aria-hidden="true"></svg>
      ${nodes.map((n,i)=>`<div class="li-tile">
        <button type="button" class="li-node" data-item="${i}" aria-controls="li-reader" aria-pressed="false" tabindex="-1"></button>
        ${n.type==='agent'?`<select class="li-quick" aria-label="${escapeHTML(n.name)} · Agent" data-quick="${i}" tabindex="-1"></select>`:''}
      </div>`).join('')}</div>
    </div>
    <div class="li-legend"><span>${t('执行路径','Execution')}</span>${nodes.some(n=>n.rejectTo)?`<span>${t('打回','Rework')}</span>`:''}</div>
    <div class="li-zoom">
      ${control('out',t('缩小','Zoom out'),'<svg viewBox="0 0 24 24"><path d="M5 12h14" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>')}
      ${control('reset',t('原始大小','Actual size'),'100%')}
      ${control('in',t('放大','Zoom in'),icon('plus'))}
      ${control('fit',t('适应画布','Fit to view'),icon('crosshair'))}
    </div>
    ${control('expand',t('展开画布','Expand canvas'),icon('expand'))}
  </div>`;
}

function mountLoopGraph(host,nodes,edges,content,quick){
  const viewport=host.querySelector('.li-viewport'),stage=viewport.firstElementChild;
  const buttons=[...stage.querySelectorAll('[data-item]')],svg=stage.querySelector('.li-lines');
  const action=k=>host.querySelector(`[data-graph="${k}"]`);
  let layout,scale=1,x=0,y=0,drag=null,active=0;
  const clamp=(n,min,max)=>Math.min(max,Math.max(min,n));
  function transform(){
    const limit=(pos,size,span)=>clamp(pos,Math.min(-12,span-size-12),Math.max(12,span-size+12));
    x=limit(x,layout.width*scale,viewport.clientWidth);
    y=limit(y,layout.height*scale,viewport.clientHeight);
    stage.style.transform=`translate(${x}px,${y}px) scale(${scale})`;
    action('reset').textContent=Math.round(scale*100)+'%';
    action('out').disabled=scale<=.25;
    action('in').disabled=scale>=2;
  }
  function focusNode(){
    const p=layout.positions[active],w=viewport.clientWidth,h=viewport.clientHeight;
    const left=x+p.x*scale,top=y+p.y*scale;
    if(left<2||left+layout.w*scale>w-2)x=w/2-(p.x+layout.w/2)*scale;
    if(top<2||top+layout.h*scale>h-2)y=h/2-(p.y+layout.h/2)*scale;
    transform();
  }
  function fit(overview=false){
    const {clientWidth:w,clientHeight:h}=viewport;
    const max=layout.narrow?1:1.12;
    // Keep huge imports readable on entry. Explicit Fit shows all nodes.
    const minimum=overview||nodes.length<=8?0:.7;
    scale=w&&h?clamp(Math.min(w/layout.width,h/layout.height),minimum,max):1;
    x=(w-layout.width*scale)/2;
    y=(h-layout.height*scale)/2;
    focusNode();
  }
  function resize(){
    layout=loopGraphLayout(nodes,edges,viewport.clientWidth,viewport.clientHeight);
    stage.classList.toggle('li-compact',layout.narrow);
    stage.classList.toggle('li-dense',layout.dense);
    Object.assign(stage.style,{width:layout.width+'px',height:layout.height+'px'});
    layout.positions.forEach(({x,y},i)=>Object.assign(buttons[i].parentElement.style,
      {left:x+'px',top:y+'px',width:layout.w+'px',height:layout.h+'px'}));
    const markers=['normal','active','reject'].map(id=>`<marker id="li-arrow-${id}" markerUnits="userSpaceOnUse" markerWidth="10" markerHeight="12" refX="8" refY="6" orient="auto">
      <path class="li-${id}" d="M1 1L8 6 1 11" fill="none" stroke-width="2.1" stroke-linejoin="round" stroke-linecap="round"/></marker>`).join('');
    const paths=layout.links.map(l=>`<path d="${l.d}" class="li-edge" fill="none"/>`).join('');
    const label=lfT('打回','Rework');
    svg.innerHTML=`<defs>${markers}</defs>`+paths+layout.links.filter(l=>l.label).map(({label:{x,y}})=>`<text x="${x}" y="${y+4}" class="li-turn-label" text-anchor="middle">${label}</text>`).join('');
    select(active,false);
    fit();
  }
  function select(i,pan=true){
    active=i;
    const paths=svg.querySelectorAll('.li-edge');
    layout.links.forEach(({from,to,reject},j)=>{
      const style=reject?'reject':from===i||to===i?'active':'normal';
      paths[j].setAttribute('class','li-edge li-'+style);
      paths[j].setAttribute('marker-end','url(#li-arrow-'+style+')');
    });
    if(pan)focusNode();
  }
  function refresh(i){
    const b=buttons[i];
    b.dataset.kind=nodes[i].type;
    b.innerHTML=content(nodes[i],i);
    const picker=b.nextElementSibling;
    if(picker)quick(picker,nodes[i]);
    window.AgentFlowHarnessIcons?.hydrate(b);
  }
  function zoom(next,cx=viewport.clientWidth/2,cy=viewport.clientHeight/2){
    const factor=clamp(next,Math.min(.25,scale),2)/scale;
    x=cx-(cx-x)*factor;y=cy-(cy-y)*factor;scale*=factor;
    transform();
  }
  function control(key){
    if(key==='fit')fit(true);
    else if(key==='expand'){
      const expanded=host.classList.toggle('li-expanded');
      const label=expanded?lfT('收起画布','Collapse canvas'):lfT('展开画布','Expand canvas');
      action(key).setAttribute('aria-label',label);
      action(key).dataset.tip=label;
      action(key).setAttribute('aria-pressed',expanded);
    }else zoom(key==='reset'?1:scale*(key==='in'?1.2:1/1.2));
  }
  viewport.onpointerdown=e=>{
    if(e.button||e.target.closest('button,select'))return;
    viewport.setPointerCapture(e.pointerId);
    drag={dx:e.clientX-x,dy:e.clientY-y};
    viewport.classList.add('dragging');
  };
  viewport.onpointermove=e=>{
    if(!drag)return;
    x=e.clientX-drag.dx;y=e.clientY-drag.dy;
    transform();
  };
  viewport.onlostpointercapture=()=>{drag=null;viewport.classList.remove('dragging')};
  viewport.addEventListener('wheel',e=>{
    e.preventDefault();
    if(e.ctrlKey||e.metaKey){
      const r=viewport.getBoundingClientRect();
      zoom(scale*Math.exp(-e.deltaY*.005),e.clientX-r.left,e.clientY-r.top);
    }else{
      x-=e.deltaX;y-=e.deltaY;transform();
    }
  },{passive:false});
  buttons.forEach((_,i)=>refresh(i));
  resize();
  const observer=window.ResizeObserver&&new ResizeObserver(resize);
  observer?.observe(viewport);
  return {select,refresh,control,dispose:()=>observer?.disconnect()};
}
