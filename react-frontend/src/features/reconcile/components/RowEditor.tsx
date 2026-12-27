import { useState } from 'react';
import { ArrowCounterClockwise, CircleNotch, FloppyDisk } from '@phosphor-icons/react';
import { Button, Segmented } from '@/components/common';
import { attempt, toast } from '@/utils';
import { shortDay, signedText } from '../rowText';
import { signedAmount, type StatementRow, type StatementRowEdit } from '../types/reconcile.types';
import styles from './RowEditor.module.css';
import parts from './StatementParts.module.css';

/**
 * Correct a row read wrong: its date, text, amount and whether money went
 * out or came in. What was read is kept, so it can be put back.
 */
export function RowEditor({
  row,
  onSave,
  onRevert,
  onCancel,
}: {
  row: StatementRow;
  onSave: (edit: StatementRowEdit) => Promise<void>;
  onRevert: () => Promise<void>;
  onCancel: () => void;
}) {
  const [date, setDate] = useState(row.date);
  const [time, setTime] = useState(row.time ?? '');
  const [description, setDescription] = useState(row.description);
  const [amount, setAmount] = useState(String(row.amount));
  const [direction, setDirection] = useState(row.direction);
  const [busy, setBusy] = useState(false);

  const run = async (fn: () => Promise<void>, failure: string) => {
    setBusy(true);
    const saved = await attempt(failure, async () => {
      await fn();
      onCancel();
    });
    if (!saved) setBusy(false);
  };

  const save = () => {
    const value = Number(amount.replace(/,/g, ''));
    if (!Number.isFinite(value) || value <= 0) {
      toast.error('Enter an amount more than 0', { description: 'Choose Money in or Money out for its direction.' });
      return;
    }
    const edit: StatementRowEdit = {};
    if (date !== row.date) edit.date = date;
    if (time !== (row.time ?? '')) edit.time = time;
    if (description.trim() !== row.description) edit.description = description.trim();
    if (value !== row.amount) edit.amount = value;
    if (direction !== row.direction) edit.direction = direction;
    if (Object.keys(edit).length === 0) {
      onCancel();
      return;
    }
    void run(() => onSave(edit), "Couldn't save the row");
  };

  return (
    <form
      className={styles.rowEditor}
      onSubmit={(e) => {
        e.preventDefault();
        save();
      }}
    >
      <label className={parts.field}>
        <span>Date</span>
        <input type="date" required value={date} onChange={(e) => setDate(e.target.value)} />
      </label>
      <label className={parts.field}>
        <span>Time</span>
        <input type="time" value={time} onChange={(e) => setTime(e.target.value)} />
      </label>
      <label className={`${parts.field} ${styles.rowEditorText}`}>
        <span>Statement text</span>
        <input required value={description} onChange={(e) => setDescription(e.target.value)} />
      </label>
      <label className={parts.field}>
        <span>Amount</span>
        <input inputMode="decimal" required value={amount} onChange={(e) => setAmount(e.target.value)} />
      </label>
      <div className={`${parts.field} ${styles.direction}`}>
        <span>Direction</span>
        <Segmented
          label="Direction"
          size="md"
          value={direction}
          onChange={setDirection}
          options={[
            { value: 'debit', label: 'Money out' },
            { value: 'credit', label: 'Money in' },
          ]}
        />
      </div>
      <div className={styles.rowEditorActions}>
        {row.edited && (
          <Button
            variant="link"
            disabled={busy}
            title={`Read as ${row.edited.description}, ${signedText(signedAmount(row.edited))} on ${shortDay(row.edited.date)}${row.edited.time ? ` at ${row.edited.time}` : ''}`}
            onClick={() => void run(onRevert, "Couldn't restore the row")}
          >
            <ArrowCounterClockwise size={15} /> Restore what was read
          </Button>
        )}
        <span className={parts.spacer} />
        <Button variant="ghost" disabled={busy} onClick={onCancel}>
          Cancel
        </Button>
        <Button variant="secondary" type="submit" disabled={busy}>
          {busy ? <CircleNotch size={16} className={parts.spin} /> : <FloppyDisk size={16} />}
          Save
        </Button>
      </div>
    </form>
  );
}
