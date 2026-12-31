import { DRAFT_NOTICE, descriptionCautions, writtenAt } from '../lib/dicom-description';
import { secondaryButton } from './training-styles';

/**
 * One stored description with the label that no reader may miss. The text is
 * the output of a model and is shown as plain text only.
 * Without `onDelete` there is no button to delete it.
 */
export default function ImagingDescription({ description, onDelete }) {
  const { text, model, createdAt, sliceIndexes, window, language, reviewStatus, disclaimer, warning } = description;
  const created = writtenAt(createdAt);
  return (
    <li className="space-y-2 rounded border border-line-strong p-3">
      <div className="rounded border-2 border-warning-line bg-warning-soft p-2 text-sm text-warning-strong">
        <p className="font-bold">{DRAFT_NOTICE}</p>
        <p className="mt-1">{disclaimer}</p>
      </div>
      {descriptionCautions(description).map((caution) => <p key={caution} className="text-sm font-medium text-warning-strong">{caution}</p>)}
      {warning && <p className="text-sm text-warning-strong">{warning}</p>}
      <p lang={language} className="whitespace-pre-wrap break-words text-sm text-fg">{text}</p>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 text-xs text-fg-subtle">
        <dt>Slices used</dt><dd>{sliceIndexes.map((index) => index + 1).join(', ')}</dd>
        <dt>Window</dt><dd>{window.center}/{window.width}</dd>
        <dt>Model</dt><dd className="break-words">{model}</dd>
        <dt>Written</dt><dd>{created}</dd>
        <dt>Review status</dt><dd>{reviewStatus}</dd>
      </dl>
      {onDelete && <button type="button" className={secondaryButton} onClick={onDelete} aria-label={`Delete the description of ${created}`}>Delete</button>}
    </li>
  );
}
