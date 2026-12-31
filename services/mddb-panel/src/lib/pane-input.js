/**
 * Pointer, wheel and keyboard control of one picture of the imaging viewer.
 * What a drag does depends on the tool in use.
 */
import { START_VIEW, draggedWindow, panned, zoomed } from './plane-view';

/** The tools in toolbar order; `key` selects one while a picture has the focus. */
export const TOOLS = [
  { id: 'crosshair', label: 'Crosshair', key: 'c' },
  { id: 'scroll', label: 'Scroll', key: 's' },
  { id: 'window', label: 'Window', key: 'w' },
  { id: 'zoom', label: 'Zoom', key: 'z' },
  { id: 'pan', label: 'Pan', key: 'p' },
];

const ZOOM_STEP = 1.25;
/** Wheel travel, in pixels, that moves one position. */
const WHEEL_STEP = 100;
/** A drag this far, in pixels, moves one position with the Scroll tool. */
const SCROLL_STEP = 6;
/** A drag this far, in pixels, zooms by a factor of e. */
const ZOOM_TRAVEL = 200;
const PAN_STEP = 40;

const ARROWS = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };

/** The position a key moves to, or undefined for any other key. */
export function keyTarget(key, index, last) {
  return {
    ArrowRight: index + 1, ArrowUp: index + 1, ArrowLeft: index - 1, ArrowDown: index - 1,
    PageUp: index + 10, PageDown: index - 10, Home: 0, End: last,
  }[key];
}

/** What a key does to a picture, or undefined for a key that is left alone. */
function keyAction(event, pane) {
  const { key, shiftKey } = event;
  if (event.ctrlKey || event.metaKey || event.altKey) return undefined; // the browser's own shortcuts
  if (shiftKey && ARROWS[key]) {
    const [dx, dy] = ARROWS[key].map((sign) => sign * PAN_STEP);
    return () => pane.setView(panned(pane.view, { dx, dy }, pane.area));
  }
  const target = keyTarget(key, pane.index, pane.last);
  if (target !== undefined) return () => pane.moveTo(target);
  const tool = TOOLS.find((candidate) => candidate.key === key.toLowerCase());
  if (tool) return () => pane.setTool(tool.id);
  const zoom = (factor) => () => pane.setView(zoomed(pane.view, factor, pane.area));
  return {
    '+': zoom(ZOOM_STEP),
    '=': zoom(ZOOM_STEP), // + without Shift
    '-': zoom(1 / ZOOM_STEP),
    0: () => pane.setView(START_VIEW),
    m: pane.toggleOnly,
    Enter: pane.mark,
  }[key];
}

/** What a drag from `start` by `dx`, `dy` pixels does, by tool. */
export const DRAGS = {
  crosshair: (pane, start, _travel, point) => pane.pointTo(point),
  scroll: (pane, start, { dy }) => pane.moveTo(start.index + Math.round(dy / SCROLL_STEP)),
  window: (pane, start, travel) => start.window && pane.setWindow(draggedWindow(start.window, travel)),
  zoom: (pane, start, { dy }) => pane.setView(zoomed(start.view, Math.exp(-dy / ZOOM_TRAVEL), pane.area, start.point)),
  pan: (pane, start, travel) => pane.setView(panned(start.view, travel, pane.area)),
};

/** What a tool does where a drag begins. */
export const PRESSES = { crosshair: (pane, point) => pane.pointTo(point) };

/**
 * Connects `element` to the pane that `current()` returns: its state (`tool`,
 * `index`, `last`, `view`, `area`, `window`) and what can be done with it
 * (`moveTo`, `pointTo`, `setView`, `setWindow`, `setTool`, and, when they are
 * available, `toggleOnly` and `mark`).
 *
 * An app with tools of its own passes them in `options`: `drags` by tool, in
 * the form of DRAGS, `presses` with what a tool does at the first point of a
 * drag, and `keys`, which gives the action of a key or undefined.
 *
 * @returns {() => void} disconnects it again
 */
export function attachPaneInput(element, current, { drags = DRAGS, presses = PRESSES, keys = keyAction } = {}) {
  let drag = null;
  let travelled = 0;
  const pointOf = (event) => {
    const { left, top } = element.getBoundingClientRect();
    return { x: event.clientX - left, y: event.clientY - top };
  };

  const handlers = {
    wheel(event) {
      const pane = current();
      event.preventDefault();
      const lines = event.deltaMode === 0 ? event.deltaY / WHEEL_STEP : Math.sign(event.deltaY);
      if (event.ctrlKey) {
        pane.setView(zoomed(pane.view, ZOOM_STEP ** -lines, pane.area, pointOf(event)));
        return;
      }
      travelled += lines;
      const steps = Math.trunc(travelled);
      travelled -= steps;
      if (steps !== 0) pane.moveTo(pane.index + steps);
    },
    pointerdown(event) {
      if (event.button !== 0 || drag) return;
      const pane = current();
      element.focus();
      element.setPointerCapture(event.pointerId);
      const point = pointOf(event);
      drag = { id: event.pointerId, tool: pane.tool, point, index: pane.index, view: pane.view, window: pane.window };
      presses[pane.tool]?.(pane, point);
    },
    pointermove(event) {
      if (!drag || drag.id !== event.pointerId) return;
      const point = pointOf(event);
      drags[drag.tool]?.(current(), drag, { dx: point.x - drag.point.x, dy: point.y - drag.point.y }, point);
    },
    pointerup(event) {
      if (drag?.id === event.pointerId) drag = null;
    },
    pointercancel(event) {
      handlers.pointerup(event);
    },
    keydown(event) {
      const action = keys(event, current());
      if (!action) return;
      event.preventDefault();
      action();
    },
  };

  // Not passive: the page must not scroll or zoom along with the wheel.
  for (const [type, handler] of Object.entries(handlers)) element.addEventListener(type, handler, { passive: false });
  return () => {
    for (const [type, handler] of Object.entries(handlers)) element.removeEventListener(type, handler);
  };
}
