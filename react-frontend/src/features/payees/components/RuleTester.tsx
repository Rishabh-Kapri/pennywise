import { CheckCircle, Flask, Warning, XCircle } from '@phosphor-icons/react';
import { Input } from '@/components/common';
import type { RuleTestResult } from '../payeeUtils';
import parts from './PayeeParts.module.css';
import styles from './RuleTester.module.css';

interface Props {
  sample: string;
  onSampleChange: (sample: string) => void;
  test: RuleTestResult;
  categoryNameById: Record<string, string>;
}

/** Shows which rule would catch a pasted bank string. */
export function RuleTester({ sample, onSampleChange, test, categoryNameById }: Props) {
  return (
    <section className={`${parts.card} ${styles.tester}`} aria-label="Test a bank string">
      <div className={styles.head}>
        <Flask size={18} />
        <div className={parts.blurb}>
          <h3>Test a bank string</h3>
          <p>Paste a merchant name or UPI handle from a bank email to see which rule catches it.</p>
        </div>
      </div>
      <Input
        className={parts.mono}
        value={sample}
        spellCheck={false}
        placeholder="e.g. SWIGGY INSTAMART or paytmqr045@paytm"
        onChange={(event) => onSampleChange(event.target.value)}
      />
      {sample.trim() && (
        <div className={styles.result} aria-live="polite">
          {test.winner ? (
            test.winner.categoryId ? (
              <p className={parts.sampleYes}>
                <CheckCircle size={16} weight="fill" />
                <span>
                  <code>{test.winner.matchString}</code> assigns <strong>{test.winner.payeeName}</strong> →{' '}
                  <strong>{test.winner.categoryName ?? categoryNameById[test.winner.categoryId]}</strong>
                  {test.matches.length > 1 && ` (also matched by ${test.matches.length - 1} more)`}
                </span>
              </p>
            ) : (
              <p className={parts.hintWarn}>
                <Warning size={16} />
                <span>
                  <code>{test.winner.matchString}</code> matches, but has no category, so the pipeline skips rules
                  and asks AI.
                </span>
              </p>
            )
          ) : (
            <p className={parts.sampleNo}>
              <XCircle size={16} weight="fill" />
              <span>No rule matches. The pipeline will fall back to learned matches and AI.</span>
            </p>
          )}
        </div>
      )}
    </section>
  );
}
