import { useState } from 'react';
import { ArrowUUpLeft, HandCoins, Receipt } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import { useCanEdit } from '@/features/sharing/useCanEdit';
import { getTodaysDate, shortDay } from '@/utils/date.utils';
import { readableDay } from '@/utils/day';
import { formatCurrency } from '@/utils/format';
import { ExpectedForm } from './ExpectedForm';
import { FoundList, Progress } from './OwedParts';
import { useCreditChoice } from './useCreditChoice';
import { answeredText, expectedText, expectedTitle, isOpen, lateText } from './owedText';
import { nextWeek, type ExpectedPayment, type ExpectedPayments, type ExpectedTransaction } from './useExpectedPayments';
import { WatchRow, When } from './WatchList';
import styles from './Owed.module.css';

const ICONS = { refund: ArrowUUpLeft, reimbursement: Receipt, lent: HandCoins };

/** A credit picked by hand. */
function Found({ e, credit, h, onDone }: { e: ExpectedPayment; credit: ExpectedTransaction; h: ExpectedPayments; onDone: () => void }) {
  const { question, match } = useCreditChoice(e, credit, h);
  return (
    <div className={styles.suggestion}>
      <div className={styles.row}>
        <span>
          {credit.payee || 'No payee'}{' '}
          <span className={styles.muted}>
            · {shortDay(credit.date)} · {credit.account}
          </span>
        </span>
        <span className={styles.amount}>+{formatCurrency(credit.amount)}</span>
      </div>
      {question}
      <div className={styles.actions}>
        <Button size="sm" variant="secondary" disabled={h.busy} onClick={() => void match().then((done) => done && onDone())}>
          This is it
        </Button>
      </div>
    </div>
  );
}

/** What it's for, what came in, and every way to change it. */
function Details({ e, h, inTransaction }: { e: ExpectedPayment; h: ExpectedPayments; inTransaction?: boolean }) {
  const canEdit = useCanEdit();
  const [mode, setMode] = useState<'edit' | 'find' | 'remove'>();
  const [found, setFound] = useState<ExpectedTransaction[]>();
  const open = isOpen(e);
  const close = () => setMode(undefined);
  const find = () => {
    setMode('find');
    setFound(undefined);
    h.candidates(e.id).then(setFound, () => setFound([]));
  };
  const about = [
    e.transaction && !inTransaction && `For ${e.transaction.payee || 'a payment'} on ${shortDay(e.transaction.date)}`,
    // The row itself has it, unless it's asking or done.
    e.dueDate && (e.suggestion || !open) && `Due ${shortDay(e.dueDate)}`,
    e.note,
  ].filter(Boolean);
  return (
    <>
      {about.length > 0 && <span className={styles.muted}>{about.join(' · ')}</span>}
      {e.received > 0 && open && (
        <>
          <Progress done={e.received} total={e.amount} />
          <span className={styles.muted}>
            {formatCurrency(e.received)} of {formatCurrency(e.amount)} received
          </span>
        </>
      )}
      {e.matches.map((m) => (
        <div key={m.id} className={styles.row}>
          <span className={styles.muted}>
            {formatCurrency(m.amount)} on {shortDay(m.date)}, {m.payee || m.account}
          </span>
          {canEdit && (
            <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.unmatch(e, m.id)}>
              Unlink
            </Button>
          )}
        </div>
      ))}
      {canEdit && mode === 'edit' && (
        <ExpectedForm
          from={{ ...e, dueDate: e.dueDate ?? null }}
          transactionId={e.transaction?.id}
          max={e.transaction ? -e.transaction.amount : undefined}
          refundLimit={e.refundLimit}
          busy={h.busy}
          onSave={(input) => h.update(e, input)}
          onCancel={close}
        />
      )}
      {canEdit && mode === 'find' && (
        <FoundList
          found={found}
          none="No money has come in that could be this."
          render={(c) => <Found key={c.id} e={e} credit={c} h={h} onDone={close} />}
          onClose={close}
        />
      )}
      {canEdit && mode === 'remove' && (
        <div className={styles.row}>
          <span>Remove this? Transactions stay as they are.</span>
          <div className={styles.actions}>
            <Button size="sm" variant="danger" disabled={h.busy} onClick={() => void h.remove(e)}>
              Remove
            </Button>
            <Button size="sm" variant="ghost" onClick={close}>
              Keep
            </Button>
          </div>
        </div>
      )}
      {canEdit && !mode && (
        <div className={styles.actions}>
          {open && (
            <Button size="sm" variant="secondary" onClick={find}>
              Find the payment
            </Button>
          )}
          <Button size="sm" variant="ghost" onClick={() => setMode('edit')}>
            Edit
          </Button>
          {e.status !== 'received' && (
            <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.update(e, { closed: open })}>
              {open ? 'Stop expecting' : 'Expect again'}
            </Button>
          )}
          <Button size="sm" variant="ghost" onClick={() => setMode('remove')}>
            Remove
          </Button>
        </div>
      )}
    </>
  );
}

/** One expected payment, asking about the money that could be it. Opening it shows the rest. */
export function ExpectedRow({ e, h, inTransaction }: { e: ExpectedPayment; h: ExpectedPayments; inTransaction?: boolean }) {
  const canEdit = useCanEdit();
  const [opened, setOpened] = useState(false);
  const suggestion = canEdit && isOpen(e) ? e.suggestion : null;
  const { question, match } = useCreditChoice(e, suggestion, h);
  // The next credit to ask about matters more than the last answer.
  const answer = suggestion ? undefined : h.answers[e.id];
  const { title, text } = answer ? answeredText(e, answer) : { title: expectedTitle(e), text: expectedText(e) };
  const late = lateText(e, getTodaysDate());

  let aside = null;
  if (answer && canEdit) {
    aside = (
      // Its own key, or it fades from the blue button it replaces.
      <Button key="undo" size="sm" variant="secondary" disabled={h.busy} onClick={() => void h.undo(e)}>
        Undo
      </Button>
    );
  } else if (suggestion) {
    aside = (
      <>
        <Button size="sm" variant="primary" disabled={h.busy} onClick={() => void match()}>
          This is it
        </Button>
        <Button size="sm" variant="secondary" disabled={h.busy} onClick={() => void h.refuse(e, suggestion)}>
          Not this one
        </Button>
      </>
    );
  } else if (isOpen(e)) {
    aside = (
      <>
        {late ? <When late>{late}</When> : e.dueDate && <When>{readableDay(e.dueDate)}</When>}
        {canEdit && e.follow?.state === 'check' && (
          <Button size="sm" variant="secondary" disabled={h.busy} onClick={() => void h.update(e, { dueDate: nextWeek(getTodaysDate()) })}>
            Wait another week
          </Button>
        )}
      </>
    );
  }

  return (
    <WatchRow
      icon={ICONS[e.kind]}
      label={`${e.party} ${formatCurrency(e.amount)}`}
      title={title}
      text={text}
      asks={Boolean(suggestion || answer)}
      aside={aside}
      open={opened}
      onToggle={() => setOpened(!opened)}
    >
      {(question || opened) && (
        <>
          {question}
          {opened && <Details e={e} h={h} inTransaction={inTransaction} />}
        </>
      )}
    </WatchRow>
  );
}
