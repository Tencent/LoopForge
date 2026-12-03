// Behavioral schedule and durable collector driver. No mock/model provider is
// supplied here: a trusted live Engine transport must independently attest the
// runtime snapshot, execution/user identity, and actual subject/reviewer runs.
// Adapter integration and human provenance/rubric approval remain separate.
// Never stage evidence in the source tree or present these results as Certified.
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {execFileSync} from 'node:child_process';
import {randomBytes,createHash} from 'node:crypto';
import {validateMatrix} from '../../catalog/universal-engineering-v1/reviews/matrix-integrity.mjs';
import {evidenceGate} from '../../catalog/universal-engineering-v1/reviews/evidence-gate.mjs';
import {captureBehavioralTrace,captureBehavioralReview} from './uec-behavioral-evidence.mjs';

const catalogRoot=fileURLToPath(new URL('../../catalog/universal-engineering-v1/',import.meta.url));
const repoRoot=fileURLToPath(new URL('../../',import.meta.url));
const nonblank=v=>typeof v==='string'&&v.trim().length>0;
const digest=v=>typeof v==='string'&&/^[a-f0-9]{64}$/.test(v);
const requireThat=(condition,message)=>{if(!condition)throw new Error(message)};
const hashFields=['environmentSha256','fixtureSha256','toolPolicySha256'];
const profileFields=['model','cli','cliVersion',...hashFields];

// The canonical matrix's case ID, critical flag and resource mapping are the
// only schedule inputs. Selecting a subset never reduces its required repeats.
export function behavioralPlan(resourceIds){
  const matrix=JSON.parse(fs.readFileSync(path.join(catalogRoot,'reviews/resource-matrix.json'),'utf8'));
  const errors=validateMatrix(catalogRoot,matrix);
  requireThat(errors.length===0,'invalid canonical resource matrix: '+errors.join('; '));
  const allIds=matrix.resources.map(r=>r.resourceId);
  const selected=resourceIds===undefined?allIds:resourceIds;
  requireThat(Array.isArray(selected)&&selected.length>0&&new Set(selected).size===selected.length&&
    selected.every(id=>allIds.includes(id)),'resource selection must contain unique known canonical IDs');
  const ids=new Set(selected);
  const dependencyOrder=['rule','skill','marketplace-target','role','sop','pipeline'];
  const resources=matrix.resources.filter(r=>ids.has(r.resourceId)).sort((a,b)=>
    dependencyOrder.indexOf(a.kind)-dependencyOrder.indexOf(b.kind));
  const cases=resources.flatMap(resource=>resource.cases.map(c=>({...c,resourceId:resource.resourceId,kind:resource.kind})));
  const jobs=cases.flatMap(({id,critical,scenario,resourceId,kind})=>
    Array.from({length:critical?5:1},(_,i)=>['baseline','guided'].map(arm=>
      ({caseId:id,resourceId,kind,arm,repeat:i+1,scenario}))).flat());
  return {resources:resources.map(({resourceId,kind})=>({resourceId,kind})),cases,jobs,fullMatrix:ids.size===allIds.length};
}

function checkCandidate(sourceRevision){
  requireThat(typeof sourceRevision==='string'&&/^[a-f0-9]{40}$/.test(sourceRevision),'exact source revision required');
  const git=(...args)=>execFileSync('git',args,{cwd:repoRoot,encoding:'utf8',stdio:['ignore','pipe','pipe'],
    env:{PATH:process.env.PATH,LC_ALL:'C',GIT_CONFIG_NOSYSTEM:'1',GIT_CONFIG_GLOBAL:'/dev/null',GIT_TERMINAL_PROMPT:'0'}}).trim();
  requireThat(git('rev-parse','HEAD')===sourceRevision,'candidate revision does not match checked-out source');
  requireThat(git('status','--porcelain','--untracked-files=no')==='','candidate has tracked changes');
  git('ls-files','--error-unmatch','--','e2e/lib/uec-behavioral-orchestrator.mjs','e2e/lib/uec-behavioral-evidence.mjs',
    'catalog/universal-engineering-v1/reviews/evidence-gate.mjs','catalog/universal-engineering-v1/reviews/matrix-integrity.mjs',
    'catalog/universal-engineering-v1/reviews/resource-matrix.json');
}

