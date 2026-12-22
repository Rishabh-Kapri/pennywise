import { useEffect, useState } from 'react';
import { apiClient } from '../../utils/api';

type Part = { accountId: string; amount: number; rate: number };
type Plan = { sourceId: string; effectiveOn: string; parts: Part[] };
type Payment = {
  sourceId: string;
  id: string;
  version: number;
  date: string;
  total: number;
  review: boolean;
  manual: boolean;
  parts: Part[];
};
type Links = { revision: number; plans: Plan[]; payments: Payment[] };
type Terms = { interestRate: number; monthlyPayment: number; loanStartDate: string };
type Draft = { accountId: string; amount: string; rate: string };
const path = 'loan-metadata/links';
const today = () => {
  const d = new Date();
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 10);
};

export function useLoanLinks(
  id: string,
  accounts: { id?: string; name: string; budgetId: string; balance?: number }[],
  metadata: Record<string, Terms>,
) {
  const [links, setLinks] = useState<Links>();
  const [draft, setDraft] = useState<Draft[]>([]);
  const [date, setDate] = useState('');
  const [payment, setPayment] = useState<Payment>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [reload, setReload] = useState(0);
  const key = JSON.stringify(accounts.map((a) => [a.budgetId, a.id, a.balance]));
  useEffect(() => {
    let live = true;
    setDraft([]);
    setLinks(undefined);
    setError('');
    if (id)
      apiClient
        .get<Links>(path)
        .then((value) => {
          if (live) setLinks(value);
        })
        .catch(() => {
          if (live) setError('Could not load linked payments.');
        });
    return () => {
      live = false;
    };
  }, [key, id, reload]);
  const plans = (links?.plans ?? []).filter((p) => p.parts.some((x) => x.accountId === id));
  const source = plans[0]?.sourceId ?? id;
  const current = plans.find((p) => p.effectiveOn <= today())?.parts.find((p) => p.accountId === id);
  const payments = (links?.payments ?? []).filter((p) => p.sourceId === source);
  const choices = accounts.flatMap((a) =>
    a.id && metadata[a.id] && a.id !== id && !links?.plans.some((p) => p.parts.some((x) => x.accountId === a.id))
      ? [a.id]
      : [],
  );
  const name = (accountId: string) => accounts.find((a) => a.id === accountId)?.name ?? 'Loan';
  function begin(plan?: Plan, entry?: Payment) {
    const selected = entry ? plans.find((p) => p.effectiveOn <= entry.date) : plan;
    const members = selected?.parts.map((p) => p.accountId) ?? [id, choices[0]];
    setPayment(entry);
    setError('');
    setDate(
      entry?.date ??
        plan?.effectiveOn ??
        members
          .map((k) => metadata[k].loanStartDate)
          .sort()
          .pop() ??
        today(),
    );
    setDraft(
      members.map((accountId) => {
        const term = selected?.parts.find((p) => p.accountId === accountId);
        const actual = entry && !entry.review ? entry.parts.find((p) => p.accountId === accountId) : undefined;
        return {
          accountId,
          amount: String(actual?.amount ?? term?.amount ?? metadata[accountId].monthlyPayment),
          rate: String(term?.rate ?? metadata[accountId].interestRate),
        };
      }),
    );
  }
  function change(index: number, field: keyof Draft, value: string) {
    setDraft((rows) =>
      rows.map((row, i) =>
        i !== index
          ? row
          : field === 'accountId'
            ? {
                accountId: value,
                amount: String(metadata[value].monthlyPayment),
                rate: String(metadata[value].interestRate),
              }
            : { ...row, [field]: value },
      ),
    );
  }
  const total = draft.reduce((sum, p) => sum + Math.round(Number(p.amount) * 100), 0);
  const valid =
    /^\d{4}-\d{2}-\d{2}$/.test(date) &&
    draft.every(
      (p) =>
        metadata[p.accountId]?.loanStartDate <= date &&
        /^\d+(\.\d{1,2})?$/.test(p.amount) &&
        /^\d+(\.\d{1,3})?$/.test(p.rate),
    ) &&
    total > 0 &&
    (!payment || total === Math.round(payment.total * 100));
  async function save() {
    if (!valid || busy || !links) return;
    setBusy(true);
    setError('');
    try {
      await apiClient.post(path, {
        revision: links.revision,
        sourceId: source,
        effectiveOn: date,
        paymentId: payment?.id,
        paymentVersion: payment?.version,
        parts: draft.map((p) => ({ accountId: p.accountId, amount: Number(p.amount), rate: Number(p.rate) })),
      });
      setDraft([]);
      setReload((v) => v + 1);
    } catch {
      setError('Could not save. Check the amounts and dates or refresh if the loans changed.');
    } finally {
      setBusy(false);
    }
  }
  return {
    plans,
    payments,
    source,
    current,
    choices,
    name,
    begin,
    draft,
    date,
    setDate,
    payment,
    change,
    total: total / 100,
    valid,
    save,
    busy,
    error,
    ready: !!links,
    revision: links?.revision,
    refresh: () => setReload((v) => v + 1),
    cancel: () => {
      setDraft([]);
      setError('');
    },
  };
}
