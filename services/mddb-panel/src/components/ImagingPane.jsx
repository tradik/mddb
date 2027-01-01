import { useEffect, useId, useRef } from 'react';
import { Maximize2, Minimize2 } from 'lucide-react';
import { PLANES, movedTo, voxelAt } from '../lib/plane-geometry';
import { pictureBox } from '../lib/plane-view';
import { attachPaneInput } from '../lib/pane-input';
import { useElementSize } from '../lib/use-element-size';
import { readingGeometry } from '../lib/reading-layout';
import { usePicture } from '../lib/use-pictures';
import ImagingError from './ImagingError';
import ImagingPicture from './ImagingPicture';
import { secondaryButton } from './training-styles';
import { paneButton, paneClass, paneHeader } from './viewer-styles';

const CURSORS = { crosshair: 'cursor-crosshair', scroll: 'cursor-ns-resize', window: 'cursor-move', zoom: 'cursor-zoom-in', pan: 'cursor-grab' };

/**
 * One plane of one series. `viewer` is the state of useViewer and `side` one
 * of its sides. `mask` is outlined when given; `version` changes when masks
 * do. `points` are drawn on it and `onMark` sets one at the crosshair.
 */
export default function ImagingPane({ viewer, side, plane, collection, mask, version, points, onMark, onToggleOnly }) {
  const { series, volume, voxel, slot } = side;
  const { label, axis, color } = PLANES[plane];
  const helpId = useId();
  const frameRef = useRef(null);
  const area = useElementSize(frameRef);
  const count = volume.size[axis];
  const index = voxel[axis];
  const view = viewer.viewOf(plane);
  const request = { collection, key: series.key, plane, ...viewer.window, ...(mask && { mask: mask.key, outline: mask.label, version }) };
  const { picture, isCurrent, error, retry } = usePicture(viewer.loader, `${slot} ${series.key} ${plane}`, request, index, count);
  const geometry = picture && readingGeometry(picture.geometry, volume.axes);

  const moveTo = (target) => viewer.move(slot, movedTo(voxel, axis, target, volume.size));
  const pointTo = ({ x, y }) => {
    if (!picture || !area) return;
    const box = pictureBox(area, geometry, view);
    viewer.move(slot, voxelAt({ x: (x - box.left) / box.width, y: (y - box.top) / box.height }, geometry, voxel, volume.size));
  };
  // The listeners stay attached; they read the pane as it is at the event.
  const pane = useRef(null);
  useEffect(() => {
    pane.current = {
      tool: viewer.tool, setTool: viewer.setTool, index, last: count - 1, moveTo, pointTo, view, area: area ?? { width: 1, height: 1 },
      setView: (next) => viewer.setView(plane, next), window: picture?.info, setWindow: viewer.setWindow, toggleOnly: onToggleOnly, mark: onMark,
    };
  });
  useEffect(() => {
    frameRef.current.tabIndex = 0; // it takes the focus once its keys do something
    return attachPaneInput(frameRef.current, () => pane.current);
  }, []);

  const alone = viewer.only === plane;
  const name = viewer.sides.length > 1 ? `${label}, ${series.studyDate}` : label;
  return (
    <section aria-label={name} className={paneClass}>
      <div className={paneHeader}>
        <h3 className="flex min-w-0 items-center gap-1.5 font-semibold">
          <span aria-hidden="true" className="h-3 w-3 shrink-0 rounded-sm border border-line-strong" style={{ backgroundColor: color }} />
          <span className="truncate">{name}</span>
        </h3>
        <label className="flex min-w-0 flex-1 items-center gap-2">
          <input type="range" min={1} max={count} value={index + 1} disabled={count === 1} onChange={(e) => moveTo(Number(e.target.value) - 1)}
            aria-label={`${name}, position`} aria-valuetext={`${index + 1} of ${count}`} className="min-w-0 flex-1 accent-primary-600" />
          <span className="tabular-nums">{index + 1}/{count}</span>
        </label>
        {onToggleOnly && (
          <button type="button" aria-pressed={alone} onClick={onToggleOnly} className={paneButton} aria-label={`Show only ${label.toLowerCase()}`} title={alone ? 'Show all planes' : 'Show only this plane'}>
            {alone ? <Minimize2 className="h-4 w-4" aria-hidden="true" /> : <Maximize2 className="h-4 w-4" aria-hidden="true" />}
          </button>
        )}
      </div>
      <output className="block h-0.5" aria-label={isCurrent ? undefined : 'Loading image'}>
        {!isCurrent && <span className="block h-full animate-pulse bg-accent motion-reduce:animate-none" />}
      </output>
      <div ref={frameRef} role="application" aria-label={`${name} image`} aria-describedby={helpId}
        className={`relative min-h-0 flex-1 touch-none select-none overflow-hidden bg-black focus:outline-none focus-visible:outline-2 focus-visible:-outline-offset-4 focus-visible:outline-white ${CURSORS[viewer.tool]}`}>
        {picture && area && <ImagingPicture picture={picture} geometry={geometry} axes={volume.axes} plane={plane} count={count} area={area} view={view} voxel={voxel} points={points} />}
        <span id={helpId} className="sr-only">Arrow keys, Page Up and Page Down move through the positions. The Keys and mouse help lists every key.</span>
      </div>
      {error && (
        <div className="max-h-1/2 overflow-y-auto px-2 pb-2">
          <ImagingError error={error} />
          <button type="button" className={secondaryButton} onClick={retry}>Try again</button>
        </div>
      )}
    </section>
  );
}
