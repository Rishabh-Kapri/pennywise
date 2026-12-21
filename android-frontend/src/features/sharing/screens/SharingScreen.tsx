import { TransferReview } from '../TransferReview';
import { DocumentSharing } from '../DocumentSharing';
import { useHousehold, type Person } from '../useHousehold';
import { AccountOwnership } from '../Household';
import { useCallback, useEffect, useState } from 'react';
import { Alert, Image, RefreshControl, StyleSheet, View } from 'react-native';
import { MailOpen } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { ChoiceChips, ErrorNote, PillButton, TextField } from '../../../components/Form';
import { IconTile } from '../../../components/IconTile';
import { InitialAvatar } from '../../../components/InitialAvatar';
import { Screen } from '../../../components/Screen';
import { StackHeader } from '../../../components/StackHeader';
import { colors, spacing } from '../../../theme';
import { errorMessage } from '../../../utils/errors';
import {
  fetchAllBudgets,
  selectSelectedBudget,
  setSelectedBudget,
  updateBudgetSelection
} from '../../budget/store/budgetSlice';
import {
  acceptInvite,
  changeMemberRole,
  createInvite,
  declineInvite,
  leaveBudget,
  listBudgetInvites,
  listMembers,
  listMyInvites,
  removeMember,
  revokeInvite
} from '../api';
import {
  ROLE_HINTS,
  ROLE_LABELS,
  isOwner,
  type BudgetInvite,
  type BudgetMember,
  type InvitableRole
} from '../types';

const INVITABLE = [
  { value: 'editor', label: ROLE_LABELS.editor },
  { value: 'viewer', label: ROLE_LABELS.viewer }
] as const;

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short' });
}

function Avatar({ name, email, picture }: { name: string; email: string; picture?: string }) {
  if (picture) return <Image source={{ uri: picture }} style={styles.photo} />;
  return <InitialAvatar name={name || email} size={38} />;
}

