import React from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import { language, t } from "./i18n.js";
import SopDesigner from "./SopDesigner";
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
import "../../web/app/sliding-tabs.css";
document.documentElement.lang = language() === "en" ? "en" : "zh-CN";
document.title = t("LoopForge 工作台", "LoopForge Workbench");

class Boundary extends React.Component {
  state = { error: null };
  static getDerivedStateFromError(error) {
    return { error };
  }
  render() {
    return this.state.error ? (
      <div className="fatal-error">
        <h1>{t("工作台暂时无法打开", "The workbench is temporarily unavailable")}</h1>
        <p>{this.state.error.message}</p>
        <button onClick={() => location.reload()}>{t("重新加载", "Reload")}</button>
      </div>
    ) : (
      this.props.children
    );
  }
}
createRoot(document.getElementById("root")).render(
  <Boundary>
    {isDesignerSurface(location.search) ? <SopDesigner /> : <App />}
  </Boundary>,
);
