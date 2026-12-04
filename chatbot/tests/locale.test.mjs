import { test } from "vitest";
import assert from "node:assert/strict";
import { chatLocale, chatT, artifactSourceLabel, chatServerErrorText, chatDateTime } from "../src/locale.js";

test("chat selects explicit VI/EN/ZH translations and preserves untranslated source text", () => {
  const previous = localStorage.getItem("loopforge.lang");
  try {
    localStorage.setItem("loopforge.lang", "vi");
    assert.equal(chatLocale(), "vi");
    assert.equal(chatT("发送", "Gửi", "Send"), "Gửi");
    assert.equal(artifactSourceLabel("已发布"), "Đã phát hành");
    assert.equal(artifactSourceLabel("AI 已拒绝"), "AI đã từ chối");
    assert.equal(chatServerErrorText("模型 ID 无效"), "ID mô hình không hợp lệ.");
    localStorage.setItem("loopforge.lang", "en");
    assert.equal(chatLocale(), "en");
    assert.equal(chatT("发送", "Gửi"), "发送");
    assert.equal(chatT("发送", "Gửi", "Send"), "Send");
    assert.equal(artifactSourceLabel("已发布"), "Published");
    assert.equal(artifactSourceLabel("AI 已拒绝"), "AI rejected");
    assert.equal(artifactSourceLabel("自定义产物"), "自定义产物");
    assert.equal(chatServerErrorText("模型 ID 无效"), "Invalid model ID.");
    assert.equal(chatServerErrorText("自定义模型"), "自定义模型");
    assert.equal(chatDateTime("2026-11-24T00:00:00Z"), new Date("2026-11-24T00:00:00Z").toLocaleString("en-US", { hour12: false }));
    localStorage.removeItem("loopforge.lang");
    assert.equal(chatLocale(), "vi", "a first-time visitor defaults to Vietnamese");
    assert.equal(chatT("发送", "Gửi", "Send"), "Gửi");
    assert.equal(artifactSourceLabel("已发布"), "Đã phát hành");
    assert.equal(chatServerErrorText("模型 ID 无效"), "ID mô hình không hợp lệ.");
    localStorage.setItem("loopforge.lang", "invalid");
    assert.equal(chatLocale(), "vi", "invalid stored language must default to Vietnamese");
    localStorage.setItem("loopforge.lang", "zh");
    assert.equal(chatLocale(), "zh", "an explicit Chinese preference is preserved");
    assert.equal(chatT("发送", "Gửi", "Send"), "发送");
    assert.equal(artifactSourceLabel("已发布"), "已发布");
    assert.equal(artifactSourceLabel("AI 已拒绝"), "AI 已拒绝");
    assert.equal(chatServerErrorText("模型 ID 无效"), "模型 ID 无效");
  } finally {
    if (previous === null) localStorage.removeItem("loopforge.lang");
    else localStorage.setItem("loopforge.lang", previous);
  }
});

test("chat falls back to an explicit platform cookie when localStorage has no language", () => {
  const previous = localStorage.getItem("loopforge.lang");
  const cookie = document.cookie.match(/(?:^|;\s*)loopforge_lang=([^;]*)/)?.[1];
  try {
    localStorage.removeItem("loopforge.lang");
    document.cookie = "loopforge_lang=zh; Path=/";
    assert.equal(chatLocale(), "zh", "chat must match the parent platform cookie");
    assert.equal(chatT("发送", "Gửi", "Send"), "发送");
    assert.equal(localStorage.getItem("loopforge.lang"), null, "reading the cookie must not persist a preference");
  } finally {
    if (previous === null) localStorage.removeItem("loopforge.lang");
    else localStorage.setItem("loopforge.lang", previous);
    document.cookie = cookie === undefined ? "loopforge_lang=; Max-Age=0; Path=/" : `loopforge_lang=${cookie}; Path=/`;
  }
});

