import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {runInNewContext} from 'node:vm';

const source=readFileSync(new URL('../../web/app/observability.js',import.meta.url),'utf8');
const take=(start,end)=>{
 const a=source.indexOf(start),b=source.indexOf(end,a);
 assert.ok(a>=0&&b>a, 'observability source segment exists');
 return source.slice(a,b);
};

test('observability scope chips preserve dictionary-colliding project names after dynamic VI rendering',()=>{
 for(const scope of ['project','user']){
  const state={obsScope:scope,obsTrendGrain:'all',currentUser:{id:1},
   obsOriginFilter:'',obsSourceFilter:'',obsUserFilter:'',data:{users:[]}};
  const context={state,result:'',window:{lfLang:()=>'vi'},lfT:(zh,en,vi)=>vi??en??zh,
   currentProject:()=>({name:'规则',id:'project-1'}),obsScope:()=>scope,
   obsTrendGrain:()=>'all',ensureObsUserFilter:()=>{},userById:()=>null,
   obsUserName:()=>'',obsUserChoices:()=>[],obsCanManageSources:()=>false,
   obsSeg:()=>'',obsPeriodPicker:()=>'',obsPeriodRange:()=>null,obsRangeCaption:()=>'',
   obsSourceLabel:()=>'',obsIcon:()=>'',escapeHTML:x=>String(x)};
  runInNewContext(take('function obsUserText(','function obsLinkedIssue(')+
   take('function obsUi(zh,vi)','function obsFilteredRuns(){')+'\nresult=obsFilterBar();',context);
  assert.ok(context.result.includes('<span class="obs-chip" data-i18n-skip>'),context.result);
  assert.ok(context.result.includes('<span data-i18n-skip>规则</span>'),context.result);
  assert.match(context.result,/规则/,'source project name remains byte-exact');
  assert.match(context.result,scope==='project'?/Mọi thành viên của dự án/:/Mọi thành viên/);
 }
});
