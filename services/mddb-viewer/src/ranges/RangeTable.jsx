import { useState } from 'react';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { idOf, measurementName, measurementValue, shortTexts } from '../lib/reference-ranges';
import { Assessment } from './ReferenceRanges';

const cell = 'py-1.5 pr-4 align-top';
/** What the measurements of a row warn of, each once: they can rest on the same old weight. */
const warningsOf = (references) => [...new Set(references.map(({ warning }) => warning).filter(Boolean))];

/** A row of a table that ends with what published studies say in short; a press on that opens the whole of it below. `children` are the cells before it, `span` how many. */
export function RangeRow({ references = [], span, onEnter, children }) {
  const [isOpen, setOpen] = useState(false);
  const Icon = isOpen ? ChevronDown : ChevronRight;
  return (
    <>
      <tr className="break-inside-avoid border-t border-line">
        {children}
        <td className={`${cell} text-xs`}>
          {references.length === 0 ? '–' : (
            <button type="button" aria-expanded={isOpen} onClick={() => setOpen(!isOpen)} className="flex items-start gap-1 text-left hover:text-mark focus-visible:outline-2 focus-visible:outline-mark">
              <Icon className="mt-0.5 h-3 w-3 shrink-0 print:hidden" aria-hidden="true" />
              <span>{references.flatMap((assessment) => shortTexts(assessment).map((text) => ({ id: `${idOf(assessment)} ${text}`, text: references.length > 1 ? `${measurementName({ name: assessment.measurement.name })}, ${text}` : text }))).map(({ id, text }) => <span key={id} className="block">{text}</span>)}</span>
            </button>
          )}
          {!isOpen && warningsOf(references).map((warning) => <p key={warning} className="mt-1 text-warn">{warning}</p>)}
        </td>
      </tr>
      {isOpen && <tr><td colSpan={span + 1} className="space-y-4 bg-raised p-3">{references.map((assessment) => <Assessment key={idOf(assessment)} assessment={assessment} onEnter={onEnter} />)}</td></tr>}
    </>
  );
}

/** What the server says of all published values, once for several lists of them. */
export function RangeStatement({ lists }) {
  const [first] = lists.flatMap(({ references = [] }) => references);
  return first ? <p className="mt-1 text-xs text-ink-soft">{first.statement}</p> : null;
}

/** The measurements of a system that published studies are about, with what they say. */
export default function RangeTable({ references = [], ranges, label }) {
  if (!ranges.isShown || references.length === 0) return null;
  return (
    <>
      <table className="mt-3 w-full text-left text-sm">
        <caption className="text-left text-sm font-semibold">{label}, against published values</caption>
        <thead className="text-xs text-ink-soft"><tr>{['Measurement', 'Value', 'Against published values'].map((head) => <th key={head} scope="col" className={`${cell} font-semibold`}>{head}</th>)}</tr></thead>
        <tbody>
          {references.map((assessment) => (
            <RangeRow key={idOf(assessment)} references={[assessment]} span={2} onEnter={ranges.onEnter}>
              <th scope="row" className={`${cell} font-medium`}>{measurementName(assessment.measurement)}</th><td className={`${cell} whitespace-nowrap font-mono`}>{measurementValue(assessment.measurement)}</td>
            </RangeRow>
          ))}
        </tbody>
      </table>
      <RangeStatement lists={[{ references }]} />
    </>
  );
}
