import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import { uiText } from "./display-copy.js";
import { loadECharts } from "./echarts-runtime.js";
import {
  AI_CHART_HEIGHT,
  ECHARTS_THEME_DARK,
  ECHARTS_THEME_LIGHT,
  parseEChartsOption,
} from "./echarts-option.js";

function useIsDarkTheme() {
  const readTheme = () =>
    typeof document !== "undefined" &&
    document.documentElement?.getAttribute("data-theme") === "dark";
  const [isDark, setIsDark] = useState(readTheme);
  useEffect(() => {
    if (typeof MutationObserver === "undefined" || typeof document === "undefined")
      return undefined;
    const observer = new MutationObserver(() => setIsDark(readTheme()));
    observer.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["data-theme"],
    });
    return () => observer.disconnect();
  }, []);
  return isDark;
}

function LoadingPlaceholder() {
  return (
    <div className="echarts-placeholder" role="status">
      <span className="echarts-loading-dots" aria-hidden="true">
        <i />
        <i />
        <i />
      </span>
      <span>{uiText("正在绘制图表…", "Rendering chart…")}</span>
      <div className="echarts-loading-frame" aria-hidden="true">
        {uiText("图表区域", "Chart area")}
      </div>
    </div>
  );
}

function parseErrorMessage(code) {
  if (code === "empty") {
    return uiText("图表配置为空。", "The chart option is empty.");
  }
  if (code === "missing-series") {
    return uiText(
      "图表配置缺少有效的 series。",
      "The chart option has no valid series.",
    );
  }
  if (code === "invalid-option") {
    return uiText(
      "图表配置需要是一个对象。",
      "The chart option must be an object.",
    );
  }
  return uiText(
    "图表配置不是有效的 JSON，源码已保留在下方。",
    "The chart option is not valid JSON. The source is kept below.",
  );
}

function ErrorFallback({ source, message, onRetry }) {
  return (
    <div className="echarts-error" role="alert">
      <div className="echarts-error-head">
        <span className="echarts-error-title">
          <HarnessIcon name="alert" size={14} />
          {message}
        </span>
        {onRetry ? (
          <button type="button" className="echarts-retry" onClick={onRetry}>
            <HarnessIcon name="refresh" size={12} />
            {uiText("重试", "Retry")}
          </button>
        ) : null}
      </div>
      {source ? (
        <pre className="echarts-error-source" data-i18n-skip="">
          {source}
        </pre>
      ) : null}
    </div>
  );
}

function ChartAction({ label, children, ...props }) {
  return (
    <button
      type="button"
      className="icon-button echarts-action"
      title={label}
      aria-label={label}
      {...props}
    >
      {children}
    </button>
  );
}

const clampScale = (value) =>
  Math.min(4, Math.max(0.2, Math.round(value * 10) / 10));

