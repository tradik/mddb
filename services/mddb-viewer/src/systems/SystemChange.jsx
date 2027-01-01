import { useState } from 'react';
import { LoaderCircle } from 'lucide-react';
import { aortaChanges, aortaMatchText } from '../lib/aorta';
import { appendixChanges } from '../lib/appendix';
import { bodyChanges, bodyMatchText, statedRows } from '../lib/body';
import { HOURLY_NOTE, bowelChanges } from '../lib/bowel';
import { enthesesChanges } from '../lib/entheses';
import { levelChanges, spineMatchText } from '../lib/spine';
import { useSystemChange } from '../lib/use-system-change';
import { vesselChanges } from '../lib/vessels';
import { alignedText, wallChanges } from '../lib/wall';
import ErrorNote from '../ui/ErrorNote';
import { field } from '../ui/styles';
import Table from '../ui/Table';
import ReducedNote from './ReducedNote';

const Notes = ({ texts }) => <div className="space-y-0.5 text-xs text-ink-soft">{texts.map((text) => <p key={text}>{text}</p>)}</div>;

/** How many entries reached the limit, and where they stand. */
function markedText(marked, total, isBrief) {
  if (marked === 0) return 'No level changed by as much as the limit.';
  return `${marked} of ${total} entries changed by as much as the limit. They ${isBrief ? 'are listed here' : 'stand first'}.`;
}

function SpineChange({ data: { comparison, beforeDate, afterDate }, isBrief, onGoTo }) {
  const levels = levelChanges(comparison);
  const shown = levels.filter(({ isMarked }) => isMarked || !isBrief);
  const marked = levels.filter(({ isMarked }) => isMarked).length;
  const heads = ['Measure', beforeDate, afterDate, 'Change', 'Marked from'];
  return (
    <>
      <p className="text-sm">{markedText(marked, levels.length, isBrief)}</p>
      <div className="@container"><div className="grid gap-x-6 gap-y-4 @5xl:grid-cols-2">
        {shown.map(({ id, label, isMarked, centreAfter, rows }) => (
          <details key={id} open={isMarked} className="border-t border-line pt-1">
            <summary className={`cursor-pointer text-sm font-medium focus-visible:outline-2 focus-visible:outline-mark ${isMarked ? 'text-warn' : ''}`}>{label}</summary>
            <Table caption="" heads={heads} rows={rows.map(({ name, before, after, change, threshold, isMarked: isOver }) => ({ id: name, cells: [name, before, after, change, threshold], isMarked: isOver, ...(centreAfter && onGoTo && { onPick: () => onGoTo(centreAfter) }) }))} />
          </details>
        ))}
      </div></div>
      <Notes texts={[spineMatchText(comparison), 'The server gives no measurement error for the spine. The limits say from which change on an entry is marked.', ...comparison.warnings]} />
    </>
  );
}

function AortaChange({ data: { comparison, beforeDate, afterDate }, isBrief, onGoTo }) {
  const { whole, segments: all } = aortaChanges(comparison);
  const segments = all.filter(({ isMarked }) => isMarked || !isBrief);
  const heads = ['Measure', beforeDate, afterDate, 'Change', 'Per year'];
  const cellsOf = ({ name, before, after, change, perYear }) => [name, before, after, change, perYear];
  return (
    <>
      <Table caption="The part of the vessel both dates show" heads={heads} rows={whole.map((row) => ({ ...row, id: row.name, cells: cellsOf(row), isMuted: row.isWithin }))} />
      {segments.length > 0 && <Table caption={isBrief ? 'Parts of 20 mm that changed by as much as the limit' : 'In parts of 20 mm'} heads={heads} rows={segments.map((row) => ({ ...row, cells: cellsOf(row), note: row.place, isMuted: row.isWithin, ...(onGoTo && { onPick: () => onGoTo(row.centreAfter) }) }))} />}
      <Notes texts={[aortaMatchText(comparison), ...comparison.warnings]} />
    </>
  );
}

/** The changes that bodyChanges gives, as rows of a table. */
const plainRows = (list) => list.map(({ name, before, after, change, isWithin, note }) => ({ id: name, cells: [name, before, after, change], isMuted: isWithin, note }));

function BodyChange({ data: { comparison, sideBySide, beforeDate, afterDate } }) {
  const heads = ['Measure', beforeDate, afterDate, 'Change'];
  const rows = (list) => plainRows(bodyChanges(list));
  const stated = statedRows(sideBySide);
  return (
    <>
      <Table caption="At the same level" heads={heads} rows={rows(comparison.atLevel)} />
      {comparison.overRange.length > 0 && <Table caption="Over the part of the abdomen both dates show" heads={heads} rows={rows(comparison.overRange)} />}
      {stated.length > 0 && <Table caption="Stated with the scans, not measured" heads={heads} rows={stated} />}
      <Notes texts={[bodyMatchText(comparison), ...comparison.notes.map(({ text }) => text), ...sideBySide.notes]} />
    </>
  );
}

function WallChange({ data: { comparison, beforeDate, afterDate } }) {
  const heads = ['Measure', beforeDate, afterDate, 'Change'];
  const { midline, places } = wallChanges(comparison);
  return (
    <>
      {midline.length > 0 && <Table caption="Midline" heads={heads} rows={midline} />}
      {places.length === 0 && <p className="text-sm">No place is suggested on either date. That does not mean that nothing is there.</p>}
      {places.map(({ id, title, rows, note }) => (note ? <p key={id} className="text-sm">{title}. <span className="text-ink-soft">{note}</span></p> : <Table key={id} caption={title} heads={heads} rows={rows} />))}
      <Notes texts={[alignedText(comparison), ...comparison.warnings]} />
    </>
  );
}

