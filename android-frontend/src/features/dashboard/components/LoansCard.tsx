import { Pressable, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { ChevronRight, Landmark } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { CircleButton } from '../../../components/Blocks';
import { colors, radii, spacing } from '../../../theme';
import type { RootNavigation } from '../../../navigation/types';

export function LoansCard() {
  const navigation = useNavigation<RootNavigation>();
  const loanAccounts = useAppSelector((state) => state.accounts.loanAccounts);
  if (!loanAccounts.length) return null;
  return (
    <Pressable style={styles.goalCard} onPress={() => navigation.navigate('Loans')}>
      <View style={layout.rowMd}>
        <View style={styles.loanTile}>
          <Landmark size={18} color={colors.primary} />
        </View>
        <View style={layout.grow}>
          <AppText weight="semibold">Loans</AppText>
          <Caption>
            {loanAccounts.length === 1 ? loanAccounts[0].name : `${loanAccounts.length} loans`} · payoff progress
          </Caption>
        </View>
        <CircleButton label="Open loans">
          <ChevronRight size={16} color={colors.text} />
        </CircleButton>
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  goalCard: {
    gap: spacing.sm,
    borderRadius: radii.lg,
    backgroundColor: colors.surface,
    padding: 10
  },
  loanTile: {
    width: 40,
    height: 40,
    borderRadius: 12,
    alignItems: 'center',
    justifyContent: 'center',
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.surface
  }
});
