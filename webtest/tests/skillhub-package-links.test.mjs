import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// Issue #10: relative links in a SkillHub package open the package file instead
// of resolving to the platform origin (404), and an installed SkillHub skill is
// read-only apart from sharing.
const skillMd = [
  '# 编程大神',
  '- [实现与契约](references/implementation.md)',
  '- [调试](./references/debugging.md#steps)',
  '- [探针](<scripts/project_probe.py>)',
  '- [包外](../outside.md)',
  '- [缺失](references/missing.md)',
  '- [官网](https://example.com/docs)',
  '',
  '```md',
  '[代码块里的链接](references/implementation.md)',
  '```',
].join('\n');

test('SkillHub package docs link to files inside the package', async (t) => {
  const app = await loadApp({
    routes: [
      { path: /^\/api\/skillhub\/skills\/dev-god\?/, body: { skill: { name: '编程大神.Skill', slug: 'dev-god', namespace: 'ake' }, latestVersion: { version: '1.2.4' } } },
      { path: /^\/api\/skillhub\/skills\/dev-god\/versions/, body: { versions: [{ version: '1.2.4' }] } },
      { path: /^\/api\/skillhub\/skills\/dev-god\/evaluation/, body: {} },
      { path: /^\/api\/skillhub\/skills\/dev-god\/files/, body: { files: [
        { path: 'SKILL.md', size: 300 }, { path: 'references/implementation.md', size: 40 },
        { path: 'references/debugging.md', size: 40 }, { path: 'scripts/project_probe.py', size: 40 },
      ] } },
      { path: /^\/api\/skillhub\/skills\/dev-god\/file\?/, body: call => {
        const path = new URLSearchParams(call.search).get('path');
        if (path === 'SKILL.md') return { path, previewable: true, content: skillMd };
        if (path === 'references/implementation.md') return { path, previewable: true, content: '# 实现\n[回到调试](debugging.md)\n[回到首页](../SKILL.md)' };
        return { path, previewable: true, content: 'print(1)\n' };
      } },
    ],
  });
  t.after(app.close);

  const rendered = app.document.createElement('div');
  rendered.innerHTML = app.evaluate(`renderSkillhubPackageMarkdown(${JSON.stringify(skillMd)},'SKILL.md')`);
  const links = rendered.querySelectorAll('a');
  assert.equal(links[0].hash, '#skillhub-file=references%2Fimplementation.md');
  assert.equal(links[1].hash, '#skillhub-file=references%2Fdebugging.md');
  assert.equal(links[2].hash, '#skillhub-file=scripts%2Fproject_probe.py');
  assert.equal(links[3].hash, '#skillhub-file=', 'a link out of the package keeps an empty path');
  assert.equal(links[5].href, 'https://example.com/docs', 'external links are untouched');
  assert.equal(rendered.querySelector('pre code').textContent, '[代码块里的链接](references/implementation.md)');
  assert.equal(app.evaluate(`skillhubResolvePackagePath('references','../scripts/a.py')`), 'scripts/a.py');

  await app.evaluate(`openSkillhubDrawer({slug:'dev-god',namespace:'ake',name:'编程大神.Skill'})`);
  await settle(12);
  const drawer = app.document.querySelector('#skillhubDrawer');
  const link = [...drawer.querySelectorAll('.skillhub-md a')].find(a => a.textContent === '实现与契约');
  assert.ok(link, 'the overview renders SKILL.md links');
  assert.doesNotMatch(link.getAttribute('href'), /\/references\/implementation\.md$/, 'no longer points at the platform root');
  link.click();
  await settle(8);
  assert.equal(app.evaluate('state.skillhubDrawer.tab'), 'files');
  assert.equal(app.evaluate('state.skillhubDrawer.filePath'), 'references/implementation.md');
  assert.match(drawer.textContent, /实现/);

  // A link inside a nested doc resolves against that doc's folder.
  const nested = [...drawer.querySelectorAll('.skillhub-md a')].find(a => a.textContent === '回到调试');
  nested.click();
  await settle(8);
  assert.equal(app.evaluate('state.skillhubDrawer.filePath'), 'references/debugging.md');

  // Missing and out-of-package targets explain themselves instead of navigating.
  const toasts = [];
  app.evaluate(`window.__toast=toast;toast=(m)=>{window.__toasts=(window.__toasts||[]).concat(m)}`);
  app.evaluate(`state.skillhubDrawer.tab='overview';renderSkillhubDrawer()`);
  for (const label of ['缺失', '包外']) {
    [...drawer.querySelectorAll('.skillhub-md a')].find(a => a.textContent === label).click();
  }
  toasts.push(...app.evaluate('window.__toasts||[]'));
  assert.match(toasts[0], /没有 references\/missing\.md/);
  assert.match(toasts[1], /技能包以外/);
  assert.equal(app.evaluate('state.skillhubDrawer.tab'), 'overview');
});

