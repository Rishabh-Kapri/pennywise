// Releases dev to the preview channel. Run by .github/workflows/android.yml.
//
//   this version has no APK yet        -> build one
//   native code matches its APK        -> publish an OTA update
//   native code changed, same version  -> stop: an update would reach APKs
//                                         that lack the native code it needs
//
// It then gives the API the APK's link, for the app's "New APK available". The
// repo and its Actions logs are public and the link isn't: never print it.
//
// --dry-run prints the decision without publishing, building or storing.
import { execFileSync } from 'node:child_process';
import { appendFileSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { apkLink, latestBuild, nativeChanges } from './previewPlan.mjs';

const root = path.resolve(import.meta.dirname, '..');
const dryRun = process.argv.includes('--dry-run');
const { EXPO_TOKEN: _expo, RAILWAY_TOKEN: _railway, GH_TOKEN: _gh, ...withoutTokens } = process.env;
const minute = () => new Promise((resolve) => setTimeout(resolve, Number(process.env.POLL_MS ?? 60_000)));

function run(command, args, options = {}) {
  try {
    return execFileSync(command, args, {
      cwd: root, encoding: 'utf8', stdio: [options.input === undefined ? 'ignore' : 'pipe', 'pipe', 'inherit'], maxBuffer: 1 << 28, ...options,
    });
  } catch (error) {
    // Node would print the original with its captured output, which can hold secrets.
    throw new Error(`${command} ${args.slice(0, 3).join(' ')} failed (${error.status ?? error.code})`);
  }
}
const easJson = (...args) => JSON.parse(run('npx', ['--yes', 'eas-cli@28.5.0', ...args, '--json']));
const eas = (...args) => easJson(...args, '--non-interactive');

function report(text) {
  console.log(text);
  if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, `${text}\n`);
}

const fingerprint = (project) =>
  JSON.parse(run('node', [path.join(import.meta.dirname, 'fingerprint.mjs'), project], { cwd: project, env: withoutTokens }));

function changesSince(commit) {
  const dir = mkdtempSync(path.join(tmpdir(), 'preview-apk-'));
  try {
    run('git', ['worktree', 'add', '--detach', dir, commit]);
    const project = path.join(dir, 'android-frontend');
    // This runs install scripts, which have no business with the tokens.
    run('npm', ['ci', '--no-audit', '--no-fund'], { cwd: project, env: withoutTokens });
    return nativeChanges(fingerprint(project), fingerprint(root));
  } finally {
    run('git', ['worktree', 'remove', '--force', dir]);
    rmSync(dir, { recursive: true, force: true });
  }
}

/** Hands the API the APK's link, unless it already has it, and redeploys the API to read it. */
async function storeLink(build) {
  if (dryRun) return;
  const service = [
    '--project', process.env.RAILWAY_PROJECT_ID,
    '--environment', process.env.RAILWAY_DEV_ENVIRONMENT_ID,
    '--service', process.env.RAILWAY_SERVICE_ID,
  ];
  const link = apkLink(build);
  if (JSON.parse(run('railway', ['variable', 'list', '--json', ...service])).ANDROID_APK === link) return;
  // A backend deploy still on its way from the same push could finish after
  // the one started below and put older code back.
  const deploying = () =>
    JSON.parse(run('gh', ['run', 'list', '--workflow', 'workflow.yml', '--branch', 'dev', '--limit', '5', '--json', 'status'])).some(
      (r) => r.status !== 'completed'
    );
  while (deploying()) {
    console.log('Waiting for the backend deploy to finish.');
    await minute();
  }
  // Without --skip-deploys Railway builds the service from Git, which always
  // fails: the Dockerfile needs vendor/, and only the workflow creates it.
  run('railway', ['variable', 'set', 'ANDROID_APK', '--stdin', '--skip-deploys', ...service], { input: link });
  run('gh', ['workflow', 'run', 'workflow.yml', '--ref', 'dev', '-f', 'service=go-pennywise-api']);
  report(`Once the API's redeploy finishes, the app offers the ${build.appVersion} APK to older versions (link valid until ${build.expirationDate.slice(0, 10)}).`);
}

const { version } = JSON.parse(run('npx', ['expo', 'config', '--json', '--type', 'public']));
const lookUp = () =>
  latestBuild(eas('build:list', '--platform', 'android', '--build-profile', 'preview', '--app-version', version, '--limit', '20'));

let apk = lookUp();
// An update published while its APK is still building counts as older than the
// APK and is never offered, so let a build finish first.
while (apk.state === 'building') {
  console.log(`An APK for ${version} is still building.`);
  await minute();
  apk = lookUp();
}

if (apk.state === 'none') {
  report(`### New APK: ${version}\nNo preview APK has this version yet, so one is being built.`);
  if (!dryRun) {
    // Not waiting in the CLI: when it does, it prints the APK's link.
    const [{ id }] = eas('build', '--platform', 'android', '--profile', 'preview', '--no-wait');
    let build;
    do {
      await minute();
      build = easJson('build:view', id); // it has no --non-interactive
    } while (!['FINISHED', 'ERRORED', 'CANCELED'].includes(build.status));
    if (build.status !== 'FINISHED') throw new Error(`The build ended as ${build.status}. See it on expo.dev: ${id}`);
    report('Built. Older APKs get no more updates: install this one from Settings → App, or from the build page on expo.dev.');
    await storeLink(build);
  }
} else {
  const changed = changesSince(apk.commit);
  if (changed.length) {
    report(
      `### Not released: native code changed\nThe ${version} APK was built from ${apk.commit.slice(0, 8)}. Since then these changed:\n` +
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
    await storeLink(apk.build);
  }
}
