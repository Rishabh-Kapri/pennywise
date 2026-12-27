import type { ReactNode } from 'react';
import { View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';

export function CardTitle({ title, subtitle, right }: { title: string; subtitle?: string; right?: ReactNode }) {
  return (
    <View style={layout.rowMd}>
      <View style={layout.grow}>
        <AppText variant="heading">{title}</AppText>
        {subtitle ? (
          <Caption numberOfLines={1}>{subtitle}</Caption>
        ) : null}
      </View>
      {right}
    </View>
  );
}
