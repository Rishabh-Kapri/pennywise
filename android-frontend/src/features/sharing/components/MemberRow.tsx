import { useHousehold, type Person } from '../useHousehold';
import { useState } from 'react';
import { Alert, StyleSheet, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { ChoiceChips, PillButton } from '../../../components/Form';
import { spacing } from '../../../theme';
import { changeMemberRole, removeMember } from '../api';
import { ROLE_LABELS, type BudgetMember, type InvitableRole } from '../types';
import { confirmDestructive } from '../../../utils/confirm';
import { useAlertedAction } from '../../../utils/useAlertedAction';
import { describeFailure } from '../hooks/useSharing';
import { Avatar } from './Avatar';
import { INVITABLE } from './InviteForm';

export function MemberRow({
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
  const { busy, run } = useAlertedAction(describeFailure);
  const [choosing, setChoosing] = useState(false);
  const editable = manage && member.role !== 'owner';
  const displayName = member.name || member.email || 'Someone';

  const change = async (action: () => Promise<unknown>, failTitle: string) => {
    await run(action, failTitle);
    onChanged();
  };

  const confirmRemove = () =>
    confirmDestructive(
      `Remove ${displayName}?`,
      'They lose access to this budget. You can invite them again later.',
      'Remove',
      () => void change(() => removeMember(member.userId), "Couldn't remove them"),
      'Keep'
    );

  return (
    <View style={[styles.row, divider && layout.dividerTop]}>
      <View style={layout.rowMd}>
        <Avatar name={member.name} email={member.email} picture={member.picture} />
        <View style={layout.growDense}>
          <AppText weight="medium" numberOfLines={1}>
            {displayName}
            {isYou ? <AppText muted> (you)</AppText> : null}
          </AppText>
          {profile && (
            <Caption>Household person · {profile.name}</Caption>
          )}
          {member.email && member.email !== displayName ? (
            <Caption numberOfLines={1}>{member.email}</Caption>
          ) : null}
        </View>
        {editable ? null : (
          <Caption>{ROLE_LABELS[member.role]}</Caption>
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
        <View style={layout.rowSm}>
          <ChoiceChips
            options={INVITABLE}
            value={member.role as InvitableRole}
            onChange={(role) =>
              role !== member.role &&
              void change(() => changeMemberRole(member.userId, role), "Couldn't change their access")
            }
          />
          <View style={layout.fill} />
          <PillButton label="Remove" tone="danger" disabled={busy} onPress={confirmRemove} />
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  row: {
    gap: spacing.sm,
    paddingVertical: spacing.md
  }
});
