import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';

const source = readFileSync(new URL('../../web/app/flows.js', import.meta.url), 'utf8');
const prompt = '用户原始分支 <script>不要翻译</script> {{repository}}';

function renderTaskBook(lang) {
  const dom = new JSDOM('<main><div id="agentTaskBookPanel"></div></main>', { url: 'https://example.test/' });
  const { window } = dom;
  window.lfLang = () => lang;
  window.lfT = (zh, en, vi) => lang === 'en' ? en : lang === 'vi' ? vi : zh;
  window.lfTranslate = zh => zh;
  const draft = { prompt };
  const escapeHTML = value => String(value).replace(/[&<>"']/g, char => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  })[char]);
  const context = vm.createContext({
    window, document: window.document, Event: window.Event, escapeHTML,
    $: selector => window.document.querySelector(selector),
    agentVI: () => lang === 'vi',
    state: { data: {} },
  });
  vm.runInContext(source, context, { filename: 'web/app/flows.js' });
  context.ensureAgentDraft = () => draft;
  context.renderAgentSummary = () => {};
  context.dirty = () => {};
  vm.runInContext('renderAgentTaskBook({ id: "user-custom-role", projectId: "user-project", name: "分支" })', context);
  return { dom, window, draft, host: window.document.querySelector('#agentTaskBookPanel') };
}

for (const { lang, toolbar, insert, chip, help } of [
  { lang: 'vi', toolbar: 'Chèn biến runtime', insert: 'Chèn', chip: 'Đầu vào tác vụ', help: 'Đầu vào của lượt chạy này' },
  { lang: 'en', toolbar: 'Insert runtime variables', insert: 'Insert', chip: 'Task input', help: 'Input for this run' },
  { lang: 'zh', toolbar: '插入运行时变量', insert: '插入', chip: '任务输入', help: '本次运行的输入' },
]) test(`runtime variable toolbar renders ${lang} platform copy and preserves user prompt`, () => {
  const { dom, host, draft } = renderTaskBook(lang);
  try {
    const bar = host.querySelector('.as-ph-bar');
    assert.equal(bar.getAttribute('aria-label'), toolbar);
    assert.equal(bar.querySelector('span').textContent, insert);
    assert.equal(bar.querySelector('[data-insert-ph="{{input}}"]').textContent, chip);
    assert.match(bar.querySelector('[data-insert-ph="{{input}}"]').getAttribute('data-tip'), new RegExp(help));
    assert.equal(host.querySelector('textarea').value, prompt, 'custom prompt must remain byte-exact');
    assert.equal(host.querySelector('script'), null, 'raw prompt cannot create markup');
    assert.deepEqual([...bar.querySelectorAll('[data-insert-ph]')].map(b => b.dataset.insertPh),
      ['{{input}}','{{artifacts}}','{{upstream}}','{{feedback}}','{{rejectTo}}','{{repository}}','{{existingMR}}','{{pipelineUrl}}']);
    const target = host.querySelector('textarea');
    target.setSelectionRange(target.value.length, target.value.length);
    bar.querySelector('[data-insert-ph="{{input}}"]').click();
    assert.equal(target.value, prompt + '{{input}}', 'the unchanged engine placeholder is inserted');
    assert.equal(draft.prompt, prompt + '{{input}}', 'user data is retained when edited');
  } finally { dom.window.close(); }
});

test('repository and Skill control labels use contextual exact platform keys in ZH/EN/VI', () => {
  const html = readFileSync(new URL('../../web/index.html', import.meta.url), 'utf8');
  const dom = new JSDOM(html);
  try {
    const controls = [
      { selector: '#repoDrawerRename', attr: null, zh: '重命名', en: 'Rename', vi: 'Đổi tên' },
      { selector: '#repoDrawerBranchHead', attr: null, zh: '仓库分支', en: 'Repository branches', vi: 'Nhánh kho mã' },
      { selector: '#skillhubCategory', attr: 'aria-label', zh: '技能分类', en: 'Skill categories', vi: 'Danh mục kỹ năng' },
      { selector: '#skillhubSort', attr: 'aria-label', zh: '技能排序', en: 'Sort Skills', vi: 'Sắp xếp kỹ năng' },
    ];
    const dictionaries = vm.createContext({ window: {} });
    for (const file of ['i18n-en.js', 'i18n-vi.js']) {
      vm.runInContext(readFileSync(new URL('../../web/' + file, import.meta.url), 'utf8'), dictionaries, { filename: file });
    }
    for (const c of controls) {
      const el = dom.window.document.querySelector(c.selector);
      assert.ok(el, c.selector);
      const source = c.attr ? el.getAttribute(c.attr) : el.textContent;
      assert.equal(source, c.zh, c.selector + ' must use a contextual platform source label');
      assert.equal(dictionaries.window.LF_I18N_EN[source], c.en, c.selector + ' EN');
      assert.equal(dictionaries.window.LF_I18N_VI[source], c.vi, c.selector + ' VI');
    }
    assert.equal(dom.window.document.querySelector('#repoDrawerDetectPath').textContent, '', 'repo path is a separate opaque field');
    assert.equal(dom.window.document.querySelector('#repoDrawerDetectName').textContent, '', 'repo name is a separate opaque field');
  } finally { dom.window.close(); }
});
