import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp,settle} from '../lib/load-app.mjs';

const route='/api/runs/demo/workspace/diff';
const patch='diff --git a/app.go b/app.go\n--- a/app.go\n+++ b/app.go\n@@ -1 +1 @@\n-old\n+new\n';
const repo={
  repositoryId:'api',repository:'example',workBranch:'feature/change',targetBranch:'main',
  headSha:'a'.repeat(40),targetSha:'b'.repeat(40),mergeBase:'c'.repeat(40),remoteHead:'d'.repeat(40),
  checkedAt:'2026-01-01T09:10:11Z',uncommitted:2,untracked:1,filtered:1,
  files:[
    {path:'app.go',status:'M',added:1,deleted:1},
    {path:'next.go',from:'previous.go',status:'R',added:2,deleted:0},
    {path:'data.bin',status:'A',binary:true,added:0,deleted:0}
  ]
};
const response=section=>({runId:'demo',base:'target',repositories:[section]});
const working=(scope,section={})=>({runId:'demo',base:'working',scope,repositories:[{
  repositoryId:'api',repository:'example',workBranch:'feature/change',scope,headSha:repo.headSha,
  state:(scope==='staged'?'1':'2').repeat(64),files:[],...section
}]});

test('target inventory is separate from patch pages, legacy comparison requires an explicit switch',async t=>{
  const app=await loadApp();
  t.after(app.close);
  const $=selector=>app.document.querySelector('#artifactPreview '+selector);
  let pages=0;
  app.router.get(route,call=>{
    const q=call.url.searchParams;
    if(q.get('base')==='recorded')return [{repository:'example',diff:patch.replaceAll('app.go','upstream.go')}];
    if(q.get('base')==='working')return working(q.get('scope'));
    assert.equal(q.get('base'),'target');
    pages++;
    if(!q.has('offset'))return response({...repo,diff:patch.slice(0,-5),nextOffset:patch.length-5,truncated:true});
    assert.equal(q.get('targetSha'),repo.targetSha);
    assert.equal(q.get('headSha'),repo.headSha);
    assert.equal(q.get('repositoryId'),'api');
    assert.equal(q.get('offset'),String(patch.length-5));
    return response({...repo,diff:patch.slice(-5),truncated:true});
  });
  await app.evaluate("previewReviewDiff('demo')");
  assert.equal(pages,1);
  assert.match($('.review-diff-summary').textContent,/3 个文件.*\+3.*−1/);
  assert.match($('.artifact-body').textContent,/previous.go → next.go/);
  assert.match($('.artifact-body').textContent,/1 个未跟踪文件/);
  assert.match($('.artifact-body').textContent,/已排除 1 条/);
  assert.match($('.artifact-body').textContent,/不是远端 PR/);
  assert.match($('.artifact-body').textContent,/main@bbbbbbbb/);
  assert.doesNotMatch($('.artifact-body').textContent,/upstream.go/);
  $('[data-review-more]').click();await settle();
  assert.equal(pages,2);
  assert.match($('.artifact-body').textContent,/new/);
  assert.equal($('[data-review-more]'),null);
  $('[data-review-switch]').click();await settle();
  assert.match($('.artifact-body').textContent,/upstream.go/);
  assert.match(app.document.querySelector('#artifactPreviewHeading').textContent,/可能包含同步的上游变更/);
});

test('never label absent proof as clean, never join different revisions',async t=>{
  const app=await loadApp();
  t.after(app.close);
  const body=()=>app.document.querySelector('#artifactPreview').textContent;
  let data=response({repository:'example',problem:'runner_unavailable'});
  app.router.get(route,call=>call.url.searchParams.get('base')==='working'?working(call.url.searchParams.get('scope')):data);
  const preview=()=>app.evaluate("previewReviewDiff('demo')");
  await preview();
  assert.match(body(),/Runner/);
  assert.doesNotMatch(body(),/没有已提交/);
  data=response({...repo,diff:patch,nextOffset:patch.length,truncated:true});
  await preview();
  await app.evaluate("recheckViewedReview('demo')");
  data=response({...repo,headSha:'e'.repeat(40),diff:patch.replace('new','wrong-page')});
  app.document.querySelector('[data-review-more]').click();await settle();
  assert.doesNotMatch(body(),/wrong-page/);
  await assert.rejects(app.evaluate("recheckViewedReview('demo')"),/版本已变化/);
  await preview();
  assert.match(body(),/与上次查看的版本不同/);
  data=[{repository:'example',diff:patch}];
  await preview();
  assert.match(body(),/未返回目标版本/);
  assert.doesNotMatch(body(),/app.go/);
});

