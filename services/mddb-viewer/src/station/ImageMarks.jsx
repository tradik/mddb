import { colorOfAxis } from '@panel/lib/plane-geometry';
import { formatValue } from '@panel/lib/dicom-format';
import { FOCUS_COLOR, isFocus, isPossibleStone } from '../lib/dense-foci';
import { mmText } from '../lib/diameters';
import { shareIn, voxelIn } from '../lib/image-place';
import { isSystemReview } from '../lib/system-reviews';
import { distanceMm } from '../lib/use-distances';
import StoneArrow from './StoneArrow';

/** A line drawn dark and, on top, thinner in its colour: visible on any picture. */
function Line({ d, color }) {
  return (
    <>
      <path d={d} fill="none" stroke="black" strokeOpacity="0.65" strokeWidth="3.5" />
      <path d={d} fill="none" stroke={color} strokeWidth="1.25" />
    </>
  );
}

const GAP = 12;
const TICK = 5;
/** Suspicious areas; no organ and no plane has this colour. */
export const AREA_COLOR = '#ff80ff';
const AREA_MARGIN = 4;
const FOCUS_MARGIN = 5;

/** Two lines that stop short of the place, each in the colour of the plane it stands for. */
function CrosshairLines({ at: { x, y }, box, geometry: { across, down } }) {
  const [right, bottom] = [box.left + box.width, box.top + box.height];
  return (
    <>
      <Line color={colorOfAxis(across.axis)} d={`M${x} ${box.top}V${Math.max(box.top, y - GAP)}M${x} ${Math.min(bottom, y + GAP)}V${bottom}`} />
      <Line color={colorOfAxis(down.axis)} d={`M${box.left} ${y}H${Math.max(box.left, x - GAP)}M${Math.min(right, x + GAP)} ${y}H${right}`} />
    </>
  );
}

function Distance({ distance, place }) {
  const [a, b] = [place(distance.a), place(distance.b)];
  const mark = 'var(--color-mark)';
  const tick = ({ x, y }) => `M${x - TICK} ${y}h${2 * TICK}M${x} ${y - TICK}v${2 * TICK}`;
  return (
    <>
      <Line color={mark} d={`M${a.x} ${a.y}L${b.x} ${b.y}`} />
      <Line color={mark} d={`${tick(a)}${tick(b)}`} />
      <text x={b.x + 9} y={b.y - 7} fontSize="13" paintOrder="stroke" stroke="black" strokeWidth="3" className="fill-mark font-mono">{formatValue(distanceMm(distance))} mm</text>
    </>
  );
}

/** A numbered ring around a point an organ is grown from. */
function Seed({ at: { x, y }, number }) {
  return (
    <>
      <circle cx={x} cy={y} r="6" fill="none" stroke="black" strokeWidth="4" strokeOpacity="0.65" />
      <circle cx={x} cy={y} r="6" fill="none" stroke="white" strokeWidth="1.5" />
      <text x={x + 9} y={y + 4} fontSize="12" paintOrder="stroke" stroke="black" strokeWidth="3" className="fill-white font-mono">{number}</text>
    </>
  );
}

/** The box around a suspicious area. The selected one is drawn stronger and has its middle marked. */
function AreaBox({ area: { bounds, centre, label }, isSelected, placeOf, geometry: { across, down } }) {
  const [x, y] = [bounds[`${across.axis}s`], bounds[`${down.axis}s`]];
  const a = placeOf({ ...centre, [across.axis]: x.start - 0.5, [down.axis]: y.start - 0.5 });
  const b = placeOf({ ...centre, [across.axis]: x.end - 0.5, [down.axis]: y.end - 0.5 });
  const [left, top] = [Math.min(a.x, b.x) - AREA_MARGIN, Math.min(a.y, b.y) - AREA_MARGIN];
  const [right, bottom] = [Math.max(a.x, b.x) + AREA_MARGIN, Math.max(a.y, b.y) + AREA_MARGIN];
  return (
    <g data-area={label}>
      <path d={`M${left} ${top}H${right}V${bottom}H${left}Z`} fill="none" stroke="black" strokeOpacity="0.65" strokeWidth={isSelected ? 5 : 3.5} />
      <path d={`M${left} ${top}H${right}V${bottom}H${left}Z`} fill="none" stroke={AREA_COLOR} strokeWidth={isSelected ? 2.5 : 1.25} strokeDasharray={isSelected ? undefined : '6 3'} />
    </g>
  );
}

