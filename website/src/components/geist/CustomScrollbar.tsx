"use client";

import { useEffect, useRef, useState, useCallback } from "react";

const MIN_THUMB_HEIGHT = 36;
const HIDE_DELAY_MS = 900;
const TRACK_PADDING_Y = 6;

export function CustomScrollbar() {
  const trackRef = useRef<HTMLDivElement>(null);
  const hideTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const dragStateRef = useRef<{ startY: number; startScrollTop: number } | null>(null);

  const [thumbHeight, setThumbHeight] = useState(0);
  const [thumbTop, setThumbTop] = useState(0);
  const [scrollable, setScrollable] = useState(false);
  const [visible, setVisible] = useState(false);
  const [hovered, setHovered] = useState(false);
  const [dragging, setDragging] = useState(false);

  const showTemporarily = useCallback(() => {
    setVisible(true);
    if (hideTimerRef.current) clearTimeout(hideTimerRef.current);
    hideTimerRef.current = setTimeout(() => {
      setVisible(false);
    }, HIDE_DELAY_MS);
  }, []);

  const updateMetrics = useCallback(() => {
    const doc = document.documentElement;
    const viewportHeight = window.innerHeight;
    const scrollHeight = doc.scrollHeight;
    const maxScroll = scrollHeight - viewportHeight;

    if (maxScroll <= 1) {
      setScrollable(false);
      setThumbHeight(0);
      setThumbTop(0);
      return;
    }

    setScrollable(true);
    const usableHeight = Math.max(0, viewportHeight - TRACK_PADDING_Y * 2);
    const ratio = viewportHeight / scrollHeight;
    const height = Math.max(MIN_THUMB_HEIGHT, Math.round(usableHeight * ratio));
    const maxThumbTop = Math.max(0, usableHeight - height);
    const top = Math.min(maxThumbTop, Math.max(0, (window.scrollY / maxScroll) * maxThumbTop));

    setThumbHeight(height);
    setThumbTop(top);
  }, []);

  useEffect(() => {
    updateMetrics();

    const onScroll = () => {
      updateMetrics();
      showTemporarily();
    };

    const onResize = () => {
      updateMetrics();
    };

    window.addEventListener("scroll", onScroll, { passive: true });
    window.addEventListener("resize", onResize, { passive: true });

    const resizeObserver = new ResizeObserver(() => {
      updateMetrics();
    });
    resizeObserver.observe(document.documentElement);
    resizeObserver.observe(document.body);

    const mutationObserver = new MutationObserver(() => {
      updateMetrics();
    });
    mutationObserver.observe(document.body, {
      childList: true,
      subtree: true,
      attributes: false,
    });

    return () => {
      window.removeEventListener("scroll", onScroll);
      window.removeEventListener("resize", onResize);
      resizeObserver.disconnect();
      mutationObserver.disconnect();
      if (hideTimerRef.current) clearTimeout(hideTimerRef.current);
    };
  }, [updateMetrics, showTemporarily]);

  const handleThumbPointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    e.preventDefault();
    e.stopPropagation();
    e.currentTarget.setPointerCapture(e.pointerId);
    dragStateRef.current = {
      startY: e.clientY,
      startScrollTop: window.scrollY,
    };
    setDragging(true);
    setVisible(true);
    if (hideTimerRef.current) clearTimeout(hideTimerRef.current);
  };

  const handleThumbPointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!dragStateRef.current) return;
    const doc = document.documentElement;
    const viewportHeight = window.innerHeight;
    const usableHeight = Math.max(0, viewportHeight - TRACK_PADDING_Y * 2);
    const maxScroll = doc.scrollHeight - viewportHeight;
    const maxThumbTop = usableHeight - thumbHeight;
    if (maxScroll <= 0 || maxThumbTop <= 0) return;

    const deltaY = e.clientY - dragStateRef.current.startY;
    const scrollDelta = (deltaY / maxThumbTop) * maxScroll;
    window.scrollTo({
      top: dragStateRef.current.startScrollTop + scrollDelta,
      behavior: "instant" as ScrollBehavior,
    });
  };

  const handleThumbPointerUp = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!dragStateRef.current) return;
    dragStateRef.current = null;
    e.currentTarget.releasePointerCapture(e.pointerId);
    setDragging(false);
    showTemporarily();
  };

  const handleTrackClick = (e: React.MouseEvent<HTMLDivElement>) => {
    if (e.target !== trackRef.current) return;
    const doc = document.documentElement;
    const viewportHeight = window.innerHeight;
    const usableHeight = Math.max(0, viewportHeight - TRACK_PADDING_Y * 2);
    const maxScroll = doc.scrollHeight - viewportHeight;
    const maxThumbTop = usableHeight - thumbHeight;
    if (maxScroll <= 0 || maxThumbTop <= 0) return;

    const targetThumbTop = Math.min(
      maxThumbTop,
      Math.max(0, e.clientY - TRACK_PADDING_Y - thumbHeight / 2)
    );
    const targetScrollTop = (targetThumbTop / maxThumbTop) * maxScroll;
    window.scrollTo({ top: targetScrollTop, behavior: "smooth" });
    showTemporarily();
  };

  if (!scrollable) return null;

  const isActive = visible || hovered || dragging;

  return (
    <div
      ref={trackRef}
      aria-hidden="true"
      onClick={handleTrackClick}
      onMouseEnter={() => {
        setHovered(true);
        if (hideTimerRef.current) clearTimeout(hideTimerRef.current);
      }}
      onMouseLeave={() => {
        setHovered(false);
        if (!dragging) showTemporarily();
      }}
      className="fixed bottom-1.5 right-1 top-1.5 z-[100] w-3 select-none"
    >
      <div
        onPointerDown={handleThumbPointerDown}
        onPointerMove={handleThumbPointerMove}
        onPointerUp={handleThumbPointerUp}
        onPointerCancel={handleThumbPointerUp}
        style={{
          height: `${thumbHeight}px`,
          transform: `translate3d(0, ${thumbTop}px, 0)`,
        }}
        className={`absolute right-[2px] top-0 rounded-full transition-[opacity,width,background-color] duration-200 ${
          dragging
            ? "w-[8px] bg-[#09090b]/50 opacity-100"
            : hovered
              ? "w-[8px] bg-[#09090b]/40 opacity-100"
              : isActive
                ? "w-[6px] bg-[#09090b]/25 opacity-90"
                : "w-[6px] bg-[#09090b]/20 opacity-0 md:opacity-60"
        }`}
      />
    </div>
  );
}
