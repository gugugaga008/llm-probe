import React, { useEffect, useRef } from 'react';
import { topModal } from './ModalMask';

export function TooltipHost() {
  const tipRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const tipEl = tipRef.current;
    if (!tipEl) return;
    let timer: number | null = null;
    let activeNode: Element | null = null;
    let activeUrl = '';
    let activeModal: Element | undefined;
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
      observer.disconnect();
      if (timer !== null) {
        window.clearTimeout(timer);
        timer = null;
      }
      if (tipEl.classList.contains('show') && markWarm) lastHide = Date.now();
      activeNode = null;
      activeModal = undefined;
      tipEl.classList.remove('show');
    };

    const observer = new MutationObserver((changes) => {
      if (!activeNode?.isConnected || activeUrl !== location.href || activeModal !== topModal() ||
          changes.some(({ target }) => activeNode?.contains(target))) {
        hide(false);
      }
    });

    const onOver = (e: MouseEvent) => {
      const target = e.target as Element | null;
      const el = target?.closest('[data-tip]') || null;
      if (!el) {
        hide(true);
        return;
      }
      if (el === activeNode) return;
      hide(false);
      activeModal = topModal();
      if (activeModal && !activeModal.contains(el)) return;
      activeNode = el;
      activeUrl = location.href;
      observer.observe(document.body, { childList: true, subtree: true, attributeFilter: ['data-tip', 'hidden'] });
      const delay = Date.now() - lastHide < 300 ? 150 : 500;
      timer = window.setTimeout(() => {
        if (activeNode === el && el.isConnected && activeUrl === location.href) place(el);
        else hide(false);
      }, delay);
    };

    const onOut = (e: MouseEvent) => {
      if (activeNode && (!(e.relatedTarget instanceof Node) || !activeNode.contains(e.relatedTarget))) {
        hide(true);
      }
    };
    const dismiss = () => hide(false);
    const navigation = (window as Window & { navigation?: EventTarget }).navigation;
    const controller = new AbortController();
    const { signal } = controller;

    document.addEventListener('mouseover', onOver, { signal });
    document.addEventListener('mouseout', onOut, { signal });
    for (const type of ['pointerdown', 'click', 'scroll']) {
      document.addEventListener(type, dismiss, { capture: true, signal });
    }
    window.addEventListener('popstate', dismiss, { signal });
    window.addEventListener('hashchange', dismiss, { signal });
    window.addEventListener('blur', dismiss, { signal });
    navigation?.addEventListener('currententrychange', dismiss, { signal });

    return () => {
      controller.abort();
      dismiss();
    };
  }, []);

  return <div ref={tipRef} id="tooltip" role="tooltip" />;
}
