import { RangeRow } from '../ranges/RangeTable';
import { historyTitle } from '../lib/results-text';

const cell = 'py-1.5 pr-4 align-top';
const Head = ({ names }) => <thead className="text-xs text-ink-soft"><tr>{names.map((name) => <th key={name} scope="col" className={`${cell} font-semibold`}>{name}</th>)}</tr></thead>;

const PlainRow = ({ children }) => <tr className="break-inside-avoid border-t border-line">{children}</tr>;

/** The extracted organs with their size, their density and how they were outlined. */
export function OrganTable({ organs, ranges }) {
  const Row = ranges.isShown ? RangeRow : PlainRow;
  return (
    <table className="w-full text-left text-sm">
      <Head names={['Organ', 'Volume', 'Mean density', 'Outlined', ...(ranges.isShown ? ['Against published values'] : [])]} />
      <tbody>
        {organs.map(({ key, label, volume, density, outlined, cautions, references }) => (
          <Row key={key} references={references} span={4} onEnter={ranges.onEnter}>
            <th scope="row" className={`${cell} font-medium`}>{label}{cautions.map((caution) => <span key={caution} className="block text-xs font-normal text-warn">{caution}</span>)}</th>
            <td className={`${cell} font-mono`}>{volume}</td><td className={`${cell} font-mono`}>{density}</td><td className={cell}>{outlined}</td>
          </Row>
        ))}
      </tbody>
    </table>
  );
}

/** One organ or finding on every date. The date of the study is set in bold. */
export function DateTable({ history, studyDate }) {
  const { sizeHead, densityHead, rows, isFocus } = history;
  return (
    <table className="mt-4 w-full table-fixed break-inside-avoid text-left text-sm">
      <caption className="text-left font-semibold">{historyTitle(history)}</caption>
      <Head names={['Date', ...(isFocus ? ['At its place'] : []), sizeHead, densityHead, 'Change since the date before']} />
      <tbody className="font-mono">
        {rows.map(({ date, state, size, density, change }, at) => (
          <tr key={`${date} ${at}`} className="border-t border-line">
            <th scope="row" className={`${cell} ${date === studyDate ? 'font-semibold' : 'font-normal'}`}>{date}</th>
            {isFocus && <td className={cell}>{state}</td>}<td className={cell}>{size}</td><td className={cell}>{density}</td><td className={cell}>{change}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
