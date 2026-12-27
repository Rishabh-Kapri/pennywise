import { useState } from 'react';
import { Linking, Pressable, StyleSheet, View } from 'react-native';
import { Crosshair, MapPin, Trash2 } from 'lucide-react-native';
import * as Location from 'expo-location';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { LocationPickerModal } from './LocationPickerModal';
import { colors, radii, spacing } from '../../../theme';
import { useAppDispatch } from '../../../app/hooks';
import { updateTransactionLocation } from '../store/transactionSlice';
import type { LocationSource } from '../types';

export type DraftLocation = {
  lat: number | null;
  lng: number | null;
  name: string | null;
  source: LocationSource | null;
};

export async function getCurrentCoords(): Promise<{ lat: number; lng: number } | null> {
  const { status } = await Location.requestForegroundPermissionsAsync();
  if (status !== 'granted') return null;
  try {
    const position = await Location.getCurrentPositionAsync({ accuracy: Location.Accuracy.Balanced });
    return { lat: position.coords.latitude, lng: position.coords.longitude };
  } catch {
    return null;
  }
}

/**
 * Location line inside the transaction editor. For saved transactions the
 * buttons PATCH immediately; for unsaved drafts changes go through onDraftChange
 * and ride along with the create payload.
 */
export function TransactionLocationRow({
  transactionId,
  version,
  location,
  onDraftChange
}: {
  transactionId?: string;
  /** The transaction's version when the editor opened, sent as If-Match. */
  version?: number;
  location: DraftLocation;
  onDraftChange: (location: DraftLocation) => void;
}) {
  const dispatch = useAppDispatch();
  const [isLocating, setIsLocating] = useState(false);
  const [isPicking, setIsPicking] = useState(false);

  const hasLocation = location.lat != null && location.lng != null;

  const apply = (next: DraftLocation) => {
    onDraftChange(next);
    if (transactionId) {
      void dispatch(
        updateTransactionLocation({
          id: transactionId,
          version,
          location: { lat: next.lat, lng: next.lng, source: next.source ?? 'manual' }
        })
      );
    }
  };

  const useCurrentLocation = async () => {
    setIsLocating(true);
    const coords = await getCurrentCoords();
    setIsLocating(false);
    if (!coords) return;
    apply({ lat: coords.lat, lng: coords.lng, name: null, source: 'manual' });
  };

  // A pin the user placed deliberately is manual, whatever put it there before.
  // A name carried over from a search result is kept so the server does not need
  // to reverse-geocode a coordinate it was already given a name for.
  const applyPickedPin = (coords: { lat: number; lng: number }, name: string | null) => {
    setIsPicking(false);
    apply({ lat: coords.lat, lng: coords.lng, name, source: 'manual' });
  };

  const openInMaps = () => {
    if (!hasLocation) return;
    const label = encodeURIComponent(location.name ?? 'Transaction');
    void Linking.openURL(`geo:${location.lat},${location.lng}?q=${location.lat},${location.lng}(${label})`);
  };

  return (
    <View style={layout.gapSm}>
      <View style={layout.rowSm}>
        <AppText weight="semibold">Location</AppText>
        {location.source === 'auto' && (
          <View style={styles.autoBadge}>
            <AppText style={styles.autoBadgeText}>AUTO</AppText>
          </View>
        )}
      </View>

      {hasLocation && (
        <Pressable onPress={openInMaps}>
          <AppText muted numberOfLines={2}>
            {location.name ?? `${location.lat?.toFixed(5)}, ${location.lng?.toFixed(5)}`}
            {'  '}
            <AppText style={layout.textPrimary}>Open in Maps</AppText>
          </AppText>
        </Pressable>
      )}

      <View style={layout.rowSm}>
        <Pressable
          style={[styles.actionBtn, isLocating && layout.disabled]}
          onPress={() => void useCurrentLocation()}
          disabled={isLocating}>
          <Crosshair size={16} color={colors.text} />
          <AppText weight="medium">
            {isLocating ? 'Locating…' : hasLocation ? 'Update' : 'Use current location'}
          </AppText>
        </Pressable>
        <Pressable style={styles.actionBtn} onPress={() => setIsPicking(true)}>
          <MapPin size={16} color={colors.text} />
          <AppText weight="medium">{hasLocation ? 'Move pin' : 'Pick on map'}</AppText>
        </Pressable>
        {hasLocation && (
          <Pressable
            style={[styles.actionBtn, layout.tintDanger]}
            onPress={() => apply({ lat: null, lng: null, name: null, source: null })}>
            <Trash2 size={16} color={colors.danger} />
            <AppText weight="medium" style={layout.textDanger}>Remove</AppText>
          </Pressable>
        )}
        {!hasLocation && (
          <View style={layout.rowXs}>
            <MapPin size={14} color={colors.muted} />
            <AppText muted style={styles.hintText}>
              No location attached
            </AppText>
          </View>
        )}
      </View>

      {isPicking && (
        <LocationPickerModal
          visible={isPicking}
          initial={hasLocation ? { lat: location.lat as number, lng: location.lng as number } : null}
          onClose={() => setIsPicking(false)}
          onPick={applyPickedPin}
        />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  autoBadge: {
    paddingHorizontal: spacing.sm,
    paddingVertical: 3,
    borderRadius: radii.full,
    backgroundColor: colors.primaryMuted
  },
  autoBadgeText: {
    fontSize: 10,
    lineHeight: 14,
    fontWeight: '700',
    letterSpacing: 0.6,
    color: colors.primary
  },
  // mirrors the shared Button's small "secondary"/"danger" variants: borderless
  // pill on a raised surface, tonal fill for destructive
  actionBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.xs,
    paddingHorizontal: spacing.lg,
    minHeight: 38,
    borderRadius: radii.full,
    backgroundColor: colors.surfaceStrong
  },
  hintText: {
    fontSize: 12
  }
});
