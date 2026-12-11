module.exports = function (api) {
  api.cache(true);
  return {
    presets: ['babel-preset-expo'],
    plugins: ['./babel-lucide-icons', 'react-native-reanimated/plugin']
  };
};
