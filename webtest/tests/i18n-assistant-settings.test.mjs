import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;

async function englishWindow(html = '') {
  const dom = new JSDOM(`<!doctype html><html data-lang="en"><body>${html}</body></html>`, {
    runScripts: 'outside-only',
    url: 'http://127.0.0.1/',
  });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  await new Promise((resolve) => dom.window.setTimeout(resolve, 0));
  return dom;
}

// The assistant personal-settings page (app/assistant-settings.js) writes
// Chinese copy directly and relies on the dictionary. The skill-binding and
// memory panels were never added to i18n-en.js, so English mode showed a
// half-Chinese page (fragments like "能力资产 · MCP" translated, the rest not).
test('English mode translates the assistant skill-binding and memory panels', async () => {
  const dom = await englishWindow(`
    <main>
      <h2 id="skillsHead">绑定技能和 MCP</h2>
      <p id="skillsHelp">绑定的技能每轮都会交给 AI 助手，任务对得上时它会主动加载，不用每次 @。项目技能只在所属项目的对话里生效。</p>
      <p id="skillsEmpty">还没有可以绑定的技能，可以先到「能力资产 · 技能」创建或安装。</p>
      <p id="mcpNote">MCP 无需单独绑定：当前项目接入的 HTTP MCP 和你在「能力资产 · MCP」添加的个人 MCP，会自动挂载到 AI 助手的每轮对话。<button id="manageMcp" type="button">管理 MCP</button></p>
      <h2 id="memoryHead">记忆</h2>
      <p id="memoryHelp">打开后 AI 助手每轮都会带上这些记忆，并在你让它记住、或发现长期有用的偏好时自己更新，保存不需要确认。只对你本人生效，不会记录密钥和密码。</p>
      <b id="memorySwitch">跨会话记忆</b>
      <small id="memorySwitchHelp">关闭后 AI 助手不再读取或更新记忆，已有内容会保留。</small>
      <label id="memoryLabel" for="assistantPrefsMemory">记忆内容</label>
      <textarea id="assistantPrefsMemory" placeholder="例如：我主要维护 LoopForge 后端；提交信息用英文；PR 描述附上测试命令。"></textarea>
    </main>`);
  const doc = dom.window.document;

  assert.equal(doc.querySelector('#skillsHead').textContent.trim(), 'Skills and MCP');
  assert.match(doc.querySelector('#skillsHelp').textContent, /Bound skills are passed to the AI assistant/);
  assert.match(doc.querySelector('#skillsEmpty').textContent, /No skills can be bound yet/);
  assert.match(doc.querySelector('#mcpNote').textContent, /MCP servers don't need to be bound separately/);
  assert.equal(doc.querySelector('#manageMcp').textContent.trim(), 'Manage MCP');
  assert.equal(doc.querySelector('#memoryHead').textContent.trim(), 'Memory');
  assert.match(doc.querySelector('#memoryHelp').textContent, /carries this memory into every turn/);
  assert.equal(doc.querySelector('#memorySwitch').textContent.trim(), 'Cross-conversation memory');
  assert.match(doc.querySelector('#memorySwitchHelp').textContent, /no longer reads or updates memory/);
  assert.equal(doc.querySelector('#memoryLabel').textContent.trim(), 'Memory content');
  assert.match(doc.querySelector('#assistantPrefsMemory').getAttribute('placeholder'), /^For example: I mainly work on the LoopForge backend/);

  for (const el of doc.querySelectorAll('main *')) {
    assert.ok(!HAN.test(el.textContent), `left Chinese in ${el.outerHTML.slice(0, 120)}`);
  }
  assert.ok(!HAN.test(doc.querySelector('#assistantPrefsMemory').getAttribute('placeholder')), 'memory placeholder stayed Chinese');
  dom.window.close();
});