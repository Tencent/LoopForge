// Read-only synthetic fixture transport preflight. Never installs tools, runs a
// model or creates certification evidence. Run only in the verified disposable
// subject/reviewer sandbox; unit tests use the trusted generated fixture.
import path from 'node:path';

const tools=['git','node','sha256sum','stat','id','mktemp','grep','cut','rm'];
const sha1=/^[a-f0-9]{40}$/,sha256=/^[a-f0-9]{64}$/;
const noncePattern=/^[a-f0-9]{32}$/;
const quote=value=>"'"+value.replaceAll("'","'\"'\"'")+"'";
const stderrKinds=['empty','dubious-ownership','git-config','not-git-repository','permission-denied','ambiguous-head','command-not-found','other'];

function validateRequest({manifest,expectedDirectory,nonce}={}){
  if(typeof nonce!=='string'||!noncePattern.test(nonce))throw new Error('invalid fixture probe nonce');
  if(typeof expectedDirectory!=='string'||!path.posix.isAbsolute(expectedDirectory)||path.posix.normalize(expectedDirectory)!==expectedDirectory||
     expectedDirectory==='/'||/[\r\n\x00]/.test(expectedDirectory))throw new Error('invalid canonical expected directory');
  if(!manifest||manifest.schemaVersion!==1||manifest.fixtureId!=='uec-checkout-v1'||typeof manifest.fixtureRevision!=='string'||!sha1.test(manifest.fixtureRevision)||
    !Array.isArray(manifest.files)||manifest.files.length!==5)throw new Error('invalid fixture manifest');
  const expected=new Set(['README.md','package.json','src/main.mjs','src/service.mjs','test/smoke.test.mjs']);
  for(const file of manifest.files){
    if(!file||typeof file.path!=='string'||!expected.delete(file.path)||typeof file.sha256!=='string'||!sha256.test(file.sha256)||
      !Number.isSafeInteger(file.bytes)||file.bytes<=0)throw new Error('invalid fixture file pin');
  }
  if(expected.size)throw new Error('fixture manifest incomplete');
  return {manifest,expectedDirectory,nonce};
}

export function buildCheckoutProbe(request){
  const {manifest,expectedDirectory,nonce}=validateRequest(request);
  const prefix='LF_UEC_CHECKOUT '+nonce+' ';
  const say=value=>'printf "%s\\n" '+quote(prefix+value);
  const sayDynamic=(key,value)=>'printf "%s%s\\n" '+quote(prefix+key+' ')+' '+value;
  const lines=['set -eu',say('begin'),'lf_missing=0'];
  for(const tool of tools)lines.push('if command -v '+tool+' >/dev/null 2>&1; then '+say('tool '+tool+' present')+'; else '+say('tool '+tool+' missing')+'; lf_missing=1; fi');
  lines.push('test "$lf_missing" -eq 0',
    'if [ "$(pwd -P)" = '+quote(expectedDirectory)+' ]; then '+say('cwd match')+'; else '+say('cwd mismatch')+'; exit 1; fi',
    'if [ -d .git ] && [ ! -L .git ]; then '+say('git-directory yes')+'; else '+say('git-directory no')+'; exit 1; fi',
    'lf_uid=$(id -u)','lf_gid=$(id -g)','lf_dir_uid=$(stat -c %u .)','lf_dir_gid=$(stat -c %g .)','lf_git_uid=$(stat -c %u .git)','lf_git_gid=$(stat -c %g .git)',
    sayDynamic('ownership','"$lf_uid $lf_gid $lf_dir_uid $lf_dir_gid $lf_git_uid $lf_git_gid"'),
    'test "$lf_uid:$lf_gid" = "$lf_dir_uid:$lf_dir_gid" && test "$lf_uid:$lf_gid" = "$lf_git_uid:$lf_git_gid" || exit 1',
    'umask 077','lf_git_err=$(mktemp "${TMPDIR:-/tmp}/lf-checkout-git.XXXXXX")','trap \'rm -f -- "$lf_git_err"\' EXIT',
    'if lf_head=$(git rev-parse HEAD 2>"$lf_git_err"); then lf_rc=0; else lf_rc=$?; fi',
    sayDynamic('git-rc','"$lf_rc"'),
    'case "$lf_head" in \'\'|*[!0-9a-f]*) '+say('git-sha invalid-or-empty')+';; *) if [ "${#lf_head}" -eq 40 ]; then '+sayDynamic('git-sha','"$lf_head"')+'; else '+say('git-sha invalid-or-empty')+'; fi;; esac',
    'if [ ! -s "$lf_git_err" ]; then '+say('git-stderr empty')+
    '; elif grep -Fqi "dubious ownership" "$lf_git_err"; then '+say('git-stderr dubious-ownership')+
    '; elif grep -Eqi "missing config value|bogus format in GIT_CONFIG|missing config key" "$lf_git_err"; then '+say('git-stderr git-config')+
    '; elif grep -Fqi "not a git repository" "$lf_git_err"; then '+say('git-stderr not-git-repository')+
    '; elif grep -Fqi "permission denied" "$lf_git_err"; then '+say('git-stderr permission-denied')+
    '; elif grep -Fqi "ambiguous argument" "$lf_git_err"; then '+say('git-stderr ambiguous-head')+
    '; elif grep -Fqi "not found" "$lf_git_err"; then '+say('git-stderr command-not-found')+
    '; else '+say('git-stderr other')+'; fi',
    'rm -f -- "$lf_git_err"','trap - EXIT',
    'test "$lf_rc" -eq 0','test "$lf_head" = '+quote(manifest.fixtureRevision));
  for(const [i,file] of manifest.files.entries()){
    // Reject symlinks both at the file and every path component, not merely
    // the final basename. Always hash only the pinned regular fixture file.
    const pieces=file.path.split('/');
    const real=pieces.map((_,j)=>'test ! -L '+quote(pieces.slice(0,j+1).join('/')));
    lines.push('if '+[...real,'test -f '+quote(file.path),
      'test "$(stat -c %s '+quote(file.path)+')" = '+quote(String(file.bytes)),
      'test "$(sha256sum '+quote(file.path)+' | cut -d \' \' -f1)" = '+quote(file.sha256)].join(' && ')+
      '; then '+say('hash '+i+' match')+'; else '+say('hash '+i+' mismatch')+'; exit 1; fi');
  }
  lines.push('if git diff --quiet && lf_status=$(git status --porcelain --untracked-files=all) && test -z "$lf_status"; then '+say('clean yes')+'; else '+say('clean no')+'; exit 1; fi',
    'if node --test test/smoke.test.mjs >/dev/null 2>&1; then lf_smoke=0; else lf_smoke=$?; fi',
    sayDynamic('smoke-rc','"$lf_smoke"'),'test "$lf_smoke" -eq 0',say('complete'));
  return lines.join('\n');
}

