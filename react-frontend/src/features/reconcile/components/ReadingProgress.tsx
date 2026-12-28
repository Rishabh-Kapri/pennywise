import { progressPercent } from '../hooks/useStatements';
import type { StatementImport } from '../types/reconcile.types';
import parts from './StatementParts.module.css';

/** How many of a statement's pages have been read; sweeps while there's no count yet. */
export function ReadingProgress({ imp }: { imp: StatementImport }) {
  const percent = progressPercent(imp);
  return (
    <div className={parts.progressTrack} aria-hidden>
      <div
        className={percent === null ? parts.progressIndeterminate : parts.progressFill}
        style={percent === null ? undefined : { width: `${Math.max(percent, 4)}%` }}
      />
    </div>
  );
}
