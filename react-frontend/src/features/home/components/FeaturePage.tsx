import type { ComponentType } from 'react';
import { ArrowRight } from '@phosphor-icons/react';
import { Link, Navigate, useParams } from 'react-router-dom';
import { FEATURES, type Feature } from '../features';
import { AskDemo } from './AskDemo';
import { CaptureDemo } from './CaptureDemo';
import { CaptureScene, FollowUpScene, PennyScene, PlanningScene, PrivacyScene } from './FeatureScenes';
import { ForecastDemo } from './ForecastDemo';
import { PrivacyDemo } from './PrivacyDemo';
import { SiteShell } from './SiteShell';
import { WatchDemo } from './WatchDemo';
import sections from './PageSections.module.css';
import site from './Site.module.css';
import styles from './FeaturePage.module.css';

const PARTS: Record<Feature['id'], { Scene: ComponentType; Demo: ComponentType }> = {
  capture: { Scene: CaptureScene, Demo: CaptureDemo },
  penny: { Scene: PennyScene, Demo: AskDemo },
  'follow-up': { Scene: FollowUpScene, Demo: WatchDemo },
  planning: { Scene: PlanningScene, Demo: ForecastDemo },
  privacy: { Scene: PrivacyScene, Demo: PrivacyDemo },
};

export default function FeaturePage() {
  const { id } = useParams<{ id: string }>();
  const index = FEATURES.findIndex((f) => f.id === id);
  if (index < 0) return <Navigate to="/" replace />;
  const feature = FEATURES[index];
  const next = FEATURES[(index + 1) % FEATURES.length];
  const { Scene, Demo } = PARTS[feature.id];

  return (
    <SiteShell key={feature.id} title={feature.name}>
      <section className={sections.hero} data-size="feature" aria-labelledby="hero-title">
        <Scene />
        <h1 id="hero-title">{feature.title}</h1>
        <div className={sections.heroRow}>
          <p>{feature.lead}</p>
          <div className={site.actions}>
            <Link to="/signup" className={site.button}>
              Start budgeting
            </Link>
          </div>
        </div>
      </section>

      <section className={sections.section} aria-labelledby="sample-title">
        <h2 id="sample-title" className={sections.heading}>
          {feature.sample[0]} <span>{feature.sample[1]}</span>
        </h2>
        <Demo />
        <div className={sections.points}>
          {feature.points.map(([title, text]) => (
            <div key={title}>
              <h3>{title}</h3>
              <p>{text}</p>
            </div>
          ))}
        </div>
      </section>

      <section className={`${sections.section} ${styles.details}`} aria-labelledby="details-title">
        <h2 id="details-title">In detail</h2>
        <dl>
          {feature.details.map(([title, text]) => (
            <div key={title}>
              <dt>{title}</dt>
              <dd>{text}</dd>
            </div>
          ))}
        </dl>
      </section>

      <Link to={`/features/${next.id}`} className={styles.next}>
        <span>
          <small>Next: {next.name}</small>
          {next.title}
        </span>
        <ArrowRight size={32} aria-hidden />
      </Link>
    </SiteShell>
  );
}
