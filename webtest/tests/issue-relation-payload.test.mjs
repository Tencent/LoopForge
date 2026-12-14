import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// The editor round-trips the requirement as it read it. A save that did not
// touch the relation controls must not send them, so a link stored after the
// editor read the requirement survives that save: the server keeps whatever
// it holds under the save lock for omitted fields.
const project = { id: 'project-1', name: 'Project 1' };
const issueA = { id: 'rel-a', projectId: 'project-1', number: 1, title: 'A', status: 'todo', priority: 'medium', source: 'local' };
const issueB = { id: 'rel-b', projectId: 'project-1', number: 2, title: 'B', status: 'todo', priority: 'medium', source: 'local' };

test('an edit that does not touch the relations sends none of them', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.projects=[${JSON.stringify(project)}];
    state.data.issues=[${JSON.stringify(issueA)},${JSON.stringify(issueB)}];
    openIssue(state.data.issues[1]);
  `);
  app.document.querySelector('#issueForm [name="title"]').value = 'B renamed';
  const body = app.evaluate('JSON.parse(JSON.stringify(issueFromForm()))');
  assert.equal(body.title, 'B renamed');
  assert.ok(!('dependsOn' in body), 'untouched dependsOn must be omitted');
  assert.ok(!('parentId' in body), 'untouched parentId must be omitted');
  assert.ok(!('autoDispatch' in body), 'untouched autoDispatch must be omitted');
});

test('checking a prerequisite sends dependsOn; clearing the last one sends an empty list', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.projects=[${JSON.stringify(project)}];
    state.data.issues=[${JSON.stringify(issueA)},${JSON.stringify(issueB)}];
    openIssue(state.data.issues[1]);
  `);
  const box = app.document.querySelector('#issueDependsOnChecks');
  const check = box.querySelector('input[type="checkbox"]');
  check.click();
  let body = app.evaluate('JSON.parse(JSON.stringify(issueFromForm()))');
  assert.deepEqual([...body.dependsOn], [issueA.id]);
  check.click();
  body = app.evaluate('JSON.parse(JSON.stringify(issueFromForm()))');
  // Back to the snapshot the editor opened with: nothing to send again.
  assert.ok(!('dependsOn' in body), 'returning to the opened state must omit dependsOn');
});

test('an edit over a link stored after the editor read the issue keeps that link', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  let stored = { ...issueB };
  app.router.put('/api/issues', call => {
    assert.ok(!('dependsOn' in call.body), 'the stale editor must not send dependsOn');
    return (stored = { ...stored, ...call.body, dependsOn: [issueA.id] });
  });
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.projects=[${JSON.stringify(project)}];
    state.data.issues=[${JSON.stringify(issueA)},${JSON.stringify(issueB)}];
    openIssue(state.data.issues[1]);
  `);
  app.document.querySelector('#issueForm [name="title"]').value = 'B renamed';
  // Another editor links B → A after this editor read B (a cache refresh shows it).
  app.evaluate(`state.data.issues[1].dependsOn=[${JSON.stringify(issueA.id)}]`);
  app.evaluate('persistIssue(issueFromForm())');
  await settle(4);
  assert.deepEqual(stored.dependsOn, [issueA.id]);
  assert.equal(stored.title, 'B renamed');
});

test('an editor that loaded the link can still clear it explicitly', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const linked = { ...issueB, dependsOn: [issueA.id] };
  let stored = { ...linked };
  app.router.put('/api/issues', call => (stored = { ...stored, ...call.body }));
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.projects=[${JSON.stringify(project)}];
    state.data.issues=[${JSON.stringify(issueA)},${JSON.stringify(linked)}];
    openIssue(state.data.issues[1]);
  `);
  const check = app.document.querySelector('#issueDependsOnChecks input[type="checkbox"]');
  assert.equal(check.checked, true);
  check.click();
  app.evaluate('persistIssue(issueFromForm())');
  await settle(4);
  assert.deepEqual(stored.dependsOn, []);
});

test('a new requirement always sends the relation fields', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.projects=[${JSON.stringify(project)}];
    state.data.issues=[${JSON.stringify(issueA)}];
    openIssue(null);
  `);
  const form = app.document.querySelector('#issueForm');
  form.querySelector('[name="title"]').value = 'New requirement';
  const body = app.evaluate('JSON.parse(JSON.stringify(issueFromForm()))');
  assert.deepEqual([...body.dependsOn], []);
  assert.equal(body.parentId, '');
  assert.equal(body.autoDispatch, false);
});
