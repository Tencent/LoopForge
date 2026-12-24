import React from "react";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

const runtimeMock = vi.hoisted(() => ({
  loadECharts: vi.fn(),
}));
vi.mock("../src/echarts-runtime.js", () => ({
  loadECharts: runtimeMock.loadECharts,
}));

import EChartsDiagram from "../src/EChartsDiagram.jsx";
import {
  ArtifactPreview,
  CodeBlock,
  RichContent,
} from "../src/RichContent.jsx";

const BAR_OPTION = JSON.stringify({
  title: { text: "Sales" },
  xAxis: { type: "category", data: ["Mon", "Tue"] },
  yAxis: { type: "value" },
  series: [{ type: "bar", data: [12, 18] }],
});

function makeLibrary() {
  const instances = [];
  const init = vi.fn((element, theme, options) => {
    const instance = {
      element,
      theme,
      options,
      setOption: vi.fn(),
      resize: vi.fn(),
      dispose: vi.fn(),
      getDataURL: vi.fn(() => "data:image/png;base64,chart"),
    };
    instances.push(instance);
    return instance;
  });
  return {
    library: { init, registerTheme: vi.fn() },
    init,
    instances,
  };
}

describe("ECharts chat rendering", () => {
  beforeEach(() => {
    runtimeMock.loadECharts.mockReset();
    document.documentElement.removeAttribute("data-theme");
  });

  afterEach(() => {
    document.documentElement.removeAttribute("data-theme");
    delete HTMLElement.prototype.requestFullscreen;
  });

  test("renders a valid option with the light theme and normalized layout", async () => {
    const { library, init, instances } = makeLibrary();
    runtimeMock.loadECharts.mockResolvedValue(library);
    const { container } = render(<EChartsDiagram source={BAR_OPTION} />);

    expect(screen.getByRole("status")).toHaveTextContent("正在绘制图表…");
    await waitFor(() => expect(init).toHaveBeenCalledTimes(1));
    expect(init.mock.calls[0][1]).toBe("loopforge-light");
    expect(init.mock.calls[0][2]).toEqual({ renderer: "canvas" });
    expect(instances[0].setOption).toHaveBeenCalled();
    const option = instances[0].setOption.mock.calls.at(-1)[0];
    expect(option.series[0]).toMatchObject({ type: "bar", data: [12, 18] });
    expect(option.title).toMatchObject({ text: "Sales", left: 14, top: 12 });
    expect(option.legend).toMatchObject({
      orient: "horizontal",
      top: 12,
      bottom: "auto",
    });
    expect(option.grid.top).toBe(82);
    expect(option.backgroundColor).toBe("transparent");
    expect(container.querySelector(".echarts-canvas")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  test("re-initializes the chart with the dark theme when data-theme changes", async () => {
    const { library, init, instances } = makeLibrary();
    runtimeMock.loadECharts.mockResolvedValue(library);
    render(<EChartsDiagram source={BAR_OPTION} />);
    await waitFor(() => expect(init).toHaveBeenCalledTimes(1));

    await act(async () => {
      document.documentElement.setAttribute("data-theme", "dark");
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    await waitFor(() => expect(init).toHaveBeenCalledTimes(2));
    expect(init.mock.calls[1][1]).toBe("loopforge-dark");
    expect(instances[0].dispose).toHaveBeenCalled();
    const option = instances[1].setOption.mock.calls.at(-1)[0];
    expect(option.textStyle).toEqual({ color: "#e7e7e8" });
    expect(option.tooltip.backgroundColor).toBe("#222222");
  });

  test("supports zoom, reset, image download and fullscreen controls", async () => {
    const user = userEvent.setup();
    const { library, instances } = makeLibrary();
    runtimeMock.loadECharts.mockResolvedValue(library);
    const { container } = render(<EChartsDiagram source={BAR_OPTION} />);
    await waitFor(() => expect(instances).toHaveLength(1));
    const stage = container.querySelector(".echarts-stage");

    await user.click(screen.getByRole("button", { name: "放大" }));
    expect(stage.style.transform).toContain("scale(1.2)");
    await user.click(screen.getByRole("button", { name: "缩小" }));
    expect(stage.style.transform).toContain("scale(1)");
    await user.click(screen.getByRole("button", { name: "放大" }));
    await user.click(screen.getByRole("button", { name: "重置视图" }));
    expect(stage.style.transform).toBe("translate(0px, 0px) scale(1)");

    const clickSpy = vi
      .spyOn(HTMLAnchorElement.prototype, "click")
      .mockImplementation(() => {});
    await user.click(screen.getByRole("button", { name: "下载图片" }));
    expect(instances[0].getDataURL).toHaveBeenCalledWith({
      type: "png",
      pixelRatio: 2,
      backgroundColor: "#ffffff",
    });
    expect(clickSpy).toHaveBeenCalled();
    clickSpy.mockRestore();

    delete HTMLElement.prototype.requestFullscreen;
    await user.click(screen.getByRole("button", { name: "全屏查看" }));
    expect(container.querySelector(".echarts-diagram")).toHaveClass(
      "is-fullscreen",
    );
    await user.click(screen.getByRole("button", { name: "退出全屏" }));
    expect(container.querySelector(".echarts-diagram")).not.toHaveClass(
      "is-fullscreen",
    );
  });

  test("shows a streaming placeholder for an unclosed fence even when its current option is valid", async () => {
    const { library, init } = makeLibrary();
    runtimeMock.loadECharts.mockResolvedValue(library);
    const unclosed = `\`\`\`echarts\n${BAR_OPTION}`;
    const { rerender } = render(
      <RichContent streaming message={unclosed} />,
    );
    expect(screen.getByRole("status")).toHaveTextContent("正在绘制图表…");
    expect(init).not.toHaveBeenCalled();
    expect(runtimeMock.loadECharts).not.toHaveBeenCalled();

    rerender(<RichContent streaming={false} message={unclosed} />);
    await waitFor(() => expect(init).toHaveBeenCalledTimes(1));
    expect(screen.queryByRole("status")).toBeNull();
  });

  test("renders earlier closed charts while a later fence is still streaming", async () => {
    const { library, init } = makeLibrary();
    runtimeMock.loadECharts.mockResolvedValue(library);
    const message = `\`\`\`echarts\n${BAR_OPTION}\n\`\`\`\n\n\`\`\`echarts\n${BAR_OPTION}`;
    const { container, rerender } = render(
      <RichContent streaming message={message} />,
    );
    await waitFor(() => expect(init).toHaveBeenCalledTimes(1));
    expect(container.querySelectorAll(".echarts-canvas")).toHaveLength(1);
    expect(screen.getByRole("status")).toHaveTextContent("正在绘制图表…");

    rerender(<RichContent streaming={false} message={message} />);
    await waitFor(() => expect(init).toHaveBeenCalledTimes(2));
    expect(container.querySelectorAll(".echarts-canvas")).toHaveLength(2);
  });

  test("shows a streaming placeholder for an incomplete fence and falls back when finished", async () => {
    runtimeMock.loadECharts.mockResolvedValue(makeLibrary().library);
    const partial = '```echarts\n{"title":{"text":"Streaming"},"series":[{"type":"bar","data":[1,';
    const { container, rerender } = render(
      <RichContent streaming message={partial} />,
    );
    expect(screen.getByRole("status")).toHaveTextContent("正在绘制图表…");
    expect(screen.queryByRole("alert")).toBeNull();

    rerender(<RichContent streaming={false} message={partial} />);
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent(
        "图表配置不是有效的 JSON",
      ),
    );
    expect(container.querySelector(".echarts-error-source")?.textContent).toContain(
      '"type":"bar"',
    );
    expect(screen.getByRole("button", { name: "复制代码" })).toBeInTheDocument();
  });

  test("renders echarts code blocks and artifacts, toggling source preview", async () => {
    const user = userEvent.setup();
    const { library, init } = makeLibrary();
    runtimeMock.loadECharts.mockResolvedValue(library);
    const { container } = render(
      <>
        <RichContent message={`\`\`\`echarts\n${BAR_OPTION}\n\`\`\``} />
        <ArtifactPreview
          artifact={{
            id: "chart",
            name: "chart.json",
            kind: "echarts",
            content: BAR_OPTION,
            source: "测试",
          }}
        />
      </>,
    );
    await waitFor(() => expect(init).toHaveBeenCalledTimes(2));

    await user.click(screen.getByRole("button", { name: "查看源码" }));
    expect(container.querySelector(".code-block pre code")?.textContent).toBe(
      BAR_OPTION,
    );
    expect(container.querySelector(".code-block .echarts-canvas")).toBeNull();
    await user.click(screen.getByRole("button", { name: "预览" }));
    await waitFor(() =>
      expect(container.querySelector(".code-block .echarts-canvas")).toBeTruthy(),
    );

    await user.click(screen.getByRole("tab", { name: "源码" }));
    expect(container.querySelector(".artifact-preview .artifact-source")).toBeTruthy();
  });

  test("shows a load failure fallback and retries on demand", async () => {
    const user = userEvent.setup();
    runtimeMock.loadECharts.mockRejectedValueOnce(new Error("offline"));
    const { library, init } = makeLibrary();
    render(<EChartsDiagram source={BAR_OPTION} />);
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent(
        "图表组件加载失败",
      ),
    );

    runtimeMock.loadECharts.mockResolvedValueOnce(library);
    await user.click(screen.getByRole("button", { name: "重试" }));
    await waitFor(() => expect(init).toHaveBeenCalledTimes(1));
  });

  test("shows a render failure fallback and does not load ECharts for invalid JSON", async () => {
    runtimeMock.loadECharts.mockResolvedValue({
      init: vi.fn(() => {
        throw new Error("render failed");
      }),
      registerTheme: vi.fn(),
    });
    const { rerender } = render(<EChartsDiagram source={BAR_OPTION} />);
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("图表渲染失败"),
    );

    runtimeMock.loadECharts.mockClear();
    rerender(<EChartsDiagram source="{invalid" />);
    expect(screen.getByRole("alert")).toHaveTextContent("图表配置不是有效的 JSON");
    expect(runtimeMock.loadECharts).not.toHaveBeenCalled();
  });

  test("CodeBlock accepts an explicit echarts filename and previews it", async () => {
    const { library, init } = makeLibrary();
    runtimeMock.loadECharts.mockResolvedValue(library);
    const { container } = render(
      <CodeBlock language="echarts" source={BAR_OPTION} filePath="charts/sales.json" />,
    );
    expect(container.querySelector(".code-toolbar-file")?.textContent).toBe(
      "sales.json",
    );
    await waitFor(() => expect(init).toHaveBeenCalledTimes(1));
    expect(container.querySelector(".echarts-canvas")).toBeTruthy();
  });
});
