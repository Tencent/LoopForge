import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';

const source = Object.fromEntries(['runs','approvals','agents','sops','workbench'].map(name => [
  name, readFileSync(new URL('../../web/app/' + name + '.js', import.meta.url), 'utf8'),
]));
const raw = '用户的分支 <script>alert(1)</script>';
const escapeHTML = value => String(value).replace(/[&<>"']/g, char => ({
  '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
})[char]);

function mount(name, lang, html = '<main></main>') {
  const dom = new JSDOM(html, { url: 'https://test.invalid/' });
  const { window } = dom;
  const lfT = (zh, en, vi) => lang === 'vi' ? (vi ?? en ?? zh) : lang === 'en' ? (en ?? zh) : zh;
  window.lfLang = () => lang;
  window.lfT = lfT;
  const ctx = vm.createContext({
    window, document: window.document, state: { data: { agents: [], workflows: [], projects: [] }, agentScope: 'project' },
    escapeHTML, lfT, $: selector => window.document.querySelector(selector),
  });
  vm.runInContext(source[name], ctx, { filename: 'web/app/' + name + '.js' });
  return { dom, window, ctx };
}

for (const lang of ['vi','en','zh']) {
  test(`Run artifact authored badges and preview localize in ${lang}, filename stays raw`, () => {
    const { dom, ctx } = mount('runs', lang);
    try {
      const artifactName = '用户的分支 <img onerror=alert(1)>.md';
      const artifact = { id: 'artifact-raw', name: artifactName, path: 'folder/generated-artifact.md', attempt: 2, size: 800 };
      const html = vm.runInContext('nodeArtifactCardHTML(artifact,true)', Object.assign(ctx, { artifact }));
      const card = new JSDOM(html).window.document;
      const caption = card.querySelector('small[data-i18n-data]').textContent;
      const preview = card.querySelector('.node-artifact-open').textContent;
      assert.match(caption, new RegExp(lang === 'vi' ? 'Bản cuối' : lang === 'en' ? 'Final' : '最终版'));
      assert.match(caption, new RegExp(lang === 'vi' ? 'Lần chạy thứ 2' : lang === 'en' ? 'Attempt 2' : '第 2 次执行'));
      assert.match(preview, new RegExp(lang === 'vi' ? 'Xem trước' : lang === 'en' ? 'Preview' : '预览'));
      assert.equal(card.querySelector('b[data-i18n-data]').textContent, artifactName, 'opaque artifact name remains raw and escaped');
      assert.equal(card.querySelector('img'), null, 'artifact label cannot create an image element');
    } finally { dom.window.close(); }
  });

  test(`Approval evidence labels localize in ${lang} while provider error stays raw`, () => {
    const { dom, ctx } = mount('approvals', lang);
    try {
      const gate = { gateResult: { reason: raw, summary: 'unrelated', findings: [{ title: '用户问题', evidence: raw }] } };
      const html = vm.runInContext('humanGateSectionsHTML(gate)', Object.assign(ctx, { gate }));
      const panel = new JSDOM(html).window.document;
      const labels = [...panel.querySelectorAll('.callout-label')].map(el => el.textContent);
      assert.equal(labels[0], lang === 'vi' ? 'Căn cứ đánh giá của Agent' : lang === 'en' ? 'Agent assessment' : 'Agent 判断依据');
      assert.equal(labels[1], lang === 'vi' ? 'Bằng chứng theo từng mục' : lang === 'en' ? 'Evidence by item' : '逐项证据');
      assert.equal(panel.querySelector('.callout-text').textContent, raw, 'provider assessment must stay raw');
      assert.equal(panel.querySelector('.callout-findings p').textContent, raw);
      assert.equal(panel.querySelector('script'), null);
    } finally { dom.window.close(); }
  });

  test(`Agent empty-search caption localizes in ${lang} without rewriting custom role`, () => {
    const { dom, ctx } = mount('agents', lang, '<div id="agentCatalogStats"></div><input id="agentSearch" value="unmatched"><div id="agentList"></div>');
    const userRole = { id: 'role-raw', name: raw, description: raw };
    Object.assign(ctx, {
      renderCatalogScopes: () => {}, closeAgentRowMenu: () => {}, syncTabIndicator: () => {},
      scopedAgents: () => [userRole], agentReferenceWorkflows: () => new Map(), agentsNeedingOwnerLabel: () => new Set(),
    });
    try {
      vm.runInContext('renderAgents()', ctx);
      const label = dom.window.document.querySelector('.catalog-empty b');
      assert.equal(label.textContent, lang === 'vi' ? 'Không có vai trò phù hợp' : lang === 'en' ? 'No matching roles' : '没有匹配的角色');
      assert.equal(userRole.name, raw);
      assert.equal(userRole.description, raw);
    } finally { dom.window.close(); }
  });

  test(`SOP shared button localizes in ${lang} without rewriting workflow name`, () => {
    const { dom, ctx } = mount('sops', lang);
    Object.assign(ctx, {
      formatTimestamp: () => '', workflowVersionLabel: () => 'v1', issueProjectWritable: () => true,
      sopRunCardBody: w => '<b data-i18n-skip>' + escapeHTML(w.name) + '</b>',
      sopCardPrimary: () => '', sopCardMoreButton: () => '',
    });
    try {
      const workflow = { id: 'wf-raw', projectId: 'p1', name: raw, shared: true };
      const html = vm.runInContext('projectSOPCard(workflow)', Object.assign(ctx, { workflow }));
      const card = new JSDOM(html).window.document;
      assert.equal(card.querySelector('[data-revoke-sop-share]').textContent,
        lang === 'vi' ? 'Đã chia sẻ · Thu hồi' : lang === 'en' ? 'Shared · Unshare' : '已共享 · 撤回');
      assert.equal(card.querySelector('b[data-i18n-skip]').textContent, raw);
    } finally { dom.window.close(); }
  });

  test(`Approval question, context and clarification copy localize in ${lang} with raw answers`, () => {
    const { dom, ctx } = mount('approvals', lang);
    try {
      const field = new JSDOM(vm.runInContext('humanContextFieldHTML(true)', ctx)).window.document;
      assert.equal(field.querySelector('.human-context-label').textContent,
        lang === 'vi' ? 'Câu trả lời của bạn (không bắt buộc)' :
        lang === 'en' ? 'Your answer (optional)' : '你的答复（可选）');
      assert.equal(field.querySelector('textarea').getAttribute('placeholder'),
        lang === 'vi' ? 'Trả lời từng mục ở trên; có thể nêu ràng buộc hoặc tiêu chí nghiệm thu' :
        lang === 'en' ? 'Answer the items above and include any constraints or acceptance criteria' :
        '逐项回答上面的问题，可附约束或验收标准');

      const nr = { gateResult: { actionRequired: raw, summary: raw, findings: [{ title: '用户问题' }] } };
      const panel = new JSDOM(vm.runInContext('approvalQuestionHTML(nr,{}, {type:"approval",id:"step"})',
        Object.assign(ctx, { nr }))).window.document;
      const headings = [...panel.querySelectorAll('.approval-question b')].map(el => el.textContent);
      assert.ok(headings.includes(lang === 'vi' ? 'Cần bạn xác nhận' :
        lang === 'en' ? 'Your decision is needed' : '需要你确认'));
      assert.ok(headings.includes(lang === 'vi' ? 'Các mục cần trả lời' :
        lang === 'en' ? 'Items to answer' : '待答事项'));
      assert.equal(panel.querySelector('.approval-question p').textContent, raw);
      assert.equal(panel.querySelector('script'), null);

      const clarification = { executionContext: { clarificationInput: {
        status: 'included', source: 'conversation', revision: raw,
      } } };
      const evidence = new JSDOM(vm.runInContext('clarificationEvidenceHTML(clarification)',
        Object.assign(ctx, { clarification }))).window.document;
      assert.match(evidence.querySelector('span').textContent,
        new RegExp(lang === 'vi' ? 'Lượt chạy này có kết luận' :
          lang === 'en' ? 'This run included' : '本次运行已携带'));
      assert.equal(evidence.querySelector('code').textContent, raw);
      assert.equal(evidence.querySelector('script'), null);

      ctx.isScriptWorkflowNode = () => false;
      const action = new JSDOM(vm.runInContext('approvalActionScopeHTML(nr,{type:"agent"})', ctx)).window.document;
      assert.match(action.querySelector('.approval-action-scope').textContent,
        new RegExp(lang === 'vi' ? 'Phê duyệt sẽ tiếp tục' :
          lang === 'en' ? 'Approving continues' : '通过后继续'));
    } finally { dom.window.close(); }
  });

  test(`Workbench update notice localizes in ${lang} without rewriting release version`, async () => {
    const { dom, window, ctx } = mount('workbench', lang,
      '<div id="userBadge" aria-label="menu"></div><section id="popover"><div data-platform-release hidden></div></section>');
    const release = { version: 'v9-用户分支', date: '2026-12-04', url: 'https://example.invalid/releases/v9' };
    ctx.api = async () => release;
    try {
      const popover = window.document.querySelector('#popover');
      vm.runInContext('renderAvailablePlatformRelease(popover)', Object.assign(ctx, { popover }));
      await new Promise(resolve => setTimeout(resolve, 20));
      const notice = window.document.querySelector('[data-platform-release]');
      assert.equal(notice.hidden, false);
      const expected = lang === 'vi' ? 'Có phiên bản mới' : lang === 'en' ? 'Update available' : '新版本可用';
      assert.ok(notice.querySelector('strong').textContent.startsWith(expected + ' · '));
      assert.ok(notice.querySelector('strong').textContent.includes(release.version), 'user/vendor version stays raw');
      assert.ok(window.document.querySelector('#userBadge').getAttribute('aria-label').endsWith(' · ' + expected));
    } finally { window.close(); }
  });
}
