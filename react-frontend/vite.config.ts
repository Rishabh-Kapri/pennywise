import { defineConfig, type Plugin } from 'vite';
import react from '@vitejs/plugin-react';
import { readFileSync } from 'fs';
import path from 'path';
import { build as esbuild } from 'esbuild';
import type { GetManualChunk } from 'rollup';
import tailwindcss from '@tailwindcss/vite';

/** Opens the connection to the API while the JavaScript is still downloading. */
function preconnectApi(): Plugin {
  let apiUrl = '';
  return {
    name: 'preconnect-api',
    configResolved: (config) => {
      apiUrl = config.env.VITE_API_URL ?? '';
    },
    transformIndexHtml: () =>
      URL.canParse(apiUrl)
        ? [{ tag: 'link', attrs: { rel: 'preconnect', href: new URL(apiUrl).origin, crossorigin: 'use-credentials' } }]
        : [],
  };
}

/** Each page's component, under `src/`. Mirrors `src/app/pages.ts`. */
const PAGES: Record<string, string> = {
  layout: 'components/layout/Layout/Layout.tsx',
  dashboard: 'features/dashboard/components/Dashboard/Dashboard.tsx',
  transactions: 'features/transactions/components/Transaction/Transaction.tsx',
  budget: 'features/budget/components/Budget.tsx',
  accounts: 'features/accounts/components/Accounts.tsx',
  payees: 'features/payees/components/Payees.tsx',
  reports: 'features/reports/components/Reports.tsx',
  plan: 'features/planning/Plan.tsx',
  settings: 'features/settings/components/Settings.tsx',
};

/**
 * Puts what the layout needs, and what three or more pages share, in one
 * `shell` file, next to `core` with what the entry needs. Split by default,
 * each shared icon and widget is its own request, and a page waits for dozens
 * of them.
 */
function groupShared(): GetManualChunk {
  let groups: Map<string, string> | null = null;
  return (moduleId, { getModuleIds, getModuleInfo }) => {
    if (groups) return groups.get(moduleId);
    groups = new Map();
    const ids = [...getModuleIds()];
    const reach = (isRoot: (id: string) => boolean) => {
      const found = new Set<string>();
      const queue = ids.filter(isRoot);
      for (let id = queue.pop(); id !== undefined; id = queue.pop()) {
        if (found.has(id)) continue;
        found.add(id);
        queue.push(...(getModuleInfo(id)?.importedIds ?? []));
      }
      return found;
    };
    const entry = reach((id) => Boolean(getModuleInfo(id)?.isEntry));
    const { layout, ...pages } = Object.fromEntries(
      Object.entries(PAGES).map(([page, source]) => [page, reach((id) => id.endsWith(`/src/${source}`))]),
    );
    // Big libraries stay with the pages that use them.
    const isOwn = (id: string) => id.includes('/src/') || id.includes('/@phosphor-icons/');
    for (const id of ids) {
      if (entry.has(id)) groups.set(id, 'core');
      else if (layout.has(id)) groups.set(id, 'shell');
      else if (isOwn(id) && Object.values(pages).filter((page) => page.has(id)).length > 2) groups.set(id, 'shell');
    }
    return groups.get(moduleId);
  };
}

/**
 * Inlines `src/app/early.ts` into the HTML with each page's file names, so a
 * signed-in visit starts downloading its page and data before the entry script
 * has run. A page missing from `PAGES` only loads later.
 */
