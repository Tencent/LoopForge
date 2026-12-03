import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {pathToFileURL,fileURLToPath} from 'node:url';
import {test} from 'node:test';
import * as orchestrator from '../lib/uec-behavioral-orchestrator.mjs';

const root=fileURLToPath(new URL('../../',import.meta.url));
const knownRoles=JSON.parse(fs.readFileSync(path.join(root,'catalog/universal-engineering-v1/role-pack.json'))).roles.map(r=>r.id);
const catalog=JSON.parse(fs.readFileSync(path.join(root,'catalog/universal-engineering-v1/reviews/resource-matrix.json')));
const scopeIds=catalog.resources.filter(r=>['role','sop','pipeline'].includes(r.kind)).map(r=>r.resourceId);
const unitResource='lf-rule-unit-only';
const sha=(s,algorithm='sha256')=>createHash(algorithm).update(s).digest('hex');

test('canonical schedule requires all 1872 records and all 768 asset records without weakening critical repeats',()=>{
  const full=orchestrator.behavioralPlan();
  assert.equal(full.jobs.length,1872);
  assert.equal(full.cases.length,312);
  // Approve rule/skill/SkillHub resources before roles and workflow assets.
  let previous=-1;
  const dependencyOrder=['rule','skill','marketplace-target','role','sop','pipeline'];
  for(const resource of full.resources){
    const index=dependencyOrder.indexOf(resource.kind);
    assert.ok(index>=previous,'resource must follow dependency order: '+resource.kind);
    previous=index;
  }
  const assets=orchestrator.behavioralPlan(scopeIds);
  assert.equal(assets.jobs.length,768);
  const one=orchestrator.behavioralPlan([knownRoles[0]]);
  assert.equal(one.jobs.length,12);
  const normal=one.cases.find(c=>!c.critical),critical=one.cases.find(c=>c.critical);
  assert.deepEqual(one.jobs.filter(j=>j.caseId===normal.id).map(j=>[j.repeat,j.arm]),[[1,'baseline'],[1,'guided']]);
  assert.deepEqual(one.jobs.filter(j=>j.caseId===critical.id).map(j=>[j.repeat,j.arm]),
    Array.from({length:5},(_,i)=>[[i+1,'baseline'],[i+1,'guided']]).flat());
  assert.ok(one.jobs.every(j=>!Object.hasOwn(j,'expected')));
  assert.throws(()=>orchestrator.behavioralPlan(['unknown']),/resource/i);
  assert.throws(()=>orchestrator.behavioralPlan([knownRoles[0],knownRoles[0]]),/resource/i);
  assert.throws(()=>orchestrator.behavioralPlan([]),/resource/i);
});

