import { LoaderCircle } from 'lucide-react';
import { gridClass } from '../lib/layouts';
import ErrorNote from '../ui/ErrorNote';
import ImagePane from './ImagePane';
import SurfacePane from './SurfacePane';

/** The panes of the station: planes of the open series, or of two, and the 3D view. */
export default function ViewportGrid({ station, subjectId }) {
  const { viewer, panes, layout } = station;
  return (
    <div className={`grid min-h-0 flex-1 gap-0.5 ${gridClass(panes, layout === 'wide')}`}>
      {panes.map((pane) => {
        if (pane.kind === 'surface') return <SurfacePane key={pane.id} station={station} />;
        const side = viewer.sides[pane.slot];
        const key = `${pane.id} ${side.series.key}`;
        if (side.error) return <div key={key} className="grid place-items-center p-4"><ErrorNote error={side.error} /></div>;
        if (!side.volume) {
          return (
            <p key={key} role="status" className="flex items-center justify-center gap-2 text-sm text-ink-soft">
              <LoaderCircle className="h-4 w-4 animate-spin motion-reduce:animate-none" aria-hidden="true" /> Reading the series…
            </p>
          );
        }
        return <ImagePane key={key} station={station} pane={pane} side={side} subjectId={subjectId} />;
      })}
    </div>
  );
}
