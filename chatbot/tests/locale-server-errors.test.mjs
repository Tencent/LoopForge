import { test } from "vitest";
import assert from "node:assert/strict";
import { chatServerErrorText } from "../src/locale.js";
import { sponsoredModelMessage } from "../src/useChat.js";
import { credentialHint } from "../src/credentials.js";

function withLocale(lang, fn) {
  const previous = localStorage.getItem("loopforge.lang");
  localStorage.setItem("loopforge.lang", lang);
  try { fn(); }
  finally {
    if (previous === null) localStorage.removeItem("loopforge.lang");
    else localStorage.setItem("loopforge.lang", previous);
  }
}

test("platform-owned CLI and provider failure messages localize to VI/EN without mutating raw diagnostics", () => {
  const cases = [
    ["执行机器未安装当前对话所选的 CLI", "Máy thực thi chưa cài đặt CLI được chọn cho cuộc trò chuyện này.", "The execution machine does not have the CLI selected for this conversation installed."],
    ["请在执行机器上安装该 CLI 并重启 Runner，或切换到这台机器已安装的执行器，或改用其他执行机器。", "Cài đặt CLI trên máy thực thi rồi khởi động lại Runner, hoặc chọn trình thực thi đã cài đặt trên máy đó hay chuyển sang máy khác.", "Install the CLI on the execution machine and restart Runner, select an executor already installed there, or use another execution machine."],
    ["模型服务拒绝访问（HTTP 403）", "Dịch vụ mô hình từ chối truy cập (HTTP 403).", "The model service denied access (HTTP 403)."],
    ["模型服务拒绝访问", "Dịch vụ mô hình từ chối truy cập.", "The model service denied access."],
    ["模型服务要求付款（HTTP 402）", "Dịch vụ mô hình yêu cầu thanh toán (HTTP 402).", "The model service requires payment (HTTP 402)."],
    ["模型服务账户余额不足（HTTP 402）", "Tài khoản dịch vụ mô hình không đủ số dư (HTTP 402).", "The model service account has insufficient balance (HTTP 402)."],
    ["请检查模型服务账户的余额和计费状态。", "Kiểm tra số dư tài khoản và trạng thái thanh toán của dịch vụ mô hình.", "Check the model service account balance and billing status."],
  ];
  for (const [raw, vi, en] of cases) {
    withLocale("vi", () => assert.equal(chatServerErrorText(raw), vi));
    withLocale("en", () => assert.equal(chatServerErrorText(raw), en));
    withLocale("zh", () => assert.equal(chatServerErrorText(raw), raw));
  }
  for (const lang of ["vi", "en", "zh"]) {
    withLocale(lang, () => assert.equal(
      chatServerErrorText("provider stderr: 模型服务拒绝访问（HTTP 403）"),
      "provider stderr: 模型服务拒绝访问（HTTP 403）",
    ));
  }
});

test("native attachment upload errors localize without rewriting unknown messages", () => {
  const cases = [
    ["附件不能超过 10 MB", "Tệp đính kèm không được vượt quá 10 MB.", "Attachments must not exceed 10 MB."],
    ["请选择文件", "Vui lòng chọn một tệp.", "Select a file."],
    ["文件尚未下载完成，请等待下载结束后再上传。", "Tệp chưa tải xuống xong. Hãy đợi tải xong rồi tải tệp lên.", "Wait for the file to finish downloading before uploading it."],
    ["不能上传空文件", "Không thể tải lên tệp trống.", "Cannot upload an empty file."],
    ["创建附件失败", "Không thể tạo tệp đính kèm.", "Could not create the attachment."],
    ["保存附件失败", "Không thể lưu tệp đính kèm.", "Could not save the attachment."],
  ];
  const unknown = "Provider stderr: 附件不能超过 10 MB (中文.zip)";
  for (const [raw, vi, en] of cases) {
    withLocale("vi", () => assert.equal(chatServerErrorText(raw), vi));
    withLocale("en", () => assert.equal(chatServerErrorText(raw), en));
    withLocale("zh", () => assert.equal(chatServerErrorText(raw), raw));
  }
  for (const lang of ["vi", "en", "zh"]) {
    withLocale(lang, () => assert.equal(chatServerErrorText(unknown), unknown));
  }
});

