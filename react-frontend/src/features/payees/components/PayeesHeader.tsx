import { Plus } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import type { Payee, PayeeStats } from '../types/payee.types';
import styles from './PayeesHeader.module.css';

interface Props {
  payees: Payee[];
  statsById: Record<string, PayeeStats>;
  ruleCount: number;
  onCreate: () => void;
}

export function PayeesHeader({ payees, statsById, ruleCount, onCreate }: Props) {
  const regular = payees.filter((payee) => !payee.transferAccountId);
  const unusedCount = regular.filter((payee) => payee.id && !(statsById[payee.id]?.transactionCount ?? 0)).length;

  return (
    <header className={styles.top}>
      <div className={styles.titleBlock}>
        <h1>Payees</h1>
        <p>Who you pay, and the rules that recognise them in bank emails.</p>
      </div>
      <div className={styles.topActions}>
        <dl className={styles.stats}>
          <div>
            <dt>Payees</dt>
            <dd>{regular.length}</dd>
          </div>
          <div>
            <dt>Rules</dt>
            <dd>{ruleCount}</dd>
          </div>
          <div>
            <dt>Unused</dt>
            <dd>{unusedCount}</dd>
          </div>
        </dl>
        <Button variant="primary" onClick={onCreate}>
          <Plus size={16} weight="bold" /> New payee
        </Button>
      </div>
    </header>
  );
}
