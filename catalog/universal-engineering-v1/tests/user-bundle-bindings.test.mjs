import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
const root=fileURLToPath(new URL('../',import.meta.url));
const data=p=>JSON.parse(fs.readFileSync(path.join(root,p),'utf8'));
test('uploaded capability candidates have distinct provenance and remain review-only',()=>{
 const lock=data('skillhub/user-bundle-lock.json');
 assert.equal(lock.schemaVersion,1);
 assert.match(lock.sourceSha256,/^[a-f0-9]{64}$/);
 assert.equal(lock.archives.length,15);
 const all=lock.archives.flatMap(a=>a.skills);
 assert.equal(all.length,56);
 assert.equal(new Set(all.map(s=>s.id)).size,56);
 assert.equal(all.filter(s=>s.reviewPack).length,54);
 assert.ok(all.filter(s=>!s.reviewPack).every(s=>s.exclusionReason));
 assert.equal(all.filter(s=>s.name==='frontend-design').length,2);
 assert.equal(all.find(s=>s.name==='ai-pm-workbench').reviewPack,false);
 assert.equal(all.find(s=>s.name==='template-skill').reviewPack,false);
 for(const a of lock.archives){assert.match(a.sha256,/^[a-f0-9]{64}$/);for(const s of a.skills){assert.match(s.sourceSha256,/^[a-f0-9]{64}$/);assert.match(s.id,/^[a-z0-9][a-z0-9._-]{0,63}$/);assert.ok(s.sourcePath.endsWith('SKILL.md'));}}
});
test('every role has conditional candidate proposals without runtime binding, including both frontend editions',()=>{
 const lock=data('skillhub/user-bundle-lock.json');const p=data('skillhub/user-bundle-bindings.json');
 const approvedForReview=new Set(lock.archives.flatMap(a=>a.skills).filter(s=>s.reviewPack).map(s=>s.id));
 const roles=data('role-pack.json').roles;
 assert.equal(p.sourceSha256,lock.sourceSha256);assert.equal(p.status,'draft-proposal');assert.equal(p.certified,false);assert.equal(p.activeBindings,false);
 assert.deepEqual(p.roles.map(r=>r.roleId).sort(),roles.map(r=>r.id).sort());
 for(const r of p.roles){assert.equal(r.status,'proposed');assert.ok(r.whenAndLimits.length>30);assert.ok(r.candidateSkillIds.length>=2);assert.equal(new Set(r.candidateSkillIds).size,r.candidateSkillIds.length);for(const id of r.candidateSkillIds)assert.ok(approvedForReview.has(id),r.roleId+': '+id);}
 assert.deepEqual(p.exclusiveAlternatives,[['lf-user-anthropic-frontend-design','lf-user-skillhub-frontend-design']]);
 const declared=roles.map(r=>r.id);for(const r of roles){assert.ok(r.skills.every(id=>!id.startsWith('lf-user-')));assert.deepEqual(r.hooks,[]);assert.deepEqual(r.mcpServers,[]);}
 const sops=fs.readdirSync(path.join(root,'sops')).filter(f=>f.endsWith('.json')).map(f=>data('sops/'+f));
 const pipes=fs.readdirSync(path.join(root,'pipelines')).filter(f=>f.endsWith('.json')).map(f=>data('pipelines/'+f));
 assert.equal(sops.length,24);assert.equal(pipes.length,8);
 for(const w of sops){assert.equal(w.status,'draft');for(const n of w.nodes.filter(n=>n.type==='agent'))assert.ok(declared.includes(n.agentId),w.id);}
 for(const w of pipes){assert.equal(w.status,'draft');for(const n of w.nodes.filter(n=>n.type==='sop'))assert.ok(sops.some(s=>s.id===n.sopWorkflowId),w.id);}
});
test('private uploaded candidate IDs are excluded from every SQL migration and default seed',()=>{
 const candidates=data('skillhub/user-bundle-lock.json').archives.flatMap(a=>a.skills).map(s=>s.id);
 const migrations=path.resolve(root,'../../migrations');
 for(const entry of fs.readdirSync(migrations,{recursive:true,withFileTypes:true}).filter(e=>e.isFile()&&e.name.endsWith('.sql'))){const sql=fs.readFileSync(path.join(entry.parentPath,entry.name),'utf8');for(const id of candidates)assert.ok(!sql.includes(id),entry.name+' contains '+id);}
});
