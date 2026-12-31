import { useId } from 'react';
import { Check, TriangleAlert } from 'lucide-react';
import { useAction } from '@panel/lib/use-action';
import ErrorNote from '../ui/ErrorNote';
import { icon, label, primary } from '../ui/styles';

/**
 * A draft, which the clinician edits and approves with `onApprove(text)`. It
 * cannot be printed or copied from here. `approved` is the text approved for it
 * before, and `titleOf(key)` names a stored finding.
 */
export default function DraftEditor({ draft, approved, explanations: { edits, edit, notIncluded }, titleOf, onApprove }) {
  const id = useId();
  const { busy, error, run } = useAction();
  const text = edits[draft.key] ?? approved?.text ?? draft.text;
  const left = notIncluded[draft.key] ?? [];
  return (
    <div className="space-y-4 text-sm print:hidden">
      <p className="flex items-center gap-2 border border-warn px-3 py-2 font-semibold text-warn"><TriangleAlert {...icon} /> DRAFT, not for the patient. Written by a language model: check every sentence.</p>
      {left.length > 0 && <div className="border-l-2 border-warn pl-3 text-warn"><p>The model was not told of these confirmed findings. Add them yourself if the patient should know:</p><ul className="list-disc pl-5">{left.map((key) => <li key={key}>{titleOf(key)}</li>)}</ul></div>}
      <div>
        <label htmlFor={id} className={label}>Text for the patient</label>
        <textarea id={id} rows={16} lang={draft.language} dir="auto" value={text} disabled={busy} onChange={(e) => edit(draft.key, e.target.value)} className="w-full rounded-sm border border-edge bg-black p-3 text-base leading-relaxed text-ink focus-visible:outline-2 focus-visible:outline-mark" />
      </div>
      <p className="text-ink-soft">Printed below the text: {draft.disclaimer}</p>
      <details><summary className="cursor-pointer font-medium focus-visible:outline-2 focus-visible:outline-mark">Show what was sent to the model</summary><pre className="mt-2 max-h-72 overflow-auto whitespace-pre-wrap break-words border border-line bg-black p-3 font-mono text-xs">{draft.sent ? `${draft.sent.instructions}\n\n${draft.sent.message}` : 'It is not stored with this draft.'}</pre></details>
      <button type="button" className={primary} disabled={busy || text.trim() === ''} onClick={() => void run(() => onApprove(text.trim()))}><Check {...icon} /> Approve</button>
      <p className="text-xs text-ink-soft">Your account and the time are stored with the approved text and printed on it. After that the text can be printed and copied.</p>
      <ErrorNote error={error} />
    </div>
  );
}
