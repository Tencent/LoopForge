import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿「」，。：（）、；！？]/;
const SECRET = '机密研发项目';
const JOINED = '支付网关重构';

// A non-member browsing the project list in English: the directory holds a
// project they have not joined (a restricted card) next to one they are in.
async function directoryApp(t) {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.router.get('/api/project-join-requests', []);
  app.router.get('/api/projects?scope=all', [
    { id: 'secret', key: 'SEC', name: SECRET, color: '#7c3aed', ownerId: 1, restricted: true },
    { id: 'joined', key: 'PAY', name: JOINED, color: '#16a34a', ownerId: 1, members: [{ userId: 3, role: 'member' }] },
  ]);
  app.evaluate(`
    state.authRequired=true;state.currentUser={id:3,loginName:'applicant'};
    state.data.users=[{id:1,loginName:'owner'},state.currentUser];
    state.data.projects=[{id:'joined',key:'PAY',name:${JSON.stringify(JOINED)},color:'#16a34a',ownerId:1,members:[{userId:3,role:'member'}]}];
    state.projectAdminDetailId=null;state.projectJoinLoadedAt=Date.now();activeViewName=()=> 'projects';
  `);
  return app;
}

async function renderList(app, filter, query = '') {
  app.evaluate(`state.projectAdminFilter=${JSON.stringify(filter)};state.projectAdminQuery=${JSON.stringify(query)};state.projectDirectoryLoadedAt=0;renderProjectList()`);
  await settle();
  await settle();
  return app.document.querySelector('#projectAdminList');
}

// What the English page shows once i18n.js has rewritten the rendered text
// (its MutationObserver is stubbed out in these tests). Names people typed stay
// as written in either language, so they are left out before the check.
function englishText(window, root) {
  const out = [];
  for (const el of [root, ...root.querySelectorAll('*')]) {
    for (const node of el.childNodes) if (node.nodeType === 3) out.push(window.lfTranslate(node.nodeValue));
  }
  return out.join(' ').replace(/\s+/g, ' ');
}
const uiText = text => text.replaceAll(SECRET, '').replaceAll(JOINED, '');

test('English mode translates the restricted card of a project the user has not joined', async t => {
  const app = await directoryApp(t);
  const host = await renderList(app, 'all');
  const card = host.querySelector('[data-project-restricted="secret"]');
  assert.ok(card, 'the unjoined project is shown as a restricted card');
  const text = englishText(app.window, card);
  assert.doesNotMatch(uiText(text), HAN, text);
  assert.match(text, /Only project members can see the details/);
  assert.match(text, /Not joined · Details appear once your request is approved/);
  assert.equal(card.getAttribute('aria-label'), `Project you have not joined: ${SECRET}`);
  const open = host.querySelector('[data-project-open="joined"]');
  assert.equal(open.getAttribute('aria-label'), `Open project ${JOINED}`);
});

test('English mode translates the empty project list states', async t => {
  const app = await directoryApp(t);
  app.evaluate("state.data.projects=[]");
  let text = englishText(app.window, await renderList(app, 'mine'));
  assert.doesNotMatch(text, HAN, text);
  assert.match(text, /You haven't joined any projects yet/);
  assert.match(text, /Browse all projects/);
  text = englishText(app.window, await renderList(app, 'all', 'zzzz-no-match'));
  assert.doesNotMatch(text, HAN, text);
  assert.match(text, /No matching projects/);
  assert.match(text, /Clear filters/);
});

test('English mode translates the project read-permission error', async t => {
  const app = await directoryApp(t);
  assert.equal(app.window.lfTranslate('只有项目成员、项目 Owner 或平台管理员可以查看该项目的内容'),
    "Only project members, the project owner or a platform administrator can view this project's content");
});

test('English mode translates the project list search box and filter labels', async t => {
  const app = await directoryApp(t);
  const search = app.document.querySelector('#projectAdminSearch');
  assert.ok(search, 'the project list has a search box');
  for (const value of [search.getAttribute('placeholder'), search.getAttribute('aria-label'),
    app.document.querySelector('#projectAdminFilters').getAttribute('aria-label')]) {
    assert.ok(value, 'label present');
    assert.doesNotMatch(app.window.lfTranslate(value), HAN, value);
  }
});

test('Chinese mode keeps the project card labels in Chinese', async t => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.authRequired=true;state.currentUser={id:3,loginName:'applicant'};
    state.projectAdminDetailId=null;state.projectJoinLoadedAt=Date.now();activeViewName=()=> 'projects';
    state.projectDirectory=[{id:'secret',key:'SEC',name:${JSON.stringify(SECRET)},ownerId:1,restricted:true}];
    state.projectDirectoryLoadedAt=Date.now();state.projectAdminFilter='all';renderProjectList()`);
  await settle();
  const card = app.document.querySelector('[data-project-restricted="secret"]');
  assert.equal(card.getAttribute('aria-label'), `未加入的项目 ${SECRET}`);
  assert.match(card.textContent, /仅项目成员可见项目详情/);
});
