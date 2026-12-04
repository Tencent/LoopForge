import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { loadApp, WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;
const squash = s => s.replace(/\s+/g, ' ').trim();

// Runs the real i18n.js pass (with its MutationObserver) over rendered markup.
async function translatedInEnglish(html) {
  const dom = new JSDOM('<!doctype html><html data-lang="en"><body></body></html>', {
    runScripts: 'outside-only', url: 'http://127.0.0.1/',
  });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  const host = dom.window.document.createElement('div');
  host.innerHTML = html;
  dom.window.document.body.appendChild(host);
  await new Promise(r => setTimeout(r, 30));
  return { dom, host };
}

// A requirement handled in the chat workspace: the repo card, the delivery pane
// and the acceptance pane are the three places that speak about the chat flow.
const ISSUE = {
  id: 'conv-1', projectId: 'p1', number: 7, source: 'local', title: '库存扣减允许负数',
  status: 'in_review', conversationSessionId: 'chat-1', assigneeUserId: 7, createdAt: '2026-12-01T02:00:00Z',
};
const BRANCH = {
  repository: 'invkit', webUrl: 'https://github.com/Robert0622/invkit', baseBranch: 'main',
  workBranch: 'feature/conv-1-20261201',
};

async function conversationPanes(lang) {
  const app = await loadApp({ lang });
  app.evaluate(`
    state.currentUser={id:7,loginName:'reviewer'};
    state.data.projects=[{id:'p1',key:'SWP',name:'Sweep',ownerId:7,members:[]}];state.projectFilter='p1';
    state.data.workflows=[];
    state.data.runs=[{id:'run-ws',kind:'workspace',projectId:'p1',executionContext:{issueId:'conv-1',projectId:'p1'},repositories:[${JSON.stringify(BRANCH)}]}];
  `);
  const out = app.evaluate(`(() => {
    const issue=${JSON.stringify(ISSUE)};
    const data={run:state.data.runs[0],requirement:{conversation:{sessionId:'chat-1',available:true,branches:[${JSON.stringify(BRANCH)}]}}};
    return {
      delivery: conversationDeliveryHTML(issue,data),
      pane: deliveryPane(issue,data),
      accept: acceptancePane(issue,data),
      stage: conversationIssueStage(issue),
    };
  })()`);
  return { app, out };
}

test('English chat-workspace delivery and acceptance copy is fully English', async (t) => {
  const { app, out } = await conversationPanes('en');
  t.after(app.close);
  const stage = `${out.stage.label} ${out.stage.hint} ${out.stage.short}`;
  const { dom, host } = await translatedInEnglish(`${out.delivery}${out.pane}${out.accept}${stage}`);
  t.after(() => dom.window.close());
  const text = squash(host.textContent);
  assert.match(text, /Chat delivery/);
  assert.match(text, /Pushed directly · Awaiting acceptance/);
  assert.match(text, /Code delivery/);
  assert.match(text, /Repositories and branches/);
  assert.match(text, /Acceptance/);
  assert.match(text, /Changes were pushed straight to the shared branch/);
  assert.match(text, /Pushed directly/);
  assert.match(text, /Changes were pushed directly to the shared branch\. Once verified, close the requirement to complete acceptance\./);
  // Tooltips are copy too: the repo/branch links point at the host platform.
  const attrs = [...host.querySelectorAll('[title],[aria-label],[placeholder]')]
    .flatMap((el) => ['title', 'aria-label', 'placeholder'].map((name) => el.getAttribute(name) || '')).join(' ');
  assert.match(attrs, /Open repository Robert0622\/invkit in GitHub/);
  const rest = text.split('invkit').join('');
  assert.ok(!HAN.test(rest), `Chinese left in the English chat delivery copy: ${rest.match(/.{0,30}[㐀-鿿].{0,30}/)?.[0]}`);
  assert.ok(!HAN.test(attrs), `Chinese left in English tooltips: ${attrs.match(/.{0,30}[㐀-鿿].{0,30}/)?.[0]}`);
});

test('Chinese chat-workspace delivery and acceptance copy is unchanged', async (t) => {
  const { app, out } = await conversationPanes('zh');
  t.after(app.close);
  const text = squash(new JSDOM(out.delivery + out.pane + out.accept).window.document.body.textContent);
  assert.match(text, /对话交付/);
  assert.match(text, /已直推 · 待验收/);
  assert.match(text, /代码交付/);
  assert.match(text, /代码仓库与分支/);
  assert.match(text, /验收方式/);
  assert.match(text, /改动已直推到共享分支，确认没问题后关闭需求即完成验收。/);
  assert.doesNotMatch(text, /Sửa mã trực tiếp|Yêu cầu hội thoại|Thay đổi đã được/, 'Chinese locale must not display Vietnamese platform captions');
});

test('English designer and run graph edge tooltips are fully English', async () => {
  const dom = new JSDOM('<!doctype html><html data-lang="en"><body></body></html>', {
    runScripts: 'outside-only', url: 'http://127.0.0.1/',
  });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  const title = 'Generate acceptance report → Please confirm the acceptance report · 点击配置条件';
  const out = dom.window.lfTranslate ? dom.window.lfTranslate(title) : title;
  assert.equal(out, 'Generate acceptance report → Please confirm the acceptance report · click to set the condition');
  dom.window.close();
});

// The outcome card bodies are whole sentences; a short entry such as "MR 已合入"
// must not be applied mid-sentence, which used to glue "MR mergedDefault branch".
test('English MR outcome card translates as a whole sentence', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const bodies = app.evaluate(`(() => {
    const base=${JSON.stringify({ id: 'conv-mr', projectId: 'p1', number: 8, source: 'local', title: 'MR delivery', status: 'in_review', conversationSessionId: 'chat-8' })};
    const mk=(state)=>({...base,deliveryState:'merged',deliveryMrState:state,deliveryMrs:[{url:'https://git.example.com/team/svc/-/merge_requests/3',state}]});
    return {merged:issueOutcome(mk('merged')).body,integrated:issueOutcome(mk('integrated')).body};
  })()`);
  const { dom, host } = await translatedInEnglish(bodies.merged + bodies.integrated);
  t.after(() => dom.window.close());
  const text = squash(host.textContent);
  assert.match(text, /Linked MR merged into the default branch\. To keep changing it, retrigger to start a new LOOP run\./);
  assert.match(text, /Linked MR merged into the integration branch, not yet the default branch\./);
  assert.ok(!/mergedDefault|mergedIntegration/.test(text), `Glued MR outcome copy: ${text}`);
  assert.ok(!HAN.test(text), `Chinese left in the English MR outcome card: ${text.match(/.{0,30}[㐀-鿿].{0,30}/)?.[0]}`);
});

