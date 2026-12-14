import React, { useEffect, useRef, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import { SelectMenu } from "./ui";
import {
  executionLocked,
  type Machine,
  type Placement,
} from "./execution-target";
import { sandboxDriverPresentation } from "./SandboxPicker";
import { uiText } from "./display-copy.js";
import "./execution-machine-picker.css";

type MachinePickerState = Placement & {
  user?: { id: number; isGuest?: boolean };
  machines?: Machine[];
  availableMachines?: Machine[];
  machinesReady?: boolean;
  machineSaving?: boolean;
  machineError?: string;
  local?: boolean;
  refreshMachines?: () => Promise<void>;
  selectMachine: (id: string) => Promise<boolean>;
};

export default function ExecutionMachinePicker({
  chat,
  onManage,
}: {
  chat: MachinePickerState;
  onManage?: () => void;
}) {
  const trigger = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const locked = executionLocked(chat.session);
  const disabled = !!(
    chat.busy ||
    chat.machineSaving ||
    chat.readOnly ||
    chat.local ||
    !chat.user ||
    chat.user.isGuest
  );
  useEffect(() => {
    if (disabled || locked) setOpen(false);
  }, [disabled, locked]);

  const execution = chat.session?.executionTarget;
  const runnerId = locked
    ? execution?.pool === "cloud"
      ? ""
      : execution?.runnerId || ""
    : chat.defaultRunnerId || "";
  const machine = chat.machines?.find((row) => row.id === runnerId);
  const known = locked ? !!execution : chat.machinesReady;
  const loadError = locked ? "" : chat.machineError;
  const label = !known
    ? loadError
      ? "执行机器加载失败"
      : "加载执行机器…"
    : runnerId
      ? machine?.name || runnerId
      : "LoopForge 云端";
  const named = known && !!runnerId;
  const online =
    known &&
    (runnerId
      ? machine?.status === "online"
      : chat.cloudPool?.configured
        ? chat.cloudPool.online > 0
        : true);
  const location = !known
    ? ""
    : runnerId
      ? uiText(
          "由 Runner 在所选机器上执行",
          "Runs via Runner on the selected machine",
        )
      : uiText(
          "由平台托管的执行环境运行",
          "Runs in the platform-managed execution environment",
        );
  const title = locked
    ? loadError ||
      uiText(
        `${location}。会话已绑定到 ${label}。`,
        `${location}. Conversation is bound to ${label}.`,
      )
    : chat.machineError ||
      uiText(
        `${location ? location + "。" : ""}发送首条消息后固定执行位置。`,
        `${location ? location + ". " : ""}Execution location locks after the first message.`,
      );
  const sandbox = chat.workspaceSandbox;
  const sandboxType = sandboxDriverPresentation(sandbox?.driver);
  const sandboxLabel = sandbox?.id ? `${sandboxType.label}-${sandbox.id}` : "";

  if (locked)
    return (
      <span
        className={`machine-context machine-fixed${sandboxLabel ? " has-sandbox" : ""}`}
      >
        <span className="machine-name" title={title}>
          <HarnessIcon name="server" size={13} interactive={false} />
          <span data-i18n-skip={named ? "" : undefined}>{label}</span>
          <HarnessIcon name="lock" size={11} interactive={false} />
        </span>
        {sandboxLabel ? (
          <span className="machine-sandbox" title={sandboxLabel}>
            <HarnessIcon
              name={sandboxType.icon}
              size={13}
              interactive={false}
            />
            <span data-i18n-skip="">{sandbox?.id}</span>
          </span>
        ) : null}
      </span>
    );

  const options = chat.machinesReady
    ? [
        {
          id: "",
          label: "LoopForge 云端",
          system: true,
          icon: "server",
          description: chat.cloudPool?.configured
            ? chat.cloudPool.online > 0
              ? uiText(
                  `${chat.cloudPool.online} 台支持对话`,
                  `${chat.cloudPool.online} available for chat`,
                ) +
                (chat.cloudPool.nativeOnly
                  ? uiText(" · 仅轻量隔离", " · Native only")
                  : "")
              : uiText(
                  "暂无支持对话的在线机器",
                  "No online machines available for chat",
                )
            : uiText("由平台分配和托管", "Managed by the platform"),
        },
        ...(chat.availableMachines || []).map((row) => ({
          id: row.id,
          label: row.name || row.id,
          icon: "monitor",
          description: [
            row.ownerUserId && row.ownerUserId !== chat.user?.id
              ? "项目共享"
              : "",
            row.status === "online" ? "在线" : "离线，执行前需启动",
          ]
            .filter(Boolean)
            .join(" · "),
        })),
      ]
    : [];

  return (
    <span className="menu-anchor machine-context">
      <button
        ref={trigger}
        type="button"
        className="context-pill machine-picker"
        title={title}
        aria-label={`执行机器：${label}`}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-busy={chat.machineSaving || undefined}
        disabled={disabled}
        onClick={() => {
          if (!open) void chat.refreshMachines?.();
          setOpen(!open);
        }}
      >
        <HarnessIcon name="server" size={13} interactive={false} />
        <span data-i18n-skip={named ? "" : undefined}>{label}</span>
        <i
          className={`connection-dot${online ? " online" : ""}`}
          aria-hidden="true"
        />
        <HarnessIcon name="chevron-down" size={12} interactive={false} />
      </button>
      <SelectMenu
        open={open}
        label="会话执行机器"
        value={chat.defaultRunnerId || ""}
        options={options}
        onSelect={(id: string) => void chat.selectMachine(id)}
        onClose={() => setOpen(false)}
        anchorRef={trigger}
        searchable
        emptyText={
          chat.machinesReady
            ? "没有匹配的执行机器"
            : chat.machineError
              ? "执行机器加载失败，请重试"
              : "正在加载执行机器"
        }
        actions={[
          {
            id: "refresh-machines",
            label: chat.machineError ? "重新加载" : "刷新机器列表",
            icon: "refresh",
            onSelect: chat.refreshMachines,
          },
          ...(onManage
            ? [
                {
                  id: "manage-machines",
                  label: "管理执行机器",
                  icon: "settings",
                  onSelect: onManage,
                },
              ]
            : []),
        ]}
      />
    </span>
  );
}
