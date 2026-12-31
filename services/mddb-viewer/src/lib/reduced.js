/** A series too large for the memory of the server is measured in averaged voxels. The result says so. */
import { formatValue } from '@panel/lib/dicom-format';

const MIB = 1024 * 1024;

/** A measured system whose `reducedResolution` has the whole sentence as `text`; the server puts it first among the warnings too, where it is left out. */
export function withReduced(measured) {
  const { reducedResolution: reduced, warnings = [] } = measured;
  if (!reduced) return measured;
  const isFirst = warnings[0]?.startsWith(reduced.reason);
  return { ...measured, warnings: isFirst ? warnings.slice(1) : warnings, reducedResolution: { ...reduced, text: isFirst ? warnings[0] : reduced.reason } };
}

/** For whoever runs the server: which setting to raise and how far. */
export const operatorText = ({ setting, limitBytes, neededBytes }) => `${setting} allows ${formatValue(Math.floor(limitBytes / MIB))} MiB. Full resolution of this series needs ${formatValue(Math.ceil(neededBytes / MIB))} MiB.`;
