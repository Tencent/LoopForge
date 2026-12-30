const assert = require('node:assert/strict');
const fs = require('node:fs');
const functions = fs.readFileSync('app/loop-import.js', 'utf8');
const {parseLoopPackage, loopImportResources, loopImportPayload} = Function('lfT', functions +
  '\nreturn {parseLoopPackage, loopImportResources, loopImportPayload}')((zh, en) => en);

const source = {
  Workflow: {
    name: 'Review', projectId: 'original', sandboxProfileId: 'old', status: 'published',
    nodes: [
      {id:'author', name:'Author', type:'agent', agentId:'author', executionRunnerId:'old'},
      {id:'gate', name:'Gate', type:'approval', rejectTo:'author'},
    ],
    edges:[{source:'author',target:'gate'}],
  },
  MCPServers:[{id:'git',name:'Git',type:'standard',required:true,tools:[{name:'read',access:'read'}]}],
  Agents:[{id:'author', name:'Author', executorId:'claude-code', mcpServers:['git'], skills:['external','guide'], rules:['lint'], headers:{private:true}}],
  Rules:[{id:'lint', name:'Lint', content:'Use linting', shared:true}],
  Skills:[{id:'external',name:'External skill'}, {id:'guide',name:'Guide',content:'Guide text'}],
};
const catalog = {
  executors:[{id:'claude',kind:'claude-code'}],
  mcpServers:[
    {id:'other-git',scope:'project',projectId:'other',marketId:'git'},
    {id:'personal-git',scope:'personal',projectId:'dev',marketId:'git'},
    {id:'dev-git',scope:'project',projectId:'dev',marketId:'git'},
  ],
  skills:[{id:'external',projectId:'other'}],
  sandboxes:[{id:'public',projectId:'other',shared:true},{id:'secret',projectId:'other'}],
};
const parse = input => parseLoopPackage(JSON.stringify(input));
const pkg = parse(source);
const chosen = loopImportResources(pkg,'dev',catalog);
assert.equal(chosen.executors[0].id,'claude');
assert.deepEqual(chosen.sandboxes.map(sb=>sb.id),['public']);
assert.deepEqual(chosen.resources.map(r=>[r.key,r.id]),[['git','dev-git'],['external','']]);
assert.equal(chosen.resources[0].options.length,1);
assert.equal(chosen.resources[1].options.length,0);
assert.equal(loopImportResources(pkg,'other',catalog).resources[0].id,'other-git');
chosen.executors[0].model=' chosen-model ';
const payload=loopImportPayload({pkg,...chosen,projectId:'dev',name:' Draft ',sandbox:'public'});
assert.equal(payload.name,'Draft');
assert.equal(payload.executors['claude-code'].model,'chosen-model');
assert.equal(payload.bindings.skills.external,'');
assert.equal(payload.bindings.mcpServers.git,'dev-git');
assert.equal(payload.package.Workflow.nodes[1].rejectTo,'author');
for(const value of ['projectId','status','sandboxProfileId','executionRunnerId','headers','shared']){
  assert.ok(!JSON.stringify(payload.package).includes(value));
}
assert.throws(()=>parseLoopPackage('{'),/Invalid JSON/);
assert.throws(()=>parseLoopPackage('a'.repeat(1024*1024+1)),/1 MB/);
assert.throws(()=>parse({Workflow:{nodes:[],edges:[]}}),/LOOP package/);
for(const change of [
  p=>p.Workflow.nodes.push(p.Workflow.nodes[0]),
  p=>p.Workflow.edges.push({source:'gate',target:'author'}),
  p=>p.Workflow.edges[0].target='missing',
  p=>p.Workflow.nodes[0].agentId='missing',
  p=>p.Workflow.nodes[0].type='subworkflow',
  p=>p.Agents[0].skills='invalid',
  p=>p.Skills[0].content={},
  p=>p.Rules[0].content=' ',
]){
  const input=structuredClone(source);
  change(input);
  assert.throws(()=>parse(input));
}

const files={'SKILL.md':'Read references/guide.md','references/guide.md':'Guide'};
const business={...source,metadata:{schemaVersion:1},
  MCPServers:[{id:'git',name:'Reviews',type:'business',required:true,serverId:'external',url:'local-only',
    tools:[{name:'review',access:'write',parameters:{id:'string'},headers:{private:true}}]}],
  Skills:[{id:'guide',name:'Guide',files,source:'do not copy'}],
  Sandbox:{name:'Test',driver:'docker',dockerfile:{content:'FROM scratch',files:{'info.md':'Text'}},privileged:true,environment:{private:true}}
};
const portable=parse(business);
assert.deepEqual(portable.Skills[0].files,files);
assert(!/local-only|privileged|headers|environment|serverId|do not copy/.test(JSON.stringify(portable)));
const manual=loopImportResources(portable,'dev',catalog);
assert.deepEqual(manual.resources.map(r=>[r.key,r.id]),[['git',''],['external','']]);
const build=loopImportPayload({...manual,pkg:portable,name:'Demo',projectId:'dev',sandbox:'__loophub_build__',reviewed:true});
assert.equal(build.createSandbox,true);
assert.equal(build.confirmedWrites,false);
assert.equal(build.sandboxProfileId,'');
assert.equal(loopImportResources(parse({...source,MCPServers:[]}), 'dev', catalog).resources[0].id,'');
assert.throws(()=>parse({...business,MCPServers:[]}));
assert.throws(()=>parse({...business,metadata:{schemaVersion:2}}));
for(const malformed of [{'input.md':'missing entry'},{...files,'../config':'text'},{...files,'ref\\file':'text'},{...files,x:42}]){
  assert.throws(()=>parse({...business,Skills:[{id:'guide',name:'Guide',files:malformed}]}));
}
const gated=parse({...source,Agents:source.Agents.map(a=>({...a,verification:[{name:'test',commands:['npm test'],environment:{secret:true}}]}))});
assert.deepEqual(gated.Agents[0].verification,[{name:'test',commands:['npm test']}]);
