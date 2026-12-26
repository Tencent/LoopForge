import test from 'node:test';
import assert from 'node:assert/strict';
import { chooseOption, loadApp, sampleBootstrap, settle } from '../lib/load-app.mjs';

test('list paging, catalog visibility, URL safety, and workflow helpers return concrete domain results', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`(() => {
    const page=paginateList('issues',Array.from({length:45},(_,i)=>i+1),20);
    state.listPages.issues=3;
    const last=paginateList('issues',Array.from({length:45},(_,i)=>i+1),20);
    state.projectFilter='project-1';
    state.currentUser={id:1,isGuest:false,isPlatformAdmin:true};
    state.mcpMarket=[
      {id:'market-gh',name:'GitHub',aliases:['github'],description:'Git'},
      {id:'market-gf',name:'工蜂',aliases:['gongfeng'],description:'Git'},
      {id:'market-wiki',name:'Wiki',aliases:['wiki-docs']}
    ];
    state.data.workflows.push({id:'generic-1',name:'Generic',generic:true,nodes:[]},{id:'shared-1',name:'Shared',projectId:'other',shared:true,nodes:[]});
    const mcp=genericTemplateMCPOptions(['gongfeng','custom']);
    return {
      page:[page.page,page.pages,page.start,page.end,page.items[0]],
      last:[last.page,last.start,last.end,last.items],
      pager:pagerHTML('issues',last),
      labels:[
        clarifyOptionLabel({label:'Choice A'}),
        clarifyOptionLabel('{"text":"Choice B"}'),
        clarifyQuestionOptions({options:'[{"label":"One"},"Two"]'})
      ],
      mcp,checked:genericMCPChecked('market-gf',['gongfeng']),
      workflows:runnableWorkflowOptions().map(x=>x.name),
      visible:[catalogOwned('project-1'),catalogForeign('other'),catalogShared('other',true),catalogVisible('other',true)],
      urls:[safeURL('https://example.com/a'),safeURL('javascript:alert(1)')],
      colors:[safeColor('#abc'),safeColor('red')],
      unconfigured:(state.appDomain='',isOAHost('loopforge.example.com')),
      hosts:[isLoopbackHost('127.0.0.1'),(state.appDomain='loopforge.example.com',isOAHost('loopforge.example.com')),shouldAutoSSORedirect({isGuest:true,hostname:'loopforge.example.com',bypassAutoAuth:false,authErr:'',loginUrl:'https://login'})]
    };
  })()`);
  assert.equal(JSON.stringify(result.page), JSON.stringify([1, 3, 0, 20, 1]));
  assert.equal(result.last[0], 3);
  assert.equal(result.last[1], 40);
  assert.equal(result.last[2], 45);
  assert.match(result.pager, /第 41–45 条|上一页|disabled/);
  assert.equal(result.labels[0], 'Choice A');
  assert.equal(result.labels[1], 'Choice B');
  assert.equal(JSON.stringify(result.labels[2]), JSON.stringify(['One', 'Two']));
  assert.equal(result.mcp.length, 3);
  assert.equal(JSON.stringify(result.mcp.map((item) => item.id)), JSON.stringify(['github', 'gongfeng', 'custom']));
  assert.equal(result.checked, true);
  assert.match(result.workflows.join(','), /通用 · Generic|Shared/);
  assert.equal(JSON.stringify(result.visible), JSON.stringify([true, true, true, true]));
  assert.equal(result.urls[1], '#');
  assert.equal(JSON.stringify(result.colors), JSON.stringify(['#abc', '#74829a']));
  assert.equal(JSON.stringify(result.hosts), JSON.stringify([true, true, true]));
  assert.equal(result.unconfigured, false, 'no SSO redirect host unless the deployment configures one');
});

