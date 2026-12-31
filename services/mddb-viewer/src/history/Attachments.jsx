import { useRef, useState } from 'react';
import { Download, Paperclip, Trash2 } from 'lucide-react';
import mddbClient from '@panel/lib/mddb-client';
import { saveBlob } from '@panel/lib/download';
import { useAction } from '@panel/lib/use-action';
import { ACCEPTED, MAX_FILES, fileFacts } from '../lib/attachments';
import ErrorNote from '../ui/ErrorNote';
import { button, icon } from '../ui/styles';

const small = `${button} min-h-7! px-2! text-xs! print:hidden`;

/** One file: its name, a download, and with `onRemove` its deletion after a question. */
function Attachment({ collection, file, onRemove }) {
  const [isAsking, setAsking] = useState(false);
  const { busy, error, run } = useAction();
  // As bytes of no known type, so that a browser saves the file and never opens it here.
  const save = () => run(async () => {
    const blob = await mddbClient.getDicomAttachment({ collection, key: file.key });
    saveBlob({ blob: new Blob([blob], { type: 'application/octet-stream' }), filename: file.name });
  });
  return (
    <li className="space-y-1">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span className="min-w-0 break-all">{file.name}</span><span className="text-ink-soft">{fileFacts(file)}</span>
        <button type="button" disabled={busy} aria-label={`Download ${file.name}`} className={small} onClick={() => void save()}><Download {...icon} /> Download</button>
        {onRemove && <button type="button" disabled={busy} aria-label={`${isAsking ? 'Delete for everyone:' : 'Delete'} ${file.name}`} className={small} onClick={() => (isAsking ? void run(() => onRemove(file)) : setAsking(true))}><Trash2 {...icon} /> {isAsking ? 'Delete for everyone?' : 'Delete'}</button>}
        {isAsking && <button type="button" className={small} onClick={() => setAsking(false)}>Keep it</button>}
      </div>
      <ErrorNote error={error} />
    </li>
  );
}

/**
 * The files added to an entry. They are given out for saving and never shown
 * here. `onAdd(files)` and `onRemove(file)` are there for an account that may write.
 */
export default function Attachments({ collection, files = [], onAdd, onRemove }) {
  const input = useRef(null);
  const { busy, error, run } = useAction();
  if (files.length === 0 && !onAdd) return null;
  const add = ({ target }) => {
    const chosen = [...target.files];
    target.value = ''; // the same file can be chosen again
    void run(() => onAdd(chosen));
  };
  return (
    <div className="space-y-1 text-xs">
      {files.length > 0 && <ul aria-label="Files" className="space-y-1">{files.map((file) => <Attachment key={file.key} collection={collection} file={file} onRemove={onRemove} />)}</ul>}
      {onAdd && files.length < MAX_FILES && (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 print:hidden">
          <button type="button" disabled={busy} className={small} onClick={() => input.current.click()}><Paperclip {...icon} /> {busy ? 'Adding…' : 'Add a file'}</button>
          <input ref={input} type="file" multiple hidden aria-label="Files for this entry" accept={ACCEPTED} onChange={add} />
          <span className="text-ink-soft">PDF, PNG, JPEG or plain text. It may hold personal data, and everybody who may read this collection can download it.</span>
        </div>
      )}
      <ErrorNote error={error} />
    </div>
  );
}
