import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { useAppSelector } from '../../../app/hooks';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { layout } from '../../../components/layout';
import { spacing } from '../../../theme';
import { formatDayMonthYear } from '../../../utils/date';
import { isOwner } from '../../sharing/types';
import { rupees } from '../../transactions/split';
import { canPickModel, extraNote, isPending, itemNote, ITEMS_SHOWN, PICK_LABEL, readingText, readLabel, type DocumentReading, type ReadWith } from '../reading';
import { ReadingRunDetails } from './ReadingRunDetails';
import { ReadWithModelSheet } from './ReadWithModelSheet';

function Line({ name, note, amount }: { name: string; note?: string; amount: number }) {
  return (
    <View style={styles.line}>
      <View style={layout.grow}>
        <AppText variant="caption">{name}</AppText>
        {note ? <Caption>{note}</Caption> : null}
      </View>
      <AppText variant="caption" style={styles.number}>
        {rupees(amount)}
      </AppText>
    </View>
  );
}

/** What was read off a receipt: the shop, each item with its category, and the total. */
export function ReadingDetails({ reading, canEdit, onRead }: { reading: DocumentReading; canEdit: boolean; onRead: (pick?: ReadWith) => void }) {
  const [all, setAll] = useState(false);
  const [picking, setPicking] = useState(false);
  // The models are the owner's, and so is what they may be sent.
  const owner = isOwner(useAppSelector((state) => state.budgets.selectedBudget?.role));
  const canPick = canEdit && owner && canPickModel(reading);
  const { status, items = [], extras = [] } = reading;
  const ready = status === 'ready';
  const title = ready ? [reading.shop, reading.date && formatDayMonthYear(reading.date)].filter(Boolean).join(' · ') : '';

  return (
    <View style={layout.gapSm}>
      <View style={layout.rowMd}>
        <View style={layout.grow}>
          {title ? <AppText variant="caption">{title}</AppText> : null}
          <Caption>{readingText(reading)}</Caption>
        </View>
        {canEdit && !isPending(reading) ? (
          <Button variant={ready ? 'ghost' : 'secondary'} size="sm" onPress={() => onRead()}>
            {readLabel(reading)}
          </Button>
        ) : null}
      </View>

      {canPick ? (
        <Pressable accessibilityRole="button" hitSlop={8} onPress={() => setPicking(true)}>
          <AppText variant="caption" tone="primary">
            {PICK_LABEL}
          </AppText>
        </Pressable>
      ) : null}
      {picking && canPick ? (
        <ReadWithModelSheet
          onClose={() => setPicking(false)}
          onRead={(pick) => {
            setPicking(false);
            onRead(pick);
          }}
        />
      ) : null}

      {ready && items.length > 0 ? (
        <>
          {(all ? items : items.slice(0, ITEMS_SHOWN)).map((item, index) => (
            <Line key={index} name={item.name} note={itemNote(item)} amount={item.amount} />
          ))}
          {all || items.length <= ITEMS_SHOWN
            ? extras.map((extra, index) => <Line key={`extra-${index}`} name={extra.name} note={extraNote(extra)} amount={extra.amount} />)
            : null}
          {reading.total ? (
            <View style={[layout.dividerTop, styles.total]}>
              <Line name="Total" amount={reading.total} />
            </View>
          ) : null}
        </>
      ) : null}
      {items.length > ITEMS_SHOWN ? (
        <Pressable accessibilityRole="button" hitSlop={8} onPress={() => setAll((now) => !now)}>
          <AppText variant="caption" tone="primary">
            {all ? 'Show less' : `Show all ${items.length} items`}
          </AppText>
        </Pressable>
      ) : null}
      {ready && reading.problem ? <Caption>{reading.problem}</Caption> : null}
      {reading.run ? <ReadingRunDetails run={reading.run} /> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  line: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.lg
  },
  number: {
    fontVariant: ['tabular-nums']
  },
  total: {
    paddingTop: spacing.sm
  }
});
