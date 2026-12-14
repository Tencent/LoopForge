import React, { useEffect, useRef, useState } from "react";
import { SelectMenu } from "./ui";
import HarnessIcon from "./HarnessIcon";
import { displayCopy, isEnglishUI, uiText } from "./display-copy.js";
import {
  nativeOnlyCloud,
  type Sandbox,
  type Placement,
} from "./execution-target";
import "./sandbox-picker.css";

type Project = { id: string; defaultSandboxProfileId?: string };
type Option = {
  value: string;
  label: string;
  kind?: "docker" | "native";
  disabled?: boolean;
};
type SandboxChat = Placement & {
  sandboxBusy?: boolean;
  projectId?: string;
  projects: Project[];
  sandboxLocked?: boolean;
  sandboxes: Sandbox[];
  sandboxProfileId?: string;
  selectSandbox: (id: string) => Promise<unknown>;
};

const SANDBOX_KINDS = ["docker", "native"];
const SANDBOX_KIND_LABELS = {
  docker: "Docker",
  native: "系统轻量隔离",
};

export function sandboxDriverPresentation(driver?: string) {
  if (driver === "" || driver === "docker")
    return { label: SANDBOX_KIND_LABELS.docker, icon: "sandbox-container" };
  if (["native", "seatbelt", "bwrap"].includes(driver || ""))
    return { label: SANDBOX_KIND_LABELS.native, icon: "sandbox-shield" };
  return { label: driver || "未知类型", icon: "terminal" };
}

function sandboxKind(sandbox: Sandbox): "docker" | "native" {
  return !sandbox.driver || sandbox.driver === "docker" ? "docker" : "native";
}

function sandboxDisplayName(sandbox?: Sandbox) {
  const name = sandbox?.name || sandbox?.id || "";
  if (
    sandbox?.id === "generic-docker" &&
    (name === "Docker 隔离沙箱" || name === "通用后端容器沙箱")
  ) {
    if (isEnglishUI()) return "Docker sandbox";
    const translated = displayCopy("Docker 隔离沙箱");
    return translated !== "Docker 隔离沙箱" ? translated : name;
  }
  return name;
}

export function conversationSandboxOptions(
  sandboxes: Sandbox[],
  project?: Project,
  selected = "",
  nativeOnly = false,
) {
  const available = (sandboxes || [])
    .filter(
      (s) =>
        (s.projectId === project?.id || s.shared) &&
        (!nativeOnly || s.driver === "native" || s.driver === "bwrap"),
    )
    .sort(
      (a, b) =>
        SANDBOX_KINDS.indexOf(sandboxKind(a)) -
        SANDBOX_KINDS.indexOf(sandboxKind(b)),
    );
  const preferred = project?.defaultSandboxProfileId;
  const profile = available.find((s) => s.id === preferred);
  const label = profile ? sandboxDisplayName(profile) : uiText("环境不可用", "Unavailable");
  const options: Option[] = [
    { value: "", label: preferred ? uiText("项目默认 · " + label, "Project default · " + label) : uiText("由 Agent 选择", "Let the agent choose") },
    ...available.map((s) => ({
      value: s.id,
      label: sandboxDisplayName(s),
      kind: sandboxKind(s),
    })),
  ];
  if (selected && !available.some((s) => s.id === selected)) {
    options.push({
      value: selected,
      label: uiText(
        `环境已不可用 · ${selected}`,
        `Environment unavailable · ${selected}`,
      ),
      disabled: true,
    });
  }
  return options;
}

export default function SandboxPicker({
  chat,
  onCreate,
}: {
  chat: SandboxChat;
  onCreate?: () => void;
}) {
  const trigger = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const disabled = !!(chat.busy || chat.sandboxBusy || chat.readOnly);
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
    nativeOnlyCloud(chat),
  );
  const selected = options.find((o) => o.value === chat.sandboxProfileId);
  const label = selected?.label || options[0].label;
  const named = !!(selected?.value && !selected.disabled);
  const menuOptions = options
    .filter((o) => !o.disabled)
    .map((o) => ({
      id: o.value,
      label: o.label,
      system: !o.value,
      description: o.kind
        ? SANDBOX_KIND_LABELS[o.kind]
        : nativeOnlyCloud(chat)
          ? uiText(
              "当前执行池仅支持轻量隔离",
              "This pool supports native isolation only",
            )
          : project?.defaultSandboxProfileId
            ? uiText("首次打开时使用项目默认环境", "Start in the project's default environment")
            : uiText("根据助手偏好和任务自动选择", "Choose based on the task and assistant preferences"),
      icon: o.value ? "terminal" : "folder",
    }));
  return (
    <span
      className="menu-anchor sandbox-context"
      title={label}
      data-i18n-skip-attrs={named ? "title" : undefined}
    >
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
        onSelect={(id: string) => void chat.selectSandbox(id)}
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
  );
}