function earlyStart(): Plugin {
  let apiUrl = '';
  return {
    name: 'early-start',
    configResolved: (config) => {
      apiUrl = config.env.VITE_API_URL ?? '';
    },
    transformIndexHtml: {
      order: 'post',
      handler: async (_html, { bundle }) => {
        if (!bundle) return [];
        const chunks = Object.values(bundle).filter((file) => file.type === 'chunk');
        const entry = chunks.find((chunk) => chunk.isEntry);
        const filesOf = (source: string) => {
          const root = chunks.find((chunk) => chunk.moduleIds.some((id) => id.endsWith(`/src/${source}`)));
          if (!root) throw new Error(`early-start: no chunk for ${source}`);
          const files = new Set<string>();
          const add = (name: string) => {
            const chunk = chunks.find((file) => file.fileName === name);
            if (!chunk || chunk === entry || files.has(name) || entry?.imports.includes(name)) return;
            files.add(name);
            chunk.viteMetadata?.importedCss.forEach((css) => files.add(css));
            chunk.imports.forEach(add);
          };
          add(root.fileName);
          return [...files];
        };
        const layout = filesOf(PAGES.layout);
        const files = Object.fromEntries(
          Object.entries(PAGES).map(([page, source]) => [
            page,
            page === 'layout' ? layout : filesOf(source).filter((file) => !layout.includes(file)),
          ]),
        );
        const built = await esbuild({
          entryPoints: [path.resolve(__dirname, 'src/app/early.ts')],
          bundle: true,
          write: false,
          minify: true,
          format: 'iife',
          target: 'es2022',
          charset: 'utf8',
          alias: { '@': path.resolve(__dirname, 'src') },
          define: { __PAGE_FILES__: JSON.stringify(files), 'import.meta.env.VITE_API_URL': JSON.stringify(apiUrl) },
        });
        return [
          { tag: 'script', children: built.outputFiles[0].text, injectTo: 'head-prepend' },
          { tag: 'script', children: 'window.__addPageStyles?.()', injectTo: 'body' },
        ];
      },
    },
  };
}

const ICONS = '@phosphor-icons/react';

/**
 * Points `import { House } from '@phosphor-icons/react'` at that icon's own
 * file, so a build reads the icons in use instead of all 1,500 and
 * `groupShared` can tell which page needs which. Also drops the two weights
 * nothing uses: each icon carries all six, and they're built when it loads.
 */
function trimIcons(): Plugin {
  const UNUSED_WEIGHTS = /\[\s*"(?:thin|light)",\s*[\s\S]*?\n {2}\](?:,(?=\s*\[)|(?=\s*\]))/g;
  const IMPORT = /import\s*\{([^}]*)\}\s*from\s*["']@phosphor-icons\/react["'];?/g;
  const files = new Map<string, string>();
  return {
    name: 'trim-icons',
    apply: 'build',
    buildStart: () => {
      const index = readFileSync(path.resolve(__dirname, `node_modules/${ICONS}/dist/index.es.js`), 'utf8');
      for (const [, names, file] of index.matchAll(/import \{([^}]*)\} from "\.\/csr\/(\w+)\.es\.js"/g)) {
        for (const [, name] of names.matchAll(/(\w+) as [\w$]+/g)) files.set(name, file);
      }
    },
    transform: (code, id) => {
      if (id.includes(`/${ICONS}/dist/defs/`)) return { code: code.replace(UNUSED_WEIGHTS, ''), map: null };
      if (!id.includes('/src/') || !code.includes(ICONS)) return undefined;
      const trimmed = code.replace(IMPORT, (statement: string, names: string) => {
        const imports = names.split(',').flatMap((name) => (name.trim() ? [name.trim()] : []));
        // Anything that isn't an icon stays with the package's index.
        if (!imports.every((name) => files.has(name.split(' as ')[0]))) return statement;
        return imports.map((name) => `import { ${name} } from "${ICONS}/dist/csr/${files.get(name.split(' as ')[0])}";`).join(' ');
      });
      return { code: trimmed, map: null };
    },
  };
}

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss(), preconnectApi(), earlyStart(), trimIcons()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  build: {
    rollupOptions: {
      output: {
        manualChunks: groupShared(),
      },
    },
  },
  server: {
    // Use one loopback address so localhost cannot reach a different IPv4
    // server while Vite is listening only on IPv6. Compose overrides --host.
    host: '127.0.0.1',
    port: 5173,
    strictPort: true,
    proxy: process.env.DEV_API_PROXY ? {
      // The live budget feed is outside /api. Preserve Host for the API's
      // same-origin WebSocket check on dynamically allocated demo ports.
      "/ws": { target: process.env.DEV_API_PROXY, ws: true },
      "/api": {
        target: process.env.DEV_API_PROXY, changeOrigin: true, ws: true,
        // Browser requests are same-origin here; the private API sees the proxy.
        // This also supports dynamically allocated worktree ports.
        configure: (proxy) => {
          proxy.on('proxyReq', (request) => request.removeHeader('origin'));
        },
      },
    } : undefined,
    headers: {
      'Cross-Origin-Opener-Policy': 'same-origin-allow-popups',
      'Cross-Origin-Embedder-Policy': 'unsafe-none',
    },
  },
});
