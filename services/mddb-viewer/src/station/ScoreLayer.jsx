import { useEffect, useMemo, useRef } from 'react';
import { paintScores, scoresOnImage } from '../lib/novelty';

/** The scores of the comparison by vectors as colours over an image that lies at `box`. */
export default function ScoreLayer({ map, set, label, plane, index, volume, geometry, box }) {
  const ref = useRef(null);
  const place = JSON.stringify(geometry);
  const layer = useMemo(() => scoresOnImage(map, set, { plane, index, volume, geometry: JSON.parse(place) }), [map, set, plane, index, volume, place]);
  useEffect(() => {
    if (!layer) return;
    const canvas = ref.current;
    canvas.width = layer.width;
    canvas.height = layer.height;
    const context = canvas.getContext('2d');
    const pixels = context.createImageData(layer.width, layer.height);
    paintScores(pixels.data, layer.values);
    context.putImageData(pixels, 0, 0);
  }, [layer]);
  if (!layer) return null;
  const { left, top, width, height } = layer.share;
  return (
    <span aria-hidden="true" className="contents">
      <canvas ref={ref} data-scores={label} className="pointer-events-none absolute max-w-none"
        style={{ left: box.left + left * box.width, top: box.top + top * box.height, width: width * box.width, height: height * box.height }} />
    </span>
  );
}
