import { TransferReview } from '../TransferReview';
import { DocumentSharing } from '../DocumentSharing';
import { useHousehold, type Person } from '../useHousehold';
import { AccountOwnership } from './Household';
import { useState, type FormEvent } from 'react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { selectIsDemoUser, selectUser } from '@/features/auth/store/authSlice';
import { fetchAllBudgets, selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { errorMessage, toast } from '@/utils';
import { leaveBudget } from '../api';
import { useBudgetSharing } from '../hooks/useBudgetSharing';
import {
  ROLE_HINTS,
  ROLE_LABELS,
  isOwner,
  type BudgetInvite,
  type BudgetMember,
  type InvitableRole,
} from '../types';
import { Avatar } from './Avatar';
import { PendingInvites } from './PendingInvites';
import { Button, Input, Select } from '@/components/common';
import styles from './Sharing.module.css';

const INVITABLE: InvitableRole[] = ['editor', 'viewer'];

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short' });
}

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

function MemberRow({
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
        {!editable && <span className={styles.roleLabel}>{ROLE_LABELS[member.role]}</span>}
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
              {INVITABLE.map((role) => (
                <option key={role} value={role}>
                  {ROLE_LABELS[role]}
                </option>
              ))}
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
            {available.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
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

function InviteRow({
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

function InviteForm({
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
      <h3>Invite someone</h3>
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
              {available.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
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
          {INVITABLE.map((r) => (
            <option key={r} value={r}>
              {ROLE_LABELS[r]}
            </option>
          ))}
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

/** Settings → Sharing: who's in the selected budget, invites, and leaving. */
export function SharingSettings() {
  const budget = useAppSelector(selectSelectedBudget);
  return <SharingContent key={budget?.id} />;
}

function SharingContent() {
  const household = useHousehold();
  const dispatch = useAppDispatch();
  const budget = useAppSelector(selectSelectedBudget);
  const user = useAppSelector(selectUser);
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const owner = isOwner(budget?.role);
  const { members, invites, loadError, invite, revoke, changeRole, remove } = useBudgetSharing(
    budget?.id,
    owner
  );
  const [confirmLeave, setConfirmLeave] = useState(false);
  const [leaving, setLeaving] = useState(false);

  const people = household.data?.people ?? [];
  const available =
    owner && people.some((p) => p.owner && p.userId)
      ? people.filter((p) => !p.userId && !invites.some((invite) => invite.personId === p.id))
      : [];

  const ownerMember = members?.find((m) => m.role === 'owner');

  const leave = async () => {
    if (!budget?.id) return;
    setLeaving(true);
    try {
      await leaveBudget(budget.id);
      toast.success('You left the budget', { description: budget.name });
      // The list no longer has it, so the slice opens another one.
      await dispatch(fetchAllBudgets());
    } catch (err) {
      toast.error("Couldn't leave the budget", { description: errorMessage(err, 'Try again.') });
      setLeaving(false);
      setConfirmLeave(false);
    }
  };

  return (
    <div className={styles.page}>
      <PendingInvites />
      {budget?.id && budget.role !== 'viewer' && <DocumentSharing />}
      {budget?.id && budget.role !== 'viewer' && <TransferReview key={budget.id} />}
      {budget?.id && <AccountOwnership h={household} />}

      <div className={styles.group}>
        <h3>People in {budget?.name ?? 'this budget'}</h3>
        {loadError && <p className={styles.notice}>{loadError}</p>}
        {!members && !loadError && <p className={styles.muted}>Loading…</p>}
        {members && (
          <ul className={styles.list}>
            {members.map((member) => (
              <MemberRow
                key={member.userId}
                member={member}
                profile={people.find((p) => p.userId === member.userId)}
                available={available}
                canLink={household.canLink}
                link={household.link}
                isYou={member.userId === user?.id}
                manage={owner}
                onChangeRole={(role) => changeRole(member.userId, role)}
                onRemove={() => remove(member.userId)}
              />
            ))}
          </ul>
        )}
        <p className={styles.muted}>
          Everyone here sees the same accounts, transactions and budget. The AI that sorts transactions runs
          on {owner ? 'your' : "the owner's"} AI keys.
        </p>
      </div>

      {owner && invites.length > 0 && (
        <div className={styles.group}>
          <h3>Waiting to join</h3>
          <ul className={styles.list}>
            {invites.map((item) => (
              <InviteRow
                person={people.find((p) => p.id === item.personId)}
                key={item.id}
                invite={item}
                onRevoke={() => revoke(item.id)}
              />
            ))}
          </ul>
        </div>
      )}

      {owner && !isDemoUser && <InviteForm available={available} onInvite={invite} />}
      {owner && isDemoUser && <p className={styles.muted}>Sharing isn't available in the demo.</p>}

      {!owner && (
        <div className={styles.group}>
          <p className={styles.muted}>
            Only {ownerMember?.name || 'the owner'} can invite people or change who can do what.
          </p>
          <div className={styles.form}>
            {confirmLeave ? (
              <>
                <Button variant="ghost" size="sm" disabled={leaving} onClick={() => setConfirmLeave(false)}>
                  Stay
                </Button>
                <Button variant="dangerGhost" size="sm" disabled={leaving} onClick={leave}>
                  {leaving ? 'Leaving…' : `Leave ${budget?.name ?? 'budget'}`}
                </Button>
                <span className={styles.muted}>You'd need a new invite to come back.</span>
              </>
            ) : (
              <Button variant="dangerGhost" size="sm" onClick={() => setConfirmLeave(true)}>
                Leave this budget
              </Button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
