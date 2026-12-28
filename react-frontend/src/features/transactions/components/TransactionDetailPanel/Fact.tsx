import type { ReactNode } from 'react';
import parts from './PanelParts.module.css';

interface Props {
  label: string;
  /** Styles the value, which wraps unless this says otherwise. */
  className?: string;
  title?: string;
  /** Puts the value under the label, across the full width. */
  stacked?: boolean;
  children: ReactNode;
}

/** A label and its value: one row of a `facts` list. */
export function Fact({ label, className = parts.factWrap, title, stacked, children }: Props) {
  return (
    <div className={`${parts.fact} ${stacked ? parts.stackedFact : ''}`}>
      <dt>{label}</dt>
      <dd className={className} title={title}>
        {children}
      </dd>
    </div>
  );
}
