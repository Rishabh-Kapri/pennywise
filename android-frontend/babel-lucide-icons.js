const fs = require('fs');
const path = require('path');

const PACKAGE = 'lucide-react-native';

/** Export name → icon file, read from the package's own index. */
function readIconFiles() {
  const index = path.join(path.dirname(require.resolve(`${PACKAGE}/package.json`)), 'dist/esm/lucide-react-native.js');
  const files = new Map();
  for (const [, names, file] of fs.readFileSync(index, 'utf8').matchAll(/export \{([^}]+)\} from '\.\/icons\/([\w-]+)\.js'/g)) {
    for (const [, name] of names.matchAll(/default as (\w+)/g)) files.set(name, file);
  }
  if (files.size === 0) throw new Error(`${PACKAGE}: no icons found in ${index}; its layout changed`);
  return files;
}

/**
 * Points `import { House } from 'lucide-react-native'` at that icon's own file.
 * Metro doesn't tree-shake, so importing from the index bundles and runs every
 * one of its 1,600+ icons at launch.
 */
module.exports = function lucideIcons({ types: t }) {
  const iconFiles = readIconFiles();
  return {
    name: 'lucide-icons',
    visitor: {
      Program: {
        enter(program) {
          for (const statement of program.get('body')) {
            if (!statement.isImportDeclaration() || statement.node.source.value !== PACKAGE) continue;
            if (statement.node.importKind === 'type') continue;
            const icons = [];
            const rest = [];
            for (const specifier of statement.node.specifiers) {
              const file =
                t.isImportSpecifier(specifier) && specifier.importKind !== 'type'
                  ? iconFiles.get(specifier.imported.name)
                  : undefined;
              if (file) {
                icons.push(
                  t.importDeclaration(
                    [t.importDefaultSpecifier(specifier.local)],
                    t.stringLiteral(`${PACKAGE}/dist/esm/icons/${file}.js`)
                  )
                );
              } else {
                rest.push(specifier); // types, dropped later by the TypeScript preset
              }
            }
            if (icons.length === 0) continue;
            if (rest.length > 0) icons.push(t.importDeclaration(rest, t.stringLiteral(PACKAGE)));
            statement.replaceWithMultiple(icons);
          }
          program.scope.crawl();
        }
      }
    }
  };
};
