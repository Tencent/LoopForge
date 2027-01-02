import { afterEach, describe, expect, test, vi } from "vitest";
import {
  ECHARTS_SRC,
  ECHARTS_VERSION,
  loadECharts,
} from "../src/echarts-runtime.js";

describe("chat ECharts runtime loader", () => {
  afterEach(() => {
    delete globalThis.echarts;
    vi.restoreAllMocks();
  });

  test("loads the vendored same-origin build once and registers LoopForge themes", async () => {
    const scripts = [];
    const originalCreate = document.createElement.bind(document);
    const library = { init: vi.fn(), registerTheme: vi.fn() };
    vi.spyOn(document, "createElement").mockImplementation((tag) => {
      const element = originalCreate(tag);
      if (tag === "script") {
        scripts.push(element);
        queueMicrotask(() => {
          globalThis.echarts = library;
          element.onload?.();
        });
      }
      return element;
    });

    const first = loadECharts();
    const second = loadECharts();
    expect(second).toBe(first);
    const loaded = await first;
    expect(loaded).toBe(library);
    expect(scripts).toHaveLength(1);
    expect(scripts[0].getAttribute("src")).toBe(ECHARTS_SRC);
    expect(ECHARTS_SRC).toContain(`/vendor/echarts/echarts.min.js?v=${ECHARTS_VERSION}`);
    expect(library.registerTheme).toHaveBeenCalledWith(
      "loopforge-light",
      expect.objectContaining({ backgroundColor: "transparent" }),
    );
    expect(library.registerTheme).toHaveBeenCalledWith(
      "loopforge-dark",
      expect.objectContaining({ backgroundColor: "transparent" }),
    );
  });

  test("uses an already loaded global without injecting a script", async () => {
    const library = { init: vi.fn(), registerTheme: vi.fn() };
    globalThis.echarts = library;
    const createSpy = vi.spyOn(document, "createElement");
    await expect(loadECharts()).resolves.toBe(library);
    expect(createSpy).not.toHaveBeenCalled();
    expect(library.registerTheme).toHaveBeenCalledTimes(2);
  });

  test("clears a failed load so a later attempt can retry", async () => {
    const scripts = [];
    const originalCreate = document.createElement.bind(document);
    let shouldFail = true;
    vi.spyOn(document, "createElement").mockImplementation((tag) => {
      const element = originalCreate(tag);
      if (tag === "script") {
        scripts.push(element);
        queueMicrotask(() => {
          if (shouldFail) {
            element.onerror?.();
            return;
          }
          globalThis.echarts = { init: vi.fn(), registerTheme: vi.fn() };
          element.onload?.();
        });
      }
      return element;
    });

    await expect(loadECharts()).rejects.toThrow("Failed to load ECharts");
    expect(scripts).toHaveLength(1);
    shouldFail = false;
    await expect(loadECharts()).resolves.toMatchObject({ init: expect.any(Function) });
    expect(scripts).toHaveLength(2);
  });
});
