export type ScenarioItem = {
  name: string;
  /** Negative for a cost. */
  amount: number;
  date: string;
  monthly?: boolean;
  /** The last month it repeats, YYYY-MM. */
  until?: string;
  accountId?: string | null;
};
export type Scenario = { id: string; name: string; items: ScenarioItem[] };
export type Side = {
  /** All checking and savings together, by day. */
  balances: number[];
  lowest: number;
  lowestOn: string;
  short: { account: string; date: string; amount: number }[];
  monthlyLeft: number;
  covered?: number;
  goals: { id: string; name: string; projected?: string; onTrack: boolean }[];
};
export type Comparison = { from: string; live: Side; with: Side };

/** One assumption while it's being typed. */
export type Row = { name: string; amount: string; date: string; way: 'cost' | 'income'; monthly: boolean; until: string; accountId: string };
export const newRow = (date: string): Row => ({ name: '', amount: '', date, way: 'cost', monthly: false, until: '', accountId: '' });
export const rowOf = (i: ScenarioItem): Row => ({
  name: i.name,
  amount: String(Math.abs(i.amount)),
  date: i.date,
  way: i.amount < 0 ? 'cost' : 'income',
  monthly: !!i.monthly,
  until: i.until ?? '',
  accountId: i.accountId ?? '',
});
/** The assumption, or undefined while something is missing. */
export function itemOf(r: Row): ScenarioItem | undefined {
  if (!r.name.trim() || !/^\d+(\.\d{1,2})?$/.test(r.amount) || Number(r.amount) <= 0 || !r.date) return undefined;
  if (r.monthly && r.until && r.until < r.date.slice(0, 7)) return undefined;
  return {
    name: r.name.trim(),
    amount: r.way === 'cost' ? -Number(r.amount) : Number(r.amount),
    date: r.date,
    monthly: r.monthly,
    until: r.monthly ? r.until : '',
    accountId: r.accountId || null,
  };
}
/** All of them, or undefined unless every one is complete. */
export function itemsOfRows(rows: Row[]): ScenarioItem[] | undefined {
  const items = rows.map(itemOf);
  return items.length && items.every((i) => i) ? (items as ScenarioItem[]) : undefined;
}
export const comparePath = (items: ScenarioItem[]) => `planning/scenarios/compare?items=${encodeURIComponent(JSON.stringify(items))}`;

type Say = { money: (v: number) => string; month: (key: string) => string; day: (d: string) => string };
/** What differs, side by side. */
export function compareRows(c: Comparison, { money, month, day }: Say): { label: string; live: string; with: string; worse: boolean }[] {
  const year = (s: Side) => s.balances[s.balances.length - 1] ?? 0;
  const rows = [
    { label: 'Cash in a year', live: money(year(c.live)), with: money(year(c.with)), worse: year(c.with) < year(c.live) },
    {
      label: 'Lowest cash',
      live: `${money(c.live.lowest)} on ${day(c.live.lowestOn)}`,
      with: `${money(c.with.lowest)} on ${day(c.with.lowestOn)}`,
      worse: c.with.lowest < c.live.lowest,
    },
    { label: 'Left each month', live: money(c.live.monthlyLeft), with: money(c.with.monthlyLeft), worse: c.with.monthlyLeft < c.live.monthlyLeft },
  ];
  if (c.live.covered !== undefined && c.with.covered !== undefined)
    rows.push({
      label: 'Emergency coverage',
      live: `${c.live.covered} months`,
      with: `${c.with.covered} months`,
      worse: c.with.covered < c.live.covered,
    });
  for (const g of c.live.goals) {
    const changed = c.with.goals.find((x) => x.id === g.id);
    const when = (p?: string) => (p ? month(p) : 'Not at this pace');
    rows.push({
      label: g.name,
      live: when(g.projected),
      with: when(changed?.projected),
      worse: (changed?.projected ?? '9999') > (g.projected ?? '9999'),
    });
  }
  return rows;
}
/** Accounts the scenario pushes below their minimum, or pushes there sooner. */
export const newShortfalls = (c: Comparison) =>
  c.with.short.filter((s) => !c.live.short.some((l) => l.account === s.account && l.date <= s.date && l.amount >= s.amount));
