import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp} from '../lib/load-app.mjs';

for (const mode of ['inline','trigger']) test(`HuiSelect ${mode}: delayed ancestor scroll does not close an anchored panel`,async t=>{
 const app=await loadApp();t.after(app.close);
 const {document,window}=app;
 const scroller=document.createElement('div');
 scroller.innerHTML='<select><option value="a">A</option><option value="b">B</option></select>';
 document.body.append(scroller);
 const select=scroller.querySelector('select');
 const api=mode==='trigger'?window.HuiSelect.enhance(select):null;
 const open=()=>api?api.trigger.click():select.dispatchEvent(new window.MouseEvent('mousedown',{bubbles:true,cancelable:true,button:0}));
 const isOpen=()=>!!document.querySelector('.hui-select-panel.is-open');
 const scroll=()=>scroller.dispatchEvent(new window.Event('scroll'));
 // Browser scrollIntoView may update this offset before the click but deliver
 // its queued scroll event only after the panel has been placed.
 scroller.scrollTop=51;
 open();assert.equal(isOpen(),true);
 scroll();assert.equal(isOpen(),true,'a queued scroll event at the same offset must not close the panel');
 scroller.scrollTop=52;
 scroll();assert.equal(isOpen(),false,'real movement still closes the panel');
 open();assert.equal(isOpen(),true);
 document.body.dispatchEvent(new window.Event('pointerdown',{bubbles:true}));
 assert.equal(isOpen(),false,'outside click still closes the panel');
});
