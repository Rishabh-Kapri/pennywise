import { Wallet } from '@phosphor-icons/react';
import { Checkbox, Button, Input, Options, Select } from '@/components/common';
import { useHousehold } from '../useHousehold';
import styles from './Sharing.module.css';

function Retry({ error, retry }: { error: string; retry: () => void }) {
  return <div role="alert">{error} <Button size="sm" onClick={retry}>Refresh</Button></div>;
}

export function AccountOwnership({ h }: { h: ReturnType<typeof useHousehold> }) {
  if (h.error) return <Retry {...h} />;
  if (!h.data) return <p>Loading account owners…</p>;
  const { people, accounts, canManage } = h.data;
  return (
    <section className={styles.group}>
      <h3><Wallet size={20} weight="duotone" aria-hidden="true" />Account ownership</h3>
      <p className={styles.muted}>Choose one or more owners. Leave all unchecked for unknown ownership. These choices never grant access.</p>
      {canManage && <div className={styles.addPerson}>
        <Input aria-label="Person’s name" placeholder="Person’s name" maxLength={100} value={h.name} onChange={(e) => h.setName(e.target.value)} />
        <Button size="sm" disabled={h.busy || !h.name.trim()} onClick={() => void h.add()}>Add without login</Button>
      </div>}
      <ul className={styles.list}>
        {accounts.map((a) => (
          <li key={a.accountId} className={styles.row}>
            <span className={styles.rowText}>
              <strong>{a.name}</strong>
              {a.version === 0 && <span className={styles.muted}>{canManage ? a.eligible + ' past entries · pending setup' : 'Pending setup'}</span>}
            </span>
            <div className={styles.owners}>
              {people.map((p) => (
                <label key={p.id}>
                  <Checkbox aria-label={a.name + ' · ' + p.name}
                    checked={(canManage ? h.selected(a) : a.owners).includes(p.id)}
                    disabled={!canManage || h.busy} onChange={() => h.toggle(a, p.id)} /> {p.name}
                </label>
              ))}
            </div>
          </li>
        ))}
      </ul>
      {canManage && h.changes.length > 0 && <>
        <p className={styles.notice}>First setup will attribute {h.count} past entries to sole owners. Joint and unassigned accounts keep past entries unknown. Later changes apply to new entries only.</p>
        <Button disabled={h.busy} onClick={() => void h.confirm()}>Confirm ownership for {h.changes.length} accounts</Button>
      </>}
    </section>
  );
}

interface PayerProps {
  id: string;
  /** Saving who paid makes a new version of the transaction. */
  onSaved: (id: string, version: number) => void;
}

export function Payer({ id, onSaved }: PayerProps) {
  const h = useHousehold(id, onSaved);
  if (h.error) return <Retry {...h} />;
  if (!h.payer) return null;
  return (
    <label className={styles.group}>
      {h.payer.income ? 'Received by' : 'Paid by'}
      <Select value={h.current} disabled={h.busy || !h.data?.canEdit} onChange={(e) => void h.attribute(e.target.value)}>
        <Options items={h.options} />
      </Select>
      {h.payer.source === 'ACCOUNT_OWNER' && <span className={styles.muted}>From account ownership</span>}
    </label>
  );
}
