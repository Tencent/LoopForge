'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const ctx = {
  URL,
  state: { currentUser: { id: 1 } },
  AgentFlowAssistantModels: {
    catalog: () => ({
      engines: [
        { id: 'codebuddy', name: 'CodeBuddy', configured: true, personal: false },
        { id: 'claude-code', name: 'Claude Code', configured: true },
        { id: 'codex', name: 'Codex', configured: true },
      ],
      models: [
        { id: 'default', name: 'CLI 默认模型', engine: 'codebuddy' },
        { id: 'glm-5.3-flash', name: 'GLM 5.3 Flash', engine: 'codebuddy' },
        { id: 'claude-code:claude-haiku-4-5', name: 'Claude Haiku 4.5', engine: 'claude-code' },
        { id: 'codex:gpt-4.1-mini', name: 'GPT-4.1 Mini', engine: 'codex' },
      ],
    }),
  },
  escapeHTML: value => String(value).replace(/[&<>"']/g, ch => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[ch])),
  document: { querySelector: () => null },
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2], 'utf8') + '\n;globalThis.__mb={assistantPrefsUI,assistantPrefsFormHTML,assistantPrefsDirty,assistantPrefsSignedIn,assistantReviewCatalogData,validateAssistantPrefsDraft,assistantReviewApiProbeListHTML};', ctx);
const mb = ctx.__mb;

// Unconfigured engines (like CodeBuddy without a key) must not appear in the review CLI list.
const catData = mb.assistantReviewCatalogData();
assert.deepEqual(Array.from(catData.engines, e => e.id), ['claude-code', 'codex']);
assert.equal(catData.modelsByEngine.has('codebuddy'), false);
const unavailable = mb.assistantPrefsFormHTML({ approvalReviewModel: 'glm-5.3-flash' });
assert.match(unavailable, /id="assistantPrefsReviewModelBtn"[^>]* disabled>/);
assert.match(unavailable, /id="assistantPrefsReviewModelCustom"[^>]* disabled>/);

// 1. CLI mode rendering & backward compatibility when approvalReviewMode is omitted.
const html = mb.assistantPrefsFormHTML({
  proactiveRoles: true,
  proactiveSops: false,
  approvalReviewModel: 'claude-code:claude-haiku-4-5',
  instructions: '先给结论 <b>&',
});
assert.match(html, /role="switch" name="proactiveRoles" checked/);
assert.match(html, /role="switch" name="proactiveSops" >/);
assert.match(html, /id="assistantPrefsReviewMode"/);
assert.match(html, /<option value="follow" >跟随当前对话 CLI 和模型<\/option>/);
assert.match(html, /<option value="cli" selected>自定义 CLI 和模型<\/option>/);
assert.match(html, /<option value="api" >自定义 API 和模型<\/option>/);
assert.match(html, /id="assistantPrefsReviewModel" name="approvalReviewModel" value="claude-code:claude-haiku-4-5"/);
assert.match(html, /id="assistantPrefsReviewCliBtn"[^>]*data-active-cli="claude-code"/);
assert.match(html, /\/images\/credentials\/claude\.svg/);
assert.match(html, /data-pick-cli="claude-code"/);
assert.match(html, /data-pick-cli="codex"/);
assert.match(html, /id="assistantPrefsReviewModelSearch"/);
assert.match(html, /data-pick-model="claude-code:claude-haiku-4-5"/);
assert.match(html, /id="assistantPrefsRefreshCli"/);
assert.match(html, /id="assistantPrefsManageCli"/);
assert.doesNotMatch(html, /CodeBuddy/, 'unconfigured CodeBuddy must not render in CLI picker');
assert.doesNotMatch(html, /glm-5\.3-flash/, 'unconfigured CodeBuddy models must not render in CLI picker');
assert.match(html, /id="assistantPrefsReviewApiBox" class="asst-review-sub" hidden/);
assert.match(html, /maxlength="4000"/);
assert.match(html, />先给结论 &lt;b&gt;&amp;<\/textarea>/, 'rules must be escaped inside the textarea');
assert.match(html, /9 \/ 4000/);
assert.match(html, /id="assistantPrefsSave" disabled/);
assert.match(html, /<option value="queue" selected>排队<\/option>/, 'queue remains the default');
assert.match(mb.assistantPrefsFormHTML({ steerOnSend: true }), /<option value="steer" selected>立即发送<\/option>/);

