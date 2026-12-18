import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('script node keepProcesses checkbox writes the flag into the workflow node', async (t) => {
  const app = await loadApp(); t.after(app.close);
  app.evaluate(`switchView('flow');state.workflow={id:'keep-flow',projectId:'project-1',name:'Keep flow',nodes:[
    {id:'serve',name:'Serve',type:'script',position:{x:20,y:30}}
  ],edges:[]};
  state.selectedNode='serve';renderProperties()`);
  const box = app.document.querySelector('#properties [data-p="keepProcesses"]');
  assert.ok(box, 'keepProcesses checkbox renders in the script properties pane');
  assert.equal(box.checked, false);
  box.checked = true;
  box.dispatchEvent(new app.window.Event('input'));
  assert.equal(app.evaluate(`state.workflow.nodes[0].keepProcesses`), true);
  // Undo restores the unflagged node.
  assert.equal(app.evaluate(`flowHistory.undo()`), true);
  assert.equal(app.evaluate(`!!state.workflow.nodes[0].keepProcesses`), false);
});
