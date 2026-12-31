import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Animated, { FadeIn } from 'react-native-reanimated';
import type { LucideIcon } from 'lucide-react-native';
import { AppText } from '../../components/AppText';
import { IconTile } from '../../components/IconTile';
import { layout } from '../../components/layout';
import { Appear, Caret, Fold } from '../../components/Motion';
import { colors, radii, spacing } from '../../theme';

/** What Pennywise is watching for: one panel, a row each. Mirrors the web's WatchList. */
export function WatchList({ children }: { children: ReactNode }) {
  return <View style={styles.list}>{children}</View>;
}

/** One thing being watched: what it is, where it stands, and the answer it waits for. */
export function WatchRow({
  index,
  icon: Icon,
  tone = 'primary',
  title,
  text,
  when,
  late,
  asks,
  answer,
  open = false,
  onToggle,
  children
}: {
  index: number;
  icon: LucideIcon;
  tone?: 'primary' | 'success' | 'warning' | 'neutral';
  title: string;
  text: string;
  /** A date, or how late it is. */
  when?: string;
  late?: boolean;
  /** It waits for an answer, so it stands out. */
  asks?: boolean;
  /** The question and its buttons, always in sight. */
  answer?: ReactNode;
  open?: boolean;
  /** Left out for a row with nothing more to open. */
  onToggle?: () => void;
  children?: ReactNode;
}) {
  const color = { primary: colors.primary, success: colors.success, warning: colors.warning, neutral: colors.muted }[tone];
  return (
      <Appear index={index} style={[styles.row, index > 0 && styles.divider, asks && styles.asks]}>
        <Pressable
          accessibilityRole={onToggle ? 'button' : undefined}
          accessibilityState={onToggle ? { expanded: open } : undefined}
          disabled={!onToggle}
          style={({ pressed }) => [layout.rowMd, pressed && layout.pressed]}
          onPress={onToggle}
        >
          <IconTile size={40} tone={tone}>
            {/* The picture changes with the answer. */}
            <Animated.View key={tone} entering={FadeIn.duration(260)}>
              <Icon size={19} color={color} />
            </Animated.View>
          </IconTile>
          <Animated.View key={title} entering={FadeIn.duration(260)} style={layout.growTight}>
            <AppText weight="medium">{title}</AppText>
            <AppText variant="caption" muted accessibilityLiveRegion="polite">{text}</AppText>
            {when ? <AppText variant="caption" muted={!late} style={late && layout.textWarning}>{when}</AppText> : null}
          </Animated.View>
          {onToggle ? <Caret open={open} /> : null}
        </Pressable>
        {answer ? <View style={styles.answer}>{answer}</View> : null}
        {onToggle ? (
          <Fold open={open}>
            <View style={styles.more}>{children}</View>
          </Fold>
        ) : null}
      </Appear>
  );
}

const styles = StyleSheet.create({
  list: { overflow: 'hidden', borderRadius: radii.xl - 4, backgroundColor: colors.surface },
  row: { paddingHorizontal: 14, paddingVertical: 14 },
  divider: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.borderLight },
  asks: { backgroundColor: colors.surfaceStrong },
  answer: { gap: spacing.md, paddingTop: spacing.md, paddingLeft: 52 },
  more: { gap: spacing.md, paddingTop: spacing.md }
});
