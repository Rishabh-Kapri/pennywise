import { getTodaysDate as todayKey } from '@/utils/date.utils';
import { selectSelectedMonth } from '@/features/budget/store/budgetSlice';
import { fetchAllCategoryGroups, fetchInflowAmount } from '@/features/category/store/categorySlice';
import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { CreditCardIcon } from '@phosphor-icons/react';
import { Modal } from '@/components/common/Modal/Modal';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { SearchSelect } from '@/components/common/pickers/SearchSelect';
import { apiClient, errorMessage, toast } from '@/utils';
import { createAccount, updateAccount } from '../store/accountSlice';
import { BudgetAccountNames, LoanAccountNames, TrackingAccountNames, type Account } from '../types/account.types';
import LoanAccountForm from '@/features/loans/components/LoanAccountForm';
import { BANK_BRANDS, bankLogoUrl, getBankBrand } from '../bankLogos';
import { Button, Chip, Input } from '@/components/common';
import { DeleteAccount } from './DeleteAccount';
import styles from './AccountFormModal.module.css';

const NEW_TYPE_OPTIONS = [...BudgetAccountNames, ...TrackingAccountNames];
const ALL_TYPE_NAMES = [...NEW_TYPE_OPTIONS, ...LoanAccountNames];
const NO_BANK = 'none';

interface AccountFormModalProps {
  isOpen: boolean;
  onClose: () => void;
  /** Edit this account; leave out to open a new one. */
  account?: Account;
  /** Called with the saved account. */
  onSaved?: (account: Account) => void;
}

