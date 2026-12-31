import { voxelIn } from '../lib/image-place';
import { voxelOf } from '../lib/series-place';
import { amountText } from '../lib/measured-value';

/** The ways show on the image through the focus and on the ones beside it. */
const NEAR = 1;
/** Room for the longest text beside the end of a way, in pixels. */
const LABEL = 190;

/**
 * The ways from a focus to the skin, on the axial image through it. One
 * through bone is dashed and thicker and says so beside its length.
 */
export default function StoneRays({ facts: { centre, skinDistance: { rays } }, volume, index, box, geometry }) {
  if (!volume.axes || Math.abs(centre.voxel.slice - index) > NEAR) return null;
  const placeOf = voxelIn(box, geometry);
  const at = (mm) => placeOf(voxelOf({ centre: centre.voxel, centreMm: centre.mm, volume }, mm));
  return (
    <svg className="pointer-events-none absolute inset-0 h-full w-full" aria-hidden="true">
      {rays.filter(({ distanceMm }) => distanceMm).map(({ angleDegrees, distanceMm, fromMm, skinMm, crossesBone }) => {
        const [from, to] = [at(fromMm), at(skinMm)];
        const d = `M${from.x} ${from.y}L${to.x} ${to.y}`;
        // The text stays inside the picture.
        const isLeft = to.x < from.x || to.x > box.left + box.width - LABEL;
        return (
          <g key={angleDegrees} data-ray={crossesBone ? 'bone' : 'free'}>
            <path d={d} stroke="black" strokeOpacity="0.65" strokeWidth={crossesBone ? 5.5 : 4} />
            <path d={d} stroke={crossesBone ? 'var(--color-warn)' : 'white'} strokeWidth={crossesBone ? 2.5 : 1.5} strokeDasharray={crossesBone ? '7 4' : undefined} />
            <circle cx={to.x} cy={to.y} r="3" fill="white" stroke="black" />
            <text x={to.x + (isLeft ? -7 : 7)} y={to.y + 14} textAnchor={isLeft ? 'end' : 'start'} fontSize="12" paintOrder="stroke" stroke="black" strokeWidth="3" className="fill-white font-mono">{amountText(distanceMm, 'mm')}{crossesBone ? ', bone' : ''}</text>
          </g>
        );
      })}
    </svg>
  );
}