test('code editor keyboard controls indent, outdent, auto-indent, save, and close the modal', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`openCodeEditorModal({title:'Python',language:'python',value:'if ready:',onSave:(value,lang)=>window.__editorSaved={value,lang}})`);
  const editor = app.document.querySelector('#codeEditorTextarea');
  editor.selectionStart = editor.selectionEnd = editor.value.length;
  editor.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
  assert.equal(editor.value, 'if ready:\n  ');
  editor.value = 'line';
  editor.selectionStart = editor.selectionEnd = 0;
  editor.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Tab', bubbles: true }));
  assert.equal(editor.value, '  line');
  editor.selectionStart = editor.selectionEnd = 2;
  editor.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, bubbles: true }));
  assert.equal(editor.value, 'line');
  editor.value = 'print("saved")';
  editor.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true }));
  assert.equal(app.evaluate(`window.__editorSaved.value`), 'print("saved")');
  assert.equal(app.evaluate(`window.__editorSaved.lang`), 'python');
  assert.equal(app.document.querySelector('#codeEditorModal').classList.contains('open'), false);

  app.evaluate(`openCodeEditorModal({title:'Close',value:'x'})`);
  editor.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  assert.equal(app.document.querySelector('#codeEditorModal').classList.contains('open'), false);
});

test('code editor hides language choices the caller cannot persist', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const visibleOptions = () => [...app.document.querySelectorAll('#codeEditorLang option')]
    .filter((option) => !option.hidden).map((option) => option.value);
  const languageWrap = () => app.document.querySelector('.code-editor-lang-select');

  // Gate commands are always executed as shell: no picker, so nobody can be
  // misled into choosing a language the save would silently discard.
  app.evaluate(`openCodeEditorModal({title:'Gate',language:'shell',languages:['shell'],value:'test -f a.js',onSave:(value,lang)=>window.__gateSaved={value,lang}})`);
  assert.deepEqual(visibleOptions(), ['shell']);
  assert.equal(languageWrap().hidden, true);
  assert.equal(app.document.querySelector('#codeEditorBadge').textContent, 'SHELL');
  app.document.querySelector('#codeEditorSave').click();
  assert.deepEqual(JSON.parse(app.evaluate(`JSON.stringify(window.__gateSaved)`)), { value: 'test -f a.js', lang: 'shell' });

  // Scripts and hooks can save shell or python, never plaintext.
  app.evaluate(`openCodeEditorModal({title:'Script',language:'plaintext',languages:['shell','python'],value:'echo ok'})`);
  assert.deepEqual(visibleOptions(), ['shell', 'python']);
  assert.equal(languageWrap().hidden, false);
  assert.equal(app.document.querySelector('#codeEditorLang').value, 'shell', 'an unsupported starting language falls back to a saveable one');
  assert.equal(app.document.querySelector('#codeEditorBadge').textContent, 'SHELL');

  // Callers without a `languages` hint keep the full picker for display.
  app.evaluate(`openCodeEditorModal({title:'Read only',language:'plaintext',value:'hello'})`);
  assert.deepEqual(visibleOptions(), ['shell', 'python', 'plaintext']);
  assert.equal(app.document.querySelector('#codeEditorLang').value, 'plaintext');
  assert.equal(languageWrap().hidden, false);
});

test('refresh restores a hash-only chat and reveals its frame before the composer is ready', async (t) => {
  const app = await loadApp({ hash: '/collaboration/session-42' });
  t.after(app.close);
  const frame = app.document.querySelector('#chatNextFrame');
  assert.equal(new URL(frame.src).searchParams.get('session'), 'session-42');
  assert.ok(app.document.body.classList.contains('booting'));
  app.window.dispatchEvent(new app.window.MessageEvent('message', {
    data: { type: 'agentflow-chat-visible' }, origin: app.window.location.origin, source: frame.contentWindow,
  }));
  assert.equal(app.document.body.classList.contains('booting'), false);
  assert.equal(app.evaluate('nativeChatReady'), false);
  app.evaluate('settleBootLoader()');
  assert.equal(app.evaluate('bootLoaderTimer'), 0);

  app.window.history.replaceState({}, '', '/?chatIssue=issue-1#/collaboration/session-42');
  app.evaluate("$('#chatNextFrame').dataset.src='';mountNativeChat()");
  const issueLink = new URL(frame.src);
  assert.equal(issueLink.searchParams.get('issueId'), 'issue-1');
  assert.equal(issueLink.searchParams.get('session'), null);
});

