import { useState } from 'react';
import { Button } from '@/components/common';
import { ROLE_LABELS, type BudgetInvite } from '../types';
import type { Person } from '../useHousehold';
import { Avatar } from './Avatar';
import styles from './Sharing.module.css';

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short' });
}

/** An invite nobody has accepted yet. */
export function InviteRow({
  invite,
  person,
  onRevoke,
}: {
  person?: Person;
  invite: BudgetInvite;
  onRevoke: () => Promise<boolean>;
}) {
  const [busy, setBusy] = useState(false);
  return (
    <li className={styles.row}>
      <Avatar name="" email={invite.email} />
      <span className={styles.rowText}>
        <span className={styles.name}>{invite.email}</span>
        <span className={styles.muted}>
          {person && person.name + ' · '}
          {ROLE_LABELS[invite.role]} · waiting until {formatDate(invite.expiresAt)}
        </span>
      </span>
      <span className={styles.actions}>
        <Button
          variant="ghost"
          size="sm"
          disabled={busy}
          onClick={async () => {
            setBusy(true);
            await onRevoke();
            setBusy(false);
          }}
        >
          Cancel invite
        </Button>
      </span>
    </li>
  );
}
