(() => {
 const content=document.getElementById('content');
 const t=(zh,en,vi)=>window.lfT?.(zh,en,vi)??zh;
 const escape=s=>String(s||'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
 // The draft ID travels in the fragment; chat clients may append punctuation.
 const pick=v=>(String(v||'').toLowerCase().match(/[a-f0-9]{32}/)||[''])[0];
 const linked=pick(new URLSearchParams(location.hash.slice(1)).get('draft'));
 const id=linked||sessionStorage.getItem('botApproveDraft')||'';
 if(linked){sessionStorage.setItem('botApproveDraft',linked);history.replaceState(null,'',location.pathname);}
 async function request(path,method,body){const response=await fetch(path,{method:method||'GET',headers:method?{'Content-Type':'application/json'}:{},body:method?JSON.stringify(body||{}):undefined,credentials:'same-origin',cache:'no-store'});const data=await response.json().catch(()=>({}));if(!response.ok&&!data.draft)throw new Error(data.error||t('请求未完成','Request not completed','Yêu cầu chưa hoàn tất'));return response.ok?data:Object.assign(data.draft,{notice:data.error});}
 function failure(error){content.innerHTML=`<p class="error" data-i18n-skip>${escape(error.message)}</p><p>${escape(t('请回到聊天中重新发起请求。','Return to the chat and submit the request again.','Quay lại hội thoại và gửi lại yêu cầu.'))}</p>`;}
 const labels={pending:t('等待确认','Awaiting confirmation','Chờ xác nhận'),executing:t('执行中','Executing','Đang thực thi'),executed:t('已执行','Executed','Đã thực thi'),failed:t('部分或全部未完成','Partially or entirely incomplete','Chưa hoàn tất một phần hoặc toàn bộ'),needs_review:t('执行中断，待核对','Interrupted; review needed','Đã gián đoạn, chờ rà soát'),expired:t('已过期','Expired','Đã hết hạn'),cancelled:t('已取消','Cancelled','Đã hủy')};
 // Operation and result lines arrive as a fixed action or outcome label
 // followed by free-form text (internal/httpapi/bot_drafts.go). English and
 // Vietnamese translate only fixed labels; the rest, including server notes,
 // remains exactly as supplied because user titles can contain the same words.
 // Chinese mode prints the line unchanged.
 const english=()=>typeof window.lfLang==='function'&&window.lfLang()==='en';
 const vietnamese=()=>typeof window.lfLang==='function'&&window.lfLang()==='vi';
 const translated=()=>english()||vietnamese();
 const fixed=pair=>vietnamese()?pair[1]:pair[0];
 const asTyped=s=>`<span data-i18n-skip>${escape(s)}</span>`;
 // Each pair is a fixed backend label [English, Vietnamese]; never translate
 // free-form operation notes, project names or user-entered descriptions.
 const VERBS={保存:['Save','Lưu'],删除:['Delete','Xóa'],派发:['Dispatch','Giao việc'],启动:['Start','Khởi động'],取消:['Cancel','Hủy'],退回:['Send back','Trả lại'],运行:['Run','Chạy'],恢复:['Restore','Khôi phục'],通过:['Approve','Phê duyệt'],重试:['Retry','Thử lại'],暂停:['Pause','Tạm dừng'],继续:['Resume','Tiếp tục'],重新打开:['Reopen','Mở lại'],发布:['Publish','Xuất bản'],复制:['Copy','Sao chép']};
 const RESOURCES={需求:['requirement','yêu cầu'],LOOP:['LOOP','LOOP'],角色:['role','vai trò'],项目:['project','dự án'],规则:['rule','quy tắc'],技能:['skill','kỹ năng'],定时任务:['scheduled task','tác vụ định kỳ'],运行:['run','lượt chạy'],'AI 助手任务':['AI assistant task','tác vụ trợ lý AI'],沙箱:['sandbox','sandbox'],Dockerfile:['Dockerfile','Dockerfile'],环境安装脚本:['install script','tập lệnh cài đặt môi trường'],业务领域:['business domain','lĩnh vực nghiệp vụ'],仓库:['repository','repo']};
 const OUTCOMES={已完成:['Done','Đã hoàn tất'],未完成:['Not finished','Chưa hoàn tất'],未执行:['Not run','Chưa thực hiện'],未启动:['Not started','Chưa khởi động'],已启动:['Started','Đã khởi động']};
 function actionLabel(label){
  for(const [zh,verb] of Object.entries(VERBS)){
   const resource=label.startsWith(zh)&&RESOURCES[label.slice(zh.length)];
   if(resource)return `${fixed(verb)} ${fixed(resource)}`;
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
  return `${fixed(OUTCOMES[m[1]])}: ${m[1]==='已启动'||m[1]==='未启动'?asTyped(m[2]):operationHTML(m[2])}`;
 }
 function meta(d){const rows=[[t('机器人','Bot','Bot'),d.botName],[t('项目','Project','Dự án'),d.projectName],[t('状态','Status','Trạng thái'),labels[d.status]||d.status],[t('有效期至','Valid until','Có hiệu lực đến'),d.status==='pending'?new Date(d.expiresAt).toLocaleString():'']].filter(([,v])=>v);return `<dl>${rows.map(([k,v])=>`<dt>${escape(k)}</dt><dd data-i18n-skip>${escape(v)}</dd>`).join('')}</dl>`;}
 function render(d){
  const ops=`<ol>${(d.operations||[]).map(o=>{const line=String(o).replace(/^\d+\.\s*/,'');return translated()?`<li>${operationHTML(line)}</li>`:`<li data-i18n-skip>${escape(line)}</li>`;}).join('')}</ol>`;
  const results=d.results?.length?`<p>${escape(t('执行结果','Execution results','Kết quả thực thi'))}</p><ol>${d.results.map(r=>`<li${translated()?'':' data-i18n-skip'} class="${/^已(完成|启动)/.test(r)?'ok':'error'}">${translated()?resultHTML(r):escape(r)}</li>`).join('')}</ol>`:'';
  const notice=d.notice?`<p class="error" data-i18n-skip>${escape(d.notice)}</p>`:d.reason?`<p class="${d.status==='needs_review'?'error':''}" data-i18n-skip>${escape(d.reason)}</p>`:'';
  if(d.status==='pending'){
   // New requirements: pick the LOOP and whether to start it right away.
   // The first option is the project default (empty value), like the
   // requirement form on the platform.
   const options=i=>`<option data-i18n-skip value="" ${i.workflowId?'':'selected'}>${escape(t(`项目默认 LOOP（${i.defaultWorkflowName||'按来源默认'}）`, `Project default LOOP (${i.defaultWorkflowName||'source default'})`, `LOOP mặc định của dự án (${i.defaultWorkflowName||'mặc định theo nguồn'})`))}</option>`+(d.workflows||[]).map(w=>`<option data-i18n-skip value="${escape(w.id)}" ${w.id===i.workflowId?'selected':''}>${escape(w.name)}</option>`).join('');
   // The repository: the project default first (empty value), then the
   // project's repositories. Shown when the project has any.
   const repos=d.repositories||[];
   const repoOptions=i=>`<option data-i18n-skip value="" ${i.repositoryId?'':'selected'}>${escape(i.defaultRepositoryName?t(`项目默认仓库（${i.defaultRepositoryName}）`, `Project default repository (${i.defaultRepositoryName})`, `Repo mặc định của dự án (${i.defaultRepositoryName})`):t('不绑定仓库（项目未设默认仓库）','No repository (project has no default)','Không liên kết repo (dự án chưa đặt repo mặc định)'))}</option>`+repos.map(r=>`<option data-i18n-skip value="${escape(r.id)}" ${r.id===i.repositoryId?'selected':''}>${escape(r.name)}</option>`).join('');
   const repoField=i=>repos.length?`<label>${escape(t('仓库','Repository','Repo'))}<br><select class="repo">${repoOptions(i)}</select></label>`:'';
   const sops=(d.newIssues||[]).length?`<p>${escape(repos.length?t('新需求使用的仓库和 LOOP','Repository and LOOP for new requests','Repo và LOOP của yêu cầu mới'):t('新需求使用的LOOP','LOOP for new requests','LOOP của yêu cầu mới'))}</p>${d.newIssues.map(i=>`<div class="sop" data-index="${i.index}"><strong data-i18n-skip>${escape(i.title)}</strong>${repoField(i)}<label>LOOP<br><select class="wf">${options(i)}</select></label><label><input type="checkbox"> ${escape(t('创建后立即启动这个 LOOP','Start this LOOP immediately after creation','Khởi động LOOP ngay sau khi tạo'))}</label></div>`).join('')}`:'';
   content.innerHTML=`${meta(d)}<p>${escape(t('Bot 将使用你的平台账号和项目权限执行以下操作：','The Bot will perform the following using your platform account and project permissions:','Bot sẽ thực hiện các thao tác sau bằng tài khoản nền tảng và quyền dự án của bạn:'))}</p>${ops}${sops}${notice}<p><button id="confirm">${escape(t('确认执行','Confirm execution','Xác nhận thực thi'))}</button> <button class="secondary" id="cancel">${escape(t('取消','Cancel','Hủy'))}</button></p><small>${escape(t('每个确认链接只能执行一次；重复点击不会重复执行。','Each confirmation link can execute only once; repeated clicks will not execute again.','Mỗi liên kết xác nhận chỉ thực thi một lần; bấm lại không thực thi lần nữa.'))}</small>`;
   const choice=el=>{const c={index:Number(el.dataset.index),workflowId:el.querySelector('select.wf').value,start:el.querySelector('input[type=checkbox]').checked};const repo=el.querySelector('select.repo');if(repo)c.repositoryId=repo.value;return c;};
   document.getElementById('confirm').onclick=()=>act('confirm',{choices:[...content.querySelectorAll('.sop')].map(choice)});
   document.getElementById('cancel').onclick=()=>act('cancel');
   return;
  }
  content.innerHTML=`${meta(d)}${ops}${notice}${results}${d.status==='executing'?`<small>${escape(t('正在执行，页面会自动刷新…','Executing; page refreshes automatically…','Đang thực thi; trang sẽ tự làm mới…'))}</small>`:''}<p><a class="button" href="/#/dashboard">${escape(t('返回平台','Return to platform','Quay lại nền tảng'))}</a></p>`;
  if(d.status==='executing')setTimeout(()=>load().catch(failure),2500);
 }
 async function act(kind,body){content.querySelectorAll('button').forEach(b=>b.disabled=true);try{render(await request(`/api/bot-drafts/${id}/${kind}`,'POST',body))}catch(error){failure(error)}}
 async function load(){render(await request(`/api/bot-drafts/${id}`))}
 async function start(){
  if(!/^[a-f0-9]{32}$/.test(id))throw new Error(t('确认链接无效','Invalid confirmation link','Liên kết xác nhận không hợp lệ'));
  const auth=await request('/api/auth/current?return_url='+encodeURIComponent(location.origin+location.pathname));
  if(!auth.user||auth.user.isGuest){
   content.innerHTML=`<p>${escape(t('请登录与聊天账号绑定的平台账号后确认。','Sign in using the platform account linked to your chat account before confirming.','Đăng nhập tài khoản nền tảng đã liên kết với tài khoản hội thoại trước khi xác nhận.'))}</p><button id="login">${escape(t('登录平台','Sign in to platform','Đăng nhập nền tảng'))}</button>`;
   document.getElementById('login').onclick=()=>{if(auth.loginUrl)location.href=auth.loginUrl;else failure(new Error(t('登录入口不可用','Sign-in unavailable','Không thể truy cập trang đăng nhập')));};
   return;
  }
  await load();
 }
 start().catch(failure);
})();
