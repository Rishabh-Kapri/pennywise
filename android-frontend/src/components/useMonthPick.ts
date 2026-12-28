import { useState } from 'react';

/** The tapped month of a chart; tapping it again lets go. */
export function useMonthPick() {
  const [selected, setSelected] = useState<number | null>(null);
  const onSelect = (index: number) => setSelected((current) => (current === index ? null : index));
  return { selected, onSelect };
}