/** Open a new account, or (with `account`) edit one: name, bank, last digits, closed. */
export function AccountFormModal({ isOpen, onClose, account, onSaved }: AccountFormModalProps) {
  const dispatch = useAppDispatch();
  const selectedMonth = useAppSelector(selectSelectedMonth);
  const isEdit = Boolean(account);
  const [type, setType] = useState<Account['type']>(account?.type ?? 'checking');
  const [bankId, setBankId] = useState(account?.bank || (account ? (getBankBrand(account.name)?.id ?? '') : ''));
  const [suffix, setSuffix] = useState(account?.suffix ?? '');
  const [name, setName] = useState(account?.name ?? '');
  const [nameEdited, setNameEdited] = useState(isEdit);
  const [closed, setClosed] = useState(account?.closed ?? false);
  const [loan, setLoan] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // Statement PDF password: write-only. hasPassword says one is saved.
  const [statementPassword, setStatementPassword] = useState('');
  const [hasPassword, setHasPassword] = useState(false);
  const [removePassword, setRemovePassword] = useState(false);

  useEffect(() => {
    if (!isOpen || !account?.id) return;
    let live = true;
    apiClient
      .get<{ accountIds: string[] }>('statements/passwords')
      .then((res) => live && setHasPassword(res.accountIds.includes(account.id!)))
      .catch(() => live && setHasPassword(false));
    return () => {
      live = false;
    };
  }, [isOpen, account?.id]);

  const bank = getBankBrand(null, bankId);
  const typeLabel = ALL_TYPE_NAMES.find((option) => option.value === type)?.name ?? '';
  // "HDFC Credit Card" until the user types their own name
  const suggestedName = bank ? `${bank.short} ${typeLabel}` : '';
  const shownName = nameEdited ? name : suggestedName;
  const suffixValid = suffix === '' || /^\d{2,6}$/.test(suffix);
  const [start, setStart] = useState(todayKey);
  const [opening, setOpening] = useState('');
  const dated = !isEdit && ['checking', 'savings', 'creditCard'].includes(type);
  const card = type === 'creditCard';
  const amount = Number(opening) * (card ? -1 : 1);
  const openingValid = /^-?\d+(\.\d{1,2})?$/.test(opening) && Number.isFinite(amount);
  const baseline = dated ? { budgetStartDate: start, budgetOpeningBalance: amount } : {};
  const impact = openingValid
    ? `Ready to Assign changes by ${amount > 0 ? '+' : ''}${amount.toLocaleString('en-IN')}.`
    : 'Enter the balance before the first transaction on this date. Use 0 for a new account.';
  const explanation =
    'Earlier transactions stay in reports and reconciliation without changing your budget. The start date and opening balance are fixed after saving.';
  const canSubmit = (!dated || (Boolean(start) && openingValid)) && shownName.trim() !== '' && suffixValid && !submitting;

  const bankItems = useMemo(
    () => [
      ...BANK_BRANDS.map((brand) => ({
        id: brand.id,
        name: brand.name,
        leading: <img className={styles.bankOptionLogo} src={bankLogoUrl(brand)} alt="" draggable={false} />,
      })),
      { id: NO_BANK, name: 'No bank / other' },
    ],
    [],
  );
  const bankValue = bank?.name ?? (bankId === NO_BANK ? 'No bank / other' : '');

  const reset = () => {
    setLoan(false);
    setOpening('');
    setStart(todayKey());
    setType(account?.type ?? 'checking');
    setBankId(account?.bank || (account ? (getBankBrand(account.name)?.id ?? '') : ''));
    setSuffix(account?.suffix ?? '');
    setName(account?.name ?? '');
    setNameEdited(isEdit);
    setClosed(account?.closed ?? false);
    setStatementPassword('');
    setRemovePassword(false);
    setError(null);
  };

  const close = () => {
    if (submitting) return;
    reset();
    onClose();
  };

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    if (!canSubmit) return;
    setSubmitting(true);
    setError(null);
    try {
      const fields = { name: shownName.trim(), type, bank: bank?.id ?? '', suffix };
      const saved = account?.id
        ? await dispatch(updateAccount({ id: account.id, edits: { ...fields, closed } })).unwrap()
        : await dispatch(createAccount({ ...fields, ...baseline })).unwrap();
      if (dated) {
        dispatch(fetchInflowAmount());
        if (selectedMonth) dispatch(fetchAllCategoryGroups(selectedMonth));
      }
      if (saved?.id && (statementPassword || removePassword)) {
        try {
          await apiClient.put(`statements/passwords/${saved.id}`, {
            password: removePassword ? '' : statementPassword,
          });
        } catch (err) {
          toast.error("The statement password wasn't saved", { description: errorMessage(err, 'Try again.') });
        }
      }
      toast.success(isEdit ? 'Account updated' : 'Account created');
      onClose();
      if (!isEdit) reset();
      onSaved?.(saved);
    } catch (err) {
      setError((err as { message?: string }).message ?? 'Could not save the account.');
    } finally {
      setSubmitting(false);
    }
  };

  // A loan needs its own details: amount borrowed, dates, rate and EMI.
  if (loan) return <LoanAccountForm isOpen={isOpen} onClose={close} onCreated={onSaved} />;

  if (deleting && account) return <DeleteAccount account={account} onBack={() => setDeleting(false)} onClose={onClose} />;

  return (
    <Modal isOpen={isOpen} onClose={close}>
      <form className={styles.form} onSubmit={handleSubmit}>
        <div className={styles.header}>
          <h2>{isEdit ? 'Edit account' : 'New account'}</h2>
          <CreditCardIcon className={styles.headerIcon} size={32} weight="duotone" aria-hidden="true" />
        </div>

        <div className={styles.field}>
          <span className={styles.label} id="account-form-type">
            Type
          </span>
          {isEdit ? (
            <span className={styles.fixedType}>{typeLabel}</span>
          ) : (
            <div className={styles.types} role="radiogroup" aria-labelledby="account-form-type">
              {NEW_TYPE_OPTIONS.map((option) => (
                <Chip
                  key={option.value}
                  role="radio"
                  aria-checked={type === option.value}
                  active={type === option.value}
                  onClick={() => setType(option.value)}
                >
                  {option.name}
                </Chip>
              ))}
              <Chip role="radio" aria-checked={false} active={false} onClick={() => setLoan(true)}>
                Loan or mortgage
              </Chip>
            </div>
          )}
        </div>

        <div className={styles.field}>
          <span className={styles.label}>Bank</span>
          <SearchSelect
            value={bankValue}
            items={bankItems}
            onSelect={(item) => setBankId(item.id)}
            placeholder="Select bank"
            emptyText="No banks found"
            variant="form"
          />
        </div>

        <div className={styles.row}>
          <div className={`${styles.field} ${styles.nameField}`}>
            <label className={styles.label} htmlFor="account-form-name">
              Name
            </label>
            <Input
              id="account-form-name"
              value={shownName}
              placeholder="e.g. HDFC Checking"
              maxLength={80}
              autoFocus
              onChange={(event) => {
                setName(event.target.value);
                setNameEdited(true);
              }}
            />
          </div>
          <div className={`${styles.field} ${styles.suffixField}`}>
            <label className={styles.label} htmlFor="account-form-suffix">
              Last digits
            </label>
            <Input
              id="account-form-suffix"
              className={suffixValid ? '' : styles.inputInvalid}
              value={suffix}
              placeholder="1234"
              inputMode="numeric"
              maxLength={6}
              aria-invalid={!suffixValid}
              onChange={(event) => setSuffix(event.target.value.replace(/\D/g, ''))}
            />
          </div>
        </div>

        {dated && (
          <div className={styles.field}>
            <label className={styles.label} htmlFor="budget-start">
              Budget start date
            </label>
            <Input type="date" id="budget-start" value={start} onChange={(e) => setStart(e.target.value)} />
            <label className={styles.label} htmlFor="opening">
              {card ? 'Amount owed before this date (negative for credit)' : 'Balance before this date'}
            </label>
            <Input id="opening" placeholder="0.00" value={opening} onChange={(e) => setOpening(e.target.value)} />
            <small>{impact}</small>
            <small>{explanation}</small>
          </div>
        )}
        <div className={styles.field}>
          <label className={styles.label} htmlFor="account-form-statement-password">
            Statement PDF password
          </label>
          <Input
            id="account-form-statement-password"
            type="password"
            autoComplete="new-password"
            value={statementPassword}
            disabled={removePassword}
            placeholder={hasPassword ? 'Saved · type to replace' : 'Optional'}
            onChange={(event) => setStatementPassword(event.target.value)}
          />
          <span className={styles.hint}>
            Used to open statements emailed to you for this account. Stored encrypted and never shown again.
          </span>
          {hasPassword && (
            <label className={styles.checkbox}>
              <input
                type="checkbox"
                checked={removePassword}
                onChange={(event) => setRemovePassword(event.target.checked)}
              />
              Remove the saved password
            </label>
          )}
        </div>

        {isEdit && (
          <label className={styles.checkbox}>
            <input type="checkbox" checked={closed} onChange={(event) => setClosed(event.target.checked)} />
            Closed — hide it from the account list and pickers
          </label>
        )}

        {error && (
          <div className={styles.error} role="alert">
            {error}
          </div>
        )}

        <div className={styles.actions}>
          {isEdit && (
            <Button variant="dangerGhost" className={styles.delete} disabled={submitting} onClick={() => setDeleting(true)}>
              Delete account…
            </Button>
          )}
          <Button variant="secondary" onClick={close}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" disabled={!canSubmit}>
            {submitting ? 'Saving…' : isEdit ? 'Save changes' : 'Create account'}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