assert.match(html, /<option value="" selected>由 Agent 选择<\/option>/, 'the agent picks the sandbox by default');
assert.match(mb.assistantPrefsFormHTML({ workspaceDriver: 'native' }), /<option value="native" selected>系统轻量隔离<\/option>/);

// 2. Follow mode hides both sub-panels.
const followHtml = mb.assistantPrefsFormHTML({ approvalReviewMode: 'follow', instructions: '' });
assert.match(followHtml, /<option value="follow" selected>跟随当前对话 CLI 和模型<\/option>/);
assert.match(followHtml, /id="assistantPrefsReviewCliBox" class="asst-review-sub" hidden/);
assert.match(followHtml, /id="assistantPrefsReviewApiBox" class="asst-review-sub" hidden/);

// 3. Custom API mode renders protocol/baseUrl/model/key fields + live model probe trigger without leaking raw secret.
const apiHtml = mb.assistantPrefsFormHTML({
  approvalReviewMode: 'api',
  approvalReviewApi: {
    protocol: 'gemini',
    baseUrl: 'https://generativelanguage.googleapis.com',
    model: 'gemini-2.5-flash',
    apiKeyConfigured: true,
  },
  instructions: '',
});
assert.match(apiHtml, /<option value="api" selected>自定义 API 和模型<\/option>/);
assert.match(apiHtml, /id="assistantPrefsReviewApiBox" class="asst-review-sub">/);
assert.match(apiHtml, /value="gemini" selected>Google Gemini/);
assert.match(apiHtml, /name="approvalReviewApiModel"[^>]*value="gemini-2\.5-flash"/);
assert.match(apiHtml, /placeholder="已配置，留空保持不变"/);
assert.match(apiHtml, /id="assistantPrefsApiKeyClearBtn"/);
assert.match(apiHtml, /id="assistantPrefsApiProbeBtn"[^>]*>获取可用模型<\/button>/);

const probeHtml = mb.assistantReviewApiProbeListHTML([
  { id: 'gemini-2.5-flash', name: 'Gemini 2.5 Flash' },
  { id: 'gpt-4.1-mini', name: 'gpt-4.1-mini' },
], 'gemini-2.5-flash');
assert.match(probeHtml, /共 2 个可用模型/);
assert.match(probeHtml, /data-api-model="gemini-2\.5-flash"/);
assert.match(probeHtml, /class="asst-probe-option is-selected" data-api-model="gemini-2\.5-flash"/);
assert.match(probeHtml, /data-api-model="gpt-4\.1-mini"/);

// 4. Dirty tracking across modes & send behavior.
const form = {
  proactiveRoles: { checked: true },
  proactiveSops: { checked: false },
  messageDuringGeneration: { value: 'queue' },
  workspaceDriver: { value: '' },
  approvalReviewMode: { value: 'cli' },
  approvalReviewModel: { value: '  claude-code:claude-haiku-4-5  ' },
  approvalReviewApiProtocol: { value: 'chat' },
  approvalReviewApiBaseUrl: { value: '' },
  approvalReviewApiModel: { value: '' },
  approvalReviewApiKey: { value: '' },
  approvalReviewApiKeyClear: { value: '0' },
  instructions: { value: '  先给结论  ' },
};
mb.assistantPrefsUI.saved = {
  proactiveRoles: true,
  proactiveSops: false,
  approvalReviewMode: 'cli',
  approvalReviewModel: 'claude-code:claude-haiku-4-5',
  instructions: '先给结论',
};
assert.equal(mb.assistantPrefsDirty(form), false, 'surrounding whitespace is not a change');
form.messageDuringGeneration.value = 'steer';
assert.equal(mb.assistantPrefsDirty(form), true, 'send behavior changes must be saved');
form.messageDuringGeneration.value = 'queue';
form.workspaceDriver.value = 'native';
assert.equal(mb.assistantPrefsDirty(form), true, 'a sandbox preference change must be saved');
assert.equal(ctx.captureAssistantPrefsRenderModel(form).workspaceDriver, 'native', 'refreshing the CLI list preserves the sandbox draft');
form.workspaceDriver.value = '';
form.proactiveSops.checked = true;
assert.equal(mb.assistantPrefsDirty(form), true);
form.proactiveSops.checked = false;
form.approvalReviewModel.value = 'codex:gpt-4.1-mini';
assert.equal(mb.assistantPrefsDirty(form), true);
form.approvalReviewModel.value = 'claude-code:claude-haiku-4-5';
form.approvalReviewMode.value = 'follow';
assert.equal(mb.assistantPrefsDirty(form), true);
form.approvalReviewMode.value = 'cli';
form.instructions.value = '先给结论，再给细节';
assert.equal(mb.assistantPrefsDirty(form), true);

