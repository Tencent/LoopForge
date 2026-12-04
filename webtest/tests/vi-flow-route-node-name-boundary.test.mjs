import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {runInNewContext} from 'node:vm';

const source=readFileSync(new URL('../../web/app/flows.js',import.meta.url),'utf8');
const start=source.indexOf('function flowRoutingPane(');
const end=source.indexOf('\nfunction renderProperties(',start);
assert.ok(start>=0&&end>start,'routing renderer exists');

test('routing UI protects dictionary-colliding user step names without mutating IDs or data',()=>{
  const state={workflow:{id:'custom',nodes:[
    {id:'source',name:'Bắt đầu',type:'agent'},
    {id:'target',name:'规则 <script>',type:'agent'},
    {id:'other',name:'项目',type:'agent'}
  ],edges:[
    {id:'edge-1',source:'source',target:'target'},
    {id:'edge-2',source:'source',target:'other'}
  ]}};
  const before=JSON.stringify(state.workflow);
  const escapeHTML=value=>String(value??'').replace(/[&<>"']/g,ch=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[ch]));
  const context={state,escapeHTML,flowRouteOptionAllowed:()=>true,flowHasConditionalAncestor:()=>false,result:''};
  runInNewContext(source.slice(start,end)+'\nresult=flowRoutingPane(state.workflow.nodes[0]);',context);
  const html=context.result;
  assert.match(html,/<option data-i18n-skip value="target"[^>]*>规则 &lt;script&gt;<\/option>/);
  assert.match(html,/<option data-i18n-skip value="other"[^>]*>项目<\/option>/);
  assert.match(html,/<label>→ <span data-i18n-skip>规则 &lt;script&gt;<\/span><\/label>/);
  assert.match(html,/<label>→ <span data-i18n-skip>项目<\/span><\/label>/);
  assert.doesNotMatch(html,/<script>/,'untrusted step name is escaped');
  assert.equal(JSON.stringify(state.workflow),before,'localized display never persists user data');
});


test('reject-target options preserve custom and stale node names with source-localized hints',()=>{
  const begin=source.indexOf('    const stale=n.rejectTo');
  const end=source.indexOf('\n    const fail=',begin);
  assert.ok(begin>=0&&end>begin,'reject-target selector renderer exists');
  const escapeHTML=value=>String(value??'').replace(/[&<>"']/g,ch=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[ch]));
  const workflow={nodes:[{id:'source',name:'Nguồn'},{id:'target',name:'规则 <script>'}]};
  for(const stale of [false,true]){
    const n={id:'source',rejectTo:'target'};
    const context={n,state:{workflow},escapeHTML,result:'',
      flowRejectTargetOK:()=>!stale,flowRejectTargets:()=>stale?[]:[workflow.nodes[1]],
      sopSeedNodeDisplayName:node=>node.name,
      lfT:(zh,en,vi)=>vi??en??zh};
    runInNewContext(source.slice(begin,end)+"\nresult=targets;",context);
    const html=context.result;
    assert.match(html,stale
      ? /<option data-i18n-skip value="target" selected disabled>规则 &lt;script&gt; \(không ở phía trước, hãy chọn bước khác\)<\/option>/
      : /<option data-i18n-skip value="target" selected>规则 &lt;script&gt;<\/option>/);
    assert.doesNotMatch(html,/<script>/);
    assert.equal(workflow.nodes[1].name,'规则 <script>');
    assert.equal(n.rejectTo,'target','route saves only the ID');
  }
});

test('gate connection names are protected while system labels remain localizable',()=>{
  const begin=source.indexOf('function flowGateConnectionList(');
  const end=source.indexOf('\nfunction flowDiagnostics(',begin);
  assert.ok(begin>=0&&end>begin,'gate connection renderer exists');
  const escapeHTML=value=>String(value??'').replace(/[&<>"']/g,ch=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[ch]));
  const context={escapeHTML,result:''};
  runInNewContext(source.slice(begin,end)+"\nresult=flowGateConnectionList([['Bước đích','规则 <script>']]);",context);
  assert.match(context.result,/<dt>Bước đích<\/dt><dd data-i18n-skip>规则 &lt;script&gt;<\/dd>/);
  assert.doesNotMatch(context.result,/<script>/);
});
