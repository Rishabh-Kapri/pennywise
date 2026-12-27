import { Pressable, StyleSheet, View } from 'react-native';
import { Sparkles } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { colors, spacing } from '../../../theme';
import { AGENT_NAME } from '../agentEvents';
import { pressStyles } from './pressStyles';

const SUGGESTIONS = [
  'Summarize my spending this month',
  'Find unusual transactions',
  'Where can I cut back?',
  'Compare this month to last'
];

export function ChatEmptyState({ disabled, onAsk }: { disabled: boolean; onAsk: (question: string) => void }) {
  return (
    <View style={styles.emptyState}>
      <View style={styles.emptyMark}>
        <Sparkles size={22} color={colors.primary} />
      </View>
      <AppText variant="heading" style={layout.textCenter}>
        Ask {AGENT_NAME} about your budget
      </AppText>
      <Caption style={styles.emptyStateBody}>
        {AGENT_NAME} can read your transactions, categories and tags to answer
        questions and spot patterns. Start with one of these:
      </Caption>
      <View style={styles.suggestions}>
        {SUGGESTIONS.map((suggestion) => (
          <Pressable
            key={suggestion}
            accessibilityRole="button"
            disabled={disabled}
            style={({ pressed }) => [
              styles.suggestionButton,
              disabled && pressStyles.disabled,
              pressed && pressStyles.pressed
            ]}
            onPress={() => onAsk(suggestion)}
          >
            <AppText weight="medium" style={styles.suggestionText}>
              {suggestion}
            </AppText>
          </Pressable>
        ))}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  emptyState: {
    alignItems: 'center',
    gap: spacing.sm,
    paddingBottom: spacing.md
  },
  emptyMark: {
    width: 48,
    height: 48,
    borderRadius: 24,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.primaryMuted,
    marginBottom: spacing.xs
  },
  emptyStateBody: {
    textAlign: 'center',
    maxWidth: 300,
    marginBottom: spacing.sm
  },
  // Wrapped rather than a horizontal ScrollView: its content container
  // stretched children to the cross axis, which turned 30px pills into
  // full-height capsules. A wrapping row also stops the last chip being
  // clipped off-screen.
  suggestions: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    justifyContent: 'center',
    alignItems: 'center',
    gap: spacing.sm
  },
  suggestionButton: {
    minHeight: 38,
    alignSelf: 'center',
    justifyContent: 'center',
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.sm,
    borderRadius: 999,
    backgroundColor: colors.surfaceStrong
  },
  suggestionText: {
    fontSize: 14,
    lineHeight: 18
  }
});
