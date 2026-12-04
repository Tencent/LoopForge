import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp} from '../lib/load-app.mjs';

const translations = {
  vi: [
    ['Riêng tư cho bạn', 'Riêng tư cho bạn: các trình kết nối và thông tin xác thực chỉ thuộc tài khoản của bạn; thành viên khác không thể xem hoặc sử dụng.'],
    ['Proxy chỉ đọc an toàn', 'Proxy chỉ đọc an toàn: khóa được lưu với mã hóa AES-GCM; sandbox tìm kiếm qua proxy không lưu trạng thái có ghi nguồn, và danh sách cho phép công cụ chỉ mở những công cụ chỉ đọc bạn chọn.'],
  ],
  en: [
    ['Private to you', 'Private to you: connectors and credentials belong to your account only; other members cannot view or use them.'],
    ['Read-only secure proxy', 'Read-only secure proxy: keys are stored with AES-GCM encryption; the sandbox searches through a stateless proxy that labels every source, and a tool allowlist can admit only the read-only tools you choose.'],
  ],
  zh: [
    ['个人隔离', '个人隔离：连接器与凭据仅归属当前账号，其他成员无法查看或调用。'],
    ['只读安全代理', '只读安全代理：密钥 AES-GCM 加密托管，沙箱通过无状态代理检索并标注出处，支持按工具白名单精准放行只读工具。'],
  ],
};

for (const [locale, expected] of Object.entries(translations)) {
  test(`Knowledge safety notices in ${locale} show authored copy, keep strong headings and unchanged security semantics`, async t => {
    const app = await loadApp({locale});
    t.after(app.close);
    app.evaluate('switchView("knowledge")');
    await new Promise(resolve => app.window.setTimeout(resolve, 80));
    const view = app.document.querySelector('#knowledgeView');
    assert.equal(view.classList.contains('active'), true, 'Knowledge view is visible');
    // The test harness intentionally stubs MutationObserver; run its production traversal on this dynamic view.
    app.window.lfTranslateRoot?.(view);
    const notices = [...view.querySelectorAll('.kb-notice-item')];
    assert.equal(notices.length, 2, 'both security notices must be present in the live Knowledge view');
    for (const [index, notice] of notices.entries()) {
      assert.equal(notice.querySelector('strong')?.textContent, expected[index][0], locale+' heading '+index);
      assert.equal(notice.textContent.trim(), expected[index][1], locale+' paragraph '+index);
    }
    assert.ok(notices[1].textContent.includes('AES-GCM'), 'encryption contract remains explicit');
    assert.equal(view.querySelectorAll('.kb-notice script').length, 0);
    const firstVendor = view.querySelector('.kb-vendor-card');
    assert.ok(firstVendor, 'ordinary provider cards remain intact');
    assert.ok(firstVendor.getAttribute('data-vendor-key'), 'provider key is unchanged');
  });
}
