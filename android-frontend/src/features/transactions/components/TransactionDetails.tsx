import { CardEMI } from '../../emi/CardEMI';
import { ExpectBack } from '../../owed/ExpectBack';
import { Payer } from '../../sharing/Household';
import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { ActivityIndicator, Platform, Pressable, StyleSheet, Text, View } from 'react-native';
import { ArrowLeftRight, ChevronDown, ChevronUp, Clock, MessageSquareText, Sparkle } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { TransferConfirmation } from './TransferConfirmation';
import { AppText } from '../../../components/AppText';
import { apiClient } from '../../../utils/api';
import { formatCurrency, formatRelativeDay } from '../../../utils/date';
import { colors, radii, spacing } from '../../../theme';
import type { Transaction, TransactionSource, TransactionSourceKind } from '../types';

const KIND_LABELS: Record<TransactionSourceKind, string> = {
  EMAIL: 'Email',
  SMS: 'SMS',
  STATEMENT_LINE: 'Statement line'
};

// Banks state their own clock, and cipher reads it as IST. Showing it in the
// phone's zone would move the time off the date the transaction carries.
const IST_OFFSET_MINUTES = 5 * 60 + 30;

/** "2:35 PM" for a time the bank gave, or '' when it gave none. */
export function formatSourceTime(occurredAt?: string | null): string {
  if (!occurredAt) return '';
  const when = new Date(occurredAt);
  if (Number.isNaN(when.getTime())) return '';
  const ist = new Date(when.getTime() + IST_OFFSET_MINUTES * 60_000);
  const hours = ist.getUTCHours();
  const minutes = String(ist.getUTCMinutes()).padStart(2, '0');
  return `${hours % 12 || 12}:${minutes} ${hours < 12 ? 'AM' : 'PM'}`;
}

function formatPoints(points: number): string {
  // formatCurrency groups digits the Indian way without building an Intl formatter
  return `${points < 0 ? '−' : '+'}${formatCurrency(Math.abs(points)).replace('₹', '')} pts`;
}

/** The bank messages behind a transaction. Empty for one made by hand. */
function useTransactionSources(transactionId?: string) {
  const [sources, setSources] = useState<TransactionSource[]>([]);
  const [isLoading, setIsLoading] = useState(Boolean(transactionId));
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!transactionId) return;
    let ignore = false;
    setIsLoading(true);
    setError(null);
    apiClient
      .get<TransactionSource[]>(`transactions/${transactionId}/sources`)
      .then((list) => {
        if (!ignore) setSources(list ?? []);
      })
      .catch((err: unknown) => {
        if (ignore) return;
        setSources([]);
        setError(err instanceof Error ? err.message : 'Failed to load sources');
      })
      .finally(() => {
        if (!ignore) setIsLoading(false);
      });
    return () => {
      ignore = true;
    };
  }, [transactionId]);

  return { sources, isLoading, error };
}

function Fact({ icon, label, children }: { icon: ReactNode; label: string; children: ReactNode }) {
  return (
    <View style={styles.fact}>
      <View style={styles.factIcon}>{icon}</View>
      <AppText variant="caption" muted style={styles.factLabel}>
        {label}
      </AppText>
      <View style={styles.factValue}>{children}</View>
    </View>
  );
}

function SourceFact({ label, value }: { label: string; value?: string | null }) {
  if (!value) return null;
  return (
    <View style={styles.sourceFact}>
      <AppText variant="caption" muted>
        {label}
      </AppText>
      <AppText variant="caption" weight="medium" numberOfLines={2} style={styles.sourceFactValue} selectable>
        {value}
      </AppText>
    </View>
  );
}

function SourceCard({ source }: { source: TransactionSource }) {
  const heading = [KIND_LABELS[source.kind] ?? source.kind, source.occurredOn, formatSourceTime(source.occurredAt)]
    .filter(Boolean)
    .join(' · ');
  const sign = source.direction === 'CREDIT' ? '+' : source.direction === 'DEBIT' ? '−' : '';
  return (
    <View style={styles.sourceCard}>
      <AppText variant="label" tone="faint">
        {heading}
      </AppText>
      <SourceFact label="Channel" value={source.channel} />
      <SourceFact label="Merchant" value={source.merchant} />
      <SourceFact label="UPI ID" value={source.vpa} />
      <SourceFact label="Reference" value={source.ref} />
      <SourceFact label="Account" value={source.accountHint ? `••${source.accountHint}` : undefined} />
      <SourceFact label="Amount" value={source.amount !== undefined ? `${sign}${formatCurrency(source.amount)}` : undefined} />
      <SourceFact
        label="Reward points"
        value={source.rewardPoints !== undefined && source.rewardPoints !== null ? formatPoints(source.rewardPoints) : undefined}
      />
      {/* the bank's text, shown as plain text */}
      {source.rawText ? (
        <Text selectable style={styles.rawText}>
          {source.rawText}
        </Text>
      ) : null}
    </View>
  );
}

/**
 * What the web's detail panel shows beyond the editable fields: the time the
 * bank gave, card reward points, the other side of a transfer, and the bank
 * messages and summary behind the transaction.
 */
