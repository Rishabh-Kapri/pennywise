import { useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { AppText } from '../../components/AppText';
import { Card } from '../../components/Card';
import { PillButton } from '../../components/Form';
import type { RootStackParamList } from '../../navigation/types';
import { spacing } from '../../theme';
import { formatDayMonth, todayKey } from '../../utils/date';
import { useSyncStatus } from './useSyncStatus';

/** Beside numbers built from imports: says when some may be missing. */
export function SyncNotice() {
  const status = useSyncStatus();
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  if (!status || (!status.incompleteSince && !status.failed)) return null;
  return (
    <Card style={{ gap: spacing.md, alignItems: 'flex-start' }}>
      {status.incompleteSince ? (
        <>
          <AppText>
            Email sync stopped on {formatDayMonth(todayKey(new Date(status.incompleteSince)))}. Transactions since then may be
            missing.
          </AppText>
          {status.mailboxes.length ? <PillButton label="Check email sync" onPress={() => navigation.navigate('Mail')} /> : null}
        </>
      ) : null}
      {status.failed ? (
        <>
          <AppText>
            {status.failed} {status.failed === 1 ? 'import' : 'imports'} failed in the last 30 days.
          </AppText>
          <PillButton label="See what failed" onPress={() => navigation.navigate('Jobs', { view: 'activity' })} />
        </>
      ) : null}
    </Card>
  );
}
