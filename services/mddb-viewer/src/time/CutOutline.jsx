import { useMemo } from 'react';
import { cutPath } from '../lib/mesh-cut';
import { CUTS } from '../lib/region-planes';

/** The outline of the organ on a date where the cut runs through it, in the pixels of the pane. */
export default function CutOutline({ region: { mesh }, overTime: { plane, point }, color, box, geometry }) {
  const cut = CUTS[plane];
  const mm = point[cut.through];
  const d = useMemo(() => cutPath(mesh, cut, mm), [mesh, cut, mm]);
  const scale = [box.width / geometry.widthMm, box.height / geometry.heightMm];
  return (
    <path d={d} data-outline="" stroke={color} strokeWidth="1.5" vectorEffect="non-scaling-stroke"
      transform={`translate(${box.left} ${box.top}) scale(${scale.join(' ')}) translate(${-geometry.left} ${-geometry.top})`} />
  );
}
