import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';

// Match the exact bytes in a Git SHA-1 blob, without requiring Git history
// in a shallow CI checkout. This is not signature or reviewer verification.
function blobHash(bytes){
 const norm=process.platform==='win32'?Buffer.from(bytes.toString('utf8').replace(/\r\n/g,'\n'),'utf8'):bytes;
 return crypto.createHash('sha1').update('blob '+norm.length+'\0').update(norm).digest('hex');
}
export function validateMatrix(root,matrix){
 const errors=[];
 const expected=new Map();
 const bytes=new Map();
 const read=rel=>{
  if(!bytes.has(rel)){
   const full=path.resolve(root,rel);
   const realRoot=fs.realpathSync(root);
   const real=fs.realpathSync(full);
   if(!real.startsWith(realRoot+path.sep)||real!==path.join(realRoot,rel)||!fs.statSync(full).isFile())throw Error('invalid catalog source '+rel);
   bytes.set(rel,fs.readFileSync(full));
  }
  return bytes.get(rel);
 };
 const json=rel=>JSON.parse(read(rel));
 const add=(id,kind,source,pointer=null)=>{
  if(expected.has(id))errors.push('duplicate catalog ID '+id);
  expected.set(id,{kind,source,pointer,sourceBlob:kind==='marketplace-target'?null:blobHash(read(source))});
 };
 try{
  const cap=json('capability/manifest.json');
  for(const r of cap.rules)add(r.id,'rule','capability/manifest.json',r.id);
  for(const s of cap.skills){
   if(!/^[a-z0-9][a-z0-9-]{0,63}$/.test(s.id))throw Error('invalid skill ID');
   add(s.id,'skill','capability/skills/'+s.id+'/SKILL.md');
  }
  for(const a of json('role-pack.json').roles)add(a.id,'role','role-pack.json',a.id);
  for(const [dir,kind] of [['sops','sop'],['pipelines','pipeline']]){
   for(const f of fs.readdirSync(path.join(root,dir)).filter(f=>f.endsWith('.json')).sort()){
    const source=dir+'/'+f;
    add(json(source).id,kind,source);
   }
  }
  for(const t of json('skillhub/targets.json'))add(t.targetId,'marketplace-target','skillhub/targets.json',t.targetId);
 }catch(err){return [...errors,'catalog read failure: '+err.message]}
 if(!matrix||matrix.format!=='lf-review-matrix'||matrix.schemaVersion!==1||!Array.isArray(matrix.resources))return [...errors,'invalid matrix schema'];
 if(typeof matrix.sourceRevision!=='string'||!(/^[a-f0-9]{40}$/).test(matrix.sourceRevision))errors.push('missing or invalid source revision');
 const ids=new Set(),cases=new Set();
 for(const r of matrix.resources){
  const id=r?.resourceId;
  if(ids.has(id))errors.push('duplicate resource '+id);
  ids.add(id);
  const e=expected.get(id);
  if(!e){errors.push('unknown resource '+id);continue}
  if(r.kind!==e.kind||r.source!==e.source||r.pointer!==e.pointer)errors.push('source locator mismatch '+id);
  if(r.sourceBlob!==e.sourceBlob)errors.push('source blob mismatch '+id);
  if(r.status!=='pending'||r.independentReview!==null||r.behavioralEvidence!==null)errors.push('non-pending resource '+id);
  if(!Array.isArray(r.cases)||r.cases.length!==2||r.cases.filter(c=>c?.critical===true).length!==1){errors.push('invalid case pair '+id);continue}
  for(const c of r.cases){
   if(!c||typeof c.id!=='string'||!c.id.startsWith(id+'-')||typeof c.scenario!=='string'||!c.scenario.trim()||typeof c.expected!=='string'||!c.expected.trim()||typeof c.critical!=='boolean'){errors.push('invalid case '+id)}
   if(cases.has(c?.id))errors.push('duplicate case '+c?.id);
   cases.add(c?.id);
  }
 }
 for(const id of expected.keys())if(!ids.has(id))errors.push('missing resource '+id);
 return errors;
}