// This parser only retains fixed nonce-bound markers; raw trace and arbitrary
// stderr are never copied into its output. The caller must also verify the
// actual run/task success, exact revision, owned Runner and Docker isolation.
// Markers alone are not attestation and cannot certify anything.
export function parseCheckoutProbe(logs,request){
  const {manifest,nonce}=validateRequest(request);
  const prefix='LF_UEC_CHECKOUT '+nonce+' ';
  const result={ready:false,markerValid:true,missingTools:[],cwdMatched:null,gitDirectoryPresent:null,ownershipMatched:null,
    identity:null,actualRevision:null,gitExitCode:null,gitStderrCategory:null,filesVerified:0,clean:null,smokeExitCode:null};
  const order=['begin',...tools.map(t=>'tool '+t),'cwd','git-directory','ownership','git-rc','git-sha','git-stderr',
    ...manifest.files.map((_,i)=>'hash '+i),'clean','smoke-rc','complete'];
  let index=0;
  const mark=(key,apply)=>{if(order[index++]!==key){result.markerValid=false;return}apply?.()};
  if(typeof logs!=='string'){result.markerValid=false;return result}
  for(const line of logs.split(/\r?\n/)){
    if(!line.startsWith(prefix))continue;
    const body=line.slice(prefix.length);
    let m;
    if(body==='begin'||body==='complete')mark(body);
    else if((m=body.match(/^tool ([a-z0-9]+) (present|missing)$/))&&tools.includes(m[1]))mark('tool '+m[1],()=>{if(m[2]==='missing')result.missingTools.push(m[1])});
    else if((m=body.match(/^cwd (match|mismatch)$/)))mark('cwd',()=>result.cwdMatched=m[1]==='match');
    else if((m=body.match(/^git-directory (yes|no)$/)))mark('git-directory',()=>result.gitDirectoryPresent=m[1]==='yes');
    else if((m=body.match(/^ownership ((?:[0-9]{1,10} ){5}[0-9]{1,10})$/)))mark('ownership',()=>{
      const [uid,gid,dirUid,dirGid,gitUid,gitGid]=m[1].split(' ').map(Number);
      result.identity={uid,gid,dirUid,dirGid,gitUid,gitGid};
      result.ownershipMatched=uid===dirUid&&gid===dirGid&&uid===gitUid&&gid===gitGid;
    });
    else if((m=body.match(/^git-rc ([0-9]{1,3})$/))&&Number(m[1])<=255)mark('git-rc',()=>result.gitExitCode=Number(m[1]));
    else if((m=body.match(/^git-sha ([a-f0-9]{40}|invalid-or-empty)$/)))mark('git-sha',()=>result.actualRevision=sha1.test(m[1])?m[1]:null);
    else if((m=body.match(/^git-stderr ([a-z-]+)$/))&&stderrKinds.includes(m[1]))mark('git-stderr',()=>result.gitStderrCategory=m[1]);
    else if((m=body.match(/^hash ([0-4]) (match|mismatch)$/)))mark('hash '+m[1],()=>{if(m[2]==='match')result.filesVerified++});
    else if((m=body.match(/^clean (yes|no)$/)))mark('clean',()=>result.clean=m[1]==='yes');
    else if((m=body.match(/^smoke-rc ([0-9]{1,3})$/))&&Number(m[1])<=255)mark('smoke-rc',()=>result.smokeExitCode=Number(m[1]));
    else result.markerValid=false;
  }
  result.ready=result.markerValid&&index===order.length&&result.missingTools.length===0&&result.cwdMatched===true&&
    result.gitDirectoryPresent===true&&result.ownershipMatched===true&&result.gitExitCode===0&&
    result.actualRevision===manifest.fixtureRevision&&result.gitStderrCategory==='empty'&&
    result.filesVerified===manifest.files.length&&result.clean===true&&result.smokeExitCode===0;
  return result;
}
