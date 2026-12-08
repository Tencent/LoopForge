import React from "react";
import { render, screen } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import NativeApprovalPanel, {
  approvalCommandText,
  approvalKind,
  hasHiddenFields,
  localizedSummary,
} from "../src/NativeApprovalPanel";

const decide = vi.fn();
const waited = (seconds) => new Date(Date.now() - (seconds * 1000 + 500)).toISOString();
const approvals = (items, extra = {}) => ({
  items,
  count: items.length,
  saving: "",
  error: "",
  expired: "",
  decide,
  ...extra,
});
const gitPush = {
  id: "a1",
  actorId: 1,
  tool: "Bash",
  summary: "git push",
  input: { command: "git push origin fix" },
  createdAt: waited(32),
};

test("the card states the tool, the redacted command and the risk of a push", () => {
  const { container } = render(<NativeApprovalPanel approvals={approvals([gitPush])} />);
  expect(screen.getByText("待审批")).toBeInTheDocument();
  expect(container.querySelector(".native-approval-summary")).toHaveTextContent("git push");
  expect(container.querySelector(".native-approval-kind")).toHaveTextContent("git push");
  expect(screen.getByText("git push origin fix")).toBeInTheDocument();
  expect(screen.getByText("Bash")).toBeInTheDocument();
  expect(screen.getByText("已等待 32 秒")).toBeInTheDocument();
  expect(
    screen.getByText("会把本地提交推送到远端仓库，推送后无法在平台侧撤销。"),
  ).toBeInTheDocument();
  // 时效说明不写分钟数，避免与后端的审批超时漂移。
  expect(screen.getByText(/本次审批会失效/)).toBeInTheDocument();
  expect(screen.queryByText(/\d+\s*分钟/)).toBeNull();
  const card = container.querySelector(".native-approval");
  expect(card.getAttribute("data-approval-id")).toBe("a1");
  expect(card.getAttribute("data-tool")).toBe("Bash");
  // 主操作在最右，DOM 顺序即焦点顺序。
  const buttons = [...card.querySelectorAll(".native-approval-actions button")];
  expect(buttons.map((button) => button.textContent)).toEqual(["拒绝", "批准本次操作"]);
});

test("a remote repository write names itself and warns that others will see it", () => {
  const { container } = render(
    <NativeApprovalPanel
      approvals={approvals([
        { id: "a2", actorId: 1, tool: "Bash", summary: "GitHub CLI 写操作", input: { command: "gh pr create" } },
      ])}
    />,
  );
  // 类型标签沿用后端摘要原文，命令块展示要批准的那条命令。
  expect(container.querySelector(".native-approval-kind")).toHaveTextContent("GitHub CLI 写操作");
  expect(container.querySelector(".native-approval-input")).toHaveTextContent("gh pr create");
  expect(
    screen.getByText("会创建或修改远端仓库记录（PR、Issue、评论、Release 等），对他人可见。"),
  ).toBeInTheDocument();
});

test("English approval describes the remote write and preserves the command exactly", () => {
  document.documentElement.dataset.lang = "en";
  try {
    const command = "gh pr create --draft --title 'Prepare release'";
    const item = { ...gitPush, summary: "GitHub CLI 写操作", input: { command } };
    const { container } = render(<NativeApprovalPanel approvals={approvals([item])} />);
    expect(screen.getByRole("button", { name: "Approve this action" })).toBeEnabled();
    expect(container.querySelector(".native-approval-summary")).toHaveTextContent("GitHub CLI write");
    expect(container.querySelector("pre").textContent).toBe(command);
  } finally {
    delete document.documentElement.dataset.lang;
  }
});

