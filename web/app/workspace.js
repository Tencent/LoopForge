// The shell owns navigation, drafts and permissions. React receives a snapshot
// plus a narrow set of actions and never reads or mutates shell state.
const workspacePage = (() => {
  let active, epoch = 0;
  function dispose() {
    epoch++;
    active?.dispose();
    active = undefined;
  }
  function snapshot(page) {
    const projects = (state.data.projects || []).filter(p=>!p.restricted);
    const counts = new Map();
    for (const {projectId} of state.data.repositories || []) counts.set(projectId,(counts.get(projectId)||0)+1);
    const project = state.projectFilter;
    return {
      page, active:project, admin:isPlatformAdmin(), request:api, t:lfT,
      status:value=>typeof lfLang==='function'&&lfLang()==='en'?String(value||'').replaceAll('_',' '):issueStatusLabel(value),
      projects:projects.map(p=>({
        id:p.id,name:projectDisplayName(p),key:p.key,description:p.description,
        manager:canManageProjectSettings(p),people:projectPeopleIds(p).length,repositories:counts.get(p.id)||0
      })),
      squad:page==='workspace'&&routePart(0)===page&&routePart(1)==='squad' ? routePart(2) : undefined,
      select:selectProject,
      async go(action,id){
        if(state.currentView!==page||project!==state.projectFilter)return;
        switch(action){
          case 'jira':case 'gitlab':return openTrackerUI(action);
          case 'tapd':return openImportTAPDModal();
          case 'trackerSync':return document.getElementById('openSyncModal')?.click();
          case 'overview':location.hash='#/workspace';return;
          case 'squad':location.hash='#/workspace/squad'+(id?'/'+encodeURIComponent(id):'');return;
          case 'run':if(id)return openRunFromId(id,{forceRuns:true});return;
          case 'newProject':return openProjectWizard();
          case 'directory':state.projectAdminFilter='all';state.projectAdminQuery='';resetProjectAdminDetail();return switchView('projects');
          case 'newIssue':return openRequirementWizard();
          case 'chat':openChatInProject(project);return switchView('collaboration');
          case 'basic':case 'members':case 'repos':location.hash=projectAdminHash(project,action);return;
          case 'issues':
            await openProjectMetric(project,'issues');
            if(id&&state.currentView==='issues'&&state.projectFilter===project)await openIssueDetail(id);
            return;
          case 'runs':return openProjectMetric(project,'runs');
          default:return switchView(action);
        }
      }
    };
  }
  async function show(page) {
    if(!['workspace','plugins','integrations'].includes(page))return;
    const container = document.getElementById(page+'Root');
    if(!container)return;
    if(active?.container===container){active.render(snapshot(page));return}
    dispose();
    const ticket=epoch;
    container.textContent=lfT('正在打开…','Opening…');
    try {
      const component=page==='integrations'?await import('/chatbot/integrations.js'):await import('/chatbot/workspace.js');
      if(ticket!==epoch||state.currentView!==page)return;
      active={container,...component.mount(container,snapshot(page))};
    } catch {
      if(ticket!==epoch)return;
      const retry=document.createElement('button');
      retry.className='button';
      retry.textContent=lfT('页面未能加载，重新打开','Unable to load this page. Reload');
      retry.onclick=()=>location.reload();
      container.replaceChildren(retry);
    }
  }
  return {show,dispose};
})();

// Search only existing navigation entries. Platform-only and hidden entries
// keep their own visibility constraints and are never unhidden by a search.
function bindSettingsSearch(){
  const input=document.getElementById('settingsSearch');
  const nav=document.getElementById('configurationNav');
  const empty=document.getElementById('settingsNoMatches');
  if(!input||!nav||!empty)return;
  const keywords={
    settings:'模型 API key Git 凭据 token 认证 CodeBuddy Claude Codex 密钥',assistant:'记忆 memory 模型 model 审查 规则',
    integrations:'连接 资源 沙箱 Jira GitLab GitHub TAPD 工蜂 OpenSandbox Docker 同步 导入',projects:'项目 成员 代码仓库 接入 repository branch',bots:'飞书 企业微信 通知 微信 bot',
    aiSchedules:'计划 周期 cron 定时',mcp:'工具 skills 技能 rules 规则',
    runners:'CLI 安装 runner',sandboxes:'Docker 工作区 镜像',guide:'MCP access',plugins:'扩展 插件 plugin'
  };
  const buttons=Array.from(nav.querySelectorAll('[data-view]'));
  const headings=Array.from(nav.querySelectorAll('p'));
  function search(){
    const words=input.value.trim().toLowerCase().split(/\s+/);
    const matches=[];
    for(const node of buttons){
      const name=node.dataset.view;
      const text=[node.textContent,name,viewTitles()[name],keywords[name]].join(' ').toLowerCase();
      const hit=words.every(word=>text.includes(word));
      node.classList.toggle('settings-no-match',!hit);
      if(hit&&!node.closest('[hidden]'))matches.push(node);
    }
    headings.forEach(n=>n.classList.toggle('settings-no-match',!!input.value.trim()));
    empty.hidden=!input.value.trim()||matches.length>0;
    return matches;
  }
  input.oninput=search;
  input.onkeydown=event=>{
    if(event.isComposing)return;
    if(event.key==='Escape'){event.stopPropagation();input.value='';search()}
    if(event.key==='Enter'){event.preventDefault();search()[0]?.click()}
  };
  nav.addEventListener('click',event=>{
    if(input.value&&event.target.closest('[data-view]')){input.value='';search()}
  });
}
