import React from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, test } from "vitest";
import IssueContext from "../src/IssueContext.jsx";

afterEach(() => {
  cleanup();
  window.localStorage.clear();
});

describe("requirement link labels", () => {
  test("shows an English label for the link action", () => {
    window.localStorage.setItem("loopforge.lang", "en");
    render(<IssueContext chat={{ projectId: "p" }} />);
    expect(screen.getByRole("button", { name: "Link requirement" })).toBeTruthy();
  });

  test("keeps the existing Chinese default", () => {
    render(<IssueContext chat={{ projectId: "p" }} />);
    expect(screen.getByRole("button", { name: "关联需求" })).toBeTruthy();
  });
});
