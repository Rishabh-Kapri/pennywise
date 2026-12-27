import { Stat, StatRow } from '@/features/reports/components/ReportParts';
import { formatCurrency } from '@/utils/format';
import type { LoanMetadata } from '../types/loan.types';
import { formatPayoffDuration, type payoffSummary } from '../utils/payoffCalculator';
import parts from './LoanParts.module.css';
import styles from './LoanSummary.module.css';

interface Props {
  loanMeta: LoanMetadata;
  payoff: ReturnType<typeof payoffSummary>;
  settled?: boolean;
  historyError: boolean;
}

/** What is left, what was paid and when it ends. */
export function LoanSummary({ loanMeta, payoff, settled, historyError }: Props) {
  return (
    <>
      <StatRow>
        <Stat
          label="Left to repay"
          value={payoff.currentBalance}
          detail={`${payoff.percentPaid}% of ${formatCurrency(loanMeta.originalBalance)} repaid`}
        />
        <Stat
          label="Paid so far"
          value={payoff.principalPaid + payoff.interestPaid}
          detail={`${formatCurrency(payoff.principalPaid)} principal, ${formatCurrency(payoff.interestPaid)} interest`}
        />
        {!settled && (
          <>
            <Stat
              label="Interest still to pay"
              value={payoff.remainingInterest}
              detail={`${formatCurrency(payoff.interestPaid + payoff.remainingInterest)} over the whole loan`}
            />
            <Stat
              label="EMI"
              value={loanMeta.monthlyPayment}
              detail={`${loanMeta.interestRate}% a year, ${formatCurrency(payoff.nextInterest)} of the next one is interest`}
            />
          </>
        )}
      </StatRow>
      <div className={styles.progress}>
        <div
          className={styles.track}
          role="progressbar"
          aria-label="Principal repaid"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={payoff.percentPaid}
        >
          <i style={{ width: `${payoff.percentPaid}%` }} />
        </div>
        <p className={parts.muted}>
          {!payoff.exact
            ? historyError
              ? "Couldn't load the payment history, so every payment is counted as principal for now."
              : 'Loading the payment history…'
            : settled
              ? 'This loan is settled.'
              : `At this EMI the loan ends in ${payoff.payoffDate.toLocaleDateString('en-IN', { month: 'long', year: 'numeric' })}, ${formatPayoffDuration(payoff.payoffMonths)} from now.`}
        </p>
      </div>
    </>
  );
}