test('an installed SkillHub skill has no 保存修改 and keeps its name and description', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.data.skills.push({id:'dev-god',name:'编程大神',description:'来自市场',projectId:'project-1',files:[],
      source:{provider:'skillhub',namespace:'ake',slug:'dev-god',version:'1.2.4'}});
    state.assetType='skills';state.skillScope='project';state.selectedAsset='dev-god';renderAssets();
  `);
  await settle(4);
  const form = app.document.querySelector('#assetForm');
  const head = app.document.querySelector('#assetDetailHead');
  assert.ok(form, 'the detail form renders');
  assert.equal(app.document.querySelector('[data-asset-save]'), null, 'no 保存修改 in the header');
  assert.doesNotMatch(form.textContent, /保存修改/, 'no 保存修改 in the footer');
  assert.match(head.textContent, /来自 SkillHub · 只读/);
  assert.equal(form.elements.name.readOnly, true);
  assert.equal(form.elements.description.readOnly, true);
  assert.ok(head.querySelector('[data-asset-share]'), 'sharing is still available');
  app.evaluate(`window.__toasts=[]; toast=(m)=>{window.__toasts.push(m)}`);
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(2);
  assert.equal(app.router.calls.some(c => c.method === 'PUT' && c.path === '/api/skills'), false, 'saving is blocked');
  assert.match(app.evaluate(`(window.__toasts||[]).at(-1)||''`), /来自 SkillHub 的技能只读/);

  // A skill made in this project still saves.
  app.evaluate(`state.data.skills.push({id:'own',name:'自建',projectId:'project-1',files:[]});state.selectedAsset='own';renderAssets()`);
  await settle(4);
  assert.ok(app.document.querySelector('[data-asset-save]'));
});

test('SkillHub previews preserve Markdown examples and resolve links with code labels', async t => {
  const app = await loadApp();
  t.after(app.close);
  const example = '[sample](./docs/a.md)';
  const md = [
    `Inline \u00000\u0000 \`${example}\``, '',
    `    ${example}`, '',
    '~~~md', example, '~~~', '',
    '````md', '```', example, '````', '',
    '[Open `a.md`](./docs/a.md)',
    '[Read *guide*](./_draft_/a.md)',
  ].join('\n');
  const preview = app.document.createElement('div');
  preview.innerHTML = app.evaluate(`skillhubFilesHTML({
    errors: {}, files: [{path: 'guides/start.md'}], fileMode: 'preview', filePath: 'guides/start.md',
    fileData: { path: 'guides/start.md', previewable: true, content: ${JSON.stringify(md)} }
  })`);
  const body = preview.querySelector('.skillhub-md');
  assert.deepEqual([...body.querySelectorAll('code')].map(el => el.textContent),
    [example, example, example, '```\n' + example, 'a.md']);
  const links = body.querySelectorAll('a');
  assert.equal(links.length, 2);
  assert.equal(links[0].hash, '#skillhub-file=guides%2Fdocs%2Fa.md');
  assert.equal(links[1].hash, '#skillhub-file=guides%2F_draft_%2Fa.md');
  assert.equal(links[1].querySelector('em').textContent, 'guide');
});
