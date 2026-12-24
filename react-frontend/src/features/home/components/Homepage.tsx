import { Link } from 'react-router-dom';
import { FeatureCards } from './FeatureCards';
import { HeroScene } from './HeroScene';
import { AliasFigure, ReflectionFigure, StackFigure } from './HomeFigures';
import { GITHUB, SiteShell } from './SiteShell';
import styles from './Site.module.css';

export default function Homepage() {
  return (
    <SiteShell>
      <section className={styles.hero} aria-labelledby="hero-title">
        <HeroScene />
        <h1 id="hero-title">
          Your money. <br className={styles.phoneBreak} />
          Less noise. <br />
          More clarity.
        </h1>
        <div className={styles.heroRow}>
          <p>Pennywise turns your bank’s emails into a budget that stays current, and gives you an assistant that knows it.</p>
          <div className={styles.actions}>
            <Link to="/signup" className={styles.button}>
              Start budgeting
            </Link>
            <a href={GITHUB} target="_blank" rel="noreferrer" className={styles.button} data-variant="quiet">
              Source on GitHub
            </a>
          </div>
        </div>
      </section>

      <section className={styles.section} aria-labelledby="why-title">
        <h2 id="why-title" className={styles.heading}>
          A budget only helps while it’s up to date. <span>So Pennywise does the updating, and leaves the deciding to you.</span>
        </h2>
        <div className={styles.figures}>
          <div>
            <ReflectionFigure />
            <h3>Fed by email</h3>
            <p>Your bank already writes to you about every payment. That’s all Pennywise needs, so it never asks for a bank login.</p>
          </div>
          <div>
            <StackFigure />
            <h3>Yours to run</h3>
            <p>Read the code, then host the whole thing yourself with Docker Compose.</p>
          </div>
          <div>
            <AliasFigure />
            <h3>Careful with AI</h3>
            <p>Account and card numbers are swapped for stand-ins before any model sees a message.</p>
          </div>
        </div>
      </section>

      <section className={styles.section} aria-labelledby="features-title">
        <h2 id="features-title" className={styles.heading}>
          It keeps up, so you don’t have to. <span>Five things it takes care of.</span>
        </h2>
        <FeatureCards />
      </section>
    </SiteShell>
  );
}
