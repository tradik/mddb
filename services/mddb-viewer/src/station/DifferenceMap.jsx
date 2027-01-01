import { useEffect, useRef, useState } from 'react';
import { drawMatrix } from '@panel/lib/reading-layout';
import { formatValue } from '@panel/lib/dicom-format';
import { MAP_SIZE, paintDifference } from '../lib/difference';

/** A canvas of the size of the map with one displayed picture drawn at a share of it. */
function drawn(bitmap, geometry, { left, top, width, height }, size) {
  const canvas = document.createElement('canvas');
  canvas.width = size.width;
  canvas.height = size.height;
  const context = canvas.getContext('2d', { willReadFrequently: true });
  context.imageSmoothingQuality = 'high'; // averages the noise of the pixels that fall together
  const [a, b, c, d, e, f] = drawMatrix(geometry);
  const [x, y] = [(width * size.width) / geometry.width, (height * size.height) / geometry.height];
  context.setTransform(a * x, b * y, c * x, d * y, e * x + left * size.width, f * y + top * size.height);
  context.drawImage(bitmap, 0, 0);
  return context.getImageData(0, 0, size.width, size.height);
}

const WHOLE = { left: 0, top: 0, width: 1, height: 1 };

/** The differences between two aligned images, as colours over the first one. */
export default function DifferenceMap({ first, geometry, box, second, overlay, share, threshold }) {
  const ref = useRef(null);
  const [marked, setMarked] = useState(null);
  const { bitmap, info } = first;
  const scale = MAP_SIZE / Math.max(geometry.width, geometry.height);
  const size = { width: Math.max(1, Math.round(geometry.width * scale)), height: Math.max(1, Math.round(geometry.height * scale)) };
  const place = JSON.stringify([geometry, overlay, share, size]);
  useEffect(() => {
    const [below, above, shares, map] = JSON.parse(place);
    const [a, b] = [drawn(bitmap, below, WHOLE, map), drawn(second, above, shares, map)];
    const found = paintDifference(a.data, b.data, { width: info.width, threshold });
    const canvas = ref.current;
    canvas.width = map.width;
    canvas.height = map.height;
    canvas.getContext('2d').putImageData(b, 0, 0);
    setMarked(found);
  }, [bitmap, second, place, info.width, threshold]);
  return (
    <>
      <span aria-hidden="true" className="contents"><canvas ref={ref} className="absolute max-w-none" style={box} /></span>
      {marked !== null && (
        <p className="on-image absolute inset-x-0 bottom-8 text-center font-mono text-xs text-warn">{formatValue(marked * 100)} % of the common area differs by more than {threshold} {info.unit}</p>
      )}
    </>
  );
}
