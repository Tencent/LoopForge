(() => {
 const content=document.getElementById('content');
 const escape=s=>String(s||'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
 // The draft ID travels in the fragment; chat clients may append punctuation.
 const pick=v=>(String(v||'').toLowerCase().match(/[a-f0-9]{32}/)||[''])[0];
 const linked=pick(new URLSearchParams(location.hash.slice(1)).get('draft'));
 const id=linked||sessionStorage.getItem('botApproveDraft')||'';
 if(linked){sessionStorage.setItem('botApproveDraft',linked);history.replaceState(null,'',location.pathname);}
 async function request(path,method,body){const response=await fetch(path,{method:method||'GET',headers:method?{'Content-Type':'application/json'}:{},body:method?JSON.stringify(body||{}):undefined,credentials:'same-origin',cache:'no-store'});const data=await response.json().catch(()=>({}));if(!response.ok&&!data.draft)throw new Error(data.error||'请求未完成');return response.ok?data:Object.assign(data.draft,{notice:data.error});}
 function failure(error){content.innerHTML=`<p class="error">${escape(error.message)}</p><p>请回到聊天中重新发起请求。</p>`;}
 const labels={pending:'等待确认',executing:'执行中',executed:'已执行',failed:'部分或全部未完成',needs_review:'执行中断，待核对',expired:'已过期',cancelled:'已取消'};
 // Operation and result lines arrive as a fixed action or outcome label
 // followed by free-form text (internal/httpapi/bot_drafts.go). English mode
 // translates only those labels; the rest, including any notes the server
 // appended, is shown exactly as supplied because a title can contain the
 // same wording. Chinese mode prints the line unchanged.
 const english=()=>typeof window.lfLang==='function'&&window.lfLang()==='en';
 const copy=(zh,en)=>typeof window.lfT==='function'?window.lfT(zh,en):zh;
 const asTyped=s=>`<span data-i18n-skip>${escape(s)}</span>`;
 const VERBS={保存:'Save',删除:'Delete',派发:'Dispatch',启动:'Start',取消:'Cancel',退回:'Send back',运行:'Run',恢复:'Restore',通过:'Approve',重试:'Retry',暂停:'Pause',继续:'Resume',重新打开:'Reopen',发布:'Publish',复制:'Copy'};
 const RESOURCES={需求:'requirement',LOOP:'LOOP',角色:'role',项目:'project',规则:'rule',技能:'skill',定时任务:'scheduled task',运行:'run','AI 助手任务':'AI assistant task',沙箱:'sandbox',Dockerfile:'Dockerfile',环境安装脚本:'install script',业务领域:'business domain',仓库:'repository'};
 const OUTCOMES={已完成:'Done',未完成:'Not finished',未执行:'Not run',未启动:'Not started',已启动:'Started'};
 function actionLabel(label){
  for(const [zh,en] of Object.entries(VERBS)){
   const resource=label.startsWith(zh)&&RESOURCES[label.slice(zh.length)];
   if(resource)return `${en} ${resource}`;
  }
  return '';
 }
 function operationHTML(line){
  const whole=actionLabel(String(line));
  if(whole)return escape(whole);
  const i=String(line).indexOf('：'),label=i<0?'':actionLabel(line.slice(0,i));
  return label?`${escape(label)}: ${asTyped(line.slice(i+1))}`:asTyped(line);
 }
 function resultHTML(line){
  const m=String(line).match(/^(已完成|未完成|未执行|未启动|已启动)：([\s\S]*)$/);
  if(!m)return asTyped(line);
  return `${OUTCOMES[m[1]]}: ${m[1]==='已启动'||m[1]==='未启动'?asTyped(m[2]):operationHTML(m[2])}`;
 }
 function meta(d){const when=d.status==='pending'?new Date(d.expiresAt).toLocaleString():'';const rows=[['机器人',d.botName,true],['项目',d.projectName,true],['状态',labels[d.status]||d.status,false],['有效期至',when,false]].filter(([,v])=>v);return `<dl>${rows.map(([k,v,skip])=>`<dt>${escape(k)}</dt><dd${skip?' data-i18n-skip':''}>${escape(v)}</dd>`).join('')}</dl>`;}
 function render(d){
  const ops=`<ol>${(d.operations||[]).map(o=>{const line=String(o).replace(/^\d+\.\s*/,'');return english()?`<li>${operationHTML(line)}</li>`:`<li>${escape(line)}</li>`;}).join('')}</ol>`;
  const results=d.results?.length?`<p>执行结果</p><ol>${d.results.map(r=>`<li class="${/^已(完成|启动)/.test(r)?'ok':'error'}">${english()?resultHTML(r):escape(r)}</li>`).join('')}</ol>`:'';
  const notice=d.notice?`<p class="error">${escape(d.notice)}</p>`:d.reason?`<p class="${d.status==='needs_review'?'error':''}">${escape(d.reason)}</p>`:'';
  if(d.status==='pending'){
   // New requirements: pick the LOOP and whether to start it right away.
   // The first option is the project default (empty value), like the
   // requirement form on the platform.
   const options=i=>`<option value="" ${i.workflowId?'':'selected'} data-i18n-skip>${copy(`项目默认 LOOP（${escape(i.defaultWorkflowName||'按来源默认')}）`,`Project default LOOP (${escape(i.defaultWorkflowName||'Source default')})`)}</option>`+(d.workflows||[]).map(w=>`<option value="${escape(w.id)}" ${w.id===i.workflowId?'selected':''} data-i18n-skip>${escape(w.name)}</option>`).join('');
   // The repositories: any of the project's, like the requirement form on
   // the platform; none checked keeps the project default repository.
   const repos=d.repositories||[];
   const picked=i=>i.repositoryIds||(i.repositoryId?[i.repositoryId]:[]);
   const repoDefault=i=>i.defaultRepositoryName?`<small data-i18n-skip>${copy(`都不选时使用项目默认仓库（${escape(i.defaultRepositoryName)}）`,`Leave all unchecked to use the project default repository (${escape(i.defaultRepositoryName)})`)}</small>`:'<small>都不选时不绑定仓库（项目未设默认仓库）</small>';
   const repoField=i=>repos.length?`<fieldset class="repos"><legend>仓库（可多选）</legend>${repos.map(r=>`<label><input type="checkbox" class="repo" value="${escape(r.id)}" ${picked(i).includes(r.id)?'checked':''}> <span data-i18n-skip>${escape(r.name)}</span></label>`).join('')}${repoDefault(i)}</fieldset>`:'';
   const sops=(d.newIssues||[]).length?`<p>${copy(`新需求使用的${repos.length?'仓库和 ':''}LOOP`,`${repos.length?'Repositories and ':''}LOOP for new requirements`)}</p>${d.newIssues.map(i=>`<div class="sop" data-index="${i.index}"><strong data-i18n-skip>${escape(i.title)}</strong>${repoField(i)}<label>LOOP<br><select class="wf">${options(i)}</select></label><label><input type="checkbox" class="start"> 创建后立即启动这个 LOOP</label></div>`).join('')}`:'';
   content.innerHTML=`${meta(d)}<p>Bot 将使用你的平台账号和项目权限执行以下操作：</p>${ops}${sops}${notice}<p><button id="confirm">确认执行</button> <button class="secondary" id="cancel">取消</button></p><small>每个确认链接只能执行一次；重复点击不会重复执行。</small>`;
   const choice=el=>{const c={index:Number(el.dataset.index),workflowId:el.querySelector('select.wf').value,start:el.querySelector('input.start').checked};if(el.querySelector('fieldset.repos'))c.repositoryIds=[...el.querySelectorAll('input.repo:checked')].map(x=>x.value);return c;};
   document.getElementById('confirm').onclick=()=>act('confirm',{choices:[...content.querySelectorAll('.sop')].map(choice)});
   document.getElementById('cancel').onclick=()=>act('cancel');
   return;
  }
  content.innerHTML=`${meta(d)}${ops}${notice}${results}${d.status==='executing'?'<small>正在执行，页面会自动刷新…</small>':''}<p><a class="button" href="/#/dashboard">返回平台</a></p>`;
  if(d.status==='executing')setTimeout(()=>load().catch(failure),2500);
 }
 async function act(kind,body){content.querySelectorAll('button').forEach(b=>b.disabled=true);try{render(await request(`/api/bot-drafts/${id}/${kind}`,'POST',body))}catch(error){failure(error)}}
 async function load(){render(await request(`/api/bot-drafts/${id}`))}
 async function start(){
  if(!/^[a-f0-9]{32}$/.test(id))throw new Error('确认链接无效');
  const auth=await request('/api/auth/current?return_url='+encodeURIComponent(location.origin+location.pathname));
  if(!auth.user||auth.user.isGuest){
   content.innerHTML='<p>请登录与聊天账号绑定的平台账号后确认。</p><button id="login">登录平台</button>';
   document.getElementById('login').onclick=()=>{if(auth.loginUrl)location.href=auth.loginUrl;else failure(new Error('登录入口不可用'));};
   return;
  }
  await load();
 }
 start().catch(failure);
})();
