import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp,settle} from '../lib/load-app.mjs';
test('refresh warns for an unsaved project rule but not a clean rule',async t=>{
 const app=await loadApp();t.after(app.close);await app.evaluate("switchView('rules')");
 app.evaluate("state.selectedAsset='rule-1';state.assetDirty=true");
 const dirty=new app.window.Event('beforeunload',{cancelable:true});app.window.dispatchEvent(dirty);
 assert.equal(dirty.defaultPrevented,true);
 app.evaluate('state.assetDirty=false');const clean=new app.window.Event('beforeunload',{cancelable:true});app.window.dispatchEvent(clean);
 assert.equal(clean.defaultPrevented,false);
});
