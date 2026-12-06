// Compact statistics panels using the existing Harness filters and card styles.
function obsSummaryStats(){
  const dashboard=state.analytics?.dashboard;
  if(!dashboard)return null;
  if(obsTrendGrain()==='all')return {...dashboard,delivered:dashboard.deliveredIssues||0};
  const point=(dashboard.trend||[]).find(p=>p.date===obsPeriodKey())||{};
  return {...point,delivered:Number(point.sopDelivered||0)+Number(point.vibeDelivered||0)};
}
function obsSummaryValues(items,klass=''){
  return `<div class="obs-summary-values ${klass}">${items.map(item=>{
    const [key,label,value,tip,meta]=item;
    const icon=meta?.icon?`<span class="obs-kpi-icon" data-tone="${escapeHTML(meta.tone||'accent')}" aria-hidden="true">${obsIcon(meta.icon,17)}</span>`:'';
    const sub=meta?.sub?`<div class="obs-kpi-sub">${escapeHTML(meta.sub)}</div>`:'';
    const inner=`<div class="obs-kpi-label">${escapeHTML(label)}</div><div class="obs-kpi-value"><b class="num" data-obs-count>${escapeHTML(value)}</b></div>${sub}`;
    return `<div class="obs-kpi" data-obs-stat="${key}"${tip?` title="${escapeHTML(tip)}" tabindex="0"`:''}>${icon?`${icon}<div class="obs-kpi-body">${inner}</div>`:inner}</div>`;
  }).join('')}</div>`;
}
function obsSummaryLegend(kind){
  return `<div class="obs-human-legend">${obsDashboardSeries(kind,[]).map((s,i)=>`<span><i class="${i===1?'blue':i===2?'amber':''}"></i>${escapeHTML(s.name)}</span>`).join('')}</div>`;
}
function obsSummaryCard(){
  const stats=obsSummaryStats(),attempts=Number(stats?.succeededRuns||0)+Number(stats?.failedRuns||0);
  const points=obsTrendWindow(state.analytics?.dashboard?.trend||[]);
  const sopDel=obsTrendGrain()==='all'
    ?points.reduce((n,p)=>n+Number(p.sopDelivered||0),0)
    :Number(stats?.sopDelivered||0);
  const vibeDel=obsTrendGrain()==='all'
    ?points.reduce((n,p)=>n+Number(p.vibeDelivered||0),0)
    :Number(stats?.vibeDelivered||0);
  const deliveredSub=stats&&(sopDel||vibeDel)?`LOOP ${sopDel} · Vibe ${vibeDel}`:'';
  const successSub=attempts?lfT(`成功 ${stats.succeededRuns||0} · 失败 ${stats.failedRuns||0}`,`${stats.succeededRuns||0} succeeded · ${stats.failedRuns||0} failed`,`${stats.succeededRuns||0} thành công · ${stats.failedRuns||0} thất bại`)
    :stats?.performance?.finishedRuns?lfT('暂无成功或失败的运行', 'No succeeded or failed runs', 'Chưa có lượt chạy thành công hoặc thất bại'):lfT('暂无已结束运行', 'No finished runs', 'Chưa có lượt chạy nào kết thúc');
  const humanSub=stats?.sopRuns?lfT(`${stats.humanRuns||0} / ${stats.sopRuns} 次运行`,`${stats.humanRuns||0} / ${stats.sopRuns} runs`,`${stats.humanRuns||0} / ${stats.sopRuns} lượt chạy`):'';
  const metrics=obsSummaryValues([
    ['delivered',lfT('已交付需求','Delivered issues','Yêu cầu đã bàn giao'),stats?String(stats.delivered):'—','',{icon:'flag',tone:'accent',sub:deliveredSub}],
    ['sop-success',lfT('LOOP 成功率','LOOP success rate', "Tỷ lệ LOOP thành công"),attempts?Math.round(Number(stats.succeededRuns||0)*100/attempts)+'%':'—','',{icon:'check',tone:'success',sub:successSub}],
    ['human-rate',lfT('LOOP 人工介入率','LOOP intervention rate', "Tỷ lệ LOOP cần can thiệp"),stats?.sopRuns?Math.round(Number(stats.humanRuns||0)*100/stats.sopRuns)+'%':'—','',{icon:'user',tone:'warn',sub:humanSub}],
  ],'is-hero');
  const spec=obsDashboardSpec('delivery',points);
  spec.empty=!points.some(p=>p.sopDelivered||p.vibeDelivered);spec.emptyText=lfT('暂无交付', 'No deliveries', 'Chưa có bàn giao');
  const deliveryBlock=`<div class="obs-delivery-section"><div class="obs-delivery-head"><span class="obs-delivery-title">${lfT('交付趋势', 'Delivery trend', 'Xu hướng bàn giao')}</span>${obsSummaryLegend('delivery')}</div>${obsChartSlot('dashboard-delivery',spec,210)}</div>`;
  const trace=`<button type="button" class="obs-btn" data-obs-jump="traces" aria-expanded="${!!state.obsDetailsOpen}">${lfT('关联与追溯','Run tracing','Liên kết và truy vết')}</button>`;
  const waiting=Number(stats?.awaitingApprovalRuns)||0;
  const approvals=stats?`<button type="button" class="obs-btn" data-obs-jump="waiting"${waiting?'':' disabled'}>${lfT(`待确认 ${waiting}`,`${waiting} awaiting approval`,`${waiting} chờ phê duyệt`)}</button>`:'';
  return obsCard('summary',lfT('总览','Overview','Tổng quan'),escapeHTML(obsRangeCaption()),approvals+trace,`<div class="obs-summary-overview">${metrics}${deliveryBlock}</div>`);
}
function obsVibeCard(){
  const spec=obsVibeSpec(),tabs=obsSeg('data-obs-vibe-view',[['activity',lfT('会话','Conversations','Cuộc trò chuyện')],['outcomes',lfT('产出','Outcomes','Kết quả')]],obsVibeView(),true);
  return obsCard('vibe','Vibe Coding',escapeHTML(obsRangeCaption()),tabs,`<div class="obs-vibe-values">${obsVibeValues()}</div>${obsChartSlot('dashboard-vibe',spec,210)}<div class="obs-vibe-legend"${obsVibeView()==='outcomes'?' hidden':''}>${obsSummaryLegend('vibe')}</div>`);
}
function obsVibeView(){return state.obsVibeView==='outcomes'?'outcomes':'activity'}
function obsCodingStats(){
  const stats=obsSummaryStats();
  if(stats?.coding)return stats.coding;
  if(obsTrendGrain()!=='all')return {issues:obsScopedView().conversationIssues,withMr:null,delivered:null};
  const summary=state.analytics?.summary||{};
  return {issues:summary.conversationIssues||0,withMr:summary.conversationIssuesWithMr,delivered:summary.conversationIssuesDelivered};
}
function obsVibeValues(){
  if(obsVibeView()==='outcomes'){
    const coding=obsCodingStats(),n=key=>coding[key]==null?'—':String(coding[key]);
    return obsSummaryValues([
      ['coding-issues',lfT('编码需求','Coding issues', "Yêu cầu lập trình"),n('issues')],
      ['coding-pr',lfT('已提 PR 需求','Issues with PRs', "Yêu cầu có PR"),n('withMr')],
      ['coding-delivered',lfT('已交付需求','Delivered issues','Yêu cầu đã bàn giao'),n('delivered')],
    ]);
  }
  const activity=obsActivityView(),view=obsScopedView();
  const n=key=>activity?String(activity[key]||0):'—';
  return obsSummaryValues([
    ['sessions',lfT('会话数','Sessions','Số phiên'),n('sessions')],
    ['collaborative',lfT('协作会话','Collaborative sessions', "Phiên cộng tác"),n('collaborativeSessions')],
    ['session-tokens',lfT('会话 Token','Conversation tokens','Token hội thoại'),obsActivityUsageCard(activity,false).value],
    ['workspaces',lfT('编码工作区','Coding workspaces', "Không gian lập trình"),String(view.conversationWorkspaces||0)],
  ],'is-vibe');
}
function obsCodingRows(){const coding=obsCodingStats();return [
  {name:lfT('编码需求','Coding issues', "Yêu cầu lập trình"),value:coding.issues||0},
  {name:lfT('已提 PR','With PRs', "Có PR"),value:coding.withMr||0},
  {name:lfT('已交付','Delivered','Đã bàn giao'),value:coding.delivered||0},
]}
function obsCodingOption(rows,opts){
  const o=obsChartOpts(opts),t=o.theme;
  return obsChartBase(o,{
    grid:{left:6,right:48,top:10,bottom:10,containLabel:true},xAxis:obsValueAxis(t,String,{min:0,show:false}),
    yAxis:{type:'category',inverse:true,data:rows.map(r=>r.name),axisLine:{show:false},axisTick:{show:false},axisLabel:{color:t.muted,fontSize:12}},
    tooltip:{...obsTooltipBase(t),trigger:'item',formatter:p=>obsTooltipRows(rows[p.dataIndex]?.name||'',[[lfT('需求数','Issues', "Yêu cầu"),String(rows[p.dataIndex]?.value||0)],[lfT('占编码需求','Share of coding issues', "Tỷ trọng yêu cầu lập trình"),(rows[0]?.value?(rows[p.dataIndex]?.value||0)*100/rows[0].value:0).toFixed(1)+'%']])},
    series:[{type:'bar',barMaxWidth:20,showBackground:true,backgroundStyle:{color:t.panel2,borderRadius:4},data:rows.map((r,i)=>({value:r.value,itemStyle:{color:i===2?t.c1:t.c2,borderRadius:[0,4,4,0]}})),label:{show:true,position:'right',color:t.text,fontSize:12.5,fontWeight:600},animationDurationUpdate:o.reduced?0:350}],
  });
}
function obsVibeSpec(){
  if(obsVibeView()==='outcomes'){
    const rows=obsCodingRows(),coding=obsCodingStats(),available=coding.withMr!=null&&coding.delivered!=null;
    return {empty:!rows[0].value||!available,emptyText:lfT('暂无编码产出统计','No coding outcomes', "Chưa có thống kê kết quả lập trình"),option:(theme,reduced)=>obsCodingOption(rows,{theme:obsDashboardPalette(theme),reduced}),fallback:()=>`<div class="obs-token-table"><table class="obs-table"><thead><tr><th>${lfT('阶段','Stage','Giai đoạn')}</th><th>${lfT('需求数','Issues', "Yêu cầu")}</th></tr></thead><tbody>${rows.map(r=>`<tr><td>${escapeHTML(r.name)}</td><td>${r.value}</td></tr>`).join('')}</tbody></table></div>`};
  }
  const points=obsTrendWindow(state.analytics?.activityTrend||[]),spec=obsDashboardSpec('vibe',points);
  spec.empty=!points.some(p=>p.sessions||p.collaborativeSessions);spec.emptyText=lfT('暂无会话','No sessions','Chưa có phiên nào');
  return spec;
}
// 部分执行无法计价时仍显示已识别金额并标注，一分钱都无法识别时才显示「未识别」。
// 金额直接复用 costLabel 的格式（不足 ¥0.01 保留三位有效数字），与 KPI 和导出报告逐字一致。
function obsDashboardCostText(view){
  if(typeof obsNoCostSamples==='function'&&obsNoCostSamples(view))return '—';
  const known=!!view?.costKnown,text=obsPlain(costLabel(view?.cost,known));
  if(known)return text;
  if(Number(view?.cost||0)<=0)return lfT('未识别','Unknown','Chưa xác định');
  return lfT(text,text.replace('（部分未识别）',' (partially unrecognized)'), text.replace('（部分未识别）',' (chưa xác định một phần)'));
}
function obsSummaryCostCard(){
  const view=obsScopedView(),projectScope=obsScope()==='project',membersView=obsTokenView()==='members',showMembersPanel=membersView&&projectScope;
  const costNote=obsNoCostSamples(view)?lfT('当前范围内暂无费用样本', 'No cost samples in this scope', 'Chưa có dữ liệu chi phí trong phạm vi này')
    :!view.costKnown?lfT('部分或全部用量缺少费用归集', 'Cost is missing for some or all usage', 'Một phần hoặc toàn bộ mức dùng thiếu dữ liệu chi phí'):'';
  const values=obsSummaryValues([
    ['tokens',lfT('Token 用量','Tokens','Mức dùng Token'),formatTokens(view.tokens)],
    ['cost',lfT('费用（人民币）', 'Cost (CNY)', 'Chi phí (CNY)'),obsDashboardCostText(view),'',{sub:costNote}],
  ],'obs-cost-head-kpis');
  const tabs=obsSeg('data-obs-token-view',[
    ['members',projectScope?lfT('按成员', 'By member', 'Theo thành viên'):lfT('按日','Daily','Theo ngày')],['models',lfT('各模型', 'By model', 'Theo mô hình')],
  ],obsTokenView(),true);
  const memberRows=obsTokenRows('members');
  const summaries=obsTokenMemberSummaries(memberRows);
  if(!projectScope|| (state.obsTokenSelectedUser&&!summaries.some(m=>m.userId===state.obsTokenSelectedUser)))state.obsTokenSelectedUser='';
  const body=`<div class="obs-token-split${showMembersPanel?'':' is-models'}"><div class="obs-token-main"><div class="obs-token-caption"${membersView?'':' hidden'}>${obsTokenCaptionHTML(summaries)}</div>${obsChartSlot('dashboard-tokens',obsTokenSpec(),236)}</div><aside class="obs-member-panel"${showMembersPanel?'':' hidden'}>${showMembersPanel?obsTokenMemberPanelHTML(summaries):''}</aside></div>`;
  return obsCard('cost',lfT('用量与费用', 'Usage & cost', 'Mức dùng & Chi phí'),escapeHTML(obsRangeCaption()),tabs,body,{klass:'obs-summary-cost',expand:true,headExtra:values});
}
function obsDashboardSeries(kind,points,metric){
  const defs=kind==='delivery'?[[lfT('LOOP 交付','LOOP deliveries', "Bàn giao LOOP"),'sopDelivered'],[lfT('Vibe Coding 交付','Vibe Coding deliveries', "Bàn giao Vibe Coding"),'vibeDelivered']]:kind==='vibe'?[[lfT('会话','Sessions','Phiên'),'sessions'],[lfT('协作会话','Collaborative sessions', "Phiên cộng tác"),'collaborativeSessions']]:[[lfT('审批 / 放行','Approved / passed', "Phê duyệt / cho qua"),'approvals'],[lfT('驳回','Rejected','Từ chối'),'rejections'],[lfT('重试 / 拒绝续跑','Retry / declined', "Thử lại / từ chối tiếp tục"),'retries']];
  return defs.map(([name,key])=>({name,key,values:points.map(p=>{
    const value=Number(p[key]||0);
    if(kind==='human'&&metric!=='count')return p.sopRuns?Math.round(value*1000/p.sopRuns)/10:0;
    return value;
  })}));
}
function obsDashboardPalette(theme){
  const css=typeof getComputedStyle==='function'?getComputedStyle(document.documentElement):null;
  const read=(name,fallback)=>css?.getPropertyValue(name).trim()||fallback;
  return {...theme,c1:read('--hui-accent',theme.c1),c2:read('--hui-info',theme.c2),amber:read('--hui-warn',theme.amber),green:read('--hui-success',theme.green),text:read('--hui-text',theme.text),muted:read('--hui-muted',theme.muted),muted2:read('--hui-tertiary',theme.muted2),line:read('--hui-border',theme.line),panel:read('--hui-surface',theme.panel),panel2:read('--hui-soft',theme.panel2),panel3:read('--hui-surface',theme.panel3)};
}
function obsDashboardOption(kind,points,opts={}){
  const o=obsChartOpts(opts),t=o.theme,metric=opts.metric||'normalized',series=obsDashboardSeries(kind,points,metric),line=kind==='vibe';
  const colors=[t.c1,t.c2,t.amber];
  const unit=kind==='delivery'?lfT('个','issues', "yêu cầu"):kind==='vibe'?lfT('个','sessions', "phiên"):metric!=='count'?lfT('次 / 百次运行','per 100 runs', "trên 100 lượt chạy"):lfT('次','events','lần');
  return obsChartBase(o,{
    animationDuration:o.reduced?0:500,animationDurationUpdate:o.reduced?0:350,
    grid:{left:8,right:12,top:24,bottom:8,containLabel:true},
    xAxis:obsCategoryAxis(t,points.map(obsTrendLabel),{boundaryGap:!line,axisLabel:{color:t.muted,fontSize:11,hideOverlap:true}}),
    yAxis:obsValueAxis(t,v=>String(Math.round(v)),{min:0,minInterval:1,name:kind==='human'?'':unit,nameTextStyle:{color:t.muted,fontSize:11},splitLine:{lineStyle:{color:t.line,type:[3,4]}}}),
    tooltip:{...obsTooltipBase(t),trigger:'axis',axisPointer:{type:line?'line':'shadow'},formatter:params=>{
      const p=points[params?.[0]?.dataIndex];if(!p)return '';
      const i=params[0].dataIndex;
      return obsTooltipRows(p.date,series.map(s=>[s.name,(kind==='human'&&metric!=='count'?s.values[i].toFixed(1):s.values[i])+' '+unit]));
    }},
    series:series.map((s,i)=>({id:'dashboard-'+kind+'-'+s.key,name:s.name,type:line?'line':'bar',stack:line?undefined:'total',data:s.values,
      barMaxWidth:28,smooth:line?0.25:false,symbol:'circle',symbolSize:4.5,showSymbol:points.length<35,
      lineStyle:{color:colors[i],width:i?1.8:2.2,type:i?'dashed':'solid'},
      itemStyle:{color:colors[i],borderRadius:line?0:(i===series.length-1?[4,4,0,0]:[0,0,0,0])},
      areaStyle:line&&!i?{color:t.c1,opacity:0.1}:undefined,
      emphasis:{focus:'series'},animationDelay:o.reduced?0:idx=>Math.min(idx*18,200)})),
  });
}
function obsDashboardFallback(kind,points){
  const slot=document.querySelector('[data-obs-chart="dashboard-'+kind+'"]'),w=slot?.clientWidth||480,h=220,l=34,r=12,t=20,b=28,pw=w-l-r,ph=h-t-b;
  const series=obsDashboardSeries(kind,points,state.obsDashboardMetric),line=kind==='vibe',colors=['var(--hui-accent)','var(--hui-info)','var(--hui-warn)'];
  const peak=Math.max(1,...points.map((_,i)=>line?Math.max(...series.map(s=>s.values[i])):series.reduce((n,s)=>n+s.values[i],0))),max=Math.ceil(peak/4)*4,x=i=>l+(i+.5)*pw/Math.max(1,points.length),y=v=>t+ph*(1-v/max);
  let html=`<svg width="${w}" height="${h}" role="img" aria-label="${obsEsc(kind==='delivery'?lfT('交付趋势','Delivery trend', "Xu hướng bàn giao"):kind==='vibe'?'Vibe Coding':lfT('LOOP 人工介入趋势','LOOP intervention trend', "Xu hướng can thiệp LOOP"))}">`;
  for(let i=0;i<=4;i++){const value=max*i/4;html+=`<line x1="${l}" y1="${y(value)}" x2="${w-r}" y2="${y(value)}" stroke="var(--hui-border)"/><text x="${l-7}" y="${y(value)+4}" text-anchor="end">${value}</text>`}
  points.forEach((p,i)=>{if(i===0||i===points.length-1||i===Math.floor(points.length/2))html+=`<text x="${x(i)}" y="${h-5}" text-anchor="middle">${obsEsc(obsTrendLabel(p))}</text>`});
  if(line)series.forEach((s,g)=>{html+=`<polyline points="${s.values.map((v,i)=>x(i)+','+y(v)).join(' ')}" fill="none" stroke="${colors[g]}" stroke-width="2" ${g?'stroke-dasharray="5 3"':''}/>`});
  else points.forEach((_,i)=>{let base=0;series.forEach((s,g)=>{const v=s.values[i],bw=Math.min(28,pw/points.length*.65);html+=`<rect x="${x(i)-bw/2}" y="${y(base+v)}" width="${bw}" height="${Math.max(0,y(base)-y(base+v))}" rx="2" fill="${colors[g]}"/>`;base+=v})});
  return html+'</svg>';
}
function obsDashboardSpec(kind,points){return {option:(theme,reduced)=>obsDashboardOption(kind,points,{theme:obsDashboardPalette(theme),reduced,metric:state.obsDashboardMetric}),fallback:()=>obsDashboardFallback(kind,points),...(kind!=='human'?{on:{click:p=>{if(points[p.dataIndex])obsSelectTrendPeriod(points[p.dataIndex].date)}}}:{})}}

