import { expect, test } from "vitest";
import { nativeOnlyCloud } from "../src/execution-target";
import { conversationSandboxOptions } from "../src/SandboxPicker";

const pool = { configured: true, online: 2, nativeOnly: true };
const project = { id: "one" };
const profiles = [
  { id: "d", projectId: "one", driver: "docker" },
  { id: "n", projectId: "one", driver: "native" },
  { id: "l", projectId: "one", driver: "bwrap" },
  { id: "m", projectId: "one", driver: "seatbelt" },
  { id: "other", projectId: "two", driver: "native" },
];

test("only offers Linux profiles on a managed pool without deleting a saved Docker choice", () => {
  const opts = conversationSandboxOptions(
    profiles,
    project,
    "d",
    nativeOnlyCloud({ cloudPool: pool }),
  );
  expect(opts.filter((o) => !o.disabled).map((o) => o.value)).toEqual([
    "",
    "n",
    "l",
  ]);
  expect(opts.find((o) => o.value === "d")?.disabled).toBe(true);
  expect(
    conversationSandboxOptions(profiles, project, "d", false)[1].value,
  ).toBe("d");
});

test("a personal computer and a bound conversation ignore the current pool default", () => {
  expect(nativeOnlyCloud({ defaultRunnerId: "desktop", cloudPool: pool })).toBe(
    false,
  );
  const session = {
    executionTargetLocked: true,
    executionTarget: { pool: "runner", runnerId: "mac" },
  };
  expect(nativeOnlyCloud({ session, cloudPool: pool })).toBe(false);
  expect(
    nativeOnlyCloud({
      session: {
        ...session,
        executionTarget: { pool: "cloud", runnerId: "runner-osb-test" },
      },
    }),
  ).toBe(true);
});
