import { Contrast, Crosshair, Hand, Layers, Lock, LockOpen, RotateCcw, ZoomIn } from 'lucide-react';
import { TOOLS } from '../lib/pane-input';
import { PLANES } from '../lib/plane-geometry';
import { SYNC_RULES } from '../lib/series-sync';
import ImagingViewerHelp from './ImagingViewerHelp';
import { pressedClass, secondaryButton } from './training-styles';

const ICONS = { crosshair: Crosshair, scroll: Layers, window: Contrast, zoom: ZoomIn, pan: Hand };
const button = `${secondaryButton} ${pressedClass} px-2! py-1!`;
const icon = { className: 'h-4 w-4', 'aria-hidden': true };

/** The choice of plane and the lock while two series stand side by side. */
function BesideControls({ viewer, plane }) {
  const { locked, rule } = viewer;
  const LockIcon = locked ? Lock : LockOpen;
  return (
    <>
      <fieldset aria-label="Plane of both series" className="flex min-w-0 gap-1">
        {Object.entries(PLANES).map(([id, { label }]) => (
          <button key={id} type="button" aria-pressed={plane === id} onClick={() => viewer.setOnly(id)} className={button}>{label}</button>
        ))}
      </fieldset>
      <button type="button" aria-pressed={locked} onClick={() => viewer.setLocked(!locked)} className={button}><LockIcon {...icon} /> Move together</button>
      <output className="block max-w-md text-xs text-fg-muted">{locked ? SYNC_RULES[rule] : 'Each series moves on its own.'}</output>
    </>
  );
}

/** The tools for the images; `plane` is the one both series show side by side. */
export default function ImagingViewerToolbar({ viewer, plane }) {
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-line px-3 py-1.5">
      <fieldset aria-label="Image tools" className="flex min-w-0 flex-wrap items-center gap-1">
        {TOOLS.map(({ id, label }) => {
          const Icon = ICONS[id];
          return (
            <button key={id} type="button" aria-pressed={viewer.tool === id} onClick={() => viewer.setTool(id)} className={button}><Icon {...icon} /> {label}</button>
          );
        })}
        <button type="button" onClick={viewer.reset} className={button} title="Puts zoom, picture position and window back"><RotateCcw {...icon} /> Reset</button>
        <ImagingViewerHelp />
      </fieldset>
      {viewer.sides.length > 1 && <BesideControls viewer={viewer} plane={plane} />}
    </div>
  );
}