test('staged and unstaged are distinct, and same-HEAD working changes invalidate approval',async t=>{
  const app=await loadApp();t.after(app.close);
  const $=selector=>app.document.querySelector('#artifactPreview '+selector);
  const stagedPatch=patch.replaceAll('app.go','staged.go').replace('+new','+stage-only-value');
  const unstagedPatch=patch.replaceAll('app.go','draft.go').replace('+new','+unstaged-value');
  let stage=working('staged',{diff:stagedPatch,files:[{path:'staged.go',status:'M',added:1,deleted:1}]});
  const unstaged=working('unstaged',{diff:unstagedPatch,files:[{path:'draft.go',status:'A',added:1,deleted:0}]});
  app.router.get(route,call=>{
    const q=call.url.searchParams;
    if(q.get('base')==='working')return q.get('scope')==='staged'?stage:unstaged;
    return response({...repo,diff:patch});
  });
  await app.evaluate("previewReviewDiff('demo')");
  assert.match($('.artifact-body').textContent,/共同基点到工作提交/);
  assert.match($('.artifact-body').textContent,/stage-only-value/);
  assert.equal($('.review-diff-unstaged').open,false);
  assert.match($('.review-diff-unstaged').textContent,/unstaged-value/);
  assert.doesNotMatch($('.artifact-body').textContent,/upstream.go/);
  $('[data-review-filter="staged"]').click();
  assert.match($('.artifact-body').textContent,/stage-only-value/);
  assert.doesNotMatch($('.artifact-body').textContent,/unstaged-value/);
  $('[data-review-filter="unstaged"]').click();
  assert.match($('.artifact-body').textContent,/unstaged-value/);
  assert.doesNotMatch($('.artifact-body').textContent,/stage-only-value/);
  await app.evaluate("recheckViewedReview('demo')");
  stage=working('staged',{state:'3'.repeat(64),diff:stagedPatch,files:[{path:'staged.go',status:'M',added:1,deleted:1}]});
  await assert.rejects(app.evaluate("recheckViewedReview('demo')"),/工作区变更已变化/);
});

test('working patch pages retain their state and reject a changed snapshot',async t=>{
  const app=await loadApp();t.after(app.close);
  const $=selector=>app.document.querySelector('#artifactPreview '+selector);
  const stagePatch=patch.replaceAll('app.go','staged.go').replace('+new','+loaded-tail');
  const cut=stagePatch.length-7;
  let changed=false,requests=0;
  app.router.get(route,call=>{
    const q=call.url.searchParams;
    if(q.get('base')!=='working')return response({...repo,diff:patch});
    if(q.get('scope')==='unstaged')return working('unstaged');
    if(!q.has('offset'))return working('staged',{diff:stagePatch.slice(0,cut),nextOffset:cut,truncated:true,files:[{path:'staged.go',status:'M',added:1,deleted:1}]});
    requests++;
    assert.equal(q.get('state'),'1'.repeat(64));
    assert.equal(q.get('headSha'),repo.headSha);
    return working('staged',{state:(changed?'3':'1').repeat(64),diff:stagePatch.slice(cut),truncated:true,files:[{path:'staged.go',status:'M',added:1,deleted:1}]});
  });
  await app.evaluate("previewReviewDiff('demo')");
  $('[data-review-filter="staged"]').click();
  changed=true;
  $('[data-working-more]').click();await settle();
  assert.equal(requests,1);
  assert.doesNotMatch($('.artifact-body').textContent,/loaded-tail/);
  changed=false;
  $('[data-working-more]').click();await settle();
  assert.equal(requests,2);
  assert.match($('.artifact-body').textContent,/loaded-tail/);
  assert.equal($('[data-working-more]'),null);
});

test('approve sends the staged state even if the target is unverified; unstaged drafts are not a gate',async t=>{
  const app=await loadApp();t.after(app.close);
  let draft='1',posted;
  app.router.get(route,call=>{
    const q=call.url.searchParams;
    if(q.get('base')==='target')return response({repositoryId:'api',repository:'example',problem:'target_unavailable'});
    return q.get('scope')==='staged'?working('staged'):working('unstaged',{state:draft.repeat(64)});
  });
  app.router.post('/api/runs/demo/approve',call=>{posted=call.body;return {ok:true}});
  await app.evaluate("previewReviewDiff('demo')");
  assert.match(app.document.querySelector('#artifactPreview').textContent,/无法核实交付目标/);
  draft='2';
  await app.evaluate("runAction('demo','approve',{nodeId:'accept'})");
  assert.deepEqual(JSON.parse(JSON.stringify(posted)).reviewedCode,{api:'1'.repeat(64)});
});
