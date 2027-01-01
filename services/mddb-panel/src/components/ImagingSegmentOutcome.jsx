import { formatCount, formatValue } from '../lib/dicom-format';
import ImagingError from './ImagingError';
import ImagingMaskFacts from './ImagingMaskFacts';

/** A region without an edge of its own, with how far it got. */
function NotBounded({ body: { error, report } }) {
  return (
    <div role="alert" className="my-3 space-y-1 rounded border border-danger-line bg-danger-soft p-3 text-sm text-danger-strong">
      <p className="font-medium">The region is not bounded, so no mask was stored</p>
      <p>
        With values from {formatValue(report.min)} to {formatValue(report.max)} HU it reached {formatCount(report.voxels)} voxels{report.limitReached && ', the most allowed'}.
        {' '}{formatValue(report.borderFraction * 100)} % of its surface lies at the edge of the scan or of the chosen slices.
      </p>
      <p>Narrow the value range, raise the opening radius or limit the slices, then try again.</p>
      <p className="break-words">{error}</p>
    </div>
  );
}

/** What became of a segment request: the stored mask, or why there is none. */
export default function ImagingSegmentOutcome({ mask, error }) {
  if (error?.status === 409 && error.body?.report) return <NotBounded body={error.body} />;
  return (
    <>
      <ImagingError error={error} />
      {/* Not an <output>: that element cannot hold lists. */}
      <div aria-live="polite" aria-atomic="true">
        {mask && (
          <div className="mt-3 rounded border border-line p-3">
            <p className="mb-2 text-sm text-fg">Mask stored as a candidate for review. Check its outline on every slice.</p>
            <ImagingMaskFacts mask={mask} />
          </div>
        )}
      </div>
    </>
  );
}
