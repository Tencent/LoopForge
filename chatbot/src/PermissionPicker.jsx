import React, { useEffect, useId, useRef } from "react";
import { createPortal } from "react-dom";
import HarnessIcon from "./HarnessIcon";
import { usePickerPosition } from "./usePickerPosition";
import { usePanelPresence } from "./usePanelPresence";
import "./permission-picker.css";

const modes = [
  { id: "confirm", icon: "gate", label: "请求批准", detail: "工作区文件和命令自动执行；平台写入由你确认，外部工具写入需要授权。" },
  { id: "assisted", icon: "confirmation-check", label: "帮我批准", detail: "工作区文件和命令自动执行；AI 独立审查平台及外部操作并直接放行或拒绝，无需人工确认。" },
  { id: "auto", icon: "priority-bolt", label: "完全权限", tone: "danger", detail: "工作区文件和命令自动执行；平台及外部操作使用当前账号权限直接执行。" },
];

export function normalizeApprovalMode(value) {
  return modes.some((mode) => mode.id === value) ? value : "confirm";
}

// `glyph` is a rendered brand mark. Options that only set `icon` keep the Harness icon.
export default function PermissionPicker({ value, onSelect, open: requestedOpen, disabled = false, onOpenChange, label = "操作确认方式", icon, options = modes, placeholder }) {
  const open = requestedOpen && !disabled;
  const trigger = useRef(null);
  const panel = useRef(null);
  const initialFocus = useRef(null);
  const callbacks = useRef(null);
  callbacks.current = { onSelect, onOpenChange };
  const identity = `permission-picker-${useId().replaceAll(":", "")}`;
  const presence = usePanelPresence(open, 160);
  const current = options.find((mode) => mode.id === value) || (placeholder ? null : options[0]);

  const position = usePickerPosition({
    trigger, panel, callbacks, open, mounted: presence.mounted,
    kind: "permission", count: options.length,
  });

  useEffect(() => {
    if (!open || !presence.mounted) return;
    const frame = requestAnimationFrame(() => {
      const items = [...(panel.current?.querySelectorAll('[role="menuitemradio"]') || [])];
      const selected = initialFocus.current === "first" ? items[0] :
        initialFocus.current === "last" ? items.at(-1) :
          items.find((item) => item.getAttribute("aria-checked") === "true") || items[0];
      initialFocus.current = null;
      selected?.focus({ preventScroll: true });
    });
    return () => cancelAnimationFrame(frame);
  }, [open, presence.mounted]);

  function close(returnFocus = false) {
    if (returnFocus) trigger.current?.focus({ preventScroll: true });
    callbacks.current.onOpenChange(false);
  }
  function choose(option) {
    if (option.disabled) return;
    callbacks.current.onSelect(option.id);
    close(true);
  }
  function keyDown(event) {
    if (event.isComposing || event.nativeEvent?.isComposing) return;
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      close(true);
      return;
    }
    if (event.key === "Tab") {
      // Continue from the trigger's place in the composer, not the body portal.
      trigger.current?.focus({ preventScroll: true });
      close();
      return;
    }
    if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) return;
    const items = [...(panel.current?.querySelectorAll('[role="menuitemradio"]') || [])];
    if (!items.length) return;
    event.preventDefault();
    const index = items.indexOf(document.activeElement);
    const next = event.key === "Home" ? 0 : event.key === "End" ? items.length - 1 :
      index < 0 ? (event.key === "ArrowDown" ? 0 : items.length - 1) :
        (index + (event.key === "ArrowDown" ? 1 : -1) + items.length) % items.length;
    items[next].focus({ preventScroll: true });
    items[next].scrollIntoView({ block: "nearest" });
  }

  return (
    <div className="permission-picker-anchor">
      <button
        ref={trigger}
        type="button"
        disabled={disabled}
        className="permission-selector"
        data-tone={current?.tone}
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={identity}
        onClick={() => onOpenChange(!open)}
        onKeyDown={(event) => {
          if (["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) {
            if (open && presence.mounted) keyDown(event);
            else {
              event.preventDefault();
              initialFocus.current = ["ArrowUp", "End"].includes(event.key) ? "last" : "first";
              onOpenChange(true);
            }
          } else if (open && ["Escape", "Tab"].includes(event.key)) keyDown(event);
        }}
      >
        {current?.glyph || <HarnessIcon name={icon || current?.icon || "terminal"} size={16} aria-hidden="true" />}
        <span>{current?.label || placeholder}</span>
        <HarnessIcon name="chevron-down" size={12} aria-hidden="true" />
      </button>
      {presence.mounted ? createPortal(
        <div
          ref={panel}
          id={identity}
          className="permission-menu"
          role="menu"
          aria-label={label}
          aria-hidden={!open || undefined}
          inert={!open}
          data-phase={presence.phase}
          data-placement={position.placement}
          style={{ top: position.top, left: position.left, width: position.width, maxHeight: position.maxHeight }}
          onKeyDown={keyDown}
        >
          {options.map((mode) => (
            <button
              type="button"
              key={mode.id}
              className="permission-menu-option"
              data-tone={mode.tone}
              role="menuitemradio"
              aria-label={mode.label}
              aria-describedby={`${identity}-${mode.id}-detail`}
              aria-checked={mode.id === current?.id}
              aria-disabled={mode.disabled || undefined}
              tabIndex={mode.id === current?.id ? 0 : -1}
              onClick={() => choose(mode)}
            >
              {mode.glyph || <HarnessIcon name={mode.icon} size={16} aria-hidden="true" />}
              <span className="permission-menu-copy">
                <strong>{mode.label}</strong>
                <small id={`${identity}-${mode.id}-detail`}>{mode.detail}</small>
              </span>
              <span className="permission-menu-check" aria-hidden="true">
                {mode.id === current?.id ? <HarnessIcon name="check" size={14} interactive={false} aria-hidden="true" /> : null}
              </span>
            </button>
          ))}
        </div>, document.body,
      ) : null}
    </div>
  );
}