function EChartsDiagramInner({ source = "", streaming = false }) {
  const isDark = useIsDarkTheme();
  const parsed = useMemo(() => {
    try {
      return parseEChartsOption(source, isDark);
    } catch {
      return { option: null, error: "invalid-option" };
    }
  }, [source, isDark]);
  const option = parsed.option;
  const hasOption = Boolean(option);

  const [runtime, setRuntime] = useState(null);
  const [runtimeError, setRuntimeError] = useState(null);
  const [attempt, setAttempt] = useState(0);
  const [fullscreen, setFullscreen] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [scale, setScale] = useState(1);
  const [position, setPosition] = useState({ x: 0, y: 0 });
  const [actionError, setActionError] = useState("");

  const rootRef = useRef(null);
  const chartRef = useRef(null);
  const instanceRef = useRef(null);
  const optionRef = useRef(option);
  const dragStartRef = useRef({ x: 0, y: 0 });
  optionRef.current = option;

  useEffect(() => {
    if (!hasOption || streaming) return undefined;
    let cancelled = false;
    loadECharts()
      .then((library) => {
        if (!cancelled) setRuntime(library);
      })
      .catch(() => {
        if (!cancelled) setRuntimeError("load");
      });
    return () => {
      cancelled = true;
    };
  }, [hasOption, streaming, attempt]);

  useEffect(() => {
    if (!runtime || !hasOption || streaming) return undefined;
    const container = chartRef.current;
    if (!container) return undefined;
    let instance;
    try {
      instance = runtime.init(
        container,
        isDark ? ECHARTS_THEME_DARK : ECHARTS_THEME_LIGHT,
        { renderer: "canvas" },
      );
      instanceRef.current = instance;
      if (optionRef.current) {
        instance.setOption(optionRef.current, { notMerge: true });
      }
      setRuntimeError(null);
    } catch {
      try {
        instance?.dispose?.();
      } catch {
        // Ignore cleanup failures while showing the fallback.
      }
      instanceRef.current = null;
      setRuntimeError("render");
      return undefined;
    }

    const resize = () => {
      try {
        instance.resize();
      } catch {
        // A disposed instance can still receive a queued resize callback.
      }
    };
    const observer =
      typeof ResizeObserver !== "undefined" ? new ResizeObserver(resize) : null;
    observer?.observe(container);
    if (typeof window !== "undefined") window.addEventListener("resize", resize);
    return () => {
      observer?.disconnect();
      if (typeof window !== "undefined")
        window.removeEventListener("resize", resize);
      if (instanceRef.current === instance) instanceRef.current = null;
      try {
        instance.dispose?.();
      } catch {
        // Ignore cleanup failures on unmount.
      }
    };
  }, [runtime, isDark, hasOption, streaming]);

  useEffect(() => {
    const instance = instanceRef.current;
    if (!option || !instance || streaming) return;
    try {
      instance.setOption(option, { notMerge: true });
      setRuntimeError(null);
    } catch {
      setRuntimeError("render");
    }
  }, [option, streaming]);

  useEffect(() => {
    const handleFullscreenChange = () => {
      const active = Boolean(
        rootRef.current && document.fullscreenElement === rootRef.current,
      );
      setFullscreen(active);
    };
    document.addEventListener("fullscreenchange", handleFullscreenChange);
    return () =>
      document.removeEventListener("fullscreenchange", handleFullscreenChange);
  }, []);

  useEffect(() => {
    if (!fullscreen) return undefined;
    const handleKey = (event) => {
      if (event.key === "Escape" && !document.fullscreenElement) {
        setFullscreen(false);
      }
    };
    document.addEventListener("keydown", handleKey);
    return () => document.removeEventListener("keydown", handleKey);
  }, [fullscreen]);

  useEffect(() => {
    if (typeof window === "undefined") return undefined;
    const frame = window.requestAnimationFrame(() => {
      try {
        instanceRef.current?.resize();
      } catch {
        // Ignore resize errors while switching view modes.
      }
    });
    return () => window.cancelAnimationFrame?.(frame);
  }, [fullscreen]);

  useEffect(
    () => () => {
      if (
        typeof document !== "undefined" &&
        document.fullscreenElement === rootRef.current
      ) {
        try {
          document.exitFullscreen?.();
        } catch {
          // Ignore exit errors during teardown.
        }
      }
    },
    [],
  );

  useEffect(() => {
    if (!dragging) return undefined;
    const handleMove = (event) => {
      setPosition({
        x: event.clientX - dragStartRef.current.x,
        y: event.clientY - dragStartRef.current.y,
      });
    };
    const handleUp = () => setDragging(false);
    window.addEventListener("mousemove", handleMove);
    window.addEventListener("mouseup", handleUp);
    return () => {
      window.removeEventListener("mousemove", handleMove);
      window.removeEventListener("mouseup", handleUp);
    };
  }, [dragging]);

  const handleMouseDown = useCallback(
    (event) => {
      if (event.button !== 0) return;
      if (event.target?.closest?.(".echarts-toolbar")) return;
      setDragging(true);
      dragStartRef.current = {
        x: event.clientX - position.x,
        y: event.clientY - position.y,
      };
      event.preventDefault();
    },
    [position],
  );

  const handleWheel = useCallback(
    (event) => {
      if (!fullscreen) return;
      event.preventDefault();
      const delta = event.deltaY > 0 ? -0.1 : 0.1;
      setScale((value) => clampScale(value + delta));
    },
    [fullscreen],
  );

  const zoomIn = () => setScale((value) => clampScale(value + 0.2));
  const zoomOut = () => setScale((value) => clampScale(value - 0.2));
  const resetView = () => {
    setScale(1);
    setPosition({ x: 0, y: 0 });
  };

  const toggleFullscreen = () => {
    const root = rootRef.current;
    if (!root) return;
    if (fullscreen) {
      if (document.fullscreenElement === root) {
        try {
          Promise.resolve(document.exitFullscreen?.()).catch(() => {});
        } catch {
          // CSS fullscreen fallback still closes below.
        }
      }
      setFullscreen(false);
      return;
    }
    if (typeof root.requestFullscreen === "function") {
      try {
        Promise.resolve(root.requestFullscreen()).catch(() => setFullscreen(true));
        return;
      } catch {
        setFullscreen(true);
        return;
      }
    }
    setFullscreen(true);
  };

  const downloadImage = () => {
    const instance = instanceRef.current;
    if (!instance || typeof instance.getDataURL !== "function") return;
    try {
      const url = instance.getDataURL({
        type: "png",
        pixelRatio: 2,
        backgroundColor: isDark ? "#191919" : "#ffffff",
      });
      const link = document.createElement("a");
      link.href = url;
      link.download = `echarts-${Date.now()}.png`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      setActionError("");
    } catch {
      setActionError(uiText("图片下载失败。", "Could not download the image."));
    }
  };

  if (streaming) {
    return <LoadingPlaceholder />;
  }
  if (parsed.error) {
    return (
      <ErrorFallback source={source} message={parseErrorMessage(parsed.error)} />
    );
  }
  if (runtimeError) {
    return (
      <ErrorFallback
        source={source}
        message={
          runtimeError === "load"
            ? uiText(
                "图表组件加载失败，请稍后重试。",
                "The chart library could not load. Try again.",
              )
            : uiText(
                "图表渲染失败，请检查配置或稍后重试。",
                "The chart could not render. Check the option or try again.",
              )
        }
        onRetry={() => {
          setActionError("");
          setRuntime(null);
          setRuntimeError(null);
          setAttempt((value) => value + 1);
        }}
      />
    );
  }
  if (!runtime) return <LoadingPlaceholder />;

  return (
    <div
      ref={rootRef}
      className={`echarts-diagram${fullscreen ? " is-fullscreen" : ""}${dragging ? " is-dragging" : ""}`}
    >
      <div
        className="echarts-toolbar"
        role="toolbar"
        aria-label={uiText("图表工具栏", "Chart toolbar")}
        onMouseDown={(event) => event.stopPropagation()}
      >
        <ChartAction
          label={uiText("缩小", "Zoom out")}
          onClick={zoomOut}
          disabled={scale <= 0.2}
        >
          <HarnessIcon name="zoom-out" size={14} />
        </ChartAction>
        <ChartAction
          label={uiText("放大", "Zoom in")}
          onClick={zoomIn}
          disabled={scale >= 4}
        >
          <HarnessIcon name="plus" size={14} />
        </ChartAction>
        <ChartAction label={uiText("重置视图", "Reset view")} onClick={resetView}>
          <HarnessIcon name="refresh" size={13} />
        </ChartAction>
        <ChartAction
          label={uiText("下载图片", "Download image")}
          onClick={downloadImage}
        >
          <HarnessIcon name="download" size={14} />
        </ChartAction>
        <ChartAction
          label={
            fullscreen
              ? uiText("退出全屏", "Exit fullscreen")
              : uiText("全屏查看", "Fullscreen")
          }
          onClick={toggleFullscreen}
        >
          <HarnessIcon name={fullscreen ? "close" : "expand"} size={14} />
        </ChartAction>
      </div>
      <div
        className="echarts-viewport"
        onMouseDown={handleMouseDown}
        onWheel={handleWheel}
      >
        <div
          className="echarts-stage"
          style={{
            transform: `translate(${position.x}px, ${position.y}px) scale(${scale})`,
          }}
        >
          <div
            ref={chartRef}
            className="echarts-canvas"
            style={{ height: fullscreen ? "100%" : `${AI_CHART_HEIGHT}px` }}
          />
        </div>
      </div>
      {actionError ? (
        <span className="echarts-action-error" role="alert">
          {actionError}
        </span>
      ) : null}
    </div>
  );
}

class EChartsErrorBoundary extends React.Component {
  constructor(props) {
    super(props);
    this.state = { failed: false };
  }

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidUpdate(previousProps) {
    if (this.state.failed && previousProps.source !== this.props.source) {
      this.setState({ failed: false });
    }
  }

  render() {
    if (this.state.failed) {
      return (
        <ErrorFallback
          source={this.props.source}
          message={uiText(
            "图表渲染失败，请检查配置或稍后重试。",
            "The chart could not render. Check the option or try again.",
          )}
          onRetry={() => this.setState({ failed: false })}
        />
      );
    }
    return this.props.children;
  }
}

export default function EChartsDiagram(props) {
  return (
    <EChartsErrorBoundary source={props.source}>
      <EChartsDiagramInner {...props} />
    </EChartsErrorBoundary>
  );
}
