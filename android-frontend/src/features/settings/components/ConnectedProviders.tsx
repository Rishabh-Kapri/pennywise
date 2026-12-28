import { Image, StyleSheet, View } from 'react-native';
import { Mail } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { IconTile } from '../../../components/IconTile';
import { colors, spacing } from '../../../theme';
import type { ConnectedProvider } from '../types';

function formatSync(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
    hour: 'numeric',
    minute: '2-digit'
  });
}

function ProviderRow({ provider, divider }: { provider: ConnectedProvider; divider: boolean }) {
  return (
    <View style={[styles.row, divider && layout.dividerTop]}>
      {provider.picture ? (
        <Image source={{ uri: provider.picture }} style={styles.avatar} />
      ) : (
        <IconTile size={38}>
          <Mail color={colors.primary} size={18} />
        </IconTile>
      )}
      <View style={styles.main}>
        <AppText weight="medium" style={styles.providerType}>
          {provider.providerType}
        </AppText>
        <Caption numberOfLines={1}>{provider.email || provider.name || provider.providerId}</Caption>
        {provider.lastGmailSync ? (
          <AppText variant="caption" tone="faint">
            Last Gmail sync: {formatSync(provider.lastGmailSync)}
          </AppText>
        ) : null}
      </View>
    </View>
  );
}

export function ConnectedProviders({ providers: all }: { providers: ConnectedProvider[] }) {
  // A Google account signed in from the web and from this app is two rows, one
  // per OAuth client; the app shows its own (the web one if it has no other).
  const android = all.filter((provider) => provider.oauthClientType === 'android');
  const providers = android.length ? android : all.slice(0, 1);
  return (
    <View style={layout.gapSm}>
      <View style={styles.sectionHead}>
        <AppText variant="label" tone="faint">Connected providers</AppText>
        {providers.length > 1 ? <Caption>{providers.length} connected</Caption> : null}
      </View>
      <Card style={layout.padYXs}>
        {providers.length === 0 ? (
          <Caption>No connected providers found.</Caption>
        ) : (
          providers.map((provider, index) => (
            <ProviderRow
              key={`${provider.providerType}-${provider.providerId}`}
              provider={provider}
              divider={index > 0}
            />
          ))
        )}
      </Card>
    </View>
  );
}

const styles = StyleSheet.create({
  sectionHead: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginLeft: spacing.xs
  },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingVertical: spacing.md
  },
  avatar: {
    width: 38,
    height: 38,
    borderRadius: 19
  },
  main: {
    flex: 1,
    gap: 1
  },
  providerType: {
    textTransform: 'capitalize'
  }
});
