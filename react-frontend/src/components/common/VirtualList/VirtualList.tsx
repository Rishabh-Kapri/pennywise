import { memo, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ComponentType, type CSSProperties } from 'react';

/** Rows kept ready above and below the ones on screen. */
const OVERSCAN = 3;

export interface VirtualRowProps {
  index: number;
  /** Places the row in the list. Must go on its outermost element. */
  style: CSSProperties;
}

interface Props<P extends object> {
  className?: string;
  rowCount: number;
  rowHeight: (index: number) => number;
  rowComponent: ComponentType<P & VirtualRowProps>;
  /** Passed to every row. Keep it memoized, or every row draws again. */
  rowProps: P;
  onRowsRendered?: (visible: { startIndex: number; stopIndex: number }) => void;
}

interface View {
  top: number;
  height: number;
}

/** The first and last row in view. `offsets` holds each row's top, then the list's height. */
function visibleRows(offsets: number[], { top, height }: View): [number, number] {
  const last = offsets.length - 2;
  const rowAt = (y: number) => {
    let low = 0;
    let high = last;
    while (low < high) {
      const middle = Math.ceil((low + high) / 2);
      if (offsets[middle] <= y) low = middle;
      else high = middle - 1;
    }
    return low;
  };
  return [rowAt(top), rowAt(top + height - 1)];
}

interface RowProps {
  component: ComponentType<VirtualRowProps>;
  rowProps: object;
  index: number;
  top: number;
  height: number;
}

const Row = memo(function Row({ component: Component, rowProps, index, top, height }: RowProps) {
  return (
    <Component
      {...rowProps}
      index={index}
      style={{ position: 'absolute', left: 0, width: '100%', height, transform: `translateY(${top}px)` }}
    />
  );
});

/**
 * A scrolling list that only draws the rows in view. The first render already
 * has them: it assumes the list is as tall as the window instead of drawing
 * nothing until it has been measured.
 */
export function VirtualList<P extends object>({
  className,
  rowCount,
  rowHeight,
  rowComponent,
  rowProps,
  onRowsRendered,
}: Props<P>) {
  const listRef = useRef<HTMLDivElement | null>(null);
  const [view, setView] = useState<View>(() => ({ top: 0, height: window.innerHeight }));

  const offsets = useMemo(() => {
    const tops = [0];
    for (let index = 0; index < rowCount; index++) tops.push(tops[index] + rowHeight(index));
    return tops;
  }, [rowCount, rowHeight]);

  // Scrolling within the same rows changes nothing here.
  const show = useCallback(
    (next: View) =>
      setView((current) => {
        const [start, stop] = visibleRows(offsets, current);
        const [nextStart, nextStop] = visibleRows(offsets, next);
        return start === nextStart && stop === nextStop ? current : next;
      }),
    [offsets],
  );

  useLayoutEffect(() => {
    const list = listRef.current;
    if (!list) return;
    const observer = new ResizeObserver(([entry]) => show({ top: list.scrollTop, height: entry.contentRect.height }));
    observer.observe(list);
    return () => observer.disconnect();
  }, [show]);

  const [startIndex, stopIndex] = visibleRows(offsets, view);

  useEffect(() => {
    if (rowCount > 0) onRowsRendered?.({ startIndex, stopIndex });
  }, [onRowsRendered, rowCount, startIndex, stopIndex]);

  const rows = [];
  for (let index = Math.max(0, startIndex - OVERSCAN); index <= Math.min(rowCount - 1, stopIndex + OVERSCAN); index++) {
    rows.push(
      <Row
        key={index}
        component={rowComponent as ComponentType<VirtualRowProps>}
        rowProps={rowProps}
        index={index}
        top={offsets[index]}
        height={offsets[index + 1] - offsets[index]}
      />,
    );
  }

  return (
    <div
      ref={listRef}
      role="list"
      className={className}
      style={{ position: 'relative', maxHeight: '100%', flexGrow: 1, overflowY: 'auto' }}
      onScroll={({ currentTarget }) => show({ top: currentTarget.scrollTop, height: currentTarget.clientHeight })}>
      {rows}
      <div aria-hidden style={{ height: offsets[rowCount], width: '100%', zIndex: -1 }} />
    </div>
  );
}
