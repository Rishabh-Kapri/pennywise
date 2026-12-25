const { withMainActivity } = require('expo/config-plugins');

const CLASS_START = /class MainActivity : ReactActivity\(\) \{\n/;
const ON_NEW_INTENT = `  // Added by plugins/withLinkIntent.js. When Android brings back an app it had
  // killed, Expo drops a link that arrives before the app has loaded. Keeping it
  // as the activity's intent lets Linking.getInitialURL() find it.
  override fun onNewIntent(intent: android.content.Intent) {
    if (intent.action == android.content.Intent.ACTION_VIEW) setIntent(intent)
    super.onNewIntent(intent)
  }

`;

module.exports = (config) =>
  withMainActivity(config, (mod) => {
    const source = mod.modResults.contents;
    if (source.includes('withLinkIntent.js')) return mod;
    if (!CLASS_START.test(source) || source.includes('onNewIntent')) {
      throw new Error('withLinkIntent: MainActivity changed; update plugins/withLinkIntent.js');
    }
    mod.modResults.contents = source.replace(CLASS_START, (start) => start + ON_NEW_INTENT);
    return mod;
  });
