export const EASE_OUT = [0.22, 1, 0.36, 1] as const;

/** Grows from nothing when it appears, and back when it leaves. */
export const FOLD = {
  initial: { height: 0, opacity: 0 },
  animate: { height: 'auto', opacity: 1 },
  exit: { height: 0, opacity: 0 },
  transition: { duration: 0.25, ease: EASE_OUT },
};
