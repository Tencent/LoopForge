import React, { useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { validCustomModelID } from "./engines";
import HarnessIcon from "./HarnessIcon";
import ModelProviderIcon from "./ModelProviderIcon";
import { usePanelPresence } from "./usePanelPresence";
import "./model-picker.css";

const unavailable = (model) => !!(model.disabled || model.unavailable);
const menuWidth = 240;

export default function ModelPicker({ models, connections = [], value, connection: selectedConnection = "", label, open: requestedOpen, disabled = false, onOpenChange, onSelect, onCustomModel, credentialSource, credentialAction }) {
  const canOpen = !disabled && (models.length > 0 || !!onCustomModel || !!credentialAction);
  const open = requestedOpen && canOpen;
  const trigger = useRef(null);
  const panel = useRef(null);
  const search = useRef(null);
  const callbacks = useRef(null);
  callbacks.current = { onOpenChange, onSelect };
  const identity = `model-picker-${useId().replaceAll(":", "")}`;
  const presence = usePanelPresence(open, 180);
  const [query, setQuery] = useState("");
  const [position, setPosition] = useState({ top: 0, left: 0, width: menuWidth, maxHeight: 420, placement: "top" });
  const manual = !!onCustomModel && !models.length;
  const customID = query.trim();
  const searchLabel = manual ? "模型 ID" : "搜索模型";
  const current = models.find((model) => model.id === value);
  const filtered = useMemo(() => {
    const needle = query.trim().toLocaleLowerCase();
    return models.filter((model) => [model.name, model.id, model.family].filter(Boolean).join(" ").toLocaleLowerCase().includes(needle));
  }, [models, query]);
  // A CLI with several connections shows which connection offers which model,
  // and the chosen connection travels with the model so the turn runs on it.
  const groups = useMemo(() => {
    if (connections.length < 2) return null;
    const needle = query.trim().toLocaleLowerCase();
    return connections.map((connection) => ({
      id: connection.id,
      name: connection.name || connection.id,
      models: (connection.models || []).filter((model) =>
        [model.name, model.id, model.family].filter(Boolean).join(" ").toLocaleLowerCase().includes(needle)),
    }));
  }, [connections, query]);
  const matching = groups ? groups.reduce((total, group) => total + group.models.length, 0) : filtered.length;
  // A family label only earns its line when the list mixes vendors, which a
  // gateway connection can; with one vendor the name already says it.
  const families = new Set((groups ? groups.flatMap((group) => group.models) : filtered)
    .map((model) => model.family).filter(Boolean));
  const mixedFamilies = families.size > 1;
  const activeConnection = selectedConnection || connections.find((connection) => connection.default)?.id || connections[0]?.id || "";
  // Grouping already says whose credential a row runs on, so the note is only
  // worth the line when it warns about a shared key or a machine's login.
  const noticedCredential = credentialSource === "平台共享模型" || credentialSource === "执行机器本机登录";
  const rowCredential = !groups || noticedCredential ? credentialSource : "";

  const place = useCallback(() => {
    if (!trigger.current || !panel.current) return;
    const viewport = window.visualViewport;
    const minX = (viewport?.offsetLeft || 0) + 8;
    const minY = (viewport?.offsetTop || 0) + 8;
    const maxX = minX + (viewport?.width || innerWidth) - 16;
    const maxY = minY + (viewport?.height || innerHeight) - 16;
    const anchor = trigger.current.getBoundingClientRect();
    const anchorTop = Math.max(minY, Math.min(anchor.top, maxY));
    const anchorBottom = Math.max(minY, Math.min(anchor.bottom, maxY));
    const width = Math.min(menuWidth, maxX - minX);
    const list = panel.current.querySelector(".grasp-model-options");
    const chrome = panel.current.getBoundingClientRect().height - (list?.getBoundingClientRect().height || 0);
    const desired = Math.min(420, chrome + (list?.scrollHeight || 0));
    const above = Math.max(0, anchorTop - minY - 6);
    const below = Math.max(0, maxY - anchorBottom - 6);
    const placement = below < Math.min(280, desired) && above > below ? "top" : "bottom";
    const maxHeight = Math.min(420, placement === "top" ? above : below);
    const height = Math.min(desired, maxHeight);
    const next = {
      width,
      maxHeight,
      placement,
      left: Math.max(minX, Math.min(anchor.left, maxX - width)),
      top: Math.max(minY, Math.min(maxY - height, placement === "top" ? anchorTop - 6 - height : anchorBottom + 6)),
    };
    setPosition((old) => Object.keys(next).every((key) => old[key] === next[key]) ? old : next);
  }, []);

  useLayoutEffect(() => {
    if (presence.mounted) place();
  }, [presence.mounted, filtered.length, place]);

  useEffect(() => {
    if (!open) return;
    setQuery("");
    const frame = requestAnimationFrame(() => search.current?.focus({ preventScroll: true }));
    return () => cancelAnimationFrame(frame);
  }, [open]);

  useEffect(() => {
    if (!presence.mounted) return;
    const observer = new ResizeObserver(place);
    if (panel.current) observer.observe(panel.current);
    if (trigger.current) observer.observe(trigger.current);
    const onScroll = (event) => {
      if (!panel.current?.contains(event.target)) place();
    };
    window.addEventListener("resize", place);
    document.addEventListener("scroll", onScroll, true);
    window.visualViewport?.addEventListener("resize", place);
    window.visualViewport?.addEventListener("scroll", place);
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", place);
      document.removeEventListener("scroll", onScroll, true);
      window.visualViewport?.removeEventListener("resize", place);
      window.visualViewport?.removeEventListener("scroll", place);
    };
  }, [presence.mounted, place]);

  useEffect(() => {
    if (!open) return;
    const inside = (target) => panel.current?.contains(target) || trigger.current?.contains(target);
    const outside = (event) => {
      if (!inside(event.target)) callbacks.current.onOpenChange(false);
    };
    const parentOutside = (event) => {
      if (event.target !== window.frameElement) callbacks.current.onOpenChange(false);
    };
    document.addEventListener("pointerdown", outside);
    document.addEventListener("focusin", outside);
    let parentDocument;
    try {
      if (window.parent !== window) {
        parentDocument = window.parent.document;
        parentDocument.addEventListener("pointerdown", parentOutside);
        parentDocument.addEventListener("focusin", parentOutside);
      }
    } catch {}
    return () => {
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("focusin", outside);
      parentDocument?.removeEventListener("pointerdown", parentOutside);
      parentDocument?.removeEventListener("focusin", parentOutside);
    };
  }, [open]);

  function choose(model, connection = "") {
    if (!model || unavailable(model)) return;
    callbacks.current.onSelect(model.id, connection);
    callbacks.current.onOpenChange(false);
  }
  // A model can be named with or without its CLI prefix; both are the same one.
  const matchesValue = (id) => !!id && !!value && (id === value || value.endsWith(`:${id}`) || id.endsWith(`:${value}`));
  function optionFor(model, connection = "") {
    const checked = matchesValue(model.id) && (!groups || connection === activeConnection);    return (
      <button
        type="button"
        key={`${connection}:${model.id}`}
        className="grasp-model-option"
        role="menuitemradio"
        aria-checked={checked}
        disabled={unavailable(model)}
        title={model.name || model.id}
        onClick={() => choose(model, connection)}
      >
        <ModelProviderIcon model={model} size={18} />
        <span className="model-option-copy">
          <strong>{model.name || model.id}</strong>
          <ModelOptionMetadata model={model} family={mixedFamilies ? model.family : ""} credentialSource={unavailable(model) ? "" : rowCredential} />
        </span>
        <span className="model-option-check">{checked ? <HarnessIcon name="check" size={14} motion="once" /> : null}</span>
      </button>
    );
  }
  function chooseCustom() {
    // A typed id still runs on the connection the menu is showing; it is that
    // connection's provider that has to know the id.
    const target = connections.length ? activeConnection : "";
    if (validCustomModelID(customID) && onCustomModel(customID, target)) {
      callbacks.current.onOpenChange(false);
      trigger.current?.focus({ preventScroll: true });
    }
  }
  function keyDown(event) {
    if (event.isComposing || event.nativeEvent?.isComposing) return;
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      trigger.current?.focus({ preventScroll: true });
      callbacks.current.onOpenChange(false);
      return;
    }
    if (event.key === "Tab") {
      // Resume the composer's normal tab order, rather than the portal's order.
      trigger.current?.focus({ preventScroll: true });
      callbacks.current.onOpenChange(false);
      return;
    }
    const inSearch = event.target === search.current;
    if (inSearch && event.key === "Enter") {
      event.preventDefault();
      if (manual) chooseCustom();
      else choose(filtered.find((model) => !unavailable(model)));
      return;
    }
    if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key) ||
        (inSearch && ["Home", "End"].includes(event.key))) return;
    const items = [...(panel.current?.querySelectorAll('[role^="menuitem"]:not(:disabled)') || [])];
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
    <div className="menu-anchor model-picker-anchor">
      <button
        ref={trigger}
        type="button"
        className="model-picker grasp-model-picker"
        aria-label="选择模型"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={presence.mounted ? identity : undefined}
        disabled={!canOpen}
        onClick={() => onOpenChange(!open)}
        onKeyDown={(event) => {
          if (event.key === "ArrowDown" || event.key === "ArrowUp") {
            event.preventDefault();
            onOpenChange(true);
          }
        }}
      >
        <ModelProviderIcon model={current || value} size={20} />
        <span className="model-picker-label">{manual && !value ? "输入模型 ID" : label || current?.name || "模型"}</span>
        <HarnessIcon name="chevron-down" size={12} />
      </button>
      {presence.mounted ? createPortal(
        <div
          ref={panel}
          id={identity}
          className="grasp-model-menu"
          role="menu"
          aria-label="模型"
          aria-hidden={!open || undefined}
          inert={!open}
          data-phase={presence.phase}
          data-placement={position.placement}
          style={{ top: position.top, left: position.left, width: position.width, maxHeight: position.maxHeight }}
          onKeyDown={keyDown}
        >
          <label className="grasp-model-search" data-icon-motion-host="">
            <HarnessIcon name="search" size={16} />
            <input ref={search} type="text" aria-label={searchLabel} placeholder={searchLabel} value={query} onChange={(event) => setQuery(event.target.value)} />
            {query ? <button type="button" className="model-search-clear" aria-label={manual ? "清空模型 ID" : "清空搜索"} onClick={() => { setQuery(""); search.current?.focus(); }}><HarnessIcon name="close" size={13} /></button> : null}
          </label>
          <div className="grasp-model-options">
            {manual ? (
              <button type="button" className="grasp-model-option" role="menuitem" disabled={!validCustomModelID(customID)} onClick={chooseCustom}>
                <HarnessIcon name="check" size={16} />
                <span className="model-option-copy">
                  <strong>使用此模型 ID</strong>
                  {connections.length ? <small>在「{connections.find((item) => item.id === activeConnection)?.name || activeConnection}」上运行</small> : null}
                </span>
              </button>
            ) : groups ? (matching ? groups.filter((group) => group.models.length).map((group) => (
              <div className="grasp-model-group" key={group.id} role="group" aria-label={group.name}>
                <p className="grasp-model-group-title">{group.name}</p>
                {group.models.map((model) => optionFor(model, group.id))}
              </div>
            )) : <p className="model-picker-empty" role="status">没有匹配的模型</p>
            ) : filtered.length ? filtered.map((model) => optionFor(model)) : models.length || !credentialAction?.hint ? <p className="model-picker-empty" role="status">{models.length ? "没有匹配的模型" : "暂时没有可用模型"}</p> : null}
          </div>
          {credentialAction ? (
            <div className="model-credential-footer">
              {credentialAction.hint ? <p>{credentialAction.hint}</p> : null}
              <button type="button" role="menuitem" onClick={() => {
                callbacks.current.onOpenChange(false);
                credentialAction.run();
              }}>{credentialAction.label}</button>
            </div>
          ) : null}
        </div>, document.body,
      ) : null}
    </div>
  );
}

function ModelOptionMetadata({ model, family = model.family, credentialSource }) {
  const text = [family, model.credits, credentialSource]
    .filter((item) => item !== undefined && item !== null && String(item).trim()).join(" · ");
  return text ? <small>{text}</small> : null;
}
