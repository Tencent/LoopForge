import React from "react";
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

const { readDiagnostics } = vi.hoisted(() => ({ readDiagnostics: vi.fn() }));
vi.mock("../src/api.js", async (original) => ({
  ...(await original()),
  api: readDiagnostics,
}));
import GenerationDiagnostics from "../src/GenerationDiagnostics.jsx";
import { formatElapsed } from "../src/api.js";

const providerText = 'provider 自定义诊断 <script data-unsafe="raw">';

const report = {
  generationId: "turn-raw",
  sessionId: "session-raw",
  status: "failed",
  startedAt: "2026-11-13T05:00:00Z",
  failure: { code: "PROVIDER_OPAQUE", phase: "provider", message: providerText },
  attempts: [],
};

beforeEach(() => {
  readDiagnostics.mockReset();
  readDiagnostics.mockResolvedValue(report);
});
afterEach(() => {
  window.localStorage.removeItem("loopforge.lang");
  vi.restoreAllMocks();
});

test.each([
  { lang: "vi", action: "Xem chi tiết", heading: "Chẩn đoán thất bại lượt này", status: "Thất bại", phase: "Dịch vụ mô hình", duration: "1 giờ 1 phút 1 giây" },
  { lang: "en", action: "View details", heading: "Reply failure diagnostics", status: "Failed", phase: "Model provider", duration: "1h 1m 1s" },
  { lang: "zh", action: "查看详情", heading: "本轮失败诊断", status: "失败", phase: "模型服务", duration: "1小时1分钟1秒" },
])("generation diagnostics uses $lang platform labels while provider stderr remains opaque", async ({ lang, action, heading, status, phase, duration }) => {
  window.localStorage.setItem("loopforge.lang", lang);
  expect(formatElapsed(3661)).toBe(duration);
  render(<GenerationDiagnostics
    sessionId="session-raw"
    generationId="turn-raw"
    failure={report.failure}
  />);
  const panel = screen.getByRole("region", { name: heading });
  expect(panel).toHaveTextContent(providerText);
  expect(panel.querySelector("script[data-unsafe]")).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: action }));
  expect(await screen.findByText(status)).toBeInTheDocument();
  expect(screen.getByText(phase)).toBeInTheDocument();
  expect(readDiagnostics).toHaveBeenCalledWith("/api/assistant/sessions/session-raw/generations/turn-raw/diagnostics");
});
