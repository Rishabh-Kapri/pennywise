import { Pressable, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { BarChart, Stat } from '../../../components/charts';
import { LoadingStateView } from '../../../components/LoadingStateView';
import { chartColors } from '../../../theme';
import { formatCurrency, formatSignedCurrency } from '../../../utils/date';
import { monthLabel } from '../cashFlow';
import { useCashFlowSummary } from '../useCashFlowSummary';
import { useMonthPick } from '../../../components/useMonthPick';
import { Empty, MonthDetail, Section } from './reportParts';

function FlowAccountRow({ name, net, detail, closed }: { name: string; net: number; detail: string; closed?: boolean }) {
  return (
    <View style={layout.gapXs}>
      <View style={layout.rowSm}>
        <AppText weight="medium" numberOfLines={1} style={layout.grow}>
          {name}
          {closed ? <AppText variant="caption" tone="faint"> · closed</AppText> : null}
        </AppText>
        <AppText weight="semibold" tabular>
          {formatSignedCurrency(net, true)}
        </AppText>
      </View>
      <AppText variant="caption" tone="faint">
        {detail}
      </AppText>
    </View>
  );
}

const inAndOut = (put: number, taken: number, hint?: string) =>
  `${formatCurrency(put)} in · ${formatCurrency(taken)} out${hint ? ` · ${hint}` : ''}`;

export function InvestingReport({ onOpenLoans }: { onOpenLoans?: () => void }) {
  const { summary, loading } = useCashFlowSummary();
  const { selected, onSelect } = useMonthPick();

  if (!summary) return loading ? <LoadingStateView label="Loading investments" /> : <Empty>No data in this period</Empty>;
  if (summary.invested <= 0 && summary.withdrawn <= 0 && !summary.debtAccounts.length) {
    return (
      <Empty>
        No money moved to or from asset accounts in this period. Transfers to an asset account (mutual funds, stocks, an
        FD) show up here.
      </Empty>
    );
  }

  const net = summary.invested - summary.withdrawn;
  const columns = summary.months.map((month) => ({
    key: month,
    label: monthLabel(month, summary.months.length > 12),
    values: { net: (summary.investedMonthly[month] ?? 0) - (summary.withdrawnMonthly[month] ?? 0) }
  }));
  const pick = selected != null ? summary.months[selected] : null;
  const savingGroups = summary.groups.filter((group) => group.treatment === 'saving');

  return (
    <View style={layout.gapLg}>
      <View style={layout.wrap}>
        <Stat
          label="Put in"
          color={chartColors.invested}
          value={formatCurrency(summary.invested)}
          detail={summary.savedInGroups > 0 ? `Includes ${formatCurrency(summary.savedInGroups)} from saving groups` : 'Moved into asset accounts'}
        />
        <Stat label="Taken out" value={formatCurrency(summary.withdrawn)} detail="Moved back into budget accounts" />
        <Stat
          label={net >= 0 ? 'Net invested' : 'Net withdrawn'}
          value={formatCurrency(Math.abs(net))}
          tone={net >= 0 ? 'success' : 'danger'}
          detail={net >= 0 ? 'New money into investments' : 'More came out than went in'}
        />
      </View>

      <Section title="Net invested by month">
        <Caption>Above the line, more went in than came out. Below it, you drew on your investments.</Caption>
        <BarChart
          columns={columns}
          series={[{ key: 'net', label: 'Net invested', color: chartColors.invested }]}
          selected={selected}
          onSelect={onSelect}
        />
        {pick ? (
          <MonthDetail
            title={monthLabel(pick)}
            rows={[
              { label: 'Put in', value: formatCurrency(summary.investedMonthly[pick] ?? 0) },
              { label: 'Taken out', value: formatCurrency(summary.withdrawnMonthly[pick] ?? 0) }
            ]}
            footer={`Net ${formatSignedCurrency((summary.investedMonthly[pick] ?? 0) - (summary.withdrawnMonthly[pick] ?? 0), true)}`}
          />
        ) : null}
      </Section>

      <Section title="By account">
        {summary.assetAccounts.map((account) => (
          <FlowAccountRow
            key={account.id}
            name={account.name}
            net={account.out - account.in}
            detail={inAndOut(
              account.out,
              account.in,
              account.recategorizedCount > 0 ? `${account.recategorizedCount} filed under a category` : undefined
            )}
            closed={account.closed}
          />
        ))}
        {savingGroups.map((group) => (
          <FlowAccountRow
            key={group.id}
            name={group.name}
            net={group.total}
            detail={inAndOut(Math.max(group.total, 0), Math.max(-group.total, 0), 'saving group')}
          />
        ))}
      </Section>

      {summary.debtAccounts.length ? (
        <Section
          title="Loans & debt"
          right={
            onOpenLoans ? (
              <Pressable onPress={onOpenLoans} hitSlop={8}>
                <AppText variant="caption" weight="semibold" tone="primary">
                  Loans
                </AppText>
              </Pressable>
            ) : null
          }
        >
          {summary.debtAccounts.map((account) => (
            <FlowAccountRow
              key={account.id}
              name={account.name}
              net={account.out - account.in}
              detail={`${formatCurrency(account.out)} paid · ${formatCurrency(account.in)} borrowed`}
            />
          ))}
        </Section>
      ) : null}
    </View>
  );
}
