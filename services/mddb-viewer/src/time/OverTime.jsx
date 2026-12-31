import ErrorNote from '../ui/ErrorNote';
import CutControls from './CutControls';
import CutGrid from './CutGrid';
import LiverDates from './LiverDates';
import OrganNote from './OrganNote';
import PairView from './PairView';
import TargetNote from './TargetNote';
import TimeBar from './TimeBar';
import TimeScene from './TimeScene';

/** The same place on every date at once: all outlines in one 3D view, and the same cut through each study. */
export default function OverTime({ station }) {
  const { overTime } = station;
  const { grid, dates, regions, retry, mode } = overTime;
  const problemOf = ({ key }) => regions[key]?.error ?? regions[key]?.outlineError;
  const failed = dates.filter(problemOf);
  const isWaiting = dates.length === 0 || (!grid && failed.length < dates.length);
  return (
    <section aria-label={`${overTime.label} over time`} className="flex min-h-0 flex-1 flex-col">
      <TimeBar station={station} />
      <TargetNote station={station} />
      {failed.length > 0 && (
        <div className="space-y-1 border-b border-line p-2">
          {failed.map((date) => <ErrorNote key={date.key} error={{ message: `${date.date}: ${problemOf(date).message}` }} onRetry={retry} />)}
        </div>
      )}
      <div className="grid min-h-0 flex-1 grid-cols-1 overflow-y-auto lg:grid-cols-[minmax(20rem,5fr)_6fr] lg:overflow-hidden">
        <TimeScene station={station} isWaiting={isWaiting} />
        <div className="flex min-h-0 min-w-0 flex-col border-l border-line">
          {mode === 'dates' ? <CutGrid station={station} isWaiting={isWaiting} /> : <PairView station={station} />}
          {grid && <CutControls station={station} />}
        </div>
      </div>
      <LiverDates station={station} />
      <OrganNote key={overTime.label} station={station} />
    </section>
  );
}
