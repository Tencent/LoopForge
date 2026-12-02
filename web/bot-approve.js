(() => {
 const content=document.getElementById('content');
 let english=false;
 try{english=localStorage.getItem('loopforge.lang')==='en';}catch{/* Keep the Chinese default if storage is unavailable. */}
 const t=(zh,en)=>english?en:zh;
 document.documentElement.lang=english?'en':'zh-CN';
 document.title=t('确认 Bot 操作 · LoopForge','Confirm bot actions · LoopForge');
 document.getElementById('page-label').textContent=t('LoopForge · 聊天操作确认','LoopForge · Chat action confirmation');
 document.querySelector('h1').textContent=t('确认 Bot 将要执行的操作','Confirm the bot’s actions');
 content.querySelector('p').textContent=t('正在检查登录状态…','Checking sign-in status…');
 const escape=s=>String(s||'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
 // The draft ID travels in the fragment; chat clients may append punctuation.
 const pick=v=>(String(v||'').toLowerCase().match(/[a-f0-9]{32}/)||[''])[0];
 const linked=pick(new URLSearchParams(location.hash.slice(1)).get('draft'));
 const id=linked||sessionStorage.getItem('botApproveDraft')||'';
 if(linked){sessionStorage.setItem('botApproveDraft',linked);history.replaceState(null,'',location.pathname);}
 async function request(path,method,body){const response=await fetch(path,{method:method||'GET',headers:method?{'Content-Type':'application/json'}:{},body:method?JSON.stringify(body||{}):undefined,credentials:'same-origin',cache:'no-store'});const data=await response.json().catch(()=>({}));if(!response.ok&&!data.draft)throw new Error(data.error||t('请求未完成','Request failed'));return response.ok?data:Object.assign(data.draft,{notice:data.error});}
 function failure(error){content.innerHTML=`<p class="error">${escape(error.message)}</p><p>${t('请回到聊天中重新发起请求。','Return to the chat and submit your request again.')}</p>`;}
 const labels={pending:t('等待确认','Awaiting confirmation'),executing:t('执行中','Running'),executed:t('已执行','Executed'),failed:t('部分或全部未完成','Partially or entirely incomplete'),needs_review:t('执行中断，待核对','Interrupted; review required'),expired:t('已过期','Expired'),cancelled:t('已取消','Cancelled')};
 function meta(d){const rows=[[t('机器人','Bot'),d.botName],[t('项目','Project'),d.projectName],[t('状态','Status'),labels[d.status]||d.status],[t('有效期至','Expires'),d.status==='pending'?new Date(d.expiresAt).toLocaleString():'']].filter(([,v])=>v);return `<dl>${rows.map(([k,v])=>`<dt>${escape(k)}</dt><dd>${escape(v)}</dd>`).join('')}</dl>`;}
 function render(d){
  const ops=`<ol>${(d.operations||[]).map(o=>`<li>${escape(String(o).replace(/^\d+\.\s*/,''))}</li>`).join('')}</ol>`;
  const results=d.results?.length?`<p>${t('执行结果','Results')}</p><ol>${d.results.map(r=>`<li class="${/^已(完成|启动)/.test(r)?'ok':'error'}">${escape(r)}</li>`).join('')}</ol>`:'';
  const notice=d.notice?`<p class="error">${escape(d.notice)}</p>`:d.reason?`<p class="${d.status==='needs_review'?'error':''}">${escape(d.reason)}</p>`:'';
  if(d.status==='pending'){
   // New requirements: pick the LOOP and whether to start it right away.
   // The first option is the project default (empty value), like the
   // requirement form on the platform.
   const options=i=>`<option value="" ${i.workflowId?'':'selected'}>${t('项目默认 LOOP（','Project default LOOP (')}${escape(i.defaultWorkflowName||t('按来源默认','default for source'))}${t('）',')')}</option>`+(d.workflows||[]).map(w=>`<option value="${escape(w.id)}" ${w.id===i.workflowId?'selected':''}>${escape(w.name)}</option>`).join('');
   // The repository: the project default first (empty value), then the
   // project's repositories. Shown when the project has any.
   const repos=d.repositories||[];
   const repoOptions=i=>`<option value="" ${i.repositoryId?'':'selected'}>${i.defaultRepositoryName?`${t('项目默认仓库（','Project default repository (')}${escape(i.defaultRepositoryName)}${t('）',')')}`:t('不绑定仓库（项目未设默认仓库）','No repository (project has no default)')}</option>`+repos.map(r=>`<option value="${escape(r.id)}" ${r.id===i.repositoryId?'selected':''}>${escape(r.name)}</option>`).join('');
   const repoField=i=>repos.length?`<label>${t('仓库','Repository')}<br><select class="repo">${repoOptions(i)}</select></label>`:'';
   const sops=(d.newIssues||[]).length?`<p>${repos.length?t('新需求使用的仓库和 LOOP','Repositories and LOOPs for new requirements'):t('新需求使用的LOOP','LOOPs for new requirements')}</p>${d.newIssues.map(i=>`<div class="sop" data-index="${i.index}"><strong>${escape(i.title)}</strong>${repoField(i)}<label>LOOP<br><select class="wf">${options(i)}</select></label><label><input type="checkbox"> ${t('创建后立即启动这个 LOOP','Start this LOOP immediately after creation')}</label></div>`).join('')}`:'';
   content.innerHTML=`${meta(d)}<p>${t('Bot 将使用你的平台账号和项目权限执行以下操作：','The bot will use your platform account and project permissions to perform these actions:')}</p>${ops}${sops}${notice}<p><button id="confirm">${t('确认执行','Confirm actions')}</button> <button class="secondary" id="cancel">${t('取消','Cancel')}</button></p><small>${t('每个确认链接只能执行一次；重复点击不会重复执行。','Each confirmation link can only be executed once; repeated clicks will not run it again.')}</small>`;
   const choice=el=>{const c={index:Number(el.dataset.index),workflowId:el.querySelector('select.wf').value,start:el.querySelector('input[type=checkbox]').checked};const repo=el.querySelector('select.repo');if(repo)c.repositoryId=repo.value;return c;};
   document.getElementById('confirm').onclick=()=>act('confirm',{choices:[...content.querySelectorAll('.sop')].map(choice)});
   document.getElementById('cancel').onclick=()=>act('cancel');
   return;
  }
  content.innerHTML=`${meta(d)}${ops}${notice}${results}${d.status==='executing'?`<small>${t('正在执行，页面会自动刷新…','Running; this page will refresh automatically…')}</small>`:''}<p><a class="button" href="/#/dashboard">${t('返回平台','Back to platform')}</a></p>`;
  if(d.status==='executing')setTimeout(()=>load().catch(failure),2500);
 }
 async function act(kind,body){content.querySelectorAll('button').forEach(b=>b.disabled=true);try{render(await request(`/api/bot-drafts/${id}/${kind}`,'POST',body))}catch(error){failure(error)}}
 async function load(){render(await request(`/api/bot-drafts/${id}`))}
 async function start(){
  if(!/^[a-f0-9]{32}$/.test(id))throw new Error(t('确认链接无效','Invalid confirmation link'));
  const auth=await request('/api/auth/current?return_url='+encodeURIComponent(location.origin+location.pathname));
  if(!auth.user||auth.user.isGuest){
   content.innerHTML=`<p>${t('请登录与聊天账号绑定的平台账号后确认。','Sign in to the platform account linked to the chat account before confirming.')}</p><button id="login">${t('登录平台','Sign in')}</button>`;
   document.getElementById('login').onclick=()=>{if(auth.loginUrl)location.href=auth.loginUrl;else failure(new Error(t('登录入口不可用','Sign-in is unavailable')));};
   return;
  }
  await load();
 }
 start().catch(failure);
})();
