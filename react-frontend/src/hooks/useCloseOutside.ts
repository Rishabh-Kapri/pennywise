import { useEffect, useRef } from 'react';

/** Closes an open menu when anything outside the returned ref is pressed. `close` must be stable. */
export function useCloseOutside<T extends HTMLElement>(isOpen: boolean, close: () => void) {
  const ref = useRef<T | null>(null);

  useEffect(() => {
    if (!isOpen) return;
    const handlePointerDown = (event: PointerEvent) => {
      if (!ref.current?.contains(event.target as Node)) close();
    };
    document.addEventListener('pointerdown', handlePointerDown);
    return () => document.removeEventListener('pointerdown', handlePointerDown);
  }, [isOpen, close]);

  return ref;
}
