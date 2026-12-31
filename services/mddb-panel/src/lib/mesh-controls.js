/**
 * Pointer, wheel and keyboard control of the 3D view.
 *
 * Drag turns the scene; Shift+drag or a two-finger drag moves it; the wheel
 * and a pinch zoom. With the canvas focused, the arrow keys turn, Shift+arrow
 * moves, + and - zoom and 0 resets.
 */

/** One press of a key or button turns this far, in radians. */
export const TURN_STEP = Math.PI / 12;
/** One press of a key or button changes the distance by this factor. */
export const ZOOM_STEP = 1.25;
/** One press of a key moves the scene by this part of the view's height. */
const PAN_STEP = 0.1;
/** Dragging across the view's height turns by half a circle. */
const TURN_PER_HEIGHT = Math.PI;
/** Pixels per line for a wheel that reports lines. */
const LINE_PIXELS = 16;

const ARROWS = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
const KEYS = {
  '+': (view) => view.zoom(1 / ZOOM_STEP),
  '=': (view) => view.zoom(1 / ZOOM_STEP), // + without Shift
  '-': (view) => view.zoom(ZOOM_STEP),
  0: (view) => view.resetView(),
};

/** What `event` does to the view, or null for a key it leaves alone. */
function keyAction(event) {
  if (event.ctrlKey || event.metaKey || event.altKey) return null; // the browser's own shortcuts
  const arrow = ARROWS[event.key];
  if (!arrow) return KEYS[event.key] ?? null;
  const [right, down] = arrow;
  return event.shiftKey
    ? (view) => view.pan(right * PAN_STEP, down * PAN_STEP)
    : (view) => view.orbit(right * TURN_STEP, down * TURN_STEP);
}

/** The middle and the distance of the first two pointers. */
function pinchOf(pointers) {
  const [a, b] = [...pointers.values()];
  return { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2, spread: Math.max(1, Math.hypot(a.x - b.x, a.y - b.y)) };
}

/**
 * Connects `canvas` to `view` (the renderer: orbit, pan, zoom, resetView).
 *
 * @returns {() => void} disconnects it again
 */
export function attachMeshControls(canvas, view) {
  const pointers = new Map();
  const height = () => canvas.clientHeight || 1;

  const handlers = {
    pointerdown(event) {
      if (event.button !== 0) return;
      canvas.setPointerCapture(event.pointerId);
      pointers.set(event.pointerId, { x: event.clientX, y: event.clientY });
    },
    pointermove(event) {
      const last = pointers.get(event.pointerId);
      if (!last) return;
      const here = { x: event.clientX, y: event.clientY };
      if (pointers.size === 1) {
        pointers.set(event.pointerId, here);
        const [right, down] = [(here.x - last.x) / height(), (here.y - last.y) / height()];
        if (event.shiftKey) view.pan(right, down);
        else view.orbit(right * TURN_PER_HEIGHT, down * TURN_PER_HEIGHT);
        return;
      }
      const before = pinchOf(pointers);
      pointers.set(event.pointerId, here);
      const after = pinchOf(pointers);
      view.zoom(before.spread / after.spread);
      view.pan((after.x - before.x) / height(), (after.y - before.y) / height());
    },
    pointerup(event) {
      pointers.delete(event.pointerId);
    },
    pointercancel(event) {
      pointers.delete(event.pointerId);
    },
    wheel(event) {
      event.preventDefault(); // the page behind must not scroll as well
      const pixels = event.deltaMode === 0 ? event.deltaY : event.deltaY * LINE_PIXELS;
      view.zoom(Math.exp(pixels * 0.001));
    },
    keydown(event) {
      const action = keyAction(event);
      if (!action) return;
      event.preventDefault();
      action(view);
    },
  };

  const entries = Object.entries(handlers);
  entries.forEach(([type, handler]) => canvas.addEventListener(type, handler, { passive: false }));
  return () => entries.forEach(([type, handler]) => canvas.removeEventListener(type, handler));
}
