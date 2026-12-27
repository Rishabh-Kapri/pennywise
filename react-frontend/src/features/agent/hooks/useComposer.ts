import { useCallback, useEffect, useRef, useState } from 'react';

const MAX_HEIGHT_PX = 160;

interface Options {
  isOpen: boolean;
  isSending: boolean;
  hasBudget: boolean;
}

/** The message being written: its text, its box's height, and when the box takes focus. */
export function useComposer({ isOpen, isSending, hasBudget }: Options) {
  const [value, setValue] = useState('');
  const inputRef = useRef<HTMLTextAreaElement | null>(null);
  const shouldRefocus = useRef(false);

  const focus = useCallback(() => {
    if (!isOpen || !hasBudget) return;
    window.requestAnimationFrame(() => inputRef.current?.focus());
  }, [hasBudget, isOpen]);

  useEffect(() => {
    const input = inputRef.current;
    // Reading scrollHeight lays out the whole page, so not while the panel is closed.
    if (!input || !isOpen) return;
    input.style.height = 'auto';
    input.style.height = `${Math.min(input.scrollHeight, MAX_HEIGHT_PX)}px`;
  }, [value, isOpen]);

  useEffect(focus, [focus]);

  useEffect(() => {
    if (!shouldRefocus.current || isSending) return;
    shouldRefocus.current = false;
    focus();
  }, [focus, isSending]);

  /** Empties the box as its message goes out, and focuses it again once it's answered. */
  const clearForAnswer = () => {
    setValue('');
    shouldRefocus.current = true;
    focus();
  };

  return { value, setValue, inputRef, clearForAnswer };
}
