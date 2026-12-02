import { renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { useWorkspaceChanges } from "../src/useWorkspaceChanges.js";

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

afterEach(() => {
  vi.unstubAllGlobals();
  delete document.hidden;
});

test("workspace unavailable fallback follows the language without changing server reasons", async () => {
  localStorage.setItem("loopforge.lang", "en");
  vi.stubGlobal("fetch", vi.fn(async (path) => ({
    ok: true, status: 200,
    json: async () => path.endsWith("/diff") ? {} : { available: false, ...(path.includes("r2") ? { reason: "外部原因" } : {}) },
  })));
  try {
    const { result, rerender } = renderHook(({ id }) => useWorkspaceChanges(id), { initialProps: { id: "r1" } });
    await waitFor(() => expect(result.current.status).toBe("unavailable"));
    expect(result.current.reason).toBe("Workspace unavailable");
    rerender({ id: "r2" });
    await waitFor(() => expect(result.current.reason).toBe("外部原因"));
  } finally {
    localStorage.removeItem("loopforge.lang");
  }
});

test("a hidden tab stops polling so the workspace can still go idle", async () => {
  let hidden = false;
  Object.defineProperty(document, "hidden", {
    configurable: true,
    get: () => hidden,
  });
  const fetchMock = vi.fn(async (path) => ({
    ok: true,
    status: 200,
    json: async () =>
      path.endsWith("/diff") ? { diff: "" } : { available: true, changes: [] },
  }));
  vi.stubGlobal("fetch", fetchMock);

  renderHook(() => useWorkspaceChanges("r1", { active: true, interval: 20 }));
  await waitFor(() =>
    expect(fetchMock.mock.calls.length).toBeGreaterThanOrEqual(4),
  );

  hidden = true;
  await sleep(40);
  const settled = fetchMock.mock.calls.length;
  await sleep(150);
  expect(fetchMock.mock.calls.length).toBe(settled);

  hidden = false;
  await waitFor(() =>
    expect(fetchMock.mock.calls.length).toBeGreaterThan(settled),
  );
});
