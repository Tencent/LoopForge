import { chatT } from "./locale";
import React, { useEffect, useRef, useState } from "react";
import { SelectMenu } from "./ui";
import HarnessIcon from "./HarnessIcon";
import "./sandbox-picker.css";

const SANDBOX_KINDS = ["docker", "native"];
// Only render platform-owned, unchanged seed names in the current language.
// Custom sandbox names, IDs and CLI-produced text are user data, not UI copy.
const PLATFORM_SANDBOX_NAMES = {
  "Docker 隔离沙箱": ["Sandbox cách ly bằng Docker", "Docker sandbox"],
  "通用后端容器沙箱": ["Sandbox Docker cho backend dùng chung", "Shared backend Docker sandbox"],
};
function platformSandboxName(sandbox) {
  const name = sandbox?.name || sandbox?.id || "";
  const seed = sandbox?.id === "generic-docker" &&
    (!sandbox.projectId || sandbox.projectId === "platform") &&
    PLATFORM_SANDBOX_NAMES[name];
  return seed ? chatT(name, ...seed) : name;
}
function sandboxKindLabel(kind) {
  return kind === "native"
    ? chatT("系统轻量隔离", "Cô lập nhẹ ở cấp hệ điều hành", "Lightweight system isolation")
    : "Docker";
}
export function sandboxDriverPresentation(driver) {
  if (driver === "" || driver === "docker") return { label: "Docker", icon: "sandbox-container" };
  if (["native", "seatbelt", "bwrap"].includes(driver)) return { label: sandboxKindLabel("native"), icon: "sandbox-shield" };
  return { label: driver || chatT("未知类型", "Loại chưa xác định", "Unknown type"), icon: "terminal" };
}

function sandboxKind(sandbox) {
  return !sandbox.driver || sandbox.driver === "docker" ? "docker" : "native";
}

export function conversationSandboxOptions(sandboxes, project, selected = "") {
  const available = (sandboxes || [])
    .filter((s) => s.projectId === project?.id || s.shared)
    .sort((a, b) => SANDBOX_KINDS.indexOf(sandboxKind(a)) - SANDBOX_KINDS.indexOf(sandboxKind(b)));
  const options = [
    { value: "", label: chatT("由 Agent 选择", "Để tác tử chọn", "Let Agent choose") },
    ...available.map((s) => ({
      value: s.id,
      label: platformSandboxName(s),
      kind: sandboxKind(s),
      system: s.id === "generic-docker" && (!s.projectId || s.projectId === "platform"),
    })),
  ];
  if (selected && !available.some((s) => s.id === selected)) {
    options.push({
      value: selected,
      label: chatT(`环境已不可用 · ${selected}`, `Môi trường không còn khả dụng · ${selected}`, `Environment unavailable · ${selected}`),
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
        title={chatT("任务会话使用任务的运行环境。", "Cuộc trò chuyện tác vụ dùng môi trường thực thi của tác vụ.", "Task conversations use the task execution environment.")}
      >
        <HarnessIcon name="lock" size={12} interactive={false} />
        <span data-i18n-skip={chat.workspaceSandbox?.name ? "" : undefined}>
          {chat.workspaceSandbox?.name
            ? platformSandboxName(chat.workspaceSandbox)
            : chatT("任务运行环境", "Môi trường thực thi tác vụ", "Task execution environment")}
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
      system: !o.value || o.system,
      description: o.value ? sandboxKindLabel(o.kind) : chatT("按 AI 助手设置里倾向的沙箱和任务需要自动选择", "Tự chọn theo sandbox ưu tiên trong cài đặt trợ lý AI và nhu cầu tác vụ", "Select automatically based on preferred sandbox and task needs"),
      icon: o.value ? "terminal" : "folder",
    }));
  return (
    <span className="menu-anchor sandbox-context" title={label} data-i18n-skip-attrs={named ? "title" : undefined}>
      <button
        ref={trigger}
        type="button"
        className="context-pill sandbox-picker"
        aria-label={chatT(`运行环境：${label}`, `Môi trường thực thi: ${label}`, `Execution environment: ${label}`)}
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
        label={chatT("沙箱", "Sandbox", "Sandbox")}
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
                  label: chatT("新增沙箱", "Thêm sandbox", "Add sandbox"),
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
