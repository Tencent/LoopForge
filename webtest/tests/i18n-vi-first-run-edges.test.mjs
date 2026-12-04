import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import { loadApp } from '../lib/load-app.mjs';

function localeFixture(lang) {
  const window = { confirm() {}, alert() {}, prompt() {} };
  const document = { documentElement: { dataset: { lang } }, readyState: 'loading', addEventListener() {} };
  const ctx = vm.createContext({ window, document, localStorage: { getItem: () => null }, MutationObserver: class {} });
  for (const name of ['i18n-en.js', 'i18n-vi.js', 'i18n.js']) {
    vm.runInContext(readFileSync(new URL('../../web/' + name, import.meta.url), 'utf8'), ctx);
  }
  return window;
}

test('resource ID validation and unsaved project switch messages have complete translations', () => {
  const vi = localeFixture('vi'), en = localeFixture('en');
  const messages = [
    ['标识不能超过 64 个字符', 'ID không được vượt quá 64 ký tự', 'ID must not exceed 64 characters'],
    ['标识不能包含空格或 / \\ ? # % 字符', 'ID không được chứa khoảng trắng hoặc các ký tự: /, dấu gạch chéo ngược (\\), dấu hỏi (?), #, %', 'ID must not contain spaces or any of: /, backslash (\\), question mark (?), #, %'],
    ['项目标识不能超过 64 个字符', 'ID dự án không được vượt quá 64 ký tự', 'Project ID must not exceed 64 characters'],
    ['项目标识不能包含空格或 / \\ ? # % 字符', 'ID dự án không được chứa khoảng trắng hoặc các ký tự: /, dấu gạch chéo ngược (\\), dấu hỏi (?), #, %', 'Project ID must not contain spaces or any of: /, backslash (\\), question mark (?), #, %'],
    ['放弃修改并切换项目？', 'Hủy thay đổi và chuyển dự án?', 'Discard changes and switch project?'],
    ['当前流程有未保存修改。切换项目后将丢弃这些修改。', 'Quy trình hiện tại có thay đổi chưa lưu. Chuyển dự án sẽ loại bỏ các thay đổi này.', 'The current workflow has unsaved changes. Switching projects will discard these changes.'],
  ];
  for (const [source, translatedVI, translatedEN] of messages) {
    assert.equal(vi.lfTranslate(source), translatedVI, source);
    assert.equal(en.lfTranslate(source), translatedEN, source);
  }
});

