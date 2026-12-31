import { filterText, requestParts, splitHidden, type SentRequest } from '@/features/jobs/sentRequest';
import { formatTokens, formatUsd } from '@/utils/format';
import { Fold } from './TryFold';
import { seconds, type TryCall } from './tryOut';
import styles from './TryItOut.module.css';

function Text({ text }: { text: string }) {
  return (
    <div className={styles.text}>
      {splitHidden(text).map((piece, index) => (piece.hidden ? <mark key={index}>{piece.text}</mark> : piece.text))}
    </div>
  );
}

/** One model call: exactly what left, and what came back. */
function Call({ call }: { call: TryCall }) {
  const { message, others } = requestParts(call as unknown as SentRequest);
  const facts = [
    call.cloud ? 'cloud model' : 'on your server',
    seconds(call.latencyMs),
    call.inputTokens !== undefined && `${formatTokens(call.inputTokens)} in, ${formatTokens(call.outputTokens ?? 0)} out`,
    call.costMicros ? formatUsd(call.costMicros) : '',
  ].filter(Boolean);
  return (
    <Fold
      label={
        <>
          What {call.model} saw and said <span className={styles.muted}>{facts.join(' · ')}</span>
        </>
      }
    >
      {call.filter && <p className={styles.muted}>{filterText({ filter: call.filter } as SentRequest)}</p>}
      <h5>Sent</h5>
      <Text text={message || 'Only the instructions.'} />
      {others.map((part, index) => (
        <Fold key={index} label={`The ${part.title}`}>
          <Text text={part.text} />
        </Fold>
      ))}
      <h5>Answered</h5>
      <Text text={call.reply || call.error || 'Nothing.'} />
    </Fold>
  );
}

export function TryCalls({ calls }: { calls?: TryCall[] }) {
  return calls?.map((call, index) => <Call key={index} call={call} />);
}
