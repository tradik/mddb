const cell = 'py-1 pr-4 align-top';

/** Values calculated from the facts about the patient and what was measured, with what each rests on. */
export default function DerivedValues({ rows }) {
  if (rows.length === 0) return null;
  return (
    <table className="mt-3 w-full text-left text-xs">
      <caption className="text-left font-semibold">Calculated from these facts and the measurements</caption>
      <thead className="text-ink-soft"><tr>{['Calculated', 'Value', 'From'].map((head) => <th key={head} scope="col" className={`${cell} font-normal`}>{head}</th>)}</tr></thead>
      <tbody>{rows.map(({ id, name, value, from, formula }) => <tr key={id} className="break-inside-avoid border-t border-line"><th scope="row" className={`${cell} font-medium`}>{name}</th><td className={`${cell} whitespace-nowrap font-mono`}>{value}</td><td className={`${cell} text-ink-soft`}>{from}<span className="block">{formula}</span></td></tr>)}</tbody>
    </table>
  );
}
