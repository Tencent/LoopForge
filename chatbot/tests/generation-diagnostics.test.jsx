import React from "react";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

const { read } = vi.hoisted(() => ({ read: vi.fn() }));
vi.mock("../src/api.js", async (original) => ({
  ...(await original()),
  api: read,
}));
import GenerationDiagnostics from "../src/GenerationDiagnostics.jsx";

const failure = {
  code: "RATE_LIMITED",
  phase: "provider",
  message: "模型服务请求过于频繁（429）",
  suggestion: "请稍后再试，或检查模型服务的限流配置。",
};
const report = {
  version: 1,
  generationId: "turn-one",
  sessionId: "session-one",
  status: "failed",
  startedAt: "2026-11-13T05:00:00Z",
  failure,
  attempts: [
    {
      id: "turn-one/1",
      engine: "codebuddy",
      cliVersion: "v2.185.0",
      model: "model-example",
      status: "failed",
      phase: "execution",
      exitCode: 7,
      events: [
        {
          kind: "error",
          message: "rate limit reached",
          statusCode: 429,
          requestId: "request-example",
          traceId: "trace-example",
          retryable: true,
        },
      ],
      stderr: ["Authorization: <redacted>"],
    },
  ],
};
beforeEach(() => {
  read.mockReset();
  read.mockResolvedValue(report);
});
afterEach(() => {
  vi.restoreAllMocks();
});

describe("generation diagnostics", () => {
  test("shows the failure and fetches details only on request", async () => {
    render(
      <GenerationDiagnostics
        sessionId="session-one"
        generationId="turn-one"
        failure={failure}
      />,
    );
    expect(screen.getByText(failure.message)).toBeInTheDocument();
    expect(read).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "查看详情" }));
    expect(await screen.findByText("request-example")).toBeInTheDocument();
    const details = screen.getByText("最近一次模型服务错误").closest(".diagnostic-details");
    expect(details.firstElementChild).toHaveTextContent("HTTP 429");
    expect(details.firstElementChild).toHaveTextContent("rate limit reached");
    expect(screen.getByText("trace-example")).toBeInTheDocument();
    expect(screen.getByText("退出码 7")).toBeInTheDocument();
    expect(screen.getByText("调用 1 · codebuddy v2.185.0")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "下载诊断" })).toHaveAttribute(
      "href",
      "/api/assistant/sessions/session-one/generations/turn-one/diagnostics?download=1",
    );
    expect(screen.getByRole("button", { name: "查看详情" })).toHaveAttribute(
      "aria-expanded",
      "true",
    );
  });
  test("keeps private provider evidence inside authorized details when switching to a shared view", async () => {
    const props = {sessionId: "session-one", generationId: "turn-one", failure};
    const {rerender} = render(<GenerationDiagnostics {...props} />);
    expect(screen.queryByText("rate limit reached")).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", {name: "查看详情"}));
    expect(await screen.findByText("rate limit reached")).toBeInTheDocument();
    rerender(<GenerationDiagnostics {...props} readOnly />);
    expect(screen.queryByText("rate limit reached")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", {name: "查看详情"})).not.toBeInTheDocument();
  });
  test("copies the report belonging to this failure even after a retry", async () => {
    const writeText = vi.fn(async () => {});
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });
    render(
      <GenerationDiagnostics
        sessionId="session-one"
        generationId="turn-one"
        failure={failure}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "复制诊断" }));
    expect(await screen.findByRole("status")).toHaveTextContent(
      "已复制诊断信息",
    );
    expect(read).toHaveBeenCalledWith(
      "/api/assistant/sessions/session-one/generations/turn-one/diagnostics",
    );
    expect(JSON.parse(writeText.mock.calls[0][0])).toEqual(report);
  });
  test("offers a quiet on-demand entry during execution and refreshes it", async () => {
    read.mockResolvedValue({ ...report, status: "running", failure: null });
    render(
      <GenerationDiagnostics
        sessionId="session-one"
        generationId="turn-one"
        compact
      />,
    );
    expect(
      screen.queryByText(/没有.*进展|已运行|90 秒/),
    ).not.toBeInTheDocument();
    expect(read).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "诊断信息" }));
    fireEvent.click(await screen.findByRole("button", { name: "刷新诊断" }));
    await waitFor(() => expect(read).toHaveBeenCalledTimes(2));
  });
  test("shows retrieval errors and ignores a late response from another turn", async () => {
    let resolve;
    read.mockReturnValueOnce(
      new Promise((done) => {
        resolve = done;
      }),
    );
    const { rerender } = render(
      <GenerationDiagnostics
        sessionId="session-one"
        generationId="turn-one"
        failure={failure}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "查看详情" }));
    rerender(
      <GenerationDiagnostics
        sessionId="session-two"
        generationId="turn-two"
        failure={failure}
      />,
    );
    resolve(report);
    await waitFor(() =>
      expect(screen.queryByText("request-example")).not.toBeInTheDocument(),
    );
    read.mockRejectedValueOnce(new Error("该轮次没有可用的诊断记录"));
    fireEvent.click(screen.getByRole("button", { name: "查看详情" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "该轮次没有可用的诊断记录",
    );
    expect(screen.getByRole("link", { name: "下载诊断" })).toHaveAttribute(
      "href",
      expect.stringContaining("session-two/generations/turn-two"),
    );
  });
  test("renders v2 assessment, environment, tool failures and timeline", async () => {
    read.mockResolvedValueOnce({
      ...report,
      version: 2,
      environment: {
        platformVersion: "v0.9.0",
        revision: "43265cd12345",
        os: "linux",
        arch: "amd64",
        instanceId: "api-prod-1",
      },
      termination: {
        code: "CHECKPOINT_LOST",
        message: "超过 45 秒未收到运行实例心跳，生成已中断",
      },
      assessment: {
        outcome: "termination_recorded",
        summary: "超过 45 秒未收到运行实例心跳，生成已中断",
        evidence: [
          "工具 tapd__stories_list（gateway/1，来源：gateway）有开始记录，未收到结束记录",
        ],
        unknowns: ["只确认平台未继续保存执行状态"],
        nextSteps: ["按 environment.instanceId 查询服务端日志"],
      },
      tools: [
        {
          id: "gateway/1",
          source: "gateway",
          name: "tapd__stories_list",
          status: "unfinished",
          error: "upstream timeout",
        },
      ],
      timeline: [
        {
          at: "2026-11-13T05:00:01Z",
          source: "platform",
          kind: "generation.started",
        },
      ],
    });
    render(
      <GenerationDiagnostics
        sessionId="session-v2"
        generationId="turn-v2"
        failure={failure}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "查看详情" }));
    expect(await screen.findByText("api-prod-1")).toBeInTheDocument();
    expect(screen.getByText("CHECKPOINT_LOST")).toBeInTheDocument();
    expect(screen.getByText("tapd__stories_list")).toBeInTheDocument();
    expect(screen.getByText(/执行时间线 · 1 条记录/)).toBeInTheDocument();
  });
  test("read-only viewers see the failure without detail actions", () => {
    const { container, rerender } = render(
      <GenerationDiagnostics
        sessionId="session-one"
        generationId="turn-one"
        failure={failure}
        readOnly
      />,
    );
    expect(screen.getByText(failure.message)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "查看详情" })).toBeNull();
    expect(screen.queryByRole("link", { name: "下载诊断" })).toBeNull();
    rerender(
      <GenerationDiagnostics
        sessionId="session-one"
        generationId="turn-two"
        compact
        readOnly
      />,
    );
    expect(container).toBeEmptyDOMElement();
    expect(read).not.toHaveBeenCalled();
  });
});

