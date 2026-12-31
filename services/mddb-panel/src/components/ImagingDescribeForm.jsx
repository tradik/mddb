import { useId, useState } from 'react';
import mddbClient from '../lib/mddb-client';
import { useLatest } from '../lib/use-latest';
import ImagingError from './ImagingError';
import { hintClass, inputClass, labelClass, primaryButton, secondaryButton } from './training-styles';

/**
 * Asks the server to have a language model describe slices of a series.
 * `slice` is the one on screen and `window` the one chosen in the viewer.
 */
export default function ImagingDescribeForm({ collection, series, slice, window, onCreated }) {
  const id = useId();
  const [onlyThis, setOnlyThis] = useState(false);
  const [count, setCount] = useState(String(Math.min(8, series.sliceCount)));
  const [language, setLanguage] = useState('en');
  const [focus, setFocus] = useState('');
  const { busy, error, run } = useLatest();

  const send = (allowRecognizable) => void run(async (signal) => {
    const { description } = await mddbClient.describeDicom({
      collection,
      key: series.key,
      ...(onlyThis ? { slices: [slice] } : { count: Number(count) }),
      ...(window.width !== undefined && { window }),
      language: language.trim(),
      ...(focus.trim() && { focus: focus.trim() }),
      ...(allowRecognizable && { allowRecognizable }),
    }, { signal });
    onCreated(description);
  });
  const submit = (e) => {
    e.preventDefault();
    send(false);
  };
  const choice = (value, text) => (
    <label className="flex items-center gap-2 text-sm text-fg">
      <input type="radio" name={`${id}-slices`} checked={onlyThis === value} onChange={() => setOnlyThis(value)} /> {text}
    </label>
  );

  return (
    <form onSubmit={submit} aria-label="New description" className="space-y-3">
      <p className="rounded border border-info-line bg-info-soft p-2 text-sm text-info-strong">
        The chosen slices are sent as images to the model provider set up on this server. The answer is stored with the series.
      </p>
      <fieldset className="space-y-1">
        <legend className={labelClass}>Slices to send</legend>
        {choice(false, 'Spread over the series')}
        {!onlyThis && (
          <div className="ml-6 max-w-28">
            <label htmlFor={`${id}-count`} className={labelClass}>Number of slices</label>
            <input id={`${id}-count`} type="number" min="1" max={Math.min(16, series.sliceCount)} required value={count} onChange={(e) => setCount(e.target.value)} className={inputClass} />
          </div>
        )}
        {choice(true, slice === undefined ? 'The slice on screen' : `The slice on screen (${slice + 1})`)}
      </fieldset>
      <div className="max-w-28">
        <label htmlFor={`${id}-language`} className={labelClass}>Language code</label>
        <input id={`${id}-language`} required maxLength={35} value={language} onChange={(e) => setLanguage(e.target.value)} className={inputClass} />
      </div>
      <div>
        <label htmlFor={`${id}-focus`} className={labelClass}>What to look at (optional)</label>
        <textarea id={`${id}-focus`} rows={2} maxLength={500} value={focus} onChange={(e) => setFocus(e.target.value)} aria-describedby={`${id}-focus-hint`} className={inputClass} />
        <p id={`${id}-focus-hint`} className={hintClass}>Sent to the model as typed. Do not enter names, numbers or dates of a patient.</p>
      </div>
      <button type="submit" disabled={busy || slice === undefined} className={primaryButton}>{busy ? 'Waiting for the model…' : 'Generate description'}</button>
      <p role="status" className={hintClass}>{busy && 'This can take up to two minutes.'}</p>
      <ImagingError error={error} />
      {error?.body?.reason === 'recognizable' && (
        <div className="space-y-2 rounded border border-warning-line bg-warning-soft p-2 text-sm text-warning-strong">
          <p>The person can be recognised in these images. Send them to the model provider all the same only if you may do so.</p>
          <button type="button" className={secondaryButton} onClick={() => send(true)}>Send the images all the same</button>
        </div>
      )}
    </form>
  );
}
