// Attribute labels that carry a file name or a placeholder have no dictionary
// key of their own; English mode has to translate the surrounding phrase and
// keep the user's text as typed.
import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;

test('English image actions keep the file name and translate the action', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const translate = text => app.window.lfTranslate(text);
  assert.equal(translate('删除图片 截图 2026.png'), 'Delete image 截图 2026.png');
  assert.equal(translate('预览图片 登录页.png'), 'Preview image 登录页.png');
  assert.doesNotMatch(translate('删除图片 a.png'), /删除/);
  assert.doesNotMatch(translate('预览图片 a.png'), /预览/);
  // A label without a file name still uses the dictionary.
  assert.equal(translate('需求图片'), 'Issue images');
});

test('the requirement drawer translates image action labels around the file name', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const issue = {
    id: 'img-issue', projectId: 'project-1', title: 'Image issue', description: 'desc',
    status: 'todo', priority: 'medium', kind: 'requirement',
    createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00Z',
  };
  const attachment = {
    id: 'att-1', issueId: 'img-issue', name: '登录页截图.png', kind: 'image',
    mediaType: 'image/png', size: 70, createdAt: '2026-01-01T00:00:00Z',
  };
  app.router.get('/api/issues/img-issue', { issue, comments: [], attachments: [attachment] });
  app.router.get('/api/issues/img-issue/requirement', {});
  app.router.get('/api/projects/project-1', { id: 'project-1', name: 'P', ownerId: 1 });
  app.evaluate(`state.data.issues=[${JSON.stringify(issue)}];state.data.attachments={};state.data.tasks=[];state.data.runs=[]`);
  await app.evaluate(`openIssueDetail('img-issue','overview')`);
  await new Promise(resolve => setTimeout(resolve, 200));
  const labels = [...app.document.querySelectorAll('#issueDetailDrawer .issue-desc-img-item [aria-label]')]
    .map(button => button.getAttribute('aria-label'));
  assert.deepEqual(labels.sort(), ['Delete image 登录页截图.png', 'Preview image 登录页截图.png']);
  // The attachments heading carries a count, so it also needs render-time translation.
  const heading = app.document.querySelector('#issueDetailDrawer .issue-att-sec-head span');
  assert.equal(heading.textContent.trim(), 'Attachments (1)');
});

test('English notification variable buttons translate the insert tooltip', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.router.get('/api/notification-bots?projectId=project-1', [
    { id: 'bot-1', name: 'Delivery Bot', enabled: true, target: { type: 'group', name: 'Dev group' } },
  ]);
  const host = app.document.createElement('div');
  app.document.body.append(host);
  app.window.__h = host;
  app.evaluate(`mountNotificationEditor(__h,[{botId:'bot-1',events:['succeeded'],scope:'run',contentMode:'template',template:''}],{projectId:'project-1',sourceType:'run',kind:'workflow'},()=>{})`);
  await new Promise(resolve => setTimeout(resolve, 300));
  const buttons = [...host.querySelectorAll('[data-notification-variable]')];
  assert.ok(buttons.length > 0, 'variable buttons rendered');
  for (const button of buttons) {
    const title = button.getAttribute('title');
    assert.ok(title, `${button.dataset.notificationVariable} has a tooltip`);
    // Edit and update pass the attribute through lfTranslate on the page.
    const translated = app.window.lfTranslate(title);
    assert.doesNotMatch(translated, HAN, `${translated} still contains Chinese`);
    assert.match(translated, /^Insert \{\{/);
  }
});
