import { UserPlus } from '@phosphor-icons/react';
import { useState, type FormEvent } from 'react';
import { Button, Input, Options, Select } from '@/components/common';
import { toast } from '@/utils';
import { INVITABLE_ROLES, ROLE_HINTS, type InvitableRole } from '../types';
import type { Person } from '../useHousehold';
import styles from './Sharing.module.css';

export function InviteForm({
  onInvite,
  available,
}: {
  available: Person[];
  onInvite: (email: string, role: InvitableRole, personId?: string) => Promise<boolean>;
}) {
  const [personId, setPersonId] = useState('');
  const [email, setEmail] = useState('');
  const [role, setRole] = useState<InvitableRole>('editor');
  const valid = !personId || available.some((p) => p.id === personId);
  const [sending, setSending] = useState(false);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const trimmed = email.trim();
    if (!trimmed || !valid || sending) return;
    setSending(true);
    const ok = await onInvite(trimmed, role, personId || undefined);
    setSending(false);
    if (ok) {
      setPersonId('');
      setEmail('');
      toast.success('Invite sent', {
        description: `${trimmed} will see it after signing in to Pennywise with that Google account.`,
      });
    }
  };

  return (
    <div className={styles.group}>
      <h3><UserPlus size={20} weight="duotone" aria-hidden="true" />Invite someone</h3>
      <form className={styles.form} onSubmit={submit}>
        {(available.length > 0 || personId) && (
          <label className={styles.group}>
            Household person
            <Select value={personId} disabled={sending} onChange={(e) => setPersonId(e.target.value)}>
              <option value="">New or returning member</option>
              {!valid && (
                <option value={personId} disabled>
                  Choose another person
                </option>
              )}
              <Options items={available} />
            </Select>
          </label>
        )}
        <Input
          type="email"
          required
          autoComplete="off"
          placeholder="Their Google email"
          aria-label="Email to invite"
          value={email}
          onChange={(event) => setEmail(event.target.value)}
        />
        <Select
          aria-label="Access"
          value={role}
          onChange={(event) => setRole(event.target.value as InvitableRole)}
        >
          <Options items={INVITABLE_ROLES} />
        </Select>
        <Button variant="primary" type="submit" disabled={sending || !valid || !email.trim()}>
          {sending ? 'Sending…' : 'Send invite'}
        </Button>
      </form>
      <p className={styles.muted}>
        {personId
          ? 'When they accept, this person’s existing ownership and payment history will stay together.'
          : 'Returning members keep their previous household identity.'}
      </p>
      <p className={styles.muted}>
        {ROLE_HINTS[role]} No email is sent: they'll find the invite when they sign in.
      </p>
    </div>
  );
}
