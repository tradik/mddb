/** What each key does in the station. `pane` is the active image pane, if one is on screen. */
import { START_VIEW, draggedWindow, panned, zoomed } from '@panel/lib/plane-view';
import { keyTarget } from '@panel/lib/pane-input';
import { TOOLS } from './tools';
import { windowOf } from './window-presets';

const ZOOM_STEP = 1.25;
const PAN_STEP = 40;
const WINDOW_STEP = 10;
const ARROWS = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };

/** Shift and an arrow do what a drag with the tool does. */
function dragByKey(pane, [dx, dy]) {
  const zoom = () => pane.setView(zoomed(pane.view, ZOOM_STEP ** (dx - dy), pane.area));
  const pan = () => pane.setView(panned(pane.view, { dx: dx * PAN_STEP, dy: dy * PAN_STEP }, pane.area));
  const cross = () => pane.step(dx, dy);
  return {
    window: () => pane.window && pane.setWindow(draggedWindow(pane.window, { dx: dx * WINDOW_STEP, dy: dy * WINDOW_STEP })),
    zoom, crosshair: cross, measure: cross, segment: cross,
  }[pane.tool] ?? pan;
}

function paneAction({ key, shiftKey }, pane) {
  if (shiftKey && ARROWS[key]) return dragByKey(pane, ARROWS[key]);
  const target = keyTarget(key, pane.index, pane.last);
  if (target !== undefined) return () => pane.moveTo(target);
  const zoom = (factor) => () => pane.setView(zoomed(pane.view, factor, pane.area));
  return { '+': zoom(ZOOM_STEP), '=': zoom(ZOOM_STEP), '-': zoom(1 / ZOOM_STEP), 0: () => pane.setView(START_VIEW), Enter: pane.mark }[key];
}

/** The action of a key press, or undefined. */
export function stationKey(event, { station, pane, presets, onHelp }) {
  const key = event.key.length === 1 ? event.key.toLowerCase() : event.key;
  const tool = TOOLS.find((candidate) => candidate.key === key);
  if (tool) return () => station.setTool(tool.id);
  const preset = presets[Number(key) - 1];
  if (preset) return () => station.viewer.setWindow(windowOf(preset));
  const action = {
    r: station.reset,
    i: () => station.setInverted(!station.isInverted),
    f: () => station.toggleMaximised(station.active),
    n: () => station.review.step(event.shiftKey ? -1 : 1),
    '?': onHelp,
    Escape: station.escape,
  }[key];
  return action ?? (pane && paneAction(event, pane));
}
