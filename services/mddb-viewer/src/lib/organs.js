/**
 * The structures the Organs panel offers. `name` is what the server calls the
 * one it is asked to find. Where it cannot, a click says where the organ is:
 * `reachMm` is how far the region may go from that point within a slice,
 * `lengthMm` across the slices, enough for a click at one end, and `side` where the
 * organ lies in the reading layout. An organ that `mayBeMissing` is often
 * removed or collapsed, so not finding it is an answer like any other. Above
 * `largeMl`, about twice what the organ usually has at most, the outline has
 * more likely run into its neighbours than the organ grown.
 */
const KIDNEY = { reachMm: 70, lengthMm: 130, color: '#ffb74d', largeMl: 500 };

export const ORGANS = [
  { label: 'Left kidney', name: 'leftKidney', ...KIDNEY, side: 'right' },
  { label: 'Right kidney', name: 'rightKidney', ...KIDNEY, color: '#fff176', side: 'left' },
  { label: 'Spleen', name: 'spleen', reachMm: 80, lengthMm: 150, largeMl: 900, color: '#ce93d8', side: 'right' },
  { label: 'Liver', name: 'liver', reachMm: 150, lengthMm: 220, largeMl: 4000, color: '#ff8a65', side: 'left' },
  { label: 'Gallbladder', name: 'gallbladder', reachMm: 60, lengthMm: 100, largeMl: 200, color: '#80deea', side: 'left', mayBeMissing: true },
];

/** Colours of masks with any other label, in turn. */
const OTHER_COLORS = ['#80cbc4', '#90caf9', '#f48fb1', '#c5e1a5', '#bcaaa4', '#ffcc80', '#9fa8da', '#e6ee9c', '#ffab91', '#b0bec5'];

/** Reach of a structure with a label of its own. */
const OTHER_REACH_MM = 100;

const isNamed = (label) => (organ) => organ.label.toLowerCase() === label.trim().toLowerCase();

/** What to grow for a label: one of ORGANS, or the defaults for any other. */
export function organOf(label) {
  return ORGANS.find(isNamed(label)) ?? { label: label.trim(), reachMm: OTHER_REACH_MM, lengthMm: OTHER_REACH_MM };
}

/** The colour a label has everywhere; `labels` are all of the person's, so it stays the same on every date. */
export function organColor(label, labels) {
  const named = organOf(label).color;
  if (named) return named;
  // By code unit, not by language, so that a label has the same colour in every browser. None is there twice.
  const others = [...new Set(labels)].filter((other) => !organOf(other).color).sort((a, b) => (a < b ? -1 : 1));
  return OTHER_COLORS[Math.max(0, others.indexOf(label)) % OTHER_COLORS.length];
}

/** The sentence that asks for the click. */
export function clickPrompt(label, points) {
  const { side } = organOf(label);
  if (points > 0) return `Click another part of the ${label.toLowerCase()} to add it.`;
  const where = side ? ` In the axial and coronal images it is on the ${side} of the picture.` : '';
  return `Click inside the ${label.toLowerCase()}, on an even part of it.${where}`;
}

/** The sentence that asks for a click on a dense focus. */
export const focusPrompt = (organ) => `Click the middle of the dense focus in the ${organ.toLowerCase()}. Zoom in first: it can be a few voxels wide.`;

/** Whether an outline holds far more than its organ usually does. */
export const isOversized = ({ label, volumeMm3 }) => volumeMm3 > organOf(label).largeMl * 1000;
