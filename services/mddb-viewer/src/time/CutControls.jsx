import { ChevronDown, ChevronUp, CircleDot, Crosshair, LocateFixed, Minus, PersonStanding, Plus, ScanLine, Spline } from 'lucide-react';
import { FOCUS_WINDOW, canHoldFoci, isFocus } from '../lib/dense-foci';
import { CUTS, offsetText, reachOf } from '../lib/region-planes';
import IconButton from '../ui/IconButton';
import { button, icon } from '../ui/styles';

const WINDOWS = [
  { name: 'Soft tissue', center: 50, width: 360 },
  { name: 'Narrow', center: 40, width: 180 },
  { name: 'Wide', center: 50, width: 512 },
];

/** What the first point is called, by what is shown. */
const HOMES = { place: 'Chosen place', whole: 'Middle of the scan' };

/** The plane, the level and the display that all cuts share. */
export default function CutControls({ station }) {
  const { overTime, review } = station;
  const { plane, point, grid, window, isDense, change, hasOutlines, hasCross, label, target, home } = overTime;
  const cut = CUTS[plane];
  const mm = point[cut.through];
  const { min, max } = reachOf(grid, cut.through);
  const areas = review.areas.filter((area) => area.label === label && overTime.regions[area.seriesKey]?.toCommon);
  const foci = areas.filter(isFocus);
  const others = areas.filter((area) => !isFocus(area));
  /** The chosen one again, when the images have been moved away from it, or the first. */
  const goTo = (list) => review.select(list.find(({ id }) => id === review.selected?.id) ?? list[0]);
  const windows = canHoldFoci(label) || window.center === FOCUS_WINDOW.center ? [...WINDOWS, FOCUS_WINDOW] : WINDOWS;
  const move = (by) => overTime.moveAlong(cut.through, mm + by);
  return (
    <div data-own-keys className="space-y-2 border-t border-line bg-panel px-3 py-2">
      <div className="flex items-center gap-2">
        <IconButton icon={Minus} label="1 mm back" onClick={() => move(-1)} />
        <input type="range" min={min} max={max} step={1} value={mm} aria-label="Level of the cut" aria-valuetext={offsetText(cut.through, mm)} onChange={(e) => overTime.moveAlong(cut.through, Number(e.target.value))} className="h-6 min-w-0 flex-1" />
        <IconButton icon={Plus} label="1 mm on" onClick={() => move(1)} />
        <output className="w-52 text-right font-mono text-sm text-mark">{offsetText(cut.through, mm)}</output>
      </div>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <fieldset aria-label="Plane of the cut" className="flex gap-1">
          {Object.entries(CUTS).map(([id, { label: name, color }]) => (
            <button key={id} type="button" aria-pressed={plane === id} className={button} onClick={() => change({ plane: id })}><span aria-hidden="true" className="h-2.5 w-2.5 rounded-full" style={{ backgroundColor: color }} />{name}</button>
          ))}
        </fieldset>
        <button type="button" className={button} onClick={() => overTime.setPoint(home)}><LocateFixed {...icon} /> {HOMES[target.kind] ?? 'Middle of the organ'}</button>
        {areas.length > 0 && (
          <span className="flex items-center gap-1">
            {foci.length > 0 && <button type="button" className={button} onClick={() => goTo(foci)}><CircleDot {...icon} /> Focus level</button>}
            {others.length > 0 && <button type="button" className={button} onClick={() => goTo(others)}><ScanLine {...icon} /> Suspicious area</button>}
            <IconButton icon={ChevronUp} label="Previous area" onClick={() => review.step(-1)} />
            <IconButton icon={ChevronDown} label="Next area" onClick={() => review.step(1)} />
          </span>
        )}
        <span className="flex gap-1">
          <IconButton icon={Crosshair} label={hasCross ? 'Hide the crosshair' : 'Show the crosshair'} aria-pressed={hasCross} onClick={() => change({ hasCross: !hasCross })} />
          <IconButton icon={Spline} label={hasOutlines ? 'Hide the outlines' : 'Show the outlines'} aria-pressed={hasOutlines} onClick={() => change({ hasOutlines: !hasOutlines })} />
        </span>
        <label className="flex items-center gap-1.5 text-sm text-ink-soft">Window{' '}
          <select value={windows.find(({ center, width }) => center === window.center && width === window.width)?.name ?? ''} onChange={(e) => {
            const { center, width } = windows.find(({ name }) => name === e.target.value);
            change({ window: { center, width }, isDense: center === FOCUS_WINDOW.center });
          }} className="min-h-7 rounded-sm border border-edge bg-black px-2 text-ink focus-visible:outline-2 focus-visible:outline-mark">
            <option value="" disabled>C {window.center} W {window.width}</option>
            {windows.map(({ name }) => <option key={name}>{name}</option>)}
          </select>
        </label>
        {isDense && <p className="text-xs text-ink-soft">In steps of 8 HU</p>}
        <p className="flex items-center gap-1.5 text-xs text-ink-soft"><PersonStanding {...icon} /> Crosshair: {[0, 1, 2].filter((axis) => axis !== cut.through && point[axis] !== 0).map((axis) => offsetText(axis, point[axis])).join(', ') || 'in the middle'}</p>
      </div>
    </div>
  );
}
