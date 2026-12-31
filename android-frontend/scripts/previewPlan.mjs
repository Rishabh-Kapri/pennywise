const BUILDING = ['NEW', 'IN_QUEUE', 'IN_PROGRESS'];

/**
 * The APK that updates for this app version must fit, given its preview builds
 * (newest first, as EAS lists them).
 */
export function latestBuild(builds) {
  const pending = builds.find((b) => BUILDING.includes(b.status));
  if (pending) return { state: 'building', id: pending.id };
  const build = builds.find((b) => b.status === 'FINISHED');
  return build ? { state: 'built', commit: build.gitCommitHash, build } : { state: 'none' };
}

/** What the API hands the app (its ANDROID_APK variable). */
export function apkLink(build) {
  return JSON.stringify({
    version: build.appVersion,
    url: build.artifacts.applicationArchiveUrl ?? build.artifacts.buildUrl,
    expiresAt: build.expirationDate,
  });
}

/** Names of the native inputs (modules, plugins, config, native assets) that differ. */
export function nativeChanges(before, after) {
  const hashes = ({ sources }) => new Map(sources.map((s) => [s.name, s.hash]));
  const [a, b] = [hashes(before), hashes(after)];
  return [...new Set([...a.keys(), ...b.keys()])].filter((key) => a.get(key) !== b.get(key)).sort();
}
