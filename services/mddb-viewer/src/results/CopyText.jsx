import { useState } from 'react';
import { ClipboardCopy } from 'lucide-react';
import { button, icon } from '../ui/styles';

/** Copies a text. Without access to the clipboard, as on a page without HTTPS, the text is shown to be copied by hand. */
export default function CopyText({ text, name, action = 'Copy as text' }) {
  /** '', 'copied' or 'shown'. */
  const [state, setState] = useState('');
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setState('copied');
    } catch {
      setState('shown');
    }
  };
  return (
    <>
      <button type="button" className={button} onClick={() => void copy()}><ClipboardCopy {...icon} /> {action}</button>
      <output className="text-sm text-ink-soft">{state === 'copied' && 'Copied'}{state === 'shown' && 'The browser does not allow copying here. Copy the text below.'}</output>
      {state === 'shown' && <textarea readOnly rows={12} aria-label={name} value={text} onFocus={(e) => e.target.select()} className="w-full rounded-sm border border-edge bg-black p-2 font-mono text-xs text-ink" />}
    </>
  );
}
