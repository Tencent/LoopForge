import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp,settle} from '../lib/load-app.mjs';

const expected={status:'waiting_approval',attempt:3,reworkCount:1};
function run(id){
  return {id,status:'waiting',nodes:{gate:{...expected}},
    workflowSnapshot:{nodes:[{id:'edit',type:'agent'},{id:'gate',type:'approval',rejectTo:'edit'}]}};
}

for(const action of ['approve','reject']){
  test(`${action} uses the displayed attempt even if cached data advances`,async t=>{
    const app=await loadApp();
    t.after(app.close);
    app.evaluate(`
      state.activeRun=${JSON.stringify(run('old'))};
      state.data.runs=[state.activeRun];
      window.stampHost=document.createElement('div');
      stampHost.innerHTML=humanDecisionPanelHTML('old','gate',state.activeRun.nodes.gate,state.activeRun.workflowSnapshot.nodes[1],state.activeRun.workflowSnapshot.nodes,state.activeRun);
      bindWaitingActions(stampHost);
      state.activeRun.nodes.gate.attempt++;
      afPrompt=async()=> 'please change';
      renderApprovals=async()=>{};
    `);
    app.window.stampHost.querySelector('[data-'+action+']').click();
    await settle();
    const call=app.router.calls.find(c=>c.path==='/api/runs/old/'+action);
    assert.deepEqual(call?.body.expected,expected);
  });

  test(`bulk ${action} captures attempts before confirmation and never carries selection over`,async t=>{
    const app=await loadApp();
    t.after(app.close);
    const items=[run('one'),run('two')];
    app.evaluate(`
      state.approvalItems=${JSON.stringify(items)};
      state.data.runs=state.approvalItems;
      state.approvalItems.forEach(r=>approvalSelection().add(approvalItemKey(r)));
      afConfirm=afPrompt=async()=>{
        state.approvalItems[0].nodes.gate.attempt++;
        state.approvalItems[1].nodes.gate.reworkCount++;
        window.stillSelected=approvalSelectedRuns(state.approvalItems).length;
        return 'confirmed';
      };
      renderApprovals=async()=>{};
    `);
    await app.evaluate(action==='approve'?'batchApproveApprovals()':'batchRejectApprovals()');
    assert.equal(app.window.stillSelected,0);
    const calls=app.router.calls.filter(c=>c.path.endsWith('/'+action));
    assert.deepEqual(calls.map(c=>c.body.expected),[expected,expected]);
  });
}
