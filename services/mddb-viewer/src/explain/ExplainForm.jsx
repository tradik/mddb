import { useId, useState } from 'react';
import { Bot, LoaderCircle } from 'lucide-react';
import { useLatest } from '@panel/lib/use-latest';
import { LEVELS, languageCodes, languageName, ownLanguage } from '../lib/explanations';
import ErrorNote from '../ui/ErrorNote';
import { button, field, icon, label, primary } from '../ui/styles';

const undecidedText = (count) => (count === 1
  ? '1 finding is not yet confirmed; it will be mentioned only as a point for your assessment.'
  : `${count} findings are not yet confirmed; they will be mentioned only as points for your assessment.`);

/** Asks for a draft: `onCreate(request, signal)` has it written. */
export default function ExplainForm({ undecided, hasEstimates, onReview, onCreate }) {
  const id = useId();
  const [form, setForm] = useState({ language: ownLanguage(), readingLevel: 'standard', focus: '', includeOutcomeEstimates: false });
  const set = (patch) => setForm({ ...form, ...patch });
  const { busy, error, run } = useLatest();
  const submit = (event) => {
    event.preventDefault();
    const { language, readingLevel, focus, includeOutcomeEstimates } = form;
    void run((signal) => onCreate({ language, readingLevel, ...(focus.trim() && { focus: focus.trim() }), ...(includeOutcomeEstimates && { includeOutcomeEstimates }) }, signal));
  };
  return (
    <form onSubmit={submit} aria-label="New explanation" className="space-y-4 text-sm">
      <p>A language model drafts a text from the results of this study. You edit and approve it before the patient gets it.</p>
      <p className="border-l-2 border-info pl-3">Sent to the model provider set up on this server: the measurements and the status of the findings. Not sent: who the patient is, dates and images. The draft shows exactly what was sent.</p>
      {undecided > 0 && (
        <div className="space-y-2 border-l-2 border-warn pl-3">
          <p className="text-warn">{undecidedText(undecided)}</p>
          <button type="button" className={button} onClick={onReview}>Decide them first</button>
        </div>
      )}
      <div className="grid gap-4 sm:grid-cols-2">
        <div>
          <label htmlFor={`${id}-language`} className={label}>Language</label>
          <select id={`${id}-language`} value={form.language} onChange={(e) => set({ language: e.target.value })} className={field}>{languageCodes().map((code) => <option key={code} value={code} lang={code}>{languageName(code)}</option>)}</select>
        </div>
        <div>
          <label htmlFor={`${id}-level`} className={label}>Reading level</label>
          <select id={`${id}-level`} value={form.readingLevel} onChange={(e) => set({ readingLevel: e.target.value })} className={field}>{LEVELS.map((level) => <option key={level.id} value={level.id}>{level.label}</option>)}</select>
        </div>
      </div>
      <div>
        <label htmlFor={`${id}-focus`} className={label}>Note to the model (optional)</label>
        <textarea id={`${id}-focus`} rows={2} maxLength={500} value={form.focus} onChange={(e) => set({ focus: e.target.value })} aria-describedby={`${id}-hint`} className={field} />
        <p id={`${id}-hint`} className="mt-1 text-xs text-ink-soft">Sent as typed. Do not enter names, numbers or dates of the patient.</p>
      </div>
      {hasEstimates && (
        <div>
          <label className="flex items-center gap-2"><input type="checkbox" checked={form.includeOutcomeEstimates} onChange={(e) => set({ includeOutcomeEstimates: e.target.checked })} aria-describedby={`${id}-estimates`} /> Include the published estimates of treatments</label>
          <p id={`${id}-estimates`} className="mt-1 text-xs text-ink-soft">They are the rates of study groups. A patient can read one as a promise.</p>
        </div>
      )}
      <button type="submit" disabled={busy} className={primary}>{busy ? <LoaderCircle {...icon} className="h-4 w-4 animate-spin motion-reduce:animate-none" /> : <Bot {...icon} />} {busy ? 'Waiting for the model…' : 'Write a draft'}</button>
      <ErrorNote error={error} />
    </form>
  );
}
