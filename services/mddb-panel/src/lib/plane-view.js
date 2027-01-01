/**
 * Zoom and pan of a picture inside its pane. A view is `{ zoom, x, y }`: how
 * many times the fitted size, and the shift of the middle as a share of the
 * pane's sides, so it survives a change of the pane's size.
 */
export const START_VIEW = { zoom: 1, x: 0, y: 0 };

const MAX_ZOOM = 20;

/** Where the picture lies in an area of the pane, in its pixels, never stretched. */
export function pictureBox(area, { widthMm, heightMm }, view) {
  const scale = Math.min(area.width / widthMm, area.height / heightMm) * view.zoom;
  const width = widthMm * scale;
  const height = heightMm * scale;
  return {
    left: area.width * (0.5 + view.x) - width / 2,
    top: area.height * (0.5 + view.y) - height / 2,
    width,
    height,
  };
}

/** Zooms by `factor` and keeps `point` of the pane where it is; without one, the middle. */
export function zoomed(view, factor, area, point) {
  const { x, y } = point ?? { x: area.width / 2, y: area.height / 2 };
  const zoom = Math.max(1, Math.min(MAX_ZOOM, view.zoom * factor));
  const kept = zoom / view.zoom;
  const shift = (offset, at, side) => (at / side - 0.5) * (1 - kept) + offset * kept;
  return { zoom, x: shift(view.x, x, area.width), y: shift(view.y, y, area.height) };
}

/** Moves the picture by pixels of the pane; its middle stays in the pane's reach. */
export function panned(view, { dx, dy }, area) {
  const limit = view.zoom / 2;
  const move = (offset, by) => Math.max(-limit, Math.min(limit, offset + by));
  return { ...view, x: move(view.x, dx / area.width), y: move(view.y, dy / area.height) };
}

/** The window after a drag: to the right widens it, downwards raises its centre. */
export function draggedWindow({ center, width }, { dx, dy }) {
  const perPixel = Math.max(1, width / 400);
  return { center: Math.round(center + dy * perPixel), width: Math.max(1, Math.round(width + dx * perPixel)) };
}
