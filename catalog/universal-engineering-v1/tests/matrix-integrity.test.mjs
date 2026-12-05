import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {validateMatrix} from '../reviews/matrix-integrity.mjs';
const root=path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const load=()=>JSON.parse(fs.readFileSync(path.join(root,'reviews/resource-matrix.json'),'utf8'));
test('Ma trận khớp toàn bộ nguồn và không bỏ sót kỹ năng mới',()=>{
 assert.deepEqual(validateMatrix(root,load()),[]);
});
test('Từ chối ma trận thiếu phiên bản nguồn',()=>{
 const m=load();m.sourceRevision=null;
 assert.ok(validateMatrix(root,m).some(x=>x.includes('source revision')));
});
test('Từ chối mã băm nguồn cũ',()=>{
 const m=load();m.resources.find(x=>x.kind==='skill').sourceBlob='0'.repeat(40);
 assert.ok(validateMatrix(root,m).some(x=>x.includes('source blob mismatch')));
});
test('Từ chối thiếu tài nguyên hoặc đường dẫn không đúng hợp đồng',()=>{
 const m=load();m.resources=m.resources.filter(x=>x.resourceId!=='dev-expert-loop-vi');
 assert.ok(validateMatrix(root,m).some(x=>x.includes('missing resource dev-expert-loop-vi')));
 const n=load();n.resources[0].source='../outside.json';
 assert.ok(validateMatrix(root,n).some(x=>x.includes('source locator mismatch')));
});
test('Từ chối ca thử trùng hoặc phê duyệt sớm',()=>{
 const m=load();m.resources[1].cases[0].id=m.resources[0].cases[0].id;
 m.resources[0].status='certified';
 const errors=validateMatrix(root,m);
 assert.ok(errors.some(x=>x.includes('duplicate case')));
 assert.ok(errors.some(x=>x.includes('non-pending resource')));
});
