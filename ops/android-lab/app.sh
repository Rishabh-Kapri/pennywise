#!/bin/bash
# Puts the JavaScript in /data/app.tgz (android-frontend, as sent) into the APK and installs it.
set -euo pipefail
mkdir -p /data/app; cd /data/app
find . -mindepth 1 -maxdepth 1 ! -name node_modules -exec rm -rf {} +
tar xzf /data/app.tgz; sum=$(md5sum package-lock.json | cut -d' ' -f1)
[ "$(cat /data/app-lock 2>/dev/null)" = "$sum" ] || { npm ci --no-audit --no-fund --silent; echo "$sum" > /data/app-lock; }
entry=index.js; [ "${1:-demo}" = plain ] || { cp /lab/entry.js zz_lab.js; entry=zz_lab.js; }
if [ ! -d /data/apk ]; then
  [ -s /data/base.apk ] || { echo "no APK yet: lab apk <file>"; exit 1; }
  java -jar /opt/apktool.jar d -s -f -o /data/apk /data/base.apk >/dev/null
  # Plain HTTP to the demo API, and no over-the-air update in place of this code.
  grep -q usesCleartextTraffic /data/apk/AndroidManifest.xml || sed -i 's/<application /<application android:usesCleartextTraffic="true" /' /data/apk/AndroidManifest.xml
  sed -i 's/\(expo.modules.updates.ENABLED" android:value=\)"true"/\1"false"/' /data/apk/AndroidManifest.xml
fi
EXPO_NO_DOTENV=1 EXPO_PUBLIC_API_URL=http://10.0.2.2:5151/api NODE_ENV=production npx expo export:embed --platform android --dev false --minify false \
  --entry-file $entry --bundle-output /tmp/app.js --assets-dest /tmp/res > /data/app.log 2>&1 || { tail -20 /data/app.log; exit 1; }
node_modules/react-native/sdks/hermesc/linux64-bin/hermesc -emit-binary -O -w -out /data/apk/assets/index.android.bundle /tmp/app.js
cd /tmp; java -jar /opt/apktool.jar b /data/apk -o un.apk >/dev/null
[ -f /data/k.jks ] || keytool -genkeypair -keystore /data/k.jks -storepass android -keypass android -alias k -keyalg RSA -validity 9999 -dname CN=lab 2>/dev/null
zipalign -f -p 4 un.apk al.apk; apksigner sign --ks /data/k.jks --ks-pass pass:android al.apk 2>/dev/null
adb connect 127.0.0.1:5555 >/dev/null; adb install -r -g al.apk | tail -1; rm -f un.apk al.apk
adb shell am force-stop dev.pennywise.cloud; adb shell am start -W -n dev.pennywise.cloud/.MainActivity | grep -E 'Status|TotalTime'
