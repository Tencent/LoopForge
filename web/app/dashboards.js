function percent(n){return `${Number(n||0).toFixed(0)}%`}
function formatTimestamp(value){
  if(!value)return '';
  const d=new Date(value);
  if(!Number.isFinite(d.getTime())||d.getFullYear()<1970)return '';
  return d.toLocaleString();
}
function duration(ms){ms=Number(ms||0);if(!ms)return '—';if(ms<1000)return `${ms}ms`;if(ms<60000)return `${(ms/1000).toFixed(1)}s`;if(ms<3600000)return `${(ms/60000).toFixed(1)}m`;return `${(ms/3600000).toFixed(1)}h`}
function metricsIssueSource(issue){return String(issue?.source||issue?.externalRef?.source||'').toLowerCase()}
function metricHealth(m, liveCount=0, waitingCount=m?.waitingRuns||0){
  const metricHealthCopy=(zh,en,vi)=>{
    if(typeof lfT==='function')return lfT(zh,en,vi);
    const lang=typeof window!=='undefined'?window.lfLang?.():'zh';
    return lang==='vi'?vi||en||zh:lang==='en'?en:zh;
  };
  if(waitingCount)return {key:'waiting',label:'待确认',hint:metricHealthCopy(`${waitingCount} 个实例等待确认`,`${waitingCount} awaiting confirmation`,`${waitingCount} lượt đang chờ phê duyệt`)};
  if(liveCount)return {key:'active',label:'运行中',hint:metricHealthCopy(`${liveCount} 个实例执行中`,`${liveCount} running`,`${liveCount} lượt đang thực thi`)};
  if(!m?.totalRuns)return {key:'never',label:'从未运行',hint:metricHealthCopy('需要首次验证','Ready for a first check')};
  if(m.failedRuns&&m.lastRunStatus==='failed')return {key:'blocked',label:'有阻塞',hint:metricHealthCopy('最近运行失败','Latest run failed')};
  if(m.succeededRuns)return {key:'closed',label:'已闭环',hint:metricHealthCopy(`${percent(m.closureRate)} 闭环率`,`${percent(m.closureRate)} completion rate`,`Tỷ lệ hoàn thành khép kín ${percent(m.closureRate)}`)};
  return {key:'blocked',label:'未闭环',hint:metricHealthCopy('尚无成功运行','No successful run yet')};
}
