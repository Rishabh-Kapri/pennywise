import { MapContainer, Marker, TileLayer, useMapEvents } from 'react-leaflet';
import L from 'leaflet';
import 'leaflet/dist/leaflet.css';
import markerIcon2x from 'leaflet/dist/images/marker-icon-2x.png';
import markerIcon from 'leaflet/dist/images/marker-icon.png';
import markerShadow from 'leaflet/dist/images/marker-shadow.png';
import { config } from '@/config/env';
import styles from './TransactionDetailPanel.module.css';

// Vite bundling breaks leaflet's default icon path resolution; the legacy
// _getIconUrl ignores merged options, so it has to go first
delete (L.Icon.Default.prototype as unknown as Record<string, unknown>)._getIconUrl;
L.Icon.Default.mergeOptions({
  iconRetinaUrl: markerIcon2x,
  iconUrl: markerIcon,
  shadowUrl: markerShadow,
});

function PinPicker({ onPick }: { onPick: (lat: number, lng: number) => void }) {
  useMapEvents({
    click(event) {
      onPick(event.latlng.lat, event.latlng.lng);
    },
  });
  return null;
}

interface LocationMapProps {
  center: [number, number];
  zoom: number;
  marker: [number, number] | null;
  /** Set while a pin is being placed. */
  onPick?: (lat: number, lng: number) => void;
}

/** The map in a transaction's details. Its own chunk: Leaflet is more than half of the Transactions page. */
export default function LocationMap({ center, zoom, marker, onPick }: LocationMapProps) {
  return (
    <MapContainer center={center} zoom={zoom} className={styles.locationMap} scrollWheelZoom={false}>
      <TileLayer attribution={config.mapTileAttribution} url={config.mapTileUrl} />
      {marker && <Marker position={marker} />}
      {onPick && <PinPicker onPick={onPick} />}
    </MapContainer>
  );
}
