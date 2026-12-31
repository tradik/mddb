/** The conclusion about one organ or, without a `label`, about a whole study, stored as a note with a series. */
import { slug } from './slug';

export const noteKey = (seriesKey, label) => `${seriesKey}/findings/conclusion-${slug(label)}`;

/** The document for /v1/add. */
export function noteDocument({ key, seriesKey, label, date, subjectId, studyInstanceUid, text }) {
  return {
    key,
    lang: 'en_US',
    meta: {
      kind: ['dicomFinding'], parent: [seriesKey], subjectId: [subjectId], ...(studyInstanceUid && { studyInstanceUid: [studyInstanceUid] }),
      studyDate: [date], ...(label && { label: [label] }), source: ['clinician'], reviewStatus: ['written'],
    },
    contentMd: text,
  };
}
