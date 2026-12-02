// The enclosing platform and the chat iframe share an origin and language
// preference. The platform reloads when the user changes languages.
export function language() {
  try {
    return window.localStorage.getItem("loopforge.lang") === "en" ? "en" : "zh";
  } catch {
    return "zh";
  }
}

export function t(zh, en) {
  return language() === "en" ? en : zh;
}