for (const [lang, stats, empty, loading, archived, remove] of [
  ['vi', 'Dòng 2, Cột 2 · Tổng 2 dòng · 7 ký tự', 'Không có trình thực thi khả dụng', 'Đang kiểm tra cấu hình…', '需求 Runner (chưa cấu hình)', 'Xóa docs/需求.md? Thao tác này không thể hoàn tác.'],
  ['en', 'Line 2, Column 2 · 2 lines total · 7 characters', 'No available executor', 'Checking configuration…', '需求 Runner (not configured)', 'Delete docs/需求.md? This action cannot be undone.'],
  ['zh', '行 2，列 2 · 共 2 行 · 7 字符', '无可用执行器', '检查配置中…', '需求 Runner（未配置）', '确定删除 docs/需求.md 吗？此操作不可恢复。'],
]) {
  test(lang + ': code editor updates localized counts without modifying source code', async t => {
    const app = await loadApp({ lang });
    t.after(app.close);
    app.evaluate("openCodeEditorModal({value:'abc\\ndef', language:'shell', onSave:()=>{}})");
    const textarea = app.document.querySelector('#codeEditorTextarea');
    textarea.setSelectionRange(5, 5);
    textarea.dispatchEvent(new app.window.Event('input'));
    assert.equal(app.document.querySelector('#codeEditorStats').textContent, stats);
    assert.equal(textarea.value, 'abc\ndef');
  });

  test(lang + ': executor unavailable/loading states localize without changing archived executor name or ID', async t => {
    const app = await loadApp({ lang });
    t.after(app.close);
    const select = app.document.querySelector('#agentExecutorSelect');
    const status = app.document.querySelector('#agentExecutorStatus');
    app.evaluate("state.data.executors=[]; executorModelCatalogRequest=null; paintExecutorSelect($('#agentExecutorSelect'),'')");
    assert.equal(select.options[0].textContent, empty);
    assert.equal(select.disabled, true);
    app.evaluate("executorModelCatalogRequest={}; paintExecutorSelect($('#agentExecutorSelect'),'')");
    assert.equal(select.options[0].textContent, loading);
    assert.equal(select.disabled, true);
    app.evaluate("executorModelCatalogRequest=null; state.data.executors=[{id:'archived',name:'需求 Runner'}]; paintExecutorSelect($('#agentExecutorSelect'),'archived')");
    assert.equal(select.options[1].value, 'archived');
    assert.equal(select.options[1].textContent, archived);
    assert.equal(select.options[1].disabled, true);
    assert.equal(status.textContent, empty);
    assert.equal(status.hidden, false);
    assert.equal(select.options[1].hasAttribute('data-i18n-skip'), true, 'raw executor name must not be rewritten by DOM translator');
  });

  test(lang + ': skill deletion confirmation preserves file path and cancellation makes no DELETE request', async t => {
    const app = await loadApp({ lang });
    t.after(app.close);
    const pending = app.evaluate("deleteSkillFile('docs/需求.md')");
    const message = app.document.querySelector('#confirmMessage');
    assert.equal(message.textContent, remove);
    assert.equal(message.hasAttribute('data-i18n-skip'), true, 'localized dialog protects raw filename');
    assert.equal(app.document.activeElement.id, 'confirmCancelBtn', 'dangerous action defaults to cancel');
    app.document.querySelector('#confirmCancelBtn').click();
    await pending;
    assert.equal(app.router.calls.some(call => call.method === 'DELETE'), false);
  });
}

