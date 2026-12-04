import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp} from '../lib/load-app.mjs';

const workflow={id:'custom-user-workflow-aria',name:'规则',projectId:'project-1',
  description:'Tài liệu do người dùng tạo',status:'published',nodes:[],edges:[],tags:[]};
const labels={
  vi:['Mở trình thiết kế quy trình: 规则','Sử dụng mẫu chung: 规则'],
  en:['Open workflow designer: 规则','Use generic template: 规则'],
  zh:['打开流程设计器：规则','使用通用模板：规则'],
};

for(const [lang,expected] of Object.entries(labels)){
 test('SOP project/shared/generic card aria labels in '+lang+' localize UI while preserving dictionary-colliding user names',async t=>{
  const app=await loadApp({locale:lang});t.after(app.close);
  const project=app.evaluate('projectSOPCard('+JSON.stringify(workflow)+')');
  const shared=app.evaluate('sharedSOPCard('+JSON.stringify({...workflow,shared:true})+')');
  const generic=app.evaluate('genericSOPCard('+JSON.stringify({...workflow,generic:true})+')');
  for(const [kind,html,label] of [
   ['project',project,expected[0]],['shared',shared,expected[0]],['generic',generic,expected[1]]
  ]){
   assert.ok(html.includes('data-i18n-aria-skip aria-label="'+label+'"'),kind+': '+html);
   assert.ok(html.includes('data-i18n-skip title="规则">规则</h3>'),kind+' title raw');
   assert.doesNotMatch(html,/aria-label="[^"]*Quy tắc[^"]*"/u,kind+' must not translate source name');
  }
  assert.equal(workflow.name,'规则');
 });
}

test('SOP step previews, waiting KPI and readiness details protect custom node, role and runner names',async t=>{
 const app=await loadApp({locale:'vi'});t.after(app.close);
 const w={...workflow,nodes:[{id:'n1',name:'规则',type:'agent',position:{x:0,y:0}}],edges:[]};
 const preview=app.evaluate('sopStepPreview('+JSON.stringify(w)+')');
 assert.ok(preview.includes('class="sop-step-preview" data-i18n-skip title="规则">规则</div>'),preview);
 const steps=app.evaluate('workflowStepsHTML('+JSON.stringify(w)+')');
 assert.ok(steps.includes('<li data-i18n-skip>规则</li>'),steps);
 const waiting=app.evaluate('sopWaitingKpi('+JSON.stringify(w)+',2)');
 assert.ok(waiting.includes('data-i18n-aria-skip aria-label="Xem 2 lượt chạy đang chờ xác nhận của 规则"'),waiting);
 const check={target:'runner',machine:'规则',responsibleUser:'规则',repositories:['规则'],
  steps:[{id:'n1',name:'规则',type:'agent',role:'规则',executor:{name:'规则',configured:true}}],
  warnings:[],requirementChecks:[]};
 const details=app.evaluate('workflowReadinessDetails('+JSON.stringify(w)+','+JSON.stringify(check)+')');
 assert.ok(details.includes('<dd data-i18n-skip>规则</dd>'),details);
 assert.ok(details.includes('<li data-i18n-skip>规则 · 规则 · 规则'),details);
});