test("concurrent generation HTTP 429 is understandable in a new Vietnamese conversation", () => {
  const raw = "已有对话正在生成，请稍后重试";
  withLocale("vi", () => assert.equal(chatServerErrorText(raw), "Cuộc trò chuyện đang tạo phản hồi. Vui lòng thử lại sau."));
  withLocale("en", () => assert.equal(chatServerErrorText(raw), "A conversation is already generating a response. Please try again later."));
  withLocale("zh", () => assert.equal(chatServerErrorText(raw), raw));
});

test("Claude Code credential errors render an entire Vietnamese sentence", () => {
  withLocale("vi", () => {
    for (const source of [
      "Claude Code: 请先在个人配置中配置 Claude Code API Key 后再使用 Claude Code 模型",
      "Claude Code: 请先在个人配置中配置 Claude Code API Key 后再使用 Claude Code Mô hình",
    ]) {
      const translated = chatServerErrorText(source);
      assert.match(translated, /Claude Code: Chưa cấu hình Claude Code API Key/);
      assert.match(translated, /Base URL/);
      assert.doesNotMatch(translated, /[\u3400-\u9fff]/u);
    }
  });
});

test("known model discovery errors localize while retaining endpoints and HTTP status", () => {
  withLocale("vi", () => {
    assert.equal(chatServerErrorText("服务没有返回可用模型，可以手动添加模型"),
      "Dịch vụ không trả về mô hình khả dụng. Bạn có thể thêm ID mô hình thủ công.");
    assert.match(chatServerErrorText("获取模型列表失败：无法连接 http://localhost:20128/v1/models：connection refused"),
      /Không tải được danh sách mô hình: Không kết nối được http:\/\/localhost:20128\/v1\/models: connection refused/);
    assert.match(chatServerErrorText("OmniRoute 拒绝了 API Key（HTTP 403）"), /HTTP 403/);
  });
});

test("Chinese locale and arbitrary user-authored or diagnostic text remain exact", () => {
  const raw = "Claude Code: 请先在个人配置中配置 Claude Code API Key 后再使用 Claude Code 模型";
  withLocale("zh", () => assert.equal(chatServerErrorText(raw), raw));
  withLocale("vi", () => {
    const custom = "Tên model 中文 do người dùng đặt";
    assert.equal(chatServerErrorText(custom), custom);
    assert.equal(chatServerErrorText("network failed with strange provider response"), "network failed with strange provider response");
  });
});


test("sponsored model notices keep their credential action in Vietnamese and English", () => {
  for (const [lang, expected] of [["vi", "Để dùng mô hình khác"], ["en", "For other models"]]) withLocale(lang, () => {
    const raw = sponsoredModelMessage(["gateway/model-alpha", "gateway/model-beta"]);
    assert.equal(credentialHint(raw)?.field, "executors");
    const shown = chatServerErrorText(raw);
    assert.ok(shown.includes(expected));
    assert.ok(shown.includes("gateway/model-alpha"));
    assert.ok(shown.includes("gateway/model-beta"));
  });
});

test("known CLI status errors localize without changing unfamiliar diagnostics", () => {
  withLocale("vi", () => {
    assert.equal(chatServerErrorText("无法读取安装状态"), "Không đọc được trạng thái cài đặt");
    assert.equal(chatServerErrorText("暂时无法查询安装状态。"), "Tạm thời không thể kiểm tra trạng thái cài đặt.");
    assert.equal(chatServerErrorText("服务器未找到安装任务，请重试。"), "Máy chủ không tìm thấy tác vụ cài đặt, vui lòng thử lại.");
    assert.equal(chatServerErrorText("安装失败：registry unreachable"), "安装失败：registry unreachable");
  });
});

test("Grok OAuth Runner errors localize without turning them into API-key setup", () => {
  const raw = "Grok Build 需要个人 Runner 上已登录 OAuth。请在「机器可用」中选择已登录的 Runner。";
  withLocale("vi", () => {
    const translated = chatServerErrorText(raw);
    assert.match(translated, /Grok Build cần đăng nhập OAuth trên Runner cá nhân/);
    assert.doesNotMatch(translated, /API Key|[\u3400-\u9fff]/u);
  });
  withLocale("en", () => assert.match(chatServerErrorText(raw), /Sign in to Grok Build OAuth on your personal Runner/));
  withLocale("zh", () => assert.equal(chatServerErrorText(raw), raw));
});

