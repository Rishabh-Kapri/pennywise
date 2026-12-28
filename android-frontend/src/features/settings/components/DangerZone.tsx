import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { ChevronDown, ChevronRight } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { DeleteAccount } from './DeleteAccount';
import { colors, spacing } from '../../../theme';

/** Deleting the account, folded away until asked for. */
export function DangerZone() {
  const [open, setOpen] = useState(false);

  return (
    <View style={layout.gapSm}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        hitSlop={8}
        style={styles.dangerToggle}
        onPress={() => setOpen(!open)}
      >
        <AppText variant="label" tone="faint" style={layout.fill}>Danger zone</AppText>
        {open ? <ChevronDown size={16} color={colors.faint} /> : <ChevronRight size={16} color={colors.faint} />}
      </Pressable>
      {open ? <DeleteAccount /> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  dangerToggle: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    marginLeft: spacing.xs
  }
});
