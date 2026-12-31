import mddbClient from '@panel/lib/mddb-client';
import { cardText } from '../lib/card-text';
import ExportServer from '../ui/ExportServer';

/** The patient card for a language model or a program, without identity unless it is asked for. */
export default function ExportCard({ patient: { collection, subjectId }, version }) {
  const request = { collection, subjectId };
  return (
    <ExportServer id={version} name="patient-card" title="Patient card as text" identity="Include patient ID, dates, notes and texts of reports" warning="The text now tells who the patient is."
      text={async (options, init) => cardText(await mddbClient.getDicomHistory({ ...request, ...options }, init))} json={(options, init) => mddbClient.getDicomCard({ ...request, ...options }, init)} />
  );
}
