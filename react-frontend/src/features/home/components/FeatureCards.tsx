import type { ReactNode } from 'react';
import { ArrowRight } from '@phosphor-icons/react';
import { Link } from 'react-router-dom';
import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import { FEATURES, type Feature } from '../features';
import styles from './FeatureCards.module.css';

/** A glimpse of each feature. Decoration: the card's words say the same. */
const GLIMPSES: Record<Feature['id'], ReactNode> = {
  capture: (
    <div className={styles.stack}>
      <p className={styles.sheet}>
        Dear customer, <mark>INR 842.00</mark> was debited for a payment to <mark>CORNER BISTRO</mark> on <mark>23-12-26</mark>.
      </p>
      <p className={styles.row} data-lit>
        <span>Corner Bistro</span>
        <span>Dining Out</span>
        <b>{formatSignedCurrency(-842)}</b>
      </p>
    </div>
  ),
  penny: (
    <div className={styles.stack}>
      <p className={styles.mine}>Can I afford a weekend trip this month?</p>
      <p className={styles.sheet}>
        <b>Yes, up to {formatCurrency(48000)}.</b> That’s what you’ve set aside in Vacation. Wait until after the 1st to pay, though.
      </p>
    </div>
  ),
  'follow-up': (
    <div className={styles.stack}>
      <p className={styles.row} data-lit>
        <span>Refund from Northwind Store</span>
        <b>{formatSignedCurrency(2499, true)}</b>
      </p>
      <p className={styles.row}>
        <span>Travel Card bill</span>
        <span>28 Dec</span>
      </p>
      <p className={styles.row}>
        <span>Car insurance</span>
        <span>30 Dec</span>
      </p>
    </div>
  ),
  planning: (
    <svg viewBox="0 0 320 170" className={styles.chart}>
      <path d="M0 96H86V116H122V138H158V24H176V52H194V84H320V170H0Z" className={styles.area} />
      <path d="M0 132H320" className={styles.zero} />
      <path d="M0 96H86V116H122V138H158V24H176V52H194V84H320" className={styles.line} />
      <circle cx="140" cy="138" r="5" />
    </svg>
  ),
  privacy: (
    <div className={styles.stack}>
      <p className={styles.sheet}>
        Debited from <mark>[account 1 ending 4523]</mark>. Questions? Call <mark>[phone 1]</mark>.
      </p>
      <p className={styles.row}>
        <span>One-time codes</span>
        <span>Removed</span>
      </p>
    </div>
  ),
};

export function FeatureCards() {
  return (
    <div className={styles.cards}>
      {FEATURES.map(({ id, name, title, lead }) => (
        <Link key={id} to={`/features/${id}`} className={styles.card}>
          <div className={styles.glimpse} aria-hidden="true">
            {GLIMPSES[id]}
          </div>
          <h3>
            {name} <ArrowRight size={18} aria-hidden />
          </h3>
          <p>
            <span>{title}</span> {lead}
          </p>
        </Link>
      ))}
    </div>
  );
}
