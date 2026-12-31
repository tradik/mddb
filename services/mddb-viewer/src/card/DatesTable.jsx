const cell = 'min-w-32 py-1.5 pr-4 text-left align-top';
const link = 'text-left underline decoration-edge underline-offset-2 hover:text-mark focus-visible:outline-2 focus-visible:outline-mark';

/**
 * Rows against dates, to see when something was there first. A cell is
 * `{ text, isMuted, place }`; one with a place in a series that can be opened
 * is a button, and `onOpen(seriesKey, centre)` goes there.
 */
export default function DatesTable({ caption, head, table: { dates, rows }, mayOpen, onOpen }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-xs">
        <caption className="pb-1 text-left text-sm font-semibold">{caption}</caption>
        <thead className="text-ink-soft"><tr><th scope="col" className={`${cell} font-normal`}>{head}</th>{dates.map(({ ref, date }) => <th key={ref} scope="col" className={`${cell} font-mono font-normal`}>{date}</th>)}</tr></thead>
        <tbody>
          {rows.map(({ id, title, cells }) => (
            <tr key={id} className="border-t border-line">
              <th scope="row" className={`${cell} font-medium`}>{title}</th>
              {cells.map(({ text, isMuted, place }, i) => <td key={dates[i].ref} className={`${cell} ${isMuted ? 'text-ink-soft' : ''}`}>{place && mayOpen(place.seriesKey) ? <button type="button" onClick={() => onOpen(place.seriesKey, place.centre)} className={link}>{text}</button> : text}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
