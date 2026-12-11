const { getDefaultConfig } = require('expo/metro-config');

const config = getDefaultConfig(__dirname);
const defaults = config.transformer.getTransformOptions;

// Run a module when something first uses it instead of when the app starts, so
// a launch only pays for the screens it shows. Module-scope side effects that
// must happen at start belong in index.js or App.tsx, called or required there.
config.transformer.getTransformOptions = async (...args) => {
  const options = await defaults(...args);
  return { ...options, transform: { ...options.transform, inlineRequires: true } };
};

module.exports = config;
