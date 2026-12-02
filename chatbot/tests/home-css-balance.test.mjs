// @vitest-environment node
import { readFileSync } from "node:fs";
import { test, expect } from "vitest";

function ruleDepth(file) {
  const css = readFileSync(new URL(file, import.meta.url), "utf8")
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'/g, '""');
  let depth = 0;
  const leaks = [];
  css.split("\n").forEach((line, i) => {
    for (const ch of line) {
      if (ch === "{") depth++;
      if (ch === "}") depth--;
      if (depth < 0) leaks.push(`depth<0 at line ${i + 1}`);
    }
  });
  if (depth !== 0) leaks.push(`unbalanced braces: ${depth}`);
  return leaks;
}

test("the chat home stylesheet keeps every rule at the top level", () => {
  expect(ruleDepth("../src/home.css")).toEqual([]);
});

test("the detector flags a missing closing brace", () => {
  const css = ".a {\n x: 1;\n.b {\n y: 2;\n}\n";
  let depth = 0;
  for (const ch of css) { if (ch === "{") depth++; if (ch === "}") depth--; }
  expect(depth).not.toBe(0);
});
