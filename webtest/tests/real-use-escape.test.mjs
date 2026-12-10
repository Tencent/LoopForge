import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp,settle} from '../lib/load-app.mjs';
test('Escape from a nested code editor keeps the role editor and its draft open',async t=>{
 const app=await loadApp();t.after(app.close);
 app.evaluate("openAgentWizard(state.data.agents[0]);openCodeEditorModal({value:'test -f report.md'})");
 const parent=app.document.querySelector('#agentModal');assert.equal(parent.classList.contains('open'),true);
 const e=app.document.querySelector('#codeEditorTextarea');e.focus();e.dispatchEvent(new app.window.KeyboardEvent('keydown',{key:'Escape',bubbles:true,cancelable:true}));
 assert.equal(app.document.querySelector('#codeEditorModal').classList.contains('open'),false);
 assert.equal(parent.classList.contains('open'),true);
});
