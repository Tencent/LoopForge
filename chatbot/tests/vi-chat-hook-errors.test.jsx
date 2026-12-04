import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, expect, test, vi } from "vitest";

const { apiMock, writeMock, account } = vi.hoisted(() => ({
  apiMock: vi.fn(),
  writeMock: vi.fn(),
  account: { configured: false, historyPartial: false, historyGate: null },
}));
const session = {
  id: "history-one",
  title: "Conversation",
  executor: "codebuddy",
  model: "m1",
  updatedAt: "2026-12-04T00:00:00Z",
  messages: [{ role: "user", content: "Original message from a user" }],
};
vi.mock("../src/api.js", async (original) => ({
  ...(await original()),
  api: apiMock,
  write: writeMock,
}));
import { useChat } from "../src/useChat.js";
import { useNativeApprovals } from "../src/useNativeApprovals.js";

beforeEach(() => {
  account.configured = false;
  account.historyPartial = false;
  account.historyGate = null;
  history.replaceState({}, "", "/");
  apiMock.mockReset();
  writeMock.mockReset();
  writeMock.mockResolvedValue({});
  apiMock.mockImplementation(async (path) => {
    if (path === "/api/auth/current") return { user: { id: 1, loginName: "tester", codeBuddyApiKeyConfigured: account.configured } };
    if (path === "/api/projects") return [];
    if (path === "/api/assistant/models") return {
      default: "m1", sponsoredModel: "m1", models: [{ id: "m1", name: "Model One" }],
      engines: [{ id: "codebuddy", configured: true }],
    };
    if (path === "/api/users") return [{ id: 1, loginName: "tester", codeBuddyApiKeyConfigured: account.configured }];
    if (path === "/api/assistant/sessions") return [];
    if (path === "/api/assistant/sessions/history-one?view=recent") return { ...session, messagesPartial: account.historyPartial };
    if (path === "/api/assistant/sessions/history-one?view=transcript") {
      return account.historyGate || { ...session, messagesPartial: false };
    }
    if (path.includes("/generation")) throw Object.assign(new Error("No generation"), { status: 404 });
    return [];
  });
});

test.each([
  ["vi", false, "Mô hình dùng chung của nền tảng"],
  ["en", false, "Platform-shared model"],
  ["zh", false, "平台共享模型"],
  ["vi", true, "API Key cá nhân"],
  ["en", true, "Personal API key"],
  ["zh", true, "个人 API Key"],
])("credential source is localized for %s (configured=%s)", async (language, configured, expected) => {
  localStorage.setItem("loopforge.lang", language);
  account.configured = configured;
  const { result, unmount } = renderHook(useChat);
  try {
    await waitFor(() => expect(result.current.ready).toBe(true));
    expect(result.current.modelCredentialSource).toBe(expected);
  } finally {
    unmount();
  }
});

test.each([
  ["vi", "Đang tải phần trước của cuộc trò chuyện, vui lòng chờ rồi gửi lại."],
  ["en", "Earlier messages are still loading. Please wait before sending."],
  ["zh", "正在补齐更早的对话，请稍候再发送。"],
])("partial history blocks send with a localized notice in %s", async (language, expected) => {
  localStorage.setItem("loopforge.lang", language);
  account.historyPartial = true;
  account.historyGate = new Promise(() => {});
  history.replaceState({}, "", "/?session=history-one");
  const { result, unmount } = renderHook(useChat);
  try {
    await waitFor(() => expect(result.current.session?.messagesPartial).toBe(true));
    await waitFor(() => expect(result.current.replyStatePending).toBe(false));
    await act(async () => expect(await result.current.send({ text: "user's message" })).toBe(false));
    expect(result.current.error).toBe(expected);
  } finally {
    unmount();
  }
});

const pending = {
  id: "approval-one", actorId: 1, tool: "Bash", summary: "git push",
  input: { command: "git push" }, createdAt: "2026-12-04T00:00:00Z",
};
const approvalChat = { session: { id: "history-one" }, user: { id: 1 }, busy: true };

test.each([
  ["vi", "Không tải được thao tác chờ phê duyệt"],
  ["en", "Could not load pending approvals"],
  ["zh", "获取待审批操作失败"],
])("approval poll without server message uses %s fallback", async (language, expected) => {
  localStorage.setItem("loopforge.lang", language);
  apiMock.mockRejectedValue(new Error(""));
  const { result, unmount } = renderHook(() => useNativeApprovals(approvalChat));
  try {
    await waitFor(() => expect(result.current.error).toBe(expected));
  } finally {
    unmount();
  }
});

test.each([
  ["vi", "Không thể phê duyệt, hãy thử lại", "Lượt này đã kết thúc; phê duyệt không còn hiệu lực"],
  ["en", "Approval failed. Please try again.", "This turn has ended; the approval expired"],
  ["zh", "审批失败，请重试", "本轮已结束，审批已失效"],
])("decision without server message has %s fallback for errors and expiry", async (language, errorText, expiredText) => {
  localStorage.setItem("loopforge.lang", language);
  apiMock.mockResolvedValue([pending]);
  const { result, unmount } = renderHook(() => useNativeApprovals(approvalChat));
  try {
    await waitFor(() => expect(result.current.items).toHaveLength(1));
    writeMock.mockRejectedValueOnce(new Error(""));
    await act(async () => result.current.decide(pending, "allow"));
    expect(result.current.error).toBe(errorText);
    writeMock.mockRejectedValueOnce(Object.assign(new Error(""), { status: 409 }));
    await act(async () => result.current.decide(pending, "deny"));
    expect(result.current.expired).toBe(expiredText);
  } finally {
    unmount();
  }
});

test("an explicit server or provider approval error is shown verbatim in Vietnamese", async () => {
  localStorage.setItem("loopforge.lang", "vi");
  apiMock.mockResolvedValue([pending]);
  const { result, unmount } = renderHook(() => useNativeApprovals(approvalChat));
  try {
    await waitFor(() => expect(result.current.items).toHaveLength(1));
    writeMock.mockRejectedValueOnce(new Error("Provider raw diagnostic 用户消息"));
    await act(async () => result.current.decide(pending, "allow"));
    expect(result.current.error).toBe("Provider raw diagnostic 用户消息");
    writeMock.mockRejectedValueOnce(Object.assign(new Error("Server raw 409"), { status: 409 }));
    await act(async () => result.current.decide(pending, "deny"));
    expect(result.current.expired).toBe("Server raw 409");
  } finally {
    unmount();
  }
});
