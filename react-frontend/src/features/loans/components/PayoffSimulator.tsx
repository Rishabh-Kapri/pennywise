import { useMemo, useState } from 'react';
import { X } from '@phosphor-icons/react';
import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { IconButton, InputField } from '@/components/common';
import { Modal } from '@/components/common/Modal/Modal';
import { formatCurrency } from '@/utils/format';
import type { LoanMetadata } from '../types/loan.types';
import { formatPayoffDuration, payoffSchedule } from '../utils/payoffCalculator';
import styles from './PayoffSimulator.module.css';

const MUTED = 'var(--color-text-secondary)';
const AXIS_TEXT = { fill: MUTED, fontSize: 12 };
const LINES = [
  { dataKey: 'baseline', name: 'Your EMI only', stroke: MUTED, strokeWidth: 2, strokeDasharray: '6 4' },
  { dataKey: 'target', name: 'With this plan', stroke: 'var(--color-primary)', strokeWidth: 2.5 },
];

function Breakdown({ items }: { items: { label: string; value: string; className?: string }[] }) {
  return (
    <div className={styles.breakdown}>
      {items.map(({ label, value, className = styles.breakdownValue }) => (
        <div key={label} className={styles.breakdownItem}>
          <span className={styles.breakdownLabel}>{label}</span>
          <span className={className}>{value}</span>
        </div>
      ))}
    </div>
  );
}

interface PayoffSimulatorProps {
  loan: LoanMetadata;
  balance: number;
  onClose: () => void;
}

/** What paying more each month, or once, does to a loan's end and interest. */
export default function PayoffSimulator({ loan, balance, onClose }: PayoffSimulatorProps) {
  const { interestRate, monthlyPayment: emi } = loan;
  const [draft, setDraft] = useState({ payment: String(emi), extra: '', extraMonth: '1' });
  const payment = parseFloat(draft.payment) || emi;
  const extra = parseFloat(draft.extra) || 0;
  const extraMonth = parseInt(draft.extraMonth) || 1;
  const fields = [
    { key: 'payment', label: 'Monthly payment (₹)', hint: `Your EMI is ${formatCurrency(emi)}`, min: emi, step: 100 },
    { key: 'extra', label: 'One-off extra payment (₹)', min: 0, step: 100, placeholder: '0' },
    { key: 'extraMonth', label: 'Paid in month', hint: '1 is next month', min: 1 },
  ] as const;

  const { base, target, chart } = useMemo(() => {
    const base = payoffSchedule(balance, interestRate, emi);
    const target = payoffSchedule(balance, interestRate, payment, extra, extraMonth);
    // at most about 60 points, always with the last month
    const longer = base.months.length > target.months.length ? base.months : target.months;
    const step = Math.ceil(longer.length / 60);
    const chart = longer
      .filter(({ month }) => (month - 1) % step === 0 || month === longer.length)
      .map(({ month }) => ({
        month,
        baseline: base.months[month - 1]?.balance ?? 0,
        target: target.months[month - 1]?.balance ?? 0,
      }));
    return { base, target, chart };
  }, [balance, interestRate, emi, payment, extra, extraMonth]);

  const interestSaved = Math.max(base.interest - target.interest, 0);
  const monthsSaved = base.months.length - target.months.length;
  const savedClass = (saved: number) => (saved > 0 ? styles.savingsValue : styles.savingsNeutral);

  return (
    <Modal isOpen onClose={onClose} className={styles.modal}>
      <div className={styles.header}>
        <h2>Try paying more</h2>
        <IconButton label="Close" size="sm" icon={<X size={20} />} onClick={onClose} />
      </div>
      <div className={styles.inputs}>
        {fields.map(({ key, ...field }) => (
          <InputField
            key={key}
            type="number"
            value={draft[key]}
            onChange={(e) => setDraft({ ...draft, [key]: e.target.value })}
            {...field}
          />
        ))}
      </div>
      <Breakdown
        items={[
          { label: 'Interest saved', value: formatCurrency(interestSaved), className: savedClass(interestSaved) },
          {
            label: 'Time saved',
            value: monthsSaved > 0 ? formatPayoffDuration(monthsSaved) : 'None',
            className: savedClass(monthsSaved),
          },
        ]}
      />
      <Breakdown
        items={[
          { label: 'Payoff in', value: formatPayoffDuration(target.months.length) },
          { label: 'Total interest', value: formatCurrency(target.interest) },
          { label: 'Total cost', value: formatCurrency(balance + target.interest) },
        ]}
      />
      <div className={styles.chartContainer}>
        <div className={styles.chartTitle}>Balance over time</div>
        <ResponsiveContainer width="100%" height={280}>
          <LineChart data={chart}>
            <CartesianGrid vertical={false} stroke="var(--color-border-muted)" />
            <XAxis
              dataKey="month"
              tick={AXIS_TEXT}
              label={{ value: 'Months', position: 'insideBottom', offset: -5, fill: MUTED }}
            />
            <YAxis
              tick={AXIS_TEXT}
              tickFormatter={(v: number) => (v >= 100000 ? `${(v / 100000).toFixed(1)}L` : `${(v / 1000).toFixed(0)}K`)}
            />
            <Tooltip
              contentStyle={{
                background: 'var(--color-surface)',
                border: '1px solid var(--color-border)',
                borderRadius: '0.5rem',
                color: 'var(--color-text)',
              }}
              formatter={(value) => formatCurrency(value as number)}
              labelFormatter={(label) => `Month ${label}`}
            />
            {LINES.map((line) => (
              <Line key={line.dataKey} type="monotone" dot={false} {...line} />
            ))}
          </LineChart>
        </ResponsiveContainer>
        <div className={styles.chartLegend}>
          {LINES.map(({ name, strokeDasharray }) => (
            <div key={name} className={styles.legendItem}>
              <span className={strokeDasharray ? styles.legendDashed : styles.legendSolid} />
              {name}
            </div>
          ))}
        </div>
      </div>
    </Modal>
  );
}
