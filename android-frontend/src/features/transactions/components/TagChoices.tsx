import { Pressable, StyleSheet, View } from 'react-native';
import { Check } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';

export function TagChoices({ picked, onToggle }: { picked: string[]; onToggle: (tagId?: string) => void }) {
  const tags = useAppSelector((state) => state.tags.tags);
  if (!tags.length) return null;
  return (
    <View style={layout.gapSm}>
      <AppText weight="semibold">Tags</AppText>
      <View style={layout.wrap}>
        {tags.map((tag) => {
          const selected = Boolean(tag.id && picked.includes(tag.id));
          return (
            <Pressable
              key={tag.id ?? tag.name}
              style={[styles.tagChoice, selected && styles.tagChoiceSelected]}
              onPress={() => onToggle(tag.id)}
            >
              {selected ? (
                <Check size={13} color={colors.background} />
              ) : (
                <View style={[styles.tagDot, { backgroundColor: tag.color || colors.primary }]} />
              )}
              <AppText variant="caption" weight="medium" style={selected ? styles.tagSelectedText : layout.textMuted}>
                {tag.name}
              </AppText>
            </Pressable>
          );
        })}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  tagChoice: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    minHeight: 32,
    paddingHorizontal: spacing.md,
    borderRadius: radii.full,
    borderWidth: 1,
    borderColor: colors.border
  },
  tagChoiceSelected: {
    backgroundColor: colors.text,
    borderColor: colors.text
  },
  tagDot: {
    width: 8,
    height: 8,
    borderRadius: 4
  },
  tagSelectedText: {
    color: colors.background
  }
});
