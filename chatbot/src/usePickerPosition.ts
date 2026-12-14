import { useCallback, useEffect, useLayoutEffect, useState, type RefObject } from "react";

type Picker = {
  trigger: RefObject<HTMLElement | null>;
  panel: RefObject<HTMLElement | null>;
  callbacks: RefObject<{ onOpenChange: (open: boolean) => void }>;
  open: boolean;
  mounted: boolean;
  kind: "model" | "permission";
  count: number;
};

// The searchable model list scrolls inside its header and footer. Permission
// options instead scroll as one menu and prefer to open above the composer.
function desiredHeight(panel: HTMLElement, searchable: boolean) {
  if (!searchable) return panel.scrollHeight + 2;
  const list = panel.querySelector(".grasp-model-options");
  const chrome = panel.getBoundingClientRect().height - (list?.getBoundingClientRect().height || 0);
  return Math.min(420, chrome + (list?.scrollHeight || 0));
}

export function usePickerPosition({ trigger, panel, callbacks, open, mounted, kind, count }: Picker) {
  const searchable = kind === "model";
  const menuWidth = searchable ? 240 : 260;
  const [position, setPosition] = useState({
    top: 0, left: 0, width: menuWidth, maxHeight: searchable ? 420 : 360, placement: "top",
  });

  const place = useCallback(() => {
    if (!trigger.current || !panel.current) return;
    const viewport = window.visualViewport;
    const minX = (viewport?.offsetLeft || 0) + 8;
    const minY = (viewport?.offsetTop || 0) + 8;
    const maxX = minX + Math.max(0, (viewport?.width || window.innerWidth) - 16);
    const maxY = minY + Math.max(0, (viewport?.height || window.innerHeight) - 16);
    const anchor = trigger.current.getBoundingClientRect();
    const anchorTop = Math.max(minY, Math.min(anchor.top, maxY));
    const anchorBottom = Math.max(minY, Math.min(anchor.bottom, maxY));
    const width = Math.min(menuWidth, maxX - minX);
    const desired = desiredHeight(panel.current, searchable);
    const above = Math.max(0, anchorTop - minY - 6);
    const below = Math.max(0, maxY - anchorBottom - 6);
    const top = searchable ? below < Math.min(280, desired) && above > below : above >= desired || above >= below;
    const maxHeight = Math.min(searchable ? 420 : maxY - minY, top ? above : below);
    const height = Math.min(desired, maxHeight);
    const next = {
      width, maxHeight, placement: top ? "top" : "bottom",
      left: Math.max(minX, Math.min(anchor.left, maxX - width)),
      top: Math.max(minY, Math.min(maxY - height, top ? anchorTop - 6 - height : anchorBottom + 6)),
    };
    setPosition(old => (Object.keys(next) as (keyof typeof next)[]).every(key => old[key] === next[key]) ? old : next);
  }, [menuWidth, panel, trigger, searchable]);

  useLayoutEffect(() => {
    if (mounted) place();
  }, [mounted, count, place]);

  useEffect(() => {
    if (!mounted) return;
    const observer = new ResizeObserver(place);
    if (trigger.current) observer.observe(trigger.current);
    if (panel.current) observer.observe(panel.current);
    const onScroll = (event: Event) => {
      if (!panel.current?.contains(event.target as Node)) place();
    };
    const viewport = window.visualViewport;
    window.addEventListener("resize", place);
    document.addEventListener("scroll", onScroll, true);
    viewport?.addEventListener("resize", place);
    viewport?.addEventListener("scroll", place);
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", place);
      document.removeEventListener("scroll", onScroll, true);
      viewport?.removeEventListener("resize", place);
      viewport?.removeEventListener("scroll", place);
    };
  }, [mounted, panel, place, trigger]);

  useEffect(() => {
    if (!open) return;
    const outside = (event: Event) => {
      const target = event.target as Node;
      if (!panel.current?.contains(target) && !trigger.current?.contains(target)) callbacks.current.onOpenChange(false);
    };
    const parentOutside = (event: Event) => {
      if (event.target !== window.frameElement) callbacks.current.onOpenChange(false);
    };
    let parentDocument: Document | undefined;
    try {
      if (window.parent !== window) parentDocument = window.parent.document;
    } catch {
      // A cross-origin host cannot expose its document to the embedded app.
    }
    const capture = !searchable;
    for (const event of ["pointerdown", "focusin"]) {
      document.addEventListener(event, outside, capture);
      parentDocument?.addEventListener(event, parentOutside, capture);
    }
    return () => {
      for (const event of ["pointerdown", "focusin"]) {
        document.removeEventListener(event, outside, capture);
        parentDocument?.removeEventListener(event, parentOutside, capture);
      }
    };
  }, [callbacks, open, panel, trigger, searchable]);

  return position;
}
