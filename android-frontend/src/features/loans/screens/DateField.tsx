import { useState } from 'react';
import { Modal, Pressable, StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { DatePickerOverlay } from '../../../components/DatePicker';
import { colors, radii, spacing } from '../../../theme';

/**
 * A labelled date that opens the calendar. Inside a Modal pass `onOpen` and draw
 * DatePickerOverlay next to the sheet: nested Modals misbehave on Android.
 */
export function DateField({
  label,
  value,
  onChange,
  onOpen,
  placeholder = 'Select a date'
}: {
  label: string;
  value: string;
  onChange?: (date: string) => void;
  onOpen?: () => void;
  placeholder?: string;
}) {
  const [open, setOpen] = useState(false);
  return (
    <View style={styles.field}>
      <AppText variant="label" tone="faint">
        {label}
      </AppText>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={`${label}: ${value || placeholder}`}
        style={styles.input}
        onPress={onOpen ?? (() => setOpen(true))}
      >
        <AppText muted={!value}>{value || placeholder}</AppText>
      </Pressable>
      {/* The overlay fills its parent, so inside a card or scroll view it needs its own window. */}
      <Modal
        visible={open}
        transparent
        statusBarTranslucent
        navigationBarTranslucent
        animationType="slide"
        onRequestClose={() => setOpen(false)}
      >
        <DatePickerOverlay
          title={label}
          value={value}
          onSelect={(date) => {
            onChange?.(date);
            setOpen(false);
          }}
          onClose={() => setOpen(false)}
        />
      </Modal>
    </View>
  );
}

const styles = StyleSheet.create({
  field: { gap: spacing.sm },
  input: {
    minHeight: 48,
    justifyContent: 'center',
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    paddingHorizontal: spacing.md
  }
});
