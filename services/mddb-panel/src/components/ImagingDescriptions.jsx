import { useRef, useState } from 'react';
import mddbClient from '../lib/mddb-client';
import { DICOM_LANG } from '../lib/client/dicom-masks';
import { useFeatures } from '../lib/features';
import { useAction } from '../lib/use-action';
import ConfirmDialog from './ConfirmDialog';
import ImagingDescribeForm from './ImagingDescribeForm';
import ImagingDescription from './ImagingDescription';
import ImagingError from './ImagingError';
import ImagingReadOnlyNotice from './ImagingReadOnlyNotice';

/**
 * The machine-written descriptions of a series, newest first, and the form
 * for another where the server can make one. `actions` is `{ add, remove }`
 * of the page's list. With `readOnly` the stored ones can only be read.
 */
export default function ImagingDescriptions({ collection, series, slice, window, actions, readOnly }) {
  const { dicomDescribe } = useFeatures();
  const titleRef = useRef(null);
  const [deleting, setDeleting] = useState(null);
  const removal = useAction();

  const remove = async (description) => {
    await removal.run(async () => {
      await mddbClient.deleteDocument({ collection, key: description.key, lang: DICOM_LANG });
      actions.remove(series.key, description.key);
      titleRef.current.focus(); // the button that opened the dialog goes with the description
    });
    setDeleting(null);
  };

  return (
    <div className="space-y-4">
      <h3 ref={titleRef} tabIndex={-1} className="text-base font-semibold text-fg">Descriptions of this series</h3>
      {readOnly && <ImagingReadOnlyNotice>descriptions cannot be generated or deleted</ImagingReadOnlyNotice>}
      {!readOnly && (dicomDescribe
        ? <ImagingDescribeForm collection={collection} series={series} slice={slice} window={window} onCreated={(created) => actions.add(series.key, [created])} />
        : <p className="text-sm text-fg-muted">This server does not write descriptions. An administrator can set it up; stored ones are listed here.</p>)}
      <ImagingError error={removal.error} />
      {series.descriptions.length === 0 && <p className="text-sm text-fg-subtle">No descriptions stored.</p>}
      <ul className="space-y-3">
        {series.descriptions.toReversed().map((description) => (
          <ImagingDescription key={description.key} description={description} onDelete={readOnly ? undefined : () => setDeleting(description)} />
        ))}
      </ul>
      {deleting && (
        <ConfirmDialog title="Delete description" busy={removal.busy} onCancel={() => setDeleting(null)} onConfirm={() => remove(deleting)}
          message={`A machine-written description of the series of ${series.studyDate} is deleted. The series and its images stay.`} />
      )}
    </div>
  );
}