test("English approval translates every remaining write label the server sends", () => {
  document.documentElement.dataset.lang = "en";
  try {
    const http = { id: "h1", actorId: 1, tool: "Bash", summary: "HTTP 写请求", input: { command: "curl -X POST https://example.test/api" } };
    const cluster = { id: "c1", actorId: 1, tool: "Bash", summary: "集群或基础设施变更", input: { command: "kubectl apply -f deploy.yaml" } };
    const knowledge = { id: "k1", actorId: 1, tool: "knowledge_save", summary: "知识库写入操作：knowledge_save", input: { command: "knowledge save" } };
    const { container: httpCard } = render(<NativeApprovalPanel approvals={approvals([http])} />);
    expect(httpCard.querySelector(".native-approval-summary")).toHaveTextContent("HTTP write request");
    expect(httpCard.querySelector(".native-approval-kind")).toHaveTextContent("HTTP write request");
    const { container: clusterCard } = render(<NativeApprovalPanel approvals={approvals([cluster])} />);
    expect(clusterCard.querySelector(".native-approval-summary")).toHaveTextContent("Cluster or infrastructure change");
    expect(clusterCard.querySelector(".native-approval-kind")).toHaveTextContent("Cluster or infrastructure change");
    const { container: knowledgeCard } = render(<NativeApprovalPanel approvals={approvals([knowledge])} />);
    expect(knowledgeCard.querySelector(".native-approval-summary")).toHaveTextContent("Knowledge base write: knowledge_save");
    expect(knowledgeCard.querySelector(".native-approval-kind")).toHaveTextContent("External write");
  } finally {
    delete document.documentElement.dataset.lang;
  }
});

test("English MCP write keeps the configured names and translates the hidden-fields note", () => {
  document.documentElement.dataset.lang = "en";
  try {
    const item = {
      id: "m2",
      actorId: 1,
      tool: "stories_update",
      summary: "TAPD · stories_update（2 个字段已隐藏：token、password）",
      input: { server: "tapd", tool: "stories_update", arguments: { token: "[redacted]", password: "[redacted]" } },
    };
    const { container } = render(<NativeApprovalPanel approvals={approvals([item])} />);
    expect(container.querySelector(".native-approval-summary")).toHaveTextContent(
      "TAPD · stories_update (2 hidden fields: token, password)",
    );
    expect(container.querySelector(".native-approval-kind")).toHaveTextContent("External MCP write");
    expect(localizedSummary("看板 · cards_create（1 个字段已隐藏：token）")).toBe(
      "看板 · cards_create (1 hidden field: token)",
    );
  } finally {
    delete document.documentElement.dataset.lang;
  }
});

test("Chinese approval keeps the server labels and the hidden-fields note as sent", () => {
  expect(approvalKind("集群或基础设施变更").kind).toBe("集群或基础设施变更");
  expect(approvalKind("HTTP 写请求").kind).toBe("HTTP 写请求");
  const knowledge = { id: "k2", actorId: 1, tool: "knowledge_save", summary: "知识库写入操作：knowledge_save", input: { command: "knowledge save" } };
  const mcp = {
    id: "m3",
    actorId: 1,
    tool: "stories_update",
    summary: "TAPD · stories_update（2 个字段已隐藏：token、password）",
    input: { server: "tapd", tool: "stories_update", arguments: { token: "[redacted]" } },
  };
  const { container } = render(<NativeApprovalPanel approvals={approvals([knowledge, mcp])} />);
  const summaries = [...container.querySelectorAll(".native-approval-summary")];
  expect(summaries[0]).toHaveTextContent("知识库写入操作：knowledge_save");
  expect(summaries[1]).toHaveTextContent("TAPD · stories_update（2 个字段已隐藏：token、password）");
});

test("an external MCP write keeps the arguments and flags hidden fields", () => {
  const { container } = render(
    <NativeApprovalPanel
      approvals={approvals([
        {
          id: "mcp1",
          actorId: 1,
          tool: "stories_update",
          summary: "TAPD · stories_update（1 个字段已隐藏：token）",
          input: { server: "tapd", tool: "stories_update", arguments: { id: "456", token: "[redacted]" } },
        },
      ])}
    />,
  );
  expect(screen.getByText("外部 MCP 写入")).toBeInTheDocument();
  expect(screen.getByText("stories_update")).toBeInTheDocument();
  expect(container.querySelector("pre").textContent).toContain('"token": "[redacted]"');
  expect(screen.getByText("包含已隐藏的敏感字段")).toBeInTheDocument();
  expect(
    screen.getByText("会通过平台网关写入第三方系统，影响该 MCP 服务中的数据。"),
  ).toBeInTheDocument();
});

