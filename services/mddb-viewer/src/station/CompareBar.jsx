import { useId } from 'react';
import { Blend, Diff, Link, SquareSplitHorizontal, Unlink, X } from 'lucide-react';
import { isUsable, seriesName } from '@panel/lib/dicom-format';
import { SYNC_RULES } from '@panel/lib/series-sync';
import { NO_NUDGE, NUDGES } from '../lib/alignment';
import IconButton from '../ui/IconButton';
import { button, field, icon } from '../ui/styles';
import { SECOND_COLOR } from './FusionLayer';

const MODES = [
  { id: 'blend', label: 'Mix', icon: Blend },
  { id: 'curtain', label: 'Curtain', icon: SquareSplitHorizontal },
  { id: 'difference', label: 'Difference', icon: Diff },
];
const TINTS = [['Orange', '#ff9100'], ['Blue', '#40c4ff'], ['Grey', '']];

function Slider({ text, unit = '%', value, onChange, ...rest }) {
  return (
    <label className="flex items-center gap-2 text-sm text-ink-soft">{text}
      <input type="range" min={0} max={100} value={value} onChange={(e) => onChange(Number(e.target.value))} className="w-28" {...rest} />
      <span className="w-14 font-mono text-xs text-ink">{value} {unit}</span>
    </label>
  );
}

/** How far the second study is moved over the first one, by hand. */
function Nudge({ nudge, onChange }) {
  return (
    <fieldset className="flex flex-wrap items-center gap-2 text-sm text-ink-soft">
      <legend className="sr-only">Move the second study, in millimetres</legend>
      {NUDGES.map(({ id, label }) => (
        <label key={id} className="flex items-center gap-1.5">{label}
          <input type="number" step={1} min={-500} max={500} value={nudge[id]} onChange={(e) => onChange({ ...nudge, [id]: Number(e.target.value) })} className={`${field} min-h-7! w-17! font-mono`} />
        </label>
      ))}
      mm
      <button type="button" className={button} onClick={() => onChange(NO_NUDGE)}>Back to 0</button>
    </fieldset>
  );
}

/** What the overlay is aligned by, and the choice of another organ. */
function AlignNote({ station }) {
  const { fusion, viewer } = station;
  const by = fusion.alignedOn
    ? `by the height of the ${fusion.alignedOn.toLowerCase()}`
    : { millimetres: 'by position in millimetres, in a shared frame of reference', relative: 'middle to middle' }[viewer.rule] ?? '…';
  return (
    <p className="flex flex-wrap items-center gap-2 text-xs text-warn">
      The alignment is approximate: {by}. The studies are not registered to each other.
      {fusion.organs.length > 0 && viewer.rule === 'relative' && (
        <label className="flex items-center gap-1.5 text-ink-soft">Align by{' '}
          <select value={fusion.alignedOn ?? ''} disabled={fusion.isAligning} onChange={(e) => fusion.alignOn(e.target.value)} className={`${field} min-h-7! w-auto!`}>
            {!fusion.alignedOn && <option value="">the middle</option>}
            {fusion.organs.map((label) => <option key={label}>{label}</option>)}
          </select>
        </label>
      )}
    </p>
  );
}

function FusionControls({ station }) {
  const { fusion } = station;
  const { mode, change } = fusion;
  return (
    <>
      <fieldset aria-label="How the dates are laid over each other" className="flex gap-1">
        {MODES.map(({ id, label, icon: Icon }) => <button key={id} type="button" aria-pressed={mode === id} className={button} onClick={() => change({ mode: id })}><Icon {...icon} /> {label}</button>)}
      </fieldset>
      {mode === 'blend' && <Slider text="Opacity" value={fusion.opacity} onChange={(opacity) => change({ opacity })} />}
      {mode === 'curtain' && <Slider text="Curtain" value={fusion.curtain} onChange={(curtain) => change({ curtain })} />}
      {mode === 'difference' && <Slider text="Show from" unit="HU" min={5} max={400} step={5} value={fusion.threshold} onChange={(threshold) => change({ threshold })} />}
      {mode === 'difference' ? (
        <p className="flex items-center gap-3 text-sm text-ink-soft">
          <span className="flex items-center gap-1.5"><span aria-hidden="true" className="h-3 w-3 bg-[#ff9100]" /> denser</span>
          <span className="flex items-center gap-1.5"><span aria-hidden="true" className="h-3 w-3 bg-[#29b6f6]" /> less dense on {station.second.series.studyDate}</span>
        </p>
      ) : (
        <label className="flex items-center gap-1.5 text-sm text-ink-soft">Colour{' '}
          <select value={fusion.tint} onChange={(e) => change({ tint: e.target.value })} className={`${field} min-h-7! w-auto!`}>
            {TINTS.map(([name, value]) => <option key={name} value={value}>{name}</option>)}
          </select>
        </label>
      )}
      <label className="flex items-center gap-1.5 text-sm text-ink-soft">
        <input type="checkbox" checked={fusion.hasOutlines} onChange={(e) => change({ hasOutlines: e.target.checked })} /> Organ outlines
        {fusion.hasOutlines && mode !== 'difference' && <span className="flex items-center gap-1.5">(<span aria-hidden="true" className="h-0.5 w-4" style={{ backgroundColor: SECOND_COLOR }} />{station.second.series.studyDate})</span>}
      </label>
      <Nudge nudge={fusion.nudge} onChange={(nudge) => change({ nudge })} />
      <AlignNote station={station} />
    </>
  );
}

/** The controls for two dates on screen: which ones, and how they lie side by side or over each other. */
export default function CompareBar({ station }) {
  const id = useId();
  const { viewer, main, second, mode, seriesList } = station;
  const { locked, rule } = viewer;
  return (
    <section data-own-keys aria-label="Two dates" className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-line bg-panel px-3 py-2">
      <p className="flex flex-wrap items-center gap-2 text-sm">
        <span className="font-mono">{main.series.studyDate}</span>
        <label htmlFor={id} className="text-ink-soft">{mode === 'fusion' ? 'under' : 'beside'}</label>
        <select id={id} value={second.series.key} onChange={(e) => station.compareWith(e.target.value, mode === 'fusion')} className={`${field} min-h-7! max-w-64 w-auto! font-mono`}>
          {seriesList.filter((series) => isUsable(series) && series.key !== main.series.key).map((series) => <option key={series.key} value={series.key}>{series.studyDate} {seriesName(series)}</option>)}
        </select>
      </p>
      {mode === 'fusion' ? <FusionControls station={station} /> : (
        <>
          <button type="button" aria-pressed={locked} onClick={() => viewer.setLocked(!locked)} className={button}>{locked ? <Link {...icon} /> : <Unlink {...icon} />} Scroll together</button>
          <output className="max-w-xl text-xs text-ink-soft">{locked ? SYNC_RULES[rule] : 'Each series moves on its own.'}</output>
        </>
      )}
      <IconButton icon={X} label="Close the second date" place="end" className="ml-auto" onClick={station.endCompare} />
    </section>
  );
}
