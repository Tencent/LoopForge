import { chatT } from "./locale";
import React, { useEffect, useRef, useState } from "react";
import HarnessIcon from "./HarnessIcon";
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
  const machineLabel = !known
    ? loadError
      ? chatT("执行机器加载失败", "Không tải được máy thực thi")
      : chatT("加载执行机器…", "Đang tải máy thực thi…")
    : runnerId
      ? machine?.name || runnerId
      : chatT("LoopForge 云端", "Đám mây LoopForge");
  const label = known && loadError
    ? `${machineLabel} · ${chatT("需检查", "Cần kiểm tra", "Check required")}`
    : machineLabel;
  const named = known && !!runnerId;
  const online =
    known && !loadError &&
    (runnerId
      ? machine?.status === "online"
      : chat.cloudPool?.configured
        ? chat.cloudPool.online > 0
        : true);
  const location = !known ? "" : runnerId
    ? chatT("由 Runner 在所选机器上执行", "Thực thi bằng Runner trên máy đã chọn", "Runs on the selected machine through a Runner")
    : chatT("由平台托管的执行环境运行", "Chạy trong môi trường do nền tảng quản lý", "Runs in a platform-managed environment");
  const title = locked
    ? loadError || chatT(
      `${location}。会话已绑定到 ${label}。`,
      `${location}. Cuộc trò chuyện đã gắn với ${label}.`,
      `${location}. Conversation pinned to ${label}.`,
    )
    : chat.machineError || chatT(
      `${location ? location + "。" : ""}发送首条消息后固定执行位置。`,
      `${location ? location + ". " : ""}Vị trí thực thi được cố định sau tin nhắn đầu tiên.`,
      `${location ? location + ". " : ""}Execution location becomes fixed after the first message.`,
    );
  const sandbox = chat.workspaceSandbox;
  const sandboxType = sandboxDriverPresentation(sandbox?.driver);
  const sandboxLabel = sandbox?.id ? `${sandboxType.label}-${sandbox.id}` : "";

  if (locked)
    return (
      <span className={`machine-context machine-fixed${sandboxLabel ? " has-sandbox" : ""}`}>
        <span className="machine-name" title={title}>
          <HarnessIcon name="server" size={13} interactive={false} />
          <span data-i18n-skip={named ? "" : undefined}>{label}</span>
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
          label: chatT("LoopForge 云端", "Đám mây LoopForge"),
          system: true,
          icon: "server",
          description:
            chat.cloudPool?.configured && !chat.cloudPool.online
              ? chatT("暂无在线机器", "Chưa có máy trực tuyến")
              : chatT("由平台分配和托管", "Nền tảng phân bổ và quản lý", "Platform-assigned and managed"),
        },
        ...(chat.availableMachines || []).map((row) => ({
          id: row.id,
          label: row.name || row.id,
          icon: "monitor",
          description: [
            row.ownerUserId && row.ownerUserId !== chat.user?.id ? chatT("项目共享", "Chia sẻ dự án", "Project shared") : "",
            row.status === "online" ? chatT("在线", "Trực tuyến") : chatT("离线，执行前需启动", "Ngoại tuyến, cần khởi động trước khi thực thi"),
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
        aria-label={chatT(`执行机器：${label}`, `Máy thực thi: ${label}`)}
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
        label={chatT("会话执行机器", "Máy thực thi cuộc trò chuyện")}
        value={chat.defaultRunnerId || ""}
        options={options}
        onSelect={(id) => void chat.selectMachine(id)}
        onClose={() => setOpen(false)}
        anchorRef={trigger}
        searchable
        emptyText={
          chat.machinesReady
            ? chatT("没有匹配的执行机器", "Không có máy thực thi phù hợp")
            : chat.machineError
              ? chatT("执行机器加载失败，请重试", "Không tải được máy thực thi, hãy thử lại")
              : chatT("正在加载执行机器", "Đang tải máy thực thi")
        }
        actions={[
          {
            id: "refresh-machines",
            label: chat.machineError ? chatT("重新加载", "Tải lại") : chatT("刷新机器列表", "Làm mới danh sách máy"),
            icon: "refresh",
            onSelect: chat.refreshMachines,
          },
          ...(onManage
            ? [
                {
                  id: "manage-machines",
                  label: chatT("管理执行机器", "Quản lý máy thực thi"),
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
