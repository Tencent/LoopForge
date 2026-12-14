import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('review navigation switches only the selected file and escapes diff content',async t=>{
  const app=await loadApp();
  t.after(app.close);
  const result=app.evaluate(String.raw`(() => {
    const host=document.createElement('div');
    const diff='diff --git a/one b/one\n--- a/one\n+++ b/one\n@@ -1 +1 @@\n+<img>\ndiff --git a/two b/two\n--- a/two\n+++ /dev/null\n@@ -1 +0 @@\n-removed';
    renderReviewDiff(host,[{repository:'api',diff},{problem:'unknown'}],{diff_unavailable:'missing'});
    const first=host.querySelector('pre').textContent;
    host.querySelectorAll('button')[1].click();
    return [first,host.querySelector('select').title,host.querySelector('pre').textContent,host.querySelector('p').textContent,!!host.querySelector('img')];
  })()`);
  assert.match(result[0],/\+<img>/);
  assert.doesNotMatch(result[0],/removed/);
  assert.equal(result[1],'two');
  assert.match(result[2],/-removed/);
  assert.equal(result[3],'missing');
  assert.equal(result[4],false);
});

test('test evidence excludes sibling tasks and obsolete attempts',async t=>{
  const app=await loadApp();
  t.after(app.close);
  const result=app.evaluate(`(() => {
    const node={id:'review'};
    const run={workflowSnapshot:{nodes:[{id:'tests',type:'script'},{id:'other-test',type:'script'},node],edges:[{source:'tests',target:'review'}]},nodes:{tests:{status:'succeeded',attempt:2,output:'<img>'},'other-test':{status:'failed'}},telemetry:[{category:'verification',nodeId:'tests',name:'process.finished',attempt:1,attributes:{gateName:'old-test'}}]};
    const html=approvalTestEvidenceHTML(run,node);
    run.nodes.tests.status='running';
    return [html,approvalTestEvidenceHTML(run,node)];
  })()`);
  assert.match(result[0],/passed/);
  assert.match(result[0],/&lt;img&gt;/);
  assert.doesNotMatch(result[0],/old-test|other-test/);
  assert.doesNotMatch(result[1],/passed|failed/);
});