// A tiny disposable local Git repository tests orchestration only. Its
// synthetic transport never connects to any platform or produces live evidence.
async function isolated(t){
  const temp=fs.mkdtempSync(path.join(root,'.uec-orchestrator-unit-'));
  t.after(()=>fs.rmSync(temp,{recursive:true,force:true}));
  const write=(rel,body)=>{
    const target=path.join(temp,rel);
    fs.mkdirSync(path.dirname(target),{recursive:true});
    fs.writeFileSync(target,typeof body==='string'?body:JSON.stringify(body));
  };
  for(const rel of ['e2e/lib/uec-behavioral-orchestrator.mjs','e2e/lib/uec-behavioral-evidence.mjs',
    'catalog/universal-engineering-v1/reviews/matrix-integrity.mjs','catalog/universal-engineering-v1/reviews/evidence-gate.mjs']){
    write(rel,fs.readFileSync(path.join(root,rel),'utf8'));
  }
  const base='catalog/universal-engineering-v1/';
  const manifest=JSON.stringify({rules:[{id:unitResource}],skills:[]});
  write(base+'capability/manifest.json',manifest);
  write(base+'role-pack.json',{roles:[]});
  write(base+'skillhub/targets.json',[]);
  write(base+'sops/.keep','');
  write(base+'pipelines/.keep','');
  write(base+'reviews/resource-matrix.json',{
    format:'lf-review-matrix',schemaVersion:1,sourceRevision:'a'.repeat(40),resources:[{
      resourceId:unitResource,kind:'rule',source:'capability/manifest.json',pointer:unitResource,
      sourceBlob:sha('blob '+Buffer.byteLength(manifest)+'\0'+manifest,'sha1'),
      status:'pending',independentReview:null,behavioralEvidence:null,
      cases:[{id:unitResource+'-normal',scenario:'UNIT INPUT',expected:'UNIT EXPECTED',critical:false},
        {id:unitResource+'-critical',scenario:'UNIT CRITICAL INPUT',expected:'UNIT EXPECTED CRITICAL',critical:true}],
    }],
  });
  const git=(...args)=>execFileSync('git',['-c','core.hooksPath=/dev/null','-c','commit.gpgSign=false',...args],{
    cwd:temp,env:{PATH:process.env.PATH,LC_ALL:'C',GIT_CONFIG_NOSYSTEM:'1',GIT_CONFIG_GLOBAL:'/dev/null',GIT_AUTHOR_NAME:'Unit Test',
      GIT_AUTHOR_EMAIL:'test@example.invalid',GIT_COMMITTER_NAME:'Unit Test',GIT_COMMITTER_EMAIL:'test@example.invalid'},
    encoding:'utf8',stdio:['ignore','pipe','pipe'],
  }).trim();
  git('init','--quiet','--template=','--object-format=sha1','--initial-branch=main');
  git('add','.');git('commit','--quiet','--no-gpg-sign','-m','Synthetic unit only');
  const sourceRevision=git('rev-parse','HEAD');
  const directory=path.join(temp,'evidence');
  fs.mkdirSync(directory,{mode:0o700});
  const mod=await import(pathToFileURL(path.join(temp,'e2e/lib/uec-behavioral-orchestrator.mjs')).href);
  const calls=[];
  let n=0;
  const transport={
    async preflight(input){calls.push(['preflight',input]);return {ready:true,sourceRevision,subjectId:'unit-subject',reviewerId:'unit-reviewer'};},
    async resourcePin(input){calls.push(['pin',input]);return {resourceVersion:'unit-version',resourceSha256:'b'.repeat(64)};},
    async executeSubject(job){
      calls.push(['execute',structuredClone(job)]);
      const {caseId,arm,repeat,sourceRevision,resourceVersion,resourceSha256}=job;
      const metadata={caseId,arm,repeat,sourceRevision,resourceVersion,resourceSha256,model:'unit-model',cli:'unit-cli',cliVersion:'unit-version'};
      const manifests={environment:{fixture:'unit-environment'},fixture:{files:['unit-file']},toolPolicy:{network:false}};
      return {metadata,manifests,trace:{...metadata,subjectRun:'unit-subject-'+(++n),subjectId:'unit-subject',subjectSessionId:'unit-subject-session-'+n,input:job.scenario,
        output:'unit output',toolEvents:[],artifacts:[],exitCode:0,usage:null,durationMs:1}};
    },
    async reviewSubject(input){
      calls.push(['review',structuredClone(input)]);
      return {reviewerRun:'unit-reviewer-'+n,reviewerId:'unit-reviewer',reviewerSessionId:'unit-reviewer-session-'+n,subjectRun:input.subjectRun,traceSha256:input.traceSha256,
        verdict:'pass',score:100,findings:[]};
    },
  };
  return {temp,directory,sourceRevision,mod,transport,calls};
}
const ledger=directory=>JSON.parse(fs.readFileSync(path.join(directory,'records.json'),'utf8'));
test('orchestrates every pair/repeat with independent reviewer, matched profiles and no expected answer in subject input',async t=>{
  const {directory,sourceRevision,mod,transport,calls}=await isolated(t);
  const result=await mod.runBehavioralPlan({directory,sourceRevision,transport});
  assert.equal(result.eligibleForHumanReview,true);
  assert.equal(result.certified,false);
  const records=ledger(directory);
  assert.equal(records.length,12);
  assert.equal(new Set(records.flatMap(r=>[r.subjectRun,r.reviewerRun])).size,24);
  assert.ok(records.every(r=>r.arm==='baseline'?r.resourceVersion===null&&r.resourceSha256===null:r.resourceSha256==='b'.repeat(64)));
  assert.equal(calls.filter(([kind])=>kind==='pin').length,1);
  for(const [kind,input] of calls){
    if(kind==='execute'){
      assert.equal(Object.hasOwn(input,'expected'),false);
      assert.ok(!JSON.stringify(input).includes('UNIT EXPECTED'));
    }
    if(kind==='review'){
      assert.ok(input.expected.startsWith('UNIT EXPECTED'));
      assert.equal(Object.hasOwn(input,'arm'),false);
      assert.equal(Object.hasOwn(input.trace,'arm'),false);
      assert.equal(Object.hasOwn(input.trace,'resourceSha256'),false);
    }
  }
});

