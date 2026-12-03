import {test} from 'node:test';
import fs from 'node:fs';
import assert from 'node:assert/strict';
const root=new URL('../',import.meta.url);
const read=p=>JSON.parse(fs.readFileSync(new URL(p,root),'utf8'));
test('SkillHub localization wave is digest-pinned but never promoted without acceptance',()=>{
 const lock=read('skillhub/candidate-source-lock.json');
 const targets=new Set(read('skillhub/targets.json').map(t=>t.targetId));
 const roles=new Set(read('role-pack.json').roles.map(r=>r.id));
 assert.equal(lock.status,'quarantine');
 assert.equal(lock.certified,false);
 assert.ok(lock.candidates.length>=3);
 const ids=new Set(),packages=new Set();
 for(const c of lock.candidates){
   assert.ok(targets.has(c.targetId)&&!ids.has(c.targetId),c.targetId);
   ids.add(c.targetId);
   const identity=[c.namespace,c.slug,c.version].join('/');
   assert.ok(c.namespace&&c.slug&&c.version&&!packages.has(identity));
   packages.add(identity);
   assert.match(c.archiveSha256,/^[a-f0-9]{64}$/);
   assert.match(c.upstreamCommit,/^[a-f0-9]{40}$/);
   assert.ok(['MIT','Apache-2.0'].includes(c.license));
   assert.ok(c.upstreamRepository.startsWith('https://github.com/'));
   assert.ok(c.suggestedRoles.length>0&&c.suggestedRoles.every(r=>roles.has(r)));
   assert.equal(c.installed,false);
   assert.equal(c.approved,false);
   assert.equal(c.certified,false);
   assert.equal(c.localization,'review-only');
   assert.equal(c.keyChronology,'unresolved');
 }
 const plan=read('integration-plan.json');
 assert.equal(plan.certified,false);
 for (const role of read('role-pack.json').roles) {
   assert.deepEqual(role.mcpServers,[]);
   assert.equal(role.platformMcp,false);
 }
});
