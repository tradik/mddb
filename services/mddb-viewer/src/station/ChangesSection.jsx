import { useId, useState } from 'react';
import { MessageSquareText, StickyNote } from 'lucide-react';
import { DEFAULT_THRESHOLD, isMarked, organHistories, sortedHistories } from '../lib/changes';
import { button, field, icon } from '../ui/styles';
import DensityTable from './DensityTable';
import OrganHistory from './OrganHistory';

/** The notes stored with the series of the person, each with a way to its image. */
function Findings({ station }) {
  const rows = station.seriesList.flatMap((series) => series.findings.map((finding) => ({ finding, series })));
  if (rows.length === 0) return null;
  return (
    <section aria-labelledby="findings-title">
      <h3 id="findings-title" className="flex items-center gap-2 font-semibold"><MessageSquareText {...icon} /> Stored notes</h3>
      <ul className="mt-1 divide-y divide-line">
        {rows.map(({ finding, series }) => (
          <li key={finding.key} className="py-2">
            <p className="whitespace-pre-wrap break-words">{finding.text}</p>
            <p className="text-xs text-ink-soft">{[series.studyDate, finding.source && `source: ${finding.source}`, `review status: ${finding.reviewStatus}`].filter(Boolean).join(', ')}</p>
            {finding.sliceIndex !== undefined && <button type="button" className={`${button} mt-1`} onClick={() => station.goTo(series.key, { slice: finding.sliceIndex })}>Go to image {finding.sliceIndex + 1}</button>}
          </li>
        ))}
      </ul>
    </section>
  );
}

/** Measured differences for a clinician to look at: each organ across the dates, its density, and the stored notes. */
export default function ChangesSection({ station, onTab }) {
  const id = useId();
  const [threshold, setThreshold] = useState(String(DEFAULT_THRESHOLD));
  const limit = Number(threshold) || DEFAULT_THRESHOLD;
  const histories = sortedHistories(organHistories(station.seriesList), limit);
  return (
    <div className="space-y-5">
      <section aria-labelledby={`${id}-title`}>
        <h3 id={`${id}-title`} className="font-semibold">Changes to review</h3>
        <p className="mt-0.5 text-xs text-ink-soft">Measured differences between the dates, for a clinician to judge. The organs were outlined separately on each date, so a difference can come from the outlines alone.</p>
        <label className="mt-2 flex items-center gap-2 text-ink-soft">Mark a volume change from{' '}
          <input type="number" min={1} max={500} value={threshold} onChange={(e) => setThreshold(e.target.value)} className={`${field} min-h-7! w-16! font-mono`} /> %
        </label>
        {histories.length === 0 && <p className="mt-3 text-ink-soft">No organ is extracted on two dates yet. Extract the same one on another date to see how it changed.</p>}
        <ul className="mt-2 divide-y divide-line">
          {histories.map((history) => <OrganHistory key={history.label} station={station} history={history} threshold={limit} marked={isMarked(history, limit)} />)}
        </ul>
      </section>
      <DensityTable station={station} />
      <Findings station={station} />
      <button type="button" className={button} onClick={() => onTab('descriptions')}><StickyNote {...icon} /> Descriptions by a language model</button>
    </div>
  );
}
