import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

// Issue #2: in A → G → B, G may only reject to A.
test('the failure route only offers and accepts upstream nodes', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`(() => {
    switchView('flow');
    state.workflow={id:'reject-flow',projectId:'project-1',name:'打回',status:'draft',version:1,sandboxProfileId:'sandbox-1',
      nodes:[
        {id:'a',name:'实现',type:'script',script:'true',position:{x:20,y:30}},
        {id:'g',name:'请确认验收报告',type:'approval',onFailure:'reject',rejectTo:'',position:{x:320,y:30}},
        {id:'b',name:'完成验收',type:'script',script:'true',position:{x:620,y:30}},
        {id:'x',name:'不相连',type:'script',script:'true',position:{x:620,y:230}}
      ],edges:[{id:'e1',source:'a',target:'g',when:'success'},{id:'e2',source:'g',target:'b',when:'success'}]};
    state.workflowDirty=false;state.flowWantReject=true;state.selectedNode='g';renderCanvas();renderProperties();
    const options=[...document.querySelectorAll('#rejectTarget option')].map(o=>o.value).filter(Boolean);
    const g=state.workflow.nodes[1];
    const down=setRejectTo('g','b'),self=setRejectTo('g','g'),loose=setRejectTo('g','x');
    const connectDown=flowConnectCheck(g,state.workflow.nodes[2],'reject');
    const up=setRejectTo('g','a');
    g.rejectTo='b';
    const diag=flowDiagnostics().filter(d=>d.level==='error').map(d=>d.detail);
    renderProperties();
    const stale=document.querySelector('#rejectTarget option[value="b"]');
    return {options,down,self,loose,up,connectDown,diag,stale:stale&&{disabled:stale.disabled,text:stale.textContent}};
  })()`);
  assert.deepEqual([...result.options], ['a'], 'only the upstream node is offered');
  assert.equal(result.down, false);
  assert.equal(result.self, false);
  assert.equal(result.loose, false);
  assert.equal(result.up, true);
  assert.equal(result.connectDown.ok, false);
  assert.match(result.connectDown.why, /上游/);
  assert.ok(result.diag.some(d => /上游/.test(d)), 'the structure check reports a downstream target');
  assert.equal(result.stale.disabled, true, 'an old downstream target shows but cannot be picked again');
  assert.match(result.stale.text, /不在上游/);
});
