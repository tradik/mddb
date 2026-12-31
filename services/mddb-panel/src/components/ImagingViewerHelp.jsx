import { TOOLS } from '../lib/pane-input';
import HelpPopover from './HelpPopover';

const KEYS = [
  ['Arrow keys', 'one position back or on'],
  ['Page Up, Page Down', 'ten positions'],
  ['Home, End', 'first and last position'],
  ['+ and -', 'zoom'],
  ['Shift + arrow keys', 'move the picture'],
  ['0', 'fit the picture again'],
  ['M', 'show only this plane, or all of them'],
  ['Enter', 'set a point for a mask, while Masks is open'],
  ...TOOLS.map(({ key, label }) => [key.toUpperCase(), `${label} tool`]),
];

/** Every key and mouse action of the viewer. */
export default function ImagingViewerHelp() {
  return (
    <HelpPopover label="keys and mouse">
      <p className="font-semibold text-fg">Mouse and touch</p>
      <p>The wheel moves through the positions of the plane under the pointer; Ctrl and the wheel zoom. A drag does what the chosen tool says. On a touch screen, drag with one finger, or use the slider above an image.</p>
      <p className="font-semibold text-fg">Keys, with an image focused</p>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5">
        {KEYS.map(([keys, action]) => (
          <div key={keys} className="contents"><dt className="font-medium text-fg">{keys}</dt><dd>{action}</dd></div>
        ))}
      </dl>
    </HelpPopover>
  );
}
