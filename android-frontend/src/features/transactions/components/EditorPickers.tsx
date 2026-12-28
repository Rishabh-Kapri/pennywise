import type { RefObject } from 'react';
import { DatePickerOverlay } from '../../../components/DatePicker';
import { PickerOverlay } from '../../../components/Picker';
import type { TransactionForm } from '../hooks/useTransactionDraft';
import type { DraftOptions } from '../hooks/useDraftOptions';
import type { DraftSplit } from '../hooks/useDraftSplit';
import type { TxnDraft } from '../transactionDraft';
import { SplitOverlay } from './SplitOverlay';

type ReceiptItemPicker = { item: string; categoryId: string | null; picked: (id: string) => void };
export type Overlay = 'account' | 'payee' | 'category' | 'split' | 'date' | ReceiptItemPicker | null;

interface Props {
  form: TransactionForm;
  options: DraftOptions;
  split: DraftSplit;
  /** What the Back button closes inside the split, while something is open there. */
  splitBack: RefObject<(() => void) | null>;
  overlay: Overlay;
  onClose: () => void;
}

/** The picker the form has open, over the whole sheet. Keyed, so each opens with its own search and scroll. */
export function EditorPickers({ form, options, split, splitBack, overlay, onClose }: Props) {
  const { draft, update, createAndPickPayee } = form;
  const pick = (patch: Partial<TxnDraft>) => {
    update(patch);
    onClose();
  };
  if (!overlay) return null;
  if (typeof overlay === 'object') {
    return (
      <PickerOverlay
        title={overlay.item}
        options={split.categoryOptions}
        selectedId={overlay.categoryId}
        searchPlaceholder="Search categories"
        onSelect={(id) => {
          if (id && id !== overlay.categoryId) overlay.picked(id);
          onClose();
        }}
        onClose={onClose}
      />
    );
  }
  if (overlay === 'date') {
    return <DatePickerOverlay value={draft.date} onSelect={(date) => pick({ date })} onClose={onClose} />;
  }
  if (overlay === 'split') {
    return (
      <SplitOverlay
        total={form.total}
        initialParts={split.parts}
        options={split.categoryOptions}
        canRemove={split.active}
        back={splitBack}
        onSave={(parts) => {
          split.apply(parts);
          onClose();
        }}
        onClose={onClose}
      />
    );
  }
  const pickers = {
    account: { title: 'Account', options: options.accountOptions, searchPlaceholder: 'Search accounts' },
    payee: {
      title: 'Payee',
      options: options.payeeOptions,
      searchPlaceholder: 'Search or add a payee',
      autoFocusSearch: !draft.payeeId,
      onCreate: (name: string) => void createAndPickPayee(name).then((added) => added && onClose())
    },
    category: {
      title: 'Category',
      options: options.categoryOptions,
      searchPlaceholder: 'Search categories',
      clearLabel: 'Uncategorized'
    }
  };
  return (
    <PickerOverlay
      key={overlay}
      {...pickers[overlay]}
      selectedId={draft[`${overlay}Id`]}
      onSelect={(id) => pick({ [`${overlay}Id`]: id })}
      onClose={onClose}
    />
  );
}
