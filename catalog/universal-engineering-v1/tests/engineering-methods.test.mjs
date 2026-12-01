import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
const root=path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const load=p=>JSON.parse(fs.readFileSync(path.join(root,p),'utf8'));
const bindings={
 'lf-tdd':['frontend-engineer','backend-engineer','fullstack-engineer','mobile-engineer','data-engineer','ai-llm-engineer','integration-engineer','refactoring-specialist','test-automation-engineer','qa-lead','security-engineer'],
 'lf-systematic-debugging':['frontend-engineer','backend-engineer','fullstack-engineer','mobile-engineer','data-engineer','ai-llm-engineer','integration-engineer','refactoring-specialist','test-automation-engineer','qa-lead','security-engineer','performance-engineer','devops-engineer','sre-engineer']
};
test('Phương pháp kỹ thuật có hồ sơ nguồn và chỉ gắn vai trò phù hợp',()=>{
 const skills=load('capability/manifest.json').skills;
 const roles=load('role-pack.json').roles;
 const ledger=load('reviews/user-bundle-reuse-20261201.json');
 for(const [id,names] of Object.entries(bindings)){
  const s=skills.find(s=>s.id===id);
  assert.ok(s,id+' chưa được đăng ký');
  const p=ledger.adaptations.find(a=>a.coreSkillId===id);
  assert.ok(p,id+' thiếu nguồn');
  assert.equal(p.license,'MIT');
  assert.equal(p.state,'draft');
  assert.equal(p.behavioralReview,null);
  const body=fs.readFileSync(path.join(root,'capability','skills',id,'SKILL.md'),'utf8');
  assert.ok(body.includes('description: '+s.description));
  assert.ok(body.includes(p.sourceSha256));
  assert.ok(body.includes('Copyright (c) 2025 Jesse Vincent'));
  assert.deepEqual(roles.filter(r=>r.skills.includes(id)).map(r=>r.id).sort(),names.map(n=>'lf-role-'+n).sort());
 }
});
test('Mỗi kỹ năng có hai ca thử hành vi riêng và không tự chứng nhận',()=>{
 const resources=load('reviews/resource-matrix.json').resources;
 const skills=load('capability/manifest.json').skills;
 for(const id of Object.keys(bindings)){
  const r=resources.find(r=>r.resourceId===id);
  assert.ok(r,id+' thiếu ca thử');
  assert.equal(r.kind,'skill');
  assert.equal(r.status,'pending');
  assert.equal(r.behavioralEvidence,null);
  assert.equal(r.independentReview,null);
  assert.equal(r.cases.length,2);
  assert.equal(r.cases.filter(c=>c.critical).length,1);
 }
 assert.equal(resources.filter(r=>r.kind==='skill').length,skills.length);
});