test("chat prefers valid localStorage over cookie, and falls back for invalid saved values", () => {
  const previous = localStorage.getItem("loopforge.lang");
  const cookie = document.cookie.match(/(?:^|;\s*)loopforge_lang=([^;]*)/)?.[1];
  try {
    document.cookie = "loopforge_lang=zh; Path=/";
    localStorage.setItem("loopforge.lang", "en");
    assert.equal(chatLocale(), "en");
    assert.equal(chatT("发送", "Gửi", "Send"), "Send");
    assert.match(document.cookie, /(?:^|;\s*)loopforge_lang=zh(?:;|$)/, "reading must not change the cookie");
    localStorage.setItem("loopforge.lang", "invalid");
    assert.equal(chatLocale(), "zh", "invalid storage must not override a valid cookie");
  } finally {
    if (previous === null) localStorage.removeItem("loopforge.lang");
    else localStorage.setItem("loopforge.lang", previous);
    document.cookie = cookie === undefined ? "loopforge_lang=; Max-Age=0; Path=/" : `loopforge_lang=${cookie}; Path=/`;
  }
});

test("chat rejects invalid cookie and defaults to Vietnamese when no valid preference exists", () => {
  const previous = localStorage.getItem("loopforge.lang");
  const cookie = document.cookie.match(/(?:^|;\s*)loopforge_lang=([^;]*)/)?.[1];
  try {
    localStorage.removeItem("loopforge.lang");
    document.cookie = "loopforge_lang=invalid; Path=/";
    assert.equal(chatLocale(), "vi");
    assert.equal(chatT("发送", "Gửi", "Send"), "Gửi");
  } finally {
    if (previous === null) localStorage.removeItem("loopforge.lang");
    else localStorage.setItem("loopforge.lang", previous);
    document.cookie = cookie === undefined ? "loopforge_lang=; Max-Age=0; Path=/" : `loopforge_lang=${cookie}; Path=/`;
  }
});

test("chat survives restricted localStorage and cookie access independently", () => {
  const previous = localStorage.getItem("loopforge.lang");
  const cookie = document.cookie.match(/(?:^|;\s*)loopforge_lang=([^;]*)/)?.[1];
  const storageDescriptor = Object.getOwnPropertyDescriptor(window, "localStorage");
  const cookieDescriptor = Object.getOwnPropertyDescriptor(document, "cookie");
  try {
    document.cookie = "loopforge_lang=en; Path=/";
    Object.defineProperty(window, "localStorage", {
      configurable: true, get() { throw new DOMException("Storage denied", "SecurityError"); },
    });
    assert.equal(chatLocale(), "en", "blocked storage should still allow a valid cookie");
    Object.defineProperty(window, "localStorage", storageDescriptor);
    localStorage.setItem("loopforge.lang", "zh");
    Object.defineProperty(document, "cookie", {
      configurable: true, get() { throw new DOMException("Cookie denied", "SecurityError"); },
    });
    assert.equal(chatLocale(), "zh", "blocked cookie access should still allow localStorage");
  } finally {
    Object.defineProperty(window, "localStorage", storageDescriptor);
    if (cookieDescriptor) Object.defineProperty(document, "cookie", cookieDescriptor);
    else Reflect.deleteProperty(document, "cookie");
    if (previous === null) localStorage.removeItem("loopforge.lang");
    else localStorage.setItem("loopforge.lang", previous);
    document.cookie = cookie === undefined ? "loopforge_lang=; Max-Age=0; Path=/" : `loopforge_lang=${cookie}; Path=/`;
  }
});

test("chat reads the platform language cookie after an unrelated cookie", () => {
  const previous = localStorage.getItem("loopforge.lang");
  const descriptor = Object.getOwnPropertyDescriptor(document, "cookie");
  try {
    localStorage.removeItem("loopforge.lang");
    Object.defineProperty(document, "cookie", {
      configurable: true, get() { return "session=fixture; loopforge_lang=zh"; },
    });
    assert.equal(chatLocale(), "zh", "semicolon-separated cookie fallback must match boot.js");
  } finally {
    if (descriptor) Object.defineProperty(document, "cookie", descriptor);
    else Reflect.deleteProperty(document, "cookie");
    if (previous === null) localStorage.removeItem("loopforge.lang");
    else localStorage.setItem("loopforge.lang", previous);
  }
});