/** The ring around a dense focus, with four ticks, so that it is no crosshair and no box, and an arrow to a possible stone. */
function FocusRing({ area, isSelected, placeOf, geometry: { across, down } }) {
  const { bounds, centre, label } = area;
  const { x, y } = placeOf(centre);
  const corner = placeOf({ ...centre, [across.axis]: bounds[`${across.axis}s`].end, [down.axis]: bounds[`${down.axis}s`].end });
  const r = Math.max(9, Math.hypot(corner.x - x, corner.y - y) + FOCUS_MARGIN);
  const d = `M${x - r} ${y}A${r} ${r} 0 1 1 ${x + r} ${y}A${r} ${r} 0 1 1 ${x - r} ${y}M${x - r - 6} ${y}h6M${x + r} ${y}h6M${x} ${y - r - 6}v6M${x} ${y + r}v6`;
  return (
    <g data-focus={label}>
      <path d={d} fill="none" stroke="black" strokeOpacity="0.65" strokeWidth={isSelected ? 5.5 : 4} />
      <path d={d} fill="none" stroke={FOCUS_COLOR} strokeWidth={isSelected ? 3 : 1.75} />
      {isPossibleStone(area) && <StoneArrow x={x} y={y} gap={r * Math.SQRT1_2} color={FOCUS_COLOR} />}
      <text x={x} y={y + r + 20} textAnchor="middle" fontSize="13" paintOrder="stroke" stroke="black" strokeWidth="3" fill={FOCUS_COLOR} className="font-mono">{mmText(area.maxDiameterMm)}</text>
    </g>
  );
}

/** The order of the server's `sizeMm`. */
const SIZE_AXES = ['column', 'row', 'slice'];

/** The two diameters of a focus that lie in an image, as lines with ends across the middle of it. */
function Calipers({ area: { bounds, centre, sizeMm }, placeOf, geometry: { across, down } }) {
  const ends = ({ axis }) => {
    const { start, end } = bounds[`${axis}s`];
    const middle = Object.fromEntries(SIZE_AXES.map((name) => [name, (bounds[`${name}s`].start + bounds[`${name}s`].end - 1) / 2]));
    return [start - 0.5, end - 0.5].map((at) => placeOf({ ...centre, ...middle, [axis]: at })).sort((a, b) => a.x - b.x || a.y - b.y);
  };
  const [[left, right], [top, bottom]] = [ends(across), ends(down)];
  const label = { fontSize: 13, paintOrder: 'stroke', stroke: 'black', strokeWidth: 3, className: 'fill-white font-mono' };
  const mm = ({ axis }) => mmText(sizeMm[SIZE_AXES.indexOf(axis)]);
  return (
    <g data-calipers="">
      <Line color="white" d={`M${left.x} ${left.y}H${right.x}M${left.x} ${left.y - TICK}v${2 * TICK}M${right.x} ${right.y - TICK}v${2 * TICK}`} />
      <Line color="white" d={`M${top.x} ${top.y}V${bottom.y}M${top.x - TICK} ${top.y}h${2 * TICK}M${bottom.x - TICK} ${bottom.y}h${2 * TICK}`} />
      <text x={left.x - 34} y={left.y + 4} textAnchor="end" {...label}>{mm(across)}</text>
      <text x={top.x} y={top.y - 34} textAnchor="middle" {...label}>{mm(down)}</text>
    </g>
  );
}

/**
 * What is drawn on an image: the crosshair at `voxel`, the distances measured
 * on it, the points of an organ and the suspicious `areas`, of which
 * `selected` is one (a place of the spine or the aorta is there only while it is), with its diameters if `hasCalipers`. `box` is where the picture lies in the
 * pane and `geometry` how it is displayed.
 */
export default function ImageMarks({ box, geometry, voxel, hasCrosshair, distances, seeds, areas = [], selected, hasCalipers }) {
  const share = shareIn(box);
  const placeOf = voxelIn(box, geometry);
  const measured = hasCalipers && areas.find((area) => area.id === selected?.id && isFocus(area));
  return (
    <svg className="pointer-events-none absolute inset-0 h-full w-full" aria-hidden="true">
      {hasCrosshair && !measured && <CrosshairLines at={placeOf(voxel)} box={box} geometry={geometry} />}
      {areas.map((area) => {
        const Mark = isFocus(area) ? FocusRing : AreaBox;
        return <Mark key={area.id} area={area} isSelected={isSystemReview(area) || area.id === selected?.id} placeOf={placeOf} geometry={geometry} />;
      })}
      {measured && <Calipers area={measured} placeOf={placeOf} geometry={geometry} />}
      {distances.map((distance) => <Distance key={distance.id ?? 'draft'} distance={distance} place={share} />)}
      {seeds.map(({ point, number }) => <Seed key={number} at={placeOf(point)} number={number} />)}
    </svg>
  );
}
