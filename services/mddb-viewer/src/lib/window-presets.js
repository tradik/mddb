/**
 * The display windows of the toolbar and of the keys 1 to 4. Calibrated CT
 * has the common ones; an X-ray has no units, so its presets are the stored
 * window with more or less contrast.
 */
import { WINDOW_PRESETS } from '@panel/lib/dicom-format';

const CT_NAMES = ['Soft tissue', 'Lung', 'Bone', 'Brain'];
const CT_PRESETS = WINDOW_PRESETS.map(({ center, width }, i) => ({ name: CT_NAMES[i], center, width }));

/** `[{ name, center, width }]`; a preset without numbers is the stored window. */
export function presetsFor({ modality, calibrated }, stored) {
  if (modality === 'CT' && calibrated) return CT_PRESETS;
  const plain = { name: 'As stored' };
  if (!stored?.width) return [plain];
  const { center, width } = stored;
  return [plain, { name: 'More contrast', center, width: Math.max(1, Math.round(width * 0.6)) }, { name: 'Less contrast', center, width: Math.round(width * 1.6) }];
}

export const windowOf = ({ center, width }) => (width === undefined ? {} : { center, width });
