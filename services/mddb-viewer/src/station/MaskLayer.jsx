import { useCallback } from 'react';
import { readingGeometry } from '@panel/lib/reading-layout';
import { useOnePicture } from '@panel/lib/use-pictures';
import { BLACK_WINDOW, paintMask } from '../lib/mask-picture';
import PictureCanvas from './PictureCanvas';

/**
 * One mask over a picture of its series, in the same `box`. `request` is that
 * of the picture without a window; `color` and `opacity` say how it is drawn,
 * and without `filled` only its outline is.
 */
export default function MaskLayer({ loader, name, request, mask, axes, box, color, opacity = 100, filled = true }) {
  const answer = useOnePicture(loader, name, { ...request, ...BLACK_WINDOW, mask: mask.key, outline: mask.label, version: mask.voxelCount });
  const paint = useCallback((context, width, height) => {
    const pixels = context.getImageData(0, 0, width, height);
    paintMask(pixels, color, { filled });
    context.putImageData(pixels, 0, 0);
  }, [color, filled]);
  // Without an outline the mask does not reach this image.
  if (!answer?.bitmap || !answer.info.outline) return null;
  return <PictureCanvas bitmap={answer.bitmap} geometry={readingGeometry(answer.geometry, axes)} box={box} paint={paint} style={{ opacity: opacity / 100 }} data-mask={mask.label} aria-hidden="true" />;
}
