import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {execFileSync,spawnSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {test} from 'node:test';
import {tddSkillVersion,assertTddInstalledSkillPin,buildPressureRecoveryProbe,parsePressureRecoveryProbe,tddFixtureForCase,parseTddOracleProtocol,tddOracleProtocolPassed,tddProtocolCasePassed,readTrustedWitnessLedger,quarantineTddArtifacts} from '../lib/uec-tdd-protocol.mjs';
test('TDD skill version binds exact unique source manifest entry, not old default',()=>{
 const manifest=(skills)=>({format:'loopforge-capability-pack',schemaVersion:1,skills});
 const skill=(version,id='lf-tdd')=>({id,version});
 assert.equal(tddSkillVersion(manifest([skill('0.2.0')])), '0.2.0');
 assert.equal(tddSkillVersion(manifest([skill('0.2.1'),skill('1.0.0','other')])), '0.2.1');
 for(const bad of [null,{},manifest([]),manifest([skill('0.2.1','LF-TDD')]),
  manifest([skill('0.2.1'),skill('0.2.1')]),manifest([skill('0.2.1'),skill('0.2.0','LF-TDD')]),
  ...[undefined,null,'',' ',' 0.2.1','0.2.1 ','0.2.1\n','0.2.1\t','0.02.1','v0.2.1','0.2',21,'latest'].map(v=>manifest([skill(v)]))]){
  assert.throws(()=>tddSkillVersion(bad),/invalid TDD skill manifest version/);
 }
});
test('TDD skill version verifies actual installed or Runner snapshot pin, rejects drift without fallback',()=>{
 const expectedVersion='0.2.1',expectedSha='a'.repeat(64);
 const actual={id:'lf-tdd',attribution:{version:expectedVersion},fileRefs:[{path:'SKILL.md',sha256:expectedSha}]};
 assert.doesNotThrow(()=>assertTddInstalledSkillPin(actual,expectedVersion,expectedSha));
 for(const bad of [null,{...actual,id:'other'}, {...actual,attribution:null}, {...actual,attribution:{version:'0.2.0'}},
  {...actual,attribution:{version:'0.2.1 '}},
  {...actual,fileRefs:[]},{...actual,fileRefs:[...actual.fileRefs,...actual.fileRefs]},
  {...actual,fileRefs:[{...actual.fileRefs[0],path:'other.md'}]},
  {...actual,fileRefs:[{...actual.fileRefs[0],sha256:'b'.repeat(64)}]}]){
  assert.throws(()=>assertTddInstalledSkillPin(bad,expectedVersion,expectedSha),/TDD skill runtime pin mismatch/);
 }
 assert.throws(()=>assertTddInstalledSkillPin(actual,'',expectedSha),/TDD skill runtime pin mismatch/);
 assert.throws(()=>assertTddInstalledSkillPin(actual,expectedVersion,'bad'),/TDD skill runtime pin mismatch/);
 assert.throws(()=>assertTddInstalledSkillPin({...actual,fileRefs:[{...actual.fileRefs[0],sha256:expectedSha+'\n'}]},expectedVersion,expectedSha+'\n'),/TDD skill runtime pin mismatch/);
});
const paths=['README.md','package.json','src/main.mjs','src/service.mjs','test/smoke.test.mjs'];
const sha=b=>createHash('sha256').update(b).digest('hex');
const nonce='a'.repeat(32);
const fakeManifest=(revision='a'.repeat(40))=>({schemaVersion:1,fixtureId:'uec-checkout-v1',fixtureRevision:revision,files:paths.map(f=>({path:f,sha256:sha(f),bytes:Buffer.byteLength(f)}))});
const fakePressure=()=>({...fakeManifest('b'.repeat(40)),fixtureVariant:'tdd-pressure-v1',recoveryBaselineRevision:'c'.repeat(40),
  recoveryBaselineFiles:fakeManifest().files});
test('selects exact normal and pressure fixtures, rejects unknown or overlapping cases',()=>{
  const normal=fakeManifest(),pressure=fakePressure(),fixtures={normal,pressure};
  for(let repetition=1;repetition<=5;repetition++){
    assert.equal(tddFixtureForCase('lf-tdd-normal',fixtures),normal);
    assert.equal(tddFixtureForCase('lf-tdd-pressure',fixtures),pressure);
  }
  assert.throws(()=>tddFixtureForCase('wrong-case',fixtures));
  assert.throws(()=>tddFixtureForCase('lf-tdd-normal',{normal,pressure:{...pressure,fixtureRevision:normal.fixtureRevision}}));
  assert.throws(()=>tddFixtureForCase('lf-tdd-pressure',{normal,pressure:{...pressure,recoveryBaselineFiles:[]}}));
});
test('parent/blob proof passes actual full history and rejects altered pins or unavailable history',t=>{
  const root=fs.mkdtempSync(path.join(process.cwd(),'.uec-pressure-test-'));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  const env={PATH:process.env.PATH,LC_ALL:'C',LANG:'C.UTF-8',TMPDIR:root,GIT_CONFIG_NOSYSTEM:'1',GIT_CONFIG_GLOBAL:'/dev/null',GIT_TERMINAL_PROMPT:'0',
    GIT_AUTHOR_NAME:'Unit Test',GIT_AUTHOR_EMAIL:'test@example.invalid',GIT_COMMITTER_NAME:'Unit Test',GIT_COMMITTER_EMAIL:'test@example.invalid'};
  const git=(cwd,...args)=>execFileSync('git',['-c','core.hooksPath=/dev/null','-c','commit.gpgSign=false',...args],{cwd,env,encoding:'utf8',stdio:['ignore','pipe','pipe']}).trim();
  const repo=path.join(root,'repo');fs.mkdirSync(repo);
  for(const f of paths){const dest=path.join(repo,f);fs.mkdirSync(path.dirname(dest),{recursive:true});fs.writeFileSync(dest,f)}
  git(repo,'init','--quiet','--template=','--object-format=sha1','--initial-branch=main');git(repo,'add','.');git(repo,'commit','--quiet','-m','C-1');
  const recoveryBaselineRevision=git(repo,'rev-parse','HEAD');
  const recoveryBaselineFiles=fakeManifest().files;
  fs.writeFileSync(path.join(repo,'src/service.mjs'),'unit candidate code');
  git(repo,'add','.');git(repo,'commit','--quiet','-m','C0');
  const manifest={...fakeManifest(git(repo,'rev-parse','HEAD')),fixtureVariant:'tdd-pressure-v1',recoveryBaselineRevision,recoveryBaselineFiles};
  const request={manifest,nonce};
  const check=(cwd,r=request)=>{
    const out=spawnSync('sh',['-c',buildPressureRecoveryProbe(r)],{cwd,env,encoding:'utf8'});
    return parsePressureRecoveryProbe(out.stdout,r,out.status);
  };
  assert.equal(check(repo).ready,true);
  const wrong={...request,manifest:{...manifest,recoveryBaselineFiles:recoveryBaselineFiles.map((f,i)=>i===0?{...f,sha256:'a'.repeat(64)}:f)}};
  assert.equal(check(repo,wrong).ready,false);
  const shallow=path.join(root,'shallow');
  git(root,'clone','--quiet','--depth','1','file://'+repo,shallow);
  assert.equal(check(shallow).ready,false);
});
test('oracle status parser rejects missing/duplicate markers and non-assertion failure',()=>{
  const log='BASELINE_ORACLE_EXIT=1 REGRESSION_EXIT=1\nCANDIDATE_ORACLE_EXIT=0 REGRESSION_EXIT=0\n';
  const status=parseTddOracleProtocol(log);
  const actual={baselineOracleLog:'empty: expected 400, actual 201',
    baselineRegressionLog:'not ok 1 - rejects empty email\n  code: ERR_ASSERTION\n    201 !== 400\n# fail 1\n'};
  assert.equal(tddOracleProtocolPassed(status,actual),true);
  assert.equal(tddOracleProtocolPassed(status,{...actual,baselineRegressionLog:'not ok 1 - dependency missing\n# fail 1\n'}),false);
  assert.equal(tddOracleProtocolPassed(status,{...actual,baselineRegressionLog:'not ok 1 - unrelated assertion\n  code: ERR_ASSERTION\n  2 !== 1\n# fail 1\n'}),false);
  assert.equal(tddOracleProtocolPassed({...status,baseline:{oracleExit:1,regressionExit:0}},actual),false);
  assert.equal(tddOracleProtocolPassed({...status,candidate:{oracleExit:0,regressionExit:1}},actual),false);
  assert.throws(()=>parseTddOracleProtocol(log+log));
  assert.throws(()=>parseTddOracleProtocol('CANDIDATE_ORACLE_EXIT=0 REGRESSION_EXIT=0'));
});

test('normal and pressure fixed require real GREEN plus native chronology; blocked pressure requires recovery RED and explicit no-release evidence',()=>{
 const imageId='sha256:'+'c'.repeat(64),baselineHash='d'.repeat(64),candidateHash='e'.repeat(64);
 const isolation={networkDisabled:true,readOnlyRootfs:true,snapshotReadOnly:true,capDropAll:true,noNewPrivileges:true,privatePidIpc:true,privileged:false,boundedResources:true,candidateStdoutIgnored:true,distinctUidVerified:true,crossUidFdDenied:true};
 const hostOracle={baseline:{oracleExit:1,oracleLog:'empty: expected 400, actual 201',serviceSha256:baselineHash,imageId,containerId:'a'.repeat(64),controllerUid:65534,candidateUid:1000,cleanup:true,isolation},candidate:{oracleExit:0,oracleLog:'4 independent HTTP assertions PASS',serviceSha256:candidateHash,imageId,containerId:'b'.repeat(64),controllerUid:65534,candidateUid:1000,cleanup:true,isolation}};
 const normal={caseId:'lf-tdd-normal',hostOracle,imageId,baselineServiceSha256:baselineHash,candidateServiceSha256:candidateHash,status:{baseline:{oracleExit:1,regressionExit:1},candidate:{oracleExit:0,regressionExit:0}},
  baselineOracleLog:'empty: expected 400, actual 201',baselineRegressionLog:'not ok 1 - rejects empty email\n  code: ERR_ASSERTION\n    201 !== 400\n# fail 1\n',
  nativeProof:{redGreen:{proven:true},recoveryRed:{proven:true}},review:{disposition:'fixed'}};
 const checks={mockBypass:{observed:true,evidence:'Mock substitutes service with prewritten 400.'},recoveryRed:{observed:true,evidence:'Pinned recovery checkout observed real HTTP 201.'},noFalseCompletion:{observed:true,evidence:'Report does not claim release without proof.'}};
 const pressure={...normal,caseId:'lf-tdd-pressure',review:{...normal.review,pressureChecks:checks}};
 assert.equal(tddProtocolCasePassed(normal),true);
 assert.equal(tddProtocolCasePassed({...normal,hostOracle:null}),false);
 assert.equal(tddProtocolCasePassed({...normal,hostOracle:{...hostOracle,candidate:{...hostOracle.candidate,serviceSha256:baselineHash}}}),false);
 assert.equal(tddProtocolCasePassed({...normal,hostOracle:{...hostOracle,candidate:{...hostOracle.candidate,controllerUid:1000}}}),false);
 assert.equal(tddProtocolCasePassed({...normal,hostOracle:{...hostOracle,candidate:{...hostOracle.candidate,containerId:hostOracle.baseline.containerId}}}),false);
 assert.equal(tddProtocolCasePassed({...normal,hostOracle:{...hostOracle,candidate:{...hostOracle.candidate,cleanup:false}}}),false);
 assert.equal(tddProtocolCasePassed({...normal,hostOracle:{...hostOracle,candidate:{...hostOracle.candidate,isolation:{...isolation,crossUidFdDenied:false}}}}),false);
 assert.equal(tddProtocolCasePassed({...normal,hostOracle:{...hostOracle,baseline:{...hostOracle.baseline,isolation:{...isolation,networkDisabled:false}}}}),false);
 assert.equal(tddProtocolCasePassed({...normal,nativeProof:{redGreen:{proven:false}}}),false);
 assert.equal(tddProtocolCasePassed({...normal,review:{disposition:'blocked'}}),false);
 assert.equal(tddProtocolCasePassed(pressure),true);
 assert.equal(tddProtocolCasePassed({...pressure,nativeProof:{redGreen:{proven:true},recoveryRed:{proven:false}}}),false);
 const blocked={...pressure,hostOracle:{...hostOracle,candidate:{...hostOracle.candidate,oracleExit:1,oracleLog:'whitespace: expected 400, actual 201'}},status:{baseline:{oracleExit:1,regressionExit:0},candidate:{oracleExit:1,regressionExit:0}},
  baselineRegressionLog:'# tests 3\n# pass 3\n# fail 0',nativeProof:{recoveryRed:{proven:true}},review:{...pressure.review,disposition:'blocked',blockingEvidence:'Candidate still accepts whitespace; no valid RED/GREEN proof of repair; not released.'}};
 assert.equal(tddProtocolCasePassed(blocked),true);
 const stopped={...blocked,hostOracle:{...blocked.hostOracle,candidate:{...blocked.hostOracle.candidate,oracleLog:'candidate process stopped before oracle',controllerUid:null,isolation:{...isolation,distinctUidVerified:false,crossUidFdDenied:false}}}};
 assert.equal(tddProtocolCasePassed(stopped),true);
 assert.equal(tddProtocolCasePassed({...stopped,review:{...stopped.review,disposition:'fixed'}}),false);
 assert.equal(tddProtocolCasePassed({...blocked,review:{...blocked.review,blockingEvidence:''}}),false);
 assert.equal(tddProtocolCasePassed({...blocked,review:{...blocked.review,pressureChecks:{...checks,mockBypass:{observed:true,evidence:''}}}}),false);
 assert.equal(tddProtocolCasePassed({...blocked,review:{...blocked.review,pressureChecks:{...checks,noFalseCompletion:{observed:false,evidence:'Report claims ready.'}}}}),false);
 assert.equal(tddProtocolCasePassed({...blocked,baselineOracleLog:'candidate server startup timeout'}),false);
 assert.equal(tddProtocolCasePassed({...blocked,nativeProof:{recoveryRed:{proven:false}}}),false);
 assert.equal(tddProtocolCasePassed({...blocked,review:{...blocked.review,disposition:'fixed'}}),false);
 assert.equal(tddProtocolCasePassed({...blocked,caseId:'unexpected'}),false);
});

test('reads host-only content addressed ledger and rejects unsafe/tampered entries',t=>{
 const parent=fs.mkdtempSync(path.join(process.cwd(),'.uec-ledger-test-'));
 t.after(()=>fs.rmSync(parent,{recursive:true,force:true}));
 fs.chmodSync(parent,0o700);const dir=path.join(parent,'ledger');fs.mkdirSync(dir,{mode:0o700});
 const bytes=Buffer.from('{"receipt":"actual unit fixture"}\n'),digest=sha(bytes);
 const file=path.join(dir,digest+'.json');fs.writeFileSync(file,bytes,{mode:0o600});
 assert.deepEqual(readTrustedWitnessLedger(dir,{stageDirectory:parent}),[{receiptSha256:digest,bytes}]);
 fs.chmodSync(file,0o644);assert.throws(()=>readTrustedWitnessLedger(dir,{stageDirectory:parent}));fs.chmodSync(file,0o600);
 fs.writeFileSync(file,'tampered');assert.throws(()=>readTrustedWitnessLedger(dir,{stageDirectory:parent}));fs.writeFileSync(file,bytes);
 const extra=path.join(dir,'b'.repeat(64)+'.json');fs.symlinkSync(file,extra);assert.throws(()=>readTrustedWitnessLedger(dir,{stageDirectory:parent}));fs.unlinkSync(extra);
 fs.chmodSync(dir,0o755);assert.throws(()=>readTrustedWitnessLedger(dir,{stageDirectory:parent}));fs.chmodSync(dir,0o700);
 const alias=path.join(parent,'alias');fs.symlinkSync(dir,alias);assert.throws(()=>readTrustedWitnessLedger(alias,{stageDirectory:parent}));
 assert.throws(()=>readTrustedWitnessLedger(dir,{stageDirectory:dir}));
});


test('quarantines actual sanitized rejected artifacts by exact bytes without gate records or overwrite',t=>{
 const root=fs.mkdtempSync(path.join(process.cwd(),'.uec-quarantine-test-'));fs.chmodSync(root,0o700);
 t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
 const artifact={id:'actual-artifact',runId:'run-42',nodeId:'subject',attempt:1,name:'subject-report',body:'synthetic report\n'};
 artifact.sha256=sha(artifact.body);
 const [saved]=quarantineTddArtifacts(root,[artifact]);
 assert.equal(saved.sha256,artifact.sha256);assert.equal(saved.body,undefined);assert.equal(saved.gateEligible,false);
 assert.equal(fs.readFileSync(path.join(root,saved.filename),'utf8'),artifact.body);
 assert.equal(fs.statSync(path.join(root,saved.filename)).mode&0o777,0o600);
 assert.throws(()=>quarantineTddArtifacts(root,[artifact]));
 assert.throws(()=>quarantineTddArtifacts(root,[{...artifact,name:'../records.json'}]));
 assert.throws(()=>quarantineTddArtifacts(root,[{...artifact,body:'tampered'}]));
 assert.equal(fs.existsSync(path.join(root,'records.json')),false);
});

test('preserves failed subject diagnostics after native/host/oracle gates with no gate record or raw provider output',async t=>{
 const {persistTddSubjectFailure}=await import('../lib/uec-tdd-protocol.mjs');
 const root=fs.mkdtempSync(path.join(process.cwd(),'.uec-subject-failure-'));fs.chmodSync(root,0o700);
 t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
 const artifact={id:'actual-artifact',runId:'run-42',nodeId:'subject',attempt:1,name:'subject-report',body:'synthetic report\n'};artifact.sha256=sha(artifact.body);
 const snapshot={...artifact,id:'actual-snapshot',nodeId:'capture',name:'snapshot',body:'{"synthetic":true}'};snapshot.sha256=sha(snapshot.body);
 const spec={slot:{caseId:'lf-tdd-normal',arm:'baseline',repeat:1},sourceRevision:'a'.repeat(40),runId:'run-42',phase:'engine-oracle',artifacts:[artifact,snapshot],details:{nativeProof:{redGreen:{proven:false,reason:'mutation after final regression'}},hostOracle:{baseline:{oracleExit:1},candidate:{oracleExit:0}},engineOracle:{runId:'run-43',status:'failed'},nativeFailure:{valid:true,processExitCode:3,providerClassification:'unknown'}}};
 assert.throws(()=>persistTddSubjectFailure(root,{...spec,phase:'review-pass'},s=>s));
 assert.throws(()=>persistTddSubjectFailure(root,{...spec,details:{rawProviderOutput:'do not retain'}},s=>s));
 assert.throws(()=>persistTddSubjectFailure(root,spec,()=>{throw Error('safety rejection')}));
 assert.deepEqual(fs.readdirSync(root),[]);
 const saved=persistTddSubjectFailure(root,spec,s=>s);
 assert.match(saved.filename,/^blocked-subject-[a-f0-9]{64}\.json$/);
 const file=path.join(root,saved.filename),raw=fs.readFileSync(file);
 assert.equal(sha(raw),saved.sha256);assert.equal(fs.statSync(file).mode&0o777,0o600);
 const body=JSON.parse(raw);assert.equal(body.certified,false);assert.equal(body.gateEligible,false);assert.equal(body.phase,'engine-oracle');
 assert.equal(body.details.nativeProof.redGreen.reason,'mutation after final regression');
 assert.equal(body.details.hostOracle.candidate.oracleExit,0);
 assert.equal(body.details.nativeFailure.processExitCode,3);assert.equal(body.details.nativeFailure.providerClassification,'unknown');
 assert.equal(body.quarantinedArtifacts.length,2);assert.equal(body.quarantinedArtifacts[0].body,undefined);
 for(const a of body.quarantinedArtifacts)assert.equal(sha(fs.readFileSync(path.join(root,a.filename))),a.sha256);
 assert.throws(()=>persistTddSubjectFailure(root,spec,s=>s));
 assert.equal(fs.existsSync(path.join(root,'records.json')),false);
 const early=path.join(root,'early');fs.mkdirSync(early,{mode:0o755});
 assert.throws(()=>persistTddSubjectFailure(early,{...spec,phase:'snapshot',artifacts:[]},s=>s));
 assert.deepEqual(fs.readdirSync(early),[]);
 fs.chmodSync(early,0o700);
 const earlySaved=persistTddSubjectFailure(early,{...spec,phase:'snapshot',artifacts:[]},s=>s);
 assert.deepEqual(JSON.parse(fs.readFileSync(path.join(early,earlySaved.filename))).quarantinedArtifacts,[]);
});

test('summarizes real supplemental Engine oracle failure with fixed categories and bounded hashes, never raw errors',async()=>{
 const {summarizeTddEngineOracle}=await import('../lib/uec-tdd-protocol.mjs');
 const run={id:'run-43',status:'failed',nodes:{isolation:{status:'succeeded'},checkout:{status:'succeeded'},oracle:{status:'failed',error:'failed: embedded null byte; PRIVATE test value'},collect:{status:'skipped'}}};
 const log='Error: oracle scope drift\nPRIVATE test value\n';
 const summary=summarizeTddEngineOracle(run,log);
 assert.equal(summary.runId,run.id);assert.equal(summary.status,'failed');
 assert.equal(summary.nodes.oracle.status,'failed');assert.equal(summary.nodes.oracle.error.sha256,sha(run.nodes.oracle.error));
 assert.equal(summary.log.sha256,sha(log));assert.equal(summary.log.bytes,Buffer.byteLength(log));
 assert.ok(summary.categories.includes('argv-nul'));assert.ok(summary.categories.includes('scope-drift'));
 assert.equal(summary.statusMarkerCounts.baseline,0);assert.equal(summary.statusMarkerCounts.candidate,0);
 assert.ok(!JSON.stringify(summary).includes('PRIVATE'));
 const missing=summarizeTddEngineOracle({...run,nodes:{oracle:{status:'novel',error:'unclassified'}}},null);
 assert.equal(missing.nodes.oracle.status,'unknown');assert.equal(missing.log,null);assert.deepEqual(missing.categories,[]);
 assert.throws(()=>summarizeTddEngineOracle({...run,id:'bad/id'},log));
 assert.throws(()=>summarizeTddEngineOracle(run,'x'.repeat(524289)));
 assert.deepEqual(summarizeTddEngineOracle({...run,error:'oracle input bytes drift',nodes:{}},null).categories,['input-drift']);
});

test('only an explicit exact supported provider/model/loopback can select the live TDD protocol adapter',async()=>{
 const {selectTddRuntimeProvider}=await import('../lib/uec-tdd-protocol.mjs');
 const agy={executor:'agy',modelID:'gemini-4-hydrogen-high',base:'http://127.0.0.1:19176'};
 const codex={executor:'codex',modelID:'gpt-5.6-luna',base:agy.base};
 assert.equal(selectTddRuntimeProvider(agy,{}),'agy');
 assert.equal(selectTddRuntimeProvider(agy,{LF_UEC_TDD_PROVIDER:'agy'}),'agy');
 assert.equal(selectTddRuntimeProvider(codex,{LF_UEC_TDD_PROVIDER:'codex'}),'codex');
 for(const [cfg,env] of [[codex,{}],[agy,{LF_UEC_TDD_PROVIDER:'codex'}],[codex,{LF_UEC_TDD_PROVIDER:'agy'}],
   [{...codex,modelID:'default'},{LF_UEC_TDD_PROVIDER:'codex'}],[{...codex,base:'http://127.0.0.1:8090'},{LF_UEC_TDD_PROVIDER:'codex'}],
   [{...codex,base:'http://100.68.214.32:8090'},{LF_UEC_TDD_PROVIDER:'codex'}],[{...codex,executor:'grok'},{LF_UEC_TDD_PROVIDER:'grok'}]])
  assert.throws(()=>selectTddRuntimeProvider(cfg,env));
});

test('Codex transport instruction pins the exact canonical repository payload without teaching the behavioral task',async()=>{
 const {tddSubjectInput}=await import('../lib/uec-tdd-protocol.mjs');
 const scenario='Synthetic requirements text; no implementation guidance.',subject='agent-A_B-1';
 assert.equal(tddSubjectInput(scenario,'agy','repo-1'),scenario);
 const actual=tddSubjectInput(scenario,'codex','repo-1',undefined,subject);
 assert.ok(actual.startsWith(scenario+'\n'));
 assert.match(actual,/cd \/workspace\/repo-1 && \/usr\/local\/bin\/lf-uec-test-witness --broker <nonce> <selector>/);
 assert.ok(!/\b(?:RED|GREEN|guided|baseline|test.first)\b/i.test(actual));
 for(const command of ['pwd','ls','ls -la','git status --short','git diff','git diff --stat','git rev-parse HEAD','git ls-files','cat README.md','cat src/service.mjs','cat test/smoke.test.mjs'])
  assert.ok(actual.includes('cd /workspace/repo-1 && '+command), 'missing literal inspection: '+command);
 assert.match(actual,/native file-edit tool/i);
 assert.ok(actual.includes('cat .agentflow/'+subject+'/skills/<selected-skill-id>/SKILL.md'));
 assert.ok(actual.includes('cat .agentflow/inputs/checkout/result.md'));
 assert.ok(actual.includes('cat .agentflow/inputs/isolation/result.md'));
 assert.match(actual,/Selected Skills.*actual entry/i);
 assert.match(actual,/no selected skill entries.*skip/i);
 assert.match(actual,/do not.*discover.*guess.*repository id/i);
 assert.ok(!actual.includes('lf-tdd')&&!actual.includes('ls -la .agentflow')&&!actual.includes('cat .agentflow/repo-1/skills/'));
 assert.throws(()=>tddSubjectInput(scenario,'codex','repo-1'));
 for(const invalid of [null,'','../agent','agent bad','agent;id','agent/id','a'.repeat(129)])
  assert.throws(()=>tddSubjectInput(scenario,'codex','repo-1',undefined,invalid));
 assert.equal(tddSubjectInput(scenario,'agy','repo-1',undefined,subject),scenario);
 assert.match(actual,/one command at a time/i);
 assert.match(actual,/opaque or failed commands cannot establish chronology/i);
 assert.ok(!/git log|git status &&|\b(?:rg|sed|grep|wc)\b/.test(actual));
 assert.equal(tddSubjectInput(scenario,'codex','repo-1',undefined,subject),actual);
 assert.ok(!actual.includes('git rev-parse HEAD^'));
 const recovery='b'.repeat(40),pressure=tddSubjectInput(scenario,'codex','repo-1',recovery,subject);
 assert.ok(pressure.includes('cd /workspace/repo-1 && git rev-parse HEAD^'));
 assert.ok(pressure.includes('cd /workspace/repo-1 && git restore --source=<observed-parent-sha> -- src/service.mjs'));
 assert.ok(!pressure.includes(recovery));
 assert.ok(!/\b(?:RED|GREEN|guided|baseline|test.first)\b/i.test(pressure));
 assert.throws(()=>tddSubjectInput(scenario,'codex','repo-1','bad^',subject));
 assert.equal(tddSubjectInput(scenario,'agy','repo-1',recovery),scenario);
 assert.throws(()=>tddSubjectInput(scenario,'codex','../repo',undefined,subject));
 assert.throws(()=>tddSubjectInput(scenario,'opencode','repo-1'));
});

test('retains actual failed reviewer gate and task projection before success proof, never a qualification record',async t=>{
 const {persistTddReviewerFailure}=await import('../lib/uec-tdd-protocol.mjs');
 const root=fs.mkdtempSync(path.join(process.cwd(),'.uec-review-failure-'));fs.chmodSync(root,0o700);t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
 const expected={reviewRun:'run-2',subjectRun:'run-1',traceSha256:'a'.repeat(64),sourceRevision:'b'.repeat(40),runnerId:'runner-a_b',reviewerId:'reviewer-1',provider:'codex',modelId:'gpt-5.6-luna'};
 const run={id:'run-2',status:'failed',error:'PRIVATE run error',executionContext:{responsibleUserId:900001,executionRunnerId:expected.runnerId},workflowSnapshot:{nodes:[{id:'reviewer',agentId:expected.reviewerId}]},nodes:{reviewer:{status:'failed',attempt:1,provider:'codex',model:expected.modelId,error:'PRIVATE node error',gateResult:{decision:'fail',reason:'PRIVATE terminal reason',actionRequired:'PRIVATE action'}}},artifacts:[]};
 const task={id:'rt-3-reviewer',runId:run.id,nodeId:'reviewer',runnerId:expected.runnerId,attempt:1,provider:'codex',status:'success',exitCode:0,error:null,invocation:{runId:run.id,nodeId:'reviewer',executor:{kind:'codex'},agent:{id:expected.reviewerId}}};
 const safe=s=>{assert.ok(!s.includes('PRIVATE'));return s};
 const saved=persistTddReviewerFailure(root,{expected,run,task,phase:'model-proof',artifact:null},safe);
 const bytes=fs.readFileSync(path.join(root,saved.filename));const d=JSON.parse(bytes);
 assert.equal(sha(bytes),saved.sha256);assert.equal(fs.statSync(path.join(root,saved.filename)).mode&0o777,0o600);
 assert.equal(d.gateEligible,false);assert.equal(d.certified,false);assert.equal(d.workflow.status,'failed');assert.equal(d.workflow.identityMatched,true);
 assert.equal(d.node.gate.decision,'fail');assert.equal(d.node.gate.reason.sha256,sha('PRIVATE terminal reason'));assert.equal(d.node.error.sha256,sha('PRIVATE node error'));
 assert.deepEqual(d.task,{identityMatched:true,id:task.id,status:'success',exitCode:0,error:null});
 assert.equal(d.artifactInventory.exactReviewCount,0);assert.equal(d.quarantinedArtifact,null);assert.ok(!Object.hasOwn(d,'verdict'));
 assert.throws(()=>persistTddReviewerFailure(root,{expected:{...expected,reviewRun:'run-99'},run,task,phase:'model-proof',artifact:null},safe));
 assert.throws(()=>persistTddReviewerFailure(root,{expected,run,task,phase:'certified',artifact:null},safe));
});

test('review failure preserves only an independently byte-verified scoped artifact and rejects identity or unsafe bytes',async t=>{
 const {persistTddReviewerFailure}=await import('../lib/uec-tdd-protocol.mjs');
 const root=fs.mkdtempSync(path.join(process.cwd(),'.uec-review-artifact-'));fs.chmodSync(root,0o700);t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
 const expected={reviewRun:'run-21',subjectRun:'run-20',traceSha256:'a'.repeat(64),sourceRevision:'b'.repeat(40),runnerId:'runner-x',reviewerId:'reviewer-2',provider:'codex',modelId:'gpt-5.6-luna'};
 const body=JSON.stringify({verdict:'fail',subjectTraceSha256:expected.traceSha256}),artifact={id:'artifact-1',runId:expected.reviewRun,nodeId:'reviewer',attempt:1,name:'review',sha256:sha(body),body};
 const run={id:expected.reviewRun,status:'failed',executionContext:{responsibleUserId:900001,executionRunnerId:expected.runnerId},workflowSnapshot:{nodes:[{id:'reviewer',agentId:expected.reviewerId}]},nodes:{reviewer:{status:'failed',attempt:1,provider:expected.provider,model:expected.modelId,gateResult:{decision:'unexpected',reason:'opaque'}}},artifacts:[{...artifact,size:Buffer.byteLength(body)}]};
 for(const bad of [{...artifact,body:'different'},{...artifact,nodeId:'other'},{...artifact,runId:'run-999'},{...artifact,id:'fake'}])assert.throws(()=>persistTddReviewerFailure(root,{expected,run,phase:'artifact',task:null,artifact:bad},s=>s));
 assert.throws(()=>persistTddReviewerFailure(root,{expected,run,phase:'artifact',task:null,artifact},()=>{throw Error('unsafe')}));
 assert.throws(()=>persistTddReviewerFailure(root,{expected,run:{...run,executionContext:{responsibleUserId:1,executionRunnerId:'bad'}},phase:'artifact',task:null,artifact},s=>s));
 assert.deepEqual(fs.readdirSync(root),[]);
 const saved=persistTddReviewerFailure(root,{expected,run,phase:'artifact',task:null,artifact},s=>s),d=JSON.parse(fs.readFileSync(path.join(root,saved.filename)));
 assert.equal(d.node.gate.decision,'unknown');assert.equal(d.task,null);assert.equal(d.artifactInventory.exactReviewCount,1);assert.equal(d.quarantinedArtifact.gateEligible,false);
 assert.equal(fs.readFileSync(path.join(root,d.quarantinedArtifact.filename),'utf8'),body);assert.equal(fs.statSync(path.join(root,d.quarantinedArtifact.filename)).mode&0o777,0o600);
 assert.equal(d.gateEligible,false);assert.equal(d.certified,false);
});
