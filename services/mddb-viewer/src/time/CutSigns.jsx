import { areasOn, searchedOn } from '../lib/areas';
import { CUTS } from '../lib/region-planes';
import AreaSigns from './AreaSigns';

/** An area shows on cuts up to this far from its middle, or as far as it reaches. */
const NEAR_MM = 3;
const MIN_RING_PX = 10;
const radiusMm = ({ volumeMl, volumeMm3 = volumeMl * 1000 }) => Math.cbrt((volumeMm3 * 3) / (4 * Math.PI));

/** A dashed ring around the place of a dense focus on a date that does not show it, as wide as the server searched. */
function Searched({ found: { point, radiusMm, isRaised }, across, placeOf, color }) {
  const { x, y } = placeOf(point);
  const edge = placeOf(point.with(across, point[across] + radiusMm));
  const r = Math.max(MIN_RING_PX, Math.hypot(edge.x - x, edge.y - y));
  return (
    <g data-searched={isRaised ? 'raised' : 'even'} fill="none">
      <circle cx={x} cy={y} r={r} stroke="black" strokeOpacity="0.7" strokeWidth="4" />
      <circle cx={x} cy={y} r={r} stroke={color} strokeWidth="1.75" strokeDasharray="5 4" />
      {isRaised && <text x={x} y={y + r + 14} textAnchor="middle" fontSize="12" paintOrder="stroke" stroke="black" strokeWidth="3" fill={color}>Raised density</text>}
    </g>
  );
}

/** The signs of the areas of a date that lie on the cut or close to it, and where a chosen focus was looked for. */
export default function CutSigns({ station, date, placeOf }) {
  const { overTime: { plane, point }, review } = station;
  const { through, across } = CUTS[plane];
  const areas = areasOn(station, date).filter(({ area, point: at }) => Math.abs(at[through] - point[through]) <= Math.max(NEAR_MM, radiusMm(area)));
  const found = searchedOn(station, date);
  return (
    <>
      {found && Math.abs(found.point[through] - point[through]) <= found.radiusMm && <Searched found={found} across={across} placeOf={placeOf} color={date.color} />}
      <AreaSigns areas={areas} date={date} placeOf={placeOf} selected={review.selected} />
    </>
  );
}
