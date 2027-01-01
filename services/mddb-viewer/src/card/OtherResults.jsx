import { examinationText } from '../lib/laboratory';
import { resultCharts, resultTable } from '../lib/patient-card';
import ValueChart from './ValueChart';

const cell = 'min-w-28 py-1.5 pr-4 text-left align-top';

/** The values with a `key` each; a value that was entered twice has a number behind it. */
function withKeys(values) {
  const counts = new Map();
  return values.map((value) => {
    const content = JSON.stringify(value);
    const count = (counts.get(content) ?? 0) + 1;
    counts.set(content, count);
    return { ...value, key: `${content} ${count}` };
  });
}

/** The values of one type of examination on every date, each with the range and the mark of the laboratory. */
function Values({ title, table: { dates, rows } }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-xs">
        <caption className="sr-only">{title} on every date</caption>
        <thead className="text-ink-soft"><tr><th scope="col" className={`${cell} font-normal`}>Value</th>{dates.map(({ ref, date }) => <th key={ref} scope="col" className={`${cell} font-mono font-normal`}>{date}</th>)}</tr></thead>
        <tbody>
          {rows.map(({ id, title: name, of }) => (
            <tr key={id} className="border-t border-line">
              <th scope="row" className={`${cell} font-medium`}>{name}</th>
              {dates.map(({ ref }) => (
                <td key={ref} className={cell}>
                  {withKeys(of(ref)).map(({ key, text, range, flag }) => (
                    <p key={key}><span className="font-mono">{text}</span>{range && <span className="block text-ink-soft">stated range {range}</span>}{flag && <span className="block font-medium">{flag}</span>}</p>
                  ))}
                  {of(ref).length === 0 && <span className="text-ink-soft">–</span>}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** The results of other examinations by type, as they were entered. */
export default function OtherResults({ results }) {
  if (results.length === 0) return <p className="text-sm">No result of another examination is entered.</p>;
  return (
    <div className="space-y-6">
      <p className="text-xs text-ink-soft">Values, ranges and marks are those a clinician copied from the results. This application does not judge them.</p>
      {results.map((group) => {
        const title = examinationText(group.examination);
        const table = resultTable(group);
        const reports = group.entries.filter(({ event }) => event.conclusion);
        return (
          <section key={group.examination} aria-label={title} className="space-y-3">
            <h4 className="font-semibold">{title}</h4>
            {table.rows.length > 0 && <Values title={title} table={table} />}
            <div className="grid gap-4 md:grid-cols-2">{resultCharts(group).map(({ id, title: name, points }) => <ValueChart key={id} title={name} points={points} />)}</div>
            {reports.map(({ ref, date, event }) => <p key={ref} className="whitespace-pre-wrap text-sm"><span className="font-mono">{date}</span> {event.conclusion}</p>)}
          </section>
        );
      })}
    </div>
  );
}
