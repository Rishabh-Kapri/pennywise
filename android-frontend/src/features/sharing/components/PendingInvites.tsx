import type { Person } from '../useHousehold';
import { StyleSheet, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { PillButton } from '../../../components/Form';
import { spacing } from '../../../theme';
import { ROLE_LABELS, type BudgetInvite } from '../types';
import { Avatar } from './Avatar';

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short' });
}

/** Invites this budget sent that nobody has answered yet. */
export function PendingInvites({
  invites,
  people,
  busyId,
  onRevoke
}: {
  invites: BudgetInvite[];
  people: Person[];
  busyId: string | null;
  onRevoke: (invite: BudgetInvite) => void;
}) {
  return (
    <View style={layout.gapSm}>
      <AppText variant="label" tone="faint" style={styles.sectionLabel}>
        Waiting to join
      </AppText>
      <Card style={layout.padYXs}>
        {invites.map((invite, index) => (
          <View key={invite.id} style={[styles.row, index > 0 && layout.dividerTop]}>
            <View style={layout.rowMd}>
              <Avatar name="" email={invite.email} />
              <View style={layout.growDense}>
                <AppText weight="medium" numberOfLines={1}>
                  {invite.email}
                </AppText>
                <Caption numberOfLines={1}>
                  {invite.personId &&
                    (people.find((p) => p.id === invite.personId)?.name ?? 'Linked person') + ' · '}
                  {ROLE_LABELS[invite.role]} · waiting until {formatDate(invite.expiresAt)}
                </Caption>
              </View>
              <PillButton
                label="Cancel"
                disabled={busyId === invite.id}
                onPress={() => onRevoke(invite)}
              />
            </View>
          </View>
        ))}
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
