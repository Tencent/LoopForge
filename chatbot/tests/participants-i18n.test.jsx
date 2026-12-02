import React from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, test } from "vitest";
import Participants, { authorFor } from "../src/Participants.jsx";

afterEach(() => {
  cleanup();
  window.localStorage.clear();
});

describe("participant labels", () => {
  test("translates generated labels and keeps user names intact", () => {
    window.localStorage.setItem("loopforge.lang", "en");
    const session = { id: "s", shared: true, participants: [{ id: 1, name: "张三" }], unknownParticipants: true };
    render(<Participants session={session} users={[]} />);
    expect(screen.getByText("张三")).toBeTruthy();
    expect(screen.getByText("1 person has spoken; some past speakers were not recorded")).toBeTruthy();
    expect(screen.getByText("Some older messages have no recorded speaker.")).toBeTruthy();
    expect(authorFor({ authorId: 7 }, session).name).toBe("User 7");
    expect(authorFor({}, session).name).toBe("Past speaker not recorded");
  });

  test("retains Chinese labels by default", () => {
    expect(authorFor({ authorId: 7 }, { shared: true }).name).toBe("用户 7");
  });
});
