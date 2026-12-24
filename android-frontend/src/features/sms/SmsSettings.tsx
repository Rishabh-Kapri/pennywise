import { useEffect, useState } from 'react';
import { Alert, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { Card } from '../../components/Card';
import { AppText } from '../../components/AppText';
import { PillButton, SwitchRow } from '../../components/Form';
import type { RootStackParamList } from '../../navigation/types';
import { spacing } from '../../theme';
import { DocumentSharing } from '../sharing/DocumentSharing';
import { configureSms, smsRoute } from './smsForwarder';
import { ensureSmsPermission } from './smsPermission';

export function SmsSettings({ budget, userId }: { userId: string; budget: { id: string; name: string; role?: string } }) {
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const [destination, setDestination] = useState<string | null>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  useEffect(() => {
    smsRoute().then((route) => setDestination(route?.budgetId ?? null), () => setError('Could not load SMS settings.'));
  }, []);
  const enabled = destination === budget.id;
  const writable = budget.role === 'editor' || budget.role === 'owner';
  async function change(on: boolean) {
    setBusy(true);
    setError('');
    try {
      if (on && !(await ensureSmsPermission())) {
        setError('Allow SMS access in Android settings to enable sync.');
        return;
      }
      await configureSms(on ? budget.id : null, userId);
      setDestination(on ? budget.id : null);
    } catch {
      setError('Could not change SMS sync. Reopen settings to check.');
    } finally {
      setBusy(false);
    }
  }
  function confirm(on: boolean) {
    Alert.alert(on ? 'Send SMS to ' + budget.name + '?' : 'Stop SMS sync?',
      (on ? 'This device will forward messages from alphanumeric senders, including non-bank alerts. Members can see imported transactions. ' : '') +
      (destination ? 'This stops the previous sync and clears unsent messages.' : 'Switching budgets will keep this destination.'),
      [{ text: 'Cancel', style: 'cancel' }, { text: on ? 'Enable sync' : 'Stop sync', onPress: () => void change(on) }]);
  }
  if (!writable && !enabled) return null;
  return <>
    <Card>
      <SwitchRow title="SMS sync on this device" value={enabled} disabled={busy || destination === undefined}
        detail={enabled ? 'Sending to ' + budget.name : destination ? 'Syncing to another budget. Enable to switch to ' + budget.name : 'Send bank alerts to ' + budget.name}
        onChange={confirm} />
      {error ? <AppText variant="caption">{error}</AppText> : null}
      {writable ? (
        <View style={styles.actions}>
          <PillButton label="Import past messages" onPress={() => navigation.navigate('SmsImport')} />
        </View>
      ) : null}
    </Card>
    {writable && <DocumentSharing sms />}
  </>;
}

const styles = StyleSheet.create({
  actions: { flexDirection: 'row', paddingTop: spacing.md }
});
