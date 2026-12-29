import React, { useEffect, useRef } from 'react';

export function TooltipHost() {
  const tipRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const tipEl = tipRef.current;
    if (!tipEl) return;
    let timer: number | null = null;
    let activeNode: Element | null = null;
    let lastHide = 0;

    const place = (el: Element) => {
      const txt = el.getAttribute('data-tip');
      if (!txt) return;
      tipEl.textContent = txt;
      tipEl.classList.add('show');
      const r = el.getBoundingClientRect();
      const tw = tipEl.offsetWidth;
      const th = tipEl.offsetHeight;
      let top = r.top - th - 8;
      if (top < 8) top = r.bottom + 8;
      const left = Math.max(10, Math.min(window.innerWidth - tw - 10, r.left + r.width / 2 - tw / 2));
      tipEl.style.top = `${top}px`;
      tipEl.style.left = `${left}px`;
    };

    const hide = (markWarm: boolean) => {
      if (timer !== null) {
        window.clearTimeout(timer);
        timer = null;
      }
      if (tipEl.classList.contains('show') && markWarm) lastHide = Date.now();
      activeNode = null;
      tipEl.classList.remove('show');
    };

    const onOver = (e: MouseEvent) => {
      const target = e.target as Element | null;
      const el = target?.closest('[data-tip]') || null;
      if (!el) {
        hide(true);
        return;
      }
      if (el === activeNode) return;
      if (timer !== null) window.clearTimeout(timer);
      activeNode = el;
      const delay = Date.now() - lastHide < 300 ? 150 : 500;
      timer = window.setTimeout(() => {
        if (activeNode === el && document.body.contains(el)) place(el);
      }, delay);
    };

    const onOut = (e: MouseEvent) => {
      if (activeNode && !activeNode.contains(e.relatedTarget as Node | null)) {
        hide(true);
      }
    };
    const onDown = () => hide(false);
    const onScroll = () => hide(false);

    document.addEventListener('mouseover', onOver);
    document.addEventListener('mouseout', onOut);
    document.addEventListener('mousedown', onDown);
    document.addEventListener('scroll', onScroll, true);

    return () => {
      if (timer !== null) window.clearTimeout(timer);
      document.removeEventListener('mouseover', onOver);
      document.removeEventListener('mouseout', onOut);
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('scroll', onScroll, true);
    };
  }, []);

  return <div ref={tipRef} id="tooltip" role="tooltip" />;
}
