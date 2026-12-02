// 我的账号：每个 GitHub 仓库使用哪一个自己的 GitHub 账号。
// 选择只属于当前登录用户：列表与选择都来自本人的个人接口，不写入 state，
// 每次打开对话框都重新读取，避免把别人的选择或过期数据带进界面。
const REPO_ACCOUNT_HOST='github.com';
const REPO_ACCOUNT_FOLLOW='';

// repoAccountPath 按契约把平台仓库换算成小写 owner/repo，非 github.com 仓库返回空串。
function repoAccountPath(repo){
  if(!repo||repo.provider!=='github')return '';
  const ref=String(repo.gongfengProjectId||'');
  if(!ref.startsWith('github:'))return '';
  return ref.slice(7).toLowerCase();
}

// repoAccountSelections 是最近一次服务端确认过的本人选择（repoPath → 记录）。
// 只用于保存后核对本地缓存，界面永远以 GET 结果为准。
const repoAccountSelections=new Map();
function repoAccountSelection(repoPath){
  return repoAccountSelections.get(String(repoPath||'').toLowerCase())||null;
}
function storeRepoAccountSelections(rows){
  repoAccountSelections.clear();
  for(const row of rows||[]){
    const path=String(row?.repoPath||'').toLowerCase();
    if(path&&String(row.host||'')===REPO_ACCOUNT_HOST)repoAccountSelections.set(path,row);
  }
}

// 删除账号后重新读取已打开的选择列表，由 git-http-credentials.js 调用。
let repoAccountReloader=null;
function repoAccountReload(){if(typeof repoAccountReloader==='function')repoAccountReloader()}

