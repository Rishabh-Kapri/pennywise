import { layout } from '../../../components/layout';
import { StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { spacing } from '../../../theme';

export function LoanFigure({
  label,
  value,
  tone,
  sub
}: {
  label: string;
  value: string;
  tone?: 'success' | 'danger';
  sub?: boolean;
}) {
  return (
    <View style={[layout.rowBetween, sub && styles.subRow]}>
      <AppText variant={sub ? 'caption' : 'body'} muted={sub}>
        {label}
      </AppText>
      <AppText variant={sub ? 'caption' : 'body'} weight={sub ? 'regular' : 'semibold'} tone={tone} tabular>
        {value}
      </AppText>
    </View>
  );
}

const styles = StyleSheet.create({
  subRow: {
    paddingLeft: spacing.md
  }
});
