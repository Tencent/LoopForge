// @vitest-environment node
import { readFileSync } from "node:fs";
import { format } from "prettier";
import { test } from "vitest";

test("the chat home stylesheet parses through its dark and mobile rules", async () => {
  const css = readFileSync(new URL("../src/home.css", import.meta.url), "utf8");
  await format(css, { parser: "css" });
});
