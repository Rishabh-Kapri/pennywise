import { useRef, useState } from 'react';
import { InfoIcon } from '@phosphor-icons/react';
import { IconButton } from '@/components/common';
import { Popover } from '@/components/common/Popover/Popover';
import styles from './TagFormatInfo.module.css';

const FORMAT_EXAMPLES: [string, string][] = [
  ['goa-dec-2025', 'Goa · Dec 2025'],
  ['new-delhi-march-2026', 'New Delhi · Mar 2026'],
  ['manali_sept_26', 'Manali · Sep 2026'],
  ['jaipur-02-2026', 'Jaipur · Feb 2026'],
];

/** ⓘ next to the title: explains the place-month-year names the list understands. */
export function TagFormatInfo() {
  const triggerRef = useRef<HTMLButtonElement>(null);
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      <IconButton
        label="Tag name formats"
        size="sm"
        ref={triggerRef}
        aria-expanded={isOpen}
        icon={<InfoIcon size={19} />}
        onClick={() => setIsOpen(true)}
        onMouseEnter={() => setIsOpen(true)}
        onMouseLeave={() => setIsOpen(false)}
      />
      <Popover
        id="tag-format-info"
        isOpen={isOpen}
        triggerRef={triggerRef}
        onClose={() => setIsOpen(false)}
        width={340}
        alignment="start">
        <div className={styles.body}>
          <p className={styles.title}>Dated tags</p>
          <p className={styles.text}>
            Name a tag <code className={styles.code}>place-month-year</code> and it's grouped by year and shown as
            place and month.
          </p>
          <ul className={styles.examples}>
            {FORMAT_EXAMPLES.map(([raw, shown]) => (
              <li key={raw}>
                <code className={styles.code}>{raw}</code>
                <span className={styles.arrow}>→</span>
                <span>{shown}</span>
              </li>
            ))}
          </ul>
          <ul className={styles.rules}>
            <li>Separate parts with <code className={styles.code}>-</code>, <code className={styles.code}>_</code> or a space</li>
            <li>Month: short or full name, or 1–12</li>
            <li>Year: 4 digits, or 2 (26 = 2026)</li>
            <li>Any other name is listed under Other</li>
          </ul>
        </div>
      </Popover>
    </>
  );
}
