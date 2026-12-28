import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { layout } from '../../../components/layout';
import { colors, radii, spacing } from '../../../theme';
import { filterText, nothingSentText, requestParts, splitHidden, type SentRequest } from '../sentRequest';
import type { JobDetail } from '../types';

function SentText({ text }: { text: string }) {
  return (
    <AppText variant="caption" selectable>
      {splitHidden(text).map((piece, index) =>
        piece.hidden ? <AppText key={index} variant="caption" style={styles.hidden}>{piece.text}</AppText> : piece.text
      )}
    </AppText>
  );
}

function OtherPart({ title, text }: { title: string; text: string }) {
  const [open, setOpen] = useState(false);
  return (
    <View style={layout.gapXs}>
      <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} onPress={() => setOpen(!open)}>
        <AppText variant="caption" tone="primary" weight="medium">{open ? 'Hide' : 'Show'} {title}</AppText>
      </Pressable>
      {open ? <SentText text={text} /> : null}
    </View>
  );
}

function Sent({ request }: { request: SentRequest }) {
  const { message, others } = requestParts(request);
  return (
    <View style={styles.side}>
      <AppText weight="medium">Sent to {request.model}</AppText>
      <Caption>
        {request.cloud ? 'A cloud model' : 'On your server'}
        {request.status !== 'ok' ? ' · The call failed' : ''}. {filterText(request)}
      </Caption>
      {message ? <SentText text={message} /> : null}
      {others.map((part, index) => <OtherPart key={index} {...part} />)}
    </View>
  );
}

/** The bank message, then what each model call of this step was really given. */
export function MessageSent({ detail }: { detail: JobDetail }) {
  const { message, sent = [] } = detail;
  if (!message) return null;
  return (
    <View style={layout.gapMd}>
      <View style={styles.side}>
        <AppText weight="medium">Original message</AppText>
        <Caption>{[message.subject, message.sender].filter(Boolean).join(' · ') || 'As it arrived'}</Caption>
        <AppText variant="caption" selectable>{message.text}</AppText>
      </View>
      {sent.map((request, index) => <Sent key={index} request={request} />)}
      {sent.length === 0 ? <Caption>{nothingSentText(detail.type, detail.usage?.calls ?? 0)}</Caption> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  side: { gap: spacing.sm, padding: spacing.md, borderRadius: radii.md, backgroundColor: colors.surfaceStrong },
  hidden: { color: colors.warning }
});
