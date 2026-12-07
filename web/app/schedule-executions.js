// AI 定时任务「执行记录」看板：最近 7 天概览、组合筛选、可展开的分页表格。
// 每次执行一条记录，失败可直接复制 Trace ID 去日志里检索。
// 筛选、计数、分页和概览都在服务端完成（/api/schedule-job-executions/dashboard），
// 这里只持有当前一页，结果不受一次能拉多少条的限制。
let scheduleExecutions=[];
let scheduleExecTotal=0;
let scheduleExecOverview=null;
let scheduleExecRecords=0;
let scheduleExecRecentFailed=0;
let scheduleExecProject=null;
let scheduleExecLoading=false;
let scheduleExecError='';
let scheduleExecRequest=0;
let scheduleExecSearchTimer=0;
let scheduleExecStatusFilter='';
let scheduleExecJobFilter='';
let scheduleExecRangeFilter='';
let scheduleExecQuery='';
let scheduleExecPage=1;
let scheduleExecPageSize=10;
const scheduleExecExpanded=new Set();
const SCHEDULE_EXEC_DAY=86400000;
const SCHEDULE_EXEC_PAGE_SIZES=[10,20,50];
const SCHEDULE_EXEC_SEARCH_DELAY=250;
// Labels are [Chinese, English] and resolved per call, like every other copy here.
const SCHEDULE_EXEC_STATUS={
  running:{label:['进行中','In progress'],tone:'info',icon:''},
  success:{label:['成功','Success'],tone:'success',icon:'check'},
  failed:{label:['失败','Failed'],tone:'error',icon:'alert'},
  waiting:{label:['待对齐基线','Waiting for baseline alignment'],tone:'warn',icon:'clock'}
};
// Overridable clock so the time-range filters are testable.
function scheduleExecNow(){return Date.now()}
function scheduleExecStatusInfo(status){
  const info=SCHEDULE_EXEC_STATUS[status];
  return info?{...info,label:lfT(...info.label)}:{label:status||lfT('未知','Unknown'),tone:'neutral',icon:'circle'};
}
function scheduleExecIcon(name,size=14){return `<svg class="agent-icon harness-icon" data-icon="${name}" width="${size}" height="${size}" aria-hidden="true" focusable="false"></svg>`}
function scheduleExecBadgeHTML(e){
  const info=scheduleExecStatusInfo(e?.status);
  const mark=info.icon?`<span class="hui-badge-glyph" aria-hidden="true">${scheduleExecIcon(info.icon,12)}</span>`:'<span class="hui-lamp" aria-hidden="true"><i></i></span>';
  return `<span class="hui-badge" data-size="sm" data-tone="${info.tone}" data-status="${escapeHTML(e?.status||'')}">${mark}<span class="hui-badge-label">${escapeHTML(info.label)}</span></span>`;
}
function scheduleExecTriggerLabel(origin){return origin==='manual_run'?lfT('手动运行','Manual run'):origin&&origin!=='timer'?origin:lfT('定时触发','Scheduled')}
function scheduleExecDurationLabel(ms){
  const n=Number(ms)||0;
  if(n<=0)return '—';
  if(n<1000)return lfT('<1 秒','<1s','Dưới 1 giây');
  const s=Math.round(n/1000);
  if(s<60)return lfT(`${s} 秒`,`${s}s`,`${s} giây`);
  const m=Math.floor(s/60),seconds=s%60;
  if(s<3600)return lfT(`${m} 分 ${seconds} 秒`,`${m}m ${seconds}s`,`${m} phút ${seconds} giây`);
  const hours=Math.floor(s/3600),minutes=Math.floor(s%3600/60);
  return lfT(`${hours} 小时 ${minutes} 分`,`${hours}h ${minutes}m`,`${hours} giờ ${minutes} phút`);
}
function scheduleExecShortTrace(trace){return String(trace||'').slice(-8)}
function scheduleExecTokenNumber(value){const n=Number(value);return Number.isFinite(n)&&n>0?Math.floor(n):0}
function scheduleExecTokenLabel(value){return scheduleExecTokenNumber(value).toLocaleString('zh-CN')}
function scheduleExecUsageTotal(e){return e?.usage?scheduleExecTokenNumber(e.usage.totalTokens)||scheduleExecTokenNumber(e.usage.inputTokens)+scheduleExecTokenNumber(e.usage.outputTokens):null}
function scheduleExecTokenCellHTML(e){
  const total=scheduleExecUsageTotal(e);
  if(total===null)return `<span class="muted">${e.jobKind==='assistant'?(e.status==='running'?lfT('待统计','Pending'):lfT('未上报','Not reported')):'—'}</span>`;
  const u=e.usage;
  const parts=[[lfT('输入','Input'),u.inputTokens],[lfT('输出','Output'),u.outputTokens],[lfT('缓存读','Cache read'),u.cacheReadTokens],[lfT('缓存写','Cache write'),u.cacheWriteTokens]].map(([label,value])=>`${label} ${scheduleExecTokenLabel(value)}`);
  return `<span title="${escapeHTML(parts.join(' · '))}">${scheduleExecTokenLabel(total)}</span>`;
}
function scheduleExecUsageDetailHTML(e){
  if(!e.usage)return '';
  const u=e.usage;
  const field=(label,value)=>`<div><dt>${label}</dt><dd>${scheduleExecTokenLabel(value)}</dd></div>`;
  return `<div><dt>模型</dt><dd>${escapeHTML(e.model||'未上报')}</dd></div>${field('Token 总量',scheduleExecUsageTotal(e))}${field('输入 Token',u.inputTokens)}${field('输出 Token',u.outputTokens)}${field('缓存读 Token',u.cacheReadTokens)}${field('缓存写 Token',u.cacheWriteTokens)}`;
}
function scheduleExecTimeLabel(value){
  const d=knownTime(value);if(!d)return '—';
  const p=n=>String(n).padStart(2,'0');
  return `${d.getFullYear()}/${p(d.getMonth()+1)}/${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}
function scheduleExecDayStart(ms){const d=new Date(ms);d.setHours(0,0,0,0);return d.getTime()}
// The server counts windows; this only turns one into the four metrics.
function scheduleExecWindow(w){
  const finished=Number(w?.finished)||0,success=Number(w?.success)||0;
  return {total:Number(w?.total)||0,success,failed:Number(w?.failed)||0,running:Number(w?.running)||0,rate:finished?Math.round(success/finished*100):null,avgMs:Number(w?.avgMs)||0,metered:Number(w?.metered)||0,tokens:scheduleExecTokenNumber(w?.tokens?.total)};
}
// "today" starts at local midnight; 7d/30d count back from now.
function scheduleExecSince(range,now=scheduleExecNow()){
  if(range==='today')return new Date(scheduleExecDayStart(now)).toISOString();
  const days={'7d':7,'30d':30}[range];
  return days?new Date(now-days*SCHEDULE_EXEC_DAY).toISOString():'';
}
function scheduleExecDashboardPath(projectId){
  const p=new URLSearchParams({projectId});
  if(scheduleExecJobFilter)p.set('jobId',scheduleExecJobFilter);
  if(scheduleExecStatusFilter)p.set('status',scheduleExecStatusFilter);
  const since=scheduleExecSince(scheduleExecRangeFilter);if(since)p.set('since',since);
  const q=scheduleExecQuery.trim();if(q)p.set('q',q);
  p.set('offset',String((scheduleExecPage-1)*scheduleExecPageSize));
  p.set('limit',String(scheduleExecPageSize));
  return `/api/schedule-job-executions/dashboard?${p}`;
}
async function refreshScheduleExecutions(){
  clearTimeout(scheduleExecSearchTimer);
  const projectId=state.projectFilter||'';
  const request=++scheduleExecRequest;
  if(scheduleExecProject!==projectId){
    scheduleExecExpanded.clear();scheduleExecPage=1;
    scheduleExecutions=[];scheduleExecTotal=0;scheduleExecOverview=null;scheduleExecRecords=0;scheduleExecRecentFailed=0;
  }
  scheduleExecProject=projectId;
  if(!projectId){scheduleExecError='';scheduleExecLoading=false;renderScheduleExecutions();return scheduleExecutions}
  scheduleExecLoading=true;scheduleExecError='';
  renderScheduleExecutions();
  try{
    let page=await api(scheduleExecDashboardPath(projectId),{silent:true});
    // The list shrank under the current page: show its last page instead.
    const pages=Math.max(1,Math.ceil((Number(page?.total)||0)/scheduleExecPageSize));
    if(request===scheduleExecRequest&&scheduleExecPage>pages){scheduleExecPage=pages;page=await api(scheduleExecDashboardPath(projectId),{silent:true})}
    if(request!==scheduleExecRequest)return scheduleExecutions;
    scheduleExecutions=Array.isArray(page?.items)?page.items:[];
    scheduleExecTotal=Number(page?.total)||0;
    scheduleExecOverview=page?.overview||null;
    scheduleExecRecords=Number(page?.records)||0;
    scheduleExecRecentFailed=Number(page?.recentFailed)||0;
  }catch(err){
    if(request===scheduleExecRequest)scheduleExecError=err.message;
  }finally{
    if(request===scheduleExecRequest){scheduleExecLoading=false;renderScheduleExecutions()}
  }
  return scheduleExecutions;
}
// A delta is good or bad by metric: fewer failures and shorter runs are good.
function scheduleExecDeltaHTML(cur,prev,{unit='%',lowerIsBetter=false}={}){
  const noData=lfT('上周无数据','No data last week'),flat=lfT('与上周持平','Same as last week');
  if(cur===null||prev===null||cur===undefined||prev===undefined)return `<small class="sched-exec-delta" data-trend="flat">${noData}</small>`;
  let diff;
  if(unit==='pp')diff=cur-prev;
  else{if(!prev)return `<small class="sched-exec-delta" data-trend="flat">${cur?noData:flat}</small>`;diff=Math.round((cur-prev)/prev*100)}
  if(!diff)return `<small class="sched-exec-delta" data-trend="flat">${flat}</small>`;
  const up=diff>0,good=up!==lowerIsBetter;
  return `<small class="sched-exec-delta" data-trend="${up?'up':'down'}" data-good="${good}">${lfT('较上周','vs last week')} <b>${up?'+':'−'}${Math.abs(diff)}${unit}</b>${scheduleExecIcon(up?'arrow-up':'arrow-down',12)}</small>`;
}
function scheduleExecMetricsHTML(overview){
  const c=scheduleExecWindow(overview?.current),p=scheduleExecWindow(overview?.previous);
  const cell=(tone,icon,label,value,delta)=>`<div class="sched-exec-metric" data-tone="${tone}"><span class="sched-exec-metric-icon" aria-hidden="true">${scheduleExecIcon(icon,18)}</span><div class="sched-exec-metric-body"><span>${label}</span><b>${value}</b>${delta}</div></div>`;
  return cell('accent','layers',lfT('执行次数','Runs'),c.total,c.total||p.total?scheduleExecDeltaHTML(c.total,p.total):`<small class="sched-exec-delta" data-trend="flat">${lfT('最近 7 天无执行','No runs in the last 7 days')}</small>`)
    +cell('success','check',lfT('成功率','Success rate'),c.rate===null?'—':`${c.rate}%`,`<small class="sched-exec-outcomes"><span>${lfT(`成功 ${c.success} 次`, `${c.success} succeeded`, `${c.success} thành công`)}</span><span${c.failed>0?' class="has-failures"':''}>${lfT(`失败 ${c.failed} 次`, `${c.failed} failed`, `${c.failed} thất bại`)}</span></small>`)
    +cell('info','priority-bolt',lfT('平均耗时','Average duration'),c.avgMs?scheduleExecDurationLabel(c.avgMs):'—',c.avgMs&&p.avgMs?scheduleExecDeltaHTML(Math.round(c.avgMs),Math.round(p.avgMs),{lowerIsBetter:true}):`<small class="sched-exec-delta" data-trend="flat">${lfT('已结束的执行','Finished runs')}</small>`)
    +cell('accent','layers',lfT('Token 总消耗','Total tokens'),c.metered?scheduleExecTokenLabel(c.tokens):'—',`<small class="sched-exec-delta" data-trend="flat">${lfT(`${c.metered} 次已上报 · 最近 7 天`, `${c.metered} reported · Last 7 days`, `${c.metered} đã thống kê · 7 ngày qua`)}</small>`);
}
// Same link shape as issueConversationURL: the Studio frame opens chatSession.
function scheduleExecConversationURL(e){
  const url=new URL('/',location.origin);
  if(e.projectId)url.searchParams.set('projectId',e.projectId);
  url.searchParams.set('chatSession',e.sessionId);
  url.hash='/collaboration';
  return url.href;
}
function scheduleExecSummaryLine(e){
  const error=String(e.error||'').trim();
  // Errors are server copy (whole-string hits only); AI replies are user data
  // and are never translated.
  if(error)return `<p class="sched-exec-error${e.status==='waiting'?' is-warn':''}" data-i18n-data>${escapeHTML(error)}</p>`;
  if(e.jobKind==='assistant')return e.assistantMessage?`<p class="sched-exec-message" data-i18n-skip>${escapeHTML(e.assistantMessage)}</p>`:'';
  const runs=(e.runs||[]).filter(r=>r.runId).map(r=>r.issueTitle||r.issueId||r.runId);
  const pulled=Number(e.pulled)||0,dispatched=Number(e.dispatched)||0;
  const summary=lfT(`候选 ${pulled} · 启动 ${dispatched}`,`Candidates ${pulled} · Started ${dispatched}`,`Đã chọn ${pulled} ứng viên · Đã khởi chạy ${dispatched}`);
  const separator=lfT('、',', ', ', ');
  return `<p class="sched-exec-message">${summary}${runs.length?` · <span data-i18n-skip>${escapeHTML(runs.join(separator))}</span>`:''}</p>`;
}
function scheduleExecRowMenuHTML(e){
  const id=escapeHTML(e.id),job=(state.data.scheduleJobs||[]).find(j=>j.id===e.jobId);
  const item=(attr,value,label,icon)=>`<button type="button" role="menuitem" tabindex="-1" class="schedule-row-menu-item" ${attr}="${escapeHTML(value)}"><svg class="agent-icon harness-icon" data-icon="${icon}" width="16" height="16" aria-hidden="true" focusable="false"></svg><span>${label}</span></button>`;
  const items=[
    e.traceId?item('data-copy-trace',e.traceId,lfT('复制排障信息','Copy diagnostics'),'copy'):'',
    scheduleExecJobFilter===e.jobId?'':item('data-exec-only-job',e.jobId,lfT('只看该任务','Only this task'),'filter'),
    job?item('data-exec-edit-job',e.jobId,lfT('编辑任务','Edit task'),'edit'):''
  ].join('');
  if(!items)return '';
  return `<span class="schedule-row-more"><button type="button" class="button ghost small schedule-row-more-btn" data-schedule-menu="${id}" aria-label="${escapeHTML(lfT(`更多操作：${e.jobName||e.jobId} ${scheduleExecTimeLabel(e.startedAt)}`,`More actions: ${e.jobName||e.jobId} ${scheduleExecTimeLabel(e.startedAt)}`, `Thao tác khác: ${e.jobName||e.jobId} ${scheduleExecTimeLabel(e.startedAt)}`))}" data-i18n-data aria-haspopup="menu" aria-expanded="false">${scheduleExecIcon('more-horizontal',16)}</button><span class="schedule-row-menu" role="menu" hidden>${items}</span></span>`;
}
function scheduleExecDetailHTML(e,detailId){
  const assistant=e.jobKind==='assistant';
  const field=(label,value)=>value?`<div><dt>${label}</dt><dd>${value}</dd></div>`:'';
  const error=String(e.error||'').trim();
  const runs=(e.runs||[]).filter(r=>r.runId);
  const runLinks=runs.length?`<div class="sched-exec-runs">${runs.map(r=>`<button type="button" class="sched-exec-run" data-open-exec-run="${escapeHTML(r.runId)}" title="${escapeHTML(lfT(`打开运行 ${r.runId}`, `Open run ${r.runId}`, `Mở lượt chạy ${r.runId}`))}">${scheduleExecIcon('workflow',12)}<span data-i18n-skip>${escapeHTML(r.issueTitle||r.issueId||r.runId)}</span></button>`).join('')}</div>`:'';
  const finished=knownTime(e.finishedAt);
  return `<tr class="sched-exec-detail" id="${detailId}" ${scheduleExecExpanded.has(e.id)?'':'hidden'}><td colspan="8"><div class="sched-exec-detail-body"><dl class="sched-exec-fields">${field('触发方式',escapeHTML(scheduleExecTriggerLabel(e.triggerOrigin)))}${field('开始时间',escapeHTML(scheduleExecTimeLabel(e.startedAt)))}${field('结束时间',finished?escapeHTML(scheduleExecTimeLabel(e.finishedAt)):'')}${field('耗时',e.status==='running'?'进行中':escapeHTML(scheduleExecDurationLabel(e.durationMs)))}${field('Trace ID',e.traceId?`<code>${escapeHTML(e.traceId)}</code>`:'')}${assistant?'':field('候选 / 启动',`${Number(e.pulled)||0} / ${Number(e.dispatched)||0}`)}${scheduleExecUsageDetailHTML(e)}</dl>${error?`<div class="sched-exec-detail-text is-error"><b>错误</b><pre>${escapeHTML(error)}</pre></div>`:''}${!error&&assistant&&e.assistantMessage?`<div class="sched-exec-detail-text"><b>AI 回复</b><pre>${escapeHTML(e.assistantMessage)}</pre></div>`:''}${runLinks?`<div class="sched-exec-detail-text"><b>派发运行</b>${runLinks}</div>`:''}</div></td></tr>`;
}
// Every row has the same two action slots, so ⋯ lines up down the column:
// the primary slot says why there is nothing to open instead of vanishing.
function scheduleExecPrimaryActionHTML(e){
  if(e.jobKind==='assistant'){
    if(e.sessionId&&e.sessionGone)return `<span class="sched-exec-action is-unavailable" title="${lfT('这次执行的会话已被清理（超出任务的保留会话数或保留期限，或被手动删除），无法再打开；AI 回复仍可在详情里查看','This run’s conversation was cleaned up (past the task’s kept-conversation count or retention, or deleted by hand) and can no longer be opened; the AI reply is still in the details')}">${scheduleExecIcon('preview-expand')}<span>${lfT('会话已清理','Session cleaned up')}</span></span>`;
    if(e.sessionId)return `<a class="sched-exec-action sched-exec-chat" data-open-exec-chat="${escapeHTML(e.sessionId)}" href="${escapeHTML(scheduleExecConversationURL(e))}" target="_blank" rel="noopener" title="${lfT('在新标签页打开本次执行的对话','Open this run’s conversation in a new tab')}">${scheduleExecIcon('preview-expand')}<span>${lfT('打开会话','Open conversation')}</span></a>`;
    const why=e.status==='running'?lfT('会话创建后即可打开','You can open it once the conversation is created'):lfT('这次执行在创建会话之前就结束了（例如缺少 Key），没有对话可打开','This run ended before a conversation was created (for example, a missing key), so there is no conversation to open');
    return `<span class="sched-exec-action is-unavailable" title="${why}">${scheduleExecIcon('preview-expand')}<span>${e.status==='running'?lfT('准备中','Preparing'):lfT('无会话','No conversation')}</span></span>`;
  }
  const firstRun=(e.runs||[]).find(r=>r.runId);
  if(firstRun)return `<button type="button" class="sched-exec-action" data-open-exec-first-run="${escapeHTML(firstRun.runId)}" title="${escapeHTML(lfT(`打开运行 ${firstRun.runId}`, `Open run ${firstRun.runId}`, `Mở lượt chạy ${firstRun.runId}`))}">${scheduleExecIcon('workflow')}<span>${lfT('查看运行','View run')}</span></button>`;
  return `<span class="sched-exec-action is-unavailable" title="${lfT('这次没有派发需求，没有运行可查看','No requirement was dispatched this time, so there is no run to view')}">${scheduleExecIcon('workflow')}<span>${lfT('未派发','No run to view')}</span></span>`;
}
function scheduleExecRowHTML(e){
  const assistant=e.jobKind==='assistant',open=scheduleExecExpanded.has(e.id);
  const detailId=`sched-exec-detail-${String(e.id).replace(/[^A-Za-z0-9_-]/g,'')}`;
  const trace=e.traceId?`<button type="button" class="sched-exec-copy sched-exec-trace" data-copy-trace="${escapeHTML(e.traceId)}" aria-label="${escapeHTML(lfT(`复制 Trace ID 与排障信息：${e.traceId}`, `Copy the trace ID and diagnostics: ${e.traceId}`, `Sao chép Trace ID và thông tin chẩn đoán: ${e.traceId}`))}" title="${escapeHTML(lfT(`复制 Trace ID 与排障信息（${e.traceId}），可直接发给 AI 助手排查`, `Copy the trace ID and diagnostics (${e.traceId}) to hand straight to the AI assistant`, `Sao chép Trace ID và thông tin chẩn đoán (${e.traceId}) để gửi thẳng cho trợ lý AI kiểm tra`))}"><code>${escapeHTML(scheduleExecShortTrace(e.traceId))}</code>${scheduleExecIcon('copy',13)}</button>`:'<span class="muted">—</span>';
  return `<tr class="sched-exec-row${open?' is-open':''}" data-status="${escapeHTML(e.status||'')}" data-exec-id="${escapeHTML(e.id)}"><td class="sched-exec-toggle-cell"><button type="button" class="sched-exec-toggle" data-exec-toggle="${escapeHTML(e.id)}" aria-expanded="${open}" aria-controls="${detailId}" aria-label="${scheduleExecToggleLabel(open)}">${scheduleExecIcon('chevron-right')}</button></td><td>${scheduleExecBadgeHTML(e)}</td><td class="sched-exec-main"><b><span class="schedule-kind-tag ${assistant?'is-assistant':'is-dispatch'}">${assistant?'AI':'触发'}</span><span class="sched-exec-name" title="${escapeHTML(e.jobName||e.jobId)}" data-i18n-skip>${escapeHTML(e.jobName||e.jobId)}</span></b>${scheduleExecSummaryLine(e)}</td><td class="sched-exec-time" title="${escapeHTML(scheduleExecTriggerLabel(e.triggerOrigin))}">${escapeHTML(scheduleExecTimeLabel(e.startedAt))}</td><td class="sched-exec-duration">${e.status==='running'?lfT('进行中','In progress'):escapeHTML(scheduleExecDurationLabel(e.durationMs))}</td><td class="sched-exec-tokens">${scheduleExecTokenCellHTML(e)}</td><td class="sched-exec-trace-cell">${trace}</td><td class="sched-exec-actions"><div class="sched-exec-action-slots">${scheduleExecPrimaryActionHTML(e)}${scheduleExecRowMenuHTML(e)||'<span class="sched-exec-more-slot" aria-hidden="true"></span>'}</div></td></tr>${scheduleExecDetailHTML(e,detailId)}`;
}
function scheduleExecToggleLabel(open){return open?lfT('收起详情', 'Hide details', 'Thu gọn chi tiết'):lfT('展开详情','Show details')}
function scheduleExecTableHTML(rows){
  return `<table class="sched-exec-table"><thead><tr><th scope="col" class="sched-exec-toggle-cell" aria-label="${lfT('展开详情','Show details')}"></th><th scope="col">${lfT('状态','Status')}</th><th scope="col">${lfT('任务名称','Task name')}</th><th scope="col">${lfT('触发时间','Trigger time')}</th><th scope="col"><span class="sched-exec-th-hint" title="${lfT('从开始到结束的时长；进行中的执行不计','Time from start to finish; runs still in progress are not counted')}">${lfT('耗时','Duration')}${scheduleExecIcon('info',12)}</span></th><th scope="col"><span class="sched-exec-th-hint" title="${lfT('本次 AI 调用上报的总量，包含重试；不含下游 LOOP，缓存明细不重复计入', 'Total reported by this run’s AI calls, retries included; downstream LOOPs are excluded and cache details are not counted twice', 'Tổng lượng được báo cáo bởi các lượt gọi AI lần này (gồm cả thử lại); không tính LOOP hạ nguồn và không cộng trùng chi tiết cache')}">Token${scheduleExecIcon('info',12)}</span></th><th scope="col">Trace ID</th><th scope="col" class="sched-exec-actions">${lfT('操作','Actions')}</th></tr></thead><tbody>${rows.map(scheduleExecRowHTML).join('')}</tbody></table>`;
}
// Page buttons: first, last, and the current page ±1, with gaps as "…".
function scheduleExecPageList(page,pages){
  const keep=new Set([1,pages,page-1,page,page+1].filter(n=>n>=1&&n<=pages));
  const out=[];let prev=0;
  for(const n of [...keep].sort((a,b)=>a-b)){if(n-prev>1)out.push('…');out.push(n);prev=n}
  return out;
}
function scheduleExecPagerHTML(total){
  const pages=Math.max(1,Math.ceil(total/scheduleExecPageSize));
  const nav=(page,label,icon,disabled)=>`<button type="button" class="sched-exec-page" data-exec-page="${page}" aria-label="${label}" ${disabled?'disabled':''}>${scheduleExecIcon(icon)}</button>`;
  return `<label class="sched-exec-page-size">${lfT('每页','Per page')}<select id="scheduleExecPageSize" class="select" aria-label="${lfT('每页条数','Rows per page')}">${SCHEDULE_EXEC_PAGE_SIZES.map(n=>`<option value="${n}" ${n===scheduleExecPageSize?'selected':''}>${lfT(`${n} 条`,String(n))}</option>`).join('')}</select></label><nav class="sched-exec-pages" aria-label="${lfT('执行记录分页','Run history pages')}">${nav(scheduleExecPage-1,lfT('上一页','Previous page'),'chevron-left',scheduleExecPage<=1)}${scheduleExecPageList(scheduleExecPage,pages).map(n=>n==='…'?'<span class="sched-exec-page-gap" aria-hidden="true">…</span>':`<button type="button" class="sched-exec-page${n===scheduleExecPage?' is-current':''}" data-exec-page="${n}" ${n===scheduleExecPage?'aria-current="page"':''} aria-label="${lfT(`第 ${n} 页`, `Page ${n}`, `Trang ${n}`)}">${n}</button>`).join('')}<span class="sched-exec-page-total">${lfT(`共 ${pages} 页`, `Page ${scheduleExecPage} of ${pages}`, `Trang ${scheduleExecPage} / ${pages}`)}</span>${nav(scheduleExecPage+1,lfT('下一页','Next page'),'chevron-right',scheduleExecPage>=pages)}</nav>`;
}
function scheduleExecJobOptions(){
  const jobs=new Map();
  for(const j of scheduleJobsInView(state.data.scheduleJobs,state.projectFilter))jobs.set(j.id,j.name||j.id);
  for(const e of scheduleExecutions)if(!jobs.has(e.jobId))jobs.set(e.jobId,e.jobName||e.jobId);
  // A deleted job keeps its option while filtered, so the select matches the query.
  if(scheduleExecJobFilter&&!jobs.has(scheduleExecJobFilter))jobs.set(scheduleExecJobFilter,scheduleExecJobFilter);
  return [...jobs].sort((a,b)=>a[1].localeCompare(b[1],'zh'));
}
function renderScheduleExecutionCount(){
  const count=$('#aiScheduleExecCount');
  if(!count)return;
  const mine=scheduleExecProject===(state.projectFilter||'');
  const records=mine?scheduleExecRecords:0,failed=mine?scheduleExecRecentFailed:0;
  count.textContent=records?String(records):'';
  count.hidden=!records;
  count.classList.toggle('is-danger',failed>0);
  count.title=!records?'':lfT(`共 ${records} 条执行记录${failed?`，最近 7 天失败 ${failed} 次`:''}`,`${records} ${records===1?'run':'runs'} in total${failed?`, ${failed} failed in the last 7 days`:''}`, `Tổng ${records} lượt chạy${failed?`, ${failed} lượt thất bại trong 7 ngày gần đây`:''}`);
}
function scheduleExecFiltersActive(){return !!(scheduleExecStatusFilter||scheduleExecJobFilter||scheduleExecRangeFilter||scheduleExecQuery.trim())}
function renderScheduleExecutions(){
  renderScheduleExecutionCount();
  const panel=$('#aiScheduleExecPanel');
  if(!panel||panel.hidden)return;
  if(scheduleExecProject!==(state.projectFilter||'')&&!scheduleExecLoading){refreshScheduleExecutions();return}
  const jobSelect=$('#scheduleExecJob'),statusSelect=$('#scheduleExecStatus'),rangeSelect=$('#scheduleExecRange'),search=$('#scheduleExecSearch');
  const options=scheduleExecJobOptions();
  if(jobSelect){
    jobSelect.replaceChildren(new Option('全部任务',''),...options.map(([id,name])=>{const o=new Option(name,id);o.dataset.i18nSkip='';return o}));
    jobSelect.value=scheduleExecJobFilter;
  }
  if(statusSelect)statusSelect.value=scheduleExecStatusFilter;
  if(rangeSelect)rangeSelect.value=scheduleExecRangeFilter;
  if(search&&search.value!==scheduleExecQuery)search.value=scheduleExecQuery;
  const reset=$('#scheduleExecReset');if(reset)reset.disabled=!scheduleExecFiltersActive();
  // The overview follows the job filter only: it always covers the last 7 days.
  const jobName=scheduleExecJobFilter?options.find(([id])=>id===scheduleExecJobFilter)?.[1]:'';
  const scope=$('#scheduleExecOverviewScope');if(scope)scope.innerHTML=jobName?`${lfT('（最近 7 天 · ','(Last 7 days · ', "(7 ngày gần đây · ")}<span data-i18n-skip>${escapeHTML(jobName)}</span>${lfT('）',')', ")")}`:'（最近 7 天）';
  $('#scheduleExecMetrics').innerHTML=scheduleExecMetricsHTML(scheduleExecOverview);
  const list=$('#scheduleExecList');
  const focused=document.activeElement;
  const focusKey=list.contains(focused)?['copyTrace','execToggle','execPage','scheduleMenu','openExecFirstRun'].find(k=>focused.dataset?.[k]!==undefined&&!focused.closest('.schedule-row-menu')):'';
  const focusValue=focusKey?focused.dataset[focusKey]:'';
  const rows=scheduleExecutions,total=scheduleExecTotal;
  list.setAttribute('aria-busy',String(scheduleExecLoading));
  let empty='';
  if(!state.projectFilter)empty=lfT('请先在顶栏选择项目，再查看执行记录。','Select a project in the top bar first, then view the run history.');
  else if(scheduleExecError)empty=`${lfT('读取执行记录失败：', 'Failed to load the run history: ', 'Không thể tải lịch sử thực thi: ')}<span data-i18n-data>${escapeHTML(scheduleExecError)}</span> <button type="button" class="button ghost small" data-retry-exec>${lfT('重试','Retry')}</button>`;
  else if(scheduleExecLoading&&!rows.length)empty=lfT('正在读取执行记录…','Loading the run history…');
  else if(!scheduleExecRecords&&!rows.length)empty=lfT('还没有执行记录。任务每次运行后，这里会记录结果、耗时和 Trace ID。','No runs yet. Each time a task runs, its result, duration and trace ID are recorded here.');
  else if(!rows.length)empty=`${lfT('没有符合筛选条件的执行记录。', 'No runs match the filters.', 'Không có bản ghi thực thi nào khớp bộ lọc.')}<button type="button" class="button ghost small" data-reset-exec>${lfT('清除筛选','Clear filters')}</button>`;
  list.innerHTML=empty?`<div class="sync-empty">${empty}</div>`:scheduleExecTableHTML(rows);
  $('#scheduleExecTotal').textContent=!empty&&total?lfT(`（共 ${total} 条）`, `(${total} total)`, `(tổng ${total})`):'';
  const pager=$('#scheduleExecPager');
  pager.hidden=!!empty||!total;
  pager.innerHTML=pager.hidden?'':scheduleExecPagerHTML(total);
  list.querySelector('[data-retry-exec]')?.addEventListener('click',()=>refreshScheduleExecutions());
  list.querySelector('[data-reset-exec]')?.addEventListener('click',resetScheduleExecFilters);
  bindScheduleExecList(list);
  bindScheduleExecPager(pager);
  $('#scheduleExecFootnote').textContent=empty?'':lfT('列表保留每个任务最近 200 次执行；概览按全部执行统计，不受保留条数限制。Token 只计本次 AI 调用（含重试），不含下游 LOOP；缓存明细不重复计入总量。', 'The list keeps the latest 200 runs of each task; the overview counts every run regardless of that limit. Tokens cover only this run’s AI calls (retries included), not downstream LOOPs; cache details are not counted twice in the total.', 'Danh sách giữ lại 200 lần chạy gần nhất của mỗi tác vụ; phần tổng quan thống kê toàn bộ lượt chạy không giới hạn. Token chỉ tính các lần gọi AI của lượt này (gồm thử lại), không gồm LOOP hạ nguồn và không cộng trùng chi tiết cache.');
  window.AgentFlowHarnessIcons?.hydrate(panel);
  if(focusKey){
    const host=focusKey==='execPage'?pager:list;
    [...host.querySelectorAll(`[data-${focusKey.replace(/[A-Z]/g,c=>`-${c.toLowerCase()}`)}]`)].find(el=>el.dataset[focusKey]===focusValue&&!el.disabled&&!el.closest('.schedule-row-menu'))?.focus();
  }
}
function toggleScheduleExecDetail(id){
  if(scheduleExecExpanded.has(id))scheduleExecExpanded.delete(id);else scheduleExecExpanded.add(id);
  const row=[...$('#scheduleExecList').querySelectorAll('.sched-exec-row')].find(r=>r.dataset.execId===id);
  if(!row)return;
  const open=scheduleExecExpanded.has(id),toggle=row.querySelector('[data-exec-toggle]');
  row.classList.toggle('is-open',open);
  toggle.setAttribute('aria-expanded',String(open));
  toggle.setAttribute('aria-label',scheduleExecToggleLabel(open));
  const detail=row.nextElementSibling;
  if(detail?.classList.contains('sched-exec-detail'))detail.hidden=!open;
}
function bindScheduleExecList(list){
  bindScheduleTraceButtons(list);
  list.querySelectorAll('[data-exec-toggle]').forEach(b=>b.onclick=e=>{e.stopPropagation();toggleScheduleExecDetail(b.dataset.execToggle)});
  // Clicking the row body expands it too; links, buttons and menus keep their own clicks.
  list.querySelectorAll('.sched-exec-row').forEach(r=>r.onclick=e=>{
    if(e.target.closest('a,button,select,input,.schedule-row-more')||String(getSelection?.()||''))return;
    toggleScheduleExecDetail(r.dataset.execId);
  });
  list.querySelectorAll('[data-open-exec-run]').forEach(b=>b.onclick=()=>openRunFromId(b.dataset.openExecRun,{forceRuns:true}));
  list.querySelectorAll('[data-open-exec-first-run]').forEach(b=>b.onclick=()=>openRunFromId(b.dataset.openExecFirstRun,{forceRuns:true}));
  list.querySelectorAll('[data-exec-only-job]').forEach(b=>b.onclick=()=>{scheduleExecJobFilter=b.dataset.execOnlyJob;reloadScheduleExecutions()});
  list.querySelectorAll('[data-exec-edit-job]').forEach(b=>b.onclick=()=>{
    const job=(state.data.scheduleJobs||[]).find(j=>j.id===b.dataset.execEditJob);
    if(!job)return;
    if(job.skipDispatch)openScheduleJobModal('assistant',job);
    else openScheduleJobModal('dispatch',job);
  });
  if(typeof bindScheduleRowMenus==='function')bindScheduleRowMenus(list);
}
function bindScheduleExecPager(pager){
  pager.querySelectorAll('[data-exec-page]').forEach(b=>b.onclick=()=>reloadScheduleExecutions({page:Number(b.dataset.execPage)||1}));
  const size=pager.querySelector('#scheduleExecPageSize');
  if(size)size.onchange=async()=>{scheduleExecPageSize=Number(size.value)||10;await reloadScheduleExecutions();$('#scheduleExecPageSize')?.focus()};
}
// Filters, pages and page sizes are applied by the server: each change refetches.
function reloadScheduleExecutions({page=1}={}){
  scheduleExecPage=page;
  return refreshScheduleExecutions().catch(()=>{});
}
function resetScheduleExecFilters(){
  scheduleExecStatusFilter='';scheduleExecJobFilter='';scheduleExecRangeFilter='';scheduleExecQuery='';
  reloadScheduleExecutions();
  $('#scheduleExecSearch')?.focus();
}
// The copied notes start with the Trace ID on its own line (greppable as
// trace=<id> in scheduler logs) and carry enough context to paste into a chat.
function scheduleTraceSource(traceId){
  const exec=scheduleExecutions.find(e=>e.traceId===traceId);
  if(exec)return exec;
  const job=(state.data.scheduleJobs||[]).find(j=>j.lastTraceId===traceId);
  if(!job)return {traceId};
  return {traceId,jobId:job.id,jobName:job.name,jobKind:job.skipDispatch?'assistant':'trigger',projectId:job.projectId,status:job.lastStatus,error:job.lastError,assistantMessage:job.lastAssistantMessage,pulled:job.lastPulled,dispatched:job.lastDispatched,startedAt:job.lastRunAt};
}
function scheduleTraceDiagnostics(traceId){
  const e=scheduleTraceSource(traceId);
  const project=(state.data.projects||[]).find(p=>p.id===e.projectId);
  const started=knownTime(e.startedAt);
  const oneLine=v=>String(v??'').replace(/\s+/g,' ').trim();
  // The report is pasted into chats and tickets, so it follows the page language too.
  const paren=v=>lfT(`（${v}）`,` (${v})`);
  const rows=[
    ['Trace ID',traceId],
    [lfT('任务','Task'),e.jobName||e.jobId?`${oneLine(e.jobName||e.jobId)}${e.jobId&&e.jobName?paren(e.jobId):''}`:''],
    [lfT('类型','Type'),e.jobKind==='assistant'?lfT('AI 提示词任务','AI prompt task'):e.jobKind==='trigger'?lfT('LOOP 触发','LOOP trigger'):''],
    [lfT('项目','Project'),e.projectId?`${oneLine(project?.name||e.projectId)}${project?.name&&project.name!==e.projectId?paren(e.projectId):''}`:''],
    [lfT('触发方式','Triggered by'),e.triggerOrigin?scheduleExecTriggerLabel(e.triggerOrigin):''],
    [lfT('状态','Status'),e.status?scheduleExecStatusInfo(e.status).label:''],
    [lfT('开始时间','Start time'),started?`${started.toLocaleString()}${paren(started.toISOString())}`:''],
    [lfT('耗时','Duration'),Number(e.durationMs)>0?scheduleExecDurationLabel(e.durationMs):''],
    [lfT('候选 / 启动','Candidates / started'),e.jobKind==='trigger'?`${Number(e.pulled)||0} / ${Number(e.dispatched)||0}`:''],
    [lfT('错误','Error'),oneLine(e.error).slice(0,1000)],
    [lfT('AI 回复摘要','AI reply summary'),e.error?'':oneLine(e.assistantMessage).slice(0,300)],
    [lfT('派发运行','Dispatched runs'),(e.runs||[]).filter(r=>r.runId).map(r=>`${r.runId}${r.issueTitle||r.issueId?paren(oneLine(r.issueTitle||r.issueId)):''}`).join(lfT('；', '; ', '; '))],
    [lfT('页面','Page'),location.href],
    [lfT('复制时间','Copied at'),new Date().toISOString()]
  ].filter(([,v])=>String(v||'').trim());
  return [lfT('定时任务执行排障信息','Scheduled task run diagnostics'),...rows.map(([k,v])=>`${k}: ${v}`)].join('\n');
}
function copyScheduleTrace(traceId){
  if(!traceId)return;
  copyText(scheduleTraceDiagnostics(traceId),lfT('已复制 Trace ID 与排障信息','Copied the trace ID and diagnostics'));
}
function bindScheduleTraceButtons(host){
  host?.querySelectorAll('[data-copy-trace]').forEach(b=>b.onclick=e=>{e.stopPropagation();copyScheduleTrace(b.dataset.copyTrace)});
}
// Job rows: a failed run gets a direct copy button; every row links to its history.
function scheduleJobTraceCopyHTML(job){
  return job?.lastStatus==='failed'&&job.lastTraceId?`<button type="button" class="button ghost small sched-exec-copy" data-copy-trace="${escapeHTML(job.lastTraceId)}" aria-label="${lfT('复制最近一次失败的 Trace ID 与排障信息','Copy the trace ID and diagnostics of the latest failure')}" title="${escapeHTML(lfT(`复制 Trace ID 与排障信息（${job.lastTraceId}），可直接发给 AI 助手排查`, `Copy the trace ID and diagnostics (${job.lastTraceId}) to hand straight to the AI assistant`, `Sao chép Trace ID và thông tin chẩn đoán (${job.lastTraceId}) để gửi thẳng cho trợ lý AI kiểm tra`))}"><svg class="agent-icon harness-icon" data-icon="copy" width="14" height="14" aria-hidden="true" focusable="false"></svg><span>Trace</span></button>`:'';
}
function scheduleJobTraceActionsHTML(job){
  const copy=scheduleJobTraceCopyHTML(job);
  return `${copy}<button type="button" class="button ghost small" data-schedule-history="${escapeHTML(job.id)}">执行记录</button>`;
}
function bindScheduleJobTraceActions(list){
  bindScheduleTraceButtons(list);
  list?.querySelectorAll('[data-schedule-history]').forEach(b=>b.onclick=()=>openScheduleExecutions(b.dataset.scheduleHistory));
  window.AgentFlowHarnessIcons?.hydrate(list);
}
function openScheduleExecutions(jobId=''){
  scheduleExecJobFilter=jobId||'';
  scheduleExecStatusFilter='';scheduleExecRangeFilter='';scheduleExecQuery='';scheduleExecPage=1;
  if($('#scheduleModal')?.classList.contains('open'))closeScheduleJobModal();
  if(state.currentView!=='aiSchedules'&&typeof switchView==='function')switchView('aiSchedules');
  selectAIScheduleTab('executions');
  $('#aiScheduleExecTab')?.focus();
}
function bindScheduleExecutionUI(){
  const status=$('#scheduleExecStatus'),job=$('#scheduleExecJob'),range=$('#scheduleExecRange'),search=$('#scheduleExecSearch'),reset=$('#scheduleExecReset');
  const refilter=()=>reloadScheduleExecutions();
  if(status)status.onchange=()=>{scheduleExecStatusFilter=status.value;refilter()};
  if(job)job.onchange=()=>{scheduleExecJobFilter=job.value;refilter()};
  if(range)range.onchange=()=>{scheduleExecRangeFilter=range.value;refilter()};
  // Typing waits for a pause before asking the server.
  if(search)search.oninput=()=>{
    scheduleExecQuery=search.value;
    const reset=$('#scheduleExecReset');if(reset)reset.disabled=!scheduleExecFiltersActive();
    clearTimeout(scheduleExecSearchTimer);
    scheduleExecSearchTimer=setTimeout(refilter,SCHEDULE_EXEC_SEARCH_DELAY);
  };
  if(reset)reset.onclick=resetScheduleExecFilters;
}
