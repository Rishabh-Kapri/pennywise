import { useState } from 'react';
import { Button, Options, Pill, Select } from '@/components/common';
import { INVITABLE_ROLES, ROLE_LABELS, type BudgetMember, type InvitableRole } from '../types';
import type { Person, useHousehold } from '../useHousehold';
import { Avatar } from './Avatar';
import styles from './Sharing.module.css';

interface MemberRowProps {
  member: BudgetMember;
  profile?: Person;
  canLink: ReturnType<typeof useHousehold>['canLink'];
  available: Person[];
  link: ReturnType<typeof useHousehold>['link'];
  isYou: boolean;
  /** The signed-in user owns the budget, so they can change this member. */
  manage: boolean;
  onChangeRole: (role: InvitableRole) => Promise<boolean>;
  onRemove: () => Promise<boolean>;
}

/** Someone in the budget. The owner can change their access, remove them or link them to a household person. */
export function MemberRow({
  member,
  profile,
  available,
  canLink,
  link,
  isYou,
  manage,
  onChangeRole,
  onRemove,
}: MemberRowProps) {
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [target, setTarget] = useState('');
  const person = available.find((p) => p.id === target);
  const editable = manage && member.role !== 'owner';
  const displayName = member.name || member.email || 'Someone';

  const run = async (action: () => Promise<boolean>) => {
    setBusy(true);
    await action();
    setBusy(false);
  };

  return (
    <li className={styles.row}>
      <Avatar name={member.name} email={member.email} picture={member.picture} />
      <span className={styles.rowText}>
        <span className={styles.name}>
          {displayName}
          {isYou && <span className={styles.you}>(you)</span>}
        </span>
        {member.email && member.email !== displayName && <span className={styles.muted}>{member.email}</span>}
        {profile && <span className={styles.muted}>Household person · {profile.name}</span>}
      </span>
      <span className={styles.actions}>
        {!editable && <Pill tone={member.role === 'owner' ? 'accent' : 'neutral'}>{ROLE_LABELS[member.role]}</Pill>}
        {editable && confirming && (
          <>
            <Button variant="ghost" size="sm" disabled={busy} onClick={() => setConfirming(false)}>
              Keep
            </Button>
            <Button variant="dangerGhost" size="sm" disabled={busy} onClick={() => run(onRemove)}>
              Remove {member.name ? member.name.split(' ')[0] : 'them'}
            </Button>
          </>
        )}
        {editable && !confirming && (
          <>
            <Select
              aria-label={`Access for ${displayName}`}
              value={member.role}
              disabled={busy}
              onChange={(event) => run(() => onChangeRole(event.target.value as InvitableRole))}
            >
              <Options items={INVITABLE_ROLES} />
            </Select>
            <Button variant="ghost" size="sm" disabled={busy} onClick={() => setConfirming(true)}>
              Remove
            </Button>
          </>
        )}
      </span>
      {editable && profile && canLink(profile) && available.length > 0 && (
        <div className={styles.form}>
          <Select
            aria-label={`Link ${displayName} to a person`}
            value={target}
            onChange={(e) => setTarget(e.target.value)}
          >
            <option value="">Link existing person…</option>
            <Options items={available} />
          </Select>
          {person && (
            <Button
              size="sm"
              disabled={busy}
              onClick={() => {
                if (
                  window.confirm(
                    `Replace the automatic profile for ${displayName} with ${person.name}? Their role stays the same. This requires a profile with no financial history.`
                  )
                )
                  void link(profile, person.id);
              }}
            >
              Link person
            </Button>
          )}
        </div>
      )}
    </li>
  );
}
