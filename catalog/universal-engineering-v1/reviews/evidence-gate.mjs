function evidenceGate(cases,records,revision,options={}){
 if(options.strict===true)return strictEvidenceGate(cases,records,revision);
 const errors=[]; const ids=new Set(cases.map(c=>c.id));const seen=new Map(),runs=new Set(),hashes=new Set();
 const hash=v=>typeof v==="string"&&/^[a-f0-9]{64}$/.test(v);
 const nonblank=v=>typeof v==="string"&&v.trim().length>0;
 for(const r of records){
  if(!ids.has(r.caseId)||!["baseline","guided"].includes(r.arm)){errors.push("unknown case/arm");continue}
  const key=r.caseId+":"+r.arm;if(seen.has(key))errors.push("duplicate arm "+key);seen.set(key,r);
  if(r.sourceRevision!==revision)errors.push("wrong revision "+key);
  if(![r.subjectRun,r.reviewerRun,r.subjectId,r.reviewerId].every(nonblank)||r.subjectRun===r.reviewerRun||r.subjectId===r.reviewerId)errors.push("reviewer not separate "+key);
  for(const run of [r.subjectRun,r.reviewerRun]){if(runs.has(run))errors.push("reused run "+key);runs.add(run)}
  for(const h of [r.traceSha256,r.reviewSha256]){if(!hash(h)||hashes.has(h))errors.push("missing or reused evidence hash "+key);hashes.add(h)}
  if(!["pass","fail"].includes(r.verdict))errors.push("unverified verdict "+key);
  if(r.arm==="guided"&&r.verdict!=="pass")errors.push("guided failed "+key);
 }
 for(const c of cases){for(const arm of ["baseline","guided"])if(!seen.has(c.id+":"+arm))errors.push("missing "+c.id+":"+arm)}
 return {eligibleForHumanReview:errors.length===0,errors,expectedRecords:cases.length*2,receivedRecords:records.length,certified:false};
}
// Strict evaluation checks declared metadata and matched repetitions. It is not
// an attestation of actual execution, package approval or reviewer identity.
function strictEvidenceGate(cases,records,revision){
 const errors=[];
 const nonblank=v=>typeof v==='string'&&v.trim().length>0;
 const hash=v=>typeof v==='string'&&/^[a-f0-9]{64}$/.test(v);
 const result=(minimumRecords=0,expectedRecords=minimumRecords)=>({eligibleForHumanReview:false,errors,minimumRecords,expectedRecords,receivedRecords:Array.isArray(records)?records.length:0,certified:false});
 if(!Array.isArray(cases)||cases.length===0||cases.some(c=>!c||!nonblank(c.id)||!nonblank(c.resourceId)||typeof c.critical!=='boolean')||new Set(cases.map(c=>c.id)).size!==cases.length){errors.push('invalid case matrix');return result()}
 if(typeof revision!=='string'||!/^[a-f0-9]{40}$/.test(revision))errors.push('invalid revision');
 const minimumRecords=cases.reduce((n,c)=>n+2*(c.critical?5:1),0);
 if(!Array.isArray(records)){errors.push('records must be an array');return result(minimumRecords)}
 const groups=new Map(cases.map(c=>[c.id,{repeats:new Set(Array.from({length:c.critical?5:1},(_,i)=>i+1)),profile:null,resourceId:c.resourceId}]));
 const pins=new Map(); // One guided version/hash per matrix resource, across cases and repetitions.
 const normalized=[];
 const matchFields=['model','cli','cliVersion','environmentSha256','fixtureSha256','toolPolicySha256'];
 const repeatId=(id,repeat)=>JSON.stringify([id,repeat]);
 for(const r of records){
  if(!r||typeof r!=='object'||!groups.has(r.caseId)||!['baseline','guided'].includes(r.arm)){errors.push('unknown case/arm');continue}
  if(!Number.isSafeInteger(r.repeat)||r.repeat<1||r.repeat>records.length){errors.push('invalid repeat '+r.caseId);continue}
  const id=repeatId(r.caseId,r.repeat),group=groups.get(r.caseId);
  group.repeats.add(r.repeat);
  if(![r.model,r.cli,r.cliVersion].every(nonblank)||![r.environmentSha256,r.fixtureSha256,r.toolPolicySha256].every(hash))errors.push('missing execution metadata '+id);
  const profile=matchFields.map(field=>r[field]);
  if(group.profile===null)group.profile=profile;
  else if(profile.some((v,i)=>v!==group.profile[i]))errors.push('execution profile mismatch '+id);
  if(r.arm==='baseline'){
   if(r.resourceVersion!==null||r.resourceSha256!==null)errors.push('baseline resource must be absent '+id);
  }else{
   if(!nonblank(r.resourceVersion)||!hash(r.resourceSha256))errors.push('missing guided resource pin '+id);
   const pin=[r.resourceVersion,r.resourceSha256];
   if(!pins.has(group.resourceId))pins.set(group.resourceId,pin);
   else if(pin.some((v,i)=>v!==pins.get(group.resourceId)[i]))errors.push('guided resource drift '+group.resourceId+' '+id);
  }
  normalized.push({...r,caseId:id});
 }
 const expanded=[];
 for(const [id,group] of groups){
  // Required repeats were prepopulated. Any extra repeats must be contiguous.
  if([...group.repeats].some(n=>n>group.repeats.size))errors.push('noncontiguous repeats '+id);
  for(const repeat of group.repeats)expanded.push({id:repeatId(id,repeat)});
 }
 const base=evidenceGate(expanded,normalized,revision);
 errors.push(...base.errors);
 return {...result(minimumRecords,base.expectedRecords),eligibleForHumanReview:errors.length===0};
}
export {evidenceGate};
