import { useId } from 'react';
import { field, label } from './styles';

/** A named field; `children(id)` is the control. */
export function Labelled({ text, hint, className = 'w-52', children }) {
  const id = useId();
  return (
    <div className={className}>
      <label htmlFor={id} className={label}>{text}</label>
      {children(id)}
      {hint && <p className="mt-1 text-xs text-ink-soft">{hint}</p>}
    </div>
  );
}

export function Choice({ text, hint, choices, empty, ...rest }) {
  return (
    <Labelled text={text} hint={hint}>
      {(id) => <select id={id} className={field} {...rest}><option value="">{empty}</option>{Object.entries(choices).map(([value, name]) => <option key={value} value={value}>{name}</option>)}</select>}
    </Labelled>
  );
}
