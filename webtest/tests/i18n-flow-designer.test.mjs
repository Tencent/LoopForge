import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { WEB_ROOT, loadApp, settle } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿「」，。：（）、；！？]/;

// A page in English mode: i18n.js rewrites the Chinese copy with i18n-en.js.
async function englishPage() {
  const dom = new JSDOM('<html data-lang="en"><body></body></html>', { runScripts: 'outside-only', url: 'http://127.0.0.1/' });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file }).runInContext(dom.getInternalVMContext());
  }
  return dom.window;
}

// Copy the LOOP designer, Runs list and Requirements list render in Chinese.
// Each one used to stay Chinese, or come out half-translated, in English mode.
const COPY = {
  palette: [
    '节点库', '搜索角色或节点', '收起节点库', '控制', '协作', 'Shell / Python 命令', '跑完另一条流程再继续',
    '构建静态站点并归档', '停下等待人工确认', '拖到画布放置，或点击添加',
  ],
  canvas: [
    '从左侧节点库拖入第一个步骤', '用 AI 对话辅助编排', 'AI 编排', '从模板创建', '运行沙箱 · 点击修改',
    '放弃修改，恢复到上次保存', '所有修改已保存', '当前内容已发布，修改后可发布新版本', '发布为新版本', '正在发布',
    '拖到下一步', '拖到失败时要打回的步骤', '缩小', '放大', '重置为 100%', '步骤属性', '重命名步骤', '编辑属性',
  ],
  settings: [
    '本次运行的所有节点共用所选沙箱。选「由 Agent 选择」后，每次运行按项目和任务决定。',
    '浏览器验证', '开启后为 LOOP 中的 Agent 准备 Chromium 和 Playwright MCP。',
    '沙箱提供运行工具与依赖。模型和 Git 根据任务责任人的执行凭据认证。',
    'LOOP 通知', '选一个 Bot，自动接收提醒与完成汇报', '通知 Bot', '不启用通知',
    '选中后自动提醒失败、待人工处理，并在 LOOP 完成后发送汇报。',
    '仅在需要介入时发送标准提醒', '整个 LOOP 完成后，汇总所有节点的状态与结果', '刷新 Bot', 'Bot 管理', '正在获取本项目机器人…',
  ],
  properties: [
    '主配置', '角色配置', '校验顺序', '高级', '平台内建', '执行器', '还没写职责，可在角色定义里补',
    '关联知识库 · 0', '1 项', '2 项', '2 轮',
    '重试用尽后标记失败；运行页可以人工通过该节点继续下游。',
    '运行到该节点时用所选模型构建静态站点，不必再手写脚本节点；Run 成功后平台归档预览。它只有成功出口。',
    '跟随责任人默认执行器', '运行时跟随责任人默认执行器', '跟随责任人默认模型',
    '从左侧「成功」出口连到下一步；预览节点没有失败出口',
    '需要确认什么（可选）', '例如：检查 MR 的改动范围和测试结果，确认可以上线',
    '确认步骤会停在「待我确认」，批准后才继续；这段说明会和上下游一起展示给确认人。',
    '重置目标步骤及其下游后重跑。也可以从节点的「失败打回」出口直接拖线。',
    '工作区重建时先执行（脚本需可重复执行）',
    'Agent 完成任务后必须先调用 submit_gate_result 提交终态；缺失时自动恢复同一会话重试。',
    '节点提示词', '本节点额外要求', '本节点补充提示词（可选）', '例如：只检查登录限流相关代码，并补充边界测试',
    '执行时会追加到角色 Prompt 后面；同一个角色可以在不同节点使用不同要求。', '本节点产物契约', '增加产物',
  ],
  // The 分支与汇合 pane added with conditional routing.
  routing: [
    '分支与汇合', '汇合规则', '全部上游成功', '至少一个成功，允许其他分支跳过', '无条件', '路由标签', 'JSON 产物字段',
    '（仅支持 Run 级 Agent/脚本节点）', '标签，多个用逗号分隔', '已声明的产物名称', 'JSON Pointer，例如 /size', 'JSON 值，例如 "small"',
    '所有条件均未命中时走此分支。', '默认分支', '不设置', '默认分支应选择无条件连线；没有命中且未设置默认分支时节点失败。',
    '此节点汇合条件分支；默认规则会在任一上游跳过时跳过本节点。', '此节点汇合条件分支；全部上游成功规则会在上游跳过时跳过本节点。',
    '脚本通过环境变量 LOOPFORGE_ROUTE_FILE 指定的文件提交 JSON，例如 {"route":"small"}。', '比较值需要是有效 JSON，例如 "small"',
    '子 SOP 或仓库级脚本不能配置路由标签', '子 SOP 或仓库级脚本不能配置 JSON 产物选路', '已清除该节点的分支条件：仓库级脚本不能选路',
    '切换到每个代码仓库？', '清除并切换', '保持当前范围',
  ],
  runs: ['实时更新中', '运行指标', '运行列表', '按状态筛选', '按 LOOP 筛选', '查看详情'],
  issues: [
    '平台新建', '工蜂', '需求来源：平台新建', '已提 MR 但还没合入的 MR 数（按 MR 计，点击只看涉及的需求）',
    '这条需求不使用 LOOP', '这条需求不使用 LOOP，在对话里澄清和改代码',
  ],
};

