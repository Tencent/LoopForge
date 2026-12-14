const fs = require('node:fs');
const assert = require('node:assert/strict');
const vm = require('node:vm');
const ctx = {lfT:zh=>zh, escapeHTML:text=>String(text).replaceAll('<','&lt;').replaceAll('"','&quot;')};
vm.runInNewContext(fs.readFileSync(__dirname+'/app/evolution-maintenance.js','utf8'),ctx);
const row = {name:'<unsafe>',version:1,revision:5,oldNodes:2,oldEdges:1,newEdges:1,
  updatedSteps:['<test>'],instructions:'<script>',ownerGate:true,
  impacts:[{kind:'agent',name:'<b>',node:'build',checks:2,edited:'2026-01-02T00:00:00Z'}]};
const card = ctx.evoMaintenanceCard(row,1,true);
assert.match(card,/2 条验证命令/);
assert.match(card,/3 个步骤 · 2 条连线/);
assert.match(card,/data-copy disabled/);
assert.match(card,/项目负责人或维护者/);
assert.doesNotMatch(card,/<script>|<unsafe>|<test>|undefined/);
assert.doesNotMatch(ctx.evoMaintenanceCard(row,1,false),/data-copy/);
assert.doesNotMatch(ctx.evoMaintenanceCard({...row,blocker:'<blocked>'},1,true),/data-copy|<blocked>/);
assert.match(ctx.evoMaintenanceCard({...row,existingId:'confirmed'},1,true),/data-open/);

const eligible = {...row,eligible:true};
assert.doesNotMatch(ctx.evoMaintenanceCard(eligible,0,true,false,true),/data-flow-setup/);
assert.doesNotMatch(ctx.evoMaintenanceCard(row,0,true,true,true),/data-flow-setup/);
assert.doesNotMatch(ctx.evoMaintenanceCard({...eligible,blocker:'blocked'},0,true,true,true),/data-flow-setup/);
assert.doesNotMatch(ctx.evoMaintenanceCard(eligible,0,true,true,false),/data-auto/);
const setup = ctx.evoMaintenanceCard(eligible,0,true,true,true);
assert.match(setup,/data-start disabled/);
assert.match(setup,/data-auto/);
assert.doesNotMatch(setup,/checked|<script>|<unsafe>|<test>|undefined/);
const release = {id:'<bad>',workflowName:'<name>',benchmark:2,reason:'<output>',checks:[{sourceId:'<src>',passed:true,checks:1,passedChecks:1,runId:'<run>'}],instructions:'<prompt>',trial:{runs:6},control:{runs:10},changed:'2026-12-01'};
const render = (stage,writer=true) => ctx.evoFlowHistory({...release,stage},0,writer);
assert.match(render('verified'),/data-action="trial"/);
assert.match(render('ready'),/data-action="release"/);
assert.match(render('trial'),/20% 试用中/);
assert.match(render('trial'),/试用 6 · 对照 10/);
assert.match(render('released'),/恢复原流程/);
assert.doesNotMatch(render('released'),/<bad>|<name>|<output>|<src>|<run>|<prompt>|undefined/);
assert.doesNotMatch(render('closed')+render('verified',false)+render('ready',false),/data-action/);
assert.doesNotMatch(render('checking'),/data-action="(trial|release)"/);

// Exercise the actual drawer bindings. Opening the drawer and loading sample
// names must never launch a replay; changing scope voids prior consent.
require('node:test')('preview, authorize, cancel confirmation and start a trial',async()=>{
  const {createDOM}=require('./hui_fake_dom');
  const dom=createDOM(), {document,window}=dom;
  const $=s=>document.querySelector(s);
  const calls=[];
  const item={...eligible,workflowId:'wf',digest:'stable'};
  let allow=false, releases=[];
  Object.assign(window,{
    $,lfT:ctx.lfT,escapeHTML:ctx.escapeHTML,URLSearchParams,AbortController,
    evoProjectId:()=> 'p',evoDrawerOpen:()=>1,evoDrawerLive:()=>true,
    afConfirm:async()=>allow,
    Option:function(name,value) {
      const el=document.createElement('option');
      el.textContent=name;
      el.value=String(value);
      return el;
    },
    api:async(url,opts={})=>{
      if (opts.method==='POST') {
        const body=JSON.parse(opts.body);
        calls.push(body);
        releases=[{...release,workflowId:'wf',digest:'stable',stage:'verified',id:'f',revision:4}];
        return releases[0];
      }
      if(url.includes('/benchmarks')) return {checks:1,versions:[{samples:4,version:2},{samples:1,name:'<sample>',version:1}]};
      return {checked:1,items:[item],canSave:true,canRelease:true,autoEnabled:true,releases};
    },
  });
  dom.html('<section id="evoMaintenancePanel"></section>');
  dom.run(fs.readFileSync(__dirname+'/app/evolution-maintenance.js','utf8'),'evolution-maintenance.js');
  window.evoOpenMaintenance();
  await new Promise(resolve=>setImmediate(resolve));
  const panel=$('[data-flow-setup]'),start=$('[data-start]'),confirm=$('[data-authorize]'),auto=$('[data-auto]');
  panel.open=true;
  await panel.ontoggle();
  assert.equal(panel.querySelector('select').value,'1');
  assert.equal(calls.length,0);
  assert.equal(start.disabled,true);
  confirm.checked=true; confirm.onchange();
  assert.equal(start.disabled,false);
  auto.checked=true; auto.onchange();
  assert.equal(start.disabled,true);
  confirm.checked=true; confirm.onchange();
  await start.onclick();
  assert.deepEqual(calls,[{workflowId:'wf',digest:'stable',confirmed:true,action:'start',benchmark:1,paired:true,automatic:true}]);
  assert.equal($('[data-start]'),null);
  await $('[data-action=trial]').onclick();
  assert.equal(calls.length,1);
  allow=true;
  await $('[data-action=trial]').onclick();
  assert.deepEqual(calls[1],{workflowId:'wf',digest:'stable',confirmed:true,action:'trial',releaseId:'f',revision:4});
});

const pair = ctx.evoFlowPair({sourceId:'<bad>',runId:'<candidate>',checks:2,passedChecks:2,score:95,baseline:{runId:'<original>',score:80,checks:2,passedChecks:1,findings:1}},'verified');
assert.match(pair,/原流程/);
assert.match(pair,/候选/);
assert.match(pair,/1\/2 · 评分 80/);
assert.match(pair,/2\/2 · 评分 95/);
assert.doesNotMatch(pair,/<bad>|<original>|<candidate>|undefined/);

const many = ctx.evoMaintenanceCard({...eligible,impacts:Array(8).fill(row.impacts[0]),evidenceVersion:2},0,true,true,true);
assert.match(many,/查看其余 5 项/);
assert.match(many,/已锁定发现问题的评测版本/);
assert.match(many,/两次都会消耗/);
