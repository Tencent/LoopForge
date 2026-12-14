import React, { useCallback, useEffect, useRef, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import { api } from "./api";
import { uiText } from "./display-copy.js";
import { devServerAddress, devServerLabel, devServerOrigin, devServerTarget, devServerURL } from "./agent-browser-links.js";
import { elementLabel, elementReference, inspectionReference } from "./element-context.js";
import "./agent-browser.css";

const modifiers = (e) =>
  (e.altKey ? 1 : 0) | (e.ctrlKey ? 2 : 0) | (e.metaKey ? 4 : 0) | (e.shiftKey ? 8 : 0);
const keyText = { Enter: "\r", Tab: "\t" };
const buttonName = (b) => (b === 1 ? "middle" : b === 2 ? "right" : "left");
const deniedError = "无权操作";
const startingLabel = () => uiText("正在启动 Agent 浏览器…", "Starting Agent Browser…");

// AgentBrowser is the side panel's 浏览器 tab. Dev server addresses
// (http://localhost:PORT) and workspace files (file:///workspace/…) open
// natively: the platform serves them and the user's own browser renders the
// page. Everything else shows the Agent's
// browser on the execution machine as a live screencast.
// onAddElement, when given, lets the user pick an element of a native page
// and add it to the composer as context for the Agent.
export default function AgentBrowser({ runId, request = null, onRequestHandled = () => {}, onAddElement = null }) {
  // Decided before the first render, so a native page never starts a screencast.
  const [native, setNative] = useState(() => {
    const target = request?.url ? devServerTarget(request.url) : null;
    return target ? { ...target, key: request.id } : null;
  });
  const [forward, setForward] = useState(null);
  useEffect(() => {
    if (!request?.url) return;
    const target = devServerTarget(request.url);
    if (target) {
      setNative({ ...target, key: request.id });
      onRequestHandled(request.id);
      return;
    }
    setNative(null);
    setForward(request);
  }, [request?.id, request?.url]);
  const forwarded = useCallback(
    (id) => {
      setForward((current) => (current?.id === id ? null : current));
      onRequestHandled(id);
    },
    [onRequestHandled],
  );
  if (native)
    return (
      <DevServerFrame
        key={`${native.port}:${native.key}`}
        runId={runId}
        port={native.port}
        path={native.path}
        onOpen={(url) => {
          const target = devServerTarget(url);
          if (target) setNative({ ...target, key: `${Date.now()}` });
          else {
            setNative(null);
            setForward({ id: `${Date.now()}-${Math.random()}`, url });
          }
        }}
        onScreencast={() => setNative(null)}
        onAddElement={onAddElement}
      />
    );
  return (
    <ScreencastBrowser
      runId={runId}
      request={forward}
      onRequestHandled={forwarded}
      onNative={(target) => setNative({ ...target, key: `${Date.now()}` })}
      onAddElement={onAddElement}
    />
  );
}

// DevServerFrame renders a dev server or a file of the workspace in an iframe
// served by the platform under /devpreview/: native input, scrolling and
// devtools.
function DevServerFrame({ runId, port, path, onOpen, onScreencast, onAddElement = null }) {
  const frameRef = useRef(null);
  const addressRef = useRef(null);
  const [address, setAddress] = useState(`${devServerOrigin(port)}${path}`);
  const [src] = useState(() => devServerURL(runId, port, path));
  const [loading, setLoading] = useState(true);
  const [loads, setLoads] = useState(0);
  const pick = useElementPicker(frameRef, loads);
  const targetLabel = port === "file" ? uiText("工作区文件", "Workspace file") : devServerLabel(port);
  const current = () => {
    try {
      return frameRef.current?.contentWindow?.location || null;
    } catch {
      return null;
    }
  };
  // Client-side routing changes the address without a load event.
  useEffect(() => {
    const timer = setInterval(() => {
      const location = current();
      if (!location || location.href === "about:blank" || document.activeElement === addressRef.current) return;
      setAddress(devServerAddress(runId, port, location));
    }, 800);
    return () => clearInterval(timer);
  }, [runId, port]);
  const history = (step) => {
    try {
      frameRef.current?.contentWindow?.history.go(step);
    } catch {
      /* cross-origin page: ignore */
    }
  };
  const reload = () => {
    setLoading(true);
    try {
      frameRef.current.contentWindow.location.reload();
    } catch {
      frameRef.current.src = src;
    }
  };
  const openWindow = () => {
    const location = current();
    const href = location && location.href !== "about:blank" ? location.href : src;
    window.open(href, "_blank", "noopener");
  };
  const button = (icon, label, onClick, extra = "") => (
    <button type="button" className={`agent-browser-btn${extra}`} title={label} aria-label={label} onClick={onClick}>
      <HarnessIcon name={icon} size={15} />
    </button>
  );
  return (
    <div className="agent-browser is-native">
      <div className="agent-browser-bar">
        {button("arrow-left", uiText("后退", "Back"), () => history(-1))}
        {button("arrow-right", uiText("前进", "Forward"), () => history(1))}
        {button("refresh", "刷新", reload)}
        <form
          className="agent-browser-address"
          onSubmit={(event) => {
            event.preventDefault();
            const target = address.trim();
            if (!target) return;
            const next = devServerTarget(/^[a-z][a-z0-9+.-]*:/i.test(target) ? target : `http://${target}`);
            if (next && next.port === port) {
              setLoading(true);
              frameRef.current.src = devServerURL(runId, port, next.path);
              addressRef.current?.blur();
            } else onOpen(target);
          }}
        >
          <HarnessIcon name="globe" size={13} />
          <input
            ref={addressRef}
            type="text"
            spellCheck={false}
            aria-label={uiText("网址", "Address")}
            value={address}
            onChange={(event) => setAddress(event.target.value)}
          />
          {onAddElement ? <AnnotateButton picking={pick.picking} onClick={pick.toggle} /> : null}
        </form>
        {button("preview-expand", "在新窗口打开", openWindow)}
        {button("monitor", "切换到 Agent 浏览器画面", onScreencast)}
      </div>
      <div className="agent-browser-stage agent-browser-native">
        <iframe
          ref={frameRef}
          className="agent-browser-frame"
          title={port === "file" ? targetLabel : uiText(`开发服务器 localhost:${port}`, `Development server localhost:${port}`)}
          src={src}
          onLoad={() => {
            setLoading(false);
            setLoads((n) => n + 1);
            const location = current();
            if (location && document.activeElement !== addressRef.current)
              setAddress(devServerAddress(runId, port, location));
          }}
        />
        {loading ? (
          <div className="agent-browser-overlay agent-browser-loading" data-tone="idle">
            <span>{uiText(`正在打开 ${targetLabel}…`, `Opening ${targetLabel}…`)}</span>
          </div>
        ) : null}
        <ElementPickLayer
          pick={pick}
          frameRef={frameRef}
          onAdd={(el) => {
            const location = current();
            onAddElement?.(elementReference(el, location ? devServerAddress(runId, port, location) : address));
            pick.clear();
          }}
        />
      </div>
      <div className="agent-browser-foot">
        <span>{uiText("原生预览", "Browser preview")} · {port === "file" ? targetLabel : uiText(`端口 ${port}`, `Port ${port}`)}</span>
        <small role="status">
          {port === "file"
            ? "页面在你的浏览器里直接渲染；文件改动后点刷新"
            : "页面在你的浏览器里直接渲染；暂不支持热更新，代码改动后点刷新"}
        </small>
      </div>
    </div>
  );
}

// useElementPicker drives element selection inside a same-origin preview
// frame: hovering outlines the element under the pointer, a click selects
// it without reaching the page. The page's own DOM is left alone apart from a
// temporary crosshair cursor; outlines are drawn above the frame.
function useElementPicker(frameRef, loads) {
  const [picking, setPicking] = useState(false);
  const [hover, setHover] = useState(null);
  const [picked, setPicked] = useState(null);
  const [error, setError] = useState("");
  const [, setTick] = useState(0);
  const hovered = useRef(null);
  const frameDocument = () => {
    try {
      return frameRef.current?.contentDocument || null;
    } catch {
      return null;
    }
  };
  // Selection and outline follow the page while it scrolls or resizes.
  useEffect(() => {
    if (!picked && !picking) return undefined;
    const doc = frameDocument();
    const win = doc?.defaultView;
    if (!win) return undefined;
    const refresh = () => setTick((n) => n + 1);
    win.addEventListener("scroll", refresh, true);
    win.addEventListener("resize", refresh);
    return () => {
      win.removeEventListener("scroll", refresh, true);
      win.removeEventListener("resize", refresh);
    };
  }, [picked, picking, loads]);
  useEffect(() => {
    if (!picking) return undefined;
    const doc = frameDocument();
    if (!doc?.documentElement) {
      setError("当前页面不支持标记元素");
      setPicking(false);
      return undefined;
    }
    setError("");
    const cursor = doc.createElement("style");
    cursor.setAttribute("data-af-pick", "");
    cursor.textContent = "*{cursor:crosshair!important}";
    (doc.head || doc.documentElement).appendChild(cursor);
    const target = (event) => {
      const el = event.target;
      return el && el.nodeType === 1 && el !== doc.documentElement ? el : null;
    };
    const move = (event) => {
      const el = target(event);
      if (el === hovered.current) return;
      hovered.current = el;
      setHover(el ? { el } : null);
    };
    const block = (event) => {
      event.preventDefault();
      event.stopPropagation();
      event.stopImmediatePropagation?.();
    };
    const click = (event) => {
      block(event);
      const el = target(event);
      if (!el) return;
      setPicked({ el });
      setPicking(false);
    };
    const key = (event) => {
      if (event.key !== "Escape") return;
      block(event);
      setPicking(false);
    };
    const leave = () => {
      hovered.current = null;
      setHover(null);
    };
    const blocked = ["mousedown", "mouseup", "pointerdown", "pointerup", "dblclick", "contextmenu", "auxclick"];
    doc.addEventListener("mousemove", move, true);
    doc.addEventListener("click", click, true);
    doc.addEventListener("keydown", key, true);
    doc.documentElement.addEventListener("mouseleave", leave);
    blocked.forEach((name) => doc.addEventListener(name, block, true));
    return () => {
      doc.removeEventListener("mousemove", move, true);
      doc.removeEventListener("click", click, true);
      doc.removeEventListener("keydown", key, true);
      doc.documentElement.removeEventListener("mouseleave", leave);
      blocked.forEach((name) => doc.removeEventListener(name, block, true));
      cursor.remove();
      hovered.current = null;
      setHover(null);
    };
  }, [picking, loads]);
  // A navigation replaces the document the selection belonged to.
  useEffect(() => setPicked(null), [loads]);
  useEffect(() => {
    if (!picking && !picked) return undefined;
    const key = (event) => {
      if (event.key !== "Escape") return;
      setPicking(false);
      setPicked(null);
    };
    document.addEventListener("keydown", key);
    return () => document.removeEventListener("keydown", key);
  }, [picking, picked]);
  return {
    picking,
    hover,
    picked: picked?.el?.isConnected ? picked : null,
    error,
    toggle: () => {
      setPicked(null);
      setPicking((on) => !on);
    },
    repick: () => {
      setPicked(null);
      setPicking(true);
    },
    clear: () => setPicked(null),
  };
}

const outlineOf = (el, frame) => {
  const rect = el.getBoundingClientRect();
  return {
    left: frame.offsetLeft + rect.left,
    top: frame.offsetTop + rect.top,
    width: rect.width,
    height: rect.height,
  };
};

// AnnotateButton sits at the end of the address bar and turns element
// marking on and off.
function AnnotateButton({ picking, disabled = false, onClick }) {
  return (
    <button
      type="button"
      className={`agent-browser-annotate${picking ? " is-on" : ""}`}
      title={picking ? "退出标记（Esc）" : "在页面上标记元素，加入对话框"}
      aria-pressed={picking}
      disabled={disabled}
      onClick={onClick}
    >
      <HarnessIcon name="crosshair" size={14} />
      <span>标记元素</span>
    </button>
  );
}

// ElementPickLayer outlines elements of the native preview frame.
function ElementPickLayer({ pick, frameRef, onAdd }) {
  const frame = frameRef.current;
  const stage = frame?.parentElement;
  if (!frame || !stage) return null;
  const hover = pick.picking && pick.hover?.el?.isConnected ? pick.hover.el : null;
  const picked = pick.picked?.el || null;
  const box = (el) => (el ? { ...outlineOf(el, frame), label: elementLabel(el) } : null);
  return (
    <PickOverlay
      stage={stage}
      hover={box(hover)}
      picked={box(picked)}
      picking={pick.picking}
      error={pick.error}
      onAdd={() => onAdd(picked)}
      onRepick={pick.repick}
      onCancel={pick.clear}
    />
  );
}

// PickOverlay draws the hover outline and, once an element is picked, a
// popover that adds it to the composer. Boxes are in stage pixels.
function PickOverlay({ stage, hover, picked, picking, error, busy = false, onAdd, onRepick, onCancel }) {
  if (!stage) return null;
  const box = (o, className) => (
    <div className={className} style={{ left: o.left, top: o.top, width: o.width, height: o.height }} aria-hidden="true">
      <span
        className={`agent-browser-pick-tag${o.top < 22 ? " is-inside" : ""}${
          o.left + 260 > stage.clientWidth ? " is-end" : ""
        }`}
      >
        <span className="agent-browser-pick-label">{o.label}</span>
        <span className="agent-browser-pick-size">
          {Math.round(o.width)}×{Math.round(o.height)}
        </span>
      </span>
    </div>
  );
  let popover = null;
  if (picked) {
    const width = Math.min(280, stage.clientWidth - 16);
    const below = picked.top + picked.height + 8;
    const top = below + 92 <= stage.clientHeight ? below : Math.max(8, picked.top - 92 - 8);
    const left = Math.max(8, Math.min(picked.left, stage.clientWidth - width - 8));
    popover = (
      <div className="agent-browser-pick-popover" role="dialog" aria-label="选中的元素" style={{ top, left, width }}>
        <div className="agent-browser-pick-name">{picked.label}</div>
        <div className="agent-browser-pick-actions">
          <button type="button" className="agent-browser-pick-primary" disabled={busy} onClick={onAdd}>
            <HarnessIcon name="chat" size={14} />
            {busy ? "读取中…" : "加入对话框"}
          </button>
          <button type="button" className="agent-browser-pick-secondary" onClick={onRepick}>
            重新选择
          </button>
          <button type="button" className="agent-browser-pick-secondary" onClick={onCancel}>
            取消
          </button>
        </div>
      </div>
    );
  }
  return (
    <>
      {hover ? box(hover, "agent-browser-pick-outline") : null}
      {picked ? box(picked, "agent-browser-pick-outline is-picked") : null}
      {popover}
      {picking ? (
        <div className="agent-browser-pick-hint" role="status">
          点击要标记的元素，Esc 退出
        </div>
      ) : null}
      {error ? (
        <div className="agent-browser-pick-hint" role="alert">
          {error}
        </div>
      ) : null}
    </>
  );
}

// useScreencastPicker selects elements on the Agent browser screencast. The
// page is inspected over CDP (operation "inspect"): hovering asks for the
// element under the pointer, one request at a time with only the latest point
// kept; a click asks again with the full description the composer sends.
function useScreencastPicker(runId, stageRef, screenRef) {
  const [picking, setPicking] = useState(false);
  const [hover, setHover] = useState(null);
  const [picked, setPicked] = useState(null);
  const [inspection, setInspection] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const generation = useRef(0);
  const inflight = useRef(false);
  const pending = useRef(null);

  const inspect = useCallback(
    async (point, detail) => {
      const state = await api(`/api/runs/${encodeURIComponent(runId)}/browser`, {
        method: "POST",
        body: JSON.stringify({ operation: "inspect", point, detail }),
      });
      return state?.inspect || null;
    },
    [runId],
  );
  // box maps an inspection (page CSS px) onto the stage.
  const box = useCallback(
    (found) => {
      const stage = stageRef.current, screen = screenRef.current;
      if (!found?.rect || !found.viewport?.width || !stage || !screen) return null;
      const s = stage.getBoundingClientRect(), img = screen.getBoundingClientRect();
      const scale = img.width / found.viewport.width;
      return {
        left: img.left - s.left + (found.rect.x || 0) * scale,
        top: img.top - s.top + (found.rect.y || 0) * scale,
        width: found.rect.width * scale,
        height: found.rect.height * scale,
        label: found.label || "",
      };
    },
    [stageRef, screenRef],
  );
  const pointOf = (e) => {
    const rect = screenRef.current?.getBoundingClientRect();
    if (!rect?.width || !rect.height) return null;
    const x = (e.clientX - rect.left) / rect.width, y = (e.clientY - rect.top) / rect.height;
    return x < 0 || y < 0 || x > 1 || y > 1 ? null : { x, y };
  };
  const pump = useCallback(async () => {
    if (inflight.current || !pending.current) return;
    const { point, gen } = pending.current;
    pending.current = null;
    inflight.current = true;
    try {
      const found = await inspect(point, false);
      if (gen === generation.current) setHover(box(found));
    } catch (err) {
      if (gen === generation.current) setError(err.message || "无法检查页面元素");
    } finally {
      inflight.current = false;
      pump();
    }
  }, [inspect, box]);

  const clear = useCallback(() => {
    generation.current += 1;
    pending.current = null;
    setPicking(false);
    setHover(null);
    setPicked(null);
    setInspection(null);
    setBusy(false);
    setError("");
  }, []);
  const repick = useCallback(() => {
    clear();
    setPicking(true);
  }, [clear]);
  const active = picking || !!picked;
  useEffect(() => {
    if (!active) return undefined;
    // Capture phase: Escape leaves picking before the screencast forwards it.
    const onKey = (e) => {
      if (e.key !== "Escape") return;
      e.preventDefault();
      e.stopPropagation();
      clear();
    };
    document.addEventListener("keydown", onKey, true);
    return () => document.removeEventListener("keydown", onKey, true);
  }, [active, clear]);
  useEffect(() => clear, [runId, clear]);

  return {
    picking,
    active,
    hover,
    picked,
    inspection,
    busy,
    error,
    clear,
    repick,
    toggle: () => (picking ? clear() : repick()),
    // The page scrolled under an outline: drop it until the pointer moves.
    scrolled: () => {
      generation.current += 1;
      setHover(null);
    },
    leave: () => {
      generation.current += 1;
      pending.current = null;
      setHover(null);
    },
    move: (e) => {
      const point = pointOf(e);
      if (!point) return;
      setError("");
      pending.current = { point, gen: generation.current };
      pump();
    },
    select: async (e) => {
      const point = pointOf(e);
      if (!point) return;
      generation.current += 1;
      const gen = generation.current;
      pending.current = null;
      setPicking(false);
      setBusy(true);
      const s = stageRef.current?.getBoundingClientRect() || { left: 0, top: 0 };
      setPicked(hover ? { ...hover } : { left: e.clientX - s.left, top: e.clientY - s.top, width: 0, height: 0, label: "…" });
      try {
        const found = await inspect(point, true);
        if (gen !== generation.current) return;
        if (!found?.element) {
          setPicked(null);
          setPicking(true);
          setError("这个位置没有可选的元素");
        } else {
          setInspection(found);
          setPicked(box(found));
        }
      } catch (err) {
        if (gen !== generation.current) return;
        setPicked(null);
        setPicking(true);
        setError(err.message || "无法检查页面元素");
      } finally {
        if (gen === generation.current) setBusy(false);
      }
    },
  };
}

const displayKey = "loopforge.browser.display.v1";
function loadDisplay() {
  try {
    const value = JSON.parse(localStorage.getItem(displayKey));
    if (["auto", "sharp", "fluid"].includes(value?.profile))
      return { desktop: value.desktop === true, profile: value.profile };
  } catch { /* Storage can be disabled. */ }
  return { desktop: false, profile: "auto" };
}

function BrowserDisplay({ value, change }) {
  const profiles = [
    ["auto", uiText("自动", "Auto"), uiText("滚动时加速，静止后精细显示", "Faster scrolling, crisp text at rest")],
    ["sharp", uiText("高清", "HD"), uiText("提高移动画质，适合阅读和设计", "More detail during motion. Uses more bandwidth.")],
    ["fluid", uiText("流畅", "Fast"), uiText("减少传输量，适合较慢的网络", "Use less bandwidth on slow connections")],
  ];
  return (
    <div className="browser-display">
      <button type="button" className="browser-layout" aria-pressed={value.desktop}
        title={uiText("切换桌面布局，关闭后网页适应面板宽度", "Toggle desktop layout. Turn off to fit the panel.")}
        onClick={() => change({ ...value, desktop: !value.desktop })}>
        <HarnessIcon name="monitor" size={14} />{uiText("桌面布局", "Desktop")}
      </button>
      <div role="group" aria-label={uiText("画质", "Picture quality")}>
        {profiles.map(([profile, name, title]) =>
          <button type="button" key={profile} title={title} aria-pressed={value.profile === profile}
            onClick={() => change({ ...value, profile })}>{name}</button>
        )}
      </div>
    </div>
  );
}

// ScreencastBrowser shows the Agent browser of the conversation's workspace:
// the browser Main Bot drives with workbench_browser_*, running on the
// execution machine next to the workspace. The user watches it live and can
// take over. Protocol and input handling follow the task panel in
// web/collaboration.js: one WebSocket carries frames and input, plain polling
// is the fallback.
function ScreencastBrowser({
  runId,
  request = null,
  onRequestHandled = () => {},
  onNative = () => {},
  onAddElement = null,
}) {
  const stageRef = useRef(null);
  const screenRef = useRef(null);
  const imeRef = useRef(null);
  const addressRef = useRef(null);
  const controller = useRef(null);
  const [display, setDisplay] = useState(loadDisplay);
  const preferences = useRef(display);
  function changeDisplay(next) {
    preferences.current = next;
    setDisplay(next);
    try { localStorage.setItem(displayKey, JSON.stringify(next)); } catch { /* Session only. */ }
    controller.current?.fit();
  }
  const [page, setPage] = useState({ available: false, canGoBack: false, canGoForward: false, tabs: [] });
  const [overlay, setOverlay] = useState({ text: "正在连接 Agent 浏览器…", tone: "idle" });
  const [status, setStatus] = useState("连接中");
  const [notice, setNotice] = useState("");
  const [address, setAddress] = useState("");
  const [denied, setDenied] = useState(false);
  const pick = useScreencastPicker(runId, stageRef, screenRef);
  const picking = useRef(false);
  picking.current = pick.active;

  useEffect(() => {
    if (!runId) return undefined;
    const stage = stageRef.current;
    const screen = screenRef.current;
    const ime = imeRef.current;
    const endpoint = `/api/runs/${encodeURIComponent(runId)}/browser`;
    const call = (body) => api(endpoint, { method: "POST", body: JSON.stringify(body) });
    let alive = true;
    let seq = 0, epoch = 0, state = null, queue = [], sending = false, lastInput = 0;
    let moveTimer = 0, pendingMove = null, ws = null, wsFails = 0, frameURL = "";
    let legacy = false, loadingURL = "", starting = 0, ready = false, readOnly = false, polling = false;
    let pendingNavigate = "", noticeTimer = 0, reconnectTimer = 0, sizeTimer = 0, sentSize = "";
    // A hidden page stops streaming; the browser keeps running on the executor.
    const live = () => alive && !document.hidden;

    function notify(message) {
      if (!alive || !message) return;
      if (message.includes(deniedError) || /permission denied/i.test(message)) {
        // Viewers of the project see the browser but cannot drive it.
        readOnly = true;
        queue = [];
        pendingNavigate = "";
        setDenied(true);
        if (state) paint(state);
        return;
      }
      if (!legacy && sentSize && message.includes("窗口尺寸超出范围")) {
        legacy = true;
        sendSize(true);
        return;
      }
      setNotice(message);
      clearTimeout(noticeTimer);
      noticeTimer = setTimeout(() => alive && setNotice(""), 6000);
    }
    function clearFrames() {
      epoch++;
      seq = 0;
      ready = false;
      sentSize = "";
      nextFrame = null;
      decoding = false;
      screen.onload = screen.onerror = null;
      screen.removeAttribute("src");
      if (loadingURL) URL.revokeObjectURL(loadingURL);
      if (frameURL) URL.revokeObjectURL(frameURL);
      loadingURL = frameURL = "";
    }
    // A poll and a command can complete in either order. Only a poll
    // issued against the current sequence can detect a restarted runner.
    async function requestState(body, poll = false) {
      const after = seq, issued = epoch;
      let next;
      try {
        next = await call({ ...body, after });
      } catch (err) {
        if (issued !== epoch || !alive) return;
        throw err;
      }
      if (!alive || issued !== epoch || (poll && !live())) return;
      if (seq !== after && (!next.available || !(next.seq > seq))) return;
      if (next.available && next.seq < seq) {
        if (!poll || next.frame) return;
        clearFrames();
      }
      paint(next);
      return next;
    }
    function paint(next) {
      if (!alive || !next) return;
      state = next;
      if (!next.available) {
        clearFrames();
        if (starting && Date.now() - starting < 240000) setOverlay({ text: startingLabel(), tone: "idle" });
        else {
          starting = 0;
          setOverlay({ text: next.reason || "Agent 浏览器尚未启动", tone: "idle", start: !readOnly });
        }
        setStatus("未连接");
        setPage((p) => ({ ...p, available: false }));
        return;
      }
      starting = 0;
      if (!ready) {
        ready = true;
        fit();
      }
      if (next.frame) {
        const mime = next.frame.startsWith("iVBOR") ? "png" : "jpeg";
        screen.src = `data:image/${mime};base64,${next.frame}`;
        seq = next.seq ?? 0;
      }
      setOverlay(screen.getAttribute("src") ? null : { text: "正在等待第一帧画面…", tone: "idle" });
      if (document.activeElement !== addressRef.current)
        setAddress(next.url && next.url !== "about:blank" ? next.url : "");
      const tabs = next.tabs || [];
      setPage((prev) => {
        if (prev.available && prev.canGoBack === !!next.canGoBack && prev.canGoForward === !!next.canGoForward &&
          tabs.length === prev.tabs.length && tabs.every(({ id, title, url, active }, i) => {
            const old = prev.tabs[i];
            return id === old.id && title === old.title && url === old.url && active === old.active;
          })) return prev;
        return { available: true, canGoBack: !!next.canGoBack, canGoForward: !!next.canGoForward, tabs };
      });
      setStatus(
        [
          next.kind === "docker" ? uiText("沙箱浏览器", "Sandbox browser") : uiText("本机 Chromium", "Local Chromium"),
          Date.now() - lastInput < 4000 ? uiText("你正在操作", "You have control") : uiText("实时", "Live"),
        ].join(" · "),
      );
      if (pendingNavigate) {
        const url = pendingNavigate;
        pendingNavigate = "";
        command({ operation: "navigate", url });
      }
    }
    function send(body) {
      if (!ws || ws.readyState !== WebSocket.OPEN) return false;
      ws.send(JSON.stringify(body));
      return true;
    }
    async function command(body) {
      if (readOnly) return;
      if (send(body)) return;
      try {
        await requestState(body);
      } catch (err) {
        notify(err.message);
      }
    }
    // Starting can take minutes when the workspace has to be restored first.
    async function startBrowser(body = { operation: "start" }) {
      if (readOnly || starting) return;
      starting = Date.now();
      setOverlay({ text: startingLabel(), tone: "idle" });
      if (send({ ...body, ensure: true })) return;
      try {
        const next = await requestState({ ...body, ensure: true });
        starting = 0;
        if (next && !next.available) notify(next.reason || "Agent 浏览器未能启动");
      } catch (err) {
        starting = 0;
        notify(err.message);
        if (state) paint(state);
        else if (alive) setOverlay({ text: err.message, tone: "error", start: !readOnly });
      }
    }
    function navigate(url) {
      if (readOnly) {
        notify(uiText("无权操作", "Permission denied"));
        return;
      }
      if (state?.available) command({ operation: "navigate", url });
      else if (starting) pendingNavigate = url;
      else startBrowser({ operation: "navigate", url });
      stage.focus({ preventScroll: true });
    }

    // Frames that arrive while one is decoding are dropped; only the newest is shown next.
    let nextFrame = null, decoding = false;
    function showFrame(blob) {
      nextFrame = blob;
      if (!decoding) drawFrame();
    }
    function drawFrame() {
      const blob = nextFrame;
      nextFrame = null;
      decoding = !!blob && alive;
      if (!decoding) return;
      const url = URL.createObjectURL(blob);
      loadingURL = url;
      screen.onerror = () => {
        URL.revokeObjectURL(url);
        loadingURL = "";
        screen.onerror = screen.onload = null;
        if (!nextFrame && frameURL) screen.src = frameURL;
        drawFrame();
      };
      screen.onload = () => {
        loadingURL = "";
        if (frameURL && frameURL !== url) URL.revokeObjectURL(frameURL);
        frameURL = url;
        if (alive && state?.available) setOverlay(null);
        drawFrame();
      };
      screen.src = url;
    }
    function connect() {
      if (!live() || ws) return;
      let opened = false;
      const socket = new WebSocket(
        `${location.protocol === "https:" ? "wss:" : "ws:"}//${location.host}${endpoint}/stream`,
      );
      socket.binaryType = "blob";
      ws = socket;
      socket.onopen = () => {
        opened = true;
        epoch++;
        wsFails = 0;
        sentSize = "";
        fit();
      };
      socket.onmessage = (e) => {
        if (!live()) {
          socket.close();
          return;
        }
        if (typeof e.data !== "string") {
          showFrame(e.data);
          return;
        }
        let msg;
        try {
          msg = JSON.parse(e.data);
        } catch {
          return;
        }
        if (msg.type === "state" && msg.state) paint(msg.state);
        else if (msg.type === "error") {
          notify(msg.error);
          if (starting) {
            starting = 0;
            if (state) paint(state);
          }
        }
      };
      socket.onclose = () => {
        if (ws !== socket) return;
        ws = null;
        if (opened && alive) {
          clearFrames();
          state = null;
          setOverlay({ text: "正在连接 Agent 浏览器…", tone: "idle" });
        }
        if (!live()) return;
        if (!opened && ++wsFails >= 2) {
          loop();
          return;
        }
        reconnectTimer = setTimeout(connect, opened ? 1000 : 2000);
      };
    }
    async function loop() {
      if (polling) return;
      polling = true;
      let delay = 0;
      try {
        while (live()) {
          if (delay) await new Promise((r) => setTimeout(r, delay));
          if (!live()) return;
          try {
            const next = await requestState({ operation: state ? "frame" : "status", waitMs: 3000 }, true);
            if (!live()) return;
            delay = next && !next.available ? 4000 : 0;
          } catch (err) {
            if (!live()) return;
            clearFrames();
            state = null;
            setOverlay({ text: err.message, tone: "error" });
            delay = 4000;
          }
        }
      } finally {
        polling = false;
      }
    }
    const resume = () => {
      if (document.hidden) {
        ws?.close();
        return;
      }
      if (typeof WebSocket !== "function" || wsFails >= 2) loop();
      else connect();
    };

    function flush() {
      if (readOnly) {
        queue = [];
        return;
      }
      if (sending || !queue.length || !alive) return;
      lastInput = Date.now();
      if (send({ operation: "input", events: queue })) {
        queue = [];
        return;
      }
      const events = queue;
      queue = [];
      sending = true;
      requestState({ operation: "input", events })
        .catch((err) => notify(err.message))
        .finally(() => {
          sending = false;
          flush();
        });
    }
    function push(ev) {
      if (readOnly) return;
      queue.push(ev);
      flush();
    }
    // Scrolls are not previewed by sliding the current frame: that moved the
    // page's fixed parts and scrollbar with it and bared the stage below. The
    // stream delivers the scrolled frame in well under 100ms instead.
    let wheel = null, wheelTimer = 0;
    function point(e) {
      const rect = screen.getBoundingClientRect();
      return {
        x: (e.clientX - rect.left) / (rect.width || 1),
        y: (e.clientY - rect.top) / (rect.height || 1),
      };
    }
    function flushWheel() {
      wheelTimer = 0;
      if (!wheel) return;
      const ev = wheel;
      wheel = null;
      push(ev);
    }
    const mouse = (e, action) => ({
      type: "mouse",
      action,
      ...point(e),
      button: buttonName(e.button),
      buttons: e.buttons,
      clickCount: e.detail || 1,
      modifiers: modifiers(e),
    });
    // While picking, the capture layer owns the pointer: nothing reaches the page.
    const onScreen = (e) => !picking.current && (e.target === screen || e.target === stage);
    function flushMove() {
      clearTimeout(moveTimer);
      moveTimer = 0;
      if (pendingMove) push(pendingMove);
      pendingMove = null;
    }
    const onPointerDown = (e) => {
      if (!state?.available || !onScreen(e)) return;
      e.preventDefault();
      stage.setPointerCapture?.(e.pointerId);
      ime.focus({ preventScroll: true });
      claim();
      flushMove();
      push(mouse(e, "down"));
    };
    const onPointerUp = (e) => {
      if (state?.available && onScreen(e)) {
        flushMove();
        push(mouse(e, "up"));
      }
    };
    const onPointerMove = (e) => {
      if (!state?.available || readOnly || !onScreen(e)) return;
      pendingMove = {
        type: "mouse",
        action: "move",
        ...point(e),
        button: e.buttons & 1 ? "left" : "none",
        buttons: e.buttons,
        modifiers: modifiers(e),
      };
      if (moveTimer) return;
      moveTimer = setTimeout(flushMove, 24);
    };
    const onWheel = (e) => {
      if (!state?.available || readOnly) return;
      pick.scrolled();
      e.preventDefault();
      const unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? state.height || 600 : 1;
      wheel = {
        type: "wheel",
        ...point(e),
        deltaX: (wheel?.deltaX || 0) + e.deltaX * unit,
        deltaY: (wheel?.deltaY || 0) + e.deltaY * unit,
        modifiers: modifiers(e),
      };
      claim();
      if (!wheelTimer) wheelTimer = setTimeout(flushWheel, 16);
    };
    const onContextMenu = (e) => e.preventDefault();
    const onStageFocus = () => ime.focus({ preventScroll: true });
    const onKeyDown = (e) => {
      if (e.isComposing || e.keyCode === 229) return;
      if (picking.current && e.key === "Escape") return;
      if ((e.metaKey || e.ctrlKey) && ["v", "c", "x"].includes(e.key.toLowerCase())) return;
      // Handled here so Escape or Tab reach the page instead of closing the panel.
      e.preventDefault();
      const text = keyText[e.key] || (e.key.length === 1 && !e.ctrlKey && !e.metaKey ? e.key : "");
      push({ type: "key", action: "down", key: e.key, code: e.code, keyCode: e.keyCode, text, modifiers: modifiers(e) });
    };
    const onKeyUp = (e) => {
      if (e.isComposing || e.keyCode === 229) return;
      push({ type: "key", action: "up", key: e.key, code: e.code, keyCode: e.keyCode, modifiers: modifiers(e) });
    };
    const onCompositionStart = () => {
      ime.dataset.composing = "1";
    };
    const onCompositionEnd = (e) => {
      delete ime.dataset.composing;
      if (e.data) push({ type: "text", text: e.data });
      ime.value = "";
    };
    const onPaste = (e) => {
      e.preventDefault();
      const text = e.clipboardData?.getData("text/plain");
      if (text) push({ type: "text", text });
    };
    const onInput = (e) => {
      if (ime.dataset.composing || e.isComposing || e.inputType === "insertCompositionText") return;
      if (ime.value) push({ type: "text", text: ime.value });
      ime.value = "";
    };
    // wantedSize is the Agent browser viewport that fills this panel.
    function wantedSize() {
      const rect = stage.getBoundingClientRect();
      if (!state?.available || rect.width < 120 || rect.height < 120) return null;
      const { desktop, profile } = preferences.current;
      // Match text in CSS pixels. Desktop mode intentionally scales a wide
      // viewport down for pages that don't support responsive layouts.
      const wide = desktop || legacy;
      const width = Math.round(Math.min(1920, Math.max(wide ? 1024 : 320, rect.width)));
      const height = Math.round(Math.min(2000, Math.max(wide ? 500 : 240, width * rect.height / rect.width)));
      const frameWidth = Math.min(2560, Math.round(rect.width * Math.min(window.devicePixelRatio || 1, 2)));
      return { width, height, frameWidth, frameProfile: profile };
    }
    function sendSize(force = false) {
      if (!alive || readOnly) return;
      const size = wantedSize();
      if (!size) return;
      const key = `${size.width}x${size.height}@${size.frameWidth}:${size.frameProfile}`;
      if (key === sentSize && !force) return;
      sentSize = key;
      command({ operation: "resize", ...size });
    }
    function fit() {
      clearTimeout(sizeTimer);
      sizeTimer = setTimeout(sendSize, sentSize ? 140 : 40);
    }
    // Every panel watching the run shares one Agent browser, and the last one
    // to resize it wins. The panel being used takes the size back when it no
    // longer fits, but only on input, so two open panels never take turns.
    let claimedAt = 0;
    function claim() {
      const size = wantedSize();
      if (!size || readOnly || Date.now() - claimedAt < 1000) return;
      // Frames report the viewport with the page's scrollbar (about 15px)
      // while resize sets it without, so only a clearly different size counts.
      const off = (a, b) => !(a > 0) || Math.abs(a - b) > 24;
      if (!off(state.width, size.width) && !off(state.height, size.height)) return;
      claimedAt = Date.now();
      sendSize(true);
    }

    const listeners = [
      [stage, "pointerdown", onPointerDown],
      [stage, "pointerup", onPointerUp],
      [stage, "pointermove", onPointerMove],
      [stage, "wheel", onWheel, { passive: false }],
      [stage, "contextmenu", onContextMenu],
      [stage, "focus", onStageFocus],
      [ime, "keydown", onKeyDown],
      [ime, "keyup", onKeyUp],
      [ime, "compositionstart", onCompositionStart],
      [ime, "compositionend", onCompositionEnd],
      [ime, "paste", onPaste],
      [ime, "input", onInput],
      [window, "resize", fit],
      [document, "visibilitychange", resume],
    ];
    for (const [target, type, fn, options] of listeners) target.addEventListener(type, fn, options);
    const observer = typeof ResizeObserver === "function" ? new ResizeObserver(fit) : null;
    observer?.observe(stage);
    controller.current = { command, navigate, fit: () => sendSize(), start: () => startBrowser() };
    if (typeof WebSocket === "function") connect();
    else loop();
    return () => {
      alive = false;
      controller.current = null;
      for (const [target, type, fn, options] of listeners) target.removeEventListener(type, fn, options);
      observer?.disconnect();
      for (const timer of [noticeTimer, reconnectTimer, sizeTimer, moveTimer, wheelTimer]) clearTimeout(timer);
      clearFrames();
      ws?.close();
      ws = null;
    };
  }, [runId]);

  // A link the user clicked in the conversation. App clears the request once
  // handled, so reopening the tab does not navigate again.
  useEffect(() => {
    if (!request?.url || !controller.current) return;
    controller.current.navigate(request.url);
    onRequestHandled(request.id);
  }, [request?.id, request?.url, runId]);

  const disabled = !page.available || denied;
  const navButton = (icon, label, operation, off = disabled) => (
    <button
      type="button"
      className="agent-browser-btn"
      title={label}
      aria-label={label}
      disabled={off}
      onClick={() => controller.current?.command({ operation })}
    >
      <HarnessIcon name={icon} size={15} />
    </button>
  );
  return (
    <div className="agent-browser">
      <div className="agent-browser-bar">
        {navButton("arrow-left", uiText("后退", "Back"), "back", disabled || !page.canGoBack)}
        {navButton("arrow-right", uiText("前进", "Forward"), "forward", disabled || !page.canGoForward)}
        {navButton("refresh", "刷新", "reload")}
        <form
          className="agent-browser-address"
          onSubmit={(event) => {
            event.preventDefault();
            const target = address.trim();
            if (target) controller.current?.navigate(target);
          }}
        >
          <HarnessIcon name="globe" size={13} />
          <input
            ref={addressRef}
            type="text"
            spellCheck={false}
            placeholder="输入网址或搜索内容"
            aria-label={uiText("网址", "Address")}
            value={address}
            readOnly={denied}
            onChange={(event) => setAddress(event.target.value)}
          />
          {onAddElement && !denied ? (
            <AnnotateButton picking={pick.picking} disabled={!page.available} onClick={pick.toggle} />
          ) : null}
        </form>
        {navButton("plus", uiText("新标签页", "New tab"), "newTab")}
        {devServerTarget(address) ? (
          <button
            type="button"
            className="agent-browser-btn browser-native-link"
            title={uiText("用你的浏览器直接渲染页面", "Render the page in your browser")}
            aria-label={uiText("在原生预览中打开", "Open native preview")}
            onClick={() => onNative(devServerTarget(address))}
          >
            <HarnessIcon name="preview-expand" size={15} />
            <span>{uiText("原生预览", "Native")}</span>
          </button>
        ) : null}
      </div>
      {page.tabs.length > 1 ? (
        <div className="agent-browser-tabs" role="tablist" aria-label="浏览器标签页">
          {page.tabs.map((tab) => (
            <div
              key={tab.id}
              className={`agent-browser-tab${tab.active ? " is-active" : ""}`}
              role="tab"
              aria-selected={!!tab.active}
              title={tab.url || ""}
            >
              <button
                type="button"
                disabled={denied}
                onClick={() => controller.current?.command({ operation: "activate", targetId: tab.id })}
              >
                {tab.title || tab.url ? (
                  <span data-i18n-skip="">{tab.title || tab.url}</span>
                ) : uiText("新标签页", "New tab")}
              </button>
              <button
                type="button"
                className="agent-browser-tab-close"
                title="关闭标签页"
                aria-label="关闭标签页"
                disabled={denied}
                onClick={() => controller.current?.command({ operation: "closeTab", targetId: tab.id })}
              >
                <HarnessIcon name="close" size={11} />
              </button>
            </div>
          ))}
        </div>
      ) : null}
      <div
        ref={stageRef}
        className={`agent-browser-stage${page.available ? "" : " is-offline"}`}
        tabIndex={0}
        aria-label={denied ? "Agent 浏览器画面（只读）" : "Agent 浏览器画面，点击后可直接操作"}
      >
        <img ref={screenRef} className="agent-browser-screen" alt="" draggable={false} />
        <textarea
          ref={imeRef}
          className="agent-browser-ime"
          aria-hidden="true"
          tabIndex={-1}
          autoCapitalize="off"
          spellCheck={false}
        />
        {overlay ? (
          <div className="agent-browser-overlay" data-tone={overlay.tone}>
            <span>{overlay.text}</span>
            {overlay.start && !denied ? (
              <button type="button" className="agent-browser-start" onClick={() => controller.current?.start()}>
                <HarnessIcon name="globe" size={14} />
                启动浏览器
              </button>
            ) : null}
          </div>
        ) : null}
        {pick.picking ? (
          <div
            className="agent-browser-pick-capture"
            data-testid="agent-browser-pick-capture"
            onPointerMove={pick.move}
            onPointerLeave={pick.leave}
            onPointerDown={(e) => e.preventDefault()}
            onClick={pick.select}
          />
        ) : null}
        {pick.active ? (
          <PickOverlay
            stage={stageRef.current}
            hover={pick.picking ? pick.hover : null}
            picked={pick.picked}
            picking={pick.picking}
            error={pick.error}
            busy={pick.busy}
            onAdd={() => {
              if (pick.inspection?.element) onAddElement?.(inspectionReference(pick.inspection));
              pick.clear();
            }}
            onRepick={pick.repick}
            onCancel={pick.clear}
          />
        ) : null}
      </div>
      <div className="agent-browser-foot browser-remote">
        {notice || denied ? (
          <small role="status" data-tone={notice ? "error" : undefined}>
            {notice || uiText("你没有该项目的编辑权限，只能查看画面", "View only. Project edit access is required.")}
          </small>
        ) : (
          <span role="status" className={page.available ? "browser-live" : ""}
            title={uiText("与 Agent 共享浏览器，点击画面即可操作", "Click to control the shared browser")}>{status}</span>
        )}
        {!denied && page.available && <BrowserDisplay value={display} change={changeDisplay} />}
      </div>
    </div>
  );
}
