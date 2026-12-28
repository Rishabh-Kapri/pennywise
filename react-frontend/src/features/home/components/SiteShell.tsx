import { useState, type ReactNode } from 'react';
import { List, X } from '@phosphor-icons/react';
import { Link, NavLink } from 'react-router-dom';
import { useTheme } from '@/components/theme/ThemeContext';
import { ThemeToggle } from '@/components/theme/ThemeToggle';
import { FEATURES } from '../features';
import { Brand } from './Brand';
import { Horizon } from './Horizon';
import { usePageTitle } from './usePageTitle';
import site from './Site.module.css';
import styles from './SiteShell.module.css';

export const GITHUB = 'https://github.com/Rishabh-Kapri/pennywise';

const featureLinks = FEATURES.map(({ id, name }) => (
  <NavLink key={id} to={`/features/${id}`}>
    {name}
  </NavLink>
));

/** What every public page shares: the header, the last call (unless `closing` is false) and the footer. Give it a key per page, so each opens at the top. */
export function SiteShell({ title, closing = true, children }: { title?: string; closing?: boolean; children: ReactNode }) {
  const { theme } = useTheme();
  const [menuOpen, setMenuOpen] = useState(false);
  usePageTitle(title);

  return (
    <div className={site.page} data-home-theme={theme}>
      <a href="#main-content" className={styles.skipLink}>
        Skip to content
      </a>
      <header className={styles.header} data-open={menuOpen || undefined} onKeyDown={(e) => e.key === 'Escape' && setMenuOpen(false)}>
        <div className={styles.bar}>
          <Brand />
          <nav className={styles.navigation} aria-label="Features">
            {featureLinks}
          </nav>
          <div className={styles.account}>
            <ThemeToggle />
            <Link to="/login" className={styles.login}>
              Log in
            </Link>
            <Link to="/signup" className={site.button} data-size="small">
              Sign up
            </Link>
            <button
              type="button"
              className={styles.menuButton}
              aria-label={menuOpen ? 'Close menu' : 'Open menu'}
              aria-expanded={menuOpen}
              aria-controls="site-menu"
              onClick={() => setMenuOpen(!menuOpen)}
            >
              {menuOpen ? <X size={22} /> : <List size={22} />}
            </button>
          </div>
        </div>
        {menuOpen && (
          <nav id="site-menu" className={styles.menu} aria-label="Features">
            {featureLinks}
            <Link to="/login">Log in</Link>
          </nav>
        )}
      </header>

      <main id="main-content" tabIndex={-1}>
        {children}
        {closing && (
          <section className={styles.closing} aria-labelledby="closing-title">
            <h2 id="closing-title">Good with money starts with a little clarity.</h2>
            <div className={site.actions}>
              <Link to="/signup" className={site.button}>
                Start budgeting
              </Link>
              <Link to="/login" className={site.button} data-variant="quiet">
                Log in
              </Link>
            </div>
            <Horizon />
          </section>
        )}
      </main>

      <footer className={styles.footer}>
        <div>
          <Brand />
          <nav aria-label="Features, footer">
            <h2>Features</h2>
            {featureLinks}
          </nav>
          <nav aria-label="Project">
            <h2>Project</h2>
            <a href={GITHUB} target="_blank" rel="noreferrer">
              GitHub
            </a>
          </nav>
          <nav aria-label="Legal">
            <h2>Legal</h2>
            <Link to="/terms">Terms</Link>
            <Link to="/privacy">Privacy policy</Link>
          </nav>
        </div>
      </footer>
    </div>
  );
}
