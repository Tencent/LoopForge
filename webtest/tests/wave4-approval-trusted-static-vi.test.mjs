import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp} from '../lib/load-app.mjs';

const copy = {
  vi: {
    review: 'Xem thay đổi mã đã commit',
    advanced: 'Khôi phục nâng cao',
    explanation: 'Chỉ dùng sau khi bạn đã tự kiểm tra kết quả bắt buộc của script. Hành động này ghi nhận một lần bỏ qua thủ công và tiếp tục ngay các bước phía sau.',
    failed: 'Bỏ qua script thất bại',
    paused: 'Bỏ qua script đã tạm dừng',
    diagnostics: 'Chẩn đoán kỹ thuật',
  },
  en: {
    review: 'Review committed code changes',
    advanced: 'Advanced recovery',
    explanation: 'Use this only after independently verifying the script’s required results. The override is recorded and downstream steps continue immediately.',
    failed: 'Skip failed script',
    paused: 'Skip paused script',
    diagnostics: 'Technical diagnostics',
  },
  zh: {
    review: '查看已提交的代码变更',
    advanced: '高级恢复',
    explanation: '仅在你已独立核对脚本要求的结果时使用。此操作会记录一次人工跳过，并立即继续下游步骤。',
    failed: '跳过失败脚本',
    paused: '跳过已暂停的脚本',
    diagnostics: '技术诊断',
  },
};

for (const [locale, expected] of Object.entries(copy)) {
  test(`approval source-authored review/recovery/diagnostic captions render in ${locale} without touching opaque provider text`, async t => {
    const app = await loadApp({locale});
    t.after(app.close);
    const container = app.document.createElement('div');
    app.document.body.append(container);
    const mount = html => {
      container.innerHTML = html;
      return container;
    };
    const review = app.evaluate(`approvalReviewLinksHTML({id:'run-规则',repositories:[{id:'repo-1'}]},{id:'node-1'})`);
    const reviewDOM = mount(review);
    const diffButton = reviewDOM.querySelector('[data-review-diff]');
    assert.ok(diffButton);
    assert.equal(diffButton.textContent, expected.review);
    assert.equal(diffButton.getAttribute('data-review-diff'), 'run-规则');
    assert.equal(diffButton.hasAttribute('data-i18n-data'), true);

    for (const paused of [false, true]) {
      const run = {id:'run-1',status:paused?'waiting':'failed',pauseRequested:paused,nodes:{n1:{status:paused?'waiting_approval':'failed'}}};
      const node = {id:'n1',type:'script'};
      const html = app.evaluate('advancedScriptRecoveryHTML('+JSON.stringify(run)+','+JSON.stringify(node)+')');
      const element = mount(html).querySelector('.run-advanced-recovery');
      assert.ok(element, `${locale}: expected real recovery branch`);
      assert.equal(element.querySelector('summary').textContent, expected.advanced);
      assert.equal(element.querySelector('p').textContent, expected.explanation);
      assert.equal(element.querySelector('[data-pass-node]').textContent, paused ? expected.paused : expected.failed);
      assert.equal(element.querySelector('[data-pass-node]').getAttribute('data-node'), 'n1');
    }

    const error = 'provider SOP 运行 <script>alert("x")</script>';
    const diagnostic = app.evaluate('failureDiagnosticsHTML('+JSON.stringify(error)+')');
    const details = mount(diagnostic).querySelector('.run-failure-diagnostics');
    assert.ok(details);
    assert.equal(details.querySelector('summary').textContent, expected.diagnostics);
    assert.equal(details.querySelector('pre').textContent, error, 'provider diagnostic must stay byte-exact');
    assert.equal(details.querySelectorAll('script').length, 0, 'provider HTML must remain escaped');
    assert.equal(details.querySelector('pre').hasAttribute('data-i18n-data'), true);
    await new Promise(resolve => app.window.setTimeout(resolve, 0));
    assert.equal(details.querySelector('pre').textContent, error, 'translation observer must not rewrite provider text');
  });
}
