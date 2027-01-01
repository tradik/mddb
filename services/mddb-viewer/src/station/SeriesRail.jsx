import { useState } from 'react';
import { ChevronRight, Columns2, Layers2 } from 'lucide-react';
import { isUsable, mainSeries, seriesName, unusableReason } from '@panel/lib/dicom-format';
import { plural, studyOfSeries } from '../lib/worklist';
import IconButton from '../ui/IconButton';
import Thumbnail from '../ui/Thumbnail';

/** The border of a series: open, beside or over the open one, or neither. */
function borderOf(isMain, isSecond) {
  if (isMain) return 'border-mark bg-raised';
  return isSecond ? 'border-info bg-raised' : 'border-line';
}

/** One series: its picture opens it, and the buttons put it beside or over the open one. */
function SeriesCard({ station, series }) {
  const { viewer, main, second, mode } = station;
  const isMain = series.key === main.series.key;
  const isSecond = series.key === second?.series.key;
  const usable = isUsable(series);
  const badge = second && ((isMain && 'A') || (isSecond && 'B'));
  return (
    <li className={`relative rounded-sm border ${borderOf(isMain, isSecond)}`}>
      <button type="button" disabled={!usable} aria-pressed={isMain} aria-label={`Open ${seriesName(series)}, ${series.studyDate}`} onClick={() => station.open(series.key)}
        className="flex w-full items-center gap-2 p-1.5 text-left enabled:hover:bg-lifted focus-visible:outline-2 focus-visible:outline-mark">
        <Thumbnail loader={viewer.loader} collection={station.collection} series={series} className="h-16 w-16" />
        <span className="min-w-0 flex-1 text-xs">
          <span className="line-clamp-2 font-medium text-ink">{seriesName(series)}</span>
          <span className="block text-ink-soft">{usable ? `${series.modality}, ${plural(series.sliceCount, 'image')}` : unusableReason(series)}</span>
        </span>
      </button>
      {badge && <span className="absolute left-2.5 top-2.5 rounded-sm bg-black/80 px-1.5 font-mono text-xs font-semibold text-mark">{badge}</span>}
      {usable && !isMain && (
        <div className="flex justify-end border-t border-line">
          <IconButton icon={Columns2} label="Side by side" aria-pressed={isSecond && mode === 'beside'} onClick={() => station.compareWith(series.key, false)} />
          <IconButton icon={Layers2} label="Lay over the open one" place="end" aria-pressed={isSecond && mode === 'fusion'} onClick={() => station.compareWith(series.key, true)} />
        </div>
      )}
    </li>
  );
}

/** A study with its series; another study shows its main one until it is opened up. */
function Study({ station, study, isOpenStudy }) {
  const [isExpanded, setExpanded] = useState(false);
  const all = study.series.map(({ key }) => station.seriesList.find((series) => series.key === key));
  const main = mainSeries(all);
  const shown = isOpenStudy || isExpanded || !main ? all : [main];
  return (
    <section aria-label={`Study of ${study.studyDate}`}>
      <h3 className="flex items-baseline justify-between px-0.5 pb-1 text-sm"><time dateTime={study.studyDate} className="font-mono font-semibold">{study.studyDate}</time><span className="text-xs text-ink-soft">{study.bodyPart}</span></h3>
      <ul className="space-y-1.5">{shown.map((series) => <SeriesCard key={series.key} station={station} series={series} />)}</ul>
      {!isOpenStudy && all.length > shown.length && (
        <button type="button" onClick={() => setExpanded(true)} className="mt-1 flex min-h-6 items-center gap-1 text-xs text-ink-soft hover:text-ink focus-visible:outline-2 focus-visible:outline-mark"><ChevronRight className="h-3.5 w-3.5" aria-hidden="true" /> All {all.length} series</button>
      )}
    </section>
  );
}

/** The studies of the person: the series of the open one, and the other dates below. */
export default function SeriesRail({ station }) {
  const { studies, main } = station;
  const own = studyOfSeries(studies, main.series.key);
  const others = studies.filter((study) => study !== own).toReversed();
  return (
    <nav data-own-keys aria-label="Series" className="w-52 shrink-0 space-y-4 overflow-y-auto border-r border-line bg-panel p-2">
      <Study key={own.key} station={station} study={own} isOpenStudy />
      {others.length > 0 && <h2 className="border-t border-line pt-3 text-xs font-semibold text-ink-soft">Other dates</h2>}
      {others.map((study) => <Study key={study.key} station={station} study={study} />)}
    </nav>
  );
}
