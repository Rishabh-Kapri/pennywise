import { StyleSheet, View } from 'react-native';
import {
  Car,
  Coins,
  CreditCard,
  GraduationCap,
  HandCoins,
  House,
  Landmark,
  PiggyBank,
  Stethoscope,
  TrendingDown,
  type LucideIcon
} from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { colors, radii } from '../../../theme';
import { getBankBrand } from '../bankBrands';

const typeIcons: Record<string, LucideIcon> = {
  checking: Landmark,
  savings: PiggyBank,
  creditCard: CreditCard,
  asset: Coins,
  liability: TrendingDown,
  loan: HandCoins,
  mortgage: House,
  autoLoan: Car,
  studentLoan: GraduationCap,
  personalLoan: HandCoins,
  medicalDebt: Stethoscope
};

/**
 * The account's bank as a monogram in the bank's colour, or its type icon
 * when the bank isn't known.
 */
export function BankBadge({
  name,
  bank: bankId,
  type,
  size = 40
}: {
  name?: string | null;
  bank?: string | null;
  type?: string | null;
  size?: number;
}) {
  const bank = getBankBrand(name, bankId);
  const radius = size >= 44 ? radii.md : radii.sm;

  if (bank) {
    return (
      <View style={[styles.tile, { width: size, height: size, borderRadius: radius, backgroundColor: bank.color }]}>
        <AppText weight="bold" numberOfLines={1} style={[styles.mono, { fontSize: size * (bank.short.length > 3 ? 0.26 : 0.32) }]}>
          {bank.short.toUpperCase()}
        </AppText>
      </View>
    );
  }

  const Icon = typeIcons[type ?? ''] ?? Landmark;
  return (
    <View style={[styles.tile, { width: size, height: size, borderRadius: radius, backgroundColor: colors.surfaceStrong }]}>
      <Icon size={size * 0.45} color={colors.muted} />
    </View>
  );
}

const styles = StyleSheet.create({
  tile: {
    alignItems: 'center',
    justifyContent: 'center',
    overflow: 'hidden'
  },
  mono: {
    color: '#FFFFFF',
    letterSpacing: 0.3
  }
});
