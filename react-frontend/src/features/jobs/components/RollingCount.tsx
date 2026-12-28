import { motion } from 'framer-motion';
import { EASE_OUT } from './motion';
import parts from './JobParts.module.css';

/** A number that rolls up when it changes. */
export function RollingCount({ value }: { value: number }) {
  return (
    <span className={parts.roll}>
      <motion.span
        key={value}
        initial={{ y: '70%', opacity: 0 }}
        animate={{ y: 0, opacity: 1 }}
        transition={{ duration: 0.3, ease: EASE_OUT }}
      >
        {value}
      </motion.span>
    </span>
  );
}
