import { useState, useEffect, type FormEvent } from 'react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { createAccount } from '@/features/accounts/store/accountSlice';
import { selectSelectedMonth } from '@/features/budget/store/budgetSlice';
import { isDay, isLoanNumber, today } from '../useLoanLinks';
import { createLoanMetadata, updateLoanMetadata } from '../store/loanSlice';
import { LoanAccountNames, type Account, type LoanAccountType } from '@/features/accounts/types/account.types';
import { apiClient, errorMessage, toast } from '@/utils';
import { fetchAllCategoryGroups } from '@/features/category/store/categorySlice';
import type { LoanMetadata } from '../types/loan.types';
import { Button, Field, Input, Select } from '@/components/common';
import { Modal } from '@/components/common/Modal/Modal';
import styles from './LoanAccountForm.module.css';

interface LoanAccountFormProps {
  isOpen: boolean;
  onClose: () => void;
  /** Called with a newly created loan account. */
  onCreated?: (account: Account) => void;
  /** When provided, the form operates in edit mode for loan metadata */
  editData?: {
    accountId: string;
    accountName: string;
    metadata: LoanMetadata;
  };
}

export default function LoanAccountForm({ isOpen, onClose, onCreated, editData }: LoanAccountFormProps) {
  const dispatch = useAppDispatch();
  const selectedMonth = useAppSelector(selectSelectedMonth);
  const isEditMode = !!editData;

  const [name, setName] = useState('');
  const [loanType, setLoanType] = useState<LoanAccountType>(LoanAccountNames[0].value);
  const [balance, setBalance] = useState('');
  const [interestRate, setInterestRate] = useState('');
  const [monthlyPayment, setMonthlyPayment] = useState('');
  const [startDate, setStartDate] = useState('');
  const [firstEmi, setFirstEmi] = useState('');
  const [paymentsFrom, setPaymentsFrom] = useState('');
  const [number, setNumber] = useState('');
  const [byMonth, setByMonth] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Pre-populate fields in edit mode
  useEffect(() => {
    if (editData) {
      setName(editData.accountName);
      setInterestRate(editData.metadata.interestRate.toString());
      setMonthlyPayment(editData.metadata.monthlyPayment.toString());
      setBalance(editData.metadata.originalBalance.toString());
      setStartDate(editData.metadata.loanStartDate);
      setFirstEmi(editData.metadata.firstPaymentDate ?? '');
      setPaymentsFrom(editData.metadata.paymentsFrom ?? '');
      setNumber(editData.metadata.accountNumber ?? '');
      setByMonth(editData.metadata.interestByMonth ?? false);
    } else {
      setName('');
      setBalance('');
      setInterestRate('');
      setMonthlyPayment('');
      setStartDate('');
      setFirstEmi('');
      setPaymentsFrom('');
      setNumber('');
      setByMonth(false);
    }
    // Reopening starts from the saved loan, not an abandoned edit.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isOpen, editData?.accountId]);

  if (!isOpen) return null;

  const isValid =
    name.trim() !== '' &&
    parseFloat(balance) > 0 &&
    parseFloat(interestRate) >= 0 &&
    parseFloat(monthlyPayment) > 0 &&
    isDay(startDate) &&
    startDate <= today() &&
    isDay(firstEmi) &&
    firstEmi >= startDate &&
    (!paymentsFrom || isDay(paymentsFrom)) &&
    isLoanNumber(number);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!isValid) return;

    setSubmitting(true);
    setError(null);

    try {
      if (isEditMode && editData) {
        // Edit mode — update loan metadata via API
        await dispatch(
          updateLoanMetadata({
            accountId: editData.accountId,
            updates: {
              interestRate: parseFloat(interestRate),
              originalBalance: Math.abs(parseFloat(balance)),
              monthlyPayment: parseFloat(monthlyPayment),
              loanStartDate: startDate,
              firstPaymentDate: firstEmi,
              paymentsFrom: paymentsFrom || null,
              accountNumber: number.trim(),
              interestByMonth: byMonth,
            },
          }),
        ).unwrap();
        toast.success('Loan details updated');
        onClose();
      } else {
        // Create mode — create account + category group + category + loan metadata
        const absBalance = Math.abs(parseFloat(balance));

        // 1. Create the account (a loan's balance is negative); this also
        //    reloads accounts and payees, the transfer payee included
        const account = await dispatch(
          createAccount({ name: name.trim(), type: loanType, balance: -absBalance }),
        ).unwrap();

        // 2. Create a paired budget category group for loan payments
        let categoryId: string | undefined;
        try {
          const group = await apiClient.post<Record<string, unknown>>('category-groups', {
            name: `${name.trim()}: Loan`,
          });

          // 3. Create a "Loan Payment" category in the group
          const category = await apiClient.post<Record<string, unknown>>('categories', {
            name: 'Loan Payment',
            categoryGroupId: group.id,
          });
          categoryId = category.id as string;
        } catch (catErr) {
          console.error('Failed to create loan category group:', catErr);
          // Non-fatal — loan account was still created
        }

        // 4. Store loan metadata via API
        await dispatch(
          createLoanMetadata({
            accountId: account.id as string,
            interestRate: parseFloat(interestRate),
            originalBalance: absBalance,
            monthlyPayment: parseFloat(monthlyPayment),
            loanStartDate: startDate,
            firstPaymentDate: firstEmi,
            paymentsFrom: paymentsFrom || null,
            accountNumber: number.trim(),
            interestByMonth: byMonth,
            categoryId,
          }),
        ).unwrap();

        // 5. Show the new loan category group on the budget
        dispatch(fetchAllCategoryGroups(selectedMonth));

        toast.success('Loan account created');

        // Reset form
        setName('');
        setBalance('');
        setInterestRate('');
        setMonthlyPayment('');
        setStartDate('');
        setFirstEmi('');
        setPaymentsFrom('');
        setNumber('');
        setByMonth(false);
        onClose();
        onCreated?.(account);
      }
    } catch (err) {
      const msg = errorMessage(err, 'Failed to save loan account');
      setError(msg);
      toast.error("Couldn't save the loan account", { description: msg });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal isOpen={isOpen} onClose={onClose}>
      <h2 className={styles.title}>{isEditMode ? 'Edit loan details' : 'Add a loan'}</h2>
      <form className={styles.form} onSubmit={handleSubmit}>
        <div className={styles.row}>
          <Field label={isEditMode ? 'Account' : 'Name'}>
            {(id) => (
              <Input
                id={id}
                placeholder="e.g. Home loan"
                value={name}
                disabled={isEditMode}
                autoFocus={!isEditMode}
                onChange={(e) => setName(e.target.value)}
              />
            )}
          </Field>
          {!isEditMode && (
            <Field label="Type">
              {(id) => (
                <Select id={id} value={loanType} onChange={(e) => setLoanType(e.target.value as LoanAccountType)}>
                  {LoanAccountNames.map((lt) => (
                    <option key={lt.value} value={lt.value}>
                      {lt.name}
                    </option>
                  ))}
                </Select>
              )}
            </Field>
          )}
        </div>

        <Field label="Loan account number (optional)" hint="As on your loan statement. The assistant can't see it.">
          {(id) => (
            <Input id={id} maxLength={40} autoComplete="off" value={number} onChange={(e) => setNumber(e.target.value)} />
          )}
        </Field>

        <section className={styles.group}>
          <div>
            <h3>When it began</h3>
            <p className={styles.hint}>Use the original figures. You can add later rate and EMI changes to its history.</p>
          </div>
          <Field label="Amount borrowed (₹)">
            {(id) => (
              <Input id={id} type="number" placeholder="0" min="0" step="0.01" value={balance} onChange={(e) => setBalance(e.target.value)} />
            )}
          </Field>
          <div className={styles.row}>
            <Field label="Interest rate (%)">
              {(id) => (
                <Input
                  id={id}
                  type="number"
                  placeholder="8.5"
                  min="0"
                  step="0.01"
                  value={interestRate}
                  onChange={(e) => setInterestRate(e.target.value)}
                />
              )}
            </Field>
            <Field label="EMI (₹)">
              {(id) => (
                <Input
                  id={id}
                  type="number"
                  placeholder="0"
                  min="0"
                  step="0.01"
                  value={monthlyPayment}
                  onChange={(e) => setMonthlyPayment(e.target.value)}
                />
              )}
            </Field>
          </div>
          <div className={styles.row}>
            <Field label="Disbursed on">
              {(id) => <Input id={id} type="date" max={today()} value={startDate} onChange={(e) => setStartDate(e.target.value)} />}
            </Field>
            <Field label="First EMI on">
              {(id) => <Input id={id} type="date" min={startDate} value={firstEmi} onChange={(e) => setFirstEmi(e.target.value)} />}
            </Field>
          </div>
          <Field
            label="Interest is counted"
            hint="Not sure? Compare a balance under Check with your lender, and Pennywise suggests the one that matches."
          >
            {(id) => (
              <Select id={id} value={byMonth ? 'month' : 'due'} onChange={(e) => setByMonth(e.target.value === 'month')}>
                <option value="due">From one EMI date to the next</option>
                <option value="month">By calendar month</option>
              </Select>
            )}
          </Field>
        </section>

        <Field
          label="EMIs recorded from (optional)"
          hint="Months before your first recorded payment assume the EMI was paid. Set this only if you also record an older prepayment."
        >
          {(id) => <Input id={id} type="date" value={paymentsFrom} onChange={(e) => setPaymentsFrom(e.target.value)} />}
        </Field>

        {error && (
          <div className={styles.error} role="alert">
            {error}
          </div>
        )}

        <div className={styles.actions}>
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" disabled={!isValid || submitting}>
            {submitting ? 'Saving…' : isEditMode ? 'Save changes' : 'Add loan'}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
