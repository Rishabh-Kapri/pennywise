import { useMemo, useState } from 'react';
import type { CipherPrediction } from '@/features/transactions/types/transaction.types';
import { formatCount } from '@/utils/format';
import { SOURCES, formatPercent, sourceOf, type PredictionSource } from './predictions';
import { SourceDot } from './SourceTag';
import styles from './SourceBreakdown.module.css';

/** Part-to-whole bar of where predictions came from, with a labelled legend. */
export function SourceBreakdown({ predictions }: { predictions: CipherPrediction[] }) {
  const [hovered, setHovered] = useState<PredictionSource | null>(null);
  const total = predictions.length;
  const counts = useMemo(() => {
    const c = Object.fromEntries(SOURCES.map((s) => [s.id, 0])) as Record<PredictionSource, number>;
    for (const p of predictions) c[sourceOf(p)]++;
    return c;
  }, [predictions]);
  const present = SOURCES.filter((s) => counts[s.id] > 0);

  if (total === 0) return null;

  return (
    <div className={styles.breakdown}>
      <div>
        <span className={styles.subheading}>Where predictions come from</span>
      </div>
      <div className={styles.bar} role="img" aria-label="Predictions by source, see the legend for values">
        {present.map((source) => {
          const share = counts[source.id] / total;
          return (
            <div
              key={source.id}
              className={`${styles.barSegment} ${hovered && hovered !== source.id ? styles.barSegmentDim : ''}`}
              data-source={source.id}
              style={{ flexGrow: share }}
              onMouseEnter={() => setHovered(source.id)}
              onMouseLeave={() => setHovered(null)}
            >
              {hovered === source.id && (
                <span className={styles.barTooltip} role="tooltip">
                  <strong>{source.label}</strong>
                  {formatCount(counts[source.id])} · {formatPercent(share)}
                  <small>{source.hint}</small>
                </span>
              )}
            </div>
          );
        })}
      </div>
      <ul className={styles.legend}>
        {present.map((source) => (
          <li
            key={source.id}
            className={hovered && hovered !== source.id ? styles.legendDim : undefined}
            onMouseEnter={() => setHovered(source.id)}
            onMouseLeave={() => setHovered(null)}
          >
            <SourceDot source={source.id} />
            <span className={styles.legendLabel}>{source.label}</span>
            <span className={styles.legendValue}>{formatCount(counts[source.id])}</span>
            <span className={styles.legendShare}>{formatPercent(counts[source.id] / total)}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}
