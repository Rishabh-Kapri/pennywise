import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Animated, { FadeIn } from 'react-native-reanimated';
import {
  AtSign, CalendarDays, Hash, IndianRupee, Landmark, Shapes, Store, Tag, TriangleAlert, UserRound, Zap, type LucideIcon
} from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Appear } from '../../../components/Motion';
import { layout } from '../../../components/layout';
import { colors, radii, spacing } from '../../../theme';
import { markText, messageFields, reachedBy, type MessageRead } from '../messageRead';

const FIELD_ICONS: Record<string, LucideIcon> = {
  Kind: Tag,
  Amount: IndianRupee,
  Payee: Store,
  From: Store,
  Date: CalendarDays,
  'Due by': CalendarDays,
  Account: Landmark,
  'Paid by': Zap,
  'UPI ID': AtSign,
  Ref: Hash,
  'Saved as': UserRound,
  Category: Shapes
};

/** Longer messages are folded: a bank email can run to a screenful. */
const TEXT_LINES = 8;
/** About what TEXT_LINES lines hold on a phone. */
const LONG_TEXT = 340;

/** A bank message with what was read from it marked, as far as the step `at`. */
export function MarkedMessage({ title, when, text, read, at }: { title?: string; when?: string; text: string; read: MessageRead; at: string }) {
  const [whole, setWhole] = useState(false);
  const body = text.trim();
  const long = body.length > LONG_TEXT || body.split('\n').length > TEXT_LINES;
  return (
    <View style={styles.message}>
      {title || when ? (
        <View style={layout.rowBetween}>
          <AppText variant="caption" weight="medium" numberOfLines={1} style={layout.shrink}>{title}</AppText>
          <Caption>{when}</Caption>
        </View>
      ) : null}
      <AppText selectable numberOfLines={long && !whole ? TEXT_LINES : undefined} style={styles.text}>
        {markText(body, read).map((piece, i) =>
          piece.from && reachedBy(at, piece.from) ? (
            <AppText key={i} style={styles.mark}>{piece.text}</AppText>
          ) : (
            piece.text
          )
        )}
      </AppText>
      {long ? (
        <Pressable accessibilityRole="button" hitSlop={8} onPress={() => setWhole(!whole)}>
          <AppText variant="caption" tone="primary" weight="medium">{whole ? 'Show less' : 'Show the whole message'}</AppText>
        </Pressable>
      ) : null}
    </View>
  );
}

/**
 * What was read, as it stood at the step `at`. `last` is the last step that ran
 * once the run is over, so what's missing after it is missing for good.
 */
export function MessageFacts({ read, unsure, at, last }: { read: MessageRead; unsure?: string[]; at: string; last?: string }) {
  return (
    <View>
      {messageFields(read, unsure).map(({ label, value, from, unsure: doubted }, index) => {
        const known = reachedBy(at, from);
        const Icon = FIELD_ICONS[label] ?? Tag;
        const shown = known ? value || 'Not found' : last && !reachedBy(last, from) ? 'Not read' : 'Not known yet';
        const on = known && Boolean(value);
        return (
          <Appear key={label} index={index}>
            <View style={[styles.fact, index > 0 && layout.dividerTop]}>
              <Icon size={16} color={on ? colors.textTertiary : colors.faint} />
              <AppText muted>{label}</AppText>
              {known && doubted ? (
                <View style={styles.unsure}>
                  <TriangleAlert size={12} color={colors.warning} />
                  <AppText variant="caption" style={layout.textWarning}>unsure</AppText>
                </View>
              ) : null}
              {/* A value that becomes known fades in. */}
              <Animated.View key={shown} entering={FadeIn.duration(260)} style={styles.value}>
                <AppText tone={on ? undefined : 'faint'} style={styles.right} selectable={on}>{shown}</AppText>
              </Animated.View>
            </View>
          </Appear>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  message: { gap: spacing.sm, padding: 14, borderRadius: radii.md, backgroundColor: colors.surfaceStrong },
  text: { lineHeight: 24 },
  mark: { lineHeight: 24, backgroundColor: colors.primaryMuted, color: colors.text },
  fact: { flexDirection: 'row', alignItems: 'center', gap: 10, minHeight: 42, paddingVertical: spacing.sm },
  unsure: { flexDirection: 'row', alignItems: 'center', gap: 3 },
  value: { flex: 1, minWidth: 0 },
  right: { textAlign: 'right' }
});
