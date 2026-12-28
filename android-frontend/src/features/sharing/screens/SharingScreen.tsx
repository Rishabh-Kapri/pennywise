import { TransferReview } from '../TransferReview';
import { DocumentSharing } from '../DocumentSharing';
import { useHousehold } from '../useHousehold';
import { AccountOwnership } from '../Household';
import { useState } from 'react';
import { RefreshControl, StyleSheet, View } from 'react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { ErrorNote } from '../../../components/Form';
import { Screen } from '../../../components/Screen';
import { StackHeader } from '../../../components/StackHeader';
import { colors, spacing } from '../../../theme';
import { selectSelectedBudget } from '../../budget/store/budgetSlice';
import { isOwner } from '../types';
import { useSharing } from '../hooks/useSharing';
import { InvitesToYou } from '../components/InvitesToYou';
import { MemberRow } from '../components/MemberRow';
import { PendingInvites } from '../components/PendingInvites';
import { InviteForm } from '../components/InviteForm';
import { LeaveBudget } from '../components/LeaveBudget';

/** Settings → Sharing: who's in the selected budget, invites both ways, and leaving. */
export function SharingScreen() {
  const budget = useAppSelector(selectSelectedBudget);
  return <SharingContent key={budget?.id} />;
}

function SharingContent() {
  const household = useHousehold();
  const budget = useAppSelector(selectSelectedBudget);
  const user = useAppSelector((state) => state.auth.user);
  const owner = isOwner(budget?.role);

  const { members, invites, myInvites, loadError, busyInvite, reload, accept, decline, revoke } = useSharing(
    budget?.id,
    owner
  );
  const [refreshing, setRefreshing] = useState(false);

  const people = household.data?.people ?? [];
  const available =
    owner && people.some((p) => p.owner && p.userId)
      ? people.filter((p) => !p.userId && !invites.some((invite) => invite.personId === p.id))
      : [];

  const refresh = async () => {
    household.refresh();
    setRefreshing(true);
    await reload();
    setRefreshing(false);
  };

  const ownerMember = members?.find((member) => member.role === 'owner');

  return (
    <Screen
      style={layout.gapXl}
      refreshControl={
        <RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.primary} />
      }
    >
      <StackHeader title="Sharing" subtitle="Who else can open this budget" />
      {budget?.id && budget.role !== 'viewer' && <DocumentSharing />}
      {budget?.id && budget.role !== 'viewer' && <TransferReview key={budget.id} />}
      {budget?.id && <AccountOwnership h={household} />}

      {myInvites.length > 0 ? (
        <InvitesToYou
          invites={myInvites}
          busyId={busyInvite}
          onAccept={(invite) => void accept(invite)}
          onDecline={(invite) => void decline(invite)}
        />
      ) : null}

      <View style={layout.gapSm}>
        <AppText variant="label" tone="faint" style={styles.sectionLabel}>
          People in {budget?.name ?? 'this budget'}
        </AppText>
        {loadError ? <ErrorNote>{loadError}</ErrorNote> : null}
        {!members && !loadError ? (
          <Card>
            <Caption>Loading…</Caption>
          </Card>
        ) : null}
        {members ? (
          <Card style={layout.padYXs}>
            {members.map((member, index) => (
              <MemberRow
                key={member.userId}
                member={member}
                profile={people.find((p) => p.userId === member.userId)}
                available={available}
                canLink={household.canLink}
                link={household.link}
                isYou={member.userId === user?.id}
                manage={owner}
                divider={index > 0}
                onChanged={() => void reload()}
              />
            ))}
          </Card>
        ) : null}
        <Caption style={styles.sectionLabel}>
          Everyone here sees the same accounts, transactions and budget. The AI that sorts transactions runs
          on {owner ? 'your' : "the owner's"} AI keys.
        </Caption>
      </View>

      {owner && invites.length > 0 ? (
        <PendingInvites
          invites={invites}
          people={people}
          busyId={busyInvite}
          onRevoke={(invite) => void revoke(invite)}
        />
      ) : null}

      {owner ? <InviteForm available={available} onSent={() => void reload()} /> : null}

      {!owner ? <LeaveBudget budget={budget} ownerName={ownerMember?.name} /> : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  sectionLabel: {
    marginLeft: spacing.xs
  }
});
