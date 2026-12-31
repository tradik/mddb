import { useEffect, useRef } from 'react';
import { attachPaneInput, DRAGS, PRESSES } from '@panel/lib/pane-input';
import { draggedWindow, pictureBox } from '@panel/lib/plane-view';
import { useElementSize } from '@panel/lib/use-element-size';
import { closeView } from '../lib/close-up';
import { CUTS, cutGeometry, offsetText, placeIn, pointAt, reachOf } from '../lib/region-planes';
import { lengthText, scaleBar } from '../lib/scale-bar';
import { OVER_TIME } from '../lib/use-station';
import { TOOLS } from '../lib/tools';

const EDGES = { left: 'left-1.5 top-1/2 -translate-y-1/2', right: 'right-1.5 top-1/2 -translate-y-1/2', top: 'left-1/2 top-1 -translate-x-1/2', bottom: 'bottom-1 left-1/2 -translate-x-1/2' };
const OPTIONS = {
  drags: { ...DRAGS, window: (pane, start, travel) => pane.setWindow(draggedWindow(start.window, travel)) },
  presses: PRESSES,
  keys: () => undefined, // the station has the keys, see station-keys
};
/** Moves of the wheel and the arrow keys, in millimetres. */
const LEVEL_MM = 1;

/** The state of a cut and what the mouse and the keys can do with it. */
function paneOf({ station, dateKey, cut, geometry, area, view, box }) {
  const { overTime } = station;
  const tool = overTime.isPicking ? 'crosshair' : station.tool;
  const { point, grid, change } = overTime;
  const { min, max } = reachOf(grid, cut.through);
  const step = (dx, dy) => overTime.setPoint(point.with(cut.across, point[cut.across] + dx).with(cut.down, point[cut.down] + dy * cut.downSign));
  const take = (at) => (overTime.isPicking ? overTime.pick(dateKey, at) : overTime.setPoint(at));
  return {
    tool, view, area: area ?? { width: 1, height: 1 }, window: overTime.window, index: (point[cut.through] - min) / LEVEL_MM, last: (max - min) / LEVEL_MM,
    moveTo: (index) => overTime.moveAlong(cut.through, min + index * LEVEL_MM),
    pointTo: ({ x, y }) => box && take(pointAt(geometry, cut, point, { x: (x - box.left) / box.width, y: (y - box.top) / box.height })),
    setView: overTime.setView,
    setWindow: (window) => change({ window }),
    step,
    mark: () => undefined,
  };
}

/** The crosshair at the common point, open in the middle. */
function Cross({ at: { x, y }, color }) {
  const d = `M${x - 28} ${y}h16M${x + 12} ${y}h16M${x} ${y - 28}v16M${x} ${y + 12}v16`;
  return (
    <>
      <path d={d} stroke="black" strokeOpacity="0.65" strokeWidth="4" />
      <path d={d} stroke={color} strokeWidth="2" />
    </>
  );
}

/**
 * The frame of a cut: mouse and keys, the letters of the sides, a scale and
 * the crosshair. `children(box, geometry)` draws the images and
 * `marks({ placeOf, box, geometry })` what lies on them, in an SVG of the pane.
 * `note` stands at its foot, and a place that is clicked belongs to the date `dateKey`.
 */
export default function CutFrame({ station, dateKey, label, color, title, isFirst, marks, note, children }) {
  const { overTime, tool, register } = station;
  const { plane, point, grid, hasCross, closeUp } = overTime;
  const cut = CUTS[plane];
  const geometry = cutGeometry(grid, cut);
  const ref = useRef(null);
  const area = useElementSize(ref);
  const shareOf = (at) => {
    const { x, y } = placeIn(geometry, cut, at);
    return { x: x / geometry.widthMm, y: y / geometry.heightMm };
  };
  const view = area && closeUp ? closeView(area, geometry, shareOf(closeUp)) : overTime.view;
  const box = area && pictureBox(area, geometry, view);
  const current = useRef(null);
  useEffect(() => {
    current.current = paneOf({ station, dateKey, cut, geometry, area, view, box });
  });
  useEffect(() => attachPaneInput(ref.current, () => current.current, OPTIONS), []);
  // All cuts move together, so one of them is enough for the keys.
  useEffect(() => (isFirst ? register(OVER_TIME, current) : undefined), [isFirst, register]);

  const placeOf = (at) => {
    const { x, y } = shareOf(at);
    return { x: box.left + x * box.width, y: box.top + y * box.height };
  };
  const bar = box && scaleBar(box.width / geometry.widthMm, area.width / 4);
  const { cursor } = TOOLS.find(({ id }) => id === (overTime.isPicking ? 'crosshair' : tool)) ?? { cursor: '' };
  return (
    <section aria-label={label} className="relative min-h-0 min-w-0 overflow-hidden bg-black outline-1 -outline-offset-1 outline-line">
      <div ref={ref} role="application" tabIndex={0} aria-label={`${label}, ${cut.label.toLowerCase()} cut, ${offsetText(cut.through, point[cut.through])}`}
        className={`absolute inset-0 touch-none select-none overflow-hidden focus-visible:outline-2 focus-visible:-outline-offset-3 focus-visible:outline-mark ${cursor}`}>
        {box && children(box, geometry)}
        {box && (
          <svg aria-hidden="true" className="pointer-events-none absolute inset-0 h-full w-full" fill="none">
            {marks?.({ placeOf, box, geometry })}
            {hasCross && <Cross at={placeOf(point)} color={color} />}
          </svg>
        )}
        <div className="on-image pointer-events-none absolute inset-0 font-mono text-xs">
          <div className="absolute left-2 top-1.5">{title}</div>
          {Object.entries(cut.letters).map(([edge, letter]) => <span key={edge} className={`absolute text-base font-semibold ${EDGES[edge]}`}>{letter}</span>)}
          {bar && <p className="absolute bottom-1.5 right-2 flex flex-col items-end">{lengthText(bar.mm)}<span aria-hidden="true" className="h-1.5 border-x border-b border-ink" style={{ width: bar.pixels }} /></p>}
        </div>
      </div>
      {note}
    </section>
  );
}
