import React, { useLayoutEffect, useRef } from 'react';
import { createPortal } from 'react-dom';

interface ModalMaskProps {
  label: string;
  onClose: () => void;
  children: React.ReactNode;
}

export function topModal() {
  const masks = document.querySelectorAll('body > .modal-mask');
  return masks[masks.length - 1];
}

export function ModalMask({ label, onClose, children }: ModalMaskProps) {
  const maskRef = useRef<HTMLDivElement>(null);

  useLayoutEffect(() => {
    const trigger = document.activeElement;
    const mask = maskRef.current!;
    mask.focus({ preventScroll: true });
    return () => {
      if (topModal() === mask && trigger instanceof HTMLElement && trigger.isConnected) {
        trigger.focus({ preventScroll: true });
      }
    };
  }, []);

  useLayoutEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || event.isComposing || topModal() !== maskRef.current) return;
      event.preventDefault();
      event.stopPropagation();
      if (!event.repeat) onClose();
    };
    document.addEventListener('keydown', onKey, true);
    return () => document.removeEventListener('keydown', onKey, true);
  }, [onClose]);

  return createPortal(
    <div ref={maskRef} className="modal-mask" role="dialog" aria-modal="true" aria-label={label}
      tabIndex={-1} onClick={(event) => event.target === event.currentTarget && onClose()}>
      {children}
    </div>,
    document.body
  );
}
