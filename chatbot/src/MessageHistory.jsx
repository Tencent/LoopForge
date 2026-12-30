import React, {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import TurnNavigator from "./TurnNavigator";
import SelectionQuotePopover from "./SelectionQuotePopover";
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
  onQuoteSelection = null,
  children,
}) {
  const [limit, setLimit] = useState(pageSize);
  const [readingFrom, setReadingFrom] = useState(null);
  const stageRef = useRef(null);
  const anchor = useRef(null);
  const columnRef = useRef(null);
  const pendingJumpRef = useRef(null);
  const jumpLockRef = useRef(null);
  const jumpTimerRef = useRef(null);
  const lastScrollTopRef = useRef(0);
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

  const clearJumpLock = useCallback(() => {
    jumpLockRef.current = null;
    if (jumpTimerRef.current) {
      clearTimeout(jumpTimerRef.current);
      jumpTimerRef.current = null;
    }
  }, []);

  useEffect(
    () => () => {
      if (measureFrameRef.current) cancelAnimationFrame(measureFrameRef.current);
      if (highlightTimerRef.current) clearTimeout(highlightTimerRef.current);
      clearJumpLock();
      highlightedNodeRef.current?.classList.remove("is-turn-nav-target");
    },
    [clearJumpLock],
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
    clearJumpLock();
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
  }, [scroll, turns, clearJumpLock]);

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
    const onWheel = (event) => {
      clearJumpLock();
      if (event.deltaY < 0) {
        follow.current = false;
        if (first > 0) setReadingFrom((prev) => prev ?? first);
      }
      scheduleMeasure();
    };
    const onTouchStart = () => {
      clearJumpLock();
    };
    const onScrollEnd = () => {
      clearJumpLock();
      measureActiveTurn();
    };
    scroller.addEventListener("wheel", onWheel, { passive: true });
    scroller.addEventListener("touchstart", onTouchStart, { passive: true });
    scroller.addEventListener("scrollend", onScrollEnd);

    let observer;
    if (typeof ResizeObserver === "function") {
      observer = new ResizeObserver(scheduleMeasure);
      observer.observe(scroller);
      if (columnRef.current) observer.observe(columnRef.current);
    }
    return () => {
      scroller.removeEventListener("wheel", onWheel);
      scroller.removeEventListener("touchstart", onTouchStart);
      scroller.removeEventListener("scrollend", onScrollEnd);
      observer?.disconnect();
    };
  }, [scroll, follow, first, clearJumpLock, measureActiveTurn, scheduleMeasure]);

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
      const targetFollow = maxScroll - nextTop < 110;
      const alreadyThere = Math.abs(scroller.scrollTop - nextTop) <= 2;

      follow.current = targetFollow;
      if (!follow.current) setReadingFrom(first);
      lastScrollTopRef.current = scroller.scrollTop;
      clearJumpLock();
      if (!jump.instant && !reduced && !alreadyThere) {
        jumpLockRef.current = {
          index: jump.turnIndex,
          follow: targetFollow,
          nextTop,
          until: performance.now() + 550,
        };
        jumpTimerRef.current = window.setTimeout(() => {
          clearJumpLock();
          measureActiveTurn();
        }, 560);
      }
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
    [scroll, follow, first, clearJumpLock, measureActiveTurn],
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
    const prevTop = lastScrollTopRef.current;
    lastScrollTopRef.current = el.scrollTop;
    const lock = jumpLockRef.current;
    const jumping = lock && performance.now() < lock.until;
    if (jumping) {
      follow.current = lock.follow;
      if (Math.abs(el.scrollTop - lock.nextTop) <= 2) {
        clearJumpLock();
      }
      setReadingFrom(lock.follow ? null : first);
      scheduleMeasure();
      return;
    }
    const distFromBottom = el.scrollHeight - el.scrollTop - el.clientHeight;
    const scrollingUp = el.scrollTop < prevTop - 2;
    const atBottom = scrollingUp ? distFromBottom < 12 : distFromBottom < 110;
    follow.current = atBottom;
    // Keep the passage on screen if another message arrives while reading.
    setReadingFrom(atBottom ? null : first);
    scheduleMeasure();
  }

  return (
    <div className="message-stage" ref={stageRef}>
      <div className="message-scroll" ref={scroll} onScroll={onScroll}>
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
      <SelectionQuotePopover
        stageRef={stageRef}
        scrollRef={scroll}
        onQuote={onQuoteSelection}
      />
      <TurnNavigator
        turns={turns}
        activeIndex={activeTurnIndex}
        onJump={handleJump}
      />
    </div>
  );
}
