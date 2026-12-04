import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {runInNewContext} from 'node:vm';

const source = name => readFileSync(new URL('../../web/' + name, import.meta.url), 'utf8');

function errorText(lang) {
  const win = {confirm() {}, alert() {}, prompt() {}};
  const doc = {
    documentElement: {dataset: {lang}, classList: {contains: () => false}},
    readyState: 'loading',
    addEventListener() {}
  };
  runInNewContext(
    source('i18n-en.js') + '\n' + source('i18n-vi.js') + '\n' + source('i18n.js'),
    {window: win, document: doc, MutationObserver: class {}}
  );
  return win.lfServerErrorText;
}

const cases = [
  ['执行机器暂未连接，请稍后重试', 'Execution machine is not connected yet. Please try again later.', 'Máy thực thi hiện chưa kết nối. Vui lòng thử lại sau.'],
  ['执行机器离线，请启动 Runner 后重试', 'Execution machine is offline. Start Runner and try again.', 'Máy thực thi đang ngoại tuyến. Hãy khởi động Runner rồi thử lại.'],
  ['请先为该 CLI 启用账号登录', 'Enable account login for this CLI first.', 'Hãy bật đăng nhập tài khoản cho CLI này trước.'],
  ['该角色仍被共享 LOOP 引用，不能取消共享', 'This role is still referenced by a shared LOOP and cannot be unshared.', 'Vai trò này vẫn được LOOP dùng chung tham chiếu; không thể bỏ chia sẻ.'],
  ['该技能仍被共享角色或共享任务引用，不能取消共享', 'This skill is still referenced by shared roles or tasks and cannot be unshared.', 'Kỹ năng này vẫn được vai trò hoặc tác vụ dùng chung tham chiếu; không thể bỏ chia sẻ.'],
  ['通用模板为只读，请先复制到本项目再修改', 'Generic templates are read-only. Copy to this project before editing.', 'Mẫu chung chỉ đọc. Hãy sao chép vào dự án này trước khi chỉnh sửa.'],
  ['该 LOOP 还有进行中的运行，请先终止后再删除', 'This LOOP has active runs. Stop them before deleting the LOOP.', 'LOOP này còn lượt chạy đang hoạt động. Hãy dừng chúng trước khi xóa.'],
  ['当前项目没有可用沙箱，请先在「沙箱管理」创建或共享一个沙箱', 'This project has no available sandbox. Create or share one in Sandbox management.', 'Dự án hiện không có sandbox khả dụng. Hãy tạo hoặc chia sẻ sandbox trong Quản lý sandbox.'],
  ['所选运行沙箱已不可用，请刷新后重新选择。', 'The selected execution sandbox is no longer available. Refresh and select again.', 'Sandbox chạy đã chọn không còn khả dụng. Hãy làm mới và chọn lại.']
];

test('runner and catalog API errors render exact Vietnamese and English text', () => {
  const vi = errorText('vi');
  const en = errorText('en');
  const zh = errorText('zh');
  for (const [raw, english, vietnamese] of cases) {
    assert.equal(vi(raw), vietnamese, raw);
    assert.equal(en(raw), english, raw);
    assert.equal(zh(raw), raw, raw);
  }
});

test('unknown server diagnostics and user-owned suffixes are untouched', () => {
  const unknown = '该角色仍被共享 LOOP 引用，不能取消共享: đường dẫn 中文/role.json';
  for (const lang of ['vi', 'en', 'zh']) {
    const localize = errorText(lang);
    assert.equal(localize(unknown), unknown);
    assert.equal(localize('Provider error: 中文/模型 + secret=123'), 'Provider error: 中文/模型 + secret=123');
    assert.equal(localize(null), '');
  }
});
