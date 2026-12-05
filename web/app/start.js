const studioReady = boot().then(()=>true).catch(error=>{
  finishBootLoader();
  if(document.body.classList.contains('chat-next-active')){
    toast(lfT('管理页面加载失败，刷新可重试','Platform pages failed to load. Reload to retry.'));
  }else{
    document.body.innerHTML=`<pre style="padding:30px">启动失败：${escapeHTML(error.message)}</pre>`;
  }
  return false;
});
