import type { ReactNode } from 'react';
import { Pressable, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { ChevronLeft } from 'lucide-react-native';
import { layout } from './layout';
import { AppText, Caption } from './AppText';
import { colors } from '../theme';

/** Back button and title for screens pushed on the root stack. */
export function StackHeader({ title, subtitle, right }: { title: string; subtitle?: string; right?: ReactNode }) {
  const navigation = useNavigation();
  return (
    <View style={layout.rowMd}>
      {navigation.canGoBack() ? (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Go back"
          style={({ pressed }) => [layout.iconButton, pressed && layout.pressed]}
          onPress={() => navigation.goBack()}
        >
          <ChevronLeft size={20} color={colors.text} />
        </Pressable>
      ) : null}
      <View style={layout.grow}>
        <AppText variant="title" numberOfLines={1}>
          {title}
        </AppText>
        {subtitle ? (
          <Caption numberOfLines={1}>{subtitle}</Caption>
        ) : null}
      </View>
      {right}
    </View>
  );
}
