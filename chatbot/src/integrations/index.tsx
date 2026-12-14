import { createRoot } from "react-dom/client";
import type { Host } from "../workspace/client";
import { Connections } from "./Connections";
export { openTracker } from "./TrackerDialog";

export function mount(container: HTMLElement, host: Host) {
  const root = createRoot(container);
  const render = (current: Host) =>
    root.render(<Connections key={current.active} host={current} />);
  render(host);
  return { render, dispose: () => root.unmount() };
}
