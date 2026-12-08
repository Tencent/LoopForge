function percent(n){return `${Number(n||0).toFixed(0)}%`}
function formatTimestamp(value){
  if(!value)return '';
  const d=new Date(value);
  if(!Number.isFinite(d.getTime())||d.getFullYear()<1970)return '';
  return d.toLocaleString();
}
function duration(ms){ms=Number(ms||0);if(!ms)return '—';if(ms<1000)return `${ms}ms`;if(ms<60000)return `${(ms/1000).toFixed(1)}s`;if(ms<3600000)return `${(ms/60000).toFixed(1)}m`;return `${(ms/3600000).toFixed(1)}h`}
function metricsIssueSource(issue){return String(issue?.source||issue?.externalRef?.source||'').toLowerCase()}
function metricHealth(m, liveCount=0, waitingCount=m?.waitingRuns||0, failingCount=0){
  if(failingCount)return {key:'failing',label:'有节点失败',hint:lfT(`${failingCount} 个实例有节点失败`,`${failingCount} with a failed step`,`${failingCount} lượt có bước thất bại`)};
  if(waitingCount)return {key:'waiting',label:'待确认',hint:lfT(`${waitingCount} 个实例等待确认`,`${waitingCount} awaiting confirmation`,`${waitingCount} lượt đang chờ phê duyệt`)};
  if(liveCount)return {key:'active',label:'运行中',hint:lfT(`${liveCount} 个实例执行中`,`${liveCount} running`,`${liveCount} lượt đang thực thi`)};
  if(!m?.totalRuns)return {key:'never',label:'从未运行',hint:lfT('需要首次验证','Ready for a first check','Chưa từng chạy kiểm thử')};
  if(m.failedRuns&&m.lastRunStatus==='failed')return {key:'blocked',label:'有阻塞',hint:lfT('最近运行失败','Latest run failed','Lần chạy gần nhất thất bại')};
  if(m.succeededRuns)return {key:'closed',label:'已闭环',hint:lfT(`${percent(m.closureRate)} 闭环率`,`${percent(m.closureRate)} completion rate`,`Tỷ lệ hoàn thành khép kín ${percent(m.closureRate)}`)};
  return {key:'blocked',label:'未闭环',hint:lfT('尚无成功运行','No successful run yet','Chưa có lượt chạy thành công')};
}
