import React from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import SopDesigner from "./SopDesigner";
const SopRunReview = React.lazy(() => import("./SopRunReview"));
import { isDesignerSurface } from "./sop-designer.js";
import "./styles.css";
import "./home.css";
import "./navigation.css";
import "../../web/app/hover-ink.css";
import "../../web/app/hover-ink.js";
import "./hui-tokens.css";
import "../../web/app/hui-controls.css";
import "../../web/app/hui-tooltip.js";
import "./navigation-motion.css";
import "./composer-context.css";
import "./workbench.css";
import "../../web/app/sliding-tabs.css";
class Boundary extends React.Component {
  state = { error: null };
  static getDerivedStateFromError(error) {
    return { error };
  }
  render() {
    return this.state.error ? (
      <div className="fatal-error">
        <h1>工作台暂时无法打开</h1>
        <p>{this.state.error.message}</p>
        <button onClick={() => location.reload()}>重新加载</button>
      </div>
    ) : (
      this.props.children
    );
  }
}
const surface = new URLSearchParams(location.search).get("surface");
createRoot(document.getElementById("root")).render(
  <Boundary>
    {surface === "run-review" ? <React.Suspense fallback={<div role="status">正在打开节点记录…</div>}><SopRunReview /></React.Suspense> : isDesignerSurface(location.search) ? <SopDesigner /> : <App />}
  </Boundary>,
);
