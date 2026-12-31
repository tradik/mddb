import { focusChanges, focusRows, isRaised, isSearched, placeFacts, searchedText } from '../lib/dense-foci';
import { button } from '../ui/styles';

const HEADS = [['size', 'Size'], ['density', 'Highest'], ['shift', 'Shift'], ['state', 'Seen']];

/** A dense focus on every date the server compared: how large and dense it is, how far from its place on the chosen date, how it changed, and what lies there on the dates that do not show it. */
export default function FocusTable({ station, focus }) {
  const rows = focusRows(focus);
  if (rows.length === 0) return null;
  const searched = focus.dates.filter(isSearched);
  return (
    <>
      <table className="w-full text-xs">
        <caption className="pb-1 text-left text-ink-soft">This focus on every date</caption>
        <thead className="text-ink-soft"><tr><th scope="col" className="text-left font-normal">Date</th>{HEADS.map(([id, head]) => <th key={id} scope="col" className="pl-2 text-right font-normal">{head}</th>)}</tr></thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.date} className="border-t border-line">
              <th scope="row" className="whitespace-nowrap py-1 text-left align-top font-mono font-normal">{row.date}</th>
              {HEADS.map(([id]) => <td key={id} className="py-1 pl-2 text-right align-top font-mono">{row[id]}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
      {focusChanges(focus).map(({ date, fromDate, facts }) => <p key={date} className="text-ink-soft">{date} against {fromDate}: {facts.join('; ')}.</p>)}
      {searched.length > 0 && (
        <ul aria-label="Its place on dates that do not show it" className="space-y-2">
          {searched.map((entry) => {
            const { studyDate, seriesKey, place } = entry;
            return (
            <li key={studyDate} className={`space-y-1 border-l-2 pl-2 ${isRaised(entry) ? 'border-l-warn' : 'border-l-line'}`}>
              <p><span className="font-mono">{studyDate}</span>: {searchedText(entry)}.</p>
              {placeFacts(place).map((fact) => <p key={fact} className="text-ink-soft">{fact}</p>)}
              <button type="button" className={button} onClick={() => station.showBeside(focus, { seriesKey, centre: place.centre })}>Show the place of {studyDate}</button>
            </li>
            );
          })}
        </ul>
      )}
    </>
  );
}