test('native chat bridge validates messages and updates session, project, and requested views', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`mountNativeChat()`);
  const frame = app.document.querySelector('#chatNextFrame');
  const send = data => app.window.dispatchEvent(new app.window.MessageEvent('message', {
    data, origin: app.window.location.origin, source: frame.contentWindow,
  }));
  send({ type: 'agentflow-chat-session', sessionId: 'session-42' });
  assert.match(app.window.location.search, /chatSession=session-42/);
  send({ type: 'agentflow-chat-session', sessionId: 'not valid!' });
  assert.match(app.window.location.search, /session-42/);
  send({ type: 'agentflow-chat-project', projectId: 'project-1' });
  await settle(3);
  assert.equal(app.evaluate(`state.projectFilter`), 'project-1');
  send({ type: 'agentflow-chat-open-view', view: 'settings' });
  await new Promise(resolve => setTimeout(resolve, 400));
  await settle(3);
  assert.equal(app.evaluate(`state.currentView`), 'settings');
  assert.equal(app.document.querySelector('#pageTitle').textContent, '个人配置');
  send({ type: 'agentflow-chat-open-view', view: 'runs', runId: 'run-1' });
  await settle(3);
  assert.match(app.window.location.hash, /runs\/run-1/);
  assert.equal(app.evaluate(`state.currentView`), 'runs');
});

test('the chat opens personal until a project is picked and follows projects created in the chat', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.window.localStorage.removeItem('agentflow.activeProject');
  assert.equal(app.evaluate(`state.projectFilter`), 'project-1');
  assert.equal(app.evaluate(`nativeChatProjectId()`), '');
  app.window.localStorage.setItem('agentflow.activeProject', 'project-1');
  assert.equal(app.evaluate(`nativeChatProjectId()`), 'project-1');

  app.evaluate(`mountNativeChat()`);
  const frame = app.document.querySelector('#chatNextFrame');
  const send = data => app.window.dispatchEvent(new app.window.MessageEvent('message', {
    data, origin: app.window.location.origin, source: frame.contentWindow,
  }));
  const withProject = (...extra) => () => {
    const shell = sampleBootstrap();
    shell.projects.push(...extra);
    return shell;
  };
  // The chat just created okr-system; the shell has not loaded it yet.
  app.router.get('/api/bootstrap', withProject({ id: 'okr-system', name: 'OKR系统', key: 'OKR' }));
  send({ type: 'agentflow-chat-project', projectId: 'okr-system' });
  await settle(8);
  assert.equal(app.evaluate(`state.projectFilter`), 'okr-system');
  assert.ok([...app.document.querySelectorAll('#projectSwitcher option')].some(o => o.value === 'okr-system'));

  send({ type: 'agentflow-chat-project', projectId: 'missing-project' });
  await settle(8);
  assert.equal(app.evaluate(`state.projectFilter`), 'okr-system');

  app.router.get('/api/bootstrap', withProject({ id: 'okr-system', name: 'OKR系统', key: 'OKR' }, { id: 'crm', name: 'CRM', key: 'CRM' }));
  send({ type: 'agentflow-projects-changed' });
  await settle(8);
  assert.ok(app.evaluate(`state.data.projects.some(p => p.id === 'crm')`));
  assert.ok([...app.document.querySelectorAll('#projectSwitcher option')].some(o => o.value === 'crm'));
});

