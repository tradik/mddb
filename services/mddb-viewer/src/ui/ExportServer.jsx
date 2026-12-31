import { useEffect, useState } from 'react';
import { Download } from 'lucide-react';
import { saveBlob } from '@panel/lib/download';
import { useLatest } from '@panel/lib/use-latest';
import { whenFree } from '../lib/when-free';
import CopyText from '../results/CopyText';
import ErrorNote from './ErrorNote';
import { button, icon } from './styles';

/**
 * Something the server knows, as text for a language model and as JSON; whose
 * it is, is left out unless somebody asks for it. `text(options, init)` and
 * `json(options, init)` ask the server with `{ deidentify }`, again when `id`
 * changes, and the files are called `name`.
 */
export default function ExportServer({ id, name, title, identity, warning, text: askText, json: askJson }) {
  const [isIdentified, setIdentified] = useState(false);
  const { data: text, busy, error, run } = useLatest();
  const { busy: isSaving, error: saveError, run: runSave } = useLatest();
  const ask = (method, signal) => whenFree(() => method({ deidentify: !isIdentified }, { signal }), signal);
  // The two functions are new on every pass and mean the same for one id.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => void run((signal) => ask(askText, signal)), [run, id, isIdentified]);
  const save = (content, type, file) => saveBlob({ blob: new Blob([content], { type }) }, file);
  const saveJson = () => runSave(async (signal) => save(JSON.stringify(await ask(askJson, signal), null, 2), 'application/json', `${name}.json`));
  return (
    <>
      {text !== null && !busy && (
        <>
          <CopyText text={text} name={title} action="Copy for a language model" />
          <button type="button" className={button} onClick={() => save(text, 'text/plain;charset=utf-8', `${name}.txt`)}><Download {...icon} /> Download as text</button>
        </>
      )}
      {busy && <span role="status" className="text-sm text-ink-soft">Preparing the text…</span>}
      <button type="button" className={button} disabled={busy || isSaving} onClick={() => void saveJson()}><Download {...icon} /> {isSaving ? 'Preparing the file…' : 'Download as JSON'}</button>
      <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={isIdentified} onChange={(e) => setIdentified(e.target.checked)} /> {identity}</label>
      {isIdentified && <p className="w-full text-xs text-warn">{warning}</p>}
      <ErrorNote error={error ?? saveError} className="w-full" />
    </>
  );
}
