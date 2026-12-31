import { dicomErrorParts } from '../lib/dicom-error';

/** A failed imaging request: what it means, then the server's own sentence. */
export default function ImagingError({ error }) {
  if (!error) return null;
  const { title, detail } = dicomErrorParts(error);
  return (
    <div role="alert" className="my-3 rounded border border-danger-line bg-danger-soft p-3 text-sm text-danger-strong">
      <p className="font-medium">{title}</p>
      <p className="break-words">{detail}</p>
    </div>
  );
}
