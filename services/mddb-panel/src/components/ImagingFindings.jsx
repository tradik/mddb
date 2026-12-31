import { isUsable, seriesLabel } from '../lib/dicom-format';
import { cardClass, secondaryButton } from './training-styles';

/** The findings stored with the series, each with a way to its slice. */
export default function ImagingFindings({ seriesList, onShow }) {
  const rows = seriesList.flatMap((series) => series.findings.map((finding) => ({ finding, series })));
  if (rows.length === 0) return null;
  return (
    <section className={cardClass} aria-labelledby="imaging-findings-title">
      <h3 id="imaging-findings-title" className="text-lg font-semibold text-fg">Findings</h3>
      <p className="text-sm text-fg-muted">Notes stored with the series, for a person to review.</p>
      <ul className="mt-2 divide-y divide-line">
        {rows.map(({ finding, series }) => (
          <li key={finding.key} className="flex flex-wrap items-start justify-between gap-3 py-3">
            <div className="min-w-0 flex-1">
              <p className="whitespace-pre-wrap break-words text-sm text-fg">{finding.text}</p>
              <p className="mt-1 text-xs text-fg-subtle">
                {[seriesLabel(series), finding.source && `source: ${finding.source}`, `review status: ${finding.reviewStatus}`].filter(Boolean).join(' · ')}
              </p>
            </div>
            {finding.sliceIndex !== undefined && isUsable(series) && (
              <button type="button" className={secondaryButton} onClick={() => onShow(series, finding.sliceIndex)}
                aria-label={`Show slice ${finding.sliceIndex + 1} of ${series.studyDate}`}>
                Show slice {finding.sliceIndex + 1}
              </button>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
