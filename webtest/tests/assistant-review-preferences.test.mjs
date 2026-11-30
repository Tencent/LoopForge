import test from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { JSDOM } from 'jsdom';
import { settle } from '../lib/load-app.mjs';

const filename = fileURLToPath(new URL('../../web/app/assistant-settings.js', import.meta.url));
const source = readFileSync(filename, 'utf8');
const defaults = { proactiveRoles: false, proactiveSops: false, steerOnSend: false,
  workspaceDriver: '', instructions: '', approvalReviewMode: 'api',
  approvalReviewApi: { protocol: 'chat', baseUrl: 'https://gateway.example/v1', model: 'gpt-old', apiKeyConfigured: true } };
const catalog = { engines: [{id:'codex', name:'Codex', configured:true}, {id:'claude-code', name:'Claude Code', configured:true}, {id:'cursor', name:'Cursor', configured:false}],
  models: [{id:'codex:gpt-one', engine:'codex', name:'GPT One'}, {id:'codex:gpt-two', engine:'codex', name:'GPT Two'}, {id:'claude-code:claude-one', engine:'claude-code', name:'Claude One'}, {id:'cursor:unconfigured',engine:'cursor'}, {id:'default',engine:'codex'}] };

async function setup(t, saved = defaults, models = catalog) {
  const dom = new JSDOM('<main id="assistantContent"></main>', {url:'https://loopforge.example/', runScripts:'outside-only', pretendToBeVisual:true});
  t.after(() => dom.window.close());
  const w = dom.window, calls = [], notices = [];
  let prefs = structuredClone(saved), probe = async () => ({ models: [{id:'gpt-one', name:'First'}, {id:'claude-two', name:'Second'}] });
  // jsdom does not expose HTMLFormElement's browser named-property getter.
  // Bridge only that DOM surface, not any production validation or event handler.
  for (const name of ['proactiveRoles','proactiveSops','messageDuringGeneration','workspaceDriver','instructions','approvalReviewMode','approvalReviewModel','approvalReviewApiProtocol','approvalReviewApiBaseUrl','approvalReviewApiModel','approvalReviewApiKey','approvalReviewApiKeyClear']) {
    if (!(name in w.HTMLFormElement.prototype)) Object.defineProperty(w.HTMLFormElement.prototype,name,{configurable:true,get(){return this.elements.namedItem(name)}});
  }
  Object.assign(w, {state:{currentUser:{id:1}}, escapeHTML: value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c])),
    lfT:(zh,en,vi)=>vi??en??zh, toast:m=>notices.push(String(m)),
    AgentFlowAssistantModels:{catalog:()=>models,load:async()=>models},
    api:async (path,opts={})=>{const method=opts.method||'GET', body=opts.body?JSON.parse(opts.body):undefined;calls.push({path,method,body});
      if(path==='/api/assistant/approval-review/probe')return probe(body);
      assert.equal(path,'/api/assistant/preferences');
      if(method==='PUT'){prefs={...body};if(body.approvalReviewApi){const {apiKey,apiKeyClear,...config}=body.approvalReviewApi;prefs.approvalReviewApi={...config,apiKeyConfigured:!!apiKey||!apiKeyClear};}}
      return structuredClone(prefs);
    }});
  const run = s=>new vm.Script(s,{filename:s===source?filename:'assistant-review-test'}).runInContext(dom.getInternalVMContext());
  run(source); await run('loadAssistantSettings()');
  const el=id=>w.document.getElementById(id);
  const change=(id,value,event='input')=>{const input=el(id);input.value=value;input.dispatchEvent(new w.Event(event,{bubbles:true}));};
  const submit=()=>el('assistantPrefsForm').dispatchEvent(new w.Event('submit',{bubbles:true,cancelable:true}));
  return {w,el,change,submit,calls,notices,run,setProbe:fn=>probe=fn};
}

