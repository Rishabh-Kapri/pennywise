import { layout } from '../../../components/layout';
import { StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { Hatch } from '../../../components/Hatch';
import { colors, radii, spacing } from '../../../theme';
import { formatCurrency } from '../../../utils/date';
import { BankBadge } from './BankBadge';
import type { Account } from '../types';

export function BalanceHero({ account, balance }: { account: Account; balance: number }) {
  return (
    <View style={styles.hero}>
      <Hatch color={colors.onHero} gap={9} opacity={0.05} />
      <BankBadge name={account.name} bank={account.bank} type={account.type} size={44} />
      <View style={layout.growTight}>
        <AppText variant="caption" style={layout.textOnHeroMuted}>
          {account.value === undefined ? 'Balance' : 'Value'}
        </AppText>
        <AppText
          variant="title"
          tabular
          numberOfLines={1}
          adjustsFontSizeToFit
          style={balance < 0 ? styles.heroNegative : layout.textOnHero}
        >
          {formatCurrency(balance)}
        </AppText>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  hero: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    borderRadius: radii.lg,
    backgroundColor: colors.hero,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.heroBorder,
    padding: spacing.lg,
    overflow: 'hidden'
  },
  heroNegative: {
    color: colors.heroNegative
  }
});
