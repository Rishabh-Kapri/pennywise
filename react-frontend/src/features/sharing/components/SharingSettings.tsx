import { UsersThree, Clock } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { selectIsDemoUser, selectUser } from '@/features/auth/store/authSlice';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { DocumentSharing } from '../DocumentSharing';
import { useBudgetSharing } from '../hooks/useBudgetSharing';
import { TransferReview } from '../TransferReview';
import { isOwner } from '../types';
import { useHousehold } from '../useHousehold';
import { AccountOwnership } from './Household';
import { InviteForm } from './InviteForm';
import { InviteRow } from './InviteRow';
import { LeaveBudget } from './LeaveBudget';
import { MemberRow } from './MemberRow';
import { PendingInvites } from './PendingInvites';
import styles from './Sharing.module.css';

/** Settings → Sharing: who's in the selected budget, invites, and leaving. */
export function SharingSettings() {
  const budget = useAppSelector(selectSelectedBudget);
  return <SharingContent key={budget?.id} />;
}

function SharingContent() {
  const household = useHousehold();
  const budget = useAppSelector(selectSelectedBudget);
  const user = useAppSelector(selectUser);
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const owner = isOwner(budget?.role);
  const { members, invites, loadError, invite, revoke, changeRole, remove } = useBudgetSharing(
    budget?.id,
    owner
  );
  const people = household.data?.people ?? [];
  const available =
    owner && people.some((p) => p.owner && p.userId)
      ? people.filter((p) => !p.userId && !invites.some((invite) => invite.personId === p.id))
      : [];

  const ownerMember = members?.find((m) => m.role === 'owner');

  return (
    <div className={styles.page}>
      <PendingInvites />
      {budget?.id && budget.role !== 'viewer' && <DocumentSharing />}
      {budget?.id && budget.role !== 'viewer' && <TransferReview key={budget.id} />}
      {budget?.id && <AccountOwnership h={household} />}

      <div className={styles.group}>
        <h3><UsersThree size={20} weight="duotone" aria-hidden="true" />People in {budget?.name ?? 'this budget'}</h3>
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
          <h3><Clock size={20} weight="duotone" aria-hidden="true" />Waiting to join</h3>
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
          <LeaveBudget id={budget?.id} name={budget?.name} />
        </div>
      )}
    </div>
  );
}
