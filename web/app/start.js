const renderSOPCatalogBase=renderSOPCatalog;
renderSOPCatalog=function(){renderSOPCatalogBase();const success=document.querySelector('.overview-metric.success span');if(success)success.textContent='成功完成的运行';const successSmall=document.querySelector('.overview-metric.success small');if(successSmall)successSmall.textContent='累计成功次数'};
function bootFailureHTML(e){
  // Only a 503 from the server (DB outage) or a request that never reached it
  // (fetch TypeError) is "temporarily unavailable"; any other bootstrap
  // failure keeps its own status and message under a generic startup title.
  const status=e?.status||0;
  const unavailable=!status||status===503;
  const t=typeof lfT==='function'?lfT:null;
  const title=t?(unavailable?t('服务暂时不可用','Service temporarily unavailable'):t('启动失败','Startup failed')):(unavailable?'服务暂时不可用':'启动失败');
  const retry=t?t('重新加载','Retry'):'重新加载';
  const fallback=t?t('无法连接到服务，请稍后重试。','Unable to reach the service. Please try again.'):'无法连接到服务，请稍后重试。';
  const msg=escapeHTML(status===503?(e?.message||fallback):(status?(e?.message||`HTTP ${status}`):fallback));
  return `<main style="min-height:100vh;display:grid;place-items:center;padding:24px;background:var(--bg,#f8fafc);color:var(--text,#0f172a)"><section style="max-width:440px;width:100%;padding:28px;border:1px solid var(--line,#e2e8f0);border-radius:14px;background:var(--surface,#fff);box-shadow:0 12px 32px rgba(15,23,42,.08);text-align:center"><h2 style="margin:0 0 8px;font-size:18px;font-weight:600">${escapeHTML(title)}</h2><p style="margin:0 0 20px;color:var(--muted,#64748b);font-size:13.5px;line-height:1.6">${msg}</p><button type="button" class="button primary" onclick="location.reload()">${escapeHTML(retry)}</button></section></main>`;
}
boot().then(()=>{
  if(state.currentUser && (isPlatformAdmin() || pendingVersion)){
    // Checking the optional release catalog must never replace a healthy shell.
    try { startVersionChecks(); } catch { /* a manual check remains available */ }
  }
}).catch(e=>{
  finishBootLoader();
  if(typeof recoverVersionBoot==='function' && recoverVersionBoot())return;
  document.body.innerHTML=bootFailureHTML(e);
});
