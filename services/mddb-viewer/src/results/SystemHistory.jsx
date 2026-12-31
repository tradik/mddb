import { Fragment } from 'react';
import { Ruler } from 'lucide-react';
import WeightChart from '../facts/WeightChart';
import { systemOf } from '../lib/systems';
import ErrorNote from '../ui/ErrorNote';
import { button, icon } from '../ui/styles';
import DateChart, { Legend } from '../systems/DateChart';
import Changes, { Lines } from './ChangesTable';

const cell = 'py-1 pr-4 align-top';
const summary = 'cursor-pointer text-xs focus-visible:outline-2 focus-visible:outline-mark';

/** A line through the values of a row, which stand beside it as numbers. */
function Sparkline({ points, color }) {
  if (points.length < 2) return null;
  const values = points.map(({ value }) => value);
  const [low, span] = [Math.min(...values), Math.max(...values) - Math.min(...values) || 1];
  return <svg viewBox="0 0 64 18" className="h-4.5 w-16" aria-hidden="true"><polyline points={values.map((value, i) => `${2 + (i / (values.length - 1)) * 60},${15 - ((value - low) / span) * 12}`).join(' ')} fill="none" stroke={color} strokeWidth="1.5" /></svg>;
}

/** The values of the levels or sections against the dates. */
function Parts({ rows, dates, color }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-xs">
        <thead className="text-ink-soft"><tr>{['Where', ...dates, 'Course'].map((head) => <th key={head} scope="col" className={`${cell} font-normal`}>{head}</th>)}</tr></thead>
        <tbody>{rows.map(({ id, title, cells, points }) => <tr key={id} className="break-inside-avoid border-t border-line"><th scope="row" className={`${cell} font-medium`}>{title}</th>{cells.map((text, i) => <td key={dates[i]} className={`${cell} whitespace-nowrap font-mono`}>{text}</td>)}<td className={cell}><Sparkline points={points} color={color} /></td></tr>)}</tbody>
      </table>
    </div>
  );
}

/** A date nobody has measured, with the button to do it where the study has a series for it. */
function NotMeasured({ systems, id, date, seriesKey, reason, span }) {
  const series = { key: seriesKey, studyDate: date };
  const { at } = systems;
  return (
    <td colSpan={span} className={`${cell} text-ink-soft`}>
      <span className="mr-3">{reason}</span>
      {seriesKey && <button type="button" className={`${button} min-h-7! px-2! text-xs! print:hidden`} disabled={Boolean(at)} onClick={() => systems.measureOne(id, series)}><Ruler {...icon} /> {at?.id === id && at.seriesKey === seriesKey ? 'Measuring…' : 'Measure this date'}</button>}
      {seriesKey && <ErrorNote error={systems.errorOf(id, series)} className="mt-1" />}
    </td>
  );
}

/** One of the systems on every date: a chart, a table by date, the parts to look at and what changed. */
export default function SystemHistory({ id, history: { heads, rows, chart, partDates, parts, whole, steps, trends, otherTrends }, studyDate, systems, facts }) {
  const { label, color } = systemOf(id);
  const [toReview, others] = [parts.filter(({ isReviewed }) => isReviewed), parts.filter(({ isReviewed }) => !isReviewed)];
  return (
    <section aria-label={`${label}, history`} className="mt-5 space-y-3 text-sm">
      <h4 className="text-base font-semibold">{label}, history</h4>
      {chart && <figure className="space-y-1"><figcaption className="text-xs text-ink-soft">{chart.label}. The bars are the measurement errors.</figcaption><DateChart {...chart} />{chart.lines.length > 1 && <Legend lines={chart.lines} />}</figure>}
      {id === 'body' && <WeightChart facts={facts} />}
      <table className="w-full text-left text-xs">
        <caption className="sr-only">{label} on every date</caption>
        <thead className="text-ink-soft"><tr>{heads.map((head) => <th key={head} scope="col" className={`${cell} font-normal`}>{head}</th>)}</tr></thead>
        <tbody>
          {rows.map(({ date, seriesKey, notMeasured, notes, cells }) => (
            <Fragment key={`${date} ${seriesKey}`}>
              <tr className="border-t border-line">
                <th scope="row" className={`${cell} font-mono ${date === studyDate ? 'font-semibold' : 'font-normal'}`}>{date}</th>
                {notMeasured ? <NotMeasured systems={systems} id={id} date={date} seriesKey={seriesKey} reason={notMeasured} span={cells.length} /> : cells.map((text, i) => <td key={heads[i + 1]} className={`${cell} whitespace-nowrap font-mono`}>{text}</td>)}
              </tr>
              {notes.length > 0 && <tr><td colSpan={heads.length} className="space-y-0.5 pb-2 text-ink-soft"><Lines texts={notes} /></td></tr>}
            </Fragment>
          ))}
        </tbody>
      </table>
      {toReview.length > 0 && <div><h5 className="font-semibold">Places to review on every date</h5><Parts rows={toReview} dates={partDates} color={color} /></div>}
      {others.length > 0 && <details><summary className={summary}>All other places on every date</summary><Parts rows={others} dates={partDates} color={color} /></details>}
      {whole && <Changes table={whole} />}
      {steps.length > 0 && <details><summary className={summary}>Every change between two dates</summary><div className="mt-2 space-y-3">{steps.map((table) => <Changes key={table.id} table={table} />)}</div></details>}
      <div className="space-y-0.5 text-xs"><Lines texts={trends} /></div>
      {otherTrends.length > 0 && <details><summary className={summary}>Trends of all other places</summary><div className="mt-2 space-y-0.5 text-xs"><Lines texts={otherTrends} /></div></details>}
    </section>
  );
}
