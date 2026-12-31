import { Link } from 'react-router-dom';
import { CategoryMark } from '../Dashboard/CategoryMark';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { activityDates } from '@/app/startupRequests';
import { Card, Pill } from '@/components/common';
import { categoryLabel } from '@/features/transactions/split';
import { TransactionStatus } from '@/features/transactions/types/transaction.types';
import { transactionNet } from '@/features/transactions/utils/amount';
import { LoadingState } from '@/utils';
import { getLocaleDate } from '@/utils/date.utils';
import { formatBudgetAmount } from '@/utils/format';
import { fetchDashboardActivity } from '../../store/dashboardSlice';
import { More, Pending } from '../Dashboard/Parts';
import styles from '../Dashboard/Dashboard.module.css';

export default function RecentActivity({ month }: { month: string }) {
  const dispatch = useAppDispatch();
  const { activity, activityLoading } = useAppSelector((state) => state.dashboard);
  const failed = activityLoading === LoadingState.ERROR;
  const opening = useAppSelector((state) => state.budgets.selectedBudget?.metadata?.startingBalPayeeId);
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const rows = activity?.month === month ? activity.rows : null;

  return (
    <Card
      title="Latest transactions"
      className={styles.recent}
      actions={
        <More to="/transactions" state={{ period: activityDates(month) }}>
          View all
        </More>
      }
    >
      {failed || !rows ? (
        <Pending failed={failed} label="transactions" retry={() => dispatch(fetchDashboardActivity(month))} />
      ) : !rows.length ? (
        <p className={styles.empty}>No transactions recorded for this month.</p>
      ) : (
        <div>
          {rows.map((txn) => {
            const net = transactionNet(txn);
            const other = txn.transferAccountId && accounts.find((a) => a.id === txn.transferAccountId);
            const title = other ? `${net < 0 ? 'To' : 'From'} ${other.name}` : txn.payeeName || 'No payee';
            const detail = txn.transferAccountId
              ? 'Transfer'
              : opening && txn.payeeId === opening
                ? 'Opening balance'
                : categoryLabel(txn.categoryName, txn.categoryParts) || 'Uncategorized';
            const rejected = txn.status === TransactionStatus.REJECTED;
            return (
              <Link key={txn.id} to={`/transactions/${txn.id}`} className={styles.row}>
                <CategoryMark name={detail} />
                <div className={styles.name}>
                  {title}
                  <small>
                    {detail} · {txn.accountName}
                  </small>
                </div>
                <time dateTime={txn.date}>
                  {getLocaleDate(txn.date, { day: 'numeric', month: 'short' }, ['en-IN'])}
                </time>
                {txn.status === TransactionStatus.UNAPPROVED && (
                  <Pill size="sm" tone="accent">
                    Pending
                  </Pill>
                )}
                {rejected && <Pill size="sm">Rejected</Pill>}
                <strong
                  className={rejected ? styles.rejected : net > 0 && !txn.transferAccountId ? styles.positive : ''}
                >
                  {net > 0 && '+'}
                  {formatBudgetAmount(net)}
                </strong>
              </Link>
            );
          })}
        </div>
      )}
    </Card>
  );
}
