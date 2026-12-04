import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('../../web/app/sops.js', import.meta.url), 'utf8');
const start = source.indexOf('async function openGenericTemplateModal(id){');
const end = source.indexOf('\nfunction openGenericRequirementTarget(', start);
assert.ok(start >= 0 && end > start, 'modal implementation must be discoverable');
const modal = source.slice(start, end);

async function open({ lang, writable }) {
  const controls = new Map();
  const lookup = key => {
    if (!controls.has(key)) controls.set(key, {
      hidden: false, textContent: '', innerHTML: '',
      setAttribute(name, value) { this[name] = value; },
      classList: { add() {} },
    });
    return controls.get(key);
  };
  const roleName = 'Tác vụ người dùng · 中文';
  const template = { id: 'template', name: roleName, description: 'Mô tả riêng', nodes: [{ type: 'agent' }], shared: true };
  const state = { data: { workflows: [template] }, projectFilter: 'project' };
  const ctx = {
    state,
    $: lookup,
    catalogGeneric: () => true,
    issueProjectWritable: () => writable,
    sopDisplayName: x => x.name,
    sopCatalogDescription: x => x.description,
    genericVersionComparison: () => 'v1',
    escapeHTML: x => String(x),
    lfT: (zh, en, vi) => lang === 'vi' ? vi : lang === 'en' ? en : zh,
    renderWorkflowStartPreflight: async () => {},
  };
  await runInNewContext(modal + '\nopenGenericTemplateModal("template")', ctx);
  return { controls, state, template, roleName, lookup };
}

test('readonly project viewer may inspect a template without copy, run or action hint', async () => {
  const { lookup, roleName, template } = await open({ lang: 'vi', writable: false });
  for (const id of ['#confirmGenericTemplate', '#runGenericTemplateDirect', '#genericTemplateActionHint']) {
    assert.equal(lookup(id).hidden, true, `${id} must be hidden for a viewer`);
  }
  assert.equal(lookup('#genericTemplateTitle').textContent, `Xem “${roleName}”`);
  assert.equal(lookup('#genericTemplateTitle')['data-i18n-skip'], '');
  assert.equal(lookup('#genericTemplateIntro').textContent, 'Mô tả riêng');
  assert.equal(template.name, roleName, 'custom names are immutable');
});

test('writable project keeps localized use action in VI and EN', async () => {
  for (const [lang, prefix] of [['vi', 'Sử dụng'], ['en', 'Use']]) {
    const { lookup, roleName } = await open({ lang, writable: true });
    for (const id of ['#confirmGenericTemplate', '#runGenericTemplateDirect', '#genericTemplateActionHint']) {
      assert.equal(lookup(id).hidden, false);
    }
    assert.equal(lookup('#genericTemplateTitle').textContent, `${prefix} “${roleName}”`);
  }
});
