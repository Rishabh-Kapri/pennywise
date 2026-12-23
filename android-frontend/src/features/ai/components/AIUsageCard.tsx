import { useEffect, useMemo, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { Coins } from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { IconTile } from '../../../components/IconTile';
import { RowBar, Segmented } from '../../../components/charts';
import { colors, radii, spacing } from '../../../theme';
import { apiClient } from '../../../utils/api';
import { errorMessage } from '../../../utils/errors';

// Port of react-frontend settings/components/AIUsageCard.tsx; keep PURPOSES in step.

interface UsageTotals {
  calls: number;
  failedCalls: number;
  /** Calls whose provider said nothing about cost and whose model has no price; not in costMicros. */
  unpricedCalls: number;
  /** Calls priced from the cost entered for their model, not by the provider. */
  estimatedCalls: number;
  inputTokens: number;
  outputTokens: number;
  cacheReadTokens: number;
  costMicros: number;
}

interface UsageDay extends UsageTotals {
  date: string;
}

interface UsageGroup extends UsageTotals {
  key: string;
  provider?: string;
}

interface UsageSummary {
  since: string;
  totals: UsageTotals;
  days: UsageDay[];
  byPurpose: UsageGroup[];
  byModel: UsageGroup[];
}

const RANGES = [
  { value: '7', label: '7D' },
  { value: '30', label: '30D' },
  { value: '90', label: '90D' }
] as const;
type Range = (typeof RANGES)[number]['value'];

const PURPOSES: Record<string, string> = {
  agent_turn: 'Chat answers',
  title: 'Chat titles',
  memory_observe: 'Chat memory',
  pipeline_check: 'Message check',
  pipeline_extract: 'Message extract',
  pipeline_verify: 'Message verify',
  pipeline_predict: 'Message predict',
  statement_extract: 'Statement reading',
  statement_fallback: 'Statement re-read',
  receipt_read: 'Receipt reading',
  receipt_categorize: 'Receipt categories',
  embedding: 'Embeddings',
  decision: 'Decisions',
  model_test: 'Model tests',
  category_describe: 'Category descriptions',
  parse_extract: 'Email extract (old flow)',
  predict_summarize: 'Email summary (old flow)',
  predict_llm_fallback: 'Email predict (old flow)',
  other: 'Other'
};

const TOP_GROUPS = 6;
const CHART_HEIGHT = 96;

function purposeLabel(key: string): string {
  return PURPOSES[key] ?? key.replace(/_/g, ' ');
}

/** Millionths of a US dollar, as the providers report them: $0, <$0.0001, $0.0042, $0.42. */
function formatUsd(micros: number): string {
  const dollars = micros / 1_000_000;
  if (dollars === 0) return '$0';
  if (dollars < 0.0001) return '<$0.0001';
  if (dollars < 0.01) return `$${dollars.toPrecision(2).replace(/0+$/, '')}`;
  if (dollars < 1000) return `$${dollars.toFixed(2)}`;
  return `$${new Intl.NumberFormat('en-US', { maximumFractionDigits: 0 }).format(dollars)}`;
}

function trimZero(n: number): string {
  return n.toFixed(1).replace(/\.0$/, '');
}

function formatTokens(n: number): string {
  if (n < 1000) return String(n);
  if (n < 1_000_000) return `${trimZero(n / 1000)}k`;
  return `${trimZero(n / 1_000_000)}M`;
}

function formatCount(n: number): string {
  return new Intl.NumberFormat('en-IN').format(n);
}

function isoDay(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

function dayLabel(iso: string): string {
  const [y, m, d] = iso.split('-').map(Number);
  return new Date(y, m - 1, d).toLocaleDateString('en-IN', { day: 'numeric', month: 'short' });
}

/** Every day of the range, with zeros for days without calls, so the bars keep time. */
function fillDays(days: UsageDay[], range: number) {
  const byDate = new Map(days.map((d) => [d.date, d]));
  const out: { date: string; cost: number; calls: number }[] = [];
  const today = new Date();
  for (let i = range - 1; i >= 0; i--) {
    const key = isoDay(new Date(today.getFullYear(), today.getMonth(), today.getDate() - i));
    const day = byDate.get(key);
    out.push({ date: key, cost: day?.costMicros ?? 0, calls: day?.calls ?? 0 });
  }
  return out;
}

function GroupList({ title, groups, label }: { title: string; groups: UsageGroup[]; label: (g: UsageGroup) => string }) {
  const shown = groups.slice(0, TOP_GROUPS);
  const rest = groups.slice(TOP_GROUPS);
  const max = Math.max(...shown.map((g) => g.costMicros), 0);
  return (
    <View style={styles.group}>
      <AppText variant="label" tone="faint">
        {title}
      </AppText>
      {shown.map((g) => (
        <View key={`${g.provider ?? ''}/${g.key}`} style={styles.groupRow}>
          <View style={styles.groupHead}>
            <AppText variant="caption" weight="medium" numberOfLines={1} style={styles.grow}>
              {label(g)}
            </AppText>
            <AppText variant="caption" weight="semibold" tabular>
              {formatUsd(g.costMicros)}
            </AppText>
          </View>
          <RowBar value={g.costMicros} max={max} color={colors.primary} />
          <AppText variant="caption" tone="faint">
            {formatCount(g.calls)} calls
          </AppText>
        </View>
      ))}
      {rest.length > 0 ? (
        <AppText variant="caption" muted>
          {rest.length} more · {formatUsd(rest.reduce((sum, g) => sum + g.costMicros, 0))}
        </AppText>
      ) : null}
    </View>
  );
}

/**
 * What the budget's AI cost: every model call (chat, the message pipeline,
 * statements, embeddings) from llm_usage. Owner only, like the keys it ran on.
 */
export function AIUsageCard() {
  const [range, setRange] = useState<Range>('30');
  const [summary, setSummary] = useState<UsageSummary | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<number | null>(null);

  useEffect(() => {
    let cancelled = false;
    setSelected(null);
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
    apiClient
      .get<UsageSummary>(`ai-usage?days=${range}&tz=${encodeURIComponent(tz)}`)
      .then((res) => {
        if (cancelled) return;
        setSummary(res);
        setError(null);
      })
      .catch((err) => !cancelled && setError(errorMessage(err, "Couldn't load AI usage")));
    return () => {
      cancelled = true;
    };
  }, [range]);

  const days = useMemo(() => (summary ? fillDays(summary.days, Number(range)) : []), [summary, range]);
  const maxCost = Math.max(...days.map((d) => d.cost), 0);
  const totals = summary?.totals;
  const picked = selected !== null ? days[selected] : null;

  return (
    <Card style={styles.card}>
      <View style={styles.header}>
        <IconTile size={38}>
          <Coins size={18} color={colors.primary} />
        </IconTile>
        <View style={styles.grow}>
          <AppText variant="heading">AI usage & cost</AppText>
          <AppText variant="caption" muted>
            Every model call this budget made
          </AppText>
        </View>
      </View>
      <Segmented options={RANGES} value={range} onChange={setRange} />

      {error ? (
        <AppText variant="caption" tone="danger">
          {error}
        </AppText>
      ) : null}
      {!summary && !error ? (
        <AppText variant="caption" muted>
          Loading…
        </AppText>
      ) : null}
      {totals && totals.calls === 0 ? (
        <AppText variant="caption" muted>
          No model calls in the last {range} days.
        </AppText>
      ) : null}

      {summary && totals && totals.calls > 0 ? (
        <>
          <View>
            <AppText variant="display" tabular>
              {formatUsd(totals.costMicros)}
            </AppText>
            <AppText variant="caption" muted>
              spent in the last {range} days
            </AppText>
          </View>
          <View style={styles.stats}>
            <Stat label="Calls" value={formatCount(totals.calls)} />
            <Stat label="Tokens in / out" value={`${formatTokens(totals.inputTokens)} / ${formatTokens(totals.outputTokens)}`} />
            {totals.inputTokens > 0 ? (
              <Stat label="From cache" value={`${Math.round((totals.cacheReadTokens / totals.inputTokens) * 100)}%`} />
            ) : null}
            {totals.failedCalls > 0 ? <Stat label="Failed" value={formatCount(totals.failedCalls)} /> : null}
          </View>
          {totals.unpricedCalls > 0 ? (
            <AppText variant="caption" tone="faint">
              {formatCount(totals.unpricedCalls)} of {formatCount(totals.calls)} calls had no cost reported (local models,
              or a provider that doesn't say), so the total may be low. Add a price to the model to count them.
            </AppText>
          ) : null}
          {totals.estimatedCalls > 0 ? (
            <AppText variant="caption" tone="faint">
              {formatCount(totals.estimatedCalls)} of {formatCount(totals.calls)} calls are priced from the costs you
              entered for their models.
            </AppText>
          ) : null}

          <View style={styles.chart}>
            {days.map((day, index) => (
              <Pressable
                key={day.date}
                accessibilityLabel={`${dayLabel(day.date)}: ${formatUsd(day.cost)}`}
                onPress={() => setSelected(selected === index ? null : index)}
                style={styles.barSlot}
              >
                <View
                  style={[
                    styles.bar,
                    {
                      height: maxCost > 0 ? Math.max((day.cost / maxCost) * CHART_HEIGHT, day.cost > 0 ? 2 : 0) : 0,
                      backgroundColor: selected === index ? colors.primaryDark : colors.primary
                    }
                  ]}
                />
              </Pressable>
            ))}
          </View>
          <AppText variant="caption" muted>
            {picked
              ? `${dayLabel(picked.date)} · ${formatUsd(picked.cost)} · ${formatCount(picked.calls)} calls`
              : 'Tap a bar for that day'}
          </AppText>

          <GroupList title="By what it was for" groups={summary.byPurpose} label={(g) => purposeLabel(g.key)} />
          <GroupList title="By model" groups={summary.byModel} label={(g) => g.key} />
        </>
      ) : null}
    </Card>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <View style={styles.stat}>
      <AppText variant="caption" tone="faint">
        {label}
      </AppText>
      <AppText weight="semibold" tabular>
        {value}
      </AppText>
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    gap: spacing.md
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md
  },
  grow: {
    flex: 1,
    minWidth: 0
  },
  stats: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.lg
  },
  stat: {
    gap: 1
  },
  chart: {
    flexDirection: 'row',
    alignItems: 'flex-end',
    height: CHART_HEIGHT,
    gap: 1
  },
  barSlot: {
    flex: 1,
    height: '100%',
    justifyContent: 'flex-end'
  },
  bar: {
    borderTopLeftRadius: radii.sm / 4,
    borderTopRightRadius: radii.sm / 4
  },
  group: {
    gap: spacing.sm
  },
  groupRow: {
    gap: 3
  },
  groupHead: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm
  }
});
