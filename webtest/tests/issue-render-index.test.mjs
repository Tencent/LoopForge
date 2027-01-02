import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('list, dashboard and scalar issue lookups agree on relationships and activity', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = structuredClone(app.evaluate(`(() => {
    const parent={id:'p',projectId:'one',status:'todo',dependsOn:['done','other','missing','d','p']};
    const child={id:'c',projectId:'one',parentId:'p',status:'todo',number:2};
    const d={id:'d',projectId:'one',status:'todo',clarification:{status:'analyzing'}};
    state.data.projects=[{id:'one'},{id:'two'}];
    state.data.issues=[parent,child,d,
      {id:'other',projectId:'two',parentId:'p',number:8},
      {id:'cancel',projectId:'one',parentId:'p',status:'cancelled',number:1},
      {id:'done',projectId:'one',status:'completed'},
      {id:'old',projectId:'one',latestTaskId:'legacy'}];
    state.data.tasks=[
      {id:'a',issueId:'c',runId:'first',status:'completed'},
      {id:'b',issueId:'c',runId:'wait',status:'running'},
      {id:'legacy',runId:'first'}];
    state.data.runs=[
      {id:'first',status:'succeeded',executionContext:{issueId:'c'}},
      {id:'live',status:'running',executionContext:{issueId:'old'}},
      {id:'wait',status:'waiting',executionContext:{issueId:'c'}},
      {id:'nested',status:'failed',executionContext:{issueId:'p',parentRunId:'first'}}];
    const read=()=>({
      children:issueChildren(parent).map(c=>c.id),
      blocked:issueUnmetPrerequisites(parent).map(d=>d.issue.id),
      rows:state.data.issues.map(i=>[
        i.id, latestIssueTask(i)?.id, issueExecution(i).run?.id, issueClarifying(i.id),
        issueCurrentStage(i).key, issueNeedsMe(i), issueRunHealth(i), clientIssueLanes(i)
      ]),
      order:filteredIssues().map(i=>i.id)
    });
    const scalar=read(),indexed=withIssueRenderIndex(read);
    return {scalar,indexed};
  })()`));
  assert.deepEqual(result.indexed, result.scalar);
  assert.deepEqual(result.indexed.children, ['cancel','c']);
  assert.deepEqual(result.indexed.blocked, ['d','c']);
  assert.deepEqual(result.indexed.rows[1].slice(1,3), ['b','wait']);
  assert.equal(result.indexed.rows[6][2], 'first');
});

test('a failed render cannot retain old relationships, tasks or clarification state', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const seen = structuredClone(app.evaluate(`(() => {
    const rows=state.data.issues=[{id:'p',projectId:'a'},{id:'c',parentId:'p',projectId:'a'}];
    const tasks=state.data.tasks=[];
    const read=()=>[issueChildren(rows[0]).length,latestIssueTask(rows[0])?.id,issueClarifying('c')];
    const out=[];
    try {
      withIssueRenderIndex(()=>{
        out.push(read());
        throw new Error('abandon this paint');
      });
    } catch (e) { if(e.message!=='abandon this paint')throw e }
    rows[1]={id:'c',projectId:'b',clarification:{status:'analyzing'}};
    tasks.push({id:'second',issueId:'p'});
    out.push(read(),withIssueRenderIndex(read));
    return out;
  })()`));
  assert.deepEqual(seen, [[1,undefined,false],[0,'second',true],[0,'second',true]]);
});

test('issue badges and ordering do not rescan the entire snapshot per issue', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const counts = structuredClone(app.evaluate(`(() => {
    let reads=0;
    const track=rows=>new Proxy(rows,{get(target,key,receiver){
      if(typeof key==='string'&&/^\\d+$/.test(key))reads++;
      return Reflect.get(target,key,receiver);
    }});
    state.data.projects=[{id:'p'}];
    state.projectFilter='p';
    const cases=Array.from({length:300},(_,i)=>({id:'i'+i,number:i+1,projectId:'p',status:'todo'}));
    state.data.issues=track(cases);
    state.data.tasks=track(cases.map((i,n)=>({id:'t'+n,issueId:'unrelated'+n})));
    state.data.runs=track(cases.map((i,n)=>({id:'r'+n,executionContext:{issueId:'unrelated'+n}})));
    return withIssueRenderIndex(()=>{
      const result=filteredIssues();
      return {length:result.length,first:result[0]?.id,reads};
    });
  })()`));
  assert.equal(counts.length,300);
  assert.equal(counts.first,'i299');
  assert.ok(counts.reads <= 300 * 6, 'expected a bounded number of passes, saw ' + counts.reads);
});
