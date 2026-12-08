import zhViMap from "./zh-vi-map.js";
import { chatLocale } from "./locale.js";

// The shell sets the language before loading the chat app and reloads on a
// language change. Compose phrases with counts and names in that language.
export function currentChatLanguage() {
  const docLang = globalThis.document?.documentElement?.dataset?.lang;
  if (docLang === "en" || docLang === "zh" || docLang === "vi") return docLang;
  if (globalThis.document) return chatLocale();
  return "zh";
}

export function isEnglishUI() {
  return currentChatLanguage() === "en";
}

export function isVietnameseUI() {
  return currentChatLanguage() === "vi";
}

export function translateVietnameseCopy(text) {
  if (!text) return text;
  const s = String(text);
  if (Object.prototype.hasOwnProperty.call(zhViMap, s)) return zhViMap[s];
  if (typeof globalThis.window?.lfTranslate === "function") {
    const out = globalThis.window.lfTranslate(s);
    if (out && out !== s) return out;
  }
  return s;
}

export function uiText(chinese, english, vietnamese) {
  const lang = currentChatLanguage();
  if (lang === "en") return english ?? chinese;
  if (lang === "vi") return vietnamese ?? translateVietnameseCopy(chinese);
  return chinese;
}

// English/Vietnamese modes rewrite text in the DOM, but a textarea value is left as typed.
// Starter prompts are that value, so translate them before they are filled in.
// Text that joins a typed name with product copy is built the same way, so the
// name can be excluded from the DOM pass.
export function displayCopy(text) {
  if (!text) return text;
  if (isVietnameseUI()) {
    return String(text).split("\n").map((line) => translateVietnameseCopy(line)).join("\n");
  }
  if (typeof globalThis.window?.lfTranslate !== "function") return text;
  return String(text).split("\n").map((line) => window.lfTranslate(line)).join("\n");
}

export function displayProjectName(id, name) {
  return id === "welcome" && name === "LoopForge 体验项目" ? displayCopy(name) : name;
}