test('English mode translates the LOOP designer, Runs and Requirements copy', async (t) => {
  const window = await englishPage();
  t.after(() => window.close());
  for (const [area, strings] of Object.entries(COPY)) {
    for (const text of strings) {
      assert.doesNotMatch(window.lfTranslate(text), HAN, `${area}: ${text} -> ${window.lfTranslate(text)}`);
    }
  }
  // Whole sentences win over the fragments they contain, so nothing comes out half-translated.
  assert.equal(window.lfTranslate('停下等待人工确认'), 'Pause for human approval');
  assert.equal(window.lfTranslate('实时更新中'), 'Live updates');
  assert.equal(window.lfTranslate('平台新建'), 'Platform');
  assert.equal(window.lfTranslate('关联知识库 · 3'), 'Linked knowledge · 3');
  assert.equal(window.lfTranslate('1 项'), '1 item');
  assert.equal(window.lfTranslate('3 轮'), '3 rounds');
  // Edge tooltips keep the step names and translate the action.
  assert.equal(window.lfTranslate('Implementation → Independent review · 点击删除'), 'Implementation → Independent review · click to delete');
  assert.equal(window.lfTranslate('Human approval 失败打回到 Implementation · 点击取消'), 'Human approval Send back on failure to Implementation · click to remove');
});

test('the palette search empty state keeps the query as typed', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    state.workflow={...clone(state.data.workflows[0]),id:'palette-flow',projectId:state.projectFilter,
      nodes:[{id:'plan',name:'Plan',type:'agent',agentId:state.data.agents[0]?.id||'',position:{x:80,y:80},artifactOutputs:[],onFailure:'fail'}],
      edges:[],sandboxProfileId:state.data.sandboxes[0]?.id||'local'};
    state.workflowDirty=false;renderCanvas();renderProperties();flowPalette.bind();flowPalette.render();
  `);
  const doc = app.document;
  const empty = doc.getElementById('flowPaletteEmpty');
  assert.ok(empty.hasAttribute('data-i18n-data'), 'the query in the empty state is user text');
  const search = doc.getElementById('flowPaletteQ');
  search.value = '代码审查';
  search.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(empty.hidden, false);
  assert.equal(empty.textContent, 'No nodes match “代码审查”');
});

test('a role gate without commands reads "Human approval" in the check order', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const html = app.evaluate(`(() => {
    const agent = {...clone(state.data.agents[0]), id: 'gate-role', verification: [{id: 'g1', name: 'Sign-off', commands: []}]};
    state.data.agents.push(agent);
    return nodeGatePane({id: 'n1', name: 'Plan', type: 'agent', agentId: 'gate-role', artifactOutputs: []});
  })()`);
  assert.match(html, /<code>Human approval<\/code>/);
  assert.doesNotMatch(html, /<code>人工确认<\/code>/);
});

test('the LOOP wizard localizes built-in sandbox labels and keeps project copy intact', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const window = await englishPage();
  t.after(() => window.close());
  const name = '设置';
  const description = '刷新';
  const starterDescription = 'Take backend requirements from clarification through independent review and delivery.';
  app.evaluate(`
    state.data.workflows = [
      { id: 'generic-backend-delivery', generic: true, name: 'Backend delivery LOOP', description: ${JSON.stringify(starterDescription)} },
      { id: 'project-template', status: 'published', name: ${JSON.stringify(name)}, description: ${JSON.stringify(description)}, sandboxProfileId: 'generic-docker', nodes: [{ id: 'verify' }] },
    ];
    state.data.sandboxes = [
      { id: 'generic-docker', projectId: 'platform', shared: true, name: '通用后端容器沙箱' },
      { id: 'project-sandbox', projectId: state.projectFilter, name: 'Docker 验证' },
    ];
    openSOPWizard();
    document.querySelector('#sopCreateForm').elements.name.value = '交付 · AI 验证';
    setSOPWizardStep(2);
  `);
  assert.notEqual(window.lfTranslate(name), name);
  assert.notEqual(window.lfTranslate(description), description);
  const wizard = app.document.querySelector('#sopCreateModal');
  window.document.body.innerHTML = wizard.outerHTML;
  await settle();
  const card = (id) => window.document.querySelector(`input[value="${id}"]`).closest('.template-choice');
  assert.equal(card('generic-backend-delivery').querySelector('p').textContent, starterDescription);
  assert.equal(card('project-template').querySelector('b').textContent, name);
  assert.equal(card('project-template').querySelector('p').textContent, description);
  assert.equal(card('project-template').querySelector('small').textContent, 'Recommended · 1 step');
  const option = (id) => window.document.querySelector(`#sopCreateSandbox option[value="${id}"]`).textContent;
  assert.equal(option('generic-docker'), 'Docker sandbox · Shared');
  assert.equal(option('project-sandbox'), 'Docker 验证');

  app.evaluate(`document.querySelector('#sopTemplateChoices input[value="project-template"]').click(); setSOPWizardStep(3)`);
  const summary = window.document.querySelector('#sopCreateSummary');
  summary.innerHTML = wizard.querySelector('#sopCreateSummary').innerHTML;
  await settle();
  const [loopName, , source, sandbox] = summary.querySelectorAll('b');
  assert.equal(loopName.textContent, '交付 · AI 验证');
  assert.equal(source.textContent, `Based on “${name}”`);
  assert.equal(sandbox.textContent, 'Docker sandbox');
  assert.equal(summary.lastElementChild.querySelector('b').textContent, '1 step · 0 dependencies');
});
