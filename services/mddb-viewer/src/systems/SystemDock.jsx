import { useState } from 'react';
import { LoaderCircle, X } from 'lucide-react';
import { SUGGESTIONS } from '../lib/statements';
import RangesSwitch from '../ranges/RangesSwitch';
import ReferenceRanges from '../ranges/ReferenceRanges';
import ErrorNote from '../ui/ErrorNote';
import IconButton from '../ui/IconButton';
import { button } from '../ui/styles';
import AortaView from './AortaView';
import AppendixView from './AppendixView';
import BodyDates from './BodyDates';
import BodyView from './BodyView';
import BowelView from './BowelView';
import EnthesesView from './EnthesesView';
import ReducedNote from './ReducedNote';
import SpineView from './SpineView';
import SystemChange from './SystemChange';
import VesselsView from './VesselsView';
import WallView from './WallView';

const VIEWS = { spine: SpineView, aorta: AortaView, body: BodyView, wall: WallView, bowel: BowelView, vessels: VesselsView, appendix: AppendixView, entheses: EnthesesView };

function ThisDate({ station, system: { id, measure } }) {
  const { systems, main: { series } } = station;
  const [data, error] = [systems.dataOf(id, series), systems.errorOf(id, series)];
  const View = VIEWS[id];
  if (data) return <><ErrorNote error={error} className="mb-3" /><ReducedNote reduced={data.reducedResolution} /><View key={series.key} station={station} series={series} data={data} /><div className="mt-3 max-w-3xl"><ReferenceRanges ranges={station.ranges} references={data.references} /></div></>;
  if (systems.at) return <p role="status" className="flex items-center gap-2 text-sm"><LoaderCircle className="h-4 w-4 animate-spin text-mark motion-reduce:animate-none" aria-hidden="true" /> Measuring: {systems.at.label}, {systems.at.date}. This can take a minute.</p>;
  if (error) return <ErrorNote error={error} onRetry={() => systems.measure(id, [series])} />;
  return <p className="flex flex-wrap items-center gap-3 text-sm">This study is not measured yet. <button type="button" className={button} onClick={() => systems.measure(id, [series])}>{measure}</button></p>;
}

function OverTime({ station, id }) {
  return (
    <div className="space-y-4">
      {id === 'body' && <BodyDates station={station} list={station.systemDates} />}
      <SystemChange key={id} station={station} id={id} list={station.systemDates} />
    </div>
  );
}

/** What was measured of a system, below the images: on the open date, or what changed between two dates. */
export default function SystemDock({ station }) {
  const { systems, main: { series }, systemDates, isMeasurable } = station;
  const [isOverTime, setOverTime] = useState(false);
  const system = systems.systems.find(({ id }) => id === systems.shown);
  if (!system || !isMeasurable) return null;
  const hasDates = systemDates.length > 1;
  const isChange = hasDates && isOverTime;
  const disclaimer = systems.dataOf(system.id, series)?.disclaimer;
  return (
    <section data-own-keys aria-label={`${system.label}, measurements`} className="flex max-h-[48%] min-h-48 shrink-0 flex-col border-t border-edge bg-panel">
      <div className="flex items-start gap-2 border-b border-line px-3 py-1.5">
        <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
        <div role="group" aria-label="What is shown" className="flex flex-wrap gap-1">{systems.systems.map(({ id, label }) => <button key={id} type="button" aria-pressed={id === system.id} className={button} onClick={() => station.showSystem(id)}>{label}</button>)}</div>
        {hasDates && (
          <div role="group" aria-label="Dates" className="ml-2 flex gap-1">
            <button type="button" aria-pressed={!isChange} className={button} onClick={() => setOverTime(false)}>{series.studyDate}</button>
            <button type="button" aria-pressed={isChange} className={button} onClick={() => setOverTime(true)}>Changes over time</button>
          </div>
        )}
        <span className="ml-auto"><RangesSwitch ranges={station.ranges} /></span>
        </div>
        <IconButton icon={X} label="Close the measurements" place="left" onClick={() => systems.setShown(null)} />
      </div>
      <div className="min-h-0 flex-1 overflow-auto p-3">
        {isChange ? <OverTime station={station} id={system.id} /> : <ThisDate station={station} system={system} />}
        <p className="mt-4 border-t border-line pt-2 text-xs text-ink-soft">{SUGGESTIONS} {disclaimer}</p>
      </div>
    </section>
  );
}