// 5. Validation in custom API mode (including cross-origin Base URL key reuse guard).
assert.ok(mb.validateAssistantPrefsDraft({ approvalReviewMode: 'api', approvalReviewApi: { protocol: 'chat', model: '', apiKey: 'sk-1' } }, null));
assert.ok(mb.validateAssistantPrefsDraft({ approvalReviewMode: 'api', approvalReviewApi: { protocol: 'chat', model: 'gpt-4.1-mini', apiKey: '' } }, null));
assert.ok(mb.validateAssistantPrefsDraft({ approvalReviewMode: 'api', approvalReviewApi: { protocol: 'chat', model: 'gpt-4.1-mini', baseUrl: 'ftp://bad.example', apiKey: 'sk-1' } }, null));
const savedApi = { approvalReviewApi: { protocol: 'chat', baseUrl: 'https://gateway.example.com/v1', model: 'gpt-4.1-mini', apiKeyConfigured: true } };
assert.equal(mb.validateAssistantPrefsDraft({ approvalReviewMode: 'api', approvalReviewApi: { protocol: 'chat', model: 'gpt-4.1-mini', baseUrl: 'https://gateway.example.com/v1', apiKey: '' } }, savedApi), null);
assert.equal(mb.validateAssistantPrefsDraft({ approvalReviewMode: 'api', approvalReviewApi: { protocol: 'responses', model: 'gpt-5.4-mini', baseUrl: 'https://gateway.example.com/v2', apiKey: '' } }, savedApi), null, 'same-origin path/protocol change can reuse saved key');
const crossOriginErr = mb.validateAssistantPrefsDraft({ approvalReviewMode: 'api', approvalReviewApi: { protocol: 'chat', model: 'gpt-4.1-mini', baseUrl: 'https://other.example.com/v1', apiKey: '' } }, savedApi);
assert.ok(crossOriginErr && crossOriginErr.message.includes('跨源变更'), 'cross-origin Base URL change must require new API key');
const officialOriginChangeErr = mb.validateAssistantPrefsDraft({ approvalReviewMode: 'api', approvalReviewApi: { protocol: 'messages', model: 'claude-haiku-4-5', baseUrl: '', apiKey: '' } }, { approvalReviewApi: { protocol: 'chat', baseUrl: '', apiKeyConfigured: true } });
assert.ok(officialOriginChangeErr && officialOriginChangeErr.message.includes('跨源变更'), 'switching official endpoint across providers must require new API key');

// 6. Bound skills list what /api/assistant/preferences/skills returns; memory renders escaped.
mb.assistantPrefsUI.skills = [
  { id: 'shared-review', name: 'Review', shared: true, projectId: 'other' },
  { id: 'p1-deploy', name: 'Deploy', projectId: 'p1', projectName: 'Alpha', description: '发布 <prod>' },
];
const skillsHtml = mb.assistantPrefsFormHTML({ skills: ['p1-deploy', 'p2-secret'], memoryEnabled: true, memory: '用英文 <commit>' });
assert.match(skillsHtml, /name="boundSkill" value="shared-review" >/);
assert.match(skillsHtml, /name="boundSkill" value="p1-deploy" checked>/);
assert.match(skillsHtml, /<em data-i18n-data>共享技能<\/em>/);
assert.doesNotMatch(skillsHtml, /p2-secret/, 'a stale binding the endpoint no longer lists stays hidden');
assert.match(skillsHtml, /<em data-i18n-data>Alpha<\/em> · <span data-i18n-data>发布 &lt;prod&gt;<\/span>/);
assert.match(skillsHtml, /已选 1 \/ 20/);
assert.match(skillsHtml, /id="assistantPrefsManageMcp"/);
assert.match(skillsHtml, /role="switch" name="memoryEnabled" checked/);
assert.match(skillsHtml, />用英文 &lt;commit&gt;<\/textarea>/);
assert.match(skillsHtml, /id="assistantPrefsMemoryCount" class="asst-count">12 \/ 4000/);
assert.match(mb.assistantPrefsFormHTML({}), /role="switch" name="memoryEnabled" >/, 'memory is off by default');
assert.deepEqual(Array.from(ctx.assistantSavedSkillIds({ skills: ['p2-secret', 'p1-deploy'] })), ['p1-deploy'], 'stale bindings do not count as unsaved changes');

