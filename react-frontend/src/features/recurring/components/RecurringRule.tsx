import { EditOnly } from '@/features/sharing/EditOnly';
import { PauseIcon, PencilSimpleIcon, PlayIcon, TrashIcon, XIcon } from '@phosphor-icons/react';
import { Button, IconButton, Pill } from '@/components/common';
import { getLocaleDate } from '@/utils/date.utils';
import { formatAmount } from '@/utils/format';
import { describeSchedule, type RecurringTransaction } from '../types/recurring.types';
import { isFinished } from '../ruleForm';
import styles from './RecurringRule.module.css';

const DATE = { month: 'short', day: 'numeric', year: 'numeric' } as const;

interface Props {
  rule: RecurringTransaction;
  isDue: boolean;
  isConfirmingDelete: boolean;
  onConfirmDelete: (asking: boolean) => void;
  onDelete: () => void;
  onTogglePaused: () => void;
  onEdit: () => void;
}

export function RecurringRule({
  rule,
  isDue,
  isConfirmingDelete,
  onConfirmDelete,
  onDelete,
  onTogglePaused,
  onEdit,
}: Props) {
  const finished = isFinished(rule);
  return (
    <li className={rule.paused || finished ? styles.ruleCardPaused : styles.ruleCard}>
      <div className={styles.ruleMain}>
        <div className={styles.ruleTitleRow}>
          <span className={styles.ruleName}>{rule.name}</span>
          {finished && (
            <Pill size="sm" caps>
              Finished
            </Pill>
          )}
          {rule.paused && !finished && (
            <Pill size="sm" caps>
              Paused
            </Pill>
          )}
          {isDue && (
            <Pill tone="warning" size="sm" caps>
              Due
            </Pill>
          )}
        </div>
        <div className={styles.ruleMeta}>
          {describeSchedule(rule.frequency, rule.intervalCount)}
          {finished ? '' : ` · next ${getLocaleDate(rule.nextDate, DATE)}`}
          {rule.endDate ? ` · until ${getLocaleDate(rule.endDate, DATE)}` : ''}
        </div>
        <div className={styles.ruleMeta}>
          {rule.payeeName ?? 'No payee'}
          {' · '}
          {rule.categoryName ?? 'Uncategorized'}
          {' · '}
          {rule.accountName}
          {rule.mode === 'track' && ' · waits for the payment'}
        </div>
      </div>

      <div className={styles.ruleRight}>
        <span className={rule.amount > 0 ? styles.amountInflow : styles.amountOutflow}>
          {rule.amount > 0 ? '+' : '−'}
          {formatAmount(Math.abs(rule.amount))}
        </span>
        <EditOnly><div className={styles.ruleActions}>
          {isConfirmingDelete ? (
            <>
              <Button
                variant="danger"
                size="sm"
                onClick={onDelete}>
                Delete?
              </Button>
              <IconButton
                label="Cancel delete"
                size="sm"
                icon={<XIcon size={16} />}
                onClick={() => onConfirmDelete(false)}
              />
            </>
          ) : (
            <>
              {!finished && (
                <IconButton
                  label={rule.paused ? 'Resume rule' : 'Pause rule'}
                  size="sm"
                  title={rule.paused ? 'Resume' : 'Pause'}
                  icon={rule.paused ? <PlayIcon size={16} /> : <PauseIcon size={16} />}
                  onClick={onTogglePaused}
                />
              )}
              <IconButton
                label="Edit rule"
                size="sm"
                title="Edit"
                icon={<PencilSimpleIcon size={16} />}
                onClick={onEdit}
              />
              <IconButton
                label="Delete rule"
                size="sm"
                title="Delete"
                icon={<TrashIcon size={16} />}
                onClick={() => onConfirmDelete(true)}
              />
            </>
          )}
        </div></EditOnly>
      </div>
    </li>
  );
}
