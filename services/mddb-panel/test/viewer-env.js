/* global window */
// What the imaging viewer needs and jsdom lacks: element sizes, decoded
// images, a 2D canvas and pointer capture. Every pane is 400 × 400 pixels.
import { vi } from 'vitest';
import { imageInfo } from './imaging-fixtures.js';

export const PANE = 400;

/** The pictures decoded since the last call of stubViewerEnv. */
export let bitmaps = [];

/** The size of the picture of a plane, as imaging-fixtures describes it. */
const sizeOf = ({ plane, sliceCount }) => ({
  axial: { width: 100, height: 50 }, coronal: { width: 100, height: sliceCount }, sagittal: { width: 50, height: sliceCount },
}[plane]);

export function stubViewerEnv() {
  bitmaps = [];
  vi.stubGlobal('ResizeObserver', class {
    constructor(callback) { this.callback = callback; }
    observe() { this.callback([{ contentRect: { width: PANE, height: PANE } }]); }
    disconnect() {}
  });
  vi.stubGlobal('createImageBitmap', async (blob) => {
    const bitmap = { ...sizeOf(blob), of: blob, close: vi.fn() };
    bitmaps.push(bitmap);
    return bitmap;
  });
  const drawImage = vi.fn();
  const setTransform = vi.fn();
  vi.spyOn(window.HTMLCanvasElement.prototype, 'getContext').mockImplementation((kind) => (kind === '2d' ? { drawImage, setTransform } : null));
  vi.spyOn(window.Element.prototype, 'getBoundingClientRect').mockReturnValue({ left: 10, top: 20, width: PANE, height: PANE });
  window.Element.prototype.setPointerCapture = vi.fn();
  return { drawImage, setTransform };
}

/** An answer of getDicomImage for the series in `counts` (key to slices); `patch` replaces facts. */
export const answerImage = (counts, patch = {}) => async (request) => {
  const info = imageInfo({ ...request, sliceCount: counts[request.key] ?? 80 }, patch);
  return { blob: info, info };
};
