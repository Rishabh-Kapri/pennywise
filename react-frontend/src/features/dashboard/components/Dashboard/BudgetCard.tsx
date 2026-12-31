import { useState } from 'react';
import { Link } from 'react-router-dom';
import { CaretRight, CheckCircle, Wallet, WarningCircle } from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { Button, Card } from '@/components/common';
import { monthTotals } from '@/features/budget/monthTotals';
import { fetchAllCategoryGroups, fetchInflowAmount } from '@/features/category/store/categorySlice';
import { LoadingState } from '@/utils';
import { formatBudgetAmount, formatCount } from '@/utils/format';
import { CategoryMark } from './CategoryMark';
import { More, Pending } from './Parts';
import styles from './Dashboard.module.css';

function ReadyToAssign() {
  const dispatch = useAppDispatch();
  const { inflowAmount: ready, inflowLoaded, inflowLoading } = useAppSelector((state) => state.categories);
  const failed = inflowLoading === LoadingState.ERROR;
  if (!inflowLoaded || failed) {
    return <Pending label="Ready to Assign" failed={failed} retry={() => dispatch(fetchInflowAmount())} height={84} />;
  }
  return (
    <Link to="/budget" className={styles.ready} data-over={ready < 0}>
      <Wallet size={26} weight="duotone" />
      <span className={styles.name}>
        {ready < 0 ? 'Overassigned now' : 'Ready to assign now'}
        <strong>{formatBudgetAmount(Math.abs(ready))}</strong>
      </span>
      <CaretRight size={19} weight="bold" />
    </Link>
  );
}

export function BudgetCard({ month }: { month: string }) {
  const dispatch = useAppDispatch();
  const { allCategoryGroups: groups, groupsMonth, groupsFailed } = useAppSelector((state) => state.categories);
  const [expanded, setExpanded] = useState(false);
  const { assigned, available } = monthTotals(groups, month);
  const short = groups
    .filter((group) => !group.isSystem)
    .flatMap((group) => group.categories ?? [])
    .filter((category) => !category.isSystem && (category.balance?.[month] ?? 0) < 0)
    .sort((a, b) => (a.balance?.[month] ?? 0) - (b.balance?.[month] ?? 0));

  return (
    <Card title="Budget" actions={<More to="/budget">Open budget</More>} className={styles.budget}>
      <ReadyToAssign />
      {groupsMonth !== month || groupsFailed ? (
        <Pending
          failed={!!groupsFailed}
          label="category balances"
          retry={() => dispatch(fetchAllCategoryGroups(month))}
        />
      ) : (
        <>
          <dl className={styles.pair}>
            <div>
              <dt>Assigned</dt>
              <dd>{formatBudgetAmount(assigned)}</dd>
            </div>
            <div>
              <dt>Available</dt>
              <dd className={available < 0 ? styles.negative : ''}>{formatBudgetAmount(available)}</dd>
            </div>
          </dl>
          {short.length ? (
            <div className={styles.attention}>
              <h3>
                <WarningCircle weight="fill" size={17} />
                {formatCount(short.length)} overspent {short.length === 1 ? 'category' : 'categories'}
                {short.length > 3 && (
                  <Button
                    variant="link"
                    size="sm"
                    className={styles.showAll}
                    aria-expanded={expanded}
                    onClick={() => setExpanded(!expanded)}
                  >
                    {expanded ? 'Show less' : 'Show all'}
                  </Button>
                )}
              </h3>
              {(expanded ? short : short.slice(0, 3)).map((category) => (
                <Link key={category.id} to="/budget" state={{ categoryId: category.id }} className={styles.row}>
                  <CategoryMark name={category.name} />
                  <span className={styles.name}>{category.name}</span>
                  <strong className={styles.negative}>{formatBudgetAmount(category.balance?.[month] ?? 0)}</strong>
                  <CaretRight size={14} />
                </Link>
              ))}
            </div>
          ) : (
            <p className={styles.clear}>
              <CheckCircle weight="fill" size={18} /> No overspent categories
            </p>
          )}
        </>
      )}
    </Card>
  );
}