export function TransactionDetails({ txn }: { txn: Transaction }) {
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const loaded = useAppSelector((state) => state.transactions.transactions);
  const { sources, isLoading, error } = useTransactionSources(txn.id);
  const [open, setOpen] = useState(false);

  // the list carries the time; the sources cover a row loaded before it did
  const time =
    formatSourceTime(txn.occurredAt) ||
    sources.map((source) => formatSourceTime(source.occurredAt)).find(Boolean) ||
    '';
  const rewards = useMemo(() => {
    const withPoints = sources.filter((source) => source.rewardPoints !== undefined && source.rewardPoints !== null);
    if (!withPoints.length) return null;
    return {
      points: withPoints.reduce((sum, source) => sum + (source.rewardPoints ?? 0), 0),
      statements: withPoints.length
    };
  }, [sources]);

  const inflow = (txn.inflow ?? 0) > 0;
  const transferAccount = accounts.find((account) => account.id === txn.transferAccountId);
  const linked = loaded.find((other) => other.id === txn.transferTransactionId);
  const hasTransfer = Boolean(txn.transferAccountId || txn.transferTransactionId);

  const facts: ReactNode[] = [];
  if (time) {
    facts.push(
      <Fact key="time" icon={<Clock size={15} color={colors.muted} />} label="Time">
        <AppText variant="caption" weight="medium">{`${time} · from the bank's message`}</AppText>
      </Fact>
    );
  }
  if (rewards) {
    facts.push(
      <Fact key="rewards" icon={<Sparkle size={15} color={rewards.points < 0 ? colors.danger : colors.warning} />} label="Rewards">
        <AppText variant="caption" weight="semibold" tone={rewards.points < 0 ? 'danger' : undefined}>
          {formatPoints(rewards.points)}
        </AppText>
        <AppText variant="caption" muted>
          {rewards.statements === 1 ? 'on a card statement' : `on ${rewards.statements} card statements`}
        </AppText>
      </Fact>
    );
  }
  if (hasTransfer) {
    facts.push(
      <Fact key="transfer" icon={<ArrowLeftRight size={15} color={colors.muted} />} label={`Transfer ${inflow ? 'from' : 'to'}`}>
        <AppText variant="caption" weight="medium" numberOfLines={1}>
          {transferAccount?.name ?? 'Another account'}
        </AppText>
        {linked ? (
          <AppText variant="caption" muted numberOfLines={1}>
            {`${formatRelativeDay(linked.date)} · ${linked.payeeName || linked.accountName}`}
          </AppText>
        ) : null}
      </Fact>
    );
  }

  const sourceCount = isLoading ? '' : sources.length ? ` · ${sources.length}` : '';

  return (
    <>
      {!hasTransfer && txn.id && <Payer key={txn.id + String(txn.version)} id={txn.id} />}
      {txn.id && !hasTransfer && accounts.some((a) => a.id === txn.accountId && a.type === 'creditCard') && (
        <CardEMI key={`emi-${txn.id}-${txn.version}`} id={txn.id} canConvert={(txn.amount ?? 0) < 0} />
      )}
      {txn.id && (
        <ExpectBack key={`back-${txn.id}-${txn.version}`} id={txn.id} amount={txn.amount ?? 0} payee={txn.payeeName ?? ''} />
      )}
      {hasTransfer && txn.id && <TransferConfirmation key={txn.id} id={txn.id} />}
      {facts.length ? <View style={styles.facts}>{facts}</View> : null}

      <View style={styles.section}>
        <Pressable
          accessibilityRole="button"
          accessibilityState={{ expanded: open }}
          style={({ pressed }) => [styles.header, pressed && styles.pressed]}
          onPress={() => setOpen((value) => !value)}
        >
          <MessageSquareText size={15} color={colors.primary} />
          <AppText variant="caption" weight="semibold" style={styles.grow}>
            {`Source${sourceCount}`}
          </AppText>
          {isLoading ? <ActivityIndicator size="small" color={colors.faint} /> : null}
          {open ? <ChevronUp size={15} color={colors.faint} /> : <ChevronDown size={15} color={colors.faint} />}
        </Pressable>
        {open ? (
          <View style={styles.body}>
            {isLoading ? (
              <AppText variant="caption" muted>
                Loading sources…
              </AppText>
            ) : error ? (
              <AppText variant="caption" tone="danger">
                {error}
              </AppText>
            ) : sources.length ? (
              sources.map((source) => <SourceCard key={source.id} source={source} />)
            ) : (
              <AppText variant="caption" muted>
                No bank message behind this transaction.
              </AppText>
            )}
            {txn.summary ? (
              <View style={styles.sourceCard}>
                <AppText variant="label" tone="faint">
                  Summary
                </AppText>
                <Text selectable style={styles.rawText}>
                  {txn.summary}
                </Text>
              </View>
            ) : null}
          </View>
        ) : null}
      </View>
    </>
  );
}

const styles = StyleSheet.create({
  facts: {
    backgroundColor: colors.surfaceStrong,
    borderRadius: radii.md,
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.xs
  },
  fact: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.sm,
    paddingVertical: spacing.sm
  },
  factIcon: {
    paddingTop: 1
  },
  factLabel: {
    width: 86
  },
  factValue: {
    flex: 1,
    minWidth: 0,
    gap: 1
  },
  section: {
    backgroundColor: colors.surfaceStrong,
    borderRadius: radii.md,
    overflow: 'hidden'
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    minHeight: 44,
    paddingHorizontal: spacing.lg
  },
  grow: {
    flex: 1
  },
  pressed: {
    opacity: 0.7
  },
  body: {
    gap: spacing.sm,
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.lg
  },
  sourceCard: {
    gap: 6,
    borderRadius: radii.sm,
    backgroundColor: colors.surface,
    padding: spacing.md
  },
  sourceFact: {
    flexDirection: 'row',
    gap: spacing.md
  },
  sourceFactValue: {
    flex: 1,
    textAlign: 'right'
  },
  rawText: {
    color: colors.muted,
    fontSize: 12,
    lineHeight: 17,
    fontFamily: Platform.select({ android: 'monospace', default: undefined }),
    marginTop: spacing.xs
  }
});