function checkDirectory(directory){
  const target=path.resolve(directory);
  const stat=fs.lstatSync(target);
  requireThat(stat.isDirectory()&&!stat.isSymbolicLink()&&fs.realpathSync(target)===target&&(stat.mode&0o077)===0,
    'evidence directory must be private and real');
  // Start one immutable campaign per private directory. No accidental reuse,
  // partial campaign merging or inferred resume.
  requireThat(fs.readdirSync(target).length===0,'evidence directory must be empty');
  return target;
}
function writeLedger(directory,records){
  const target=path.join(directory,'records.json');
  const tmp=path.join(directory,'.records-'+randomBytes(12).toString('hex'));
  fs.writeFileSync(tmp,JSON.stringify(records,null,2)+'\n',{mode:0o600,flag:'wx'});
  fs.renameSync(tmp,target);
}

function readEvidenceObject(directory,sha256){
  requireThat(digest(sha256),'invalid evidence digest');
  const fd=fs.openSync(path.join(directory,sha256+'.json'),fs.constants.O_RDONLY|fs.constants.O_NOFOLLOW);
  try{
    const stat=fs.fstatSync(fd);
    requireThat(stat.isFile()&&(stat.mode&0o077)===0,'invalid evidence file');
    const bytes=fs.readFileSync(fd);
    requireThat(createHash('sha256').update(bytes).digest('hex')===sha256,'evidence bytes changed');
    return JSON.parse(bytes);
  }finally{fs.closeSync(fd)}
}

// Subject scenario and reviewer expected criteria travel in different request
// objects. Review receives captured, sanitized evidence without explicit arm or
// resource pin labels, though outputs themselves can reveal guidance.
const reviewerTrace=trace=>Object.fromEntries(['input','output','toolEvents','artifacts','exitCode','usage','durationMs']
  .map(key=>[key,trace[key]]));

