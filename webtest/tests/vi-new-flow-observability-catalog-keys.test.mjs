import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {runInNewContext} from 'node:vm';

const read=p=>readFileSync(new URL('../../web/'+p,import.meta.url),'utf8');
const sourceFiles=['app/flows.js','app/observability.js'];
const context={window:{}};
runInNewContext(read('i18n-en.js')+'\n'+read('i18n-vi.js'),context);

function literalCatalogKeys(){
 const keys=new Map();
 for(const file of sourceFiles){
  const pattern=/lfT\(\s*'([^']+)'\s*,\s*'([^']+)'(?:\s*,\s*'([^']+)')?/g;
  for(const [,key,english,vietnamese] of read(file).matchAll(pattern)){
   if(!/[\u3400-\u9fff]/u.test(key)||vietnamese!==undefined)continue;
   if(!keys.has(key))keys.set(key,english);
  }
 }
 return keys;
}

test('all Flow Designer and Observability two-argument lfT labels have exact English and Vietnamese catalog entries',()=>{
 const pairs=literalCatalogKeys();
 assert.ok(pairs.size>=60,'the integrated UI catalog covers both subsystems');
 for(const [zh,enFallback] of pairs){
  const en=context.window.LF_I18N_EN[zh];
  const vi=context.window.LF_I18N_VI[zh];
  assert.ok(typeof en==='string'&&en.trim(),'English copy exists for '+zh);
  assert.doesNotMatch(en,/[\u3400-\u9fff]/u,'English copy is not Chinese for '+zh);
  assert.ok(typeof vi==='string'&&vi.trim(),'Vietnamese copy exists for '+zh);
  assert.doesNotMatch(vi,/[\u3400-\u9fff]/u,'Vietnamese copy is not Chinese for '+zh);
 }
});
