import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AmountKeypad, ExpressionPreview, pressKey } from '../../../components/AmountKeypad';
import { AppText } from '../../../components/AppText';
import { Hatch } from '../../../components/Hatch';
import { colors, radii, spacing } from '../../../theme';
import { evaluateAmount } from '../../../utils/expression';
import type { TxnDraft } from '../transactionDraft';

/** Outflow or inflow and how much, with a keypad that opens under it. */
export function AmountField({
  draft,
  open,
  onToggle,
  onDone,
  onChange
}: {
  draft: TxnDraft;
  open: boolean;
  onToggle: () => void;
  onDone: () => void;
  onChange: (change: (current: TxnDraft) => TxnDraft) => void;
}) {
  const [freshAmount, setFreshAmount] = useState(Boolean(draft.id));
  const inflow = draft.direction === 'inflow';

  const onKey = (key: string) => {
    onChange((current) => {
      // typing straight after opening an existing amount replaces it
      const base = freshAmount && /^[\d.]$/.test(key) ? '' : current.amount;
      return { ...current, amount: pressKey(base, key) };
    });
    setFreshAmount(false);
  };

  return (
    <>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Amount"
        onPress={onToggle}
        style={[styles.amountCard, open && styles.amountCardActive]}
      >
        <Hatch color={colors.onHero} gap={9} opacity={0.05} />
        <View style={styles.directionToggle}>
          {(['outflow', 'inflow'] as const).map((direction) => {
            const active = draft.direction === direction;
            return (
              <Pressable
                key={direction}
                accessibilityRole="button"
                accessibilityState={{ selected: active }}
                style={[styles.directionOption, active && styles.directionActive]}
                onPress={() => onChange((current) => ({ ...current, direction }))}
              >
                <AppText
                  variant="caption"
                  weight="semibold"
                  style={active ? (direction === 'outflow' ? styles.outflowText : styles.inflowText) : layout.textOnHeroMuted}
                >
                  {direction === 'outflow' ? 'Outflow' : 'Inflow'}
                </AppText>
              </Pressable>
            );
          })}
        </View>
        <View style={layout.rowMd}>
          <AppText variant="display" tabular style={[styles.amountSign, inflow ? styles.inflowText : styles.outflowText]}>
            {inflow ? '+' : '−'}₹
          </AppText>
          <View style={layout.grow}>
            <ExpressionPreview expression={draft.amount} onDark />
          </View>
        </View>
        <AppText variant="caption" style={layout.textOnHeroMuted}>
          {open ? 'Sums work too, like 450+120' : 'Tap to change the amount'}
        </AppText>
      </Pressable>

      {open ? (
        <AmountKeypad
          onKey={onKey}
          onDone={() => {
            const value = evaluateAmount(draft.amount);
            if (value !== null) onChange((current) => ({ ...current, amount: String(Math.abs(value)) }));
            onDone();
          }}
        />
      ) : null}
    </>
  );
}

const styles = StyleSheet.create({
  amountCard: {
    gap: spacing.sm,
    borderRadius: radii.lg,
    borderWidth: 1,
    borderColor: colors.heroBorder,
    backgroundColor: colors.hero,
    padding: 14,
    overflow: 'hidden'
  },
  amountCardActive: {
    borderColor: colors.primaryLight
  },
  directionToggle: {
    flexDirection: 'row',
    alignSelf: 'flex-start',
    backgroundColor: colors.heroControl,
    borderRadius: radii.full,
    padding: 3
  },
  directionOption: {
    minHeight: 30,
    paddingHorizontal: spacing.lg,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: radii.full
  },
  directionActive: {
    backgroundColor: 'rgba(255, 255, 255, 0.16)'
  },
  outflowText: {
    color: colors.heroNegative
  },
  inflowText: {
    color: colors.heroPositive
  },
  amountSign: {
    fontSize: 26,
    lineHeight: 32
  }
});
