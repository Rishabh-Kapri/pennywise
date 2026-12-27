import type { ComponentProps } from 'react';
import styles from './SelectBox.module.css';

interface Props extends ComponentProps<'input'> {
  indeterminate?: boolean;
  /** A row's own box: ticking it leaves an inline edit open. */
  inRow?: boolean;
}

/** The tick box at the start of a row, and of the column header. Clicking around it doesn't open the row. */
export function SelectBox({ indeterminate = false, inRow, ...input }: Props) {
  return (
    <label className={styles.cell} data-bulk-select={inRow} onClick={(event) => event.stopPropagation()}>
      <input
        type="checkbox"
        className={styles.checkbox}
        ref={(box) => {
          if (box) box.indeterminate = indeterminate;
        }}
        {...input}
      />
    </label>
  );
}