test("Grok Runner model-discovery errors localize in Chinese, Vietnamese, and English", () => {
  const cases = [
    ["Grok OAuth Runner is unavailable", "Grok OAuth 执行机器不可用", "Runner OAuth Grok không khả dụng", "Grok OAuth Runner is unavailable"],
    ["Update Runner to enable Grok text", "请升级执行机器以启用 Grok 文本对话", "Hãy cập nhật Runner để bật chat văn bản Grok", "Update the Runner to enable Grok text chat"],
    ["Grok OAuth model discovery failed on the Runner", "无法从执行机器获取 Grok OAuth 模型列表", "Không tải được mô hình Grok OAuth từ Runner", "Could not load Grok OAuth models from the Runner"],
    ["Runner returned an invalid Grok model catalog", "执行机器返回了无效的 Grok 模型列表", "Runner trả về danh sách mô hình Grok không hợp lệ", "The Runner returned an invalid Grok model catalog"],
    ["Sign in to Grok Build on your personal Runner", "请先在个人执行机器上登录 Grok Build", "Hãy đăng nhập Grok Build trên Runner cá nhân", "Sign in to Grok Build on your personal Runner"],
    ["Runner returned an invalid Grok model ID", "执行机器返回了无效的 Grok 模型 ID", "Runner trả về ID mô hình Grok không hợp lệ", "The Runner returned an invalid Grok model ID"],
  ];
  for (const [raw, zh, vi, en] of cases) {
    withLocale("zh", () => assert.equal(chatServerErrorText(raw), zh));
    withLocale("vi", () => assert.equal(chatServerErrorText(raw), vi));
    withLocale("en", () => assert.equal(chatServerErrorText(raw), en));
  }
});

test("Grok ACP workspace gate error is localized only for known platform copy", () => {
  withLocale("vi", () => {
    assert.equal(chatServerErrorText("Grok ACP requires a stopped standalone LOOP on the personal Runner"),
      "Grok ACP yêu cầu LOOP độc lập đã dừng trên Runner cá nhân.");
    assert.equal(chatServerErrorText("Grok custom diagnostic"), "Grok custom diagnostic");
  });
});

test("generation failure messages and suggestions retain canonical diagnostics and localize their display", () => {
  const raw = "AI 助手生成失败，具体原因见诊断信息";
  const suggestion = "下载诊断信息交给管理员排查；重试前请检查已执行的操作。";
  withLocale("vi", () => {
    assert.equal(chatServerErrorText(raw), "Trợ lý AI không thể tạo phản hồi. Xem thông tin chẩn đoán để biết nguyên nhân.");
    assert.equal(chatServerErrorText(suggestion), "Tải thông tin chẩn đoán để quản trị viên kiểm tra; xem lại các thao tác đã thực hiện trước khi thử lại.");
    assert.equal(chatServerErrorText("模型服务请求过于频繁（429）"), "Quá nhiều yêu cầu tới dịch vụ mô hình (429).");
    assert.equal(chatServerErrorText("provider detail: 中文"), "provider detail: 中文");
    assert.equal(chatServerErrorText("调用 turn-one/1 的进程退出码为 7，协议结果为 failed"), "Lần gọi turn-one/1 có mã thoát 7, kết quả giao thức failed");
    assert.equal(chatServerErrorText("工具 tapd__stories_list（gateway/1，来源：gateway）有开始记录，未收到结束记录"), "Công cụ tapd__stories_list (gateway/1, nguồn: gateway) đã có bản ghi bắt đầu nhưng chưa có bản ghi kết thúc");
  });
  withLocale("en", () => assert.equal(chatServerErrorText(raw), "AI assistant generation failed. See diagnostics for the cause."));
  withLocale("zh", () => assert.equal(chatServerErrorText(raw), raw));
});

