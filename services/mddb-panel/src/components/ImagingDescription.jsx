import { secondaryButton } from './training-styles';

const unixDate = (seconds) => new Date(seconds * 1000).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'short' });

/**
 * One stored description with the label that no reader may miss. The text is
 * the output of a model and is shown as plain text only. Unless `orientation`
 * is `standard`, the model did not get the images in the reading layout.
 * Without `onDelete` there is no button to delete it.
 */
export default function ImagingDescription({ description, onDelete }) {
  const { text, model, createdAt, sliceIndexes, window, language, reviewStatus, stale, orientation, disclaimer, warning } = description;
  const created = unixDate(createdAt);
  return (
    <li className="space-y-2 rounded border border-line-strong p-3">
      <div className="rounded border-2 border-warning-line bg-warning-soft p-2 text-sm text-warning-strong">
        <p className="font-bold">Written by a language model from selected images. A draft for review by a qualified person, not a diagnosis.</p>
        <p className="mt-1">{disclaimer}</p>
      </div>
      {stale && <p className="text-sm font-medium text-warning-strong">Out of date: the series changed after this was written.</p>}
      {orientation !== 'standard' && <p className="text-sm font-medium text-warning-strong">Do not rely on left or right in this text: the model got the images as stored, not in the usual reading layout.</p>}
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