test("a command without hidden fields does not claim any", () => {
  render(<NativeApprovalPanel approvals={approvals([gitPush])} />);
  expect(screen.queryByText("包含已隐藏的敏感字段")).toBeNull();
});

test("only the card being decided is disabled, so another write can be answered", () => {
  render(
    <NativeApprovalPanel
      approvals={approvals(
        [gitPush, { ...gitPush, id: "a3", input: { command: "git push origin main" }, createdAt: waited(1) }],
        { saving: "a1" },
      )}
    />,
  );
  const cards = [...document.querySelectorAll(".native-approval")];
  expect(cards).toHaveLength(2);
  const [first, second] = cards;
  expect(first.querySelectorAll("button:disabled")).toHaveLength(2);
  expect(second.querySelectorAll("button:disabled")).toHaveLength(0);
});

test("a failed decision is reported with the card still in place", () => {
  render(<NativeApprovalPanel approvals={approvals([gitPush], { error: "审批失败，请重试" })} />);
  expect(screen.getByRole("alert")).toHaveTextContent("审批失败，请重试");
  expect(screen.getByText("git push origin fix")).toBeInTheDocument();
});

test("an expired approval is reported even though its card is gone", () => {
  render(<NativeApprovalPanel approvals={approvals([], { expired: "本轮已结束，审批已失效" })} />);
  expect(screen.getByRole("status")).toHaveTextContent("本轮已结束，审批已失效");
});

test("nothing is rendered while no write waits", () => {
  const { container } = render(<NativeApprovalPanel approvals={approvals([])} />);
  expect(container).toBeEmptyDOMElement();
});

test("the card wording is derived from the summary the server sent", () => {
  expect(approvalKind("git push").kind).toBe("git push");
  expect(approvalKind("GitLab API 写请求").risk).toMatch(/远端仓库记录/);
  expect(approvalKind("HTTP 写请求").kind).toBe("HTTP 写请求");
  expect(approvalKind("推送镜像：app:v1").risk).toMatch(/镜像库/);
  expect(approvalKind("集群或基础设施变更").risk).toMatch(/集群/);
  expect(approvalKind("TAPD · stories_update")).toEqual({
    kind: "外部 MCP 写入",
    risk: "会通过平台网关写入第三方系统，影响该 MCP 服务中的数据。",
  });
  // 认不出的摘要也给一张说明清楚的卡片，绝不隐藏。
  expect(approvalKind("")).toEqual({
    kind: "外部写入",
    risk: "会写入本会话沙箱之外的系统。",
  });
});

test("the command block shows the approved payload as the server sent it", () => {
  expect(approvalCommandText({ command: "ls -la" })).toBe("ls -la");
  expect(approvalCommandText({ cmd: ["git", "push"] })).toBe("git push");
  expect(approvalCommandText({ arguments: { a: 1 } })).toBe('{\n  "arguments": {\n    "a": 1\n  }\n}');
  expect(hasHiddenFields("[redacted]")).toBe(true);
  expect(hasHiddenFields("git push")).toBe(false);
});

