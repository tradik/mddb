import { useId, useState } from 'react';
import { Bot, LoaderCircle } from 'lucide-react';
import { MAX_DESCRIBED, describeForm, describeRequest } from '@panel/lib/describe-request';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import ErrorNote from '../ui/ErrorNote';
import { button, field, icon, label, primary } from '../ui/styles';

/**
 * Asks the server to have a language model describe images of a series.
 * `place` is what is on screen: `{ collection, series, slice, window }`.
 */
export default function DescribeForm({ place, onCreated }) {
  const id = useId();
  const { series, slice } = place;
  const [form, setForm] = useState(() => describeForm(series));
  const set = (patch) => setForm({ ...form, ...patch });
  const { busy, error, run } = useLatest();
  const send = (allowRecognizable) => void run(async (signal) => {
    const { description } = await mddbClient.describeDicom(describeRequest(form, place, allowRecognizable), { signal });
    onCreated(description);
  });
  const submit = (event) => {
    event.preventDefault();
    send(false);
  };
  const choice = (value, text) => (
    <label className="flex items-center gap-2"><input type="radio" name={`${id}-slices`} checked={form.onlyThis === value} onChange={() => set({ onlyThis: value })} /> {text}</label>
  );
  return (
    <form onSubmit={submit} aria-label="New description" className="space-y-3 border-t border-line pt-3">
      <p className="text-ink-soft">The chosen images are sent to the model provider set up on this server. The answer is stored with the series.</p>
      <fieldset className="space-y-1.5">
        <legend className={label}>Images to send</legend>
        {choice(false, 'Spread over the series')}
        {!form.onlyThis && (
          <label className="ml-6 flex items-center gap-2">Number{' '}
            <input type="number" min="1" max={Math.min(MAX_DESCRIBED, series.sliceCount)} required value={form.count} onChange={(e) => set({ count: e.target.value })} className={`${field} w-20!`} />
          </label>
        )}
        {choice(true, 'The axial image at the crosshair')}
      </fieldset>
      <div>
        <label htmlFor={`${id}-language`} className={label}>Language code</label>
        <input id={`${id}-language`} required maxLength={35} value={form.language} onChange={(e) => set({ language: e.target.value })} className={`${field} w-24!`} />
      </div>
      <div>
        <label htmlFor={`${id}-focus`} className={label}>What to look at (optional)</label>
        <textarea id={`${id}-focus`} rows={2} maxLength={500} value={form.focus} onChange={(e) => set({ focus: e.target.value })} aria-describedby={`${id}-hint`} className={field} />
        <p id={`${id}-hint`} className="mt-1 text-xs text-ink-soft">Sent to the model as typed. Do not enter names, numbers or dates of a patient.</p>
      </div>
      <button type="submit" disabled={busy || slice === undefined} className={primary}>
        {busy ? <LoaderCircle {...icon} className="h-4 w-4 animate-spin motion-reduce:animate-none" /> : <Bot {...icon} />} {busy ? 'Waiting for the model…' : 'Generate a description'}
      </button>
      <ErrorNote error={error} />
      {error?.body?.reason === 'recognizable' && (
        <div className="space-y-2 border-l-2 border-warn pl-2 text-warn">
          <p>The person can be recognised in these images. Send them to the model provider all the same only if you may do so.</p>
          <button type="button" className={button} onClick={() => send(true)}>Send the images all the same</button>
        </div>
      )}
    </form>
  );
}