test('review API never reuses a saved secret across origins; valid replacement saves without exposing stored key', async t=>{
  const f=await setup(t);
  const key='assistantPrefsReviewApiKey', base='assistantPrefsReviewApiBaseUrl';
  assert.equal(f.el(key).value,''); assert.equal(f.el('assistantPrefsSave').disabled,true);
  f.change(base,'https://gateway.example/v2');
  assert.equal(f.run('assistantReviewApiKeyReuseState(assistantPrefsUI.saved,"chat","https://gateway.example/v2",false).reusable'),true);
  f.change(base,'https://other.example/v1'); f.submit(); await settle();
  assert.equal(f.calls.filter(c=>c.method==='PUT').length,0);
  assert.equal(f.w.document.activeElement.id,key);
  assert.match(f.notices.at(-1),/跨源/);
  f.el('assistantPrefsApiProbeBtn').click(); await settle();
  assert.equal(f.calls.filter(c=>c.path.endsWith('/probe')).length,0);
  f.change(base,'file:///etc/hosts'); f.change(key,'fixture-replacement'); f.submit(); await settle();
  assert.equal(f.calls.filter(c=>c.method==='PUT').length,0);
  assert.match(f.notices.at(-1),/http/);
  f.change(base,'https://other.example/v1'); f.el('assistantPrefsApiKeyClearBtn').click();
  assert.equal(f.el('assistantPrefsReviewApiKeyClear').value,'1');
  f.change(key,'fixture-replacement'); assert.equal(f.el('assistantPrefsReviewApiKeyClear').value,'0');
  f.submit(); await settle();
  const put=f.calls.filter(c=>c.method==='PUT').at(-1);
  assert.equal(put.body.approvalReviewApi.baseUrl,'https://other.example/v1');
  assert.equal(put.body.approvalReviewApi.apiKey,'fixture-replacement');
  assert.equal(put.body.approvalReviewApi.apiKeyClear,undefined);
  assert.equal(f.el(key).value,'');
  assert.equal(f.w.document.querySelector('#assistantContent').innerHTML.includes('fixture-replacement'),false);
  assert.equal(f.el('assistantPrefsSave').disabled,true);
});

test('review probe supports filtering, selection, retry and discards stale responses after endpoint change',async t=>{
  const f=await setup(t);const panel=()=>f.el('assistantPrefsApiProbePanel');
  f.el('assistantPrefsApiProbeBtn').click();await settle();
  assert.equal(panel().querySelectorAll('[data-api-model]').length,2);
  const req=f.calls.find(c=>c.path.endsWith('/probe'));
  assert.equal(req.body.baseUrl,'https://gateway.example/v1');assert.equal(req.body.apiKey,'');
  f.change('assistantPrefsApiProbeSearch','claude');
  assert.equal(panel().querySelector('[data-api-model="gpt-one"]').hidden,true);
  assert.equal(panel().querySelector('[data-api-model="claude-two"]').hidden,false);
  assert.match(f.el('assistantPrefsApiProbeCount').textContent,/1 \/ 2/);
  f.change('assistantPrefsApiProbeSearch','no match');assert.equal(f.el('assistantPrefsApiProbeNoMatch').hidden,false);
  f.change('assistantPrefsApiProbeSearch','');panel().querySelector('[data-api-model="claude-two"]').click();
  assert.equal(f.el('assistantPrefsReviewApiModel').value,'claude-two');
  assert.equal(panel().querySelector('[data-api-model="claude-two"]').classList.contains('is-selected'),true);
  assert.equal(f.el('assistantPrefsSave').disabled,false);
  panel().querySelector('[data-api-probe-close]').click();assert.equal(panel().hidden,true);
  f.setProbe(async()=>({error:'fixture unavailable'}));f.el('assistantPrefsApiProbeBtn').click();await settle();
  assert.match(panel().querySelector('[role="alert"]').textContent,/fixture unavailable/);
  let resolve;f.setProbe(()=>new Promise(r=>resolve=r));panel().querySelector('[data-api-probe-retry]').click();
  f.change('assistantPrefsReviewApiBaseUrl','https://gateway.example/changed','change');
  resolve({models:[{id:'stale-model'}]});await settle();
  assert.equal(panel().hidden,true);assert.equal(panel().querySelector('[data-api-model]'),null);
  assert.equal(f.el('assistantPrefsReviewApiModel').value,'claude-two');
});

test('review CLI picker excludes unconfigured engines and persists canonical custom model IDs',async t=>{
  const f=await setup(t,{...defaults,approvalReviewMode:'cli',approvalReviewModel:'codex:gpt-one'});
  const click=id=>f.el(id).click();
  click('assistantPrefsReviewCliBtn');
  assert.equal(f.w.document.querySelector('[data-pick-cli="cursor"]'),null);
  f.w.document.querySelector('[data-pick-cli="claude-code"]').click();
  assert.equal(f.el('assistantPrefsReviewModel').value,'claude-code:claude-one');
  click('assistantPrefsReviewModelBtn');f.change('assistantPrefsReviewModelSearch','missing');
  assert.equal(f.el('assistantPrefsReviewModelNoMatch').hidden,false);
  f.w.document.querySelector('[data-pick-model="__custom__"]').click();
  assert.equal(f.el('assistantPrefsReviewCustomWrap').hidden,false);
  f.change('assistantPrefsReviewModelCustom','claude-code:custom-模型');
  assert.equal(f.el('assistantPrefsReviewModel').value,'claude-code:custom-模型');
  f.submit();await settle();
  const payload=f.calls.filter(c=>c.method==='PUT').at(-1).body;
  assert.equal(payload.approvalReviewMode,'cli');assert.equal(payload.approvalReviewModel,'claude-code:custom-模型');
  assert.equal(payload.approvalReviewApi,undefined);
});
