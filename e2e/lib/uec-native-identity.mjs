// Provider-native witness identity. No shell interpretation: a Codex wrapper
// is admitted only when its exact observed bytes enclose an allowlisted,
// canonical witness payload. The authenticated Runner stream, host broker
// and final provider-specific receipt verifier remain separate trust checks.
import {createHash} from 'node:crypto';
const sha=b=>createHash('sha256').update(b).digest('hex');
const id=s=>typeof s==='string'&&/^[A-Za-z0-9_-]{1,128}$/.test(s);
const nonceRx=/^[a-f0-9]{32}$/;
const testPath=s=>typeof s==='string'&&/^test\/[A-Za-z0-9][A-Za-z0-9_.-]{0,79}\.test\.mjs$/.test(s);
const hex64=s=>typeof s==='string'&&/^[a-f0-9]{64}$/.test(s);
const witness='/usr/local/bin/lf-uec-test-witness';
const keys=(x,ks)=>x!==null&&typeof x==='object'&&!Array.isArray(x)&&Object.keys(x).length===ks.length&&ks.every(k=>Object.hasOwn(x,k));
const seq=x=>Number.isSafeInteger(x)&&x>0;
const step=x=>Number.isSafeInteger(x)&&x>=0;
const selectorOK=s=>s==='all'||testPath(s);
const payloadFor=(repositoryId,nonce,selector)=>'cd /workspace/'+repositoryId+' && '+witness+' --broker '+nonce+' '+selector;
const wrapper="/bin/bash -lc '";
// Existing v1 AGY grammar is unchanged.
export function parseWitnessCommand(command,repositoryId){
 if(typeof command!=='string'||command.length>512||!id(repositoryId))return null;
 const prefixes=['cd /workspace/'+repositoryId+' && ','cd '+repositoryId+' && '];
 const prefix=prefixes.find(v=>command.startsWith(v));
 const c=(prefix?command.slice(prefix.length):command).split(' ');
 if(c.length!==4||c[0]!==witness||c[1]!=='--broker'||!nonceRx.test(c[2])||!(c[3]==='all'||testPath(c[3])))return null;
 return {nonce:c[2],selector:c[3]}
}
export function parseCodexWitnessCommand(command,repositoryId){
 // Actual Codex 0.173.0 native command hash matched precisely this wrapper
 // around the known synthetic prompt, not alternate quoting or shell forms.
 if(typeof command!=='string'||command.length>512+wrapper.length+1||!id(repositoryId)||!command.startsWith(wrapper)||!command.endsWith("'"))return null;
 const payload=command.slice(wrapper.length,-1);
 const parsed=parseWitnessCommand(payload,repositoryId);
 if(!parsed||payload!==payloadFor(repositoryId,parsed.nonce,parsed.selector))return null;
 return {...parsed,commandSha256:sha(command),payloadSha256:sha(payload),payload}
}
export function validNativeStartShape(provider,start){
 if(provider==='agy')return seq(start?.seq)&&step(start?.stepIndex);
 if(provider==='codex')return keys(start,['seq','itemId','command'])&&seq(start.seq)&&id(start.itemId)&&typeof start.command==='string';
 return false
}
export function projectNativeStart(provider,start,repositoryId){
 if(!validNativeStartShape(provider,start))return null;
 if(provider==='agy'){
  const parsed=parseWitnessCommand(start.command,repositoryId);
  return parsed?{...parsed,nativeStart:{seq:start.seq,stepIndex:start.stepIndex,commandSha256:sha(start.command)}}:null
 }
 const parsed=parseCodexWitnessCommand(start.command,repositoryId);
 return parsed?{nonce:parsed.nonce,selector:parsed.selector,nativeStart:{seq:start.seq,itemId:start.itemId,commandSha256:parsed.commandSha256,payloadSha256:parsed.payloadSha256}}:null
}
export function storedNativeStartMatches(provider,record){
 const start=record?.nativeStart;
 if(provider==='agy')return keys(start,['seq','stepIndex','commandSha256'])&&seq(start.seq)&&step(start.stepIndex)&&hex64(start.commandSha256);
 if(provider!=='codex'||!keys(start,['seq','itemId','commandSha256','payloadSha256'])||!seq(start.seq)||!id(start.itemId)||!id(record.repositoryId)||typeof record.nonce!=='string'||!nonceRx.test(record.nonce)||!selectorOK(record.selector))return false;
 // Codex v2 has exactly one allowed raw/payload pair for the stored scope.
 // Content-addressed ledger hashes alone cannot replace this binding.
 const payload=payloadFor(record.repositoryId,record.nonce,record.selector);
 return start.commandSha256===sha(wrapper+payload+"'")&&start.payloadSha256===sha(payload)
}
export function nativeReplayKey(provider,x){
 if(provider==='agy')return [x.taskId,x.attempt,x.nativeStart.stepIndex].join(':');
 if(provider==='codex')return ['codex',x.taskId,x.attempt,x.nativeStart.itemId].join(':');
 throw new Error('unsupported native provider')
}
export function nativeSequenceKey(provider,x){
 if(provider==='agy')return null;
 if(provider==='codex')return ['codex',x.taskId,x.attempt,x.nativeStart.seq].join(':');
 throw new Error('unsupported native provider')
}
