import React, {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import TurnNavigator from "./TurnNavigator";
import {
  extractConversationTurns,
  findActiveTurnIndex,
} from "./turn-navigator.js";

const pageSize = 40;

export default function MessageHistory({
  messages,
  renderMessage,
  scroll,
  follow,
  loading,
  earlier,
  live = null,
  busy = false,
  generation = null,
  children,
}) {
  const [limit, setLimit] = useState(pageSize);
  const [readingFrom, setReadingFrom] = useState(null);
  const anchor = useRef(null);
  const columnRef = useRef(null);
  const pendingJumpRef = useRef(null);
  const jumpLockRef = useRef(null);
  const measureFrameRef = useRef(0);
  const highlightTimerRef = useRef(null);
  const highlightedNodeRef = useRef(null);
  const tailStart = Math.max(0, messages.length - limit);
  const first = Math.min(readingFrom ?? tailStart, tailStart);

  const turns = useMemo(
    () => extractConversationTurns(messages, { live, busy, generation }),
    [messages, live, busy, generation],
  );
  const [activeTurnIndex, setActiveTurnIndex] = useState(() =>
    turns.length ? turns.length - 1 : -1,
  );

  useLayoutEffect(() => {
    follow.current = true;
  }, [follow]);

  useEffect(
    () => () => {
      if (measureFrameRef.current) cancelAnimationFrame(measureFrameRef.current);
      if (highlightTimerRef.current) clearTimeout(highlightTimerRef.current);
      highlightedNodeRef.current?.classList.remove("is-turn-nav-target");
    },
    [],
  );

  const measureActiveTurn = useCallback(() => {
    const scroller = scroll.current;
    if (!turns.length) {
      setActiveTurnIndex(-1);
      return;
    }
    const lock = jumpLockRef.current;
    if (lock && performance.now() < lock.until) {
      setActiveTurnIndex(Math.min(lock.index, turns.length - 1));
      return;
    }
    jumpLockRef.current = null;
    if (!scroller) {
      setActiveTurnIndex(turns.length - 1);
      return;
    }
    const containerRect = scroller.getBoundingClientRect();
    const positions = new Map();
    for (const turn of turns) {
      const node = scroller.querySelector(
        `[data-message-index="${turn.localIndex}"]`,
      );
      if (node) {
        positions.set(turn.localIndex, {
          top: node.getBoundingClientRect().top - containerRect.top,
        });
      }
    }
    const next = findActiveTurnIndex(turns, positions, {
      scrollTop: scroller.scrollTop,
      scrollHeight: scroller.scrollHeight,
      clientHeight: scroller.clientHeight,
    });
    setActiveTurnIndex((prev) => (prev === next ? prev : next));
  }, [scroll, turns]);

  const scheduleMeasure = useCallback(() => {
    if (measureFrameRef.current) return;
    measureFrameRef.current = requestAnimationFrame(() => {
      measureFrameRef.current = 0;
      measureActiveTurn();
    });
  }, [measureActiveTurn]);

  useEffect(() => {
    measureActiveTurn();
    scheduleMeasure();
  }, [measureActiveTurn, scheduleMeasure, first]);

  useEffect(() => {
    const scroller = scroll.current;
    if (!scroller) return undefined;
    const cancelLock = () => {
      jumpLockRef.current = null;
    };
    const onScrollEnd = () => {
      jumpLockRef.current = null;
      measureActiveTurn();
    };
    scroller.addEventListener("wheel", cancelLock, { passive: true });
    scroller.addEventListener("touchstart", cancelLock, { passive: true });
    scroller.addEventListener("scrollend", onScrollEnd);

    let observer;
    if (typeof ResizeObserver === "function") {
      observer = new ResizeObserver(scheduleMeasure);
      observer.observe(scroller);
      if (columnRef.current) observer.observe(columnRef.current);
    }
    return () => {
      scroller.removeEventListener("wheel", cancelLock);
      scroller.removeEventListener("touchstart", cancelLock);
      scroller.removeEventListener("scrollend", onScrollEnd);
      observer?.disconnect();
    };
  }, [scroll, measureActiveTurn, scheduleMeasure]);

  const performJump = useCallback(
    (jump) => {
      const scroller = scroll.current;
      if (!scroller || !jump) return false;
      const target = scroller.querySelector(
        `[data-message-index="${jump.localIndex}"]`,
      );
      if (!target) return false;

      const containerRect = scroller.getBoundingClientRect();
      const targetRect = target.getBoundingClientRect();
      const rawTop = scroller.scrollTop + (targetRect.top - containerRect.top) - 24;
      const maxScroll = Math.max(0, scroller.scrollHeight - scroller.clientHeight);
      const nextTop = Math.max(0, Math.min(rawTop, maxScroll));
      const reduced =
        typeof window !== "undefined" &&
        window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches;

      follow.current = maxScroll - nextTop < 110;
      if (!follow.current) setReadingFrom(first);
      jumpLockRef.current =
        jump.instant || reduced
          ? null
          : { index: jump.turnIndex, until: performance.now() + 550 };
      setActiveTurnIndex(jump.turnIndex);

      if (typeof scroller.scrollTo === "function") {
        scroller.scrollTo({
          top: nextTop,
          behavior: jump.instant || reduced ? "auto" : "smooth",
        });
      } else {
        scroller.scrollTop = nextTop;
      }

      if (highlightTimerRef.current) clearTimeout(highlightTimerRef.current);
      highlightedNodeRef.current?.classList.remove("is-turn-nav-target");
      if (!reduced) {
        target.classList.add("is-turn-nav-target");
        highlightedNodeRef.current = target;
        highlightTimerRef.current = window.setTimeout(() => {
          target.classList.remove("is-turn-nav-target");
          if (highlightedNodeRef.current === target) {
            highlightedNodeRef.current = null;
          }
        }, 1150);
      }

      if (jump.fromKeyboard) {
        if (!target.hasAttribute("tabindex")) target.setAttribute("tabindex", "-1");
        target.focus({ preventScroll: true });
      }
      return true;
    },
    [scroll, follow, first],
  );

  const handleJump = useCallback(
    (turn, turnIndex, { fromKeyboard = false } = {}) => {
      const jump = {
        localIndex: turn.localIndex,
        turnIndex,
        instant: turn.localIndex < first,
        fromKeyboard,
      };
      if (turn.localIndex < first) {
        anchor.current = null;
        pendingJumpRef.current = jump;
        const nextStart = Math.max(0, turn.localIndex - 4);
        setReadingFrom(nextStart);
        setLimit(messages.length - nextStart);
        return;
      }
      pendingJumpRef.current = null;
      performJump(jump);
    },
    [first, messages.length, performJump],
  );

  function showEarlier() {
    const row = scroll.current.querySelector("[data-message-index]");
    if (row) anchor.current = { row, top: row.getBoundingClientRect().top };
    const start = Math.max(0, first - pageSize);
    setReadingFrom(start);
    setLimit(messages.length - start);
  }

  useLayoutEffect(() => {
    const pending = pendingJumpRef.current;
    if (pending && performJump(pending)) {
      pendingJumpRef.current = null;
      anchor.current = null;
      return;
    }
    const saved = anchor.current;
    if (saved?.row.isConnected) {
      scroll.current.scrollTop += saved.row.getBoundingClientRect().top - saved.top;
    }
    anchor.current = null;
  }, [first, messages.length, scroll, performJump]);

  function onScroll(event) {
    const el = event.currentTarget;
    const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 110;
    follow.current = atBottom;
    // Keep the passage on screen if another message arrives while reading.
    setReadingFrom(atBottom ? null : first);
    scheduleMeasure();
  }
  // A smooth mouse-wheel step keeps the scroller inside the follow threshold
  // until it ends, so the outline stays on the newest turn while the reader is
  // already scrolling back. Move the active turn once per cumulative step.
  const wheelRef = useRef({ last: 0, delta: 0, dir: 0 });
  function onWheel(event) {
    const now = performance.now();
    const pump = wheelRef.current;
    if (now - pump.last > 180 || Math.sign(event.deltaY) !== pump.dir) {
      pump.dir = Math.sign(event.deltaY);
      pump.delta = 0;
    }
    pump.last = now;
    pump.delta += event.deltaY;
    if (Math.abs(pump.delta) < 160 || !turns.length) return;
    const step = pump.delta > 0 ? 1 : -1;
    pump.delta = 0;
    setActiveTurnIndex((prev) =>
      Math.max(0, Math.min(turns.length - 1, (prev < 0 ? turns.length - 1 : prev) + step)),
    );
  }

  return (
    <div className="message-stage">
      <div className="message-scroll" ref={scroll} onScroll={onScroll} onWheel={onWheel}>
        <div className="message-column" ref={columnRef}>
          {loading ? <div className="loading-session">正在恢复对话…</div> : null}
          {earlier ? <div className="loading-session">正在补齐更早的消息…</div> : null}
          {first > 0 ? (
            <button type="button" className="message-history-more" onClick={showEarlier}>
              显示更早的消息
            </button>
          ) : null}
          {messages.slice(first).map((message, offset) => renderMessage(message, first + offset))}
          {children}
        </div>
      </div>
      <TurnNavigator
        turns={turns}
        activeIndex={activeTurnIndex}
        onJump={handleJump}
      />
    </div>
  );
}
