import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
const root=path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const load=p=>JSON.parse(fs.readFileSync(path.join(root,p),'utf8'));

test('20 kỹ năng mới đều được đăng ký, có SKILL.md và gắn đúng vào 14 vai trò',()=>{
 const skills=load('capability/manifest.json').skills;
 const roles=load('role-pack.json').roles;
 assert.equal(skills.length,20);
 assert.equal(roles.length,14);
 const bound=new Set();
 for(const s of skills){
  const body=fs.readFileSync(path.join(root,'capability','skills',s.id,'SKILL.md'),'utf8');
  assert.ok(body.trim().length>50,s.id+' SKILL.md quá ngắn');
 }
 for(const r of roles){
  assert.ok(Array.isArray(r.skills)&&r.skills.length>=2,r.id+' thiếu kỹ năng');
  for(const sid of r.skills){
   assert.ok(skills.some(s=>s.id===sid),r.id+' tham chiếu skill không tồn tại: '+sid);
   bound.add(sid);
  }
 }
 assert.equal(bound.size,skills.length,'Còn skill chưa được gắn vào vai trò nào');
});

test('Mỗi kỹ năng đều có hai ca thử hành vi riêng và không tự chứng nhận',()=>{
 const resources=load('reviews/resource-matrix.json').resources;
 const skills=load('capability/manifest.json').skills;
 for(const s of skills){
  const r=resources.find(r=>r.resourceId===s.id);
  assert.ok(r,s.id+' thiếu ca thử');
  assert.equal(r.kind,'skill');
  assert.equal(r.status,'pending');
  assert.equal(r.behavioralEvidence,null);
  assert.equal(r.independentReview,null);
  assert.equal(r.cases.length,2);
  assert.equal(r.cases.filter(c=>c.critical).length,1);
 }
 assert.equal(resources.filter(r=>r.kind==='skill').length,skills.length);
});
