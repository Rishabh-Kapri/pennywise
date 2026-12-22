import { useState, useEffect, type FormEvent } from 'react';
import { X } from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { createAccount } from '@/features/accounts/store/accountSlice';
import { selectSelectedMonth } from '@/features/budget/store/budgetSlice';
import { isDay, today } from '../useLoanLinks';
import { createLoanMetadata, updateLoanMetadata } from '../store/loanSlice';
import { LoanAccountNames, type Account, type LoanAccountType } from '@/features/accounts/types/account.types';
import { apiClient, errorMessage, toast } from '@/utils';
import { fetchAllCategoryGroups } from '@/features/category/store/categorySlice';
import type { LoanMetadata } from '../types/loan.types';
import { Button, Input, Select } from '@/components/common';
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
    } else {
      setName('');
      setBalance('');
      setInterestRate('');
      setMonthlyPayment('');
      setStartDate('');
      setFirstEmi('');
      setPaymentsFrom('');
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
    (!paymentsFrom || isDay(paymentsFrom));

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
    <div className={styles.overlay} onClick={onClose}>
      <div className={styles.modal} onClick={(e) => e.stopPropagation()}>
        <div className={styles.header}>
          <h2>{isEditMode ? 'Edit Loan Details' : 'Add Loan Account'}</h2>
          <Button variant="ghost" size="sm" iconOnly onClick={onClose}>
            <X size={20} />
          </Button>
        </div>

        <form className={styles.form} onSubmit={handleSubmit}>
          {!isEditMode && (
            <>
              <div className={styles.field}>
                <label htmlFor="loan-name">Account Name</label>
                <Input
                  id="loan-name"
                  type="text"
                  placeholder="e.g. Home Mortgage, Car Loan"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  autoFocus
                />
              </div>

              <div className={styles.field}>
                <label htmlFor="loan-type">Loan Type</label>
                <Select
                  id="loan-type"
                  value={loanType}
                  onChange={(e) => setLoanType(e.target.value as LoanAccountType)}
                >
                  {LoanAccountNames.map((lt) => (
                    <option key={lt.value} value={lt.value}>
                      {lt.name}
                    </option>
                  ))}
                </Select>
              </div>
            </>
          )}

          {isEditMode && (
            <div className={styles.field}>
              <label>Account</label>
              <Input type="text" value={name} disabled />
            </div>
          )}

          <div className={styles.field}>
            <label htmlFor="loan-balance">Amount Borrowed (₹)</label>
            <Input
              id="loan-balance"
              type="number"
              placeholder="0.00"
              min="0"
              step="0.01"
              value={balance}
              onChange={(e) => setBalance(e.target.value)}
            />
          </div>

          <div className={styles.row}>
            <div className={styles.field}>
              <label htmlFor="loan-start">Disbursed On</label>
              <Input
                id="loan-start"
                type="date"
                max={today()}
                value={startDate}
                onChange={(e) => setStartDate(e.target.value)}
              />
            </div>
            <div className={styles.field}>
              <label htmlFor="loan-first-emi">First EMI Date</label>
              <Input
                id="loan-first-emi"
                type="date"
                min={startDate}
                value={firstEmi}
                onChange={(e) => setFirstEmi(e.target.value)}
              />
            </div>
          </div>

          <div className={styles.row}>
            <div className={styles.field}>
              <label htmlFor="loan-rate">Interest Rate at Start (%)</label>
              <Input
                id="loan-rate"
                type="number"
                placeholder="6.0"
                min="0"
                step="0.01"
                value={interestRate}
                onChange={(e) => setInterestRate(e.target.value)}
              />
            </div>

            <div className={styles.field}>
              <label htmlFor="loan-payment">EMI at Start (₹)</label>
              <Input
                id="loan-payment"
                type="number"
                placeholder="0.00"
                min="0"
                step="0.01"
                value={monthlyPayment}
                onChange={(e) => setMonthlyPayment(e.target.value)}
              />
            </div>
          </div>

          <div className={styles.field}>
            <label htmlFor="loan-tracked">EMIs Recorded From (optional)</label>
            <Input
              id="loan-tracked"
              type="date"
              value={paymentsFrom}
              onChange={(e) => setPaymentsFrom(e.target.value)}
            />
            <small>
              Enter the amounts from when the loan began, then add later rate changes to its history. Months before your
              first recorded payment assume the EMI was paid. Set this date only if you also record an older prepayment.
            </small>
          </div>

          {error && <div className={styles.error}>{error}</div>}

          <div className={styles.actions}>
            <Button variant="secondary" onClick={onClose}>
              Cancel
            </Button>
            <Button variant="primary" type="submit" disabled={!isValid || submitting}>
              {submitting ? (isEditMode ? 'Saving...' : 'Creating...') : isEditMode ? 'Save Changes' : 'Create Loan'}
            </Button>
          </div>
        </form>
      </div>
    </div>
  );
}