function openRepoAccountDialog(repo,options={}){
  const user=state.currentUser;
  if(!user?.id||user.isGuest)return;
  const previous=$('#repoAccountDialog');
  if(previous?.open)return;
  const repositoryId=String(repo?.id||'');
  if(!repositoryId)return;
  const repoPath=repoAccountPath(repo)||String(options.repoPath||'').toLowerCase();
  const endpoint=`/api/users/${encodeURIComponent(user.id)}/git-repository-accounts`;
  const credentialsEndpoint=`/api/users/${encodeURIComponent(user.id)}/git-http-credentials`;
  const opener=document.activeElement;
  let accounts=[];
  let selected=REPO_ACCOUNT_FOLLOW;
  let loadState='loading';
  let loadError='';
  let saveError=null;
  let busy=false;
  let oauthOpen=false;

  const dialog=document.createElement('dialog');
  dialog.id='repoAccountDialog';
  dialog.className='git-ssh-dialog';
  dialog.setAttribute('aria-labelledby','repoAccountTitle');
  dialog.innerHTML=`
    <header class="git-ssh-dialog-head">
      <h2 id="repoAccountTitle">我的账号</h2>
      <button type="button" class="credential-btn ghost icon" data-repo-account-close aria-label="关闭">${credentialGlyph('close',16)}</button>
    </header>
    <p class="git-ssh-description">选择执行这个仓库的 GitHub 操作时使用的账号。只影响你本人，其他成员各自选择自己的账号。</p>
    <p class="git-ssh-status" data-repo-account-repo></p>
    <div class="git-ssh-key-list" data-repo-account-options role="radiogroup" aria-label="我的账号"></div>
    <p class="git-ssh-status" data-repo-account-error role="status" hidden></p>
    <div class="git-ssh-form-actions" data-repo-account-actions hidden></div>
    <div class="github-connect" data-repo-account-oauth hidden></div>
    <footer class="git-ssh-form-actions">
      <button type="button" class="credential-btn secondary" data-repo-account-cancel>取消</button>
      <button type="button" class="credential-btn primary" data-repo-account-save disabled>保存</button>
    </footer>`;
  const optionsHost=dialog.querySelector('[data-repo-account-options]');
  const repoLine=dialog.querySelector('[data-repo-account-repo]');
  const errorLine=dialog.querySelector('[data-repo-account-error]');
  const actionHost=dialog.querySelector('[data-repo-account-actions]');
  const oauthHost=dialog.querySelector('[data-repo-account-oauth]');
  const saveButton=dialog.querySelector('[data-repo-account-save]');
  const ready=()=>loadState==='ready'&&!busy;

  // 打开旧服务端（没有该路由）时只能提示刷新，不能假装保存成功。
  const unavailable=error=>Number(error?.status)===404&&!error?.code;

  function followLabel(){
    const active=accounts.find(item=>item.active);
    return active?.name?`跟随当前账号（${active.name}）`:'跟随当前账号';
  }

  function accountName(id){
    return accounts.find(item=>item.id===id)?.name||'';
  }

  function paint(){
    dialog.toggleAttribute('aria-busy',busy);
    repoLine.textContent=repoPath?`仓库 ${repoPath}`:'本期只支持为 GitHub 仓库指定账号';
    const locked=!ready();
    optionsHost.innerHTML=[
      `<label class="git-ssh-key-row"><input type="radio" name="repoAccount" value="${REPO_ACCOUNT_FOLLOW}"${selected===REPO_ACCOUNT_FOLLOW?' checked':''}${locked?' disabled':''}><span class="git-ssh-key-summary"><b>${escapeHTML(followLabel())}</b><small>按你在个人配置中设为当前的 GitHub 账号执行</small></span></label>`,
      ...accounts.map(item=>`<label class="git-ssh-key-row"><input type="radio" name="repoAccount" value="${escapeHTML(item.id)}"${selected===item.id?' checked':''}${locked?' disabled':''}><span class="git-ssh-key-summary"><b>${escapeHTML(item.name||item.id)}</b><small>${escapeHTML(String(item.host||REPO_ACCOUNT_HOST))}${item.active?' · 当前账号':''}</small></span></label>`),
    ].join('');
    const message=saveError?.message||loadError||'';
    errorLine.textContent=message;
    errorLine.classList.toggle('is-error',!!message);
    errorLine.hidden=!message;
    const actions=[];
    const action=(label,handler)=>{
      const button=document.createElement('button');
      button.type='button';button.className='credential-btn ghost';button.textContent=label;button.onclick=handler;
      actions.push(button);
    };
    if(loadState==='error')action('重试',()=>load());
    else if(saveError?.code==='expired'&&!oauthOpen)action('重新连接',()=>reconnect(saveError.authKind));
    else if(saveError?.code==='unreachable')action('重试',()=>save());
    actionHost.replaceChildren(...actions);
    actionHost.hidden=!actions.length;
    if(!repoPath)saveButton.hidden=true;
    saveButton.disabled=!ready();
  }

  function credentialById(id){return accounts.find(item=>item.id===id)||null}

  // 账号过期时优先走 GitHub 授权；非 OAuth 账号打开令牌编辑表单。
  function reconnect(authKind){
    const credential=credentialById(selected);
    const kind=String(authKind||credential?.authKind||'token');
    if(kind==='oauth'&&typeof githubConnectHTML==='function'&&typeof startGitHubConnect==='function'){
      return startOAuthReconnect();
    }
    if(typeof openGitHTTPCredentials==='function')return openGitHTTPCredentials({id:selected});
    return undefined;
  }

  function startOAuthReconnect(){
    oauthOpen=true;
    oauthHost.hidden=false;
    oauthHost.innerHTML=githubConnectHTML();
    const host=oauthHost.querySelector('[data-github-connect]');
    if(!host)return;
    hydrateGitHubConnections(host).then(()=>startGitHubConnect(host)).catch(()=>{});
    paint();
  }

  async function load({keepSelection=false}={}){
    loadState='loading';loadError='';busy=false;
    paint();
    // 两个接口独立失败：选择读不到时仍然展示本人的账号列表，只是禁用并给出重试。
    const [rowsResult,credentialsResult]=await Promise.allSettled([
      api(endpoint,{silent:true}),
      api(credentialsEndpoint,{silent:true}),
    ]);
    if(!dialog.open)return;
    if(credentialsResult.status==='fulfilled')
      accounts=(Array.isArray(credentialsResult.value)?credentialsResult.value:[]).filter(item=>String(item?.host||'')===REPO_ACCOUNT_HOST);
    const failure=rowsResult.status==='rejected'?rowsResult.reason
      :credentialsResult.status==='rejected'?credentialsResult.reason:null;
    if(failure){
      loadState='error';
      loadError=unavailable(failure)?'暂不可用，请刷新页面':(failure.message||'读取失败');
      return paint();
    }
    const list=Array.isArray(rowsResult.value)?rowsResult.value:[];
    storeRepoAccountSelections(list);
    const record=list.find(row=>String(row?.host||'')===REPO_ACCOUNT_HOST&&String(row?.repoPath||'').toLowerCase()===repoPath);
    if(keepSelection&&accounts.some(item=>item.id===selected))selected=selected;
    else if(record&&accounts.some(item=>item.id===record.credentialId))selected=record.credentialId;
    else selected=REPO_ACCOUNT_FOLLOW;
    loadState='ready';
    paint();
  }

  async function save(){
    if(!ready())return;
    busy=true;saveError=null;
    paint();
    try{
      const result=await api(endpoint,{method:'PUT',silent:true,body:JSON.stringify({repositoryId,credentialId:selected})});
      const selection=result?.selection||null;
      if(selection)repoAccountSelections.set(String(selection.repoPath||repoPath).toLowerCase(),selection);
      else repoAccountSelections.delete(repoPath);
      busy=false;
      dialog.close();
      const warning=String(result?.warning||'');
      toast(warning||'已保存',warning?'warn':'ok');
      return;
    }catch(error){
      busy=false;
      const code=String(error?.code||'');
      saveError={
        message:unavailable(error)?'暂不可用，请刷新页面':(error.message||'保存失败'),
        code,
        authKind:String(credentialById(selected)?.authKind||'token'),
      };
      // 仓库已不在当前项目里：刷新项目仓库列表；账号已被删除：重新读取账号列表。
      if(code==='repository_not_found'&&typeof refreshProjectAdminRepos==='function')refreshProjectAdminRepos(repositoryId);
      paint();
      if(code==='account_not_found')await load({keepSelection:true});
    }
  }

  dialog.addEventListener('change',event=>{
    const input=event.target.closest?.('input[name="repoAccount"]');
    if(!input)return;
    selected=input.value||REPO_ACCOUNT_FOLLOW;
    saveError=null;
    paint();
  });
  dialog.addEventListener('click',event=>{
    const button=event.target.closest?.('button');
    if(!button)return;
    const action=button.dataset;
    if('repoAccountClose' in action||'repoAccountCancel' in action)return dialog.close();
    if('repoAccountSave' in action){event.preventDefault();return save()}
    return undefined;
  });
  dialog.addEventListener('keydown',event=>{
    if(event.key==='Escape'||event.metaKey||event.ctrlKey)event.stopPropagation();
  });
  dialog.addEventListener('cancel',event=>{if(busy)event.preventDefault()});
  dialog.addEventListener('close',()=>{
    repoAccountReloader=null;
    dialog.remove();
    (opener?.isConnected?opener:null)?.focus?.({preventScroll:true});
  });
  document.body.append(dialog);
  dialog.showModal();
  hydrateCredentialIcons(dialog);
  repoAccountReloader=()=>load({keepSelection:true});
  return load();
}

// 删除账号会清掉相关仓库的选择，打开着的对话框要重新读取。
document.addEventListener('agentflow-repo-account-changed',()=>repoAccountReload());
