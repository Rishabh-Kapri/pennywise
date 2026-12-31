import { useState } from 'react';
import { Pressable, View } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { layout } from '../../../components/layout';
import { formatDayMonthYear } from '../../../utils/date';
import { callFacts, callPlace, callProblem, callTitle, DETAILS_TITLE, runNote, type ReadingRun } from '../reading';

/** Which models read a receipt, how long each took and what it used. Folded away. */
export function ReadingRunDetails({ run }: { run: ReadingRun }) {
  const [open, setOpen] = useState(false);
  const note = runNote(run);
  return (
    <View style={layout.gapSm}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        hitSlop={8}
        onPress={() => setOpen((now) => !now)}
      >
        <AppText variant="caption" tone="muted">
          {open ? `Hide ${DETAILS_TITLE.toLowerCase()}` : DETAILS_TITLE}
        </AppText>
      </Pressable>
      {open ? (
        <>
          <Caption>
            {[`Asked for on ${formatDayMonthYear(run.requestedAt)}`, note].filter(Boolean).join(' · ')}
          </Caption>
          {run.calls.map((call, index) => (
            <View key={index}>
              <AppText variant="caption">{callTitle(call)}</AppText>
              <Caption>{`${call.model} (${callPlace(call)})`}</Caption>
              <Caption>{callFacts(call)}</Caption>
              {callProblem(call) ? (
                <AppText variant="caption" tone="danger">
                  {callProblem(call)}
                </AppText>
              ) : null}
            </View>
          ))}
        </>
      ) : null}
    </View>
  );
}
