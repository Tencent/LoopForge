import { createRoot } from "react-dom/client";
import type { Host } from "./client";
import { Squad } from "./Squad";
import { Plugins } from "./Plugins";
import { Overview } from "./Overview";

export function mount(container: HTMLElement, host: Host) {
  const root = createRoot(container);
  const render = (host: Host) =>
    root.render(
      host.page === "plugins" ? (
        <Plugins host={host} />
      ) : host.squad !== undefined ? (
        <Squad host={host} key={host.active} />
      ) : (
        <Overview host={host} />
      ),
    );
  render(host);
  return { render, dispose: () => root.unmount() };
}

export { mountMemories } from "./AssistantMemories";
