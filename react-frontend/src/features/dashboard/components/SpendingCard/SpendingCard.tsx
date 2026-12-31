import { useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowLeft, CaretRight } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { activityDates } from '@/app/startupRequests';
import { Button, Card } from '@/components/common';
import { spendingProgress } from '@/features/category/spendingProgress';
import { formatPercent, monthLabel, NIL_ID } from '@/features/reports/cashFlow';
import { COLORS, SERIES } from '@/features/reports/chartTheme';
import { CategoryMark } from '../Dashboard/CategoryMark';
import { formatBudgetAmount } from '@/utils/format';
import type { MonthlyFlow } from '../../monthlyFlow';
import styles from './SpendingCard.module.css';

function Categories({ group, month }: { group: MonthlyFlow['groups'][number]; month: string }) {
  const { allCategoryGroups, groupsMonth, groupsFailed } = useAppSelector((state) => state.categories);
  const categories = new Map(allCategoryGroups.flatMap((g) => g.categories ?? []).map((c) => [c.id, c]));
  return (
    <div className={styles.details}>
      <div className={styles.head}>
        <span>{group.name}</span>
        <span>Spent</span>
        <span>Available</span>
      </div>
      {group.categories.map(({ id, name, amount }) => {
        const category = categories.get(id);
        const available = category && groupsMonth === month && !groupsFailed ? (category.balance?.[month] ?? 0) : null;
        const progress = available !== null && amount > 0 ? spendingProgress(amount, available) : null;
        // The report's nil id means no category. It isn't a filterable id.
        if (id === NIL_ID) {
          return (
            <div key={id} className={styles.line}>
              <span>{name}</span>
              <span>{formatBudgetAmount(amount)}</span>
              <span>—</span>
            </div>
          );
        }
        const period = { ...activityDates(month), category: { id, name } };
        return (
          <Link key={id} to="/transactions" state={{ period }} className={styles.line}>
            <span>
              {name}
              {progress && (
                <span
                  className={styles.track}
                  role="meter"
                  aria-label={`${name} funds used`}
                  aria-valuemin={0}
                  aria-valuemax={100}
                  aria-valuenow={Math.round(progress.percent)}
                  aria-valuetext={progress.over ? 'Overspent' : formatPercent(progress.percent)}
                >
                  <span data-over={progress.over} style={{ width: `${progress.percent}%` }} />
                </span>
              )}
            </span>
            <span>{formatBudgetAmount(amount)}</span>
            <strong className={available !== null && available < 0 ? styles.over : ''}>
              {available === null ? '—' : formatBudgetAmount(available)}
            </strong>
            <CaretRight size={14} />
          </Link>
        );
      })}
    </div>
  );
}

// Round the corners inside each slice. Shrink the gap for very small
// shares and use a continuous ring when one group accounts for everything.
function slice(start: number, share: number) {
  const span = (share / 100) * Math.PI * 2;
  const gap = Math.min(0.045, span / 4);
  const from = (start / 100) * Math.PI * 2 + gap;
  const to = from + span - 2 * gap;
  const point = (angle: number, radius: number) => `${radius * Math.sin(angle)} ${-radius * Math.cos(angle)}`;
  const large = to - from > Math.PI ? 1 : 0;
  return {
    d: `M${point(from, 92)} A92 92 0 ${large} 1 ${point(to, 92)} L${point(to, 71)} A71 71 0 ${large} 0 ${point(from, 71)}Z`,
    strokeWidth: Math.min(4.5, gap * 90),
  };
}

export default function SpendingCard({ flow, refreshing }: { flow: MonthlyFlow; refreshing: boolean }) {
  const [chosen, setChosen] = useState<string>();
  const [highlight, setHighlight] = useState<string>();
  const back = useRef<HTMLButtonElement>(null);
  const [lastGroup, setLastGroup] = useState<string>();
  const trigger = useRef<HTMLButtonElement>(null);
  const group = flow.groups.find((g) => g.id === chosen);
  const previous = flow.trend.at(-2);
  const choose = (id?: string) => {
    if (id) setLastGroup(id);
    setHighlight(undefined);
    setChosen(id);
    requestAnimationFrame(() => (id ? back : trigger).current?.focus({ preventScroll: true }));
  };
  // Net refunds have no meaningful angle. Keep the signed list in that case.
  const showRing = flow.spending > 0 && flow.groups.every((g) => g.amount >= 0);
  let end = 0;
  const segments = flow.groups.map(({ id, name, amount }, i) => {
    const share = showRing ? (amount / flow.spending) * 100 : 0;
    const start = end;
    end += share;
    return { id, name, amount, share, start, color: SERIES[i] ?? COLORS.other };
  });
  const active = segments.find((s) => s.id === highlight);

  return (
    <Card
      title="Spending by group"
      refreshing={refreshing}
      className={styles.card}
      actions={
        group ? (
          <Button ref={back} variant="link" onClick={() => choose()}>
            <ArrowLeft size={14} /> All groups
          </Button>
        ) : (
          previous &&
          previous.spending !== 0 && (
            <span className={styles.previous}>
              {monthLabel(previous.month, false)} total · {formatBudgetAmount(previous.spending)}
            </span>
          )
        )
      }
    >
      {group ? (
        <Categories group={group} month={flow.month} />
      ) : !segments.length ? (
        <p className={styles.empty}>No spending recorded for this month.</p>
      ) : (
        <div className={styles.body}>
          {showRing && (
            <div className={styles.ring} aria-hidden>
              <div className={styles.arcs}>
                <svg viewBox="-100 -100 200 200" onPointerLeave={() => setHighlight(undefined)}>
                  {segments.map(
                    ({ id, color, start, share }) =>
                      share > 0 && (
                        <g
                          key={id}
                          fill={color}
                          stroke={color}
                          strokeLinejoin="round"
                          data-active={active ? id === active.id : undefined}
                          onPointerEnter={() => setHighlight(id)}
                          onClick={() => choose(id)}
                        >
                          {share >= 100 ? (
                            <circle r={81.5} fill="none" strokeWidth={25} />
                          ) : (
                            <path {...slice(start, share)} />
                          )}
                        </g>
                      ),
                  )}
                </svg>
              </div>
              <div className={styles.center} key={active?.id}>
                <span>{active?.name ?? 'Total spent'}</span>
                <strong>{formatBudgetAmount(active?.amount ?? flow.spending)}</strong>
              </div>
            </div>
          )}
          <div className={styles.groups} onPointerLeave={() => setHighlight(undefined)}>
            {segments.map(({ id, name, amount, color, share }) => (
              <Button
                key={id}
                ref={id === lastGroup ? trigger : undefined}
                variant="ghost"
                block
                onClick={() => choose(id)}
                onPointerEnter={() => setHighlight(id)}
                onFocus={(event) => {
                  if (event.currentTarget.matches(':focus-visible')) setHighlight(id);
                }}
                onBlur={() => setHighlight(undefined)}
                className={styles.group}
              >
                <CategoryMark name={name} color={showRing ? color : undefined} />
                <span className={styles.name}>{name}</span>
                {showRing && <span className={styles.share}>{formatPercent(share)}</span>}
                <strong>{formatBudgetAmount(amount)}</strong>
                <CaretRight size={14} />
              </Button>
            ))}
          </div>
        </div>
      )}
    </Card>
  );
}
