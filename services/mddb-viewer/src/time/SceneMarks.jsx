import { cameraAxes, dot } from '@panel/lib/mesh-math';
import { areasOn } from '../lib/areas';
import { CUTS, reachOf } from '../lib/region-planes';
import { lengthText, scaleBar } from '../lib/scale-bar';
import AreaSigns from './AreaSigns';

const toMetres = (point) => point.map((mm) => mm / 1000);
const PATIENT_AXES = [['Left', [1, 0, 0]], ['Back', [0, 1, 0]], ['Head', [0, 0, 1]]];
const ARM = 34;

/** The corners of the cut, in order around it. */
function cornersOf({ plane, grid, point }) {
  const { through, across, down } = CUTS[plane];
  const [a, b] = [reachOf(grid, across), reachOf(grid, down)];
  return [[a.min, b.min], [a.max, b.min], [a.max, b.max], [a.min, b.max]].map(([x, y]) => {
    const corner = [0, 0, 0];
    corner[through] = point[through];
    corner[across] = x;
    corner[down] = y;
    return corner;
  });
}

/** The directions of the patient in the corner, turning with the scene. */
function Axes({ camera }) {
  const { right, up } = cameraAxes(camera);
  return (
    <svg viewBox="-60 -60 120 120" aria-hidden="true" className="absolute bottom-1 right-1 h-28 w-28">
      {PATIENT_AXES.map(([name, axis]) => {
        const [x, y] = [dot(axis, right), -dot(axis, up)];
        if (Math.hypot(x, y) < 0.15) return null; // it points at the viewer
        return (
          <g key={name}>
            <path d={`M0 0L${x * ARM} ${y * ARM}`} className="stroke-ink-soft" strokeWidth="1.5" />
            <text x={x * (ARM + 13)} y={y * (ARM + 13) + 4} textAnchor="middle" fontSize="12" className="fill-ink">{name}</text>
          </g>
        );
      })}
    </svg>
  );
}

/** What lies over the 3D view: the cut, the signs of the areas, the directions and a scale. */
export default function SceneMarks({ station, view: { camera, project, metresPerPixel } }) {
  const { overTime, review } = station;
  const { shown, regions, plane, hasCut } = overTime;
  const placeOf = (point) => project(toMetres(point));
  const bar = scaleBar(0.001 / metresPerPixel, 120);
  const corners = cornersOf(overTime).map(placeOf).map(({ x, y }) => `${x},${y}`).join(' ');
  return (
    <div aria-hidden="true" className="pointer-events-none absolute inset-0">
      <svg className="absolute inset-0 h-full w-full" fill="none">
        {hasCut && <polygon data-cut={plane} points={corners} fill={CUTS[plane].color} fillOpacity="0.12" stroke={CUTS[plane].color} strokeWidth="1.25" />}
        {shown.filter(({ key }) => regions[key]?.toCommon).map((date) => <AreaSigns key={date.key} areas={areasOn(station, date)} date={date} placeOf={placeOf} selected={review.selected} />)}
      </svg>
      <Axes camera={camera} />
      {bar && <p className="on-image absolute bottom-2 left-3 font-mono text-xs">{lengthText(bar.mm)}<span className="block h-1.5 border-x border-b border-ink" style={{ width: bar.pixels }} /></p>}
    </div>
  );
}
