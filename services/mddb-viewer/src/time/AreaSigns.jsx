import { isFocus, isPossibleStone } from '../lib/dense-foci';
import { mmText } from '../lib/diameters';
import StoneArrow from '../station/StoneArrow';
import Sign from './Sign';

/** Signs at the places of areas. `placeOf(point)` gives the pixels; the selected area has a ring and a possible stone an arrow. */
export default function AreaSigns({ areas, date, placeOf, selected }) {
  return areas.map(({ area, point }) => {
    const { x, y } = placeOf(point);
    return (
      <g key={area.id} data-area={area.id} transform={`translate(${x} ${y})`}>
        {isPossibleStone(area) && <StoneArrow x={0} y={0} gap={9} color={date.color} />}
        <Sign sign={date.sign} color={date.color} />
        {isFocus(area) && <text x="0" y="30" textAnchor="middle" fontSize="12" paintOrder="stroke" stroke="black" strokeWidth="3" fill={date.color} className="font-mono">{mmText(area.maxDiameterMm)}</text>}
        {selected?.id === area.id && <circle r="16" stroke="white" strokeWidth="1.5" fill="none" />}
      </g>
    );
  });
}