test("localizes structured Vietnamese failure and suggestion while copying the original report", async () => {
  const previous = localStorage.getItem("loopforge.lang");
  localStorage.setItem("loopforge.lang", "vi");
  try {
    const raw = {
      code: "GENERATION_FAILED",
      phase: "execution",
      message: "AI 助手生成失败，具体原因见诊断信息",
      suggestion: "下载诊断信息交给管理员排查；重试前请检查已执行的操作。",
    };
    const data = { ...report, failure: raw, assessment: {
      summary: raw.message,
      evidence: ["失败阶段：execution；分类：GENERATION_FAILED"],
      unknowns: ["当前错误能确认执行失败，但不足以单独判定 CLI 内部根因。"],
    }};
    read.mockResolvedValue(data);
    const writeText = vi.fn(async () => {});
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText } });
    render(<GenerationDiagnostics sessionId="session-one" generationId="turn-one" failure={raw} />);
    expect(screen.getByText("Trợ lý AI không thể tạo phản hồi. Xem thông tin chẩn đoán để biết nguyên nhân.")).toBeInTheDocument();
    expect(screen.getByText("Tải thông tin chẩn đoán để quản trị viên kiểm tra; xem lại các thao tác đã thực hiện trước khi thử lại.")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Xem chi tiết" }));
    expect(await screen.findByText("Giai đoạn thất bại: execution; phân loại: GENERATION_FAILED")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Sao chép chẩn đoán" }));
    await waitFor(() => expect(writeText).toHaveBeenCalled());
    expect(JSON.parse(writeText.mock.calls[0][0])).toEqual(data);
  } finally {
    if (previous === null) localStorage.removeItem("loopforge.lang");
    else localStorage.setItem("loopforge.lang", previous);
  }
});

test("Grok ACP rate limit is Vietnamese and asks users to review workspace actions before retry", () => {
  const previous = localStorage.getItem("loopforge.lang");
  localStorage.setItem("loopforge.lang", "vi");
  try {
    const raw = {
      code: "RATE_LIMITED",
      phase: "provider",
      message: "Grok Build 模型服务请求过于频繁",
      suggestion: "请等待限流解除；重试前请检查工作区已执行的操作。",
    };
    render(<GenerationDiagnostics sessionId="session-one" generationId="turn-one" failure={raw} />);
    expect(screen.getByText("Dịch vụ mô hình Grok Build đang giới hạn tần suất yêu cầu.")).toBeInTheDocument();
    expect(screen.getByText("Chờ giới hạn được gỡ bỏ; kiểm tra các thao tác đã thực hiện trong workspace trước khi thử lại.")).toBeInTheDocument();
    expect(read).not.toHaveBeenCalled();
  } finally {
    if (previous === null) localStorage.removeItem("loopforge.lang");
    else localStorage.setItem("loopforge.lang", previous);
  }
});
