import { Flag } from 'lucide-react';

const cell = 'whitespace-nowrap py-1 pr-3 align-top';
/** Words may take several lines, numbers stay in one. */
const isWords = (value) => /^(?!at least)[a-z]/.test(value);

/**
 * A small table with a name in front of numbers. A row is `{ id, cells,
 * isMarked, isMuted, isCurrent, note, onPick }`: `isMarked` puts a flag at its
 * name, `isMuted` sets it back, and `onPick` makes the name a button.
 */
export default function Table({ caption, heads, rows, className = '' }) {
  return (
    <table className={`w-full text-left text-xs ${className}`}>
      <caption className="pb-1 text-left text-sm font-semibold">{caption}</caption>
      <thead className="text-ink-soft"><tr>{heads.map((head, at) => <th key={`${at} ${head}`} scope="col" className={`${cell} font-normal`}>{head}</th>)}</tr></thead>
      <tbody>
        {rows.map(({ id, cells: [name, ...values], isMarked, isMuted, isCurrent, note, onPick }) => (
          <tr key={id} className={`border-t border-line ${isMuted ? 'text-ink-soft' : ''} ${isCurrent ? 'bg-lifted' : ''}`}>
            <th scope="row" className={`${cell} font-medium`}>
              {onPick ? <button type="button" onClick={onPick} className="text-left underline decoration-edge underline-offset-2 hover:text-mark focus-visible:outline-2 focus-visible:outline-mark">{name}</button> : name}
              {isMarked && <span className="ml-1.5 inline-flex items-center gap-1 font-semibold text-warn"><Flag className="h-3 w-3" aria-hidden="true" /> To review</span>}
              {note && <span className="block whitespace-normal font-normal text-ink-soft">{note}</span>}
            </th>
            {values.map((value, at) => <td key={`${at} ${heads[at + 1]}`} className={isWords(value) ? 'min-w-40 print:min-w-0 py-1 pr-3 align-top text-ink-soft' : `${cell} font-mono`}>{value}</td>)}
          </tr>
        ))}
      </tbody>
    </table>
  );
}
