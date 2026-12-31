import { measureRow } from '../lib/report';

const cell = 'py-1 pr-4 align-top';
const head = `${cell} font-semibold`;

/** Measured values with their errors, and what each error comes from. */
export default function MeasureTable({ measures, title }) {
  if (measures.length === 0) return null;
  return (
    <table className="mt-2 w-full text-left text-xs" aria-label={title}>
      <thead className="text-ink-soft"><tr><th scope="col" className={head}>Measure</th><th scope="col" className={head}>Value</th><th scope="col" className={head}>Error from, compared with</th></tr></thead>
      <tbody>
        {measures.map(measureRow).map(({ name, value, from }, at) => <tr key={`${name} ${at}`} className="border-t border-line"><th scope="row" className={`${cell} font-normal`}>{name}</th><td className={`${cell} whitespace-nowrap font-mono`}>{value}</td><td className={`${cell} text-ink-soft`}>{from}</td></tr>)}
      </tbody>
    </table>
  );
}
