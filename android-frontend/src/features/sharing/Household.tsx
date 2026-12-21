import { View } from 'react-native';
import { AppText } from '../../components/AppText';
import { Card } from '../../components/Card';
import { Button } from '../../components/Button';
import { TextField, PillButton, ChoiceChips } from '../../components/Form';
import { spacing } from '../../theme';
import { useHousehold } from './useHousehold';

function Retry({ error, retry }: { error: string; retry: () => void }) {
  return <Card><AppText>{error}</AppText><Button size="sm" onPress={retry}>Refresh</Button></Card>;
}

export function AccountOwnership({ h }: { h: ReturnType<typeof useHousehold> }) {
  if (h.error) return <Retry {...h} />;
  if (!h.data) return <AppText muted>Loading account owners…</AppText>;
  const { people, accounts, canManage } = h.data;
  return (
    <Card>
      <AppText weight="bold">Account ownership</AppText>
      <AppText muted>Choose one or more owners. Leave all unselected for unknown ownership. These choices never grant access.</AppText>
      {canManage && <>
        <TextField label="Person’s name" maxLength={100} value={h.name} onChangeText={h.setName} />
        <Button variant="secondary" size="sm" disabled={h.busy || !h.name.trim()} onPress={() => void h.add()}>Add without login</Button>
      </>}
      {accounts.map((a) => (
        <View key={a.accountId} style={{ gap: spacing.xs, marginTop: spacing.md }}>
          <AppText weight="semibold">{a.name}</AppText>
          {a.version === 0 && <AppText muted>{canManage ? a.eligible + ' past entries · pending setup' : 'Pending setup'}</AppText>}
          <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm }}>
            {people.map((p) => {
              const selected = (canManage ? h.selected(a) : a.owners).includes(p.id);
              return <PillButton key={p.id} label={(selected ? '✓ ' : '') + p.name}
                tone={selected ? 'primary' : 'default'} disabled={!canManage || h.busy} onPress={() => h.toggle(a, p.id)} />;
            })}
          </View>
        </View>
      ))}
      {canManage && h.changes.length > 0 && <>
        <AppText>First setup will attribute {h.count} past entries to sole owners. Joint and unassigned accounts keep past entries unknown. Later changes apply to new entries only.</AppText>
        <Button disabled={h.busy} onPress={() => void h.confirm()}>Confirm ownership for {h.changes.length} accounts</Button>
      </>}
    </Card>
  );
}

export function Payer({ id }: { id: string }) {
  const h = useHousehold(id);
  if (h.error) return <Retry {...h} />;
  if (!h.payer) return null;
  return (
    <Card>
      <AppText weight="bold">{h.payer.income ? 'Received by' : 'Paid by'}</AppText>
      {h.data?.canEdit && !h.busy ? (
        <ChoiceChips options={h.options} value={h.current} onChange={(value) => void h.attribute(value)} />
      ) : <AppText>{h.options.find((p) => p.value === h.current)?.label}</AppText>}
      {h.payer.source === 'ACCOUNT_OWNER' && <AppText muted>From account ownership</AppText>}
    </Card>
  );
}
