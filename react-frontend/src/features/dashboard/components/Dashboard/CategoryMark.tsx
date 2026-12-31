import {
  ArrowsLeftRight,
  Bag,
  Basket,
  Car,
  Coffee,
  FirstAid,
  ForkKnife,
  Heart,
  House,
  PiggyBank,
  Receipt,
  ShoppingBag,
  Tag,
  Ticket,
  type Icon,
} from '@phosphor-icons/react';
import styles from './Dashboard.module.css';

// Category names are free-form. Unrecognised names keep a neutral tag.
const symbols: [RegExp, Icon, string][] = [
  [/^transfer$/i, ArrowsLeftRight, '#3e88de'],
  [/grocer|supermarket/i, Basket, '#218f78'],
  [/coffee|café|cafe/i, Coffee, '#bc7e50'],
  [/food|dining|restaurant|meals/i, ForkKnife, '#eb8551'],
  [/bills?|utilities|subscriptions?/i, Receipt, '#8173dc'],
  [/transport|fuel|car\b|travel|cab\b|metro/i, Car, '#357ee5'],
  [/shopping|clothes/i, ShoppingBag, '#a36ace'],
  [/health|medical|fitness/i, FirstAid, '#df6986'],
  [/housing|home|rent/i, House, '#3683ac'],
  [/fun|entertainment/i, Ticket, '#d98038'],
  [/savings?|invest/i, PiggyBank, '#218f78'],
  [/lifestyle/i, Heart, '#e17393'],
  [/work|business/i, Bag, '#6089be'],
];

export function CategoryMark({ name, color }: { name: string; color?: string }) {
  const match = symbols.find(([pattern]) => pattern.test(name));
  const Glyph = match?.[1] ?? Tag;
  return (
    <span
      className={styles.mark}
      style={{ color: `var(--symbol, ${color ?? match?.[2] ?? 'var(--muted)'})` }}
      aria-hidden
    >
      <Glyph weight="duotone" size="56%" />
    </span>
  );
}
