import { StyleSheet, View } from 'react-native';
import { colors } from '../theme';
import { initialOf, leadingEmoji } from '../utils/emoji';
import { AppText } from './AppText';

const palette = [
  { bg: colors.primaryMuted, fg: colors.primary },
  { bg: colors.successMuted, fg: colors.success },
  { bg: colors.warningMuted, fg: colors.warning },
  { bg: 'rgba(111, 183, 255, 0.14)', fg: colors.info },
  { bg: colors.dangerMuted, fg: colors.danger }
];

export function InitialAvatar({ name, size = 40 }: { name: string; size?: number }) {
  const emoji = leadingEmoji(name);
  const tone = palette[Math.abs([...name].reduce((hash, char) => hash * 31 + char.charCodeAt(0), 7)) % palette.length];

  return (
    <View style={[styles.avatar, { width: size, height: size, borderRadius: size / 2, backgroundColor: tone.bg }]}>
      {emoji ? (
        <AppText style={{ fontSize: size * 0.46, lineHeight: size * 0.6 }}>{emoji}</AppText>
      ) : (
        <AppText weight="semibold" style={{ color: tone.fg, fontSize: size * 0.4 }}>
          {initialOf(name)}
        </AppText>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  avatar: {
    alignItems: 'center',
    justifyContent: 'center'
  }
});
