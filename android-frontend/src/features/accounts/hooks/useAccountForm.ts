import { nanoid } from '@reduxjs/toolkit';
import { fetchAllPayees } from '../../payees/store/payeeSlice';
import { useState } from 'react';
import { ToastAndroid } from 'react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { todayKey } from '../../../utils/date';
import { errorMessage } from '../../../utils/errors';
import { fetchAllCategoryGroups, fetchInflowAmount } from '../../category/store/categorySlice';
import { fetchAllLoanMetadata } from '../../loans/store/loanSlice';
import { getBankBrand } from '../bankBrands';
import { EMPTY_LOAN, isLoanSetupValid, createLoan, type LoanSetup } from '../loanSetup';
import { fetchAllAccounts, createAccount, updateAccount } from '../store/accountSlice';
import { accountTypeName, isLoanType, type Account, type AccountType } from '../types';
import { useStatementPassword } from './useStatementPassword';

interface AccountFields {
  type: AccountType;
  bankId: string;
  suffix: string;
  /** null until the user types a name; the suggested one stands in */
  name: string | null;
  closed: boolean;
  /** the budget starts counting the account on this day, from `opening` */
  start: string;
  opening: string;
}

function initialFields(account?: Account): AccountFields {
  return {
    type: account?.type ?? 'checking',
    bankId: account?.bank || (account ? (getBankBrand(account.name)?.id ?? '') : ''),
    suffix: account?.suffix ?? '',
    name: account?.id ? account.name : null,
    closed: account?.closed ?? false,
    start: todayKey(),
    opening: ''
  };
}

/** The account form's fields, what is still wrong with them, and saving. */
export function useAccountForm(account: Account | undefined, onSaved: (account: Account) => void) {
  const dispatch = useAppDispatch();
  const selectedMonth = useAppSelector((state) => state.budgets.selectedMonth);
  const isEdit = Boolean(account?.id);
  const [requestId] = useState(() => nanoid());
  const [fields, setFields] = useState(() => initialFields(account));
  const [loan, setLoan] = useState<LoanSetup>(EMPTY_LOAN);
  const password = useStatementPassword(account?.id);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const { type, bankId, suffix } = fields;
  const bank = getBankBrand(null, bankId);
  // "HDFC Credit Card" until the user types their own name
  const name = fields.name ?? (bank ? `${bank.short} ${accountTypeName(type)}` : '');
  const suffixValid = suffix === '' || /^\d{2,6}$/.test(suffix);

  const isNewLoan = !isEdit && isLoanType(type);
  const dated = !isEdit && ['checking', 'savings', 'creditCard'].includes(type);
  const openingAmount = Number(fields.opening) * (type === 'creditCard' ? -1 : 1);
  const openingValid = /^-?\d+(\.\d{1,2})?$/.test(fields.opening) && Number.isFinite(openingAmount);

  const canSave =
    (!dated || (Boolean(fields.start) && openingValid)) &&
    name.trim() !== '' &&
    suffixValid &&
    (!isNewLoan || isLoanSetupValid(loan)) &&
    !saving;

  const saveAccount = () => {
    const shared = { name: name.trim(), bank: bank?.id ?? '', suffix };
    if (account?.id) {
      return dispatch(updateAccount({ id: account.id, edits: { ...shared, closed: fields.closed } })).unwrap();
    }
    if (isNewLoan) return createLoan({ ...shared, type }, loan, requestId);
    return dispatch(
      createAccount({
        ...shared,
        type,
        ...(dated ? { budgetStartDate: fields.start, budgetOpeningBalance: openingAmount } : {})
      })
    ).unwrap();
  };

  const save = async () => {
    if (!canSave) return;
    setSaving(true);
    setError(null);
    try {
      const saved = await saveAccount();
      if (dated) {
        dispatch(fetchInflowAmount());
        if (selectedMonth) dispatch(fetchAllCategoryGroups(selectedMonth));
      }
      if (isNewLoan && saved?.id) {
        dispatch(fetchAllAccounts());
        dispatch(fetchAllPayees());
        dispatch(fetchAllLoanMetadata());
        if (selectedMonth) dispatch(fetchAllCategoryGroups(selectedMonth));
      }
      if (saved?.id) await password.save(saved.id);
      ToastAndroid.show(isEdit ? 'Account updated' : 'Account created', ToastAndroid.SHORT);
      onSaved(saved);
    } catch (err) {
      setError(errorMessage(err, 'Could not save the account.'));
    } finally {
      setSaving(false);
    }
  };

  return {
    isEdit,
    fields,
    update: (patch: Partial<AccountFields>) => setFields((current) => ({ ...current, ...patch })),
    bank,
    name,
    suffixValid,
    /** a new account that budgets from a date and an opening balance */
    dated,
    openingAmount: openingValid ? openingAmount : null,
    isNewLoan,
    loan,
    updateLoan: (patch: Partial<LoanSetup>) => setLoan((current) => ({ ...current, ...patch })),
    password,
    canSave,
    saving,
    error,
    save
  };
}
