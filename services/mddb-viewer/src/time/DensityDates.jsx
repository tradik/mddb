import { dateRows } from '../lib/liver-density';

const HEADS = ['Date', 'Liver', 'Change', 'Spleen', 'Liver minus spleen', 'Change of that', 'Tube voltage'];

/** The density of the liver on every date, with what limits the comparison below the row. The date of the study is set in bold. */
export default function DensityDates({ density, studyDate, className = '' }) {
  return (
    <table className={`w-full text-left ${className}`}>
      <caption className="text-left font-semibold">Liver density, mean</caption>
      <thead className="text-xs text-ink-soft"><tr>{HEADS.map((head) => <th key={head} scope="col" className="py-1 pr-4 align-top font-semibold">{head}</th>)}</tr></thead>
      {dateRows(density).map(({ date, liver, change, spleen, difference, differenceChange, voltage, note }) => (
        <tbody key={date} className="break-inside-avoid border-t border-line font-mono">
          <tr><th scope="row" className={`py-1 pr-4 ${date === studyDate ? 'font-semibold' : 'font-normal'}`}>{date}</th>{[liver, change, spleen, difference, differenceChange, voltage].map((value, i) => <td key={HEADS[i + 1]} className="py-1 pr-4">{value}</td>)}</tr>
          {note && <tr><td colSpan={HEADS.length} className="pb-1.5 font-sans text-xs text-warn">{note}</td></tr>}
        </tbody>
      ))}
    </table>
  );
}
