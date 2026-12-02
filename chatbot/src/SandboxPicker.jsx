import React, { useEffect, useRef, useState } from "react";
import { SelectMenu } from "./ui";
import HarnessIcon from "./HarnessIcon";
import { t } from "./i18n.js";
import "./sandbox-picker.css";

const SANDBOX_KINDS = ["docker", "native"];
function sandboxKindLabel(kind) {
  return kind === "docker" ? "Docker" : t("系统轻量隔离", "Lightweight system isolation");
}

export function sandboxDriverPresentation(driver) {
  if (driver === "" || driver === "docker") return { label: sandboxKindLabel("docker"), icon: "sandbox-container" };
  if (["native", "seatbelt", "bwrap"].includes(driver)) return { label: sandboxKindLabel("native"), icon: "sandbox-shield" };
  return { label: driver || t("未知类型", "Unknown type"), icon: "terminal" };
}

function sandboxKind(sandbox) {
  return !sandbox.driver || sandbox.driver === "docker" ? "docker" : "native";
}

export function conversationSandboxOptions(sandboxes, project, selected = "") {
  const available = (sandboxes || [])
    .filter((s) => s.projectId === project?.id || s.shared)
    .sort((a, b) => SANDBOX_KINDS.indexOf(sandboxKind(a)) - SANDBOX_KINDS.indexOf(sandboxKind(b)));
  const options = [
    { value: "", label: t("由 Agent 选择", "Let the agent choose") },
    ...available.map((s) => ({ value: s.id, label: s.name || s.id, kind: sandboxKind(s) })),
  ];
  if (selected && !available.some((s) => s.id === selected)) {
    options.push({
      value: selected,
      label: `${t("环境已不可用", "Environment unavailable")} · ${selected}`,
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
        title={t("任务会话使用任务的运行环境。", "Task conversations use the task's execution environment.")}
      >
        <HarnessIcon name="lock" size={12} interactive={false} />
        <span>{chat.workspaceSandbox?.name || t("任务运行环境", "Task execution environment")}</span>
      </span>
    );
  }
  const project = chat.projects.find((p) => p.id === chat.projectId);
  const options = conversationSandboxOptions(
    chat.sandboxes,
    project,
    chat.sandboxProfileId,
  );
  const label =
    options.find((o) => o.value === chat.sandboxProfileId)?.label ||
    options[0].label;
  const menuOptions = options
    .filter((o) => !o.disabled)
    .map((o) => ({
      id: o.value,
      label: o.label,
      description: o.value ? sandboxKindLabel(o.kind) : t("按 AI 助手设置里倾向的沙箱和任务需要自动选择", "Select automatically based on the AI assistant's preferred sandbox and the task's needs"),
      icon: o.value ? "terminal" : "folder",
    }));
  return (
    <span className="menu-anchor sandbox-context" title={label}>
      <button
        ref={trigger}
        type="button"
        className="context-pill sandbox-picker"
        aria-label={`${t("运行环境：", "Execution environment: ")}${label}`}
        aria-haspopup="listbox"
        aria-expanded={open}
        disabled={disabled}
        onClick={() => setOpen(!open)}
      >
        <HarnessIcon name="terminal" size={13} interactive={false} />
        <span>{label}</span>
        <HarnessIcon name="chevron-down" size={12} interactive={false} />
      </button>
      <SelectMenu
        open={open}
        label={t("沙箱", "Sandbox")}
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
                  label: t("新增沙箱", "Add sandbox"),
                  icon: "plus",
                  onSelect: onCreate,
                },
              ]
            : []
        }
      />
    </span>
  );
}
