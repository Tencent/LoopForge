import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {test} from 'node:test';
import {parseCodexWitnessCommand,projectNativeStart,storedNativeStartMatches,nativeReplayKey,nativeSequenceKey} from '../lib/uec-native-identity.mjs';
const sha=s=>createHash('sha256').update(s).digest('hex');
const repo='repo-synthetic_1',nonce='a'.repeat(32);
const payload='cd /workspace/repo-synthetic_1 && /usr/local/bin/lf-uec-test-witness --broker '+nonce+' all';
const raw="/bin/bash -lc '"+payload+"'";
test('exact observed shell wrapper yields raw and canonical hashes, not generic shell unquoting',()=>{
 assert.deepEqual(parseCodexWitnessCommand(raw,repo),{nonce,selector:'all',commandSha256:sha(raw),payloadSha256:sha(payload),payload});
 const selected=payload.replace(' all',' test/check-1.test.mjs'),wrapped="/bin/bash -lc '"+selected+"'";
 assert.deepEqual(parseCodexWitnessCommand(wrapped,repo),{nonce,selector:'test/check-1.test.mjs',commandSha256:sha(wrapped),payloadSha256:sha(selected),payload:selected});
});
test('reject raw direct, alternate shells/quotes, escaping, chained operations, wrong repo/path/nonce and whitespace',()=>{
 for(const c of [payload,raw.replace('/bin/bash','bash'),raw.replace('/bin/bash','/bin/sh'),raw.replace('-lc','-c'),raw.replace('-lc','-l -c'),'/bin/bash -lc "'+payload+'"',raw.replace("'",'\\\''),raw.replace('cd /workspace/','cd '),raw.replace("cd /workspace/"+repo+" && ",''),raw.replace(repo,'other'),raw+'; true',raw.replace(' all',' all; true'),raw.replace(' all',' all && true'),raw.replace(' all',' all$(id)'),raw.replace(' all',' all`id`'),raw.replace(' all',' all\n'),raw.replace(' all',' all\\'),raw.replace(' all','  all'),raw.replace(nonce,'A'.repeat(32)),raw.replace(' all',' test/../x.test.mjs'),raw.replace(' all',' test/.hidden.test.mjs'),raw.replace(' all',' $(echo all)'),raw+"'",raw+' ',null]){
   assert.equal(parseCodexWitnessCommand(c,repo),null);
 }
 assert.equal(parseCodexWitnessCommand(raw,'../'+repo),null);
});
test('AGY legacy ledger nativeStart byte/key shape unchanged; Codex stable native item not a stepIndex alias',()=>{
 assert.deepEqual(projectNativeStart('agy',{seq:1,stepIndex:2,command:payload},repo),{nonce,selector:'all',nativeStart:{seq:1,stepIndex:2,commandSha256:sha(payload)}});
 assert.deepEqual(projectNativeStart('codex',{seq:11,itemId:'item_001',command:raw},repo),{nonce,selector:'all',nativeStart:{seq:11,itemId:'item_001',commandSha256:sha(raw),payloadSha256:sha(payload)}});
 for(const input of [{seq:11,stepIndex:2,command:raw},{seq:11,itemId:'item_001',stepIndex:2,command:raw},{seq:0,itemId:'item_001',command:raw},{seq:11,itemId:'item_001',command:payload},{seq:11,itemId:'../../secret',command:raw},{seq:11,itemId:'x'.repeat(129),command:raw},{seq:11.1,itemId:'item_001',command:raw}]){
  assert.equal(projectNativeStart('codex',input,repo),null);
 }
 assert.equal(projectNativeStart('grok',{seq:11,itemId:'item_001',command:raw},repo),null);
 assert.equal(projectNativeStart(undefined,{seq:1,stepIndex:2,command:payload},repo),null);
});
test('restored Codex nativeStart must bind exact reconstructed permissible command and selector/nonce/repo',()=>{
 const record={taskId:'rt-test',attempt:1,repositoryId:repo,nonce,selector:'all',nativeStart:{seq:11,itemId:'item_001',commandSha256:sha(raw),payloadSha256:sha(payload)}};
 assert.equal(storedNativeStartMatches('codex',record),true);
 for(const change of [{nonce:'b'.repeat(32)},{nonce:[nonce]},{selector:'test/other.test.mjs'},{repositoryId:'other'},{nativeStart:{...record.nativeStart,payloadSha256:'0'.repeat(64)}},{nativeStart:{...record.nativeStart,commandSha256:'0'.repeat(64)}},{nativeStart:{...record.nativeStart,stepIndex:1}},{nativeStart:{...record.nativeStart,itemId:''}},{nativeStart:{...record.nativeStart,seq:0}}])assert.equal(storedNativeStartMatches('codex',{...record,...change}),false);
 assert.equal(storedNativeStartMatches('agy',record),false);
 const agy={...record,nativeStart:{seq:1,stepIndex:2,commandSha256:sha(payload)}};
 assert.equal(storedNativeStartMatches('agy',agy),true);assert.equal(storedNativeStartMatches('codex',agy),false);
});
test('replay identity uses legacy AGY key, Codex native item and event sequence keys separately',()=>{
 const agy={taskId:'rt-test',attempt:1,nativeStart:{seq:2,stepIndex:3}};
 const codex={taskId:'rt-test',attempt:1,nativeStart:{seq:11,itemId:'item_001'}};
 assert.equal(nativeReplayKey('agy',agy),'rt-test:1:3');
 assert.equal(nativeSequenceKey('agy',agy),null);
 assert.equal(nativeReplayKey('codex',codex),'codex:rt-test:1:item_001');
 assert.equal(nativeSequenceKey('codex',codex),'codex:rt-test:1:11');
 assert.equal(nativeReplayKey('codex',{...codex,nativeStart:{...codex.nativeStart,seq:12}}),'codex:rt-test:1:item_001');
 assert.equal(nativeSequenceKey('codex',{...codex,nativeStart:{...codex.nativeStart,itemId:'item_002'}}),'codex:rt-test:1:11');
 assert.throws(()=>nativeReplayKey('grok',codex),/provider/);
});
