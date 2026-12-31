import { useCanEdit } from '../../sharing/useCanEdit';
import { useState } from 'react';
import { View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { PillButton, TextField } from '../../../components/Form';
import { formatCurrency, todayKey } from '../../../utils/date';
import { DateField } from '../../../components/DateField';
import type { Account } from '../types';
import { useAssetValues } from '../useAssetValues';

const signed = (n: number) => `${n > 0 ? '+' : n < 0 ? '−' : ''}${formatCurrency(Math.abs(n))}`;

/** Dated values of an asset, apart from the money moved in and out. */
export function AssetValues({ account, onSaved }: { account: Account; onSaved: () => void }) {
  const editor = useCanEdit();
  const canEdit = editor && !account.closed;
  const { values, busy, error, save, retry } = useAssetValues(account.id ?? '', account.balance ?? 0, onSaved);
  const [open, setOpen] = useState(false);
  const [date, setDate] = useState(() => todayKey());
  const [amount, setAmount] = useState('');
  const [all, setAll] = useState(false);
  const dated = date <= todayKey();
  const valid = /^\d+(\.\d{1,2})?$/.test(amount) && dated;
  const moneyIn = account.balance ?? 0;
  const submit = async () => {
    if (valid && (await save(date, Number(amount)))) {
      setAmount('');
      setOpen(false);
    }
  };
  return (
    <Card style={layout.gapMd}>
      <AppText variant="heading">Value</AppText>
      <Caption>
        {account.value === undefined
          ? "Update this when the asset's worth changes. It counts in net worth, never as income, spending or money to assign."
          : `${formatCurrency(moneyIn)} moved in · ${signed(account.value - moneyIn)} change in value`}
      </Caption>
      {editor && account.closed ? <Caption>Reopen this account to change its values.</Caption> : null}
      {!canEdit ? null : open ? (
        <>
          <TextField label="Worth ₹" keyboardType="decimal-pad" value={amount} onChangeText={setAmount} />
          <DateField label="At the end of" value={date} onChange={setDate} />
          {dated ? null : (
            <AppText variant="caption" tone="danger">
              Choose today or an earlier date.
            </AppText>
          )}
          <Button disabled={busy || !valid} onPress={() => void submit()}>
            {values?.some((v) => v.asOf === date) ? 'Replace value' : 'Save value'}
          </Button>
          <Button variant="ghost" disabled={busy} onPress={() => setOpen(false)}>
            Cancel
          </Button>
        </>
      ) : (
        <Button variant="secondary" onPress={() => setOpen(true)}>
          Update value
        </Button>
      )}
      {(all ? values : values?.slice(0, 3))?.map((v, i) => (
        <View key={v.asOf} style={layout.rowSm}>
          <View style={layout.growTight}>
            <AppText tabular>{formatCurrency(v.value)}</AppText>
            <Caption>
              {v.asOf} · {i === (values?.length ?? 0) - 1 ? 'First value' : `${signed(v.change)} since the last`}
            </Caption>
          </View>
          {canEdit && <PillButton label="Remove" tone="danger" disabled={busy} onPress={() => void save(v.asOf, null)} />}
        </View>
      ))}
      {(values?.length ?? 0) > 3 ? (
        <Button variant="ghost" onPress={() => setAll(!all)}>
          {all ? 'Show fewer' : `Show all ${values?.length} values`}
        </Button>
      ) : null}
      {error ? (
        <Button variant="ghost" onPress={retry}>
          {error + ' Retry'}
        </Button>
      ) : null}
    </Card>
  );
}
