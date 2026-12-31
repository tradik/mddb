import { Ruler, Trash2 } from 'lucide-react';
import { formatValue } from '@panel/lib/dicom-format';
import { PLANES } from '@panel/lib/plane-geometry';
import { distanceMm } from '../lib/use-distances';
import IconButton from '../ui/IconButton';
import { button, icon } from '../ui/styles';

/** The distances measured since the studies were opened, each with a way back to its image. */
export default function DistancesTab({ station }) {
  const { distances: { list, remove }, viewer, goTo } = station;
  return (
    <div className="space-y-3 text-sm">
      {list.length === 0 && (
        <>
          <p className="text-ink-soft">No distances yet. Choose the tool and drag from one end to the other.</p>
          <button type="button" className={button} onClick={() => station.setTool('measure')}><Ruler {...icon} /> Measure a distance</button>
        </>
      )}
      <ul className="divide-y divide-line">
        {list.map((distance) => {
          const text = `${formatValue(distanceMm(distance))} mm`;
          const { label, axis } = PLANES[distance.plane];
          return (
            <li key={distance.id} className="flex items-center gap-2 py-1">
              <button type="button" onClick={() => goTo(distance.seriesKey, { [axis]: distance.index })} className="min-w-0 flex-1 rounded-sm px-1 py-1 text-left hover:bg-lifted focus-visible:outline-2 focus-visible:outline-mark">
                <span className="block font-mono text-base text-mark">{text}</span>
                <span className="block text-xs text-ink-soft">{distance.studyDate}, {label.toLowerCase()} {distance.index + 1}</span>
              </button>
              <IconButton icon={Trash2} label={`Delete ${text}`} place="left" onClick={() => remove(distance.id)} />
            </li>
          );
        })}
      </ul>
      <p className="text-xs text-ink-faint">Distances stay until you close the studies{viewer.sides.length > 1 && ', on both dates'}. They are not stored on the server.</p>
    </div>
  );
}
