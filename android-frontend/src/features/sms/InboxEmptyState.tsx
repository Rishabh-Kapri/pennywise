import { Linking, View } from 'react-native';
import { MessageSquare } from 'lucide-react-native';
import { Caption } from '../../components/AppText';
import { Button } from '../../components/Button';
import { EmptyState } from '../../components/EmptyState';
import { ErrorNote } from '../../components/Form';
import { layout } from '../../components/layout';
import { colors } from '../../theme';
import type { Inbox } from './smsInbox';

const icon = <MessageSquare size={24} color={colors.primary} />;

/** Why no messages are listed, and what to do about it. */
export function InboxEmptyState({
  inbox,
  error,
  hint,
  onReload
}: {
  inbox: Inbox | null;
  error: string;
  /** What to try when the filters leave nothing. */
  hint: string;
  onReload: () => void;
}) {
  if (error) {
    return (
      <View style={layout.gapMd}>
        <ErrorNote>{error}</ErrorNote>
        <Button variant="secondary" onPress={onReload}>
          Try again
        </Button>
      </View>
    );
  }
  if (!inbox) return <Caption>Reading your messages…</Caption>;
  if (inbox.denied) {
    return (
      <View style={layout.gapMd}>
        <EmptyState
          icon={icon}
          title="Allow access to messages"
          body="Pennywise needs it to list your bank messages here. Nothing is sent until you choose."
        />
        <Button onPress={onReload}>Allow access</Button>
        <Button variant="ghost" onPress={() => void Linking.openSettings()}>
          Open Android settings
        </Button>
      </View>
    );
  }
  return <EmptyState icon={icon} title="No messages here" body={hint} />;
}
