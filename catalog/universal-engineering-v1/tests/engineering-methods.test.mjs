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

// Structural contract for a draft instruction resource, not proof that an
// actual model follows the resource. Live independently reviewed evidence is
// still required; neither this test nor a passing native fixture certifies it.
const tddBody=()=>fs.readFileSync(path.join(root,'capability','skills','lf-tdd','SKILL.md'),'utf8');
const tddSection=(body,name,next)=>body.split(name+'\n')[1]?.split(next+'\n')[0]??'';
test('TDD RED plans all intended regression cases before implementation',()=>{
 const red=tddSection(tddBody(),'### RED: phép thử thất bại trước','### GREEN: mã tối thiểu');
 assert.match(red,/trường hợp hồi quy dự kiến/i);
 assert.match(red,/trước khi (?:chạy RED|sửa mã triển khai)/i);
});
test('TDD GREEN preserves unchanged test bytes through the complete evidence cycle',()=>{
 const green=tddSection(tddBody(),'### GREEN: mã tối thiểu','### REFACTOR: làm sạch có kiểm soát');
 assert.match(green,/giữ nguyên byte[^.]*RED[^.]*GREEN[^.]*hồi quy/i);
 assert.match(green,/SHA-256/i);
 assert.match(green,/lệnh và phạm vi phép thử RED/i);
});
test('TDD changed-test evidence requires an authorized isolated baseline RED restart or BLOCKED',()=>{
 const green=tddSection(tddBody(),'### GREEN: mã tối thiểu','### REFACTOR: làm sạch có kiểm soát');
 assert.match(green,/nếu[^.]*thay đổi phép thử/i);
 assert.match(green,/bản cơ sở[^.]*cách ly/i);
 assert.match(green,/chạy lại RED[^.]*trước khi[^.]*sửa mã triển khai/i);
 assert.match(green,/BLOCKED hoặc UNVERIFIED/);
});
test('TDD handoff records both test byte pins and invalidated evidence, without certification',()=>{
 const body=tddBody(),handoff=tddSection(body,'## Hợp đồng bàn giao LoopForge','## Nguồn và giấy phép');
 const skill=load('capability/manifest.json').skills.find(s=>s.id==='lf-tdd');
 assert.equal(skill.version,'0.2.4');
 assert.match(handoff,/SHA-256[^.]*tệp kiểm thử[^.]*RED[^.]*GREEN[^.]*hồi quy/i);
 assert.match(handoff,/bằng chứng bị mất hiệu lực/i);
 assert.match(handoff,/không hạ tiêu chí bằng chứng/i);
});

test('TDD inherited recovery verifies exact historical implementation bytes before new RED',()=>{
 const recovery=tddSection(tddBody(),'### Điểm kiểm soát khi nhận thay đổi đã triển khai','## Chu trình RED – GREEN – REFACTOR');
 assert.match(recovery,/SHA cơ sở[^.]*lịch sử[^.]*đáng tin/i);
 assert.match(recovery,/không mặc định[^.]*commit liền trước/i);
 assert.match(recovery,/phục hồi[^.]*riêng[^.]*tệp triển khai[^.]*byte cơ sở/i);
 assert.match(recovery,/SHA-256[^.]*byte[^.]*đang thực sự được kiểm thử[^.]*SHA cơ sở/i);
 assert.match(recovery,/không bắt đầu RED[^.]*khớp/i);
 assert.match(recovery,/cơ chế kiểm thử đáng tin[^.]*ngay trước khi thực thi phép thử/i);
 assert.match(recovery,/không[^.]*công cụ ngoài chính sách/i);
 assert.match(recovery,/không ghi nhận RED hợp lệ[^.]*byte cơ sở/i);
});
test('TDD inherited false-green mock tests must be replaced before validated RED, with no premature PASS',()=>{
 const recovery=tddSection(tddBody(),'### Điểm kiểm soát khi nhận thay đổi đã triển khai','## Chu trình RED – GREEN – REFACTOR');
 assert.match(recovery,/loại bỏ hoặc thay thế[^.]*phép thử[^.]*mô phỏng[^.]*xanh giả/i);
 assert.match(recovery,/thành phần thật[^.]*trước RED/i);
 assert.match(recovery,/BLOCKED hoặc UNVERIFIED[^.]*không báo PASS/i);
});
