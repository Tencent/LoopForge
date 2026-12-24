import {
  ECHARTS_THEME_DARK,
  ECHARTS_THEME_LIGHT,
  buildEChartsTheme,
} from "./echarts-option.js";

// Reuse the ECharts 6.1.0 build already vendored for the stats page. Loading it
// from the same origin keeps the app CSP (script-src 'self') unchanged and
// avoids bundling a second copy into the chat bundle.
export const ECHARTS_VERSION = "6.1.0";
export const ECHARTS_SRC = `/vendor/echarts/echarts.min.js?v=${ECHARTS_VERSION}`;

let loadPromise = null;
const themedLibraries = new WeakSet();

export function getLoadedECharts() {
  const library = globalThis.echarts;
  return library && typeof library.init === "function" ? library : null;
}

function registerThemes(echarts) {
  if (!echarts || typeof echarts.registerTheme !== "function") return;
  if (themedLibraries.has(echarts)) return;
  themedLibraries.add(echarts);
  echarts.registerTheme(ECHARTS_THEME_LIGHT, buildEChartsTheme(false));
  echarts.registerTheme(ECHARTS_THEME_DARK, buildEChartsTheme(true));
}

export function loadECharts() {
  const loaded = getLoadedECharts();
  if (loaded) {
    registerThemes(loaded);
    return Promise.resolve(loaded);
  }
  if (loadPromise) return loadPromise;
  loadPromise = new Promise((resolve, reject) => {
    const doc = globalThis.document;
    if (!doc?.head) {
      loadPromise = null;
      reject(new Error("ECharts needs a browser document"));
      return;
    }
    const script = doc.createElement("script");
    script.src = ECHARTS_SRC;
    script.async = true;
    script.dataset.echartsRuntime = "1";
    const cleanup = () => {
      script.onload = null;
      script.onerror = null;
      script.remove?.();
    };
    script.onload = () => {
      cleanup();
      const echarts = getLoadedECharts();
      if (!echarts) {
        loadPromise = null;
        reject(new Error("ECharts runtime did not load"));
        return;
      }
      registerThemes(echarts);
      loadPromise = null;
      resolve(echarts);
    };
    script.onerror = () => {
      cleanup();
      loadPromise = null;
      reject(new Error("Failed to load ECharts"));
    };
    doc.head.appendChild(script);
  }).catch((error) => {
    loadPromise = null;
    throw error;
  });
  return loadPromise;
}
