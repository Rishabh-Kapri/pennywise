import { useCallback, useRef } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { appendAgentTextDelta, type StreamTarget } from '../store/agentSlice';

const CHARS_PER_SECOND = 90;
const MAX_FRAME_CHARS = 8;

/** Writes streamed text into the chat at a steady pace, however unevenly it arrives. */
export function useTypedText() {
  const dispatch = useAppDispatch();
  const pending = useRef('');
  const target = useRef<StreamTarget | null>(null);
  const frame = useRef<number | null>(null);
  const frameTime = useRef<number | null>(null);
  const charBudget = useRef(0);

  const append = useCallback(
    (text: string) => {
      if (text && target.current) dispatch(appendAgentTextDelta({ ...target.current, text }));
    },
    [dispatch],
  );

  const animate = useCallback(
    (timestamp: number) => {
      const elapsedMs = Math.min(timestamp - (frameTime.current ?? timestamp), 100);
      frameTime.current = timestamp;
      charBudget.current += (elapsedMs / 1000) * CHARS_PER_SECOND;

      const text = pending.current;
      if (text && charBudget.current >= 1) {
        const charCount = Math.min(text.length, Math.floor(charBudget.current), MAX_FRAME_CHARS);
        pending.current = text.slice(charCount);
        charBudget.current -= charCount;
        append(text.slice(0, charCount));
      }

      if (pending.current) {
        frame.current = window.requestAnimationFrame(animate);
        return;
      }
      frame.current = null;
      frameTime.current = null;
      charBudget.current = 0;
    },
    [append],
  );

  /** Drops what hasn't been written yet. */
  const clear = useCallback(() => {
    if (frame.current !== null) {
      window.cancelAnimationFrame(frame.current);
      frame.current = null;
    }
    pending.current = '';
    target.current = null;
    frameTime.current = null;
    charBudget.current = 0;
  }, []);

  /** Writes the rest at once. */
  const flush = useCallback(() => {
    append(pending.current);
    clear();
  }, [append, clear]);

  const type = useCallback(
    (text: string, next: StreamTarget) => {
      if (target.current?.conversationId !== next.conversationId || target.current.messageId !== next.messageId) flush();
      target.current = next;
      pending.current += text;
      if (frame.current === null) frame.current = window.requestAnimationFrame(animate);
    },
    [animate, flush],
  );

  return { type, flush, clear };
}
