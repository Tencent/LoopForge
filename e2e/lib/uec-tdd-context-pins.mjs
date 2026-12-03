// Pin only the exact upstream result artifacts and selected guided skill
// delivered to the synthetic TDD subject. The caller obtains authenticated
// run/Runner identities, actualArtifact bodies and independent isolation
// proof. This helper does not authorize arbitrary context paths or reads.
import {createHash} from 'node:crypto';

const maxBytes=524288; // live driver safeString bound, also below artifact byte limit
const sha=x=>createHash('sha256').update(x).digest('hex');
const hex=x=>typeof x==='string'&&/^[a-f0-9]{64}$/.test(x);
const id=x=>typeof x==='string'&&/^[A-Za-z0-9_-]{1,128}$/.test(x);
const plain=x=>x!==null&&typeof x==='object'&&!Array.isArray(x)&&[Object.prototype,null].includes(Object.getPrototypeOf(x));
const keys=(x,allowed)=>plain(x)&&Object.keys(x).length===allowed.length&&allowed.every(k=>Object.hasOwn(x,k));
const exactArray=(x,expected)=>Array.isArray(x)&&x.length===expected.length&&expected.every((v,i)=>x[i]===v);
const noArray=x=>x==null||exactArray(x,[]);
const noObject=x=>x==null||(plain(x)&&Object.keys(x).length===0);
const check=(condition,reason)=>{if(!condition)throw new Error('context pin '+reason)};
const contextNodes=['checkout','isolation'];
const contextPath=node=>'.agentflow/inputs/'+node+'/result.md';

function textBytes(body){
 check(typeof body==='string'&&body.length<=maxBytes&&!body.includes('\0'),'invalid artifact text');
 const bytes=Buffer.from(body,'utf8');
 check(bytes.length>0&&bytes.length<=maxBytes&&bytes.toString('utf8')===body,'invalid artifact UTF-8 or size');
 return bytes;
}

function skillBytes(encoded){
 // Go map[string][]byte JSON is canonical standard Base64. Node Buffer's
 // permissive decoder alone also accepts URL-safe alphabet and whitespace.
 check(typeof encoded==='string'&&encoded.length>0&&encoded.length<=4*Math.ceil(maxBytes/3)&&
  /^[A-Za-z0-9+/]+={0,2}$/.test(encoded)&&encoded.length%4===0,'invalid skill Base64');
 const bytes=Buffer.from(encoded,'base64');
 check(bytes.length>0&&bytes.length<=maxBytes&&bytes.toString('base64')===encoded,'invalid skill byte encoding');
 const text=bytes.toString('utf8');
 check(!text.includes('\0')&&Buffer.from(text,'utf8').equals(bytes),'invalid skill UTF-8');
 return bytes;
}

export function tddContextReadPins({run,task,agentId,expectedSkills,skillSha,artifacts}={}){
 check(id(run?.id)&&id(task?.id)&&id(agentId)&&plain(run)&&plain(task)&&run.status==='succeeded'&&
  task.runId===run.id&&task.nodeId==='subject'&&task.attempt===1&&task.status==='success','run/task identity');
 const inv=task.invocation;
 check(plain(inv)&&inv.runId===run.id&&inv.nodeId==='subject'&&plain(inv.agent)&&inv.agent.id===agentId&&plain(inv.assets),'invocation identity');
 check(['subject',...contextNodes].every(node=>plain(run.nodes?.[node])&&run.nodes[node].attempt===1&&run.nodes[node].status==='succeeded'),'node identity/attempt');
 // runner_dispatch.go + node_outputs.go: on an artifact-transfer Runner,
 // upstream results are streamed by exact artifact ID and SHA. The subject
 // workflow has no declared upstream output paths. workspace_artifacts.go
 // excludes synthetic result.md from archived restores; therefore no other
 // Inputs (including Restore) are valid in this specific harness.
 check(inv.artifactTransfer===true&&noArray(inv.archivedFiles)&&Array.isArray(inv.inputs)&&inv.inputs.length===2&&
  inv.inputs.every(i=>keys(i,['path','artifactId','sha256'])),'unexpected streamed input set');
 check(Array.isArray(artifacts)&&artifacts.length===2&&artifacts.every(plain)&&Array.isArray(run.artifacts)&&
  run.artifacts.length<=64&&run.artifacts.every(plain),'unexpected artifact inventory');

 const pins=contextNodes.map(nodeId=>{
  const observed=artifacts.filter(a=>a.nodeId===nodeId);
  const matches=run.artifacts.filter(a=>a.nodeId===nodeId&&a.name==='result');
  check(observed.length===1&&matches.length===1,'missing/ambiguous result');
  const a=observed[0],meta=matches[0];
  const body=textBytes(a.body);
  check(id(a.id)&&a.runId===run.id&&a.nodeId===nodeId&&a.attempt===1&&a.name==='result'&&
   hex(a.sha256)&&meta.id===a.id&&meta.runId===run.id&&meta.attempt===1&&meta.path==='result.md'&&
   meta.mediaType==='text/markdown'&&(meta.repositoryDir===undefined||meta.repositoryDir==='')&&
   meta.size===body.length&&meta.sha256===a.sha256&&sha(body)===a.sha256&&
   run.artifacts.filter(x=>x.id===a.id).length===1,'artifact identity or byte digest');
  const path=contextPath(nodeId);
  const inputs=inv.inputs.filter(i=>i.path===path);
  check(inputs.length===1&&inputs[0].artifactId===a.id&&inputs[0].sha256===a.sha256,'input binding');
  return {path,sha256:a.sha256,bytes:body.length};
 });

 // Baseline must carry no selected skill, including bytes/definitions not
 // in agent.skills. Guided selection is the exact single lf-tdd binary file
 // resolved by Engine assets.go; no additional file or skill may be read.
 const guided=exactArray(expectedSkills,['lf-tdd']);
 check((guided||exactArray(expectedSkills,[]))&&hex(skillSha),'invalid expected skill selection');
 if(!guided){
  check(noArray(inv.agent.skills)&&noArray(inv.assets.skills)&&noObject(inv.assets.skillFiles),'unexpected baseline skill');
  return pins;
 }
 check(exactArray(inv.agent.skills,['lf-tdd'])&&Array.isArray(inv.assets.skills)&&inv.assets.skills.length===1&&
  plain(inv.assets.skills[0])&&inv.assets.skills[0].id==='lf-tdd'&&keys(inv.assets.skillFiles,['lf-tdd'])&&
  keys(inv.assets.skillFiles['lf-tdd'],['SKILL.md']),'guided skill binding');
 const bytes=skillBytes(inv.assets.skillFiles['lf-tdd']['SKILL.md']);
 const refs=inv.assets.skills[0].fileRefs;
 check(Array.isArray(refs)&&refs.length===1&&plain(refs[0])&&refs[0].path==='SKILL.md'&&
  refs[0].sha256===skillSha&&refs[0].size===bytes.length&&sha(bytes)===skillSha,'guided skill byte identity');
 return [...pins,{path:'.agentflow/'+agentId+'/skills/lf-tdd/SKILL.md',sha256:skillSha,bytes:bytes.length}];
}
