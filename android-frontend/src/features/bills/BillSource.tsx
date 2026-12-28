import { useEffect, useMemo, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { AppText } from '../../components/AppText';
import { PillButton } from '../../components/Form';
import { colors, radii, spacing } from '../../theme';
import { apiClient } from '../../utils/api';
import { formatDayMonthYear, todayKey } from '../../utils/date';
import { DocumentViewer } from '../documents/components/DocumentViewer';
import type { Bill, BillMessage } from './bills';

const SHORT_LINES = 10;

/** The email or text a bill was read from, and its PDFs, to copy the details from. */
export function BillSource({ bill }: { bill: Bill }) {
  const [message, setMessage] = useState<BillMessage>();
  const [error, setError] = useState('');
  const [whole, setWhole] = useState(false);
  const [viewing, setViewing] = useState<number>();
  useEffect(() => {
    let live = true;
    apiClient.get<BillMessage>(`bills/${bill.id}/message`).then(
      (m) => live && setMessage(m),
      (e) => live && setError(e instanceof Error && e.message ? e.message : 'Could not open the message.')
    );
    return () => {
      live = false;
    };
  }, [bill.id]);
  // The viewer downloads again whenever this object changes.
  const file = useMemo(
    () =>
      viewing === undefined
        ? undefined
        : {
            id: `${bill.id}-${viewing}`,
            fileName: 'bill.pdf',
            mimeType: 'application/pdf',
            contentPath: `bills/${bill.id}/message/files/${viewing}`
          },
    [bill.id, viewing]
  );
  if (!message) {
    return (
      <AppText variant="caption" muted>
        {error || 'Loading the message…'}
      </AppText>
    );
  }
  const text = message.text.trim();
  return (
    <View style={styles.box}>
      <AppText weight="medium">{message.subject || message.sender}</AppText>
      <AppText variant="caption" muted>
        {message.subject ? `${message.sender} · ` : ''}
        {formatDayMonthYear(todayKey(new Date(message.receivedAt)))}
      </AppText>
      {message.files.length ? (
        <View style={styles.actions}>
          {message.files.map((name, n) => (
            <PillButton
              key={n}
              label={message.files.length > 1 ? `Open ${name}` : 'Open the bill'}
              tone="primary"
              onPress={() => setViewing(n)}
            />
          ))}
        </View>
      ) : null}
      {text ? (
        <>
          <AppText variant="caption" selectable numberOfLines={whole ? undefined : SHORT_LINES}>
            {text}
          </AppText>
          {whole || text.length > 300 || text.split('\n').length > SHORT_LINES ? (
            <View style={styles.actions}>
              <PillButton label={whole ? 'Show less' : 'Show the whole message'} onPress={() => setWhole(!whole)} />
            </View>
          ) : null}
        </>
      ) : null}
      {file ? <DocumentViewer doc={file} title={message.files[viewing ?? 0]} onClose={() => setViewing(undefined)} /> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  box: { gap: spacing.sm, padding: spacing.md, borderRadius: radii.md, backgroundColor: colors.surfaceStrong },
  actions: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm }
});