test("Vietnamese approval card localizes generated risk and category but preserves server summary and command", () => {
  const previous = localStorage.getItem("loopforge.lang");
  localStorage.setItem("loopforge.lang", "vi");
  try {
    const item = {
      id: "localized-write",
      actorId: 1,
      tool: "Bash",
      summary: "GitHub API 写请求：规则",
      input: { command: "gh api repos/规则/issues -X POST" },
    };
    const { container } = render(<NativeApprovalPanel approvals={approvals([item])} />);
    expect(container.querySelector(".native-approval-summary").textContent).toBe(item.summary);
    expect(container.querySelector(".native-approval-input").textContent).toBe(item.input.command);
    expect(container.querySelector(".native-approval-kind")).toHaveTextContent("Yêu cầu ghi qua GitHub API：规则");
    expect(container.querySelector(".native-approval-risk")).toHaveTextContent(
      "Sẽ tạo hoặc sửa bản ghi ở kho từ xa (PR, Issue, bình luận, Release...), người khác có thể nhìn thấy.",
    );
    expect(container.querySelector(".native-approval-risk").textContent).not.toMatch(/[\u4e00-\u9fff]/);
  } finally {
    if (previous === null) localStorage.removeItem("loopforge.lang");
    else localStorage.setItem("loopforge.lang", previous);
  }
});

test("Vietnamese known external write kinds retain suffixes while all generated risk warnings are localized", () => {
  const previous = localStorage.getItem("loopforge.lang");
  localStorage.setItem("loopforge.lang", "vi");
  try {
    const cases = [
      ["git push origin feature", "git push", "Sẽ đẩy commit cục bộ lên repository từ xa; không thể hoàn tác trên nền tảng sau khi push."],
      ["HTTP 写请求：规则", "Yêu cầu ghi qua HTTP：规则", "Gửi yêu cầu ghi tới dịch vụ bên ngoài và có thể thay đổi dữ liệu từ xa."],
      ["推送镜像：镜像组/规则", "Đẩy image：镜像组/规则", "Phát hành sản phẩm vào repository hoặc registry image bên ngoài; thường không thể thu hồi."],
      ["集群或基础设施变更：规则", "Thay đổi cluster hoặc hạ tầng：规则", "Thay đổi tài nguyên cluster hoặc hạ tầng bên ngoài."],
      ["TAPD · stories_update（1 个字段已隐藏：token）", "Thao tác ghi qua MCP bên ngoài", "Ghi vào hệ thống của bên thứ ba qua gateway nền tảng và ảnh hưởng dữ liệu trong dịch vụ MCP đó."],
      ["mystery 规则", "Thao tác ghi bên ngoài", "Ghi ra hệ thống bên ngoài sandbox của cuộc trò chuyện này."],
    ];
    for (const [summary, kind, risk] of cases) {
      expect(approvalKind(summary)).toEqual({ kind, risk });
    }
  } finally {
    if (previous === null) localStorage.removeItem("loopforge.lang");
    else localStorage.setItem("loopforge.lang", previous);
  }
});

test("English approval risk and known kind labels never fall back to Chinese", () => {
  const previous = localStorage.getItem("loopforge.lang");
  localStorage.setItem("loopforge.lang", "en");
  try {
    const cases = [
      ["git push origin feature", "git push", "Pushes local commits to the remote repository; the platform cannot undo the push."],
      ["GitLab CLI 写操作：规则", "GitLab CLI write operation：规则", "Creates or modifies remote repository records (PRs, issues, comments, releases), visible to others."],
      ["HTTP 写请求：规则", "HTTP write request：规则", "Sends a write request to an external service and may change remote data."],
      ["发布软件包：规则", "Release package：规则", "Publishes artifacts to an external repository or image registry; they usually cannot be recalled."],
      ["集群或基础设施变更：规则", "Cluster or infrastructure change：规则", "Changes external cluster or infrastructure resources."],
      ["TAPD · stories_update", "External MCP write", "Writes through the platform gateway to a third-party system, affecting data in that MCP service."],
      ["unknown 规则", "External write", "Writes to systems outside this conversation's sandbox."],
    ];
    for (const [summary, kind, risk] of cases) {
      expect(approvalKind(summary)).toEqual({ kind, risk });
    }
  } finally {
    if (previous === null) localStorage.removeItem("loopforge.lang");
    else localStorage.setItem("loopforge.lang", previous);
  }
});