test("Runner-local CLI login failures localize known providers without rewriting arbitrary diagnostics", () => {
  const cases = [
    ["执行机器上的 Antigravity 本机登录态不可用，请检查 Runner 账户的 CLI 登录", "Phiên đăng nhập Antigravity cục bộ trên máy thực thi không khả dụng. Hãy kiểm tra đăng nhập CLI của tài khoản hệ điều hành chạy Runner.", "The local Antigravity login on the execution machine is unavailable. Check the CLI login as the OS user running Runner."],
    ["执行机器上的 Claude Code 本机登录态不可用，请检查 Runner 账户的 CLI 登录", "Phiên đăng nhập Claude Code cục bộ trên máy thực thi không khả dụng. Hãy kiểm tra đăng nhập CLI của tài khoản hệ điều hành chạy Runner.", "The local Claude Code login on the execution machine is unavailable. Check the CLI login as the OS user running Runner."],
    ["执行机器上的 Codex 本机登录态不可用，请检查 Runner 账户的 CLI 登录", "Phiên đăng nhập Codex cục bộ trên máy thực thi không khả dụng. Hãy kiểm tra đăng nhập CLI của tài khoản hệ điều hành chạy Runner.", "The local Codex login on the execution machine is unavailable. Check the CLI login as the OS user running Runner."],
    ["无法准备 Antigravity 的本机登录态", "Không thể chuẩn bị phiên đăng nhập Antigravity cục bộ.", "Could not prepare the local Antigravity login."],
    ["无法准备 Claude Code 的本机登录态", "Không thể chuẩn bị phiên đăng nhập Claude Code cục bộ.", "Could not prepare the local Claude Code login."],
    ["无法准备 Codex 的本机登录态", "Không thể chuẩn bị phiên đăng nhập Codex cục bộ.", "Could not prepare the local Codex login."],
    ["无法准备 Antigravity 的账号登录配置", "Không thể chuẩn bị cấu hình đăng nhập tài khoản Antigravity.", "Could not prepare the Antigravity account login configuration."],
    ["该 CLI 不支持使用执行机器的本机登录", "CLI này không hỗ trợ dùng phiên đăng nhập cục bộ trên máy thực thi.", "This CLI does not support local login on the execution machine."],
  ];
  for (const [raw, vi, en] of cases) {
    withLocale("vi", () => assert.equal(chatServerErrorText(raw), vi));
    withLocale("en", () => assert.equal(chatServerErrorText(raw), en));
    withLocale("zh", () => assert.equal(chatServerErrorText(raw), raw));
  }
  const custom = [
    "执行机器上的 Custom CLI 本机登录态不可用，请检查 Runner 账户的 CLI 登录",
    cases[0][0] + "：provider detail 中文",
    "raw stderr: " + cases[0][0],
    "无法准备 Custom CLI 的本机登录态",
  ];
  for (const lang of ["vi", "en", "zh"]) for (const raw of custom) {
    withLocale(lang, () => assert.equal(chatServerErrorText(raw), raw));
  }
});

test("known assistant session and persistence errors localize without changing raw diagnostics", () => {
  const cases = [
    ["会话执行记录已更新，请重新打开后发送","Bản ghi thực thi của cuộc trò chuyện đã thay đổi. Hãy mở lại cuộc trò chuyện rồi gửi.","The conversation execution record has changed. Reopen the conversation before sending."],
    ["共享会话已更新，请重新打开后发送","Cuộc trò chuyện được chia sẻ đã thay đổi. Hãy mở lại rồi gửi.","The shared conversation has changed. Reopen it before sending."],
    ["此会话正在后台生成","Cuộc trò chuyện này đang tạo phản hồi ở chế độ nền.","This conversation is generating a response in the background."],
    ["会话项目与凭据项目不一致","Dự án của cuộc trò chuyện không khớp với dự án của thông tin xác thực.","The conversation project does not match the credentials project."],
    ["共享会话不可用，请重新打开","Cuộc trò chuyện được chia sẻ không khả dụng. Hãy mở lại.","The shared conversation is unavailable. Reopen it."],
    ["本轮未提交回复，请再试一次","Lượt này chưa gửi phản hồi. Vui lòng thử lại.","No response was submitted for this turn. Please try again."],
    ["保存对话失败，请重试","Không thể lưu cuộc trò chuyện. Vui lòng thử lại.","Could not save the conversation. Please try again."],
  ];
  for (const [raw, vi, en] of cases) {
    for (const lang of ["vi","en","zh"]) {
      withLocale(lang, () => assert.equal(chatServerErrorText(raw), lang === "vi" ? vi : lang === "en" ? en : raw));
      const diagnostic = "provider stderr: " + raw + " — 原始日志";
      withLocale(lang, () => assert.equal(chatServerErrorText(diagnostic), diagnostic));
    }
  }
});


test("conversation sandbox rejection localizes without altering unknown diagnostics", () => {
  const raw = "仅普通项目会话可以选择运行环境";
  for (const [lang, expected] of [
    ["vi", "Chỉ cuộc trò chuyện dự án thông thường mới có thể chọn môi trường thực thi."],
    ["en", "Only regular project conversations can select an execution environment."],
    ["zh", raw],
  ]) withLocale(lang, () => {
    assert.equal(chatServerErrorText(raw), expected);
    assert.equal(chatServerErrorText(raw + ": /workspace/中文"), raw + ": /workspace/中文");
  });
});
