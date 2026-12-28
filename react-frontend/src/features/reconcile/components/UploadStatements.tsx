import { useRef, useState, type DragEvent } from 'react';
import { CircleNotch, FilePdf, UploadSimple, X } from '@phosphor-icons/react';
import { Button, IconButton } from '@/components/common';
import type { Account } from '@/features/accounts/types/account.types';
import { formatFileSize } from '@/utils/format';
import type { StatementUpload } from '../hooks/useStatementUpload';
import { AccountPicker } from './AccountPicker';
import parts from './StatementParts.module.css';
import styles from './UploadStatements.module.css';

interface UploadStatementsProps {
  upload: StatementUpload;
  accounts: Account[];
  /** Off when every upload goes to one card. */
  asksAccount: boolean;
}

/** Drop or pick statements, then give them an account and password and send them. */
export function UploadStatements({ upload, accounts, asksAccount }: UploadStatementsProps) {
  const { files, uploading } = upload;
  const [dragging, setDragging] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const chooseFile = () => fileInput.current?.click();

  const handleDrop = (event: DragEvent) => {
    event.preventDefault();
    setDragging(false);
    upload.add(event.dataTransfer.files);
  };

  return (
    <>
      <input
        ref={fileInput}
        type="file"
        multiple
        accept=".pdf,application/pdf,.csv,text/csv"
        className={styles.hiddenInput}
        onChange={(e) => {
          upload.add(e.target.files);
          e.target.value = '';
        }}
      />

      <div
        className={`${styles.dropzone} ${dragging ? styles.dragging : ''} ${files.length ? styles.dropzoneStaged : ''}`}
        onDragOver={(e) => {
          e.preventDefault();
          setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={handleDrop}
      >
        {files.length === 0 ? (
          <button type="button" className={styles.dropTarget} onClick={chooseFile}>
            <span className={styles.dropIcon}>
              <UploadSimple size={26} />
            </span>
            <strong>Drop a statement PDF or CSV here</strong>
            <span>
              or <u>choose a file</u> · up to 20 MB · locked PDFs are fine
            </span>
          </button>
        ) : (
          <div className={styles.staged}>
            <ul className={styles.fileList}>
              {files.map((f) => (
                <li key={`${f.name}-${f.size}`}>
                  <span className={parts.fileIcon}>
                    <FilePdf size={20} />
                  </span>
                  <div className={parts.fileText}>
                    <strong title={f.name}>{f.name}</strong>
                    <span>{formatFileSize(f.size)}</span>
                  </div>
                  <IconButton label={`Remove ${f.name}`} icon={<X size={16} />} onClick={() => upload.remove(f)} />
                </li>
              ))}
            </ul>
            <div className={`${styles.stagedFields} ${asksAccount ? '' : styles.stagedFieldsSingle}`}>
              {asksAccount && (
                <label className={parts.field}>
                  <span>Account</span>
                  <AccountPicker
                    accounts={accounts}
                    value={upload.accountId}
                    noneLabel="I'll choose later"
                    placeholder="I'll choose later"
                    onChange={upload.setAccountId}
                  />
                </label>
              )}
              <label className={parts.field}>
                <span>PDF password</span>
                <input
                  type="password"
                  autoComplete="off"
                  placeholder="Only if it's locked"
                  value={upload.password}
                  onChange={(e) => upload.setPassword(e.target.value)}
                />
              </label>
            </div>
            <div className={styles.stagedActions}>
              <Button variant="link" onClick={chooseFile}>
                + Add another file
              </Button>
              <span className={parts.spacer} />
              <Button variant="ghost" disabled={uploading} onClick={upload.clear}>
                Cancel
              </Button>
              <Button variant="primary" disabled={uploading} onClick={() => void upload.submit()}>
                {uploading ? <CircleNotch size={18} className={parts.spin} /> : <UploadSimple size={18} />}
                {files.length === 1 ? 'Upload statement' : `Upload ${files.length} statements`}
              </Button>
            </div>
          </div>
        )}
      </div>
    </>
  );
}