function MemberRow({
  member,
  profile,
  available,
  canLink,
  link,
  isYou,
  manage,
  divider,
  onChanged
}: {
  member: BudgetMember;
  profile?: Person;
  canLink: ReturnType<typeof useHousehold>['canLink'];
  available: Person[];
  link: ReturnType<typeof useHousehold>['link'];
  isYou: boolean;
  /** The signed-in user owns the budget, so they can change this member. */
  manage: boolean;
  divider: boolean;
  onChanged: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [choosing, setChoosing] = useState(false);
  const editable = manage && member.role !== 'owner';
  const displayName = member.name || member.email || 'Someone';

  const run = async (action: () => Promise<unknown>, failure: string) => {
    setBusy(true);
    try {
      await action();
    } catch (err) {
      Alert.alert(failure, errorMessage(err, 'Try again.'));
    } finally {
      setBusy(false);
      onChanged();
    }
  };

  const confirmRemove = () =>
    Alert.alert(
      `Remove ${displayName}?`,
      'They lose access to this budget. You can invite them again later.',
      [
        { text: 'Keep', style: 'cancel' },
        {
          text: 'Remove',
          style: 'destructive',
          onPress: () => void run(() => removeMember(member.userId), "Couldn't remove them")
        }
      ]
    );

  return (
    <View style={[styles.row, divider && styles.divider]}>
      <View style={styles.rowTop}>
        <Avatar name={member.name} email={member.email} picture={member.picture} />
        <View style={styles.rowText}>
          <AppText weight="medium" numberOfLines={1}>
            {displayName}
            {isYou ? <AppText muted> (you)</AppText> : null}
          </AppText>
          {profile && (
            <AppText variant="caption" muted>
              Household person · {profile.name}
            </AppText>
          )}
          {member.email && member.email !== displayName ? (
            <AppText variant="caption" muted numberOfLines={1}>
              {member.email}
            </AppText>
          ) : null}
        </View>
        {editable ? null : (
          <AppText variant="caption" muted>
            {ROLE_LABELS[member.role]}
          </AppText>
        )}
      </View>
      {editable && profile && canLink(profile) && available.length > 0 && (
        <View>
          <PillButton
            label={choosing ? 'Cancel linking' : 'Link existing person'}
            onPress={() => setChoosing(!choosing)}
          />
          {choosing && (
            <ChoiceChips
              options={available.map((p) => ({ value: p.id, label: p.name }))}
              value=""
              onChange={(id) =>
                Alert.alert(
                  'Link household person?',
                  `Replace the automatic profile for ${displayName} with ${available.find((p) => p.id === id)?.name}? Their role stays the same. This requires a profile with no financial history.`,
                  [
                    { text: 'Cancel', style: 'cancel' },
                    { text: 'Link', onPress: () => void link(profile, id) }
                  ]
                )
              }
            />
          )}
        </View>
      )}
      {editable ? (
        <View style={styles.rowActions}>
          <ChoiceChips
            options={INVITABLE}
            value={member.role as InvitableRole}
            onChange={(role) =>
              role !== member.role &&
              void run(() => changeMemberRole(member.userId, role), "Couldn't change their access")
            }
          />
          <View style={styles.grow} />
          <PillButton label="Remove" tone="danger" disabled={busy} onPress={confirmRemove} />
        </View>
      ) : null}
    </View>
  );
}

function InviteForm({ onSent, available }: { available: Person[]; onSent: () => void }) {
  const [personId, setPersonId] = useState('');
  const [email, setEmail] = useState('');
  const [role, setRole] = useState<InvitableRole>('editor');
  const valid = !personId || available.some((p) => p.id === personId);
  const [sending, setSending] = useState(false);
  const trimmed = email.trim();

  const send = async () => {
    if (!trimmed || !valid || sending) return;
    setSending(true);
    try {
      await createInvite(trimmed, role, personId || undefined);
      setPersonId('');
      setEmail('');
      Alert.alert(
        'Invite sent',
        `${trimmed} will see it after signing in to Pennywise with that Google account.`
      );
      onSent();
    } catch (err) {
      Alert.alert("Couldn't send the invite", errorMessage(err, 'Try again.'));
    } finally {
      setSending(false);
    }
  };

  return (
    <Card style={styles.formCard}>
      <TextField
        label="Invite someone"
        value={email}
        onChangeText={setEmail}
        placeholder="Their Google email"
        keyboardType="email-address"
        autoCapitalize="none"
        autoCorrect={false}
        returnKeyType="send"
        onSubmitEditing={() => void send()}
      />
      {(available.length > 0 || !!personId) && (
        <>
          <AppText weight="semibold">Household person</AppText>
          <ChoiceChips
            value={personId}
            onChange={setPersonId}
            options={[
              { value: '', label: 'New or returning member' },
              ...available.map((p) => ({ value: p.id, label: p.name }))
            ]}
          />
        </>
      )}
      <AppText variant="caption" muted>
        {!valid
          ? 'Choose another person.'
          : personId
            ? 'When they accept, this person’s existing ownership and payment history will stay together.'
            : 'Returning members keep their previous household identity.'}
      </AppText>
      <ChoiceChips options={INVITABLE} value={role} onChange={setRole} />
      <AppText variant="caption" muted>
        {ROLE_HINTS[role]} No email is sent: they'll find the invite when they sign in.
      </AppText>
      <Button size="sm" disabled={sending || !valid || !trimmed} onPress={() => void send()}>
        {sending ? 'Sending…' : 'Send invite'}
      </Button>
    </Card>
  );
}

/** Settings → Sharing: who's in the selected budget, invites both ways, and leaving. */
export function SharingScreen() {
  const budget = useAppSelector(selectSelectedBudget);
  return <SharingContent key={budget?.id} />;
}

function SharingContent() {
  const household = useHousehold();
  const dispatch = useAppDispatch();
  const budget = useAppSelector(selectSelectedBudget);
  const user = useAppSelector((state) => state.auth.user);
  const owner = isOwner(budget?.role);

  const [members, setMembers] = useState<BudgetMember[] | null>(null);
  const [invites, setInvites] = useState<BudgetInvite[]>([]);
  const [myInvites, setMyInvites] = useState<BudgetInvite[]>([]);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const [busyInvite, setBusyInvite] = useState<string | null>(null);
  const [leaving, setLeaving] = useState(false);

  const people = household.data?.people ?? [];
  const available =
    owner && people.some((p) => p.owner && p.userId)
      ? people.filter((p) => !p.userId && !invites.some((invite) => invite.personId === p.id))
      : [];

  const reload = useCallback(async () => {
    if (!budget?.id) return;
    // Invites to you are a side list; a failed load shouldn't hide the members.
    void listMyInvites()
      .then((list) => setMyInvites(list ?? []))
      .catch(() => setMyInvites([]));
    try {
      const [loadedMembers, loadedInvites] = await Promise.all([
        listMembers(),
        owner ? listBudgetInvites() : Promise.resolve([] as BudgetInvite[])
      ]);
      setMembers(loadedMembers ?? []);
      setInvites(loadedInvites ?? []);
      setLoadError(null);
    } catch (err) {
      setLoadError(errorMessage(err, "Couldn't load who's in this budget."));
    }
  }, [budget?.id, owner]);

  useEffect(() => {
    setMembers(null);
    void reload();
  }, [reload]);

  const refresh = async () => {
    household.refresh();
    setRefreshing(true);
    await reload();
    setRefreshing(false);
  };

  const accept = async (invite: BudgetInvite) => {
    setBusyInvite(invite.id);
    try {
      const { budgetId } = await acceptInvite(invite.id);
      setMyInvites((current) => current.filter((item) => item.id !== invite.id));
      const budgets = await dispatch(fetchAllBudgets()).unwrap();
      const joined = budgets.find((item) => item.id === budgetId);
      if (joined) {
        dispatch(setSelectedBudget(joined));
        void dispatch(updateBudgetSelection({ budget: joined, isSelected: true }));
      }
      Alert.alert('Joined the budget', invite.budgetName ?? 'It is now your selected budget.');
    } catch (err) {
      Alert.alert("Couldn't join the budget", errorMessage(err, 'Try again.'));
      void reload();
    } finally {
      setBusyInvite(null);
    }
  };

  const decline = async (invite: BudgetInvite) => {
    setBusyInvite(invite.id);
    try {
      await declineInvite(invite.id);
      setMyInvites((current) => current.filter((item) => item.id !== invite.id));
    } catch (err) {
      Alert.alert("Couldn't decline the invite", errorMessage(err, 'Try again.'));
      void reload();
    } finally {
      setBusyInvite(null);
    }
  };

  const revoke = async (invite: BudgetInvite) => {
    setBusyInvite(invite.id);
    try {
      await revokeInvite(invite.id);
    } catch (err) {
      Alert.alert("Couldn't cancel the invite", errorMessage(err, 'Try again.'));
    } finally {
      setBusyInvite(null);
      void reload();
    }
  };

  const leave = () => {
    if (!budget?.id) return;
    const budgetId = budget.id;
    Alert.alert(`Leave ${budget.name}?`, "You'd need a new invite to come back.", [
      { text: 'Stay', style: 'cancel' },
      {
        text: 'Leave',
        style: 'destructive',
        onPress: async () => {
          setLeaving(true);
          try {
            await leaveBudget(budgetId);
            // The list no longer has it, so the slice selects another one.
            await dispatch(fetchAllBudgets());
          } catch (err) {
            Alert.alert("Couldn't leave the budget", errorMessage(err, 'Try again.'));
          } finally {
            setLeaving(false);
          }
        }
      }
    ]);
  };

  const ownerMember = members?.find((member) => member.role === 'owner');

  return (
    <Screen
      style={styles.screen}
      refreshControl={
        <RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.primary} />
      }
    >
      <StackHeader title="Sharing" subtitle="Who else can open this budget" />
      {budget?.id && budget.role !== 'viewer' && <DocumentSharing />}
      {budget?.id && budget.role !== 'viewer' && <TransferReview key={budget.id} />}
      {budget?.id && <AccountOwnership h={household} />}

      {myInvites.length > 0 ? (
        <View style={styles.section}>
          <AppText variant="label" tone="faint" style={styles.sectionLabel}>
            Invitations to you
          </AppText>
          <Card style={styles.listCard}>
            {myInvites.map((invite, index) => {
              const busy = busyInvite === invite.id;
              return (
                <View key={invite.id} style={[styles.row, index > 0 && styles.divider]}>
                  <View style={styles.rowTop}>
                    <IconTile size={38}>
                      <MailOpen size={18} color={colors.primary} />
                    </IconTile>
                    <View style={styles.rowText}>
                      <AppText weight="medium" numberOfLines={1}>
                        {invite.budgetName || 'A budget'}
                      </AppText>
                      <AppText variant="caption" muted numberOfLines={1}>
                        {invite.inviterName ? `From ${invite.inviterName}` : 'You were invited'} ·{' '}
                        {ROLE_LABELS[invite.role]}
                      </AppText>
                    </View>
                  </View>
                  <View style={styles.rowActions}>
                    <View style={styles.grow} />
                    <PillButton label="Decline" disabled={busy} onPress={() => void decline(invite)} />
                    <PillButton
                      label={busy ? 'Joining…' : 'Join'}
                      tone="primary"
                      disabled={busy}
                      onPress={() => void accept(invite)}
                    />
                  </View>
                </View>
              );
            })}
          </Card>
        </View>
      ) : null}

      <View style={styles.section}>
        <AppText variant="label" tone="faint" style={styles.sectionLabel}>
          People in {budget?.name ?? 'this budget'}
        </AppText>
        {loadError ? <ErrorNote>{loadError}</ErrorNote> : null}
        {!members && !loadError ? (
          <Card>
            <AppText variant="caption" muted>
              Loading…
            </AppText>
          </Card>
        ) : null}
        {members ? (
          <Card style={styles.listCard}>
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
        <AppText variant="caption" muted style={styles.sectionLabel}>
          Everyone here sees the same accounts, transactions and budget. The AI that sorts transactions runs
          on {owner ? 'your' : "the owner's"} AI keys.
        </AppText>
      </View>

      {owner && invites.length > 0 ? (
        <View style={styles.section}>
          <AppText variant="label" tone="faint" style={styles.sectionLabel}>
            Waiting to join
          </AppText>
          <Card style={styles.listCard}>
            {invites.map((invite, index) => (
              <View key={invite.id} style={[styles.row, index > 0 && styles.divider]}>
                <View style={styles.rowTop}>
                  <Avatar name="" email={invite.email} />
                  <View style={styles.rowText}>
                    <AppText weight="medium" numberOfLines={1}>
                      {invite.email}
                    </AppText>
                    <AppText variant="caption" muted numberOfLines={1}>
                      {invite.personId &&
                        (people.find((p) => p.id === invite.personId)?.name ?? 'Linked person') + ' · '}
                      {ROLE_LABELS[invite.role]} · waiting until {formatDate(invite.expiresAt)}
                    </AppText>
                  </View>
                  <PillButton
                    label="Cancel"
                    disabled={busyInvite === invite.id}
                    onPress={() => void revoke(invite)}
                  />
                </View>
              </View>
            ))}
          </Card>
        </View>
      ) : null}

      {owner ? <InviteForm available={available} onSent={() => void reload()} /> : null}

      {!owner ? (
        <Card style={styles.formCard}>
          <AppText variant="caption" muted>
            Only {ownerMember?.name || 'the owner'} can invite people or change who can do what.
          </AppText>
          <Button variant="danger" size="sm" disabled={leaving} onPress={leave}>
            {leaving ? 'Leaving…' : 'Leave this budget'}
          </Button>
        </Card>
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  screen: {
    gap: spacing.xl
  },
  section: {
    gap: spacing.sm
  },
  sectionLabel: {
    marginLeft: spacing.xs
  },
  listCard: {
    paddingVertical: spacing.xs
  },
  formCard: {
    gap: spacing.md
  },
  row: {
    gap: spacing.sm,
    paddingVertical: spacing.md
  },
  rowTop: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md
  },
  rowText: {
    flex: 1,
    minWidth: 0,
    gap: 1
  },
  rowActions: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm
  },
  grow: {
    flex: 1
  },
  divider: {
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border
  },
  photo: {
    width: 38,
    height: 38,
    borderRadius: 19
  }
});
