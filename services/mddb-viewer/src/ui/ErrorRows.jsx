import { ERROR_NOTE, errorRows } from '../lib/measurement-error';

/** The measurement errors of an area and what each comes from, behind a click. */
export default function ErrorRows({ uncertainty }) {
  const rows = errorRows(uncertainty);
  if (rows.length === 0) return null;
  return (
    <details>
      <summary className="cursor-pointer text-ink-soft focus-visible:outline-2 focus-visible:outline-mark">Measurement errors</summary>
      <ul className="mt-1 space-y-0.5">{rows.map(({ name, error, basis }) => <li key={name}>{name} <span className="font-mono">{error}</span>: {basis}</li>)}</ul>
      <p className="mt-1 text-ink-soft">{ERROR_NOTE}</p>
    </details>
  );
}