function obsHumanPoints(){
  const snapshot=state.analytics||{},d=snapshot.dashboard;
  if(!d)return [];
  const base=new Map((d.trend||[]).map(p=>[p.date,p]));
  for(const p of snapshot.trend||[])if(!base.has(p.date))base.set(p.date,{date:p.date,sopRuns:0});
  const counts=new Map();
  for(const p of d.humanTrend||[]){
    if(state.obsDashboardNode&&p.node!==state.obsDashboardNode)continue;
    const row=counts.get(p.date)||{approvals:0,rejections:0,retries:0};
    for(const key of ['approvals','rejections','retries'])row[key]+=Number(p[key]||0);
    counts.set(p.date,row);
  }
  return obsTrendWindow([...base.values()].sort((a,b)=>a.date.localeCompare(b.date))).map(p=>({...p,...counts.get(p.date)}));
}
function obsHumanTrendCard(){
  const d=state.analytics?.dashboard;
  const nodes=d?.humanNodes||[];
  if(!nodes.some(n=>n.key===state.obsDashboardNode))state.obsDashboardNode='';
  const node=`<select id="obsHumanNode" data-obs-select aria-label="${lfT('人工介入节点','Intervention node', "Bước cần can thiệp")}"><option value="">${lfT('全部节点','All nodes', "Tất cả các bước")}</option>${nodes.map(n=>`<option data-i18n-skip value="${escapeHTML(n.key)}"${n.key===state.obsDashboardNode?' selected':''}>${escapeHTML(n.name)}</option>`).join('')}</select>`;
  const metric=obsSeg('data-obs-human-metric',[
    ['normalized',lfT('每百次运行','Per 100 runs', "Trên 100 lượt chạy")],['count',lfT('介入次数','Decisions', "Lượt can thiệp")],
  ],state.obsDashboardMetric||'normalized',true);
  const performance=obsSOPView()==='performance',tabs=obsSeg('data-obs-sop-view',[['human',lfT('人工介入','Interventions','Can thiệp thủ công')],['performance',lfT('执行效率', 'Performance', 'Hiệu năng thực thi')]],obsSOPView(),true);
  return obsCard('human',performance?lfT('LOOP 执行效率', 'LOOP performance', 'Hiệu năng LOOP'):lfT('LOOP 人工介入点趋势', 'LOOP intervention trend', 'Xu hướng điểm can thiệp thủ công LOOP'),performance?escapeHTML(obsRangeCaption()):'',tabs,`<div class="obs-human-controls"${performance?' hidden':''}>${node}${metric}</div><div class="obs-sop-values"${performance?'':' hidden'}>${performance?obsSOPValues():''}</div>${obsChartSlot('dashboard-human',obsSOPSpec(),210)}<div class="obs-sop-legend">${obsSOPLegend()}</div>`,{expand:true});
}
function obsSOPView(){return state.obsSOPView==='performance'?'performance':'human'}
function obsMissingRunTimings(points){
  return points.some(p=>Number(p.performance?.finishedRuns??(Number(p.succeededRuns||0)+Number(p.failedRuns||0)))>0)
    ?lfT('已结束的运行未采集执行耗时', 'No timings were recorded for finished runs', 'Các lượt chạy đã kết thúc chưa ghi nhận thời lượng thực thi')
    :lfT('暂无已结束的运行', 'No finished runs', 'Chưa có lượt chạy nào kết thúc');
}
function obsSOPValues(){
  const stats=obsSummaryStats(),p=stats?.performance||{},ok=Number(p.toolCallsSucceeded||0),bad=Number(p.toolCallsFailed||0);
  return obsSummaryValues([
    ['sop-runs',lfT('LOOP 运行', 'LOOP runs', 'Lượt chạy LOOP'),stats?String(stats.sopRuns||0):'—',stats?lfT(`成功 ${stats.succeededRuns||0} / 失败 ${stats.failedRuns||0}`,`${stats.succeededRuns||0} succeeded / ${stats.failedRuns||0} failed`,`${stats.succeededRuns||0} thành công / ${stats.failedRuns||0} thất bại`):''],
    ['sop-duration',lfT('平均执行耗时','Mean execution time','Thời gian thực thi trung bình'),p.measuredRuns?duration(p.averageExecutionDurationMs):'—','',{sub:p.measuredRuns?`P95 ${duration(p.p95ExecutionDurationMs)}`:obsMissingRunTimings(stats?[stats]:[])}],
    ['tool-success',lfT('工具成功率', 'Tool success rate', 'Tỷ lệ thành công của công cụ'),ok+bad?Math.round(ok*100/(ok+bad))+'%':'—',ok+bad?lfT(`成功 ${ok} / 失败 ${bad}`,`${ok} succeeded / ${bad} failed`,`${ok} thành công / ${bad} thất bại`):''],
  ]);
}
function obsSOPLegend(){
  return obsSOPView()==='human'?obsSummaryLegend('human'):`<div class="obs-human-legend"><span><i></i>${lfT('平均执行耗时','Mean execution time','Thời gian thực thi trung bình')}</span><span><i class="blue"></i>${lfT('P95 执行耗时','P95 execution time', "Thời gian thực thi P95")}</span></div>`;
}
function obsPerformanceOption(points,opts){
  const o=obsChartOpts(opts),t=o.theme;
  return obsChartBase(o,{
    grid:{left:6,right:12,top:18,bottom:6,containLabel:true},xAxis:obsCategoryAxis(t,points.map(obsTrendLabel),{boundaryGap:false}),
    yAxis:obsValueAxis(t,v=>v?duration(v):'0',{min:0,splitLine:{lineStyle:{color:t.line,type:[3,4]}}}),
    tooltip:{...obsTooltipBase(t),trigger:'axis',formatter:params=>{
      const point=points[params?.[0]?.dataIndex];if(!point)return '';
      const p=point.performance||{},ok=Number(p.toolCallsSucceeded||0),bad=Number(p.toolCallsFailed||0);
      return obsTooltipRows(point.date,[[lfT('平均执行耗时','Mean execution time','Thời gian thực thi trung bình'),p.measuredRuns?duration(p.averageExecutionDurationMs):'—'],['P95',p.measuredRuns?duration(p.p95ExecutionDurationMs):'—'],[lfT('有耗时记录的运行','Measured runs', "Lượt chạy có số liệu thời gian"),String(p.measuredRuns||0)],[lfT('工具成功率','Tool success rate', "Tỷ lệ công cụ thành công"),ok+bad?(ok*100/(ok+bad)).toFixed(1)+'%':'—']]);
    }},
    series:[['averageExecutionDurationMs',lfT('平均执行耗时','Mean execution time','Thời gian thực thi trung bình'),t.c1],['p95ExecutionDurationMs','P95',t.c2]].map(([metric,name,color],idx)=>({id:metric,name,type:'line',smooth:0.25,data:points.map(p=>p.performance?.measuredRuns?Number(p.performance[metric]||0):null),connectNulls:false,itemStyle:{color},lineStyle:{color,width:idx?1.8:2.2,type:idx?'dashed':'solid'},areaStyle:!idx?{color,opacity:0.09}:undefined,symbol:'circle',symbolSize:4,animationDurationUpdate:o.reduced?0:350})),
  });
}
function obsSOPSpec(){
  if(obsSOPView()==='performance'){
    const points=obsTrendWindow(state.analytics?.dashboard?.trend||[]);
    return {empty:!points.some(p=>p.performance?.measuredRuns),emptyText:obsMissingRunTimings(points),option:(theme,reduced)=>obsPerformanceOption(points,{theme:obsDashboardPalette(theme),reduced}),fallback:()=>obsPerformanceFallback(points)};
  }
  const points=obsHumanPoints(),spec=obsDashboardSpec('human',points);spec.empty=!points.some(p=>p.sopRuns);spec.emptyText=lfT('暂无 LOOP 运行','No LOOP runs', "Chưa có lượt chạy LOOP");return spec;
}
function obsPerformanceFallback(points){
  return `<div class="obs-token-table"><table class="obs-table"><thead><tr><th>${lfT('日期','Date','Ngày')}</th><th>${lfT('平均执行','Mean','Trung bình')}</th><th>P95</th></tr></thead><tbody>${points.map(p=>`<tr><td>${escapeHTML(p.date)}</td><td>${p.performance?.measuredRuns?duration(p.performance.averageExecutionDurationMs):'—'}</td><td>${p.performance?.measuredRuns?duration(p.performance.p95ExecutionDurationMs):'—'}</td></tr>`).join('')}</tbody></table></div>`;
}
function obsUpdatePanelChart(card,key,spec,height){
  obsChartSpecs[key]=spec;
  const entry=obsChartEntry(key),el=card.querySelector(`[data-obs-chart="${key}"]`);
  if(entry&&entry.el===el&&!spec.empty){
    for(const name of Object.keys(entry.spec.on||{}))entry.chart.off(name);
    entry.spec=spec;entry.chart.setOption(spec.option(obsEChartsTheme(),obsReducedMotion()),{notMerge:true});obsBindChartEvents(entry);
    entry.chart.resize?.();
  }
  else {
    obsDisposeCharts(el);const template=document.createElement('template');template.innerHTML=obsChartSlot(key,spec,height);el.replaceWith(template.content.firstElementChild);
  }
  obsMountCharts(card);
}
function obsUpdateHumanTrend(card){
  card.querySelectorAll('[data-obs-human-metric]').forEach(b=>{
    const active=b.dataset.obsHumanMetric===(state.obsDashboardMetric||'normalized');
    b.classList.toggle('active',active);b.setAttribute('aria-pressed',String(active));
  });
  obsUpdatePanelChart(card,'dashboard-human',obsSOPSpec(),210);
}
function obsBindHumanTrendActions(root){
  const cards=[...root.querySelectorAll('[data-obs-card="human"]')];
  if(root.matches?.('[data-obs-card="human"]'))cards.push(root);
  cards.forEach(card=>{
    card.querySelectorAll('[data-obs-sop-view]').forEach(button=>{button.setAttribute('aria-pressed',String(button.dataset.obsSopView===obsSOPView()));button.onclick=()=>{
      state.obsSOPView=button.dataset.obsSopView;const performance=obsSOPView()==='performance';
      card.querySelectorAll('[data-obs-sop-view]').forEach(b=>{const active=b.dataset.obsSopView===obsSOPView();b.classList.toggle('active',active);b.setAttribute('aria-pressed',String(active))});
      card.querySelector('h3').textContent=performance?lfT('LOOP 执行效率','LOOP performance', "Hiệu suất LOOP"):lfT('LOOP 人工介入点趋势','LOOP intervention trend', "Xu hướng can thiệp LOOP");
      card.querySelector('.obs-human-controls').hidden=performance;
      const values=card.querySelector('.obs-sop-values');values.hidden=!performance;values.innerHTML=performance?obsSOPValues():'';
      card.querySelector('.obs-sop-legend').innerHTML=obsSOPLegend();obsUpdateHumanTrend(card);
    }});
    const select=card.querySelector('#obsHumanNode');
    if(select)select.onchange=()=>{state.obsDashboardNode=select.value;obsUpdateHumanTrend(card)};
    card.querySelectorAll('[data-obs-human-metric]').forEach(b=>{
      b.setAttribute('aria-pressed',String(b.dataset.obsHumanMetric===(state.obsDashboardMetric||'normalized')));
      b.onclick=()=>{state.obsDashboardMetric=b.dataset.obsHumanMetric;obsUpdateHumanTrend(card)};
    });
  });
}

