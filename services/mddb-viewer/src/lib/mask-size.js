/** The size of a mask in words, and what to know before relying on it. */
import { formatValue } from '@panel/lib/dicom-format';
import { longestMm } from './diameters';
import { isFocusMask } from './focus-masks';
import { amountWithError, measured } from './measurement-error';
import { isOversized } from './organs';

/** Below 10 ml, of the volume or of its error, a volume has a decimal. */
const TENTHS_BELOW_MM3 = 10000;
/** A volume in millilitres, from the cubic millimetres of the server. */
const mlText = (mm3, uncertainty) => amountWithError((mm3 / 1000).toLocaleString('en-US', { maximumFractionDigits: Math.min(mm3, uncertainty?.plusMinus ?? mm3) < TENTHS_BELOW_MM3 ? 1 : 0 }), mm3, 'ml', uncertainty, { scale: 0.001 });

/** The volume of a mask; that of a dense focus in cubic millimetres, with its longest diameter. Where the scan ends inside the organ, it holds at least this much. */
export function volumeText(mask) {
  const { volumeMm3, incomplete, uncertainty = {} } = mask;
  if (volumeMm3 === undefined) return 'volume unknown';
  if (isFocusMask(mask)) return [amountWithError(formatValue(Math.round(volumeMm3)), volumeMm3, 'mm³', uncertainty.volumeMm3), longestMm(mask) !== undefined && measured(longestMm(mask), 'mm', uncertainty.maxDiameterMm)].filter(Boolean).join(', ');
  // The error of a lower bound says nothing about the whole organ.
  return incomplete ? `at least ${mlText(volumeMm3)}` : mlText(volumeMm3, uncertainty.volumeMm3);
}

const INCOMPLETE = 'The scan ends inside this organ, so its volume is a lower bound.';
const TOO_LARGE = 'Unusually large for this organ. The outline may include structures beside it: check it before comparing.';

/** What to know before relying on the volume of a mask, as sentences. */
export const cautionsOf = (mask) => [mask.incomplete && INCOMPLETE, isOversized(mask) && TOO_LARGE].filter(Boolean);
