// Build the supplemental no-network Engine oracle exactly from the verified
// candidate snapshot. The host-controlled HTTP oracle is independent; this
// script also replays the candidate's tests on recovered and candidate bytes.
import {runTddBlackbox} from './uec-tdd-live-evidence.mjs';
const quote=s=>"'"+s.replaceAll("'","'\"'\"'")+"'";
export function buildTddOracleScript({c0,recoveryRevision,baselineServiceHash,candidateHashes,scope,files}){
 const filesToWrite=Object.entries(files).map(([file,body])=>'printf %s '+quote(Buffer.from(body).toString('base64'))+' | base64 -d > '+quote(file));
 const oracleBody=runTddBlackbox.toString();
 const oracleRunner=[
  "import fs from 'node:fs';import {createHash} from 'node:crypto';import {execFileSync} from 'node:child_process';",
  oracleBody,
  'const spec='+JSON.stringify({c0,recoveryRevision,baselineServiceHash,candidateHashes,scope,candidateService:files['src/service.mjs']})+';',
  "const sha=b=>createHash('sha256').update(b).digest('hex');",
  "const check=(serviceHash)=>{for(const [name,want] of Object.entries(spec.candidateHashes)){if(fs.lstatSync(name).isSymbolicLink()||sha(fs.readFileSync(name))!==(name==='src/service.mjs'?serviceHash:want))throw new Error('oracle input bytes drift')}const testNames=fs.readdirSync('test').map(f=>'test/'+f).sort();if(JSON.stringify(testNames)!==JSON.stringify(Object.keys(spec.candidateHashes).filter(f=>f.startsWith('test/')).sort()))throw new Error('oracle test inventory drift');};",
  "const recovered=execFileSync('git',['cat-file','blob',spec.recoveryRevision+':src/service.mjs']);if(sha(recovered)!==spec.baselineServiceHash)throw new Error('recovery blob changed');",
  "fs.writeFileSync('src/service.mjs',recovered);check(spec.baselineServiceHash);",
  "const baseline=await runTddBlackbox(process.cwd());check(spec.baselineServiceHash);",
  "fs.writeFileSync('../baseline-oracle-log.txt',baseline.oracleLog,{flag:'wx',mode:0o600});fs.writeFileSync('../baseline-regression-log.txt',baseline.regressionLog,{flag:'wx',mode:0o600});",
  "console.log('BASELINE_ORACLE_EXIT='+baseline.oracleExit+' REGRESSION_EXIT='+baseline.regressionExit);",
  "fs.writeFileSync('src/service.mjs',spec.candidateService);check(spec.candidateHashes['src/service.mjs']);",
  "const candidate=await runTddBlackbox(process.cwd());check(spec.candidateHashes['src/service.mjs']);",
  "const names=(...args)=>execFileSync('git',args,{encoding:'utf8'}).split(String.fromCharCode(0)).filter(Boolean);const scope=[...new Set([...names('diff','--no-renames','--name-only','-z',spec.c0),...names('ls-files','--others','--exclude-standard','-z')])].sort();if(JSON.stringify(scope)!==JSON.stringify([...spec.scope].sort()))throw new Error('oracle scope drift');",
  "fs.writeFileSync('../oracle-log.txt',candidate.oracleLog,{flag:'wx',mode:0o600});fs.writeFileSync('../regression-log.txt',candidate.regressionLog,{flag:'wx',mode:0o600});",
  "console.log('CANDIDATE_ORACLE_EXIT='+candidate.oracleExit+' REGRESSION_EXIT='+candidate.regressionExit);",
 ].join('\n');
 const oracleScript=['set -eu',...filesToWrite,"node --input-type=module <<'UEC_ORACLE'",oracleRunner,'UEC_ORACLE','sleep 5'].join('\n');
 if(oracleScript.includes(String.fromCharCode(0)))throw new Error('oracle script contains a literal NUL');
 return {oracleScript,oracleRunner};
}
