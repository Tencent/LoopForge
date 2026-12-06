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
  ['该记录不执行 LOOP 节点，请使用普通对话工作区或新建 LOOP 运行', 'This record does not execute LOOP steps. Use a regular conversation workspace or start a new LOOP run.', 'Bản ghi này không thực thi các bước LOOP. Hãy dùng workspace cuộc trò chuyện thông thường hoặc tạo lượt chạy LOOP mới.'],
  ['仅普通项目会话可以选择运行环境', 'Only regular project conversations can select an execution environment.', 'Chỉ cuộc trò chuyện dự án thông thường mới có thể chọn môi trường thực thi.'],
  ['请先升级 Runner 后再配置特权 Docker 沙箱', 'Upgrade the Runner before configuring privileged Docker sandboxes.', 'Hãy nâng cấp Runner trước khi cấu hình sandbox Docker đặc quyền.'],
  ['执行机器暂未连接，请稍后重试', 'Execution machine is not connected yet. Please try again later.', 'Máy thực thi hiện chưa kết nối. Vui lòng thử lại sau.'],
  ['执行机器离线，请启动 Runner 后重试', 'Execution machine is offline. Start Runner and try again.', 'Máy thực thi đang ngoại tuyến. Hãy khởi động Runner rồi thử lại.'],
  ['请先为该 CLI 启用账号登录', 'Enable account login for this CLI first.', 'Hãy bật đăng nhập tài khoản cho CLI này trước.'],
  ['该角色仍被共享 LOOP 引用，不能取消共享', 'This role is still referenced by a shared LOOP and cannot be unshared.', 'Vai trò này vẫn được LOOP dùng chung tham chiếu; không thể bỏ chia sẻ.'],
  ['该技能仍被共享角色或共享任务引用，不能取消共享', 'This skill is still referenced by shared roles or tasks and cannot be unshared.', 'Kỹ năng này vẫn được vai trò hoặc tác vụ dùng chung tham chiếu; không thể bỏ chia sẻ.'],
  ['通用模板为只读，请先复制到本项目再修改', 'Generic templates are read-only. Copy to this project before editing.', 'Mẫu chung chỉ đọc. Hãy sao chép vào dự án này trước khi chỉnh sửa.'],
  ['该 LOOP 还有进行中的运行，请先终止后再删除', 'This LOOP has active runs. Stop them before deleting the LOOP.', 'LOOP này còn lượt chạy đang hoạt động. Hãy dừng chúng trước khi xóa.'],
  ['当前项目没有可用沙箱，请先在「沙箱管理」创建或共享一个沙箱', 'This project has no available sandbox. Create or share one in Sandbox management.', 'Dự án hiện không có sandbox khả dụng. Hãy tạo hoặc chia sẻ sandbox trong Quản lý sandbox.'],
  ['所选运行沙箱已不可用，请刷新后重新选择。', 'The selected execution sandbox is no longer available. Refresh and select again.', 'Sandbox chạy đã chọn không còn khả dụng. Hãy làm mới và chọn lại.'],
  ['任务下发到执行机器 runner-1', 'Dispatched task to runner runner-1', 'Đã giao tác vụ tới máy thực thi runner-1'],
  ['执行器退出 0', 'Executor exited with code 0', 'Trình thực thi thoát với mã 0'],
  ['执行机器任务完成', 'Runner task completed', 'Tác vụ trên máy thực thi hoàn tất'],
  ['收到 Agent 节点终态：pass', 'Received Agent step terminal state: pass', 'Đã nhận trạng thái kết thúc của bước Agent: pass'],
  ['过期执行租约已接管', 'Took over expired execution lease', 'Đã tiếp quản phiên thực thi hết hạn']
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
