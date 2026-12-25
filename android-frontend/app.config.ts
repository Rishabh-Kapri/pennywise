import type { ExpoConfig } from 'expo/config';

/**
 * `google-services.json` is gitignored because this repo is public. EAS builds
 * get it from the `GOOGLE_SERVICES_JSON` file environment variable, which EAS
 * materialises on disk and exposes as a path; local builds fall back to the
 * untracked copy in this directory. Without this file the Android build has no
 * FCM credentials and `expo-notifications` cannot obtain a push token.
 */
const EAS_PROJECT_ID = '285e8ad2-57bb-47e7-85f4-331d05616208';

const googleServicesFile = process.env.GOOGLE_SERVICES_JSON ?? './google-services.json';

const config: ExpoConfig = {
  name: 'Pennywise',
  slug: 'pennywise-android',
  version: '0.3.1',
  orientation: 'portrait',
  scheme: 'dev.pennywise.cloud',
  userInterfaceStyle: 'automatic',
  assetBundlePatterns: ['**/*'],
  // OTA updates (EAS Update). A JS update only reaches builds with the same
  // runtime version, i.e. the same `version`. Bump `version` with any change
  // that touches native code (a native module, plugin or native config) and
  // ship a new APK. Not the fingerprint policy: google-services.json lives at a
  // different path on EAS, so local and EAS fingerprints never match and the
  // build fails.
  runtimeVersion: { policy: 'appVersion' },
  updates: {
    url: `https://u.expo.dev/${EAS_PROJECT_ID}`,
    // updates install only from Settings → App → Check for updates
    checkAutomatically: 'NEVER'
  },
  icon: './assets/icon.png',
  ios: {
    supportsTablet: false
  },
  android: {
    package: 'dev.pennywise.cloud',
    googleServicesFile,
    adaptiveIcon: {
      // The whole icon (docs/logo/pennywise-icon.svg) as a full-bleed square:
      // sky over water, with the sun and lines inside the 66dp safe zone, so
      // every launcher mask only trims sky and water. The background is the
      // water's colour and never shows.
      foregroundImage: './assets/adaptive-icon.png',
      backgroundColor: '#0D1A26'
    },
    permissions: [
      'android.permission.ACCESS_COARSE_LOCATION',
      'android.permission.ACCESS_FINE_LOCATION',
      'android.permission.CAMERA',
      'android.permission.RECEIVE_BOOT_COMPLETED',
      'android.permission.POST_NOTIFICATIONS',
      // modules/sms-receiver forwards bank SMS to the API; READ_SMS is only for
      // the inbox import in Settings
      'android.permission.RECEIVE_SMS',
      'android.permission.READ_SMS'
    ]
  },
  plugins: [
    // taps on home-screen widgets open links
    './plugins/withLinkIntent',
    [
      // The native launch screen: the icon's opening frame (the tile before the
      // sun and lines) on its background. The JS BootSplash
      // (src/components/BootSplash.tsx) draws the same tile at the same size
      // and plays the icon's loop from there, so keep colour, image and width
      // in step.
      'expo-splash-screen',
      {
        backgroundColor: '#0B0B10',
        image: './assets/splash-icon.png',
        imageWidth: 112
      }
    ],
    [
      'expo-location',
      {
        locationWhenInUsePermission:
          'Pennywise attaches your current location to new transactions so you can remember where they happened.'
      }
    ],
    [
      'expo-notifications',
      {
        // Android renders the small icon as a flat silhouette from the alpha
        // channel only, so this asset is white-on-transparent; anything with
        // colour would come out as a solid blob.
        icon: './assets/notification-icon.png',
        color: '#3176AA'
      }
    ],
    [
      'expo-image-picker',
      {
        cameraPermission: 'Pennywise uses the camera to photograph receipts for your transactions.'
      }
    ],
    'expo-document-picker',
    'react-native-document-scanner-plugin',
    [
      'react-native-android-widget',
      {
        // Widget `name` must match the switch in
        // src/features/widgets/widgetTaskHandler.tsx.
        //
        // updatePeriodMillis is Android's 30-minute floor throughout, treated as
        // a fallback: freshness is meant to come from requestWidgetUpdate when
        // the app knows something changed.
        widgets: [
          {
            name: 'Pressure',
            label: 'Pennywise watch',
            description: 'Categories running hot or already overspent, ranked by urgency.',
            minWidth: '250dp',
            minHeight: '150dp',
            targetCellWidth: 4,
            targetCellHeight: 3,
            resizeMode: 'horizontal|vertical',
            updatePeriodMillis: 1800000
          },
          {
            name: 'Budget',
            label: 'Pennywise budget',
            description: 'Ready to assign this month, with assigned, spent and available.',
            minWidth: '180dp',
            minHeight: '110dp',
            targetCellWidth: 3,
            targetCellHeight: 2,
            resizeMode: 'horizontal|vertical',
            updatePeriodMillis: 1800000
          },
          {
            name: 'Accounts',
            label: 'Pennywise net worth',
            description: 'Total balance across open accounts, split into cash and debt.',
            minWidth: '180dp',
            minHeight: '110dp',
            targetCellWidth: 3,
            targetCellHeight: 2,
            resizeMode: 'horizontal|vertical',
            updatePeriodMillis: 1800000
          },
          {
            name: 'Recent',
            label: 'Pennywise recent transactions',
            description: 'The latest transactions, scrollable when the widget is made taller.',
            minWidth: '250dp',
            minHeight: '150dp',
            targetCellWidth: 4,
            targetCellHeight: 3,
            resizeMode: 'horizontal|vertical',
            updatePeriodMillis: 1800000
          },
          {
            name: 'Bills',
            label: 'Pennywise upcoming bills',
            description: 'What still has to be paid, soonest first. Tap to open your bills.',
            minWidth: '250dp',
            minHeight: '150dp',
            targetCellWidth: 4,
            targetCellHeight: 3,
            resizeMode: 'horizontal|vertical',
            updatePeriodMillis: 1800000
          },
          // These two show nothing that changes, so they have no update period.
          {
            name: 'ScanBill',
            label: 'Pennywise scan bill',
            description: 'Opens the camera to scan a bill.',
            minWidth: '110dp',
            minHeight: '40dp',
            targetCellWidth: 2,
            targetCellHeight: 1,
            resizeMode: 'horizontal|vertical'
          },
          {
            name: 'QuickAdd',
            label: 'Pennywise quick add',
            description: 'Opens a new transaction, for cash and anything not imported.',
            minWidth: '110dp',
            minHeight: '40dp',
            targetCellWidth: 2,
            targetCellHeight: 1,
            resizeMode: 'horizontal|vertical'
          }
        ]
      }
    ]
  ],
  extra: {
    apiUrl: process.env.EXPO_PUBLIC_API_URL,
    ingestUrl: process.env.EXPO_PUBLIC_INGEST_URL,
    googleClientId: process.env.EXPO_PUBLIC_GOOGLE_CLIENT_ID,
    androidGoogleClientId: process.env.EXPO_PUBLIC_ANDROID_GOOGLE_CLIENT_ID,
    router: {
      root: 'app'
    },
    // Read by src/features/notifications/push.ts to request an Expo push token.
    eas: {
      projectId: EAS_PROJECT_ID
    }
  }
};

export default config;
