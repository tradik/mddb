import { useId, useState } from 'react';
import { Save } from 'lucide-react';
import { useAction } from '@panel/lib/use-action';
import ErrorNote from './ErrorNote';
import { button, icon } from './styles';

/** A text a clinician writes and stores. `onSave(text)` stores it; `stored` is what was there before. */
export default function NoteForm({ label, placeholder, stored, rows = 1, onSave, className = '' }) {
  const id = useId();
  const [text, setText] = useState(stored);
  const [savedText, setSaved] = useState(null);
  const { busy, error, run } = useAction();
  const save = (event) => {
    event.preventDefault();
    void run(async () => {
      await onSave(text.trim());
      setSaved(text);
    });
  };
  return (
    <form onSubmit={save} className={`flex flex-wrap items-end gap-2 ${className}`}>
      <label htmlFor={id} className="self-center text-sm font-semibold">{label}</label>
      <textarea id={id} rows={rows} maxLength={4000} required value={text} placeholder={placeholder} onChange={(e) => setText(e.target.value)}
        className="min-h-9 min-w-60 flex-1 rounded-sm border border-edge bg-black px-2.5 py-1.5 text-sm text-ink placeholder:text-ink-faint focus-visible:outline-2 focus-visible:outline-mark" />
      <button type="submit" disabled={busy || text === (savedText ?? stored)} className={button}><Save {...icon} /> Save</button>
      <span role="status" className="self-center text-xs text-ink-soft">{savedText === text && 'Saved'}</span>
      <ErrorNote error={error} className="w-full" />
    </form>
  );
}
