import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { uiText } from "./display-copy.js";
import {
  computeSelectionPopoverPosition,
  isSelectableMessageRange,
  normalizeSelectionQuote,
} from "./selection-quote.js";

function measureRangeRect(range) {
  if (!range) return null;
  const primary = typeof range.getBoundingClientRect === "function"
    ? range.getBoundingClientRect()
    : null;
  if (primary && (primary.width > 0 || primary.height > 0)) {
    return primary;
  }
  const rects = typeof range.getClientRects === "function" ? range.getClientRects() : null;
  if (rects?.length) {
    for (const rect of rects) {
      if (rect.width > 0 || rect.height > 0) return rect;
    }
    return rects[0];
  }
  return primary || { left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0 };
}

export default function SelectionQuotePopover({ stageRef, scrollRef, onQuote }) {
  const [popover, setPopover] = useState(null);
  const popoverRef = useRef(null);
  const pointerSelectingRef = useRef(false);

  const dismiss = useCallback(() => {
    setPopover((prev) => (prev ? null : prev));
  }, []);

  const syncSelection = useCallback(() => {
    const scroller = scrollRef?.current;
    const stage = stageRef?.current;
    const sel = globalThis.window?.getSelection?.();
    if (!onQuote || !scroller || !stage || !sel || sel.rangeCount === 0 || sel.isCollapsed) {
      dismiss();
      return;
    }
    const range = sel.getRangeAt(0);
    if (!isSelectableMessageRange(range, scroller)) {
      dismiss();
      return;
    }
    const quote = normalizeSelectionQuote(sel.toString());
    if (!quote) {
      dismiss();
      return;
    }
    const selectionRect = measureRangeRect(range);
    const stageRect = stage.getBoundingClientRect();
    if (
      stageRect.height > 0 &&
      (selectionRect.bottom < stageRect.top || selectionRect.top > stageRect.bottom)
    ) {
      dismiss();
      return;
    }
    const measured = popoverRef.current
      ? {
          width: popoverRef.current.offsetWidth || 112,
          height: popoverRef.current.offsetHeight || 36,
        }
      : { width: 112, height: 36 };
    const pos = computeSelectionPopoverPosition(selectionRect, stageRect, measured);
    setPopover((prev) => {
      if (
        prev &&
        prev.text === quote &&
        prev.left === pos.left &&
        prev.top === pos.top &&
        prev.placement === pos.placement
      ) {
        return prev;
      }
      return { text: quote, ...pos };
    });
  }, [dismiss, onQuote, scrollRef, stageRef]);

  useLayoutEffect(() => {
    if (!popover || !popoverRef.current || !stageRef?.current) return;
    const sel = globalThis.window?.getSelection?.();
    if (!sel || sel.rangeCount === 0 || sel.isCollapsed) return;
    const width = popoverRef.current.offsetWidth;
    const height = popoverRef.current.offsetHeight;
    if (!width || !height) return;
    const selectionRect = measureRangeRect(sel.getRangeAt(0));
    const stageRect = stageRef.current.getBoundingClientRect();
    const pos = computeSelectionPopoverPosition(selectionRect, stageRect, { width, height });
    if (pos.left !== popover.left || pos.top !== popover.top || pos.placement !== popover.placement) {
      setPopover((prev) => (prev ? { ...prev, ...pos } : prev));
    }
  }, [popover, stageRef]);

  useEffect(() => {
    const scroller = scrollRef?.current;
    if (!scroller || !onQuote) {
      dismiss();
      return undefined;
    }
    const onPointerDown = (event) => {
      if (popoverRef.current?.contains(event.target)) return;
      pointerSelectingRef.current = true;
    };
    const onPointerFinish = () => {
      if (!pointerSelectingRef.current) return;
      pointerSelectingRef.current = false;
      requestAnimationFrame(syncSelection);
    };
    const onSelectionChange = () => {
      const sel = globalThis.window?.getSelection?.();
      if (!sel || sel.rangeCount === 0 || sel.isCollapsed) {
        dismiss();
        return;
      }
      if (!pointerSelectingRef.current) {
        syncSelection();
      }
    };
    const onKeyUp = (event) => {
      if (event.key === "Escape") {
        dismiss();
        return;
      }
      syncSelection();
    };
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        dismiss();
      }
    };
    const onScrollOrResize = () => {
      if (!pointerSelectingRef.current) {
        syncSelection();
      }
    };

    scroller.addEventListener("pointerdown", onPointerDown);
    scroller.addEventListener("mousedown", onPointerDown);
    scroller.addEventListener("scroll", onScrollOrResize, { passive: true });
    window.addEventListener("pointerup", onPointerFinish);
    window.addEventListener("mouseup", onPointerFinish);
    window.addEventListener("pointercancel", onPointerFinish);
    window.addEventListener("keyup", onKeyUp);
    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("resize", onScrollOrResize);
    document.addEventListener("selectionchange", onSelectionChange);

    return () => {
      pointerSelectingRef.current = false;
      scroller.removeEventListener("pointerdown", onPointerDown);
      scroller.removeEventListener("mousedown", onPointerDown);
      scroller.removeEventListener("scroll", onScrollOrResize);
      window.removeEventListener("pointerup", onPointerFinish);
      window.removeEventListener("mouseup", onPointerFinish);
      window.removeEventListener("pointercancel", onPointerFinish);
      window.removeEventListener("keyup", onKeyUp);
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("resize", onScrollOrResize);
      document.removeEventListener("selectionchange", onSelectionChange);
    };
  }, [dismiss, onQuote, scrollRef, syncSelection]);

  if (!popover || !onQuote) return null;

  return (
    <div
      ref={popoverRef}
      role="toolbar"
      aria-label={uiText("所选文本操作", "Selected text actions")}
      className="selection-quote-popover"
      data-placement={popover.placement}
      style={{ left: `${popover.left}px`, top: `${popover.top}px` }}
    >
      <button
        type="button"
        className="selection-quote-action"
        onMouseDown={(event) => event.preventDefault()}
        onClick={() => {
          onQuote(popover.text);
          globalThis.window?.getSelection?.()?.removeAllRanges?.();
          dismiss();
        }}
      >
        <svg
          width="13"
          height="13"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden="true"
        >
          <path d="M10 11H6a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h3a1 1 0 0 1 1 1v6c0 2.667-1.333 4.333-4 5" />
          <path d="M19 11h-4a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h3a1 1 0 0 1 1 1v6c0 2.667-1.333 4.333-4 5" />
        </svg>
        <span>{uiText("添加到对话", "Add to chat")}</span>
      </button>
    </div>
  );
}