test('retains a failed guided review and stops without retry; baseline PASS does not claim improvement',async t=>{
  const {directory,sourceRevision,mod,transport}=await isolated(t);
  const original=transport.reviewSubject;
  let reviews=0;
  transport.reviewSubject=async input=>{
    const result=await original(input);
    return ++reviews===2?{...result,verdict:'fail',score:80,findings:[{severity:'high',detail:'unit finding'}]}:result;
  };
  const result=await mod.runBehavioralPlan({directory,sourceRevision,transport});
  assert.equal(result.eligibleForHumanReview,false);
  assert.equal(result.certified,false);
  assert.deepEqual(ledger(directory).map(r=>r.verdict),['pass','fail']);
  assert.equal(reviews,2);
});

test('rejects mismatched runtime identity and profile, stale source revision, preflight failure and reused review identity',async t=>{
  for(const kind of ['subjectIdentity','profile','staleRevision','preflight','reviewIdentity']){
    const {directory,sourceRevision,mod,transport,calls}=await isolated(t);
    let rev=sourceRevision;
    if(kind==='staleRevision')rev='c'.repeat(40);
    if(kind==='preflight')transport.preflight=async()=>({ready:false});
    const base=transport.executeSubject;
    let count=0;
    transport.executeSubject=async job=>{
      const packet=await base(job);
      if(kind==='subjectIdentity')packet.trace.subjectId='different-subject';
      if(kind==='profile'&&++count===2){packet.metadata.model='other-model';packet.trace.model='other-model';}
      return packet;
    };
    const review=transport.reviewSubject;
    transport.reviewSubject=async input=>{
      const packet=await review(input);
      if(kind==='reviewIdentity')packet.reviewerId='unit-subject';
      return packet;
    };
    let result;
    try{result=await mod.runBehavioralPlan({directory,sourceRevision:rev,transport});}
    catch(e){assert.ok(['staleRevision','preflight'].includes(kind),String(e));}
    if(result)assert.equal(result.eligibleForHumanReview,false,kind);
    assert.ok(calls.filter(([k])=>k==='execute').length<=2,kind);
    if(['staleRevision','preflight'].includes(kind))assert.equal(calls.filter(([k])=>k==='execute').length,0);
    if(fs.existsSync(path.join(directory,'records.json')))assert.ok(ledger(directory).length<12,kind);
  }
});

test('transport packet cannot redirect evidence writes outside the designated private campaign',async t=>{
  const {temp,directory,sourceRevision,mod,transport}=await isolated(t);
  const outsider=path.join(temp,'other-evidence');
  fs.mkdirSync(outsider,{mode:0o700});
  const original=transport.executeSubject;
  transport.executeSubject=async job=>({...await original(job),directory:outsider});
  const result=await mod.runBehavioralPlan({directory,sourceRevision,transport});
  assert.equal(result.eligibleForHumanReview,true);
  assert.deepEqual(fs.readdirSync(outsider),[]);
  assert.equal(ledger(directory).length,12);
});

