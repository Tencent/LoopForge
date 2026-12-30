import React, { useEffect, useRef, useState } from "react";
import { SelectMenu } from "./ui";
import HarnessIcon from "./HarnessIcon";
import { displayCopy, isEnglishUI, uiText } from "./display-copy.js";
import "./sandbox-picker.css";

const SANDBOX_KINDS = ["microsandbox", "docker", "native"];
const SANDBOX_KIND_LABELS = {
  microsandbox: "Microsandbox",
  docker: "Docker",
  native: "系统轻量隔离",
};

export function sandboxDriverPresentation(driver) {
  if (driver === "microsandbox") return { label: SANDBOX_KIND_LABELS.microsandbox, icon: "layers" };
  if (driver === "" || driver === "docker") return { label: SANDBOX_KIND_LABELS.docker, icon: "sandbox-container" };
  if (["native", "seatbelt", "bwrap"].includes(driver)) return { label: SANDBOX_KIND_LABELS.native, icon: "sandbox-shield" };
  return { label: driver || "未知类型", icon: "terminal" };
}

function sandboxKind(sandbox) {
  const driver = sandbox?.driver || "";
  if (driver === "microsandbox") return "microsandbox";
  if (!driver || driver === "docker") return "docker";
  if (["native", "seatbelt", "bwrap"].includes(driver)) return "native";
  return driver;
}

function sandboxGroupRank(sandbox) {
  const idx = SANDBOX_KINDS.indexOf(sandboxKind(sandbox));
  return idx === -1 ? SANDBOX_KINDS.length : idx;
}

function sandboxDisplayName(sandbox) {
  const name = sandbox?.name || sandbox?.id;
  if (sandbox?.id === "generic-docker" && (name === "Docker 隔离沙箱" || name === "通用后端容器沙箱")) {
    if (isEnglishUI()) return "Docker sandbox";
    const translated = displayCopy("Docker 隔离沙箱");
    return translated !== "Docker 隔离沙箱" ? translated : name;
  }
  return name;
}

export function conversationSandboxOptions(sandboxes, project, selected = "") {
  const available = (sandboxes || [])
    .filter((s) => s.projectId === project?.id || s.shared)
    .map((s, index) => ({ s, index }))
    .sort((a, b) => (sandboxGroupRank(a.s) - sandboxGroupRank(b.s)) || (a.index - b.index))
    .map(({ s }) => s);
  const options = [
    { value: "", label: "由 Agent 选择", kind: "auto" },
    ...available.map((s) => {
      const kind = sandboxKind(s);
      const label = sandboxDisplayName(s);
      return {
        value: s.id,
        label: s.shared && s.projectId && s.projectId !== project?.id ? `${label}（共享）` : label,
        driver: s.driver,
        kind,
        ...(SANDBOX_KIND_LABELS[kind] ? { section: SANDBOX_KIND_LABELS[kind] } : {}),
      };
    }),
  ];
  if (selected && !available.some((s) => s.id === selected)) {
    options.push({
      value: selected,
      label: uiText(`环境已不可用 · ${selected}`, `Environment unavailable · ${selected}`),
      disabled: true,
    });
  }
  return options;
}

export default function SandboxPicker({ chat, onCreate }) {
  const trigger = useRef(null);
  const [open, setOpen] = useState(false);
  const disabled = !!(
    chat.busy ||
    chat.sandboxBusy ||
    chat.readOnly
  );
  useEffect(() => {
    if (disabled) setOpen(false);
  }, [disabled]);
  if (!chat.projectId) return null;
  if (chat.sandboxLocked) {
    return (
      <span
        className="sandbox-context sandbox-fixed"
        title="任务会话使用任务的运行环境。"
      >
        <HarnessIcon name="lock" size={12} interactive={false} />
        <span data-i18n-skip={chat.workspaceSandbox?.name ? "" : undefined}>
          {sandboxDisplayName(chat.workspaceSandbox) || "任务运行环境"}
        </span>
      </span>
    );
  }
  const project = chat.projects.find((p) => p.id === chat.projectId);
  const options = conversationSandboxOptions(
    chat.sandboxes,
    project,
    chat.sandboxProfileId,
  );
  const selected = options.find((o) => o.value === chat.sandboxProfileId);
  const label = selected?.label || options[0].label;
  const named = !!(selected?.value && !selected.disabled);
  const menuOptions = options
    .filter((o) => !o.disabled)
    .map((o) => ({
      id: o.value,
      label: o.label,
      section: o.section,
      system: !o.value,
      description: o.value ? (SANDBOX_KIND_LABELS[o.kind] || o.kind) : "按 AI 助手设置里倾向的沙箱和任务需要自动选择",
      icon: o.value ? sandboxDriverPresentation(o.driver).icon : "folder",
    }));
  return (
    <span className="sandbox-picker-wrap">
    <span className="menu-anchor sandbox-context" title={label} data-i18n-skip-attrs={named ? "title" : undefined}>
      <button
        ref={trigger}
        type="button"
        className="context-pill sandbox-picker"
        aria-label={`运行环境：${label}`}
        aria-haspopup="listbox"
        aria-expanded={open}
        disabled={disabled}
        onClick={() => setOpen(!open)}
      >
        <HarnessIcon name="terminal" size={13} interactive={false} />
        <span data-i18n-skip={named ? "" : undefined}>{label}</span>
        <HarnessIcon name="chevron-down" size={12} interactive={false} />
      </button>
      <SelectMenu
        open={open}
        label="沙箱"
        value={chat.sandboxProfileId || ""}
        options={menuOptions}
        onSelect={(id) => void chat.selectSandbox(id)}
        onClose={() => setOpen(false)}
        anchorRef={trigger}
        searchable
        actions={
          onCreate
            ? [
                {
                  id: "new-sandbox",
                  label: "新增沙箱",
                  icon: "plus",
                  onSelect: onCreate,
                },
              ]
            : []
        }
      />
    </span>
    {selected?.kind === "microsandbox" ? (
      <span
        className="sandbox-static-hint"
        role="note"
        data-i18n-skip=""
      >
        {uiText("仅支持已就绪的 Microsandbox 执行机器。", "Only ready Microsandbox execution machines are supported.")}
      </span>
    ) : null}
    </span>
  );
}