test('known Runner and preflight server errors localize exactly without rewriting foreign diagnostics', () => {
  const cases = [
    ['请先登录后查看执行机器', 'Vui lòng đăng nhập để xem máy thực thi.', 'Sign in to view runners.'],
    ['请先登录后管理执行机器', 'Vui lòng đăng nhập để quản lý máy thực thi.', 'Sign in to manage runners.'],
    ['请提供 projectIds，空数组表示取消共享', 'Cung cấp projectIds; mảng rỗng sẽ hủy chia sẻ.', 'Provide projectIds; an empty array removes sharing.'],
    ['只能共享给你有写权限的项目', 'Chỉ có thể chia sẻ với dự án mà bạn có quyền ghi.', 'You may share only with projects where you have write access.'],
    ['只有机器绑定人可以管理共享项目', 'Chỉ người đã liên kết máy thực thi mới có thể quản lý dự án chia sẻ.', 'Only the runner owner can manage shared projects.'],
    ['执行机器未向该项目共享，或你没有该项目的执行权限', 'Máy thực thi chưa được chia sẻ với dự án này hoặc bạn không có quyền thực thi trong dự án.', 'The runner is not shared with this project, or you lack permission to run tasks in it.'],
    ['执行机器不存在', 'Máy thực thi không tồn tại.', 'Runner not found.'],
    ['只能移除自己绑定的执行机器', 'Chỉ có thể gỡ máy thực thi do bạn liên kết.', 'You may remove only runners linked to your account.'],
    ['机器在线，请先在该机器上执行卸载命令，或停止后再移除', 'Máy thực thi đang trực tuyến. Hãy chạy lệnh gỡ cài đặt trên máy này hoặc dừng máy trước khi gỡ liên kết.', 'The runner is online. Run the uninstall command on that machine, or stop it before removing it.'],
    ['runLimit 需为非负整数，0 表示不限制', 'runLimit phải là số nguyên không âm; 0 nghĩa là không giới hạn.', 'runLimit must be a non-negative integer; 0 means unlimited.'],
    ['只能设置自己绑定的执行机器', 'Chỉ có thể cấu hình máy thực thi do bạn liên kết.', 'You may configure only runners linked to your account.'],
    ['只有平台管理员可以执行该操作', 'Chỉ quản trị viên nền tảng mới có thể thực hiện thao tác này.', 'Only platform administrators may perform this operation.'],
    ['无效的项目执行模式', 'Chế độ thực thi dự án không hợp lệ.', 'Invalid project execution mode.'],
    ['仅支持按项目配置执行模式', 'Chỉ hỗ trợ cấu hình chế độ thực thi theo từng dự án.', 'Execution mode can only be configured per project.'],
    ['执行模式与指定执行机器只能选择一项', 'Chỉ được chọn một trong hai: chế độ thực thi hoặc máy thực thi cụ thể.', 'Choose either an execution mode or a specific runner, not both.'],
    ['只能选择自己绑定的执行机器', 'Chỉ có thể chọn máy thực thi do bạn liên kết.', 'You may select only runners linked to your account.'],
    ['runnerId 和 provider 不能为空', 'runnerId và provider không được để trống.', 'runnerId and provider must not be empty.'],
    ['status 和 authMode 至少提供一个', 'Cần cung cấp ít nhất một trong hai trường status hoặc authMode.', 'Provide at least one of status or authMode.'],
    ['只能管理自己绑定的执行机器', 'Chỉ có thể quản lý máy thực thi do bạn liên kết.', 'You may manage only runners linked to your account.'],
    ['请先登录后生成接入命令', 'Vui lòng đăng nhập để tạo lệnh kết nối.', 'Sign in to generate a connect command.'],
    ['生成绑定码失败', 'Không thể tạo mã liên kết.', 'Could not generate a binding code.'],
    ['请先保存草稿再发起运行', 'Hãy lưu bản nháp trước khi bắt đầu chạy.', 'Save the draft before starting a run.'],
    ['手动运行需要登录用户或已配置 Owner 的项目', 'Lượt chạy thủ công yêu cầu người dùng đăng nhập hoặc dự án đã cấu hình Owner', 'Manual runs require a signed-in user or a project with an Owner configured'],
    ['所选代码仓库在当前项目不可用，请重新选择', 'Kho mã đã chọn không khả dụng trong dự án hiện tại. Hãy chọn lại.', 'The selected repository is unavailable in this project. Choose another one.'],
    ['请选择草稿所属项目后检查运行条件', 'Hãy chọn dự án chứa bản nháp trước khi kiểm tra điều kiện chạy.', 'Select the draft\'s project before checking run requirements.'],
    ['只有平台管理员可以检查内置模板的未保存草稿', 'Chỉ quản trị viên nền tảng mới có thể kiểm tra bản nháp chưa lưu của mẫu tích hợp sẵn.', 'Only platform administrators can check unsaved drafts of built-in templates.'],
    ['所选运行沙箱在当前项目不可用，请重新选择', 'Sandbox đã chọn không khả dụng trong dự án hiện tại. Hãy chọn lại.', 'The selected runtime sandbox is unavailable in this project. Choose another one.'],
    ['workspace Git executor is unavailable', 'Trình thực thi Git của workspace không khả dụng.', 'Workspace Git executor is unavailable.'],
    ['workspace Git sandbox is unavailable', 'Sandbox Git của workspace không khả dụng.', 'Workspace Git sandbox is unavailable.'],
  ];
  for (const lang of ['vi', 'en', 'zh']) {
    const ui = localeFixture(lang);
    const translate = ui.lfServerErrorText || (text => text);
    for (const [raw, vi, en] of cases) {
      assert.equal(translate(raw), lang === 'vi' ? vi : lang === 'en' ? en : raw, raw);
      const diagnostic = 'provider stderr: ' + raw + ' — 原始日志';
      assert.equal(translate(diagnostic), diagnostic);
    }
  }
});

