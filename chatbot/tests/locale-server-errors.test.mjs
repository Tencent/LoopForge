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
