import { useEffect, useRef } from 'react';
import { Link } from 'react-router-dom';
import { ArrowUpRight } from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { forecastEndpoint } from '@/app/startupRequests';
import { Card } from '@/components/common';
import { BudgetAccountNames } from '@/features/accounts/types/account.types';
import { BankLogo } from '@/features/accounts/components/BankLogo/BankLogo';
import { fetchAllAccounts } from '@/features/accounts/store/accountSlice';
import { itemNote, type Forecast } from '@/features/planning/forecast';
import { useResource } from '@/features/planning/useResource';
import { LoadingState } from '@/utils';
import { getLocaleDate, shortDay } from '@/utils/date.utils';
import { formatBudgetAmount } from '@/utils/format';
import { More, Pending } from './Parts';
import styles from './Dashboard.module.css';

export function Accounts() {
  const dispatch = useAppDispatch();
  const { budgetAccounts: accounts, loading } = useAppSelector((state) => state.accounts);
  const total = accounts.reduce((sum, account) => sum + (account.balance ?? 0), 0);
  return (
    <Card title="Budget accounts" actions={<More to="/accounts">View all</More>} className={styles.accounts}>
      {accounts.length ? (
        <>
          <div className={styles.deck}>
            {accounts.map((account) => (
              <Link to={`/accounts?account=${account.id}`} key={account.id} className={styles.account}>
                <span className={styles.bank}>
                  <span className={styles.logo}>
                    <BankLogo name={account.name} bank={account.bank} type={account.type} />
                  </span>
                  <span className={styles.name}>{account.name}</span>
                  <ArrowUpRight size={16} weight="bold" />
                </span>
                <strong>{formatBudgetAmount(account.balance ?? 0)}</strong>
                <span className={styles.kind}>
                  {BudgetAccountNames.find((item) => item.value === account.type)?.name}
                  {account.suffix && <span>•••• {account.suffix.slice(-4)}</span>}
                </span>
              </Link>
            ))}
          </div>
          <div className={styles.total}>
            <span>Current balance</span>
            <strong>{formatBudgetAmount(total)}</strong>
          </div>
        </>
      ) : loading === LoadingState.SUCCESS ? (
        <p className={styles.empty}>Add a checking, savings or credit card account to see its balance.</p>
      ) : (
        <Pending failed={loading === LoadingState.ERROR} label="accounts" retry={() => dispatch(fetchAllAccounts())} />
      )}
    </Card>
  );
}

export function ComingUp({ revision }: { revision: number }) {
  const { data, error, reload } = useResource<Forecast>(forecastEndpoint);
  const last = useRef(revision);
  useEffect(() => {
    if (last.current !== revision) reload();
    last.current = revision;
  }, [revision, reload]);

  const items = data?.items ?? [];
  const risk = data?.accounts.filter((a) => a.short).sort((a, b) => a.short!.date.localeCompare(b.short!.date))[0];
  return (
    <Card title="Next 30 days" actions={<More to="/plan">Forecast</More>} className={styles.upcoming}>
      {!data || error ? (
        <Pending failed={!!error} label="the forecast" retry={reload} />
      ) : (
        <div>
          {risk?.short && (
            <Link to="/plan" className={styles.warning}>
              {risk.name} could be short by {formatBudgetAmount(risk.short.amount)} on {shortDay(risk.short.date)}.
            </Link>
          )}
          {items.length === 0 && <p className={styles.empty}>No expected payments in the next 30 days.</p>}
          {items.slice(0, 5).map((item, index) => (
            <div key={index} className={styles.row}>
              <time dateTime={item.date}>
                <span>{getLocaleDate(item.date, { month: 'short' }, ['en-IN'])}</span>
                {getLocaleDate(item.date, { day: 'numeric' }, ['en-IN'])}
              </time>
              <div className={styles.name}>
                {item.name}
                <small>
                  {[data.accounts.find((a) => a.id === item.accountId)?.name, itemNote(item)]
                    .filter(Boolean)
                    .join(' · ')}
                </small>
              </div>
              <strong className={item.amount > 0 ? styles.positive : ''}>
                {item.amount > 0 && '+'}
                {formatBudgetAmount(item.amount)}
              </strong>
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}