for (const [lang, runnerLabel, preflightLabel] of [
  ['vi','Chế độ thực thi dự án không hợp lệ.','Kho mã đã chọn không khả dụng trong dự án hiện tại. Hãy chọn lại.'],
  ['en','Invalid project execution mode.','The selected repository is unavailable in this project. Choose another one.'],
  ['zh','无效的项目执行模式','所选代码仓库在当前项目不可用，请重新选择'],
]) test(lang + ': Runner and preflight display known errors while preserving raw diagnostics and retry actions', async t => {
  const app = await loadApp({lang});
  t.after(app.close);
  const runnerError = '无效的项目执行模式';
  app.router.put('/api/runners/default?projectId=project-1', {status:400,body:{error:runnerError}});
  await app.evaluate("setDefaultRunner('', 'project-1', 'bad-mode')");
  let toast = app.document.querySelector('#toastContainer .toast-item:last-child .toast-item-msg');
  assert.equal(toast.textContent, runnerLabel);
  assert.equal(toast.hasAttribute('data-i18n-skip'), true);
  const raw = 'provider stderr: ' + runnerError + ' <img src=x>';
  app.router.put('/api/runners/default?projectId=project-1', {status:400,body:{error:raw}});
  await app.evaluate("setDefaultRunner('', 'project-1', 'bad-mode')");
  toast = app.document.querySelector('#toastContainer .toast-item:last-child .toast-item-msg');
  assert.equal(toast.textContent, raw);
  assert.equal(toast.querySelector('img'), null);
  assert.equal(toast.hasAttribute('data-i18n-skip'), true);
  const preflight = '所选代码仓库在当前项目不可用，请重新选择';
  app.router.post('/api/runs/preflight',{status:409,body:{error:preflight,code:'repository_required'}});
  const host = app.document.createElement('section');
  host.id='api-error-preflight-test';
  app.document.body.append(host);
  await app.evaluate("renderWorkflowStartPreflight($('#api-error-preflight-test'),{id:'wf'},{projectId:'project-1',hideSteps:true})");
  const message = host.querySelector('.sop-readiness-blocker');
  assert.equal(message.textContent,preflightLabel);
  assert.equal(message.hasAttribute('data-i18n-skip'),true);
  assert.ok(host.querySelector('[data-check-retry]'));
  app.evaluate("toast('所选代码仓库在当前项目不可用，请重新选择','err',2600,{apiError:true})");
  const last = app.document.querySelector('#toastContainer .toast-item:last-child');
  assert.equal(last.querySelector('.toast-item-msg').textContent,preflightLabel);
  assert.ok(last.querySelector('.toast-item-action'),'repository-required action stays available');
});

test('workspace Git unavailable and version gate warnings translate exactly', () => {
  const cases = [
    ["当前无法读取 Git 变更和历史，工作区文件仍可浏览。","Hiện không thể đọc các thay đổi và lịch sử Git, nhưng vẫn có thể duyệt tệp workspace.","Git changes and history cannot be read right now, but workspace files remain browsable."],
    ["legacy runner workspace Git is unavailable; start a shared-workspace run on an updated Runner","Không thể đọc Git trong workspace của Runner cũ; hãy bắt đầu lượt chạy dùng workspace chung trên Runner đã cập nhật.","legacy runner workspace Git is unavailable; start a shared-workspace run on an updated Runner"],
    ["workspace Git reads require Runner 0.13.6 or later; upgrade the execution machine","Đọc Git trong workspace yêu cầu Runner 0.13.6 trở lên; hãy nâng cấp máy thực thi.","workspace Git reads require Runner 0.13.6 or later; upgrade the execution machine"],
  ];
  for (const lang of ['vi','en','zh']) {
    const translate=localeFixture(lang).lfServerErrorText;
    for (const [raw,vi,en] of cases) {
      assert.equal(translate(raw),lang==='vi'?vi:lang==='en'?en:raw);
      const foreign='git stderr: '+raw;
      assert.equal(translate(foreign),foreign);
    }
  }
});
