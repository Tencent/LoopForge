import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {JSDOM} from 'jsdom';
import vm from 'node:vm';

const agentSource=readFileSync(new URL('../../web/app/agents.js',import.meta.url),'utf8');
const i18nSource=readFileSync(new URL('../../web/i18n.js',import.meta.url),'utf8');
const start=agentSource.indexOf('function roleSharingImpact(');
const end=agentSource.indexOf('// 「选起点」',start);
assert.ok(start>=0&&end>start,'role sharing production functions present');
const roleFunctions=agentSource.slice(start,end);

function roleFixture(t){
  const dom=new JSDOM('<html data-lang="vi"><body><form id="agentForm"><label><input type="checkbox" name="shared"><small id="shareDescription"></small></label><input type="checkbox" name="skills" value="s1" checked></form></body></html>',
    {runScripts:'outside-only',url:'http://localhost/'});
  t.after(()=>dom.window.close());
  const ctx=dom.getInternalVMContext();
  ctx.window.LF_I18N_EN={'规则':'Rules','共享角色':'Share role'};
  ctx.window.LF_I18N_VI={'规则':'Quy tắc','共享角色':'Chia sẻ vai trò'};
  new vm.Script(i18nSource,{filename:'i18n.js'}).runInContext(ctx);
  ctx.state={data:{skills:[{id:'s1',projectId:'project-1',name:'规则',shared:false}]}};
  ctx.$=selector=>dom.window.document.querySelector(selector);
  ctx.catalogGeneric=()=>false;
  ctx.agentWizardForeign=()=>false;
  ctx.confirmed=null;
  ctx.afConfirm=options=>{ctx.confirmed=options;return true};
  new vm.Script(roleFunctions,{filename:'agents.js'}).runInContext(ctx);
  return {ctx,dom};
}

test('Role sharing note preserves a dictionary-colliding user skill name after real VI MutationObserver translation',async t=>{
  const {ctx,dom}=roleFixture(t);
  // The actual i18n runtime must be capable of rewriting this key; a fake
  // dictionary or an inactive observer would make this regression vacuous.
  const control=dom.window.document.createElement('small');
  control.textContent='规则';
  dom.window.document.body.append(control);
  await new Promise(resolve=>dom.window.setTimeout(resolve,0));
  assert.equal(control.textContent,'Quy tắc','control proves real DOM translation is active');
  vm.runInContext("syncAgentOwnershipUI({projectId:'project-1',skills:['s1'],shared:false})",ctx);
  await new Promise(resolve=>dom.window.setTimeout(resolve,0));
  const note=dom.window.document.getElementById('shareDescription');
  assert.ok(note.hasAttribute('data-i18n-skip'),'user-origin text must be protected from runtime translation');
  assert.match(note.textContent,/kỹ năng/i,'system explanatory copy remains Vietnamese');
  assert.match(note.textContent,/规则/,'user-entered skill name remains byte-exact');
  assert.doesNotMatch(note.textContent,/Quy tắc/,'dictionary does not rewrite the skill name');
  assert.equal(ctx.state.data.skills[0].name,'规则','never mutate source catalog');
});

test('Role share confirmation keeps the same literal skill name and marks already-localized modal message',t=>{
  const {ctx}=roleFixture(t);
  vm.runInContext("confirmRoleSharing({projectId:'project-1',skills:['s1'],shared:true},{shared:false})",ctx);
  assert.ok(ctx.confirmed,'confirmation shown for sharing a role with a private skill');
  assert.equal(ctx.confirmed.messageLocalized,true,'modal must not fragment-translate embedded user data');
  assert.match(ctx.confirmed.message,/规则/);
  assert.match(ctx.confirmed.message,/kỹ năng/i);
});