function obsBindVibeActions(root){
  root.querySelectorAll('[data-obs-vibe-view]').forEach(button=>{
    button.setAttribute('aria-pressed',String(button.dataset.obsVibeView===obsVibeView()));
    button.onclick=()=>{
      state.obsVibeView=button.dataset.obsVibeView;const card=button.closest('[data-obs-card="vibe"]');
      card.querySelectorAll('[data-obs-vibe-view]').forEach(b=>{const active=b.dataset.obsVibeView===obsVibeView();b.classList.toggle('active',active);b.setAttribute('aria-pressed',String(active))});
      card.querySelector('.obs-vibe-values').innerHTML=obsVibeValues();card.querySelector('.obs-vibe-legend').hidden=obsVibeView()==='outcomes';
      obsUpdatePanelChart(card,'dashboard-vibe',obsVibeSpec(),210);
    };
  });
}

function obsTokenView(){return state.obsTokenView==='models'?'models':'members'}
function obsTokenInPeriod(date){
  if(obsTrendGrain()==='all')return true;
  const range=obsPeriodRange(obsPeriodKey(),obsTrendGrain()),at=new Date(date+'T00:00:00Z');
  return !!range&&at>=range.from&&at<range.to;
}
function obsTokenRows(view=obsTokenView()){
  const snapshot=state.analytics||{},facts=snapshot.tokenUsage;
  const source=Array.isArray(facts)?facts.filter(r=>obsTokenInPeriod(r.date)):view==='members'
    ?(snapshot.userUsage||[]).filter(r=>obsTokenInPeriod(r.date))
    :obsTrendGrain()==='all'?(snapshot.models||[]).map(r=>({model:r.key||r.name||'',tokens:r.tokens})):[];
  if(!Array.isArray(facts)&&view==='models'&&obsTrendGrain()==='all'){
    const total=Number(snapshot.summary?.totalTokens||0),known=source.reduce((sum,r)=>sum+Number(r.tokens||0),0);
    if(known>total){source.splice(0,source.length,{model:'',tokens:total})}
    else if(total>known)source.push({model:'',tokens:total-known});
  }
  const rows=new Map();
  for(const r of source){
    const tokens=Number(r.tokens||0);if(tokens<=0)continue;
    const userId=String(r.userId||'unassigned'),model=String(r.model||'');
    const key=view==='members'?JSON.stringify([r.date,userId]):model;
    if(!rows.has(key))rows.set(key,view==='members'?{date:r.date,userId,tokens:0}:{model,name:model||lfT('未识别模型','Unattributed model', "Mô hình chưa xác định"),tokens:0});
    rows.get(key).tokens+=tokens;
  }
  return [...rows.values()].sort((a,b)=>view==='members'?a.date.localeCompare(b.date)||a.userId.localeCompare(b.userId):b.tokens-a.tokens||a.name.localeCompare(b.name));
}
function obsTokenMemberSummaries(rows){
  const totals=new Map();
  for(const r of rows||[]){
    const id=String(r.userId||'unassigned');
    totals.set(id,(totals.get(id)||0)+Number(r.tokens||0));
  }
  const ids=[...totals.keys()].sort((a,b)=>totals.get(b)-totals.get(a)||a.localeCompare(b));
  const rawNames=ids.map(id=>obsUserName(id));
  const grandTotal=ids.reduce((s,id)=>s+totals.get(id),0)||1;
  return ids.map((userId,i)=>{
    const base=rawNames[i],dup=rawNames.indexOf(base)!==i||rawNames.lastIndexOf(base)!==i;
    const tokens=totals.get(userId);
    return {userId,name:dup?`${base} (${userId})`:base,tokens,share:tokens*100/grandTotal};
  });
}
function obsTokenCaptionHTML(summaries){
  if(obsScope()!=='project'){
    return `<span class="obs-token-caption-text"><i class="obs-token-swatch"></i>${lfT('每日 Token 用量', 'Daily tokens', 'Token sử dụng hằng ngày')}</span>`;
  }
  const selId=state.obsTokenSelectedUser||'';
  const sel=selId?(summaries||[]).find(m=>m.userId===selId):null;
  if(sel){
    return `<span class="obs-token-caption-text"><i class="obs-token-swatch"></i><b>${escapeHTML(sel.name)}</b> ${lfT('每日用量','daily tokens', "token mỗi ngày")}<i class="obs-token-swatch is-backdrop"></i>${lfT('团队总量参考','Team total', "Tổng của nhóm")}</span><button type="button" class="obs-token-reset" data-obs-token-clear>${lfT('查看全员','All members', "Tất cả thành viên")}</button>`;
  }
  return `<span class="obs-token-caption-text"><i class="obs-token-swatch"></i>${lfT('每日合计 Token','Daily total tokens', "Tổng token mỗi ngày")}${summaries&&summaries.length>1?` · ${lfT('点击右侧成员查看个人趋势','Select a member to compare', "Chọn thành viên để so sánh")}`:''}</span>`;
}
function obsTokenMemberListHTML(summaries){
  const q=String(state.obsTokenMemberQuery||'').trim().toLowerCase();
  const visible=q?summaries.filter(m=>m.name.toLowerCase().includes(q)||m.userId.toLowerCase().includes(q)):summaries;
  if(!visible.length)return `<div class="obs-member-empty">${escapeHTML(q?lfT('没有匹配的成员','No matching members', "Không tìm thấy thành viên phù hợp"):lfT('暂无成员用量','No member usage', "Chưa có số liệu sử dụng của thành viên"))}</div>`;
  const peak=summaries[0]?.tokens||1,sel=state.obsTokenSelectedUser||'';
  return visible.map(m=>{
    const active=m.userId===sel,pct=Math.max(4,Math.round(m.tokens*100/peak));
    const initial=(m.name||'?').slice(0,1).toUpperCase();
    return `<button type="button" class="obs-member-row${active?' is-selected':''}" data-obs-token-member="${escapeHTML(m.userId)}" aria-pressed="${active}"><span class="obs-member-avatar" aria-hidden="true">${escapeHTML(initial)}</span><span class="obs-member-info"><span class="obs-member-line"><span class="obs-member-name" title="${escapeHTML(m.name)}">${escapeHTML(m.name)}</span><span class="obs-member-val">${escapeHTML(formatTokens(m.tokens))}<em>${m.share.toFixed(1)}%</em></span></span><span class="obs-member-bar" aria-hidden="true"><i style="width:${pct}%"></i></span></span></button>`;
  }).join('');
}
function obsTokenMemberPanelHTML(summaries){
  const count=summaries.length;
  const search=count>5?`<label class="obs-member-search-wrap">${obsIcon('search',12)}<input type="search" class="obs-member-search" data-obs-token-search value="${escapeHTML(state.obsTokenMemberQuery||'')}" placeholder="${lfT('搜索成员','Filter members', "Tìm thành viên")}" aria-label="${lfT('搜索成员','Filter members', "Tìm thành viên")}"></label>`:'';
  return `<div class="obs-member-head"><span class="obs-member-title">${lfT('成员排行','Members', "Xếp hạng thành viên")}<span>(${count})</span></span>${search}</div><div class="obs-member-list">${obsTokenMemberListHTML(summaries)}</div>`;
}
function obsTokenOption(view,rows,opts={}){
  const o=obsChartOpts(opts),t=o.theme,members=view==='members';
  if(!members){
    const total=rows.reduce((sum,r)=>sum+r.tokens,0),zoom=rows.length>6;
    return obsChartBase(o,{
      grid:{left:8,right:zoom?70:50,top:20,bottom:8,containLabel:true},
      xAxis:obsValueAxis(t,formatTokens,{min:0,name:'Token',nameTextStyle:{color:t.muted},splitLine:{lineStyle:{color:t.line,type:[3,4]}}}),
      yAxis:{type:'category',inverse:true,data:rows.map(r=>r.name),axisTick:{show:false},axisLine:{show:false},axisLabel:{color:t.muted,fontSize:11.5,width:150,overflow:'truncate'}},
      media:[{query:{maxWidth:480},option:{grid:{right:zoom?58:40},yAxis:{axisLabel:{width:80}}}},{query:{maxWidth:280},option:{yAxis:{axisLabel:{width:48}}}}],
      dataZoom:zoom?[{type:'slider',yAxisIndex:0,right:0,width:12,startValue:0,endValue:5,showDetail:false,brushSelect:false}]:[],
      tooltip:{...obsTooltipBase(t),trigger:'item',formatter:p=>obsTooltipRows(rows[p.dataIndex]?.name||'',[[lfT('Token 用量','Tokens','Mức dùng Token'),formatTokens(rows[p.dataIndex]?.tokens||0)],[lfT('占比','Share','Tỷ lệ'),(total?(rows[p.dataIndex]?.tokens||0)*100/total:0).toFixed(1)+'%']])},
      series:[{id:'token-models',name:'Token',type:'bar',barMaxWidth:18,showBackground:true,backgroundStyle:{color:t.panel2,borderRadius:4},data:rows.map(r=>({value:r.tokens,itemStyle:{color:r.model?t.c1:t.muted2,borderRadius:[0,4,4,0]}})),label:{show:true,position:'right',color:t.text,fontSize:11.5,formatter:p=>formatTokens(p.value)},animationDurationUpdate:o.reduced?0:350}],
    });
  }
  const dates=[...new Set(rows.map(r=>r.date))].sort();
  const byDate=new Map(dates.map(d=>[d,[]]));
  const summaries=obsTokenMemberSummaries(rows);
  const nameOf=new Map(summaries.map(m=>[m.userId,m.name]));
  for(const r of rows){
    const bucket=byDate.get(r.date);
    if(bucket)bucket.push({userId:r.userId,name:nameOf.get(r.userId)||obsUserName(r.userId),tokens:Number(r.tokens||0)});
  }
  const dailyTotals=dates.map(d=>(byDate.get(d)||[]).reduce((s,x)=>s+x.tokens,0));
  const selectedId=opts.selectedUser!==undefined?opts.selectedUser:(state.obsTokenSelectedUser||'');
  const selected=selectedId&&summaries.some(m=>m.userId===selectedId)?selectedId:'';
  const selectedName=selected?(nameOf.get(selected)||obsUserName(selected)):'';
  const selectedDaily=selected?dates.map(d=>(byDate.get(d)||[]).filter(x=>x.userId===selected).reduce((s,x)=>s+x.tokens,0)):null;
  const zoom=dates.length>14;
  const series=selected?[
    {id:'token-daily-backdrop',name:lfT('团队合计','Team total', "Tổng của nhóm"),type:'bar',barMaxWidth:28,z:1,data:dailyTotals,itemStyle:{color:t.panel2,borderRadius:[4,4,0,0]},animationDurationUpdate:o.reduced?0:350},
    {id:'token-member-'+selected,name:selectedName,type:'bar',barMaxWidth:28,barGap:'-100%',z:2,data:selectedDaily,itemStyle:{color:t.c1,borderRadius:[4,4,0,0]},animationDurationUpdate:o.reduced?0:350},
  ]:[
    {id:'token-daily-total',name:lfT('当日合计','Daily total', "Tổng trong ngày"),type:'bar',barMaxWidth:28,data:dailyTotals,itemStyle:{color:t.c1,borderRadius:[4,4,0,0]},animationDurationUpdate:o.reduced?0:350},
  ];
  return obsChartBase(o,{
    grid:{left:8,right:12,top:20,bottom:zoom?48:10,containLabel:true},
    xAxis:obsCategoryAxis(t,dates,{axisLabel:{color:t.muted,fontSize:11,hideOverlap:true,formatter:date=>date.slice(5).replace('-','/')}}),
    yAxis:obsValueAxis(t,formatTokens,{min:0,name:'Token',nameTextStyle:{color:t.muted},splitLine:{lineStyle:{color:t.line,type:[3,4]}}}),
    dataZoom:zoom?[{type:'slider',xAxisIndex:0,bottom:6,height:14,startValue:dates.length-14,endValue:dates.length-1,showDetail:false,brushSelect:false},{type:'inside',xAxisIndex:0}]:[],
    tooltip:{...obsTooltipBase(t),trigger:'axis',axisPointer:{type:'shadow'},formatter:params=>{
      const idx=params?.[0]?.dataIndex;
      const date=dates[idx];if(!date)return '';
      const total=dailyTotals[idx]||0;
      if(selected){
        const mv=selectedDaily[idx]||0;
        const share=total?(mv*100/total).toFixed(1)+'%':'0%';
        return obsTooltipRows(date,[[selectedName,formatTokens(mv)],[lfT('占当日团队','Share of day', "Tỷ trọng trong ngày"),share],[lfT('团队合计','Team total', "Tổng của nhóm"),formatTokens(total)]]);
      }
      const list=(byDate.get(date)||[]).slice().sort((a,b)=>b.tokens-a.tokens||a.name.localeCompare(b.name));
      const tipRows=[[lfT('当日合计','Daily total', "Tổng trong ngày"),formatTokens(total)],...list.slice(0,3).map(x=>[x.name,formatTokens(x.tokens)])];
      if(list.length>3){
        const rest=list.slice(3).reduce((s,x)=>s+x.tokens,0);
        tipRows.push([lfT(`其余 ${list.length-3} 人`,`Other ${list.length-3}`, `${list.length-3} thành viên khác`),formatTokens(rest)]);
      }
      return obsTooltipRows(date,tipRows);
    }},
    series,
  });
}
function obsTokenFallback(view,rows){
  const members=view==='members',headers=members?[lfT('日期','Date','Ngày'),lfT('成员','Member','Thành viên'),'Token']:[lfT('模型','Model','Mô hình'),'Token'];
  return `<div class="obs-token-table"><table class="obs-table"><thead><tr>${headers.map(h=>`<th>${escapeHTML(h)}</th>`).join('')}</tr></thead><tbody>${rows.map(r=>`<tr>${(members?[r.date,obsUserName(r.userId),formatTokens(r.tokens)]:[r.name,formatTokens(r.tokens)]).map(v=>`<td>${escapeHTML(v)}</td>`).join('')}</tr>`).join('')}</tbody></table></div>`;
}
function obsTokenSpec(){
  const view=obsTokenView(),rows=obsTokenRows(view),selectedUser=obsScope()==='project'?(state.obsTokenSelectedUser||''):'';
  return {empty:!rows.length,emptyText:lfT('暂无 Token 用量', 'No token usage', 'Chưa có dữ liệu Token'),option:(theme,reduced)=>obsTokenOption(view,rows,{theme:obsDashboardPalette(theme),reduced,selectedUser}),fallback:()=>obsTokenFallback(view,rows)};
}
function obsSyncTokenCard(card){
  const projectScope=obsScope()==='project',membersView=obsTokenView()==='members',showMembersPanel=membersView&&projectScope,spec=obsTokenSpec();
  const split=card.querySelector('.obs-token-split');
  if(split)split.classList.toggle('is-models',!showMembersPanel);
  const caption=card.querySelector('.obs-token-caption');
  const panel=card.querySelector('.obs-member-panel');
  const summaries=showMembersPanel?obsTokenMemberSummaries(obsTokenRows('members')):[];
  if(caption){caption.hidden=!membersView;if(membersView)caption.innerHTML=obsTokenCaptionHTML(summaries)}
  if(panel){
    panel.hidden=!showMembersPanel;
    const list=panel.querySelector('.obs-member-list');
    if(showMembersPanel&&list)list.innerHTML=obsTokenMemberListHTML(summaries);
  }
  obsBindTokenMemberEvents(card);
  obsUpdatePanelChart(card,'dashboard-tokens',spec,236);
}
function obsBindTokenMemberEvents(card){
  const clearBtn=card.querySelector('[data-obs-token-clear]');
  if(clearBtn)clearBtn.onclick=()=>{state.obsTokenSelectedUser='';obsSyncTokenCard(card)};
  card.querySelectorAll('[data-obs-token-member]').forEach(btn=>{
    btn.onclick=()=>{
      const id=btn.dataset.obsTokenMember;
      state.obsTokenSelectedUser=state.obsTokenSelectedUser===id?'':id;
      obsSyncTokenCard(card);
    };
  });
}
function obsBindTokenActions(root){
  const cards=[...root.querySelectorAll('[data-obs-card="cost"]')];
  if(root.matches?.('[data-obs-card="cost"]'))cards.push(root);
  cards.forEach(card=>{
    card.querySelectorAll('[data-obs-token-view]').forEach(button=>{
      button.setAttribute('aria-pressed',String(button.dataset.obsTokenView===obsTokenView()));
      button.onclick=()=>{
        state.obsTokenView=button.dataset.obsTokenView;
        card.querySelectorAll('[data-obs-token-view]').forEach(b=>{const active=b.dataset.obsTokenView===obsTokenView();b.classList.toggle('active',active);b.setAttribute('aria-pressed',String(active))});
        obsSyncTokenCard(card);
      };
    });
    const search=card.querySelector('[data-obs-token-search]');
    if(search)search.oninput=()=>{
      state.obsTokenMemberQuery=search.value;
      const list=card.querySelector('.obs-member-list');
      if(list)list.innerHTML=obsTokenMemberListHTML(obsTokenMemberSummaries(obsTokenRows('members')));
      obsBindTokenMemberEvents(card);
    };
    obsBindTokenMemberEvents(card);
  });
}