function BowelChange({ data: { comparison, beforeDate, afterDate } }) {
  const heads = ['Measure', beforeDate, afterDate, 'Change'];
  const { hourly, lasting, alone } = bowelChanges(comparison);
  return (
    <>
      {lasting.length > 0 && <Table caption="Compared between the dates" heads={heads} rows={plainRows(lasting)} />}
      <Table caption="Differs from hour to hour" heads={heads} rows={plainRows(hourly)} />
      <Notes texts={[...alone, HOURLY_NOTE, alignedText(comparison), ...comparison.warnings, ...comparison.limits]} />
    </>
  );
}

function VesselsChange({ data: { comparison, beforeDate, afterDate } }) {
  const heads = ['Measure', beforeDate, afterDate, 'Change', 'Per year'];
  const { vessels, calcium, texts } = vesselChanges(comparison);
  return (
    <>
      {vessels.map(({ name, rows }) => <Table key={name} caption={name} heads={heads} rows={rows} />)}
      <Table caption="Calcium in the walls beside the aorta" heads={heads} rows={calcium} />
      <Notes texts={texts} />
    </>
  );
}

function AppendixChange({ data: { comparison, beforeDate, afterDate } }) {
  const { statement, rows, texts } = appendixChanges(comparison);
  return (
    <>
      <p className="text-sm">{statement}</p>
      {rows.length > 0 && <Table caption="The tube on both dates" heads={['Measure', beforeDate, afterDate, 'Change']} rows={plainRows(rows)} />}
      <Notes texts={texts} />
    </>
  );
}

function EnthesesChange({ data: { comparison, beforeDate, afterDate } }) {
  const heads = ['Measure', beforeDate, afterDate, 'Change'];
  const { foci, muscles, texts } = enthesesChanges(comparison);
  return (
    <>
      {foci.length === 0 && <p className="text-sm">No dense focus was found on either date. That does not mean that nothing is there.</p>}
      {foci.map(({ id, title, rows, note }) => (note ? <p key={id} className="text-sm">{title}: <span className="text-ink-soft">{note}</span></p> : <Table key={id} caption={title} heads={heads} rows={plainRows(rows)} />))}
      {muscles.length > 0 && <Table caption="The muscle that bends the hip" heads={heads} rows={plainRows(muscles)} />}
      <Notes texts={texts} />
    </>
  );
}

const CHANGES = { spine: SpineChange, aorta: AortaChange, body: BodyChange, wall: WallChange, bowel: BowelChange, vessels: VesselsChange, appendix: AppendixChange, entheses: EnthesesChange };

/** What changed in a system from one series to a later one. With `isBrief` only the whole and the marked parts. */
export function Change({ station, id, before, after, isBrief, onGoTo }) {
  const { data, error, busy, retry } = useSystemChange({ collection: station.collection, id, beforeKey: before.key, afterKey: after.key, hasSpine: station.systems.systems.some((system) => system.id === 'spine') });
  const View = CHANGES[id];
  return (
    <div className="space-y-4">
      {busy && <output className="flex items-center gap-2 text-sm"><LoaderCircle className="h-4 w-4 animate-spin text-mark motion-reduce:animate-none" aria-hidden="true" /> Measuring and comparing both dates…</output>}
      <ErrorNote error={error} onRetry={retry} />
      {error?.body?.series && <p className="text-sm text-warn">This is about the study of {(error.body.series === 'before' ? before : after).studyDate}.</p>}
      {data && [[data.beforeReducedResolution, before], [data.afterReducedResolution, after]].map(([reduced, { key, studyDate }]) => <ReducedNote key={key} reduced={reduced} date={studyDate} />)}
      {data && <View data={data} isBrief={isBrief} onGoTo={onGoTo} />}
    </div>
  );
}

function DateChoice({ label, value, list, onChange }) {
  return (
    <label className="flex items-center gap-2 text-sm text-ink-soft">{label}
      <select value={value.key} onChange={(event) => onChange(list.find(({ key }) => key === event.target.value))} className={`${field} min-h-7! w-auto! font-mono`}>
        {list.map(({ key, studyDate }) => <option key={key} value={key}>{studyDate}</option>)}
      </select>
    </label>
  );
}

/** Two dates to choose, and what changed between them. It starts with the open study and the date before it. */
export default function SystemChange({ station, id, list }) {
  const open = Math.max(1, list.findIndex(({ key }) => key === station.main.series.key));
  const [[before, after], setPair] = useState([list[open - 1], list[open]]);
  const at = (series) => list.findIndex(({ key }) => key === series.key);
  return (
    <section aria-label="Changes between two dates" className="space-y-3">
      <div className="flex flex-wrap gap-4">
        <DateChoice label="From" value={before} list={list.slice(0, -1)} onChange={(next) => setPair([next, at(next) < at(after) ? after : list[at(next) + 1]])} />
        <DateChoice label="to" value={after} list={list.slice(1)} onChange={(next) => setPair([at(before) < at(next) ? before : list[at(next) - 1], next])} />
      </div>
      <Change key={`${before.key} ${after.key}`} station={station} id={id} before={before} after={after} onGoTo={({ voxel }) => station.goTo(after.key, voxel)} />
    </section>
  );
}
