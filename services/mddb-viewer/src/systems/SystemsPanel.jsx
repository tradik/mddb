import { useState } from 'react';
import { Activity, Eye, EyeOff, Rotate3d, Ruler, Save, X } from 'lucide-react';
import { masksOfSystem } from '../lib/system-masks';
import { SURFACE } from '../lib/layouts';
import { isMidlineWide } from '../lib/wall';
import ErrorNote from '../ui/ErrorNote';
import IconButton from '../ui/IconButton';
import { button, icon } from '../ui/styles';

/** How many places of a measured system are to be looked at. */
function countText(count) {
  if (count === 0) return 'measured, no place reaches a limit';
  return `measured, ${count} ${count === 1 ? 'place' : 'places'} to review`;
}

/** What a row says below the name of a system. */
function stateOf({ isBusy, data, error, count, hasReviews, isWide }) {
  if (isBusy) return 'being measured…';
  if (data && !hasReviews) return 'measured';
  if (data && count === 0 && isWide) return 'measured, the rectus muscles are farther apart than the reference';
  if (data) return countText(count);
  return error ? 'could not be measured' : 'not measured';
}

/** Keeping the outlines of a measured system, which others with access then see as well. */
function Outlines({ station, system, series }) {
  const { systems, readOnly } = station;
  const [isAsking, setAsking] = useState(false);
  const isStored = masksOfSystem(series, system.id).length > 0;
  const store = () => {
    setAsking(!isAsking);
    if (isAsking) systems.store(system.id, series);
  };
  if (readOnly) return null;
  const storeText = isStored ? 'Store outlines again' : 'Store outlines';
  return (
    <button type="button" className={`${button} min-h-7! px-2! text-xs!`} disabled={Boolean(systems.at)} onClick={store}>
      <Save {...icon} /> {isAsking ? 'Store them for everyone?' : storeText}
    </button>
  );
}

function SystemRow({ station, system, series }) {
  const { systems } = station;
  const { id, label, measure, color, hasOutlines = true } = system;
  const [data, error] = [systems.dataOf(id, series), systems.errorOf(id, series)];
  const isBusy = systems.at?.id === id && systems.at.seriesKey === series.key;
  const isIn3d = systems.solid.includes(id);
  const toggle3d = () => {
    systems.toggleSolid(id);
    if (!isIn3d && !station.panes.some((pane) => pane.id === SURFACE.id)) station.showAllIn3d();
  };
  return (
    <li className="px-2 py-1.5">
      <button type="button" disabled={Boolean(systems.at) && !data} aria-pressed={systems.shown === id} onClick={() => station.showSystem(id)}
        className="flex w-full items-center gap-2.5 rounded-sm text-left hover:bg-lifted focus-visible:outline-2 focus-visible:outline-mark aria-pressed:bg-lifted">
        <span aria-hidden="true" className="h-3 w-3 shrink-0 rounded-full" style={{ backgroundColor: color }} />
        <span className="min-w-0 flex-1"><span className="block text-sm font-medium">{label}</span><span className="block text-xs text-ink-soft">{stateOf({ isBusy, data, error, count: systems.reviewsOf(id, series).length, hasReviews: id !== 'body', isWide: id === 'wall' && Boolean(data) && isMidlineWide(data) })}</span></span>
        <span className="flex items-center gap-1.5 text-sm text-mark"><Ruler {...icon} /> {data ? 'Show' : measure}</span>
      </button>
      <ErrorNote error={error} className="mt-1" />
      {data && hasOutlines && (
        <div className="mt-1 flex flex-wrap gap-2 pl-5.5">
          <Outlines station={station} system={system} series={series} />
          {id !== 'body' && (id === 'vessels' || masksOfSystem(series, id).length > 0) && <button type="button" aria-pressed={isIn3d} className={`${button} min-h-7! px-2! text-xs!`} onClick={toggle3d}><Rotate3d {...icon} /> In 3D</button>}
        </div>
      )}
    </li>
  );
}

/** The spine, the aorta and the build of the trunk of the open series: one press measures each and shows what was found. */
export default function SystemsPanel({ station }) {
  const { systems, main: { series }, isMeasurable, systemDates } = station;
  if (systems.systems.length === 0) return null;
  const { at } = systems;
  return (
    <section aria-labelledby="systems-title" className="space-y-1 border-b border-line p-2">
      <div className="flex items-center justify-between px-2">
        <h2 id="systems-title" className="font-semibold">Spine, aorta and body</h2>
        <IconButton icon={systems.hasMarks ? Eye : EyeOff} label={systems.hasMarks ? 'Hide the lines on the images' : 'Show the lines on the images'} place="left" aria-pressed={systems.hasMarks} onClick={() => systems.setMarks(!systems.hasMarks)} />
      </div>
      {!isMeasurable && <p className="px-2 text-sm text-ink-soft">They can be measured in CT series with several images.</p>}
      {isMeasurable && (
        <>
          <ul>{systems.systems.map((system) => <SystemRow key={`${system.id} ${series.key}`} station={station} system={system} series={series} />)}</ul>
          <div className="flex flex-wrap gap-2 px-2 pt-1">
            <button type="button" className={button} disabled={Boolean(at)} onClick={() => systems.measureAll([series])}><Activity {...icon} /> Measure all</button>
            {systemDates.length > 1 && <button type="button" className={button} disabled={Boolean(at)} onClick={() => systems.measureAll(systemDates)}>On every date</button>}
          </div>
        </>
      )}
      {at && <output className="flex items-center gap-2 px-2 text-sm"><span className="flex-1">{at.label}, {at.date}: {at.place} of {at.total}</span><IconButton icon={X} label="Stop measuring" place="left" onClick={systems.stop} /></output>}
    </section>
  );
}
