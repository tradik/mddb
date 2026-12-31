import AddEntry from '../history/AddEntry';
import LinkedEntries from '../history/LinkedEntries';
import { entriesOfStudy } from '../lib/entries';
import { studyOfSeries } from '../lib/worklist';
import ErrorNote from '../ui/ErrorNote';
import { heading } from '../ui/styles';

/** What clinicians entered for the open study, with buttons to add to it. */
export default function EntriesSection({ station }) {
  const { entries, studies, main } = station;
  if (!entries.isOn) return null;
  const study = studyOfSeries(studies, main.series.key);
  const own = entriesOfStudy(entries.events, { study, labels: [], standing: [] });
  return (
    <section aria-label="Notes and results" className="space-y-2">
      <h3 className={heading}>Notes and results for {study.studyDate}</h3>
      {own.length === 0 && !entries.error && <p className="text-xs text-ink-soft">None is entered for this study.</p>}
      <LinkedEntries collection={station.collection} entries={own} />
      <ErrorNote error={entries.error} onRetry={() => void entries.load()} />
      <AddEntry station={station} belongs={{ study: study.key }} />
    </section>
  );
}
