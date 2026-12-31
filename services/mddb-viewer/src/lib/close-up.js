/** Zooming in on one place of an image: the view that has it in the middle of the pane. */
import { pictureBox } from '@panel/lib/plane-view';

/** What a close-up shows along the shorter side of the image, in millimetres. */
const SPAN_MM = 50;

/** `share` is the place as shares of the sides of the picture, `spanMm` what is shown of it. */
export function closeView(area, size, share, spanMm = SPAN_MM) {
  const zoom = Math.max(1, Math.min(size.widthMm, size.heightMm) / spanMm);
  const box = pictureBox(area, size, { zoom, x: 0, y: 0 });
  return { zoom, x: ((0.5 - share.x) * box.width) / area.width, y: ((0.5 - share.y) * box.height) / area.height };
}
