import { afterEach, describe, expect, test, vi } from "vitest";
import { language, t } from "../src/i18n.js";

describe("chat language preference", () => {
  afterEach(() => {
    window.localStorage.clear();
    vi.restoreAllMocks();
  });

  test("defaults to Chinese and follows the platform's English preference", () => {
    expect(language()).toBe("zh");
    expect(t("中文", "English")).toBe("中文");
    window.localStorage.setItem("loopforge.lang", "en");
    expect(language()).toBe("en");
    expect(t("中文", "English")).toBe("English");
  });

  test("falls back to Chinese when storage is unavailable", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => { throw new Error("blocked"); });
    expect(language()).toBe("zh");
  });
});
