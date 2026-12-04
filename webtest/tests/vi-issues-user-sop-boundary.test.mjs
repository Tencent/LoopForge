import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp} from '../lib/load-app.mjs';

test('Issue SOP cell preserves user-named workflow matching a Chinese translation key',async t=>{
 const app=await loadApp({locale:'vi'});t.after(app.close);
 app.evaluate('state.data.workflows.push({id:"custom-sop-1",name:"规则",projectId:"project-1",nodes:[],edges:[]})');
 const html=app.evaluate('issueRow({id:"issue-custom",title:"Task",workflowId:"custom-sop-1",projectId:"project-1",status:"open",priority:"medium"})');
 assert.ok(html.includes('<div class="issue-workflow-cell" data-i18n-skip title="规则">规则'),html);
});
