import { useRef, useState } from 'react';
import { Keyboard, Modal, ScrollView, StyleSheet } from 'react-native';
import { SheetOverlay } from '../../../components/Sheet';
import { useHoldUpdates } from '../../../utils/autoUpdate';
import { spacing } from '../../../theme';
import { TransactionAttachments } from './TransactionAttachments';
import { TransactionLocationRow } from './TransactionLocationRow';
import { PredictionSection } from './TransactionPrediction';
import { TransactionDetails } from './TransactionDetails';
import type { TxnDraft } from '../transactionDraft';
import { useTransactionDraft } from '../hooks/useTransactionDraft';
import { useDraftOptions } from '../hooks/useDraftOptions';
import { useDraftSplit } from '../hooks/useDraftSplit';
import { EditorPickers, type Overlay } from './EditorPickers';
import { EditorFooter } from './EditorFooter';
import { EditorSummary } from './EditorSummary';
import { AmountField } from './AmountField';
import { EditorFields } from './EditorFields';
import { TagChoices } from './TagChoices';

/**
 * Full-height sheet for adding or editing a transaction. Render it only while
 * a draft is open: every open starts with no picker showing and the keypad
 * in its default state.
 */
export function TransactionEditor({
  initialDraft,
  onClose,
  onSaved
}: {
  initialDraft: TxnDraft;
  onClose: () => void;
  /** after a save or a delete, so the caller can refresh its lists */
  onSaved: () => void;
}) {
  useHoldUpdates();
  const form = useTransactionDraft(initialDraft, onSaved);
  const { draft, update } = form;
  const options = useDraftOptions(draft);
  const split = useDraftSplit(form, options);
  const [overlay, setOverlay] = useState<Overlay>(null);
  // a new transaction starts on the amount; an edit starts collapsed
  const [keypadOpen, setKeypadOpen] = useState(!initialDraft.id);

  const openOverlay = (next: Overlay) => {
    Keyboard.dismiss();
    setKeypadOpen(false);
    setOverlay(next);
  };

  const splitBack = useRef<(() => void) | null>(null);
  const handleBack = () => {
    if (splitBack.current) splitBack.current();
    else if (overlay) setOverlay(null);
    else onClose();
  };

  return (
    <Modal
      visible
      transparent
      statusBarTranslucent
      navigationBarTranslucent
      animationType="slide"
      onRequestClose={handleBack}
    >
      <SheetOverlay
        title={draft.id ? 'Transaction details' : 'New transaction'}
        onClose={onClose}
        size="tall"
        footer={
          <EditorFooter
            form={form}
            showProblems={!keypadOpen}
            onReject={() => {
              form.reject();
              onClose();
            }}
          />
        }
      >
        <ScrollView
          contentContainerStyle={styles.scroll}
          showsVerticalScrollIndicator={false}
          keyboardShouldPersistTaps="handled"
        >
          {draft.id ? <EditorSummary draft={draft} options={options} /> : null}

          <AmountField
            draft={draft}
            open={keypadOpen}
            onToggle={() => {
              Keyboard.dismiss();
              setKeypadOpen((open) => !open);
            }}
            onDone={() => setKeypadOpen(false)}
            onChange={form.setDraft}
          />

          <EditorFields
            draft={draft}
            options={options}
            split={split}
            onOpen={openOverlay}
            onNote={(note) => update({ note })}
            onNoteFocus={() => setKeypadOpen(false)}
          />

          <TagChoices picked={draft.tagIds} onToggle={form.toggleTag} />

          {draft.id && draft.original ? <TransactionDetails txn={draft.original} /> : null}

          <TransactionLocationRow
            transactionId={draft.id}
            version={draft.version}
            location={draft.location}
            onDraftChange={(location) => update({ location })}
          />

          {draft.id ? (
            <TransactionAttachments
              transactionId={draft.id}
              split={
                split.canSplit && draft.direction === 'outflow'
                  ? {
                      current: draft,
                      nameOf: split.nameOf,
                      onUse: split.apply,
                      onPick: (item, categoryId, picked) => openOverlay({ item, categoryId, picked })
                    }
                  : undefined
              }
            />
          ) : null}
          {draft.id ? <PredictionSection key={draft.id} transactionId={draft.id} /> : null}
        </ScrollView>
      </SheetOverlay>

      <EditorPickers
        form={form}
        options={options}
        split={split}
        splitBack={splitBack}
        overlay={overlay}
        onClose={() => setOverlay(null)}
      />
    </Modal>
  );
}

const styles = StyleSheet.create({
  scroll: {
    gap: spacing.md,
    paddingBottom: spacing.lg
  }
});