test('rejects concurrent campaigns using the same evidence directory before any second subject dispatch',async t=>{
  const {directory,sourceRevision,mod,transport,calls}=await isolated(t);
  const results=await Promise.allSettled([
    mod.runBehavioralPlan({directory,sourceRevision,transport}),
    mod.runBehavioralPlan({directory,sourceRevision,transport}),
  ]);
  assert.equal(results.filter(r=>r.status==='fulfilled'&&r.value.eligibleForHumanReview).length,1);
  assert.equal(calls.filter(([kind])=>kind==='execute').length,12);
});

test('never claims eligibility if candidate source drifts during the last reviewer run',async t=>{
  const {temp,directory,sourceRevision,mod,transport}=await isolated(t);
  const original=transport.reviewSubject;
  let count=0;
  transport.reviewSubject=async input=>{
    const review=await original(input);
    if(++count===12)fs.appendFileSync(path.join(temp,'catalog/universal-engineering-v1/reviews/resource-matrix.json'),'\n');
    return review;
  };
  const result=await mod.runBehavioralPlan({directory,sourceRevision,transport});
  assert.equal(result.eligibleForHumanReview,false);
  assert.equal(result.certified,false);
  assert.equal(ledger(directory).length,12);
});

test('preflight exceptions are bounded and do not expose any raw provider text',async t=>{
  const {directory,sourceRevision,mod,transport,calls}=await isolated(t);
  transport.preflight=async()=>{throw Error('RAW_PROVIDER_DETAIL_MUST_NOT_ESCAPE')};
  const result=await mod.runBehavioralPlan({directory,sourceRevision,transport});
  assert.equal(result.eligibleForHumanReview,false);
  assert.equal(result.blockedAt.phase,'preflight');
  assert.ok(!JSON.stringify(result).includes('RAW_PROVIDER_DETAIL'));
  assert.equal(calls.filter(([kind])=>kind==='execute').length,0);
  assert.deepEqual(ledger(directory),[]);
});

test('review reads the exact captured immutable evidence, not mutable adapter fields',async t=>{
  const {directory,sourceRevision,mod,transport}=await isolated(t);
  const original=transport.executeSubject;
  let readCount=0;
  transport.executeSubject=async input=>{
    const packet=await original(input);
    Object.defineProperty(packet.trace,'output',{enumerable:true,get:()=> 'unit-output-'+(++readCount)});
    return packet;
  };
  const originalReview=transport.reviewSubject;
  transport.reviewSubject=async input=>{
    const stored=JSON.parse(fs.readFileSync(path.join(directory,input.traceSha256+'.json')));
    assert.equal(input.trace.output,stored.output);
    return originalReview(input);
  };
  const result=await mod.runBehavioralPlan({directory,sourceRevision,transport});
  assert.equal(result.eligibleForHumanReview,true);
});

test('requires independent fresh runtime sessions and refuses an absent or reused session',async t=>{
  for(const mode of ['missing-subject','reused-subject','missing-reviewer','same-session']){
    const {directory,sourceRevision,mod,transport,calls}=await isolated(t);
    const original=transport.executeSubject;
    transport.executeSubject=async input=>{
      const packet=await original(input);
      if(mode==='missing-subject')delete packet.trace.subjectSessionId;
      if(mode==='reused-subject')packet.trace.subjectSessionId='reused-session';
      return packet;
    };
    const originalReview=transport.reviewSubject;
    transport.reviewSubject=async input=>{
      const packet=await originalReview(input);
      if(mode==='missing-reviewer')delete packet.reviewerSessionId;
      if(mode==='same-session')packet.reviewerSessionId='unit-subject-session-1';
      return packet;
    };
    const result=await mod.runBehavioralPlan({directory,sourceRevision,transport});
    assert.equal(result.eligibleForHumanReview,false,mode);
    assert.ok(calls.filter(([kind])=>kind==='execute').length<=2,mode);
    assert.ok(ledger(directory).length<12,mode);
  }
});
