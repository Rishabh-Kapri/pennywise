import { useEffect, useMemo, useState } from 'react';
import { MagnifyingGlass } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { Button, Chip, ChipGroup, Pill } from '@/components/common';
import type { CipherPrediction } from '@/features/transactions/types/transaction.types';
import { formatCount } from '@/utils/format';
import { HistoryTable, type HistoryRow } from './HistoryTable';
import { SOURCES, categoryChanged, payeeChanged, sourceOf, type PredictionSource } from './predictions';
import { SettingsCard } from './SettingsCard';
import { SourceDot } from './SourceTag';
import card from './SettingsCard.module.css';
import styles from './HistoryCard.module.css';

const PAGE_SIZE = 25;

export function HistoryCard({ predictions }: { predictions: CipherPrediction[] }) {
  const { allPayees } = useAppSelector((state) => state.payees);
  const { allCategories } = useAppSelector((state) => state.categories);
  const [query, setQuery] = useState('');
  const [sourceFilter, setSourceFilter] = useState<PredictionSource | 'ALL'>('ALL');
  const [correctedOnly, setCorrectedOnly] = useState(false);
  const [limit, setLimit] = useState(PAGE_SIZE);
  const [expandedId, setExpandedId] = useState<string | null>(null);

  const rows = useMemo<HistoryRow[]>(() => {
    const payeeName = (id?: string | null) => (id ? allPayees.find((p) => p.id === id)?.name : undefined);
    const categoryName = (id?: string | null) => (id ? allCategories.find((c) => c.id === id)?.name : undefined);
    return predictions
      .map((p) => ({
        ...p,
        source: sourceOf(p),
        payee: payeeName(p.predictedPayeeId),
        category: categoryName(p.predictedCategoryId),
        actualPayee: payeeName(p.actualPayeeId) ?? null,
        actualCategory: categoryName(p.actualCategoryId) ?? null,
        changed: payeeChanged(p) || categoryChanged(p),
      }))
      .sort((a, b) => (b.createdAt ?? '').localeCompare(a.createdAt ?? ''));
  }, [predictions, allPayees, allCategories]);

  const sourceCounts = useMemo(() => {
    const c: Partial<Record<PredictionSource, number>> = {};
    for (const row of rows) c[row.source] = (c[row.source] ?? 0) + 1;
    return c;
  }, [rows]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return rows.filter(
      (row) =>
        (sourceFilter === 'ALL' || row.source === sourceFilter) &&
        (!correctedOnly || row.changed) &&
        (!q ||
          [row.payee, row.category, row.extractedPayee, row.extractedAccount, row.actualPayee, row.actualCategory]
            .filter(Boolean)
            .some((text) => text!.toLowerCase().includes(q))),
    );
  }, [rows, query, sourceFilter, correctedOnly]);

  // A new filter starts from the first page.
  useEffect(() => setLimit(PAGE_SIZE), [query, sourceFilter, correctedOnly]);

  const shown = filtered.slice(0, limit);

  return (
    <SettingsCard
      icon={<MagnifyingGlass size={18} weight="duotone" />}
      title="Prediction history"
      description="Every prediction, newest first. Open one to see what was read from the email and why."
      aside={<Pill>{formatCount(rows.length)}</Pill>}
    >
      {rows.length === 0 ? (
        <p className={card.text}>No predictions yet.</p>
      ) : (
        <>
          <div className={styles.toolbar}>
            <label className={styles.searchField}>
              <MagnifyingGlass size={15} aria-hidden="true" />
              <input
                type="search"
                value={query}
                placeholder="Search payee, category or account"
                aria-label="Search predictions"
                onChange={(event) => setQuery(event.target.value)}
              />
            </label>
            <ChipGroup aria-label="Filter by source">
              <Chip active={sourceFilter === 'ALL'} onClick={() => setSourceFilter('ALL')}>
                All
              </Chip>
              {SOURCES.filter((s) => sourceCounts[s.id]).map((source) => (
                <Chip
                  key={source.id}
                  active={sourceFilter === source.id}
                  count={sourceCounts[source.id]}
                  onClick={() => setSourceFilter(sourceFilter === source.id ? 'ALL' : source.id)}
                >
                  <SourceDot source={source.id} />
                  {source.label}
                </Chip>
              ))}
            </ChipGroup>
            <label className={styles.toggle}>
              <input type="checkbox" checked={correctedOnly} onChange={(e) => setCorrectedOnly(e.target.checked)} />
              <span className={styles.toggleTrack} aria-hidden="true" />
              Corrected only
            </label>
          </div>

          {filtered.length === 0 ? (
            <p className={card.text}>Nothing matches these filters.</p>
          ) : (
            <HistoryTable rows={shown} expandedId={expandedId} onExpand={setExpandedId} />
          )}

          {filtered.length > 0 && (
            <div className={styles.tableFooter}>
              <span>
                Showing {formatCount(shown.length)} of {formatCount(filtered.length)}
              </span>
              {shown.length < filtered.length && (
                <Button variant="secondary" size="sm" onClick={() => setLimit(limit + PAGE_SIZE)}>
                  Show more
                </Button>
              )}
            </div>
          )}
        </>
      )}
    </SettingsCard>
  );
}
