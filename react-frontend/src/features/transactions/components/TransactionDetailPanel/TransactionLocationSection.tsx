import { lazy, Suspense, useEffect, useMemo, useRef, useState } from 'react';
import { CrosshairIcon, MagnifyingGlassIcon, MapPinIcon, TrashIcon } from '@phosphor-icons/react';
import { Button, Pill } from '@/components/common';
import { errorMessage } from '@/utils';
import { apiClient } from '@/utils/api';
import { LocationSource, type Transaction, type TransactionLocationDTO } from '../../types/transaction.types';
import styles from './TransactionDetailPanel.module.css';

// fallback map center when picking a pin with no location yet (India)
const DEFAULT_CENTER: [number, number] = [20.5937, 78.9629];

type PlaceResult = { name: string; lat: number; lng: number };


const LocationMap = lazy(() => import('./LocationMap'));

export function TransactionLocationSection({ txn, onSave }: {
  txn: Transaction;
  onSave: (location: TransactionLocationDTO) => Promise<void>;
}) {
  const active = useRef(false);
  useEffect(() => {
    active.current = true;
    return () => { active.current = false; };
  }, []);
  const [saving, setSaving] = useState(false);
  const [isPicking, setIsPicking] = useState(false);
  const [draftPin, setDraftPin] = useState<[number, number] | null>(null);
  const [isLocating, setIsLocating] = useState(false);
  const [localError, setLocalError] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<PlaceResult[]>([]);
  const [isSearching, setIsSearching] = useState(false);

  const hasLocation = txn.locationLat != null && txn.locationLng != null;
  const position = useMemo<[number, number] | null>(
    () => (hasLocation ? [txn.locationLat as number, txn.locationLng as number] : null),
    [hasLocation, txn.locationLat, txn.locationLng],
  );

  if (!txn.id) return null;

  const saveLocation = async (location: TransactionLocationDTO) => {
    if (!active.current || saving) return;
    setLocalError(null);
    setSaving(true);
    try {
      await onSave(location);
      setIsPicking(false);
      setDraftPin(null);
      setResults([]);
      setQuery('');
    } catch (err) {
      setLocalError(errorMessage(err, "Couldn't save the location."));
    } finally {
      setSaving(false);
    }
  };

  const placePin = (lat: number, lng: number, name?: string) =>
    saveLocation({ lat, lng, name, source: LocationSource.MANUAL });

  const searchPlaces = async (event: React.FormEvent) => {
    event.preventDefault();
    const q = query.trim();
    if (!q) return;
    setIsSearching(true);
    setLocalError(null);
    try {
      // Bias to wherever the map already is, so a local branch outranks a
      // namesake in another city.
      const anchor = draftPin ?? position;
      const near = anchor ? `&lat=${anchor[0]}&lng=${anchor[1]}` : '';
      const found = await apiClient.get<PlaceResult[]>(
        `geocode/search?q=${encodeURIComponent(q)}${near}`,
      );
      setResults(Array.isArray(found) ? found : []);
      if (!found?.length) setLocalError('No places found');
    } catch (err) {
      setLocalError(err instanceof Error ? err.message : 'Search failed');
      setResults([]);
    } finally {
      setIsSearching(false);
    }
  };

  const useMyLocation = () => {
    if (!navigator.geolocation) {
      setLocalError('Geolocation is not supported by this browser');
      return;
    }
    setIsLocating(true);
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        setIsLocating(false);
        void placePin(pos.coords.latitude, pos.coords.longitude);
      },
      (err) => {
        setIsLocating(false);
        setLocalError(err.message || 'Could not read your location');
      },
      { enableHighAccuracy: true, timeout: 10_000 },
    );
  };

  const showMap = hasLocation || isPicking;
  const mapCenter = draftPin ?? position ?? DEFAULT_CENTER;
  const markerPosition = draftPin ?? position;

  return (
    <section className={styles.locationSection}>
      <div className={styles.sectionHeader}>
        <span className={styles.sectionTitle}>Location</span>
        {txn.locationSource === LocationSource.AUTO && (
          <Pill tone="accent" title="Attached automatically from your phone's location">
            Auto
          </Pill>
        )}
      </div>

      {hasLocation && !isPicking && (
        <div className={styles.locationNameRow}>
          <span className={styles.locationName}>
            {txn.locationName || `${txn.locationLat?.toFixed(5)}, ${txn.locationLng?.toFixed(5)}`}
          </span>
        </div>
      )}

      {isPicking && (
        <div className={styles.locationSearch}>
          <form onSubmit={searchPlaces} className={styles.locationSearchForm}>
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search a place"
              className={styles.locationSearchInput}
            />
            <Button variant="secondary" size="sm" type="submit" disabled={isSearching}>
              <MagnifyingGlassIcon size={14} />
              {isSearching ? 'Searching…' : 'Search'}
            </Button>
          </form>
          {results.length > 0 && (
            <ul className={styles.locationResults}>
              {results.map((place) => (
                <li key={`${place.lat},${place.lng}`}>
                  <button
                    type="button"
                    className={styles.locationResult}
                    disabled={saving}
                    onClick={() => void placePin(place.lat, place.lng, place.name)}>
                    <MapPinIcon size={13} />
                    <span>{place.name}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}

      {showMap && (
        <div className={styles.locationMapWrap}>
          <Suspense fallback={<div className={styles.locationMap} />}>
            <LocationMap
              key={`${mapCenter[0]},${mapCenter[1]},${isPicking}`}
              center={mapCenter}
              zoom={hasLocation || draftPin ? 16 : 5}
              marker={markerPosition}
              onPick={isPicking ? (lat, lng) => setDraftPin([lat, lng]) : undefined}
            />
          </Suspense>
          {isPicking && <span className={styles.locationHint}>Click the map to place the pin</span>}
        </div>
      )}

      <div className={styles.locationActions}>
        {isPicking ? (
          <>
            <Button
              variant="soft"
              size="sm"
              disabled={!draftPin || saving}
              onClick={() => draftPin && void placePin(draftPin[0], draftPin[1])}>
              Save pin
            </Button>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                setIsPicking(false);
                setDraftPin(null);
              }}>
              Cancel
            </Button>
          </>
        ) : (
          <>
            <Button variant="soft" size="sm" onClick={() => setIsPicking(true)} disabled={saving || isLocating}>
              <MapPinIcon size={14} />
              {hasLocation ? 'Move pin' : 'Pick on map'}
            </Button>
            <Button variant="secondary" size="sm" onClick={useMyLocation} disabled={saving || isLocating}>
              <CrosshairIcon size={14} />
              {isLocating ? 'Locating…' : 'Use my location'}
            </Button>
            {hasLocation && (
              <Button variant="dangerGhost" size="sm" disabled={saving || isLocating} onClick={() => void saveLocation({ lat: null, lng: null })}>
                <TrashIcon size={14} />
                Remove
              </Button>
            )}
          </>
        )}
      </div>

      {localError && <span className={styles.errorText}>{localError}</span>}
    </section>
  );
}
