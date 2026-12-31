import { Contrast, Crosshair, Hand, Layers, Lock, LockOpen, RotateCcw, ZoomIn } from 'lucide-react';
import { TOOLS } from '../lib/pane-input';
import { PLANES } from '../lib/plane-geometry';
import ImagingViewerHelp from './ImagingViewerHelp';
import { pressedClass, secondaryButton } from './training-styles';

const ICONS = { crosshair: Crosshair, scroll: Layers, window: Contrast, zoom: ZoomIn, pan: Hand };
const button = `${secondaryButton} ${pressedClass} px-2! py-1!`;
const icon = { className: 'h-4 w-4', 'aria-hidden': true };

const RULES = {
  millimetres: 'Matched by slice position in millimetres: the series share a frame of reference and a grid.',
  relative: 'Matched by share of the scanned range only. The series do not share a frame of reference and a grid, so the same place in the body can lie elsewhere.',
};

/** The choice of plane and the lock while two series stand side by side. */
function BesideControls({ viewer, plane }) {
  const { locked, rule } = viewer;
  const LockIcon = locked ? Lock : LockOpen;
  return (
    <>
      <div role="group" aria-label="Plane of both series" className="flex gap-1">
        {Object.entries(PLANES).map(([id, { label }]) => (
          <button key={id} type="button" aria-pressed={plane === id} onClick={() => viewer.setOnly(id)} className={button}>{label}</button>
        ))}
      </div>
      <button type="button" aria-pressed={locked} onClick={() => viewer.setLocked(!locked)} className={button}><LockIcon {...icon} /> Move together</button>
      <p role="status" className="max-w-md text-xs text-fg-muted">{locked ? RULES[rule] : 'Each series moves on its own.'}</p>
    </>
  );
}

/** The tools for the images; `plane` is the one both series show side by side. */
export default function ImagingViewerToolbar({ viewer, plane }) {
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-line px-3 py-1.5">
      <div role="group" aria-label="Image tools" className="flex flex-wrap items-center gap-1">
        {TOOLS.map(({ id, label }) => {
          const Icon = ICONS[id];
          return (
            <button key={id} type="button" aria-pressed={viewer.tool === id} onClick={() => viewer.setTool(id)} className={button}><Icon {...icon} /> {label}</button>
          );
        })}
        <button type="button" onClick={viewer.reset} className={button} title="Puts zoom, picture position and window back"><RotateCcw {...icon} /> Reset</button>
        <ImagingViewerHelp />
      </div>
      {viewer.sides.length > 1 && <BesideControls viewer={viewer} plane={plane} />}
    </div>
  );
}
