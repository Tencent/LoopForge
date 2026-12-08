import {test} from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
const root=new URL('../',import.meta.url);
const read=p=>JSON.parse(fs.readFileSync(new URL(p,root),'utf8'));
function checkSections(text, headings, owner){
  const found=headings.map(h=>{
    const lines=text.split('\n');
    const start=lines.findIndex(line=>line.startsWith(h));
    assert.ok(start>=0,owner+': missing '+h);
    const rest=lines.slice(start+1);
    const end=rest.findIndex(line=>line.startsWith('## '));
    return rest.slice(0,end<0?rest.length:end).join('\n').trim();
  });
  assert.ok(found.every(s=>s.length>=80),owner+': professional section too thin');
}
function distinctFields(items,fields){
  for(const field of fields){
    const seen=new Set();
    for(const item of items){
      const line=item.description.split('\n').find(l=>l.startsWith(field));
      assert.ok(line && line.slice(field.length).trim().length>=55,item.id+': missing actionable '+field);
      assert.ok(!seen.has(line),item.id+': duplicated '+field);
      seen.add(line);
    }
  }
}
test('14 role drafts specify role-specific procedure and decision criteria',()=>{
 const roles=read('role-pack.json').roles;
 assert.equal(roles.length,14);
 const procedures=new Set();
 for(const role of roles){
   checkSections(role.prompt,['## Quy trình chuyên môn','## Tiêu chí quyết định'],role.id);
   const p=role.prompt.split('## Quy trình chuyên môn')[1].split('## Tiêu chí quyết định')[0];
   assert.ok(!procedures.has(p),role.id+': duplicated professional procedure');
   procedures.add(p);
   assert.equal(role.platformMcp,false);
   assert.equal(role.mcpServers.length,0);
 }
});
test('10 SOP drafts specify verifiable professional controls and acceptance evidence',()=>{
 const items=fs.readdirSync(new URL('sops/',root)).filter(f=>f.endsWith('.json')).map(f=>read('sops/'+f));
 assert.equal(items.length,10);
 distinctFields(items,['Kiểm soát chuyên môn:','Bằng chứng nghiệm thu:']);
 assert.ok(items.every(x=>x.status==='draft'));
});
test('4 pipeline drafts specify distinct entry, routing and final gate',()=>{
 const items=fs.readdirSync(new URL('pipelines/',root)).filter(f=>f.endsWith('.json')).map(f=>read('pipelines/'+f));
 assert.equal(items.length,4);
 distinctFields(items,['Mục tiêu:','Điều kiện bắt đầu:','Chiến lược điều phối:','Cổng kết thúc:']);
 assert.ok(items.every(x=>x.status==='draft'));
});
