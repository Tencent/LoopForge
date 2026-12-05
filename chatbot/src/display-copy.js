// English mode rewrites text in the DOM, but a textarea value is left as typed.
// Starter prompts are that value, so translate them before they are filled in.
// Text that joins a typed name with product copy is built the same way, so the
// name can be excluded from the DOM pass.
export function displayCopy(text) {
  if (typeof window.lfTranslate !== "function" || !text) return text;
  return String(text).split("\n").map((line) => window.lfTranslate(line)).join("\n");
}

export function displayProjectName(id, name) {
  return id === "welcome" && name === "LoopForge 体验项目" ? displayCopy(name) : name;
}
