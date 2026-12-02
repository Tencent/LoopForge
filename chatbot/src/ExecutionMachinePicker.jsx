import React, { useEffect, useRef, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import { t } from "./i18n.js";
import { SelectMenu } from "./ui";
import { executionLocked } from "./execution-target";
import { sandboxDriverPresentation } from "./SandboxPicker";
import "./execution-machine-picker.css";

export default function ExecutionMachinePicker({ chat, onManage }) {
  const trigger = useRef(null);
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
      ? t("执行机器加载失败", "Failed to load execution machines")
      : t("加载执行机器…", "Loading execution machines…")
    : runnerId
      ? machine?.name || runnerId
      : t("LoopForge 云端", "LoopForge cloud");
  const online =
    known &&
    (runnerId
      ? machine?.status === "online"
      : chat.cloudPool?.configured
        ? chat.cloudPool.online > 0
        : true);
  const location = !known ? "" : runnerId ? t("由 Runner 在所选机器上执行", "Runs on the selected machine via Runner") : t("由平台托管的执行环境运行", "Runs in a platform-managed environment");
  const title = locked
    ? loadError || t(`${location}。会话已绑定到 ${label}。`, `${location}. Session bound to ${label}.`)
    : chat.machineError || t(`${location ? location + "。" : ""}发送首条消息后固定执行位置。`, `${location ? location + ". " : ""}The execution location is fixed after the first message.`);
  const sandbox = chat.workspaceSandbox;
  const sandboxType = sandboxDriverPresentation(sandbox?.driver);
  const sandboxLabel = sandbox?.id ? `${sandboxType.label}-${sandbox.id}` : "";

  if (locked)
    return (
      <span className={`machine-context machine-fixed${sandboxLabel ? " has-sandbox" : ""}`}>
        <span className="machine-name" title={title}>
          <HarnessIcon name="server" size={13} interactive={false} />
          <span>{label}</span>
          <HarnessIcon name="lock" size={11} interactive={false} />
        </span>
        {sandboxLabel ? (
          <span
            className="machine-sandbox"
            title={sandboxLabel}
          >
            <HarnessIcon name={sandboxType.icon} size={13} interactive={false} />
            <span>{sandbox.id}</span>
          </span>
        ) : null}
      </span>
    );

  const options = chat.machinesReady
    ? [
        {
          id: "",
          label: t("LoopForge 云端", "LoopForge cloud"),
          icon: "server",
          description:
            chat.cloudPool?.configured && !chat.cloudPool.online
              ? t("暂无在线机器", "No machines online")
              : t("由平台分配和托管", "Allocated and managed by the platform"),
        },
        ...(chat.availableMachines || []).map((row) => ({
          id: row.id,
          label: row.name || row.id,
          icon: "monitor",
          description: [
            row.ownerUserId && row.ownerUserId !== chat.user?.id ? t("项目共享", "Shared with project") : "",
            row.status === "online" ? t("在线", "Online") : t("离线，执行前需启动", "Offline; start before running"),
          ].filter(Boolean).join(" · "),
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
        aria-label={t(`执行机器：${label}`, `Execution machine: ${label}`)}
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
        <span>{label}</span>
        <i
          className={`connection-dot${online ? " online" : ""}`}
          aria-hidden="true"
        />
        <HarnessIcon name="chevron-down" size={12} interactive={false} />
      </button>
      <SelectMenu
        open={open}
        label={t("会话执行机器", "Session execution machine")}
        value={chat.defaultRunnerId || ""}
        options={options}
        onSelect={(id) => void chat.selectMachine(id)}
        onClose={() => setOpen(false)}
        anchorRef={trigger}
        searchable
        emptyText={
          chat.machinesReady
            ? t("没有匹配的执行机器", "No matching execution machines")
            : chat.machineError
              ? t("执行机器加载失败，请重试", "Failed to load execution machines; try again")
              : t("正在加载执行机器", "Loading execution machines")
        }
        actions={[
          {
            id: "refresh-machines",
            label: chat.machineError ? t("重新加载", "Reload") : t("刷新机器列表", "Refresh machine list"),
            icon: "refresh",
            onSelect: chat.refreshMachines,
          },
          ...(onManage
            ? [
                {
                  id: "manage-machines",
                  label: t("管理执行机器", "Manage execution machines"),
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