test('generic workflow hydration, project switching, flow routes, and shell keyboard interactions update state', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/workflows/generic-2/agents', [{ id: 'generic-agent', name: 'Template Developer', projectId: '' }]);
  app.evaluate(`
    state.data.projects.push({id:'project-2',name:'Beta',defaultRepositoryId:'repo-2'});
    state.data.repositories.push({id:'repo-2',projectId:'project-2',name:'beta'});
    state.data.workflows.push(
      {id:'generic-2',name:'Generic Two',generic:true,nodes:[]},
      {id:'flow-2',name:'Beta Flow',projectId:'project-2',nodes:[],edges:[]}
    );
    state.workflow=clone(state.data.workflows.find(x=>x.id==='generic-2'));
  `);
  assert.equal(await app.evaluate(`hydrateGenericWorkflowRoles()`), true);
  assert.equal(app.evaluate(`state.genericTemplateAgents[0].name`), 'Template Developer');
  assert.equal(await app.evaluate(`hydrateGenericWorkflowRoles()`), false);

  const select = app.document.querySelector('#projectSwitcher');
  app.evaluate(`renderProjectSwitcher()`);
  chooseOption(select, 'project-2');
  await settle(6);
  assert.equal(app.evaluate(`state.projectFilter`), 'project-2');
  assert.equal(app.evaluate(`state.workflow.id`), 'flow-2');
  assert.equal(app.window.localStorage.getItem('agentflow.activeProject'), 'project-2');

  app.evaluate(`state.currentView='flow';location.hash='#/flow/flow-2';state.workflow=null`);
  await app.evaluate(`applyFlowRoute()`);
  assert.equal(app.evaluate(`state.workflow.id`), 'flow-2');
  assert.equal(app.window.localStorage.getItem('agentflow.activeWorkflow'), 'flow-2');

  app.document.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true }));
  assert.equal(app.document.querySelector('#commandPalette').hidden, false);
  // Enter / Escape that belong to an IME candidate window must not run or close the palette.
  app.document.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Enter', isComposing: true, bubbles: true, cancelable: true }));
  app.document.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Escape', keyCode: 229, bubbles: true, cancelable: true }));
  assert.equal(app.document.querySelector('#commandPalette').hidden, false, 'IME keys must not run or close the command palette');
  app.document.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  assert.equal(app.document.querySelector('#commandPalette').hidden, true);

  const modal = app.document.querySelector('#artifactModal');
  modal.getBoundingClientRect = () => ({ left: 100, top: 100, right: 500, bottom: 500 });
  modal.showModal();
  modal.dispatchEvent(new app.window.MouseEvent('pointerdown', { bubbles: true, clientX: 200, clientY: 200 }));
  assert.equal(modal.open, true);
  modal.dispatchEvent(new app.window.MouseEvent('pointerdown', { bubbles: true, clientX: 50, clientY: 50 }));
  assert.equal(modal.open, false);

  const resize = app.document.querySelector('.sidebar-resize');
  resize.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }));
  assert.ok(Number(app.window.localStorage.getItem('agentflow.sidebarWidth')) >= 220);
  resize.dispatchEvent(new app.window.MouseEvent('dblclick', { bubbles: true }));
  assert.equal(app.window.localStorage.getItem('agentflow.sidebarWidth'), null);
});

