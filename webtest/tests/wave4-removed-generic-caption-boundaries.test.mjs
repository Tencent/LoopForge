import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const rawName = '分支';
const rawProvider = '提供方错误 分支<script>alert(1)</script>';
const labels = {
  vi: { branch:'Nhánh', rename:'Đổi tên', category:'Danh mục kỹ năng', sort:'Sắp xếp kỹ năng',
    group:'Trò chuyện nhóm', direct:'Trò chuyện riêng', back:'Quay lại' },
  en: { branch:'Branches', rename:'Rename', category:'Category', sort:'Sort',
    group:'Group chat', direct:'Direct chat', back:'Back' },
  zh: { branch:'分支', rename:'改名', category:'分类', sort:'排序',
    group:'群聊', direct:'单聊', back:'返回' },
};

for (const lang of ['vi','en','zh']) {
  test(`repository and SkillHub platform captions are exact ${lang}; raw values stay opaque`, async t => {
    const app = await loadApp({ lang });
    t.after(app.close);
    const expected = labels[lang];
    const repoName = app.document.querySelector('#repoDrawerDetectName');
    repoName.textContent = rawName;
    app.evaluate('setRepoDrawerCaptions()');
    assert.equal(app.document.querySelector('#repoDrawerBranchHead')?.textContent, expected.branch);
    assert.equal(app.document.querySelector('#repoDrawerRename')?.textContent, expected.rename);
    assert.equal(repoName.textContent, rawName, 'repository-provided name must not be rewritten');

    app.evaluate(`skillhubState=()=>({keyword:'',sortBy:'downloads',loaded:true,loading:false,error:null});
      bindSkillhubOnce=()=>{};ensureSkillhubCategories=()=>{};renderSkillhubGrid=()=>{};`);
    const category = app.document.querySelector('#skillhubCategory');
    const rawOption = app.document.createElement('option');
    rawOption.value = 'skill-opaque';
    rawOption.setAttribute('data-i18n-skip', '');
    rawOption.textContent = rawName;
    category.appendChild(rawOption);
    app.evaluate('renderSkillHubMarket()');
    assert.equal(category.getAttribute('aria-label'), expected.category);
    assert.equal(app.document.querySelector('#skillhubSort')?.getAttribute('aria-label'), expected.sort);
    assert.equal(rawOption.textContent, rawName, 'publisher-provided SkillHub category must stay raw');

    const dimensionKeys = ['trust','reliability','adaptability','convention','effectiveness'];
    const evaluation = { available:true, dimensions:Object.fromEntries(dimensionKeys.map(key => [
      key, { items:{ 'SOP 运行':{ score:4, userReason:rawProvider } }, userReason:rawProvider },
    ])) };
    app.window.__opaqueTraceEval = evaluation;
    const trace = app.evaluate('skillhubTraceHTML(window.__opaqueTraceEval,"trust")');
    const panel = new app.window.DOMParser().parseFromString(trace, 'text/html').body;
    const actualDimensions = [...panel.querySelectorAll('.skillhub-tl-toggle strong')].map(el => el.textContent);
    assert.deepEqual(actualDimensions,
      lang === 'vi' ? ['Độ tin cậy','Tính ổn định','Khả năng thích ứng','Tuân thủ quy chuẩn','Hiệu quả'] :
      lang === 'en' ? ['Trust','Reliability','Adaptability','Convention','Effectiveness'] :
      ['可信度','可靠性','适应性','规范性','有效性']);
    assert.ok(panel.querySelector('.skillhub-tl-items li span')?.textContent.includes('SOP 运行'));
    assert.equal(panel.querySelector('.skillhub-tl-reason')?.textContent, rawProvider);
    assert.equal(panel.querySelector('script'), null, 'publisher HTML stays escaped');
  });

  test(`Bot target type and pending-action cancel caption use ${lang}; provider message stays raw`, async t => {
    const app = await loadApp({ lang });
    t.after(app.close);
    const expected = labels[lang];
    assert.equal(app.evaluate("botTypeLabel('group')"), expected.group);
    assert.equal(app.evaluate("botTypeLabel('direct')"), expected.direct);
    assert.equal(app.evaluate("botTypeLabel('unknown')"), expected.direct);

    const host = app.document.createElement('div');
    host.innerHTML = '<button type="button" id="botSaveTarget">Save target</button>';
    app.document.body.appendChild(host);
    app.evaluate(`(()=>{
      const stored={id:'bot-opaque',name:'分支',channel:'feishu',botId:'fixed-bot',
        enabled:true,interactionEnabled:false,writeApproval:'readonly',target:{id:'old'},
        configVersion:7};
      botUI.items=[stored];
      botUI.selected={...stored,target:{id:'new'},_targetChanged:true};
      botUI.busy=false;botUI.projectId='p1';botUI.revision=1;state.projectFilter='p1';
      botCredentialsDirty=()=>false;renderBots=()=>{};
      window.__confirmCalls=[];window.__putCalls=[];
      api=async(path,options)=>{window.__putCalls.push({path,body:options.body});throw Object.assign(
        new Error(${JSON.stringify(rawProvider)}),{code:'pending_deliveries'})};
      afConfirm=async(opts)=>{window.__confirmCalls.push(opts);return false};
    })()`);
    // Keep the actual Bot handler and public click boundary, without invoking a real API.
    host.id = 'bot-test-fixture';
    app.evaluate('bindBotEditor(document.querySelector("#bot-test-fixture"))');
    host.querySelector('#botSaveTarget').click();
    await settle(3);
    const calls = app.window.__confirmCalls;
    assert.equal(calls.length, 2, 'pending notifications trigger both confirmation decisions');
    assert.ok(calls[0].message.includes(rawProvider), 'provider diagnostic stays exactly as returned');
    assert.equal(calls[1].cancelText, expected.back);
    assert.equal(app.window.__putCalls.length, 1, 'declining both prompts never sends a second PUT');
    assert.equal(app.window.__putCalls[0].path, '/api/notification-bots/bot-opaque');
    assert.equal(app.window.__putCalls[0].body.includes('分支'), true, 'user-owned Bot name remains in request unchanged');
  });
}
