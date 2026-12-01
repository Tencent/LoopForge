import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
const root=path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const load=p=>JSON.parse(fs.readFileSync(path.join(root,p),'utf8'));
const vi=/[àáảãạăằắẳẵặâầấẩẫậèéẻẽẹêềếểễệìíỉĩịòóỏõọôồốổỗộơờớởỡợùúủũụưừứửữựỳýỷỹỵđ]/iu;
test('Tên hiển thị và mô tả kích hoạt của 18 kỹ năng lõi bằng tiếng Việt',()=>{
  for(const s of load('capability/manifest.json').skills){
    assert.match(s.name,vi,s.id);
    assert.match(s.description,vi,s.id);
    const md=fs.readFileSync(path.join(root,'capability','skills',s.id,'SKILL.md'),'utf8');
    assert.ok(md.includes('description: '+s.description),s.id);
    assert.doesNotMatch(md,/^Use (when|before)\b/m,s.id);
  }
});
test('32 vai trò và 32 quy trình có tên tiếng Việt, không mất liên kết',()=>{
  const roles=new Map(load('role-pack.json').roles.map(r=>[r.id,r]));
  for(const r of roles.values()){
    assert.match(r.name,vi,r.id);
    assert.ok(r.prompt.startsWith('# '+r.name+'\n'),r.id);
  }
  const workflows=new Map(['sops','pipelines'].flatMap(dir=>fs.readdirSync(path.join(root,dir)).filter(x=>x.endsWith('.json')).map(x=>{const w=load(dir+'/'+x);return [w.id,w]})));
  for(const w of workflows.values()){
    assert.match(w.name,vi,w.id);
    for(const n of w.nodes){
      if(n.type==='agent')assert.equal(n.name,roles.get(n.agentId).name,w.id+'/'+n.id);
      if(n.type==='sop')assert.equal(n.name,workflows.get(n.sopWorkflowId).name,w.id+'/'+n.id);
    }
  }
});
