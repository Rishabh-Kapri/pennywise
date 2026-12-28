import { useLayoutEffect, useRef } from 'react';

/**
 * Tabs that stay at the top while the rows under them scroll. Put `anchorRef`
 * on an empty element just before the bar: where the tabs sit before they
 * stick. `isShown` is false while the bar isn't rendered.
 */
export function useStickyTabs(isShown: boolean) {
  const anchorRef = useRef<HTMLDivElement>(null);
  const barRef = useRef<HTMLDivElement>(null);
  const scroller = useRef<HTMLElement | null>(null);

  // Stick to the scroll panel's top edge, not below its padding, where rows
  // would show through. The page sits in more than one panel, so ask it.
  useLayoutEffect(() => {
    const bar = barRef.current;
    let el = bar?.parentElement ?? null;
    while (el && !/(auto|scroll)/.test(getComputedStyle(el).overflowY)) el = el.parentElement;
    scroller.current = el;
    if (bar && el) bar.style.top = `-${getComputedStyle(el).paddingTop}`;
  }, [isShown]);

  /** Switching from deep in a long list goes to the new tab's first row, not into the middle of it. */
  const scrollToTabs = () => {
    const anchor = anchorRef.current;
    const bar = barRef.current;
    const panel = scroller.current;
    const gap = anchor && bar ? anchor.getBoundingClientRect().top - bar.getBoundingClientRect().top : 0;
    // scroll the panel only: scrollIntoView moves the whole app too
    if (panel && gap < -1) panel.scrollTop += gap;
  };

  return { anchorRef, barRef, scrollToTabs };
}
