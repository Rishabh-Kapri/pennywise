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

startApp();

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
