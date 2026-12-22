// Releases dev to the preview channel. Run by .github/workflows/android.yml.
//
//   this version has no APK yet        -> build one
//   native code matches its APK        -> publish an OTA update
//   native code changed, same version  -> stop: an update would reach APKs
//                                         that lack the native code it needs
//
// --dry-run prints the decision without publishing or building.
import { execFileSync } from 'node:child_process';
import { appendFileSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { latestBuild, nativeChanges } from './previewPlan.mjs';

const root = path.resolve(import.meta.dirname, '..');
const dryRun = process.argv.includes('--dry-run');
const { EXPO_TOKEN: _token, ...withoutToken } = process.env;

const run = (command, args, options = {}) =>
  execFileSync(command, args, { cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'], maxBuffer: 1 << 28, ...options });
const eas = (...args) => JSON.parse(run('npx', ['--yes', 'eas-cli@28.5.0', ...args, '--json', '--non-interactive']));

function report(text) {
  console.log(text);
  if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, `${text}\n`);
}

const fingerprint = (project) =>
  JSON.parse(run('node', [path.join(import.meta.dirname, 'fingerprint.mjs'), project], { cwd: project, env: withoutToken }));

function changesSince(commit) {
  const dir = mkdtempSync(path.join(tmpdir(), 'preview-apk-'));
  try {
    run('git', ['worktree', 'add', '--detach', dir, commit]);
    const project = path.join(dir, 'android-frontend');
    // This runs install scripts, which have no business with the Expo token.
    run('npm', ['ci', '--no-audit', '--no-fund'], { cwd: project, env: withoutToken });
    return nativeChanges(fingerprint(project), fingerprint(root));
  } finally {
    run('git', ['worktree', 'remove', '--force', dir]);
    rmSync(dir, { recursive: true, force: true });
  }
}

const { version } = JSON.parse(run('npx', ['expo', 'config', '--json', '--type', 'public']));
const lookUp = () =>
  latestBuild(eas('build:list', '--platform', 'android', '--build-profile', 'preview', '--app-version', version, '--limit', '20'));

let build = lookUp();
// An update published while its APK is still building counts as older than the
// APK and is never offered, so let a build finish first.
while (build.state === 'building') {
  console.log(`An APK for ${version} is still building; checking again in a minute.`);
  await new Promise((resolve) => setTimeout(resolve, 60_000));
  build = lookUp();
}

if (build.state === 'none') {
  report(`### New APK: ${version}\nNo preview APK has this version yet, so one is being built.`);
  if (!dryRun) {
    const [made] = eas('build', '--platform', 'android', '--profile', 'preview');
    report(`Install it from ${made.artifacts?.applicationArchiveUrl ?? made.artifacts?.buildUrl}. Older APKs won't get updates from here on.`);
  }
} else {
  const changed = changesSince(build.commit);
  if (changed.length) {
    report(
      `### Not released: native code changed\nThe ${version} APK was built from ${build.commit.slice(0, 8)}. Since then these changed:\n` +
        changed.map((name) => `- \`${name}\``).join('\n') +
        "\n\nRaise `version` in `android-frontend/app.config.ts` and push. That builds a new APK."
    );
    process.exitCode = 1;
  } else {
    const message = run('git', ['log', '-1', '--format=%s (%h)']).trim();
    report(`### OTA update for ${version}\n${message}`);
    if (!dryRun) {
      const [update] = eas('update', '--channel', 'preview', '--environment', 'preview', '--platform', 'android', '--message', message);
      report(`Published update group \`${update.group}\`. Get it from Settings → App → Check for updates.`);
    }
  }
}
