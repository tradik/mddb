import { noteDocument, noteKey } from '../lib/organ-note';
import { studyOfSeries } from '../lib/worklist';
import { WHOLE } from '../lib/time-dates';
import NoteForm from '../ui/NoteForm';

/** The conclusion a clinician writes about an organ, kept with the newest series that shows it. */
export default function OrganNote({ station }) {
  const { overTime: { label, dates }, seriesList, readOnly, saveFinding, subjectId, studies } = station;
  if (label === WHOLE) return null;
  const { key, date } = dates.at(-1);
  const stored = seriesList.find((series) => series.key === key)?.findings.find((finding) => finding.key === noteKey(key, label))?.text ?? '';
  if (readOnly && !stored) return null;
  if (readOnly) return <p className="max-h-24 overflow-y-auto whitespace-pre-wrap border-t border-line bg-panel px-3 py-2 text-sm"><strong className="font-semibold">Conclusion:</strong> {stored}</p>;
  const { studyInstanceUid } = studyOfSeries(studies, key);
  return (
    <NoteForm label="Conclusion" placeholder="Written by you and stored with the newest study" stored={stored} className="border-t border-line bg-panel px-3 py-2"
      onSave={(text) => saveFinding(key, noteDocument({ key: noteKey(key, label), seriesKey: key, label, date, subjectId, studyInstanceUid, text }))} />
  );
}
