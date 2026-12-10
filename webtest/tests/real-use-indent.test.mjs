import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp,settle} from '../lib/load-app.mjs';
test('Tab and Shift+Tab indent the selected script block without deleting it',async t=>{
 const app=await loadApp();t.after(app.close);
 const original="if True:\n  print(1)\n  print(2)";
 app.evaluate(`openCodeEditorModal({value:${JSON.stringify(original)},language:'python'})`);
 const e=app.document.querySelector('#codeEditorTextarea');e.focus();e.setSelectionRange(0,e.value.length);
 e.dispatchEvent(new app.window.KeyboardEvent('keydown',{key:'Tab',bubbles:true,cancelable:true}));
 assert.equal(e.value,'  if True:\n    print(1)\n    print(2)');
 e.dispatchEvent(new app.window.KeyboardEvent('keydown',{key:'Tab',shiftKey:true,bubbles:true,cancelable:true}));
 assert.equal(e.value,'if True:\n  print(1)\n  print(2)');
});