form.instructions.value = '先给结论';
mb.assistantPrefsUI.saved = { ...mb.assistantPrefsUI.saved, memoryEnabled: false, memory: '', skills: ['p1-deploy'] };
assert.equal(mb.assistantPrefsDirty(form), false, 'a form without the new controls keeps saved values');
form.memoryEnabled = { checked: true };
form.memory = { value: '  ' };
assert.equal(mb.assistantPrefsDirty(form), true, 'turning memory on must be saved');
form.memoryEnabled.checked = false;
assert.equal(mb.assistantPrefsDirty(form), false);
form.memory.value = '记住我用 Go';
assert.equal(mb.assistantPrefsDirty(form), true, 'editing memory must be saved');
form.memory.value = '';
mb.assistantPrefsUI.saved = { ...mb.assistantPrefsUI.saved, memoryEnabled: true, memory: '打开页面时的记忆' };
form.memoryEnabled.checked = true;
form.memory.value = '打开页面时的记忆';
form.instructions.value = '只改规则';
const rulesOnly = ctx.assistantPrefsDraft(form);
assert.equal(rulesOnly.instructions, '只改规则');
assert.ok(!('memory' in rulesOnly) && !('memoryEnabled' in rulesOnly), 'saving other settings leaves memory the bot may have updated since');
form.memory.value = '我改过的记忆';
assert.equal(ctx.assistantPrefsDraft(form).memory, '我改过的记忆');
form.instructions.value = '先给结论';
mb.assistantPrefsUI.saved = { ...mb.assistantPrefsUI.saved, memoryEnabled: false, memory: '' };
form.memoryEnabled.checked = false;
form.memory.value = '';
const boxes = [{ value: 'p1-deploy' }];
form.querySelector = sel => (sel === '#assistantPrefsSkills' ? {} : null);
form.querySelectorAll = () => boxes;
assert.equal(mb.assistantPrefsDirty(form), false);
boxes.push({ value: 'shared-review' });
assert.equal(mb.assistantPrefsDirty(form), false, 'a skill list that failed to load is not submitted');
mb.assistantPrefsUI.skillsLoaded = true;
assert.equal(mb.assistantPrefsDirty(form), true, 'binding another skill must be saved');
assert.deepEqual(Array.from(ctx.assistantPrefsDraft(form).skills), ['p1-deploy', 'shared-review']);
assert.ok(mb.validateAssistantPrefsDraft({ skills: Array.from({ length: 21 }, (_, i) => `s${i}`) }, null), 'more than 20 skills is rejected');

ctx.state.currentUser = { id: 0, isGuest: true };
assert.equal(mb.assistantPrefsSignedIn(), false);

// Generated counts are localized; provider model identifiers and names remain untouched.
for (const [language, expected] of [["en", "2 available models"], ["vi", "2 mô hình khả dụng"], ["zh", "共 2 个可用模型"]]) {
  ctx.window = { lfT: (zh, en, vi) => ({ zh, en, vi })[language] };
  const localized = mb.assistantReviewApiProbeListHTML([{ id: "model/自定义", name: "用户模型" }, { id: "other", name: "Other" }], "model/自定义");
  assert.ok(localized.includes(expected), language);
  assert.ok(localized.includes('data-api-model="model/自定义"'), language);
  assert.ok(localized.includes("<small data-i18n-skip>用户模型</small>"), language);
}
delete ctx.window;
