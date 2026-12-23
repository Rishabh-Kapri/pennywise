import { useRef, useState } from 'react';
import { FilePlusIcon, XIcon } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { Button, Field, Modal, Select } from '@/components/common';
import { MAX_BILL_PAGES } from '../../bill';
import { paidFrom } from './paidFrom';
import styles from './Bills.module.css';

const LAST_ACCOUNT = 'pennywise.billAccount';

interface AddBillProps {
  /** The account whose page this is, when it is one. */
  accountId?: string;
  onAdd: (accountId: string, files: File[]) => Promise<boolean>;
  onClose: () => void;
}

/** Picks a bill's file, or photos of its pages, and the account it was paid from. */
export function AddBill({ accountId, onAdd, onClose }: AddBillProps) {
  const accounts = paidFrom(useAppSelector((state) => state.accounts.allAccounts));
  const known = (id: string | null | undefined) => (accounts.some((account) => account.id === id) ? id : undefined);
  const [account, setAccount] = useState(() => known(accountId) ?? known(localStorage.getItem(LAST_ACCOUNT)) ?? '');
  const [files, setFiles] = useState<File[]>([]);
  const [over, setOver] = useState(false);
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);

  const choose = (list: FileList | null) => {
    if (list?.length) setFiles((current) => [...current, ...Array.from(list)].slice(0, MAX_BILL_PAGES));
  };
  const add = async () => {
    setBusy(true);
    localStorage.setItem(LAST_ACCOUNT, account);
    if (await onAdd(account, files)) onClose();
    else setBusy(false);
  };

  return (
    <Modal isOpen onClose={onClose}>
      <div className={styles.dialog} role="group" aria-label="Upload a bill">
        <header className={styles.dialogHeader}>
          <h2>Upload a bill</h2>
          <p>Pennywise reads it and adds the transaction, or attaches it to the payment if you already have it.</p>
        </header>
        <button
          type="button"
          className={`${styles.drop} ${over ? styles.dropOver : ''}`}
          onClick={() => input.current?.click()}
          onDragOver={(event) => {
            event.preventDefault();
            setOver(true);
          }}
          onDragLeave={() => setOver(false)}
          onDrop={(event) => {
            event.preventDefault();
            setOver(false);
            choose(event.dataTransfer.files);
          }}>
          <FilePlusIcon size={24} aria-hidden />
          <span>{files.length ? 'Add another page' : 'Choose a photo or PDF, or drop it here'}</span>
          <span className={styles.quiet}>Several photos are read as pages of one bill.</span>
        </button>
        <input
          ref={input}
          type="file"
          hidden
          multiple
          aria-label="Bill"
          accept="image/jpeg,image/png,image/webp,application/pdf"
          onChange={(event) => {
            choose(event.target.files);
            event.target.value = '';
          }}
        />
        {files.length > 0 && (
          <ul className={styles.files}>
            {files.map((file, index) => (
              <li key={index}>
                <span>{file.name}</span>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={`Remove ${file.name}`}
                  onClick={() => setFiles((current) => current.filter((_, at) => at !== index))}>
                  <XIcon size={14} />
                </Button>
              </li>
            ))}
          </ul>
        )}
        <Field label="Paid from">
          {(id) => (
            <Select id={id} value={account} onChange={(event) => setAccount(event.target.value)}>
              <option value="">Choose an account</option>
              {accounts.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </Select>
          )}
        </Field>
        <div className={styles.dialogActions}>
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" disabled={busy || !account || !files.length} onClick={() => void add()}>
            {busy ? 'Uploading…' : 'Upload'}
          </Button>
        </div>
      </div>
    </Modal>
  );
}
