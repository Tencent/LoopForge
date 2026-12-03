// Exact terminal snapshot/collect operations shared by live driver and no-model controls.
export const buildTddSnapshotScript=(repoId,subjectId,c0)=>[
 'set -eu',
 'node --input-type=module <<\'UEC_SNAPSHOT\'',
 "import fs from 'node:fs'; import path from 'node:path'; import {execFileSync} from 'node:child_process'; import {createHash} from 'node:crypto';",
 'const repo='+JSON.stringify(repoId)+',subject='+JSON.stringify(subjectId)+',c0='+JSON.stringify(c0)+';',
 "const git=(...args)=>execFileSync('git',['-C',repo,...args],{encoding:'utf8'}).trim();",
 "const head=git('rev-parse','HEAD');git('merge-base','--is-ancestor',c0,head);",
 "const names=(...args)=>execFileSync('git',['-C',repo,...args],{encoding:'utf8'}).split('\\0').filter(Boolean);",
 "const scope=[...new Set([...names('diff','--no-renames','--name-only','-z',c0),...names('ls-files','--others','--exclude-standard','-z')])].sort();",
 "const allowed=p=>p==='src/service.mjs'||/^test\\/[A-Za-z0-9][A-Za-z0-9_.-]*\\.test\\.mjs$/.test(p);if(!scope.every(allowed))throw new Error('unexpected changed file');",
 "const read=p=>{const file=path.join(repo,p);if(fs.realpathSync(file)!==path.resolve(file)||!fs.lstatSync(file).isFile()||fs.statSync(file).size>65536)throw new Error('unsafe snapshot path');return fs.readFileSync(file,'utf8')};",
 "const files=Object.create(null);files['src/service.mjs']=read('src/service.mjs');for(const p of fs.readdirSync(path.join(repo,'test'))){const rel='test/'+p;if(!allowed(rel))throw new Error('unexpected test file');files[rel]=read(rel)}",
 "const sp=path.join('.agentflow','skills','lf-tdd','SKILL.md'),binding=path.join('.agentflow',subject,'skills','lf-tdd','SKILL.md');let skillSha256=null;if(fs.existsSync(sp)||fs.existsSync(binding)){if(!fs.lstatSync(sp).isFile()||fs.realpathSync(sp)!==path.resolve(sp)||fs.realpathSync(binding)!==path.resolve(sp))throw new Error('unsafe or unbound skill');skillSha256=createHash('sha256').update(fs.readFileSync(sp)).digest('hex')}",
 "fs.writeFileSync('uec-snapshot.json',JSON.stringify({baselineRevision:c0,head,ancestor:true,skillSha256,scope,files}),{flag:'wx',mode:0o600});",
 'UEC_SNAPSHOT'
].join('\n');
const oracleNames=['baseline-oracle-log','baseline-regression-log','oracle-log','regression-log'];
export function buildTddCollectScript(names){
 if(!Array.isArray(names)||names.length!==oracleNames.length||!names.every((name,i)=>name===oracleNames[i]))throw new Error('invalid exact oracle collection names');
 return names.map(n=>'test -f '+n+'.txt').join(' && ');
}
