import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach, beforeEach } from "vitest";

if (typeof window !== "undefined") {
  // Legacy snapshots import modules that call chatT at module evaluation time.
  // Model an explicit, persisted Chinese preference before those imports run.
  if (window.localStorage?.getItem("loopforge.lang") == null) {
    window.localStorage?.setItem("loopforge.lang", "zh");
  }
  Object.defineProperty(window, "matchMedia", {
    configurable: true,
    value: (query) => ({
      matches: false,
      media: query,
      onchange: null,
      addEventListener() {},
      removeEventListener() {},
      addListener() {},
      removeListener() {},
      dispatchEvent() {
        return true;
      },
    }),
  });
  globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
  globalThis.IntersectionObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
  globalThis.requestAnimationFrame ??= (callback) =>
    setTimeout(() => callback(performance.now()), 0);
  globalThis.cancelAnimationFrame ??= clearTimeout;
  // Vitest 4 exposes Node's native Blob URL store, which returns a
  // non-deterministic blob:nodedata URL. Tests assert a stable object URL.
  URL.createObjectURL = () => "blob:test";
  URL.revokeObjectURL = () => {};
  Element.prototype.animate ??= () => ({
    cancel() {},
    finish() {},
    addEventListener() {},
  });
}

const activeTimers = new Set();
const nativeSetTimeout = globalThis.setTimeout.bind(globalThis);
const nativeClearTimeout = globalThis.clearTimeout.bind(globalThis);
if (typeof window !== "undefined") {
  globalThis.setTimeout = window.setTimeout = (fn, ms, ...args) => {
    const id = nativeSetTimeout((...a) => {
      activeTimers.delete(id);
      if (typeof document !== "undefined" && typeof Element !== "undefined") {
        fn(...a);
      }
    }, ms, ...args);
    activeTimers.add(id);
    return id;
  };
  globalThis.clearTimeout = window.clearTimeout = (id) => {
    activeTimers.delete(id);
    return nativeClearTimeout(id);
  };
  const nativeAnchorClick = HTMLAnchorElement.prototype.click;
  HTMLAnchorElement.prototype.click = function (...args) {
    if (!this.isConnected || !this.getAttribute("href")?.startsWith("#")) {
      return;
    }
    return nativeAnchorClick.apply(this, args);
  };
  document.addEventListener(
    "click",
    (event) => {
      const anchor = event.target?.closest?.("a[href]");
      if (anchor && !anchor.getAttribute("href")?.startsWith("#")) {
        event.preventDefault();
      }
    },
    true,
  );
}

// Existing Chinese UI snapshots deliberately model a returning user who chose
// Chinese. Fresh/no-storage Vietnamese defaults are tested independently.
beforeEach(() => {
  if (typeof localStorage !== "undefined" && localStorage.getItem("loopforge.lang") === null) {
    localStorage.setItem("loopforge.lang", "zh");
  }
});

afterEach(() => {
  for (const id of activeTimers) nativeClearTimeout(id);
  activeTimers.clear();
  cleanup();
  if (typeof localStorage !== "undefined") localStorage.clear();
  if (typeof sessionStorage !== "undefined") sessionStorage.clear();
});