// Branch names are user data: a Chinese-named branch must stay as typed while
// the tooltip around it is still translated.
test('English branch chip keeps a Chinese branch name verbatim', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const branch = { ...BRANCH, workBranch: 'feature/待验收' };
  const html = app.evaluate(`(() => {
    state.data.projects=[{id:'p1',key:'SWP',name:'Sweep',ownerId:7,members:[]}];state.projectFilter='p1';
    state.data.runs=[{id:'run-ws',kind:'workspace',projectId:'p1',executionContext:{issueId:'conv-1',projectId:'p1'},repositories:[${JSON.stringify(branch)}]}];
    const issue=${JSON.stringify(ISSUE)};
    const data={run:state.data.runs[0],requirement:{conversation:{sessionId:'chat-1',available:true,branches:[${JSON.stringify(branch)}]}}};
    return conversationDeliveryHTML(issue,data);
  })()`);
  const { dom, host } = await translatedInEnglish(html);
  t.after(() => dom.window.close());
  assert.ok(host.textContent.includes('feature/待验收'), 'branch name was rewritten');
  const titles = [...host.querySelectorAll('.conv-branch')].map((el) => el.getAttribute('title') || '');
  assert.ok(titles.some((title) => title === 'Open branch feature/待验收 in GitHub'), `tooltip not translated: ${titles.join(' | ')}`);
});
