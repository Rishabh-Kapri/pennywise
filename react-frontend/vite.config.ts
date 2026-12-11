import { defineConfig, type Plugin } from 'vite';
import react from '@vitejs/plugin-react';
import path from 'path';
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

/**
 * Has the HTML itself start a signed-in visit's page. The page is otherwise
 * only requested once the entry script has downloaded and run. Mirrors
 * `preloadCurrentPage` in `src/app/pages.ts`: a file missed here only loads later.
 */
function preloadPages(): Plugin {
  const PAGES: Record<string, string> = {
    layout: 'components/layout/Layout/Layout.tsx',
    dashboard: 'features/dashboard/components/Dashboard/Dashboard.tsx',
    transactions: 'features/transactions/components/Transaction/Transaction.tsx',
    budget: 'features/budget/components/Budget.tsx',
    accounts: 'features/accounts/components/Accounts.tsx',
    payees: 'features/payees/components/Payees.tsx',
    reports: 'features/reports/components/Reports.tsx',
    settings: 'features/settings/components/Settings.tsx',
  };
  return {
    name: 'preload-pages',
    transformIndexHtml: {
      order: 'post',
      handler: (_html, { bundle }) => {
        if (!bundle) return [];
        const chunks = Object.values(bundle).filter((file) => file.type === 'chunk');
        const entry = chunks.find((chunk) => chunk.isEntry);
        const filesOf = (source: string) => {
          const root = chunks.find((chunk) => chunk.moduleIds.some((id) => id.endsWith(`/src/${source}`)));
          if (!root) throw new Error(`preload-pages: no chunk for ${source}`);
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
          Object.entries(PAGES)
            .filter(([page]) => page !== 'layout')
            .map(([page, source]) => [page, filesOf(source).filter((file) => !layout.includes(file))]),
        );
        const script = `(function(){try{if(!localStorage.getItem('pennywise_auth'))return;var l=${JSON.stringify(layout)},p=${JSON.stringify(files)};l.concat(p[location.pathname.split('/')[1]]||p.dashboard).forEach(function(f){var e=document.createElement('link'),c=/\\.css$/.test(f);e.rel=c?'preload':'modulepreload';if(c)e.as='style';e.href='/'+f;document.head.appendChild(e)})}catch(e){}})()`;
        return [{ tag: 'script', children: script, injectTo: 'head' }];
      },
    },
  };
}

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss(), preconnectApi(), preloadPages()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  build: {
    rollupOptions: {
      output: {
        // Without this every icon shared by two pages becomes its own request,
        // which costs a repeat visit more than loading them together does.
        manualChunks: (id) => (id.includes('@phosphor-icons/react') ? 'icons' : undefined),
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
