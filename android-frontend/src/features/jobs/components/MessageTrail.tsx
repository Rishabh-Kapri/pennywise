import { useState, type ReactNode } from 'react';
import { View } from 'react-native';
import Animated, { FadeIn } from 'react-native-reanimated';
import { CircleCheck, CircleDashed, CircleSlash, Inbox } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { layout } from '../../../components/layout';
import { Bone, Skeleton } from '../../../components/Skeleton';
import { colors, radii } from '../../../theme';
import { formatTime, outcomeNote } from '../jobText';
import { messageSteps, rowOutcome, rowState, type JobRow } from '../jobTree';
import { readFrom, STEP_NOTES, stepType } from '../messageRead';
import type { JobDetail } from '../types';
import { MarkedMessage, MessageFacts } from './MessageFacts';
import { StepTrack } from './StepTrack';

/** Why a step had nothing to do. */
const SKIPPED: Record<string, string> = {
  'message.verify': 'checking the details is turned off.',
  'message.lookup': 'looking in past payments is turned off.',
  'message.predict': 'the category was already known.'
};

function Loading() {
  return (
    <Skeleton label="Loading the message">
      <Bone height={128} radius={radii.md} />
      {[52, 40, 60, 46].map((width) => (
        <View key={width} style={layout.rowBetween}>
          <Bone width="24%" />
          <Bone width={`${width - 12}%`} />
        </View>
      ))}
    </Skeleton>
  );
}

function Result({ note, state }: { note: string; state: 'added' | 'noted' | 'waiting' | 'open' | 'not' }) {
  const Icon = { added: CircleCheck, noted: CircleCheck, waiting: Inbox, open: CircleDashed, not: CircleSlash }[state];
  const color = { added: colors.success, noted: colors.primary, waiting: colors.warning, open: colors.faint, not: colors.muted }[state];
  return (
    <Animated.View key={note} entering={FadeIn.duration(300)} style={layout.rowSm}>
      <Icon size={18} color={color} />
      <AppText weight="medium" style={{ color }}>{note}</AppText>
    </Animated.View>
  );
}

/** How a message became a transaction, or didn't. Mirrors the web's MessageTrail. */
export function MessageTrail({ row, reason, detail, failed }: { row: JobRow; reason: ReactNode; detail?: JobDetail; failed: boolean }) {
  const steps = messageSteps(row);
  const reached = steps.reduce((last, step, i) => (step.job && step.state !== 'queued' ? i : last), 0);
  const [picked, setPicked] = useState<number>();
  const selected = picked ?? reached;
  // Learning comes after the transaction is in.
  const settled = steps[reached].job?.type === 'transaction.learn' ? reached - 1 : reached;
  const over = !['running', 'queued', 'retrying'].includes(rowState(row));
  const outcome = rowOutcome(row);
  const at = stepType(steps[selected]);
  const open = selected < settled || !over;
  const read = readFrom(detail);
  const receivedAt = (detail?.payload as { message?: { receivedAt?: string } } | undefined)?.message?.receivedAt;

  return (
    <View style={layout.gapLg}>
      <StepTrack steps={steps} selected={selected} onSelect={setPicked} />
      <Animated.View key={selected} entering={FadeIn.duration(220)}>
        {selected === reached ? (
          reason
        ) : (
          <AppText muted>
            {steps[selected].state === 'skipped' ? `Skipped: ${SKIPPED[at] ?? 'it wasn’t needed.'}` : STEP_NOTES[at]}
          </AppText>
        )}
      </Animated.View>
      {detail ? (
        <>
          {detail.message?.text ? (
            <MarkedMessage title={detail.message.sender} when={receivedAt && formatTime(receivedAt)} text={detail.message.text} read={read} at={at} />
          ) : null}
          <MessageFacts read={read} at={at} last={over ? stepType(steps[reached]) : undefined} />
          <Result
            note={open ? 'Not added yet' : outcomeNote(outcome)}
            state={open ? 'open' : outcome === 'transaction_created' || outcome === 'transaction_duplicate' ? 'added' : outcome === 'needs_review' ? 'waiting' : ['refund', 'bill', 'receipt'].includes(outcome ?? '') ? 'noted' : 'not'}
          />
        </>
      ) : failed ? (
        <Caption>Couldn’t load this message.</Caption>
      ) : (
        <Loading />
      )}
    </View>
  );
}
