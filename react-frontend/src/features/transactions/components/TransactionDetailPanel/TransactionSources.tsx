import type { ReactNode } from 'react';
import type { TransactionSource, TransactionSourceKind } from '../../types/transaction.types';
import { formatSourceTime } from '../../utils/sourceTime';
import { Fact } from './Fact';
import parts from './PanelParts.module.css';
import { formatAmount, formatPoints } from '@/utils/format';

const KIND_LABELS: Record<TransactionSourceKind, string> = {
  EMAIL: 'Email',
  SMS: 'SMS',
  STATEMENT_LINE: 'Statement line',
};

function SourceFact({ label, children }: { label: string; children?: ReactNode }) {
  if (children === undefined || children === null || children === '') return null;
  return <Fact label={label}>{children}</Fact>;
}

function sourceHeading(source: TransactionSource): string {
  const time = formatSourceTime(source.occurredAt);
  const heading = [KIND_LABELS[source.kind] ?? source.kind, source.occurredOn, time].filter(Boolean);
  return heading.join(' · ');
}

function SourceCard({ source }: { source: TransactionSource }) {
  return (
    <div className={parts.sourceCard}>
      <span className={parts.sectionTitle}>{sourceHeading(source)}</span>
      <dl className={parts.facts}>
        <SourceFact label="Channel">{source.channel}</SourceFact>
        <SourceFact label="Merchant">{source.merchant}</SourceFact>
        <SourceFact label="UPI ID">{source.vpa}</SourceFact>
        <SourceFact label="Reference">{source.ref}</SourceFact>
        <SourceFact label="Account">{source.accountHint ? `••${source.accountHint}` : undefined}</SourceFact>
        <SourceFact label="Amount">
          {source.amount !== undefined
            ? `${source.direction === 'CREDIT' ? '+' : source.direction === 'DEBIT' ? '-' : ''}${formatAmount(source.amount)}`
            : undefined}
        </SourceFact>
        <SourceFact label="Reward points">
          {source.rewardPoints !== undefined ? formatPoints(source.rewardPoints) : undefined}
        </SourceFact>
      </dl>
      {/* bank text, shown as text and never as HTML */}
      <pre className={parts.rawTextBlock}>{source.rawText}</pre>
    </div>
  );
}

export function TransactionSources({
  sources,
  isLoading,
  error,
}: {
  sources: TransactionSource[];
  isLoading: boolean;
  error: string | null;
}) {
  if (isLoading) return <span className={parts.emptyValue}>Loading sources...</span>;
  if (error) return <span className={parts.errorText}>{error}</span>;
  if (sources.length === 0) return <span className={parts.emptyValue}>No bank message behind this transaction.</span>;

  return (
    <div className={parts.group}>
      {sources.map((source) => (
        <SourceCard key={source.id} source={source} />
      ))}
    </div>
  );
}
