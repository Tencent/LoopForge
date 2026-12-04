import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
const source=path=>fs.readFileSync(new URL('../../web/app/'+path,import.meta.url),'utf8');
test('Runner concurrency labels use Vietnamese and preserve limits',()=>{
 const s=source('runners.js'),part=s.slice(s.indexOf('function runnerUICopy('),s.indexOf('function runnerRunLimitHTML('));
 const c=vm.createContext({window:{lfLang:()=>'vi'},lfT:(zh,en,vi)=>vi??en??zh});
 vm.runInContext(part,c);
 assert.equal(vm.runInContext('runnerConcurrencyLabel({ownerUserId:3,runLimit:7})',c),'Tối đa 7 lượt chạy đồng thời');
 assert.equal(vm.runInContext('runnerConcurrencyLabel({ownerUserId:0})',c),'Không giới hạn số lượt chạy đồng thời');
});
test('SOP KPI quantities localize before DOM, without touching metric values',()=>{
 const s=source('sops.js'),part=s.slice(s.indexOf('function sopVI('),s.indexOf('function sopRunCardBody('));
 const c=vm.createContext({window:{lfLang:()=>'vi'},lfT:(zh,en,vi)=>vi??en??zh});
 vm.runInContext(part,c);
 const html=vm.runInContext('sopRunKpis({id:"wf",name:"Project flow"},{totalRuns:12,succeededRuns:7,failedRuns:3},{active:2,waiting:0})',c);
 assert.match(html,/12<\/b>lượt chạy/);assert.match(html,/7<\/b>thành công/);assert.match(html,/3<\/b>thất bại/);
});test('project SOP card keeps a user-authored description exact even when it matches a dictionary key',()=>{
 const s=source('sops.js'),part=s.slice(s.indexOf('function sopRunCardBody('),s.indexOf('function openWorkflowDependencies('));
 // Evaluate the real catalog-description helper as well: the card intentionally
 // distinguishes verified platform copy from user-authored descriptions.
 const descriptionPart=s.slice(s.indexOf('const SOP_SEED_DESCRIPTION_COPY='),s.indexOf('function sopDisplayName('));
 const app=fs.readFileSync(new URL('../../web/app.js',import.meta.url),'utf8');
 const catalogPart=app.match(/function catalogGeneric\([^)]*\)\s*\{[^{}]*\}/u)?.[0];
 assert.ok(catalogPart,'real platform catalog provenance helper must be present');
 const c=vm.createContext({metricHealth:()=>({key:'ok',hint:''}),lfT:(zh,en,vi)=>vi??en??zh,
   sopCardHead:()=>'',sopHealthBadge:()=>'',sopStatusBadge:()=>'',sopCardTitle:()=>'',
   sopStepPreview:()=>'',sopRunRequirementChips:()=>'',genericRequirementChips:()=>'',sopRunKpis:()=>'',
   percent:String,escapeHTML:x=>String(x)});
 vm.runInContext(catalogPart,c);
 vm.runInContext(descriptionPart,c);
 vm.runInContext(part,c);
 const html=vm.runInContext('sopRunCardBody({id:"custom",description:"规则"},{totalRuns:0},{active:0,waiting:0})',c);
 assert.ok(html.includes('<p title="规则" data-i18n-skip>规则</p>'),html);
 const seed=vm.runInContext('sopRunCardBody({id:"copied",tags:["generic-source:generic-backend-delivery"],description:"后端需求从需求定型到独立评审与交付。"},{totalRuns:0},{active:0,waiting:0})',c);
 assert.ok(seed.includes("Đưa yêu cầu backend từ bước làm rõ đến rà soát độc lập và bàn giao."),seed);
 const platform=vm.runInContext('sopRunCardBody({id:"generic-backend-delivery",generic:true,description:"后端需求从需求定型到独立评审与交付。"},{totalRuns:0},{active:0,waiting:0})',c);
 assert.ok(platform.includes("Đưa yêu cầu backend từ bước làm rõ đến rà soát độc lập và bàn giao."),platform);
});
