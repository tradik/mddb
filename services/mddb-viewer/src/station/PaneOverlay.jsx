import { edgeLetters } from '@panel/lib/reading-layout';
import { formatValue } from '@panel/lib/dicom-format';
import { lengthText, scaleBar } from '../lib/scale-bar';

const EDGES = {
  left: 'left-2 top-1/2 -translate-y-1/2', right: 'right-8 top-1/2 -translate-y-1/2', top: 'left-1/2 top-1 -translate-x-1/2', bottom: 'bottom-1 left-1/2 -translate-x-1/2',
};
const corner = 'absolute leading-snug';
/** The share of the pane the scale bar may take. */
const BAR_SHARE = 0.25;

/**
 * The texts in the corners of an image and the sides of the patient at its
 * edges. `facts` is `{ subjectId, date, name, modality, planeLabel, color,
 * index, count, position }`; `picture` may be missing while the first loads.
 */
export default function PaneOverlay({ facts, picture, geometry, axes, box, zoom, area, children }) {
  const letters = geometry && edgeLetters(geometry, axes);
  const info = picture?.info;
  const hasScale = info && info.pixelWidthMm !== null;
  const bar = hasScale ? scaleBar(box.width / geometry.widthMm, area.width * BAR_SHARE) : null;
  return (
    <div className="on-image pointer-events-none absolute inset-0 font-mono text-[0.6875rem] text-ink @lg:text-xs">
      <div className={`${corner} left-2 top-1.5 max-w-[55%]`}>
        <p className="truncate font-semibold">{facts.subjectId}</p>
        <p>{facts.date}</p>
        <p className="truncate text-ink-soft">{facts.name}</p>
      </div>
      <div className={`${corner} right-8 top-1.5 max-w-[42%] text-right`}>
        <p className="font-semibold"><span aria-hidden="true" className="mr-1.5 inline-block h-2.5 w-2.5 rounded-full" style={{ backgroundColor: facts.color }} />{facts.modality} {facts.planeLabel}</p>
        <p>{facts.index + 1}/{facts.count}</p>
        {facts.position && <p className="text-ink-soft">{facts.position}</p>}
      </div>
      <div className={`${corner} bottom-1.5 left-2`}>
        {children}
        {info && <p>C {formatValue(info.center)}  W {formatValue(info.width)}</p>}
        <p className="text-ink-soft">Zoom {zoom.toFixed(1)}×</p>
      </div>
      <div className={`${corner} bottom-1.5 right-8 flex flex-col items-end`}>
        {hasScale && <p className="hidden text-ink-soft @md:block">{info.pixelWidthMm.toFixed(2)} × {info.pixelHeightMm.toFixed(2)} mm/px</p>}
        {info && !hasScale && <p className="text-ink-soft">No scale stored</p>}
        {bar && (
          <p className="flex flex-col items-end">{lengthText(bar.mm)}
            <span aria-hidden="true" className="h-1.5 border-x border-b border-ink" style={{ width: bar.pixels }} />
          </p>
        )}
      </div>
      {letters && Object.entries(letters).map(([edge, letter]) => <span key={edge} className={`absolute text-base font-semibold ${EDGES[edge]}`}>{letter}</span>)}
    </div>
  );
}
