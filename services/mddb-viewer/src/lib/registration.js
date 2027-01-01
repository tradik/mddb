/**
 * How a date was laid onto the others, in words. `placement` is `{ by, guide,
 * registration, why }`: `by` is `outline` for a date the server registered on
 * the organ itself, `organ` for one placed by the registration of another
 * organ (`guide`), `middle` by the middle of an organ, `spine` by the vertebrae beside the place,
 * `scan` by the position in
 * the scan, and `itself` for the date a place was chosen on. `why` says why it
 * was not registered.
 */
import { formatValue } from '@panel/lib/dicom-format';

const mm = (value) => `${formatValue(Math.round(value * 10) / 10)} mm`;

export const isDoubtful = (registration) => registration?.status === 'unreliable';

/** How well two outlines fit, in one short text. */
export function registrationText(registration) {
  const { status, meanMm, p95Mm, rotationDegrees } = registration;
  if (status === 'identity') return 'the frame of the others';
  const fit = meanMm === undefined ? '' : `outlines ${mm(meanMm)} apart on average, 95 % within ${mm(p95Mm)}, turned by ${formatValue(Math.round(rotationDegrees * 10) / 10)}°`;
  if (!isDoubtful(registration)) return fit;
  const detail = fit && `: ${fit}`;
  return `the fit is not reliable${detail}`;
}

/** Whether a date lies only roughly on the others. */
export const isApproximate = ({ by, why }) => by === 'middle' || by === 'scan' || why !== undefined;

const REASONS = {
  missing: (organ) => `${organ} not extracted on this date`,
  outline: () => 'The stored outline is far too large and left out',
  unread: () => 'The outline could not be read or placed',
  fit: () => 'The outline does not fit the other dates',
  cut: (organ) => `The scans hold different parts of the ${organ.toLowerCase()}`,
};
/** Names tell levels apart for certain, sizes do not. */
const levelText = ({ matchedBy }) => `by the spine${matchedBy === 'labels' ? '' : ', whose levels were matched by their shape'}`;
const WAYS = {
  spine: (placement) => `placed ${levelText(placement)}`,
  organ: ({ guide, registration: { meanMm } }) => {
    const fit = meanMm === undefined ? '' : ` (fit ${mm(meanMm)})`;
    return `placed by the ${guide.toLowerCase()}${fit}`;
  },
  middle: ({ guide }) => `placed by the middle of the ${guide.toLowerCase()}`,
  scan: () => 'placed by the position in the scan only',
};

/** One sentence on how a date was placed, or null for the one the others are placed on. */
export function placementText(placement, label) {
  const { by, why, registration } = placement;
  const reason = why && REASONS[why](label);
  if (by === 'itself') return why ? `${reason}, so the middle of the scan is shown.` : null;
  if (registration?.status === 'identity') return null;
  if (by === 'outline') return `Registered: ${registrationText(registration)}.`;
  const way = `${WAYS[by](placement)}, not turned.`;
  const before = why ? `${reason}. ` : '';
  return `${before}P${way.slice(1)}`;
}

/** The same in a few words, for the corner of an image that is not approximate. */
export function fitText(placement) {
  const { by, guide, registration } = placement;
  if (by === 'spine') return levelText(placement);
  if (by === 'itself' || registration?.status === 'identity') return 'the others are laid onto it';
  const fit = registration.meanMm === undefined ? '' : `, fit ${mm(registration.meanMm)}`;
  return by === 'organ' ? `by the ${guide.toLowerCase()}${fit}` : `registered${fit}`;
}
