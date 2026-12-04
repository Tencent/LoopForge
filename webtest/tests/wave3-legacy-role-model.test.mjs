import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {runInNewContext} from 'node:vm';

const read=path=>readFileSync(new URL('../../'+path,import.meta.url),'utf8');
const agents=read('web/app/agents.js');
const app=read('web/app.js');
const pick=(source,start,end)=>{
  const from=source.indexOf(start),to=source.indexOf(end,from);
  assert.ok(from>=0&&to>from,'missing production source boundary '+start);
  return source.slice(from,to);
};

const editorFunctions=
  pick(app,'function agentPlatformLocked(','function agentWizardForeign(')+
  pick(agents,'function agentVI(){','function renderAgentsLegacy(){')+
  pick(agents,'function agentEffectiveModel(f){','function selectAgent(a,rerender=true){')+
  pick(agents,'async function persistAgentRequest(f,creating){','async function deleteAgent(id){');

async function saveLegacyMetadata(lang,executorId){
  const role={
    id:'user-legacy-'+executorId,
    projectId:'user-project',
    name:'自定义角色 · Dữ liệu gốc',
    description:'Mô tả gốc',
    prompt:'原始用户指令 · do not translate user input',
    executorId,model:'default',effort:'',version:1,shared:false
  };
  const form={elements:{
    id:{value:role.id},name:{value:role.name},
    description:{value:'Mô tả chỉnh bởi người dùng'},shared:{checked:false},
    executorId:{value:executorId},modelChoice:{value:'default'},model:{value:''},
    effort:{value:''},platformMcp:{checked:false},knowledgeBase:{checked:false}
  },querySelectorAll:()=>[]};
  const submissions=[];
  const ctx={
    AGENT_CUSTOM_MODEL:'__custom__',
    f:form,
    window:{lfLang:()=>lang,lfT:(zh,en,vi)=>({zh,en,vi})[lang]},
    state:{
      data:{agents:[role],rules:[],skills:[]},projectFilter:'user-project',
      workflow:{generic:false},selectedAgent:role.id,
      agentSeedNameOriginal:null,agentSeedNameEdited:false
    },
    agentPlatformLocked:()=>false,isPlatformAdmin:()=>false,
    catalogGeneric:()=>false,catalogForeign:()=>false,
    readAgentDraft:()=>({prompt:role.prompt,artifactOutputs:[],verification:[],hooks:[]}),
    agentGatesForSave:()=>[],renderAgents(){},renderCanvas(){},
    closeAgentWizard(){},toast(){},
    api:async(url,options)=>{
      assert.equal(url,'/api/agents');
      assert.equal(options.method,'PUT');
      const payload=JSON.parse(options.body);
      submissions.push(payload);
      return payload;
    }
  };
  runInNewContext(editorFunctions+'\nresult=persistAgentRequest(f,false);',ctx);
  await ctx.result;
  assert.equal(submissions.length,1,lang+'/'+executorId+' save requested exactly once');
  return {role,payload:submissions[0]};
}

test('legacy Pi/OpenCode/Kimi metadata edits keep default model and raw content in VI/EN/ZH',async()=>{
  for(const lang of ['vi','en','zh']){
    for(const executorId of ['pi','opencode','kimi']){
      const {role,payload}=await saveLegacyMetadata(lang,executorId);
      assert.equal(payload.id,role.id,lang+'/'+executorId+' ID');
      assert.equal(payload.projectId,role.projectId,lang+'/'+executorId+' project');
      assert.equal(payload.executorId,role.executorId,lang+'/'+executorId+' executor');
      assert.equal(payload.model,'default',lang+'/'+executorId+' unchanged legacy default');
      assert.equal(payload.name,role.name,lang+'/'+executorId+' user name');
      assert.equal(payload.prompt,role.prompt,lang+'/'+executorId+' user prompt');
      assert.equal(payload.description,'Mô tả chỉnh bởi người dùng');
      assert.equal(payload.version,role.version+1);
      assert.equal(role.model,'default','editing must not mutate source role');
      assert.equal(role.prompt,'原始用户指令 · do not translate user input');
    }
  }
});
