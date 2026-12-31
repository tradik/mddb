import { Flag } from 'lucide-react';
import { WITHIN } from '../lib/measurement-error';

const cell = 'py-1 pr-4 align-top';

export const Lines = ({ texts }) => texts.map((text) => <p key={text}>{text}</p>);

/** The changes between two dates; those within the measurement error are set back, and one that reached a limit has a flag. */
export default function Changes({ table: { title, limits, rows } }) {
  return (
    <div>
      <table className="w-full text-left text-xs">
        <caption className="text-left font-semibold">{title}</caption>
        <thead className="text-ink-soft"><tr>{['Change of', 'Difference', 'Share', 'Per year'].map((name) => <th key={name} scope="col" className={`${cell} font-semibold`}>{name}</th>)}</tr></thead>
        <tbody>
          {rows.map(({ name, difference, percent, perYear, isWithin, isMarked }) => (
            <tr key={name} className={`border-t border-line ${isWithin ? 'text-ink-soft' : ''}`}>
              <th scope="row" className={`${cell} font-normal`}>
                {name}{isMarked && <span className="ml-1.5 inline-flex items-center gap-1 font-semibold text-warn"><Flag className="h-3 w-3" aria-hidden="true" /> To review</span>}
                {isWithin && <span className="block">{WITHIN}</span>}
              </th>
              <td className={`${cell} font-mono`}>{difference}</td><td className={`${cell} font-mono`}>{percent}</td><td className={`${cell} font-mono`}>{perYear}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="mt-1 space-y-0.5 text-xs"><Lines texts={limits} /></div>
    </div>
  );
}
