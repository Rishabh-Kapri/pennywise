import { useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useAppSelector } from '@/app/hooks';
import { selectLoanAccounts, selectSettledLoans } from '@/features/accounts/store/accountSlice';
import { selectAllLoanMetadata } from '../store/loanSlice';
import { useLoanLinks } from '../useLoanLinks';
import { payoffSummary } from '../utils/payoffCalculator';
import { useLoanHistory } from './useLoanHistory';

/** The loan the page shows, with its terms, payment history and how far along it is. */
export function useSelectedLoan() {
  // rendered as a Settings section, so the selected loan rides on ?account=
  const [searchParams, setSearchParams] = useSearchParams();
  const id = searchParams.get('account') ?? undefined;
  const openLoans = useAppSelector(selectLoanAccounts);
  const settledLoans = useAppSelector(selectSettledLoans);
  const loanAccounts = useMemo(() => [...openLoans, ...settledLoans], [openLoans, settledLoans]);
  const allMetadata = useAppSelector(selectAllLoanMetadata);

  const selectedAccount = useMemo(
    () => loanAccounts.find((acc) => acc.id === id) ?? loanAccounts[0] ?? null,
    [loanAccounts, id],
  );

  const links = useLoanLinks(selectedAccount?.id ?? '', loanAccounts, allMetadata);
  const original = selectedAccount?.id ? (allMetadata[selectedAccount.id] ?? null) : null;
  // refetch when a payment lands (balance) or the terms are edited
  const terms = links.current;
  const loanMeta = useMemo(
    () =>
      original && terms
        ? { ...original, interestRate: terms.rate, monthlyPayment: terms.amount }
        : original,
    [original, terms],
  );
  const { history, error: historyError } = useLoanHistory(
    selectedAccount?.id,
    `${links.revision}:${selectedAccount?.balance ?? 0}:${JSON.stringify(loanMeta)}:${links.prepaidKey}`,
  );

  const payoff = useMemo(
    () => (loanMeta && selectedAccount ? payoffSummary(loanMeta, selectedAccount.balance ?? 0, history) : null),
    [selectedAccount, loanMeta, history],
  );

  const select = (accountId: string) =>
    setSearchParams({ section: 'loans', account: accountId }, { replace: true });

  return { openLoans, settledLoans, loanAccounts, selectedAccount, original, loanMeta, links, history, historyError, payoff, select };
}