test('a LOOP link from another project switches to that project instead of opening a different LOOP', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.data.projects.push({id:'project-2',name:'Beta'});
    state.data.workflows.push({id:'flow-2',name:'Beta Flow',projectId:'project-2',nodes:[],edges:[]});
    state.projectFilter='project-1';
    state.workflow=clone(state.data.workflows.find(x=>x.id==='flow-1'));
    state.currentView='flow';
  `);
  app.window.localStorage.setItem('agentflow.activeProject', 'project-1');

  app.window.history.replaceState(null, '', '#/flow/flow-2');
  await app.evaluate(`applyFlowRoute()`);
  assert.equal(app.evaluate(`state.projectFilter`), 'project-2');
  assert.equal(app.evaluate(`state.workflow.id`), 'flow-2');
  assert.equal(app.window.location.hash, '#/flow/flow-2');
  assert.equal(app.window.localStorage.getItem('agentflow.activeProject'), 'project-2');
  assert.equal(app.window.localStorage.getItem('agentflow.activeWorkflow'), 'flow-2');
  assert.equal(app.document.querySelector('#projectSwitcher').value, 'project-2');

  // A LOOP nobody can open keeps the current one and says so.
  app.window.history.replaceState(null, '', '#/flow/missing-flow');
  await app.evaluate(`applyFlowRoute()`);
  assert.equal(app.evaluate(`state.workflow.id`), 'flow-2');
  assert.equal(app.window.location.hash, '#/flow/flow-2');
  assert.match(app.document.querySelector('#toastContainer').textContent, /链接中的 LOOP 不存在/);
});

test('boot follows a LOOP link to its project unless the URL names a project', async (t) => {
  const shell = sampleBootstrap();
  shell.projects.push({ id: 'project-2', name: 'Beta', key: 'BETA' });
  shell.workflows.push({ id: 'flow-2', projectId: 'project-2', name: 'Beta Flow', nodes: [], edges: [] });
  const routes = [{ path: '/api/bootstrap', body: shell }];

  const linked = await loadApp({ routes, hash: '#/flow/flow-2', dispatchReady: false });
  t.after(linked.close);
  linked.window.localStorage.setItem('agentflow.activeProject', 'project-1');
  await linked.evaluate(`boot()`);
  assert.equal(linked.evaluate(`state.projectFilter`), 'project-2');
  assert.equal(linked.evaluate(`state.workflow.id`), 'flow-2');
  assert.equal(linked.window.localStorage.getItem('agentflow.activeProject'), 'project-2');

  const pinned = await loadApp({ routes, hash: '#/flow/flow-2', dispatchReady: false });
  t.after(pinned.close);
  pinned.window.history.replaceState({}, '', '/?projectId=project-1#/flow/flow-2');
  await pinned.evaluate(`boot()`);
  assert.equal(pinned.evaluate(`state.projectFilter`), 'project-1');
  assert.equal(pinned.evaluate(`state.workflow.id`), 'flow-1');
  // The LOOP exists in another project; the pinned project wins, and the
  // message says so instead of claiming the LOOP does not exist.
  assert.match(pinned.document.querySelector('#toastContainer').textContent, /属于另一个项目/);

  // A second link in the same tab must honor the same project pin as boot.
  assert.equal(pinned.window.location.hash, '#/flow/flow-1');
  pinned.window.location.hash = '#/flow/flow-2';
  await settle(6);
  assert.equal(pinned.evaluate('state.projectFilter'), 'project-1');
  assert.equal(pinned.evaluate('state.workflow.id'), 'flow-1');
  assert.equal(pinned.window.location.hash, '#/flow/flow-1');
});

test('switching projects moves the ?projectId pin, so a reload or copied URL stays in the chosen project', async (t) => {
  const shell = sampleBootstrap();
  shell.projects.push({ id: 'project-2', name: 'Beta', key: 'BETA' });
  shell.workflows.push({ id: 'flow-2', projectId: 'project-2', name: 'Beta Flow', nodes: [], edges: [] });
  const routes = [{ path: '/api/bootstrap', body: shell }];

  // Opened from a link that names project-1, then the user switches to project-2.
  const app = await loadApp({ routes, dispatchReady: false });
  t.after(app.close);
  app.window.history.replaceState({ keep: 1 }, '', '/?projectId=project-1&chatSession=s-1#/issues');
  await app.evaluate(`boot()`);
  assert.equal(app.evaluate(`state.projectFilter`), 'project-1');
  assert.equal(await app.evaluate(`selectProject('project-2')`), true);
  const url = new URL(app.window.location.href);
  assert.equal(url.searchParams.get('projectId'), 'project-2');
  assert.equal(url.searchParams.get('chatSession'), 's-1', 'other parameters are kept');
  assert.equal(url.hash, '#/issues');
  assert.deepEqual(app.window.history.state, { keep: 1 }, 'history state is kept');
  assert.equal(app.window.localStorage.getItem('agentflow.activeProject'), 'project-2');

  // Reloading that address, now showing a project-2 LOOP, lands back in project-2 without a warning.
  const reloaded = await loadApp({ routes, dispatchReady: false });
  t.after(reloaded.close);
  reloaded.window.localStorage.setItem('agentflow.activeProject', 'project-2');
  reloaded.window.history.replaceState({}, '', url.pathname + url.search + '#/flow/flow-2');
  await reloaded.evaluate(`boot()`);
  assert.equal(reloaded.evaluate(`state.projectFilter`), 'project-2');
  assert.equal(reloaded.evaluate(`state.workflow.id`), 'flow-2');
  assert.doesNotMatch(reloaded.document.querySelector('#toastContainer').textContent, /属于另一个项目/);

  // Without a pin in the address bar, switching does not add one.
  const plain = await loadApp({ routes, dispatchReady: false });
  t.after(plain.close);
  plain.window.history.replaceState({}, '', '/#/issues');
  await plain.evaluate(`boot()`);
  assert.equal(await plain.evaluate(`selectProject('project-2')`), true);
  assert.equal(plain.window.location.search, '');
  assert.equal(plain.window.localStorage.getItem('agentflow.activeProject'), 'project-2');
});

test('Back to a page from before a project switch routes the page and keeps the chosen project', async (t) => {
  const shell = sampleBootstrap();
  shell.projects.push({ id: 'project-2', name: 'Beta', key: 'BETA' });
  shell.workflows.push({ id: 'flow-2', projectId: 'project-2', name: 'Beta Flow', nodes: [], edges: [] });
  const app = await loadApp({ routes: [{ path: '/api/bootstrap', body: shell }], dispatchReady: false });
  t.after(app.close);
  app.window.history.replaceState(null, '', '/?projectId=project-1#/issues');
  await app.evaluate(`boot()`);
  app.evaluate(`switchView('approvals')`);
  await settle(2);
  assert.equal(await app.evaluate(`selectProject('project-2')`), true);
  assert.equal(app.window.location.search, '?projectId=project-2');

  // Browsers fire only popstate when the entry's query differs, as it does
  // for every entry from before the switch.
  app.window.history.replaceState(null, '', '/?projectId=project-1#/issues');
  app.window.dispatchEvent(new app.window.PopStateEvent('popstate', { state: null }));
  await settle(3);
  assert.equal(app.evaluate(`state.currentView`), 'issues', 'the page from that entry is shown');
  assert.equal(app.evaluate(`state.projectFilter`), 'project-2', 'Back does not switch projects');
  assert.equal(app.window.location.search, '?projectId=project-2', 'the address keeps the chosen project');
  assert.equal(app.window.location.hash, '#/issues');

  // A browser that also fires hashchange for that entry does not route it twice.
  const before = app.router.calls.length;
  app.window.dispatchEvent(new app.window.HashChangeEvent('hashchange'));
  await settle(2);
  assert.equal(app.evaluate(`state.currentView`), 'issues');
  assert.equal(app.router.calls.length, before, 'the duplicate hashchange is ignored');

  // Entries that already name the active project still route through hashchange.
  app.window.history.replaceState(null, '', '/?projectId=project-2#/approvals');
  app.window.dispatchEvent(new app.window.PopStateEvent('popstate', { state: null }));
  app.window.dispatchEvent(new app.window.HashChangeEvent('hashchange'));
  await settle(3);
  assert.equal(app.evaluate(`state.currentView`), 'approvals');
});

test('Back to a pinned LOOP link from before a project switch reopens that LOOP in its project', async (t) => {
  const shell = sampleBootstrap();
  shell.projects.push({ id: 'project-2', name: 'Beta', key: 'BETA' });
  shell.workflows.push({ id: 'flow-2', projectId: 'project-2', name: 'Beta Flow', nodes: [], edges: [] });
  const app = await loadApp({ routes: [{ path: '/api/bootstrap', body: shell }], dispatchReady: false });
  t.after(app.close);
  // Opened from a shared LOOP link that names its project, then the user moves on and switches projects.
  app.window.history.replaceState(null, '', '/?projectId=project-2#/flow/flow-2');
  await app.evaluate(`boot()`);
  assert.equal(app.evaluate(`state.projectFilter`), 'project-2');
  assert.equal(app.evaluate(`state.workflow.id`), 'flow-2');
  app.evaluate(`switchView('issues')`);
  await settle(2);
  assert.equal(await app.evaluate(`selectProject('project-1')`), true);
  assert.equal(app.window.location.search, '?projectId=project-1');
  const toasts = () => app.document.querySelector('#toastContainer').textContent;
  const toastsBefore = toasts();

  // Back to the LOOP entry: like the same link without ?projectId, it opens the LOOP in its project.
  app.window.history.replaceState(null, '', '/?projectId=project-2#/flow/flow-2');
  app.window.dispatchEvent(new app.window.PopStateEvent('popstate', { state: null }));
  await settle(6);
  assert.equal(app.evaluate(`state.currentView`), 'flow');
  assert.equal(app.evaluate(`state.projectFilter`), 'project-2');
  assert.equal(app.evaluate(`state.workflow.id`), 'flow-2');
  assert.equal(app.window.location.search, '?projectId=project-2');
  assert.equal(app.window.location.hash, '#/flow/flow-2');
  assert.equal(toasts(), toastsBefore, 'no "LOOP belongs to another project" warning');

  // A pinned entry whose LOOP is in the current project, not the pinned one, keeps the current project.
  assert.equal(await app.evaluate(`selectProject('project-1')`), true);
  await settle(4);
  app.window.history.replaceState(null, '', '/?projectId=project-2#/flow/flow-1');
  app.window.dispatchEvent(new app.window.PopStateEvent('popstate', { state: null }));
  await settle(6);
  assert.equal(app.evaluate(`state.projectFilter`), 'project-1');
  assert.equal(app.evaluate(`state.workflow.id`), 'flow-1');
  assert.equal(app.window.location.search, '?projectId=project-1');

  // Keeping unsaved LOOP edits keeps the current project, and the address follows it.
  app.evaluate(`state.workflowDirty=true`);
  app.window.history.replaceState(null, '', '/?projectId=project-2#/flow/flow-2');
  app.window.dispatchEvent(new app.window.PopStateEvent('popstate', { state: null }));
  await settle(4);
  assert.ok(app.document.querySelector('#confirmModal').classList.contains('open'), 'unsaved-changes prompt is shown');
  app.document.querySelector('#confirmCancelBtn').click();
  await settle(6);
  assert.equal(app.evaluate(`state.projectFilter`), 'project-1');
  assert.equal(app.evaluate(`state.workflow.id`), 'flow-1');
  assert.equal(app.window.location.search, '?projectId=project-1');
  assert.equal(app.window.location.hash, '#/flow/flow-1');
});

test('a LOOP link to a platform template opens the template without switching projects', async (t) => {
  const shell = sampleBootstrap();
  shell.projects.push({ id: 'project-2', name: 'Beta', key: 'BETA' });
  shell.workflows.push({ id: 'flow-2', projectId: 'project-2', name: 'Beta Flow', nodes: [], edges: [] });
  shell.workflows.push({ id: 'generic-1', name: 'Backend template', generic: true, projectId: '', nodes: [], edges: [] });
  const routes = [{ path: '/api/bootstrap', body: shell }, { path: '/api/workflows/generic-1/agents', body: [] }];

  // A template runs from any project, so its link must not be reported as
  // missing nor switch the project out from under the user.
  const linked = await loadApp({ routes, hash: '#/flow/generic-1', dispatchReady: false });
  t.after(linked.close);
  linked.window.localStorage.setItem('agentflow.activeProject', 'project-2');
  await linked.evaluate(`boot()`);
  assert.equal(linked.evaluate(`state.projectFilter`), 'project-2');
  assert.equal(linked.evaluate(`state.workflow.id`), 'generic-1');
  assert.doesNotMatch(linked.document.querySelector('#toastContainer').textContent, /链接中的 LOOP 不存在/);

  // Same through the hash route in an open tab.
  const inPlace = await loadApp({ routes, dispatchReady: false });
  t.after(inPlace.close);
  await inPlace.evaluate(`boot()`);
  inPlace.evaluate(`state.currentView='flow'`);
  inPlace.window.history.replaceState(null, '', '#/flow/generic-1');
  await inPlace.evaluate(`applyFlowRoute()`);
  assert.equal(inPlace.evaluate(`state.workflow.id`), 'generic-1');
  assert.equal(inPlace.evaluate(`state.projectFilter`), 'project-1');
  assert.equal(inPlace.window.location.hash, '#/flow/generic-1');
  assert.doesNotMatch(inPlace.document.querySelector('#toastContainer').textContent, /链接中的 LOOP 不存在/);
});

test('boot exchanges an authentication callback, cleans the URL, and loads the selected project shell', async (t) => {
  const app = await loadApp({ dispatchReady: false });
  t.after(app.close);
  app.window.history.replaceState({}, '', '/?code=oauth-code&projectId=project-1#/issues');
  app.router.get('/api/auth/exchange?code=oauth-code', {
    user: { id: 9, loginName: 'oauth-user', isGuest: false, isPlatformAdmin: false },
    authRequired: true,
    appDomain: 'loopforge.example.com',
  });
  await app.evaluate(`boot()`);
  const exchange = app.router.calls.find(c => c.path === '/api/auth/exchange');
  assert.equal(exchange.search, '?code=oauth-code');
  assert.equal(app.evaluate(`state.currentUser.loginName`), 'oauth-user');
  assert.equal(app.evaluate(`state.authRequired`), true);
  assert.equal(app.evaluate(`state.projectFilter`), 'project-1');
  assert.doesNotMatch(app.window.location.search, /code=/);
  assert.match(app.window.location.hash, /issues/);
  assert.equal(app.document.querySelector('#pageTitle').textContent, '需求列表');
});

test('boot selects a project the signed-in user belongs to before an unrelated first project', async (t) => {
  const shell = sampleBootstrap();
  shell.projects = [
    { id: 'someone-else', name: 'Someone else', key: 'ELSE', ownerId: 1, members: [] },
    { id: 'joined', name: 'Joined', key: 'JOIN', ownerId: 2, members: [{ userId: 7, role: 'member' }] },
  ];
  const app = await loadApp({ routes: [
    { path: '/api/auth/current', body: { user: { id: 7, loginName: 'member', isGuest: false }, authRequired: false } },
    { path: '/api/bootstrap', body: shell },
  ] });
  t.after(app.close);
  await settle(6);
  assert.equal(app.evaluate('state.projectFilter'), 'joined');
});
