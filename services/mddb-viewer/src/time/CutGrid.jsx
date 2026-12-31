import { LoaderCircle } from 'lucide-react';
import CutPane from './CutPane';

/** The same cut through every date, each in a pane of its own. */
export default function CutGrid({ station, isWaiting }) {
  const { overTime } = station;
  const { dates, regions, placed } = overTime;
  const columns = dates.length > 4 ? 'sm:grid-cols-3' : 'sm:grid-cols-2';
  return (
    <div className={`grid min-h-0 flex-1 auto-rows-[minmax(12rem,1fr)] grid-cols-1 gap-0.5 overflow-y-auto ${dates.length > 1 ? columns : ''}`}>
      {dates.map((date) => (regions[date.key]?.cube
        ? <CutPane key={date.key} station={station} date={date} isFirst={date.key === placed[0].key} />
        : (
          <section key={date.key} aria-label={date.date} className="flex flex-col items-center justify-center gap-2 border border-line p-4 text-center text-sm text-ink-soft">
            <h3 className="font-mono" style={{ color: date.color }}>{date.date}</h3>
            {isWaiting
              ? <p role="status" className="flex items-center gap-2"><LoaderCircle className="h-4 w-4 animate-spin motion-reduce:animate-none" aria-hidden="true" /> Placing this date…</p>
              : <p>This date cannot be shown here. The reason is above.</p>}
          </section>
        )))}
    </div>
  );
}
