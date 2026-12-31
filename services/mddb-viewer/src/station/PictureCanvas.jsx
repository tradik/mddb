import { useEffect, useRef } from 'react';
import { drawMatrix } from '@panel/lib/reading-layout';

/**
 * A picture drawn as it is read, at `box` of its pane. `geometry` is that of
 * the displayed picture (readingGeometry). `paint(context, width, height)`
 * may change the drawn pixels; it has to stay the same function while its
 * result does.
 */
export default function PictureCanvas({ bitmap, geometry, box, paint, style, ...rest }) {
  const ref = useRef(null);
  const { width, height } = geometry;
  const matrix = drawMatrix(geometry).join(' ');
  useEffect(() => {
    const canvas = ref.current;
    canvas.width = width;
    canvas.height = height;
    const context = canvas.getContext('2d', { willReadFrequently: Boolean(paint) });
    context.setTransform(...matrix.split(' ').map(Number));
    context.drawImage(bitmap, 0, 0);
    context.resetTransform();
    paint?.(context, width, height);
  }, [bitmap, width, height, matrix, paint]);
  return <canvas ref={ref} className="absolute max-w-none" style={{ ...box, ...style }} {...rest} />;
}
