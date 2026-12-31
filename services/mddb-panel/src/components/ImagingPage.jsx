import { useState } from 'react';
import mddbClient from '../lib/mddb-client';
import { useLatest } from '../lib/use-latest';
import ImagingError from './ImagingError';
import ImagingSubjectForm from './ImagingSubjectForm';
import ImagingWorkspace from './ImagingWorkspace';

/**
 * The Imaging page (module `dicom`, off by default): the CT and X-ray studies
 * of one subject with their images, measurements and differences over time.
 * It words everything as measurements; it never says what a value means.
 */
export default function ImagingPage() {
  const { data: timeline, busy, error, run } = useLatest();
  // Each load starts the workspace afresh, also for the same subject.
  const [loads, setLoads] = useState(0);

  const load = (query) => {
    setLoads((n) => n + 1);
    void run((signal) => mddbClient.getDicomTimeline(query, { signal }));
  };

  return (
    <div className="h-full overflow-y-auto bg-surface-muted p-4 sm:p-6">
      <h2 className="text-xl font-bold text-fg">Imaging</h2>
      <p className="mb-4 mt-1 max-w-3xl text-sm text-fg-muted">
        CT and X-ray studies of one subject: images, measured values and how they differ between dates.
        A value marked as a candidate is a difference for a person to review. The page gives no diagnosis.
      </p>
      <ImagingSubjectForm busy={busy} onSubmit={load} />
      <ImagingError error={error} />
      {/* The studies of the subject before are not left under a new request. */}
      {timeline && !busy && <ImagingWorkspace key={loads} timeline={timeline} />}
    </div>
  );
}
