// Prints the hash of everything that ends up in the native Android app; JS
// isn't part of it. Usage: node fingerprint.mjs <project dir>
//
// Uses the project's own copy of the tool. Files the tool itself has loaded are
// left out of what the config plugins load, so one copy run on two checkouts
// reports differences that aren't there.
import { createRequire } from 'node:module';
import path from 'node:path';

const project = path.resolve(process.argv[2]);
const { createFingerprintAsync, SourceSkips } = createRequire(path.join(project, 'package.json'))('@expo/fingerprint');

const { sources } = await createFingerprintAsync(project, {
  platforms: ['android'],
  // None of these reach native code. `extra` also depends on the environment.
  sourceSkips:
    SourceSkips.PackageJsonScriptsAll |
    SourceSkips.GitIgnore |
    SourceSkips.ExpoConfigVersions |
    SourceSkips.ExpoConfigExtraSection,
});
console.log(JSON.stringify({ sources: sources.map((s) => ({ name: s.id ?? s.filePath, hash: s.hash })) }));
