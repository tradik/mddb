/** The tools of the station; one is active and says what a drag on an image does. */
import { Contrast, Crosshair, Hand, Layers, Ruler, ZoomIn } from 'lucide-react';

export const TOOLS = [
  { id: 'scroll', label: 'Scroll', key: 's', icon: Layers, cursor: 'cursor-ns-resize' },
  { id: 'window', label: 'Window and level', key: 'w', icon: Contrast, cursor: 'cursor-move' },
  { id: 'zoom', label: 'Zoom', key: 'z', icon: ZoomIn, cursor: 'cursor-zoom-in' },
  { id: 'pan', label: 'Pan', key: 'p', icon: Hand, cursor: 'cursor-grab' },
  { id: 'crosshair', label: 'Crosshair', key: 'c', icon: Crosshair, cursor: 'cursor-crosshair' },
  { id: 'measure', label: 'Measure a distance', key: 'm', icon: Ruler, cursor: 'cursor-crosshair' },
];

/** Waiting for a click inside an organ takes the place of the chosen tool. */
export const SEGMENT_TOOL = { id: 'segment', cursor: 'cursor-cell' };

/** For the keys and the mouse, in words. */
export const KEY_HELP = [
  ['↑ ↓ or ← →', 'one image back or on'],
  ['Page Up, Page Down', 'ten images'],
  ['Home, End', 'first and last image'],
  ...TOOLS.map(({ key, label }) => [key.toUpperCase(), `${label} tool`]),
  ['Shift + arrow keys', 'what a drag with the tool does'],
  ['Enter', 'with Measure: set an end at the crosshair. While an organ is chosen: grow it from the crosshair'],
  ['1 to 4', 'window presets, in the order of the toolbar'],
  ['+ and −, 0', 'zoom, and fit the image again'],
  ['R', 'reset zoom, position and window'],
  ['I', 'invert black and white'],
  ['F', 'fill the station with the active pane, and back'],
  ['N, Shift + N', 'next and previous suspicious area'],
  ['Esc', 'cancel a measurement or the choice of an organ'],
  ['?', 'this help'],
];
