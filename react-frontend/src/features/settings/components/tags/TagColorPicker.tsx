import { useRef, useState } from 'react';
import { CheckIcon } from '@phosphor-icons/react';
import { Popover } from '@/components/common/Popover/Popover';
import { TAG_COLORS } from '@/features/tags/utils';
import styles from './TagColorPicker.module.css';

/** A colour dot that opens a swatch picker. */
export function TagColorPicker({
  id,
  color,
  onSelect,
  label,
}: {
  id: string;
  color: string;
  onSelect: (color: string) => void;
  label: string;
}) {
  const triggerRef = useRef<HTMLButtonElement>(null);
  const [isOpen, setIsOpen] = useState(false);

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        className={styles.dotBtn}
        onClick={() => setIsOpen((open) => !open)}
        aria-label={label}
        aria-expanded={isOpen}
        title="Change colour">
        <span className={styles.dot} style={{ backgroundColor: color }} />
      </button>
      <Popover id={id} isOpen={isOpen} triggerRef={triggerRef} onClose={() => setIsOpen(false)} width={226}>
        <div className={styles.swatchGrid} role="radiogroup" aria-label="Tag colour">
          {TAG_COLORS.map((swatch) => (
            <button
              key={swatch}
              type="button"
              role="radio"
              aria-checked={swatch === color}
              aria-label={swatch}
              className={styles.swatch}
              style={{ backgroundColor: swatch }}
              onClick={() => {
                onSelect(swatch);
                setIsOpen(false);
              }}>
              {swatch === color && <CheckIcon size={14} weight="bold" />}
            </button>
          ))}
        </div>
      </Popover>
    </>
  );
}
