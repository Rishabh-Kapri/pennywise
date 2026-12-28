import { StyleSheet, View } from 'react-native';
import { MailOpen } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { PillButton } from '../../../components/Form';
import { IconTile } from '../../../components/IconTile';
import { colors, spacing } from '../../../theme';
import { ROLE_LABELS, type BudgetInvite } from '../types';

export function InvitesToYou({
  invites,
  busyId,
  onAccept,
  onDecline
}: {
  invites: BudgetInvite[];
  busyId: string | null;
  onAccept: (invite: BudgetInvite) => void;
  onDecline: (invite: BudgetInvite) => void;
}) {
  return (
    <View style={layout.gapSm}>
      <AppText variant="label" tone="faint" style={styles.sectionLabel}>
        Invitations to you
      </AppText>
      <Card style={layout.padYXs}>
        {invites.map((invite, index) => {
          const busy = busyId === invite.id;
          return (
            <View key={invite.id} style={[styles.row, index > 0 && layout.dividerTop]}>
              <View style={layout.rowMd}>
                <IconTile size={38}>
                  <MailOpen size={18} color={colors.primary} />
                </IconTile>
                <View style={layout.growDense}>
                  <AppText weight="medium" numberOfLines={1}>
                    {invite.budgetName || 'A budget'}
                  </AppText>
                  <Caption numberOfLines={1}>
                    {invite.inviterName ? `From ${invite.inviterName}` : 'You were invited'} ·{' '}
                    {ROLE_LABELS[invite.role]}
                  </Caption>
                </View>
              </View>
              <View style={layout.rowSm}>
                <View style={layout.fill} />
                <PillButton label="Decline" disabled={busy} onPress={() => onDecline(invite)} />
                <PillButton
                  label={busy ? 'Joining…' : 'Join'}
                  tone="primary"
                  disabled={busy}
                  onPress={() => onAccept(invite)}
                />
              </View>
            </View>
          );
        })}
      </Card>
    </View>
  );
}

const styles = StyleSheet.create({
  sectionLabel: {
    marginLeft: spacing.xs
  },
  row: {
    gap: spacing.sm,
    paddingVertical: spacing.md
  }
});
