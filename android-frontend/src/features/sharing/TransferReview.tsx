import { Card } from '../../components/Card';
import { AppText } from '../../components/AppText';
import { PillButton } from '../../components/Form';
import { useTransferReview } from './useTransferReview';

export function TransferReview() {
  const { pair, position, evidence, message, busy, empty, describe, next, review } = useTransferReview();
  return (
    <Card>
      <AppText weight="semibold">Historical transfers</AppText>
      <AppText variant="caption" muted>Find opposite amounts in different budget accounts up to three days apart.</AppText>
      <PillButton disabled={busy} label={busy ? 'Checking…' : pair || empty ? 'Refresh matches' : 'Find transfers'} onPress={() => void review()} />
      {message ? <AppText>{message}</AppText> : null}
      {empty && <AppText>No possible transfers found.</AppText>}
      {pair && (
        <>
          <AppText variant="caption" muted>{position} · {evidence}{pair.ambiguous ? ' · Multiple possible matches' : ''}</AppText>
          <AppText weight="semibold">₹{pair.amount} · {pair.debit.account} → {pair.credit.account}</AppText>
          <AppText>Sent · {describe(pair.debit)}</AppText>
          <AppText>Received · {describe(pair.credit)}</AppText>
          <AppText variant="caption" muted>Linking keeps both entries, replaces their payees and clears categories and payer assignments. If only one entry counts toward the budget, it keeps its original budget impact.</AppText>
          <PillButton disabled={busy} label="Confirm transfer" onPress={() => void review('link')} />
          <PillButton disabled={busy} label="Keep separate" onPress={() => void review('separate')} />
          {next && <PillButton disabled={busy} label="Next" onPress={next} />}
        </>
      )}
    </Card>
  );
}
