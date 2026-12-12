import { lazy, StrictMode, Suspense, type ComponentType } from 'react';
import { createRoot } from 'react-dom/client';
import './styles/index.css';
import './styles/theme.css';
import { ThemeProvider } from './components/theme/ThemeProvider';
import App from './app/App';
import { AppLoader } from './components/common/AppLoader/AppLoader';
import { startApp } from './app/startup';

// Not on the path to the first paint; toasts raised before it loads wait in its queue.
const ToastHost = lazy<ComponentType>(() =>
  import('./components/common/ToastHost/ToastHost').catch(() => ({ default: () => null })),
);

const render = () =>
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <ThemeProvider>
        <Suspense fallback={null}>
          <ToastHost />
        </Suspense>
        <Suspense fallback={<AppLoader fullScreen />}>
          <App />
        </Suspense>
      </ThemeProvider>
    </StrictMode>,
  );

/** How long to hold the first render for the page's code, so it isn't preceded by a loading screen. */
const PAGE_WAIT_MS = 300;

// Opens the next visit without waiting for the server (public/sw.js).
if ('serviceWorker' in navigator) {
  if (import.meta.env.PROD) {
    window.addEventListener('load', () => void navigator.serviceWorker.register('/sw.js').catch(() => undefined));
  } else {
    // A build opened on this port earlier would answer for the dev server.
    void navigator.serviceWorker.getRegistrations().then((all) => all.forEach((worker) => void worker.unregister()));
  }
}

void Promise.race([startApp(), new Promise((resolve) => setTimeout(resolve, PAGE_WAIT_MS))]).then(render);
