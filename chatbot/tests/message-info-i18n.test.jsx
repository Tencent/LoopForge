import React from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, test } from "vitest";
import MessageInfo from "../src/MessageInfo.jsx";
import { formatElapsed } from "../src/api.js";
import { messageInfo } from "../src/message-info.js";

afterEach(() => {
  cleanup();
  window.localStorage.clear();
});

describe("message statistics translations", () => {
  test("translates built-in labels and missing values but not names", () => {
    window.localStorage.setItem("loopforge.lang", "en");
    const result = messageInfo({ speakerName: "小明", usage: { inputTokens: 10 } });
    expect(result.rows.find((row) => row.key === "agent").value).toBe("小明");
    expect(result.rows.find((row) => row.key === "time")).toMatchObject({ label: "Time", value: "Not reported", missing: true });
    expect(result.tokens.map((part) => part.label)).toEqual(["Input", "Output", "Cache read", "Cache write"]);
    expect(formatElapsed(3661)).toBe("1 hour 1 minute 1 second");
    expect(formatElapsed(0)).toBe("less than 1 second");
    render(<MessageInfo message={{}} />);
    expect(screen.getByRole("button", { name: "Statistics" })).toBeTruthy();
  });

  test("retains Chinese formatting by default", () => {
    expect(formatElapsed(3661)).toBe("1小时1分钟1秒");
    expect(messageInfo().rows[0].value).toBe("未上报");
  });
});
