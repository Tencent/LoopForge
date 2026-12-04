import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

// A shipped public template carries stable stage IDs and Chinese names in the
// API. Those identities are data; only their display copy may be localized.
const stages=[
  ['clarify','需求定型','Chốt yêu cầu','Requirement scoping'],
  ['design','方案设计','Thiết kế giải pháp','Solution design'],
  ['implement','开发实现','Triển khai','Implementation'],
  ['review','独立评审','Rà soát độc lập','Independent review'],
  ['accept','人工验收','Nghiệm thu thủ công','Human acceptance'],
];
const originalDescription='后端需求从需求定型到独立评审与交付。';
function workflow({generic=true,id='generic-backend-delivery',tags=['public']}={}){
  return {
    id,projectId:generic?'':'project-1',generic,tags,
    name:generic?'通用后端交付 LOOP':'后端交付 LOOP',
    description:originalDescription,owner:'LoopForge',status:'published',
    nodes:stages.map(([nodeId,name],index)=>({
      id:nodeId,name,type:nodeId==='accept'?'approval':'agent',
      agentId:nodeId==='accept'?'':'generic-backend-delivery-'+nodeId,
      position:{x:100+index*250,y:100}
    })),
    edges:stages.slice(1).map(([target],index)=>({
      id:'e-'+index,source:stages[index][0],target
    }))
  };
}
function asDOM(app,markup){
  const host=app.document.createElement('div');
  host.innerHTML=markup;
  return host;
}

for(const [lang,index] of [['vi',2],['en',3],['zh',1]]){
  test('public seed and adopted copy localize SOP card steps, tooltip and preflight in '+lang,async t=>{
    const app=await loadApp({locale:lang});
    t.after(app.close);
    for(const source of [workflow(),workflow({
      generic:false,id:'adopted-backend',
      tags:['generic-source:generic-backend-delivery']
    })]){
      const raw=JSON.stringify(source);
      const html=app.evaluate('sopCatalogCard('+raw+',new Map(),[])');
      const card=asDOM(app,html);
      const preview=card.querySelector('.sop-step-preview');
      const expected=stages.slice(0,3).map(s=>s[index]).join(' · ')+' · '+
        {vi:'tổng cộng 5 bước',en:'5 steps total',zh:'等 5 步'}[lang];
      assert.equal(preview?.textContent,expected,'card stage preview must be localized');
      assert.equal(preview?.getAttribute('title'),expected,'hover tooltip must match visible steps');
      assert.equal(card.querySelector('p[data-i18n-skip]')?.getAttribute('title'),
        {vi:'Đưa yêu cầu backend từ bước làm rõ đến rà soát độc lập và bàn giao.',
         en:'Take backend requirements from scoping through independent review to delivery.',
         zh:originalDescription}[lang],
        'default seed description in both template and adopted copy must be localized');
      const steps=asDOM(app,app.evaluate('workflowStepsHTML('+raw+')'));
      assert.deepEqual([...steps.querySelectorAll('li')].map(x=>x.textContent.trim()),
        stages.map(s=>s[index]+(s[0]==='accept'?' ('+
          {vi:'xác nhận thủ công',en:'human confirmation',zh:'人工确认'}[lang]+')':'')),
        'pre-run sequence should display localized names without changing graph IDs');
      assert.equal(source.nodes[0].id,'clarify');
      assert.equal(source.nodes[0].name,'需求定型');
      assert.equal(source.description,originalDescription);
    }
  });
}

test('nonseed and user-edited Chinese stage names stay intact and HTML-escaped',async t=>{
  const app=await loadApp({locale:'vi'});
  t.after(app.close);
  const unverified=workflow({generic:false,id:'user-workflow',tags:[]});
  const modified=workflow({generic:false,id:'adopted-edited',tags:['generic-source:generic-backend-delivery']});
  modified.nodes[0].name='规则 <script>alert(1)</script>';
  modified.description='用户写的描述 <img src=x onerror=alert(1)>';
  for(const [wf,want] of [[unverified,'需求定型'],[modified,'规则 <script>alert(1)</script>']]){
    const card=asDOM(app,app.evaluate('sopCatalogCard('+JSON.stringify(wf)+',new Map(),[])'));
    assert.ok(card.querySelector('.sop-step-preview').textContent.includes(want),
      'user-provided stage names must never be translated');
    assert.ok(card.querySelector('.sop-step-preview').getAttribute('title').includes(want));
    assert.equal(card.querySelectorAll('script,img').length,0,'HTML must not execute or inject elements');
  }
  const card=asDOM(app,app.evaluate('sopCatalogCard('+JSON.stringify(modified)+',new Map(),[])'));
  assert.equal(card.querySelector('p[data-i18n-skip]').textContent,modified.description);
  assert.equal(card.querySelector('p[data-i18n-skip]').getAttribute('title'),modified.description);
  assert.equal(modified.nodes[0].name,'规则 <script>alert(1)</script>');
});

test('asynchronous preflight refresh keeps verified seed stage translations',async t=>{
  const app=await loadApp({locale:'vi'});
  t.after(app.close);
  const source=workflow();
  const check={
    workflowId:source.id,responsibleUser:'Người kiểm tra',
    target:'cloud',machine:'',repositories:[],
    steps:source.nodes,edges:source.edges,
    executors:[],requirementChecks:[],warnings:[]
  };
  await app.evaluate(`(async()=>{
    const host=document.createElement('section');
    document.body.append(host);
    await renderWorkflowStartPreflight(host,${JSON.stringify(source)},{
      showSteps:true,
      loadCheck:async()=>(${JSON.stringify(check)})
    });
    window.__seedPreflightHTML=host.innerHTML;
    host.remove();
  })()`);
  const view=asDOM(app,app.evaluate('window.__seedPreflightHTML'));
  const steps=[...view.querySelectorAll('[data-preflight-steps] li')].map(li=>li.textContent.trim());
  assert.deepEqual(steps,stages.map(s=>s[2]+(s[0]==='accept'?' (xác nhận thủ công)':'')),
    'backend preflight must retain template provenance when refreshing its graph');
  const roleNames=[...view.querySelectorAll('.sop-readiness-roles li')]
    .map(li=>li.textContent.trim());
  assert.ok(roleNames.some(value=>value.startsWith('Chốt yêu cầu ·')),
    'the executor summary must also use the same verified seed stage labels');
});
