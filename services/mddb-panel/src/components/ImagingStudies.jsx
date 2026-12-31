import { useSubjectStudies } from '../lib/use-subject-studies';
import ImagingError from './ImagingError';
import ImagingSubjectForm from './ImagingSubjectForm';
import ImagingWorkspace from './ImagingWorkspace';

/**
 * Choosing a subject and everything about its studies: the body of the
 * Imaging page.
 * It words everything as measurements; it never says what a value means.
 */
export default function ImagingStudies() {
  // Each load starts the workspace afresh, also for the same subject.
  const { timeline, busy, error, loads, load } = useSubjectStudies();

  return (
    <>
      <p className="mb-4 mt-1 max-w-3xl text-sm text-fg-muted">
        CT and X-ray studies of one subject: images, measured values and how they differ between dates.
        A value marked as a candidate is a difference for a person to review. The page gives no diagnosis.
      </p>
      <ImagingSubjectForm busy={busy} onSubmit={load} />
      <ImagingError error={error} />
      {/* The studies of the subject before are not left under a new request. */}
      {timeline && !busy && <ImagingWorkspace key={loads} timeline={timeline} />}
    </>
  );
}
