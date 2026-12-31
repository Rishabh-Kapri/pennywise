import { Bar, BarChart, CartesianGrid, ReferenceLine, Tooltip, XAxis, YAxis } from 'recharts';
import { monthLabel } from '@/features/reports/cashFlow';
import { AXIS_TICK, COLORS, axisCurrency } from '@/features/reports/chartTheme';
import { ChartFrame } from '@/features/reports/components/ReportCharts';
import { TooltipCard } from '@/features/reports/components/ReportParts';
import { formatBudgetAmount } from '@/utils/format';
import type { FlowPoint } from '../../monthlyFlow';

export default function FlowChart({ data }: { data: FlowPoint[] }) {
  const animate = window.matchMedia('(prefers-reduced-motion: no-preference)').matches;
  return (
    <ChartFrame height={174}>
      <BarChart data={data} barGap={3} barCategoryGap="20%" title="Monthly earned income and spending">
        <CartesianGrid vertical={false} stroke="var(--line)" strokeDasharray="3 4" />
        <YAxis tick={AXIS_TICK} axisLine={false} tickLine={false} width={52} tickFormatter={axisCurrency} />
        <XAxis
          dataKey="month"
          tickFormatter={(month) => monthLabel(month, false)}
          tick={AXIS_TICK}
          axisLine={false}
          tickLine={false}
          tickMargin={9}
          interval={0}
        />
        <ReferenceLine y={0} stroke="var(--line)" />
        <Tooltip
          cursor={{ fill: 'color-mix(in srgb,var(--text) 5%,transparent)' }}
          content={({ active, payload }) => {
            const point = payload?.[0]?.payload as FlowPoint | undefined;
            return active && point ? (
              <TooltipCard
                title={monthLabel(point.month)}
                rows={[
                  { name: 'Earned income', value: formatBudgetAmount(point.income), color: COLORS.income },
                  { name: 'Spending', value: formatBudgetAmount(point.spending), color: COLORS.spending },
                ]}
              />
            ) : null;
          }}
        />
        <Bar
          dataKey="income"
          fill={COLORS.income}
          maxBarSize={19}
          radius={[10, 10, 4, 4]}
          isAnimationActive={animate}
          animationDuration={520}
          animationEasing="ease-out"
        />
        <Bar
          dataKey="spending"
          fill={COLORS.spending}
          maxBarSize={19}
          radius={[10, 10, 4, 4]}
          isAnimationActive={animate}
          animationBegin={70}
          animationDuration={520}
          animationEasing="ease-out"
        />
      </BarChart>
    </ChartFrame>
  );
}
