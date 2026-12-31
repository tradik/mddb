import { useEffect, useRef } from 'react';

/** Draws RGBA pixels of a cut: `paint(pixels)` fills them and stays the same function while its result does. */
export default function LevelsCanvas({ geometry: { width, height }, box, paint, style, ...rest }) {
  const ref = useRef(null);
  useEffect(() => {
    const canvas = ref.current;
    canvas.width = width;
    canvas.height = height;
    const context = canvas.getContext('2d');
    const image = context.createImageData(width, height);
    paint(image.data);
    context.putImageData(image, 0, 0);
  }, [width, height, paint]);
  return <canvas ref={ref} className="absolute max-w-none" style={{ ...box, ...style }} {...rest} />;
}
