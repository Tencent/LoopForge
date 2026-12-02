import React, { useState, useRef } from "react";
import { t } from "./i18n.js";
import { createRoot } from "react-dom/client";
import { flushSync } from "react-dom";
import ReferenceInput from "./ReferenceInput";
import inputStyles from "./reference-input.css?inline";
import mentionStyles from "./mention-context.css?inline";
import iconStyles from "./harness-icons.css?inline";
import styles from "./prompt-editor.css?inline";

function PromptEditor({ value, onChange, onError }) {
  const [mention, setMention] = useState(null);
  const input = useRef(null),
    editor = useRef(null);
  return (
    <div className="chat-shell schedule-prompt-shell">
      <label htmlFor="schedule-prompt">{t("提示词", "Prompt")}</label>
      <div
        className="composer"
        onKeyDown={(event) => {
          if (event.key === "Escape") editor.current?.keyDown(event);
        }}
      >
        <ReferenceInput
          ref={editor}
          editorRef={input}
          projectId={value.projectId}
          text={value.text}
          references={value.references || []}
          showReferenceChips={false}
          mention={mention}
          referencesReadOnly={value.readOnly}
          onMentionChange={setMention}
          onChange={onChange}
          onError={onError}
          textareaProps={{
            id: "schedule-prompt",
            "aria-label": t("提示词", "Prompt"),
            "aria-describedby": "schedule-prompt-hint",
            rows: 4,
            placeholder:
              t("到点后助手要做的事，原文执行。例如：给能确定仓库的 backlog 绑仓库；没把握的标 ignored。", "What the assistant should do when scheduled, executed as written. For example: link backlog items to repositories when certain; mark uncertain ones as ignored."),
            readOnly: value.readOnly,
            required: !value.readOnly,
          }}
        />
        <footer className="prompt-toolbar">
          {value.readOnly ? (
            <span>{t("提示词和引用资产由共享任务版本维护", "The prompt and referenced assets are maintained by the shared task version.")}</span>
          ) : (
            <button
              type="button"
              aria-haspopup="dialog"
              aria-expanded={!!mention}
              onClick={(event) =>
                editor.current.openReferences(event.currentTarget)
              }
            >
              {t("＋ 引用项目资产", "＋ Reference project assets")}
            </button>
          )}
        </footer>
      </div>
      <p id="schedule-prompt-hint" className="schedule-field-hint">
        {t("到点以与主页 AI 对话相同的完全权限执行提示词，可按需读写平台、启动 LOOP、操作工作区及浏览器。", "At the scheduled time, the prompt runs with the same full permissions as the main AI chat. It can read and write platform data, start LOOPs, and operate the workspace and browser as needed.")}
      </p>
    </div>
  );
}

// A small adapter lets the native settings form mount exactly the same React
// editor as the workbench, without importing the conversation application.
export function mountPromptEditor(host, { value, onChange, onError }) {
  const shadow =
    host.shadowRoot ||
    host.attachShadow({ mode: "open", delegatesFocus: true });
  shadow.replaceChildren();
  const style = document.createElement("style"),
    container = document.createElement("div");
  style.textContent = inputStyles + mentionStyles + iconStyles + styles;
  shadow.append(style, container);
  const root = createRoot(container);
  let current = value,
    revision = 0,
    destroyed = false;
  function paint() {
    root.render(
      <PromptEditor
        key={revision}
        value={current}
        onError={onError}
        onChange={(draft) => {
          current = { ...current, ...draft };
          paint();
          onChange(draft);
        }}
      />,
    );
  }
  flushSync(paint);
  return {
    setValue(next) {
      if (destroyed) return;
      if (next.projectId !== current.projectId || next.scope !== current.scope)
        revision++;
      current = next;
      flushSync(paint);
    },
    getValue() {
      return current;
    },
    focus() {
      shadow.querySelector("textarea")?.focus();
    },
    destroy() {
      destroyed = true;
      root.unmount();
      shadow.replaceChildren();
    },
  };
}
window.LoopForgePromptEditor = { mount: mountPromptEditor };
window.dispatchEvent(new Event("loopforge-prompt-editor-ready"));
