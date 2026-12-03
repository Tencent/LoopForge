import {test} from 'node:test';
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {tddContextReadPins} from '../lib/uec-tdd-context-pins.mjs';

const sha=x=>createHash('sha256').update(x).digest('hex');
const bytes=x=>Buffer.byteLength(x);
const skill='TDD synthetic guide, dòng tiếng Việt\n';
function fixture(guided=false){
 const run={id:'run_1',status:'succeeded',nodes:{
  subject:{status:'succeeded',attempt:1},checkout:{status:'succeeded',attempt:1},isolation:{status:'succeeded',attempt:1}
 },artifacts:[]};
 const artifacts=['checkout','isolation'].map((nodeId,i)=>({
  id:'artifact-'+i,runId:run.id,nodeId,attempt:1,name:'result',sha256:sha(nodeId+' dữ liệu\n'),body:nodeId+' dữ liệu\n'
 }));
 run.artifacts=artifacts.map(({body,...a})=>({...a,path:'result.md',mediaType:'text/markdown',size:bytes(body),content:''}));
 run.artifacts.push({id:'artifact-other',runId:run.id,nodeId:'subject',attempt:1,name:'subject-report'});
 const agentId='agent_X-1',expectedSkills=guided?['lf-tdd']:[],skillSha=sha(skill);
 const task={id:'task_0',runId:run.id,nodeId:'subject',attempt:1,status:'success',invocation:{
  runId:run.id,nodeId:'subject',artifactTransfer:true,
  agent:{id:agentId,skills:[...expectedSkills]},
  assets:{skills:guided?[{id:'lf-tdd',fileRefs:[{path:'SKILL.md',size:bytes(skill),sha256:skillSha}]}]:null,
    ...(guided?{skillFiles:{'lf-tdd':{'SKILL.md':Buffer.from(skill).toString('base64')}}}:{})},
  inputs:artifacts.map(a=>({path:'.agentflow/inputs/'+a.nodeId+'/result.md',artifactId:a.id,sha256:a.sha256}))
 }};
 return {run,task,agentId,expectedSkills,skillSha,artifacts};
}
const pins=f=>f.artifacts.map(a=>({path:'.agentflow/inputs/'+a.nodeId+'/result.md',sha256:a.sha256,bytes:bytes(a.body)}));
const reject=(fn,guided=false)=>{const f=fixture(guided);fn(f);assert.throws(()=>tddContextReadPins(f),/context pin/);};
test('baseline: exact Engine artifacts and streamed task inputs produce only two byte/digest pins',()=>{
 const f=fixture();
 const before=structuredClone(f);
 assert.deepEqual(tddContextReadPins(f),pins(f));
 assert.deepEqual(f,before);
 for(const pin of tddContextReadPins(f))assert.deepEqual(Object.keys(pin).sort(),['bytes','path','sha256']);
});
test('baseline accepts Go nil or empty skill slices/maps only; input order does not change output',()=>{
 const f=fixture();
 delete f.task.invocation.agent.skills;
 f.task.invocation.assets.skills=[];
 f.task.invocation.assets.skillFiles={};
 f.task.invocation.inputs.reverse();f.artifacts.reverse();
 const expect=pins(f).reverse();
 assert.deepEqual(tddContextReadPins(f),expect);
 delete f.task.invocation.assets.skillFiles;
 f.task.invocation.agent.skills=null;
 f.task.invocation.assets.skills=null;
 assert.deepEqual(tddContextReadPins(f),expect);
});
test('guided: exact selected lf-tdd skill adds only the agent-bound path and UTF-8 size pin',()=>{
 const f=fixture(true);
 assert.deepEqual(tddContextReadPins(f),[...pins(f),{path:'.agentflow/'+f.agentId+'/skills/lf-tdd/SKILL.md',sha256:f.skillSha,bytes:bytes(skill)}]);
});
test('reject mismatched task, invocation, unsafe identifiers or execution attempts',()=>{
 for(const change of [
  f=>f.task.runId='other',f=>f.task.invocation.runId='other',
  f=>f.task.nodeId='reviewer',f=>f.task.invocation.nodeId='reviewer',
  f=>f.task.attempt=2,f=>f.task.status='failed',f=>f.run.status='failed',
  f=>f.run.nodes.checkout.attempt=2,f=>f.run.nodes.isolation.status='failed',
  f=>f.task.invocation.agent.id='different',f=>f.task.id='../task',
  f=>{f.agentId='../agent';f.task.invocation.agent.id=f.agentId;},
  f=>{f.run.id='x'.repeat(129);f.task.runId=f.task.invocation.runId=f.run.id;},
 ])reject(change);
});
test('reject missing/duplicate/unexpected artifact identity, attempt or metadata',()=>{
 for(const change of [
  f=>f.artifacts.pop(),f=>f.artifacts.push({...f.artifacts[0]}),
  f=>f.run.artifacts.push({...f.run.artifacts[0]}),
  f=>f.run.artifacts.push({...f.run.artifacts[0],id:'old-attempt',attempt:2}),
  f=>f.run.artifacts[2].id=f.artifacts[0].id,
  f=>f.artifacts[0].runId='other',f=>f.run.artifacts[0].runId='other',
  f=>f.artifacts[0].id='artifact-forged',f=>f.run.artifacts[0].id='other',
  f=>f.artifacts[0].nodeId='isolation',f=>f.artifacts[0].attempt=2,
  f=>f.run.artifacts[0].attempt=2,f=>f.artifacts[0].name='report',
  f=>f.run.artifacts[0].path='other.md',f=>f.run.artifacts[0].mediaType='text/plain',
  f=>f.run.artifacts[0].repositoryDir='checkout',
  f=>{f.artifacts[0].id=f.run.artifacts[0].id=f.task.invocation.inputs[0].artifactId='../../other'},
 ])reject(change);
});
test('reject altered artifact bytes, digest, size, malformed UTF-8 or oversized content',()=>{
 for(const change of [
  f=>f.artifacts[0].body+='modified',
  f=>{f.artifacts[0].body='';const a=f.artifacts[0];a.sha256=sha(a.body);Object.assign(f.run.artifacts[0],{size:0,sha256:a.sha256});f.task.invocation.inputs[0].sha256=a.sha256;},
  f=>f.artifacts[0].sha256='a'.repeat(64),
  f=>f.run.artifacts[0].sha256='a'.repeat(64),f=>f.run.artifacts[0].size++,
  f=>f.run.artifacts[0].size=String(f.run.artifacts[0].size),
  f=>{f.artifacts[0].body='\ud800';const a=f.artifacts[0];a.sha256=sha(a.body);Object.assign(f.run.artifacts[0],{size:bytes(a.body),sha256:a.sha256});f.task.invocation.inputs[0].sha256=a.sha256;},
  f=>{f.artifacts[0].body='a'.repeat(524289);const a=f.artifacts[0];a.sha256=sha(a.body);Object.assign(f.run.artifacts[0],{size:bytes(a.body),sha256:a.sha256});f.task.invocation.inputs[0].sha256=a.sha256;},
 ])reject(change);
});
test('stream-only exact inputs: reject extra/duplicate/restore/legacy inline/content or cross-bind',()=>{
 for(const change of [
  f=>f.task.invocation.artifactTransfer=false,f=>delete f.task.invocation.artifactTransfer,
  f=>f.task.invocation.inputs.pop(),f=>f.task.invocation.inputs.push({...f.task.invocation.inputs[0]}),
  f=>f.task.invocation.inputs.push({path:'src/service.mjs',artifactId:'artifact-other',sha256:'a'.repeat(64),restore:true}),
  f=>f.task.invocation.inputs[0].restore=true,f=>f.task.invocation.inputs[0].restore=false,
  f=>f.task.invocation.inputs[0].content=f.artifacts[0].body,
  f=>f.task.invocation.inputs[0]={path:f.task.invocation.inputs[0].path,content:f.artifacts[0].body},
  f=>f.task.invocation.inputs[0]={path:f.task.invocation.inputs[0].path,content:'different'},
  f=>f.task.invocation.inputs[0].path='.agentflow/inputs/checkout/../isolation/result.md',
  f=>f.task.invocation.inputs[0].path='/workspace/.agentflow/inputs/checkout/result.md',
  f=>f.task.invocation.inputs[0].artifactId=f.task.invocation.inputs[1].artifactId,
  f=>f.task.invocation.inputs[0].sha256=f.task.invocation.inputs[1].sha256,
  f=>f.task.invocation.archivedFiles=[{path:'result.md',content:'x'}],
 ])reject(change);
});
test('baseline rejects any unexpected selected skill or asset/bytes, even a valid lf-tdd body',()=>{
 for(const change of [
  f=>f.task.invocation.agent.skills=['lf-tdd'],
  f=>f.task.invocation.assets.skills=[{id:'lf-tdd'}],
  f=>f.task.invocation.assets.skillFiles={'lf-tdd':{'SKILL.md':Buffer.from(skill).toString('base64')}},
  f=>f.task.invocation.assets.skillFiles={'unexpected':{}},
  f=>f.task.invocation.agent.skills='',
  f=>f.task.invocation.assets.skills={},
  f=>f.expectedSkills=['other'],
 ])reject(change);
});
test('guided rejects missing/duplicate/extra/wrong selection, refs, files, hashes and noncanonical Base64',()=>{
 for(const change of [
  f=>f.expectedSkills=[],f=>f.expectedSkills=['lf-tdd','lf-tdd'],f=>f.task.invocation.agent.skills=[],
  f=>f.task.invocation.agent.skills.push('other'),f=>f.task.invocation.assets.skills.push({id:'lf-tdd'}),
  f=>f.task.invocation.assets.skills[0].id='wrong',f=>delete f.task.invocation.assets.skills[0].fileRefs,
  f=>f.task.invocation.assets.skills[0].fileRefs[0].path='../SKILL.md',
  f=>f.task.invocation.assets.skills[0].fileRefs[0].size++,
  f=>f.task.invocation.assets.skills[0].fileRefs[0].sha256='b'.repeat(64),
  f=>f.task.invocation.assets.skills[0].fileRefs.push({...f.task.invocation.assets.skills[0].fileRefs[0]}),
  f=>delete f.task.invocation.assets.skillFiles,
  f=>f.task.invocation.assets.skillFiles.extra={},
  f=>f.task.invocation.assets.skillFiles['lf-tdd']['extra.md']='YWJj',
  f=>f.task.invocation.assets.skillFiles['lf-tdd']['SKILL.md']+='\n',
  f=>f.task.invocation.assets.skillFiles['lf-tdd']['SKILL.md']='!',
  f=>f.task.invocation.assets.skillFiles['lf-tdd']['SKILL.md']=Buffer.from('different').toString('base64'),
  f=>f.skillSha='c'.repeat(64),
  f=>{const b=Buffer.from([0xff]);f.skillSha=sha(b);f.task.invocation.assets.skillFiles['lf-tdd']['SKILL.md']=b.toString('base64');Object.assign(f.task.invocation.assets.skills[0].fileRefs[0],{size:b.length,sha256:f.skillSha});},
 ])reject(change,true);
});
