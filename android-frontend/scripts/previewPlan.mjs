/**
 * What a push to dev should release, given this app version's preview builds
 * (newest first, as EAS lists them).
 */
export function latestBuild(builds) {
  if (builds.some((b) => ['NEW', 'IN_QUEUE', 'IN_PROGRESS'].includes(b.status))) return { state: 'building' };
  const build = builds.find((b) => b.status === 'FINISHED');
  return build ? { state: 'built', commit: build.gitCommitHash } : { state: 'none' };
}

/** Names of the native inputs (modules, plugins, config, native assets) that differ. */
export function nativeChanges(before, after) {
  const hashes = ({ sources }) => new Map(sources.map((s) => [s.name, s.hash]));
  const [a, b] = [hashes(before), hashes(after)];
  return [...new Set([...a.keys(), ...b.keys()])].filter((key) => a.get(key) !== b.get(key)).sort();
}