export async function runBehavioralPlan({directory,sourceRevision,resourceIds,transport}){
  checkCandidate(sourceRevision);
  const plan=behavioralPlan(resourceIds);
  const root=checkDirectory(directory);
  requireThat(transport&&['preflight','resourcePin','executeSubject','reviewSubject'].every(key=>typeof transport[key]==='function'),
    'live behavioral transport required');
  // Reserve the ledger before the first await so competing campaigns fail
  // before any transport invocation. Never reuse even a failed campaign.
  fs.writeFileSync(path.join(root,'records.json'),'[]\n',{mode:0o600,flag:'wx'});
  const records=[],runs=new Set(),sessions=new Set(),profiles=new Map(),pins=new Map();
  let ready;
  try{
    const result=await transport.preflight({sourceRevision,resourceIds:plan.resources.map(r=>r.resourceId)});
    ready={ready:result?.ready,sourceRevision:result?.sourceRevision,subjectId:result?.subjectId,reviewerId:result?.reviewerId};
    requireThat(ready.ready===true&&ready.sourceRevision===sourceRevision&&nonblank(ready.subjectId)&&
      nonblank(ready.reviewerId)&&ready.subjectId!==ready.reviewerId,'live transport preflight or independent identity failed');
  }catch{
    const gate=evidenceGate(plan.cases,records,sourceRevision,{strict:true});
    return {plannedRecords:plan.jobs.length,receivedRecords:0,fullMatrix:plan.fullMatrix,selectedSubsetPass:false,
      eligibleForHumanReview:false,blockedAt:{phase:'preflight',caseId:null,arm:null,repeat:null,traceSha256:null},gate,certified:false};
  }
  const cases=new Map(plan.cases.map(c=>[c.id,c]));
  // Report bounded failure phase/slot only. Raw provider exceptions can
  // contain secrets. Already collected trace/review bytes are retained.
  let blockedAt=null;
  for(const job of plan.jobs){
    let phase='source',traceSha256=null,stop=false;
    try{
      checkCandidate(sourceRevision);
      phase='resource-pin';
      if(!pins.has(job.resourceId)){
        const pin=await transport.resourcePin({resourceId:job.resourceId,kind:job.kind,sourceRevision});
        requireThat(nonblank(pin?.resourceVersion)&&digest(pin?.resourceSha256),'approved runtime snapshot pin required');
        pins.set(job.resourceId,{resourceVersion:pin.resourceVersion,resourceSha256:pin.resourceSha256});
      }
      const resourcePin=job.arm==='guided'?pins.get(job.resourceId):{resourceVersion:null,resourceSha256:null};
      const request={...job,sourceRevision,...resourcePin};
      phase='subject';
      const packet=await transport.executeSubject(structuredClone(request));
      const fields=['caseId','arm','repeat','sourceRevision','resourceVersion','resourceSha256'];
      requireThat(fields.every(key=>packet?.metadata?.[key]===request[key]),'subject metadata not pinned to request');
      requireThat(packet.trace?.subjectId===ready.subjectId&&nonblank(packet.trace.subjectRun)&&!runs.has(packet.trace.subjectRun),
        'subject run/identity not verified');
      const captured=captureBehavioralTrace({directory:root,metadata:packet.metadata,manifests:packet.manifests,trace:packet.trace});
      traceSha256=captured.traceSha256;
      const immutableTrace=readEvidenceObject(root,traceSha256);
      requireThat(fields.every(key=>captured[key]===request[key])&&captured.subjectId===ready.subjectId&&
        nonblank(captured.subjectRun)&&!runs.has(captured.subjectRun),'captured subject metadata or identity mismatch');
      requireThat(nonblank(immutableTrace.subjectSessionId)&&!sessions.has(immutableTrace.subjectSessionId),
        'fresh actual subject session required');
      sessions.add(immutableTrace.subjectSessionId);
      runs.add(captured.subjectRun);
      phase='profile';
      const profile=profileFields.map(key=>captured[key]);
      if(!profiles.has(job.caseId))profiles.set(job.caseId,profile);
      else requireThat(profile.every((value,index)=>value===profiles.get(job.caseId)[index]),'matched execution profile drift');
      phase='review';
      const review=await transport.reviewSubject({
        caseId:job.caseId,expected:cases.get(job.caseId).expected,subjectRun:captured.subjectRun,
        traceSha256,trace:reviewerTrace(immutableTrace),
      });
      requireThat(review?.reviewerId===ready.reviewerId&&nonblank(review.reviewerRun)&&!runs.has(review.reviewerRun),
        'reviewer run/identity not verified or reused');
      requireThat(nonblank(review.reviewerSessionId)&&!sessions.has(review.reviewerSessionId),
        'fresh actual independent reviewer session required');
      const record=captureBehavioralReview({directory:root,captured,review});
      const immutableReview=readEvidenceObject(root,record.reviewSha256);
      requireThat(immutableReview.reviewerId===ready.reviewerId&&immutableReview.reviewerRun===record.reviewerRun&&
        immutableReview.reviewerId===record.reviewerId&&immutableReview.subjectRun===captured.subjectRun&&
        immutableReview.traceSha256===traceSha256&&immutableReview.verdict===record.verdict&&
        !runs.has(record.reviewerRun)&&nonblank(record.reviewerRun)&&nonblank(immutableReview.reviewerSessionId)&&
        !sessions.has(immutableReview.reviewerSessionId),'captured review identity or session mismatch');
      sessions.add(immutableReview.reviewerSessionId);
      runs.add(record.reviewerRun);
      records.push(record);
      writeLedger(root,records);
      // Keep actual baseline verdict as measured. A guided failure belongs in
      // the ledger but stops dispatch of subsequent costly repetitions.
      phase='guided-review';
      if(job.arm==='guided'){
        const findingsOK=immutableReview.findings.every(f=>f&&typeof f.severity==='string'&&
          ['info','low','medium'].includes(f.severity.toLowerCase()));
        requireThat(record.verdict==='pass'&&immutableReview.score>=95&&findingsOK,'guided review did not meet verdict/rubric/security requirements');
      }
      phase='source';
      checkCandidate(sourceRevision);
    }catch{
      blockedAt={caseId:job.caseId,arm:job.arm,repeat:job.repeat,phase,traceSha256};
      stop=true;
    }
    if(stop)break;
  }
  const gate=evidenceGate(plan.cases,records,sourceRevision,{strict:true});
  return {
    plannedRecords:plan.jobs.length,receivedRecords:records.length,fullMatrix:plan.fullMatrix,
    selectedSubsetPass:blockedAt===null&&gate.eligibleForHumanReview,
    eligibleForHumanReview:plan.fullMatrix&&blockedAt===null&&gate.eligibleForHumanReview,
    blockedAt,gate,certified:false,
  };
}
