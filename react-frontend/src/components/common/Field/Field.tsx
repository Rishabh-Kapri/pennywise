import {
  useId,
  type InputHTMLAttributes,
  type ReactNode,
  type Ref,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
} from 'react';
import { CaretDownIcon } from '@phosphor-icons/react';
import styles from './Field.module.css';

type ControlSize = 'sm' | 'md';

function controlClass(size: ControlSize, invalid: boolean | undefined, className: string | undefined) {
  return [styles.control, styles[size], invalid && styles.invalid, className].filter(Boolean).join(' ');
}

export interface InputProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'size'> {
  size?: ControlSize;
  invalid?: boolean;
  ref?: Ref<HTMLInputElement>;
}

/** A bordered text, number, date or search input. */
export function Input({ size = 'md', invalid, className, ...rest }: InputProps) {
  return <input className={controlClass(size, invalid, className)} aria-invalid={invalid || undefined} {...rest} />;
}

export interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  invalid?: boolean;
  ref?: Ref<HTMLTextAreaElement>;
}

export function Textarea({ invalid, className, ...rest }: TextareaProps) {
  return (
    <textarea
      className={controlClass('md', invalid, `${styles.textarea} ${className ?? ''}`)}
      aria-invalid={invalid || undefined}
      {...rest}
    />
  );
}

export interface SelectProps extends Omit<SelectHTMLAttributes<HTMLSelectElement>, 'size'> {
  size?: ControlSize;
  invalid?: boolean;
  ref?: Ref<HTMLSelectElement>;
}

/** A native select for short fixed lists. Searchable lists use SearchSelect. */
export function Select({ size = 'md', invalid, className, ...rest }: SelectProps) {
  return (
    <span className={`${styles.selectWrap} ${className ?? ''}`}>
      <select className={controlClass(size, invalid, styles.select)} aria-invalid={invalid || undefined} {...rest} />
      <CaretDownIcon className={styles.caret} size={14} weight="bold" aria-hidden />
    </span>
  );
}

type OptionItem = { value: string; label: string } | { id?: string; name: string };

/** The options of a Select, from a list of values with labels or of things with ids and names. */
export function Options({ items }: { items: readonly OptionItem[] }) {
  return items.map((item) => {
    const [value, text] = 'value' in item ? [item.value, item.label] : [item.id, item.name];
    return (
      <option key={value} value={value}>
        {text}
      </option>
    );
  });
}

export interface FieldProps {
  label: ReactNode;
  /** Shown under the control while there is no error. */
  hint?: ReactNode;
  error?: ReactNode;
  className?: string;
  /** Receives the id to put on the control, so the label points at it. */
  children: (id: string) => ReactNode;
}

/** A Field around one Input. */
export function InputField({ label, hint, error, ...input }: Omit<FieldProps, 'children' | 'className'> & InputProps) {
  return (
    <Field label={label} hint={hint} error={error}>
      {(id) => <Input id={id} {...input} />}
    </Field>
  );
}

/** A label above a control, with a hint or an error under it. */
export function Field({ label, hint, error, className, children }: FieldProps) {
  const id = useId();
  return (
    <div className={`${styles.field} ${className ?? ''}`}>
      <label className={styles.label} htmlFor={id}>
        {label}
      </label>
      {children(id)}
      {error ? (
        <span className={styles.error} role="alert">
          {error}
        </span>
      ) : (
        hint && <span className={styles.hint}>{hint}</span>
      )}
    </div>
  );
}
