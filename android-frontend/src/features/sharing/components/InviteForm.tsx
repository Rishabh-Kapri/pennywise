import type { Person } from '../useHousehold';
import { useState } from 'react';
import { Alert } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { ChoiceChips, TextField } from '../../../components/Form';
import { createInvite } from '../api';
import { ROLE_HINTS, ROLE_LABELS, type InvitableRole } from '../types';
import { useAlertedAction } from '../../../utils/useAlertedAction';
import { describeFailure } from '../hooks/useSharing';

export const INVITABLE = [
  { value: 'editor', label: ROLE_LABELS.editor },
  { value: 'viewer', label: ROLE_LABELS.viewer }
] as const;

export function InviteForm({ onSent, available }: { available: Person[]; onSent: () => void }) {
  const [personId, setPersonId] = useState('');
  const [email, setEmail] = useState('');
  const [role, setRole] = useState<InvitableRole>('editor');
  const valid = !personId || available.some((p) => p.id === personId);
  const { busy: sending, run } = useAlertedAction(describeFailure);
  const trimmed = email.trim();

  const send = async () => {
    if (!trimmed || !valid || sending) return;
    const sent = await run(() => createInvite(trimmed, role, personId || undefined), "Couldn't send the invite");
    if (!sent) return;
    setPersonId('');
    setEmail('');
    Alert.alert('Invite sent', `${trimmed} will see it after signing in to Pennywise with that Google account.`);
    onSent();
  };

  return (
    <Card style={layout.gapMd}>
      <TextField
        label="Invite someone"
        value={email}
        onChangeText={setEmail}
        placeholder="Their Google email"
        keyboardType="email-address"
        autoCapitalize="none"
        autoCorrect={false}
        returnKeyType="send"
        onSubmitEditing={() => void send()}
      />
      {(available.length > 0 || !!personId) && (
        <>
          <AppText weight="semibold">Household person</AppText>
          <ChoiceChips
            value={personId}
            onChange={setPersonId}
            options={[
              { value: '', label: 'New or returning member' },
              ...available.map((p) => ({ value: p.id, label: p.name }))
            ]}
          />
        </>
      )}
      <Caption>
        {!valid
          ? 'Choose another person.'
          : personId
            ? 'When they accept, this person’s existing ownership and payment history will stay together.'
            : 'Returning members keep their previous household identity.'}
      </Caption>
      <ChoiceChips options={INVITABLE} value={role} onChange={setRole} />
      <Caption>{ROLE_HINTS[role]} No email is sent: they'll find the invite when they sign in.</Caption>
      <Button size="sm" disabled={sending || !valid || !trimmed} onPress={() => void send()}>
        {sending ? 'Sending…' : 'Send invite'}
      </Button>
    </Card>
  );
}
