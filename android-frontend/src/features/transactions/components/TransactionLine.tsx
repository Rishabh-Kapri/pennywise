import type { ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { colors, spacing } from '../../../theme';
import { formatSignedCurrency } from '../../../utils/date';

interface Props {
  /** Drawn in a tile whose corners are `radius` round. */
  icon: ReactNode;
  radius: number;
  name: string;
  detail: string;
  net: number;
  transfer: boolean;
  /** Under the amount. */
  children: ReactNode;
}

/** A transaction's icon, name and signed amount, each with a small line under it. */
export function TransactionLine({ icon, radius, name, detail, net, transfer, children }: Props) {
  return (
    <View style={[layout.rowMd, styles.line]}>
      <View style={[styles.tile, { borderRadius: radius }]}>{icon}</View>
      <View style={layout.grow}>
        <AppText weight="semibold" numberOfLines={1}>
          {name}
        </AppText>
        <Caption numberOfLines={1}>{detail}</Caption>
      </View>
      <View style={styles.end}>
        <AppText weight="bold" tabular tone={net > 0 && !transfer ? 'success' : undefined}>
          {formatSignedCurrency(net, !transfer)}
        </AppText>
        {children}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  line: {
    paddingHorizontal: 10,
    paddingVertical: spacing.sm
  },
  tile: {
    width: 40,
    height: 40,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surfaceStrong
  },
  end: {
    alignItems: 'flex-end',
    maxWidth: '45%'
  }
});
