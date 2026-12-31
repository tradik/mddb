import { useEffect, useId, useRef, useState } from 'react';
import { FilePlus, FolderOpen, LoaderCircle, ScanSearch, Upload } from 'lucide-react';
import { useLatest } from '@panel/lib/use-latest';
import mddbClient from '@panel/lib/mddb-client';
import { droppedFiles } from '../lib/dicom-files';
import { useImport } from '../lib/use-import';
import { plural } from '../lib/worklist';
import Dialog from '../ui/Dialog';
import ErrorNote from '../ui/ErrorNote';
import { button, field, icon, label, primary } from '../ui/styles';

export const NO_WRITE = 'Your account can read this collection. Adding studies needs write access, which an administrator can grant.';

/** Choosing files, a folder, or dropping either. */
function FileChoice({ files, onFiles }) {
  const [isOver, setOver] = useState(false);
  const fileRef = useRef(null);
  const folderRef = useRef(null);
  const onChange = (event) => onFiles([...event.target.files]);
  const onDrop = async (event) => {
    event.preventDefault();
    setOver(false);
    onFiles(await droppedFiles(event.dataTransfer));
  };
  return (
    <div onDragOver={(event) => {
      event.preventDefault();
      setOver(true);
    }} onDragLeave={() => setOver(false)} onDrop={(event) => void onDrop(event)}
      className={`grid justify-items-center gap-3 rounded-sm border border-dashed p-5 text-center text-sm ${isOver ? 'border-mark bg-raised' : 'border-edge'}`}>
      <p>{files.length > 0 ? `${plural(files.length, 'file')} chosen` : 'Drop a ZIP or a folder with DICOM files here'}</p>
      <div className="flex flex-wrap justify-center gap-2">
        <button type="button" className={button} onClick={() => fileRef.current.click()}><FilePlus {...icon} /> Choose files</button>
        <button type="button" className={button} onClick={() => folderRef.current.click()}><FolderOpen {...icon} /> Choose a folder</button>
      </div>
      <input ref={fileRef} type="file" multiple hidden aria-label="DICOM files or a ZIP" onChange={onChange} />
      <input ref={folderRef} type="file" webkitdirectory="" hidden aria-label="Folder with DICOM files" onChange={onChange} />
      <p className="text-xs text-ink-soft">Other files in a folder are not sent, and neither are file names.</p>
    </div>
  );
}

function Progress({ share, onCancel }) {
  const percent = Math.round(share * 100);
  return (
    <div className="space-y-2 text-sm">
      <p role="status" className="flex items-center gap-2"><LoaderCircle {...icon} className="h-4 w-4 animate-spin text-mark motion-reduce:animate-none" /> {share < 1 ? `Sending, ${percent} %` : 'The server is reading the images…'}</p>
      <progress max={1} value={share} aria-label="Sent" className="h-2 w-full accent-mark" />
      <button type="button" className={button} onClick={onCancel}>Cancel</button>
    </div>
  );
}

/** What was stored, what was not and why, and the way on. */
function Summary({ summary: { complete, others, problems, skipped, best }, onOpen, onClose }) {
  return (
    <div className="space-y-3 text-sm">
      <p role="status" className="font-medium">{complete.length > 0 ? `${plural(complete.length, 'series', 'series')} with images stored.` : 'No series with images was stored.'}</p>
      {complete.length > 0 && <ul className="text-ink-soft">{complete.map(({ key, sliceCount }, i) => <li key={key}>Series {i + 1}: {plural(sliceCount, 'image')}</li>)}</ul>}
      {others.length > 0 && (
        <div>
          <h3 className="font-medium">Series without images</h3>
          <ul className="list-disc pl-5 text-ink-soft">{others.map(({ key, sliceCount, why }) => <li key={key}>{plural(sliceCount ?? 0, 'image')}: {why}</li>)}</ul>
        </div>
      )}
      {problems.length > 0 && (
        <div>
          <h3 className="font-medium">Files that were left out</h3>
          <ul className="list-disc pl-5 text-ink-soft">{problems.map(({ message, count }) => <li key={message}>{plural(count, 'file')}: {message}</li>)}</ul>
        </div>
      )}
      {skipped > 0 && <p className="text-ink-soft">{plural(skipped, 'other file')} not sent.</p>}
      <div className="flex flex-wrap gap-2">
        {best && <button type="button" className={primary} onClick={() => onOpen(best.key, { isExtracting: true })}><ScanSearch {...icon} /> Extract organs</button>}
        {best && <button type="button" className={button} onClick={() => onOpen(best.key)}>Open the study</button>}
        <button type="button" className={button} onClick={onClose}>Back to the list</button>
      </div>
      {best && <p className="text-xs text-ink-soft">With its organs extracted, the study joins the view over time.</p>}
    </div>
  );
}

/**
 * Adds a study to a collection; `mayWrite` is undefined where the server has
 * not said whether the account may. `subjectId` is the patient whose studies are
 * open, and is then fixed. `onStored(subjectId)` is called after an import and
 * `onOpen(seriesKey, { isExtracting })` opens a new series.
 */
export default function AddStudy({ collection, mayWrite, subjectId, onStored, onOpen, onClose }) {
  const id = useId();
  const [person, setPerson] = useState(subjectId ?? '');
  const [bodyPart, setBodyPart] = useState('');
  const [files, setFiles] = useState([]);
  const { data: access, run } = useLatest();
  const { summary, busy, error, progress, start, cancel } = useImport();
  useEffect(() => {
    void run(async (signal) => ({ mayWrite: mayWrite ?? await mddbClient.mayWriteCollection(collection, { signal }) }));
  }, [run, collection, mayWrite]);
  const hasStored = summary !== null;
  useEffect(() => {
    if (hasStored) onStored(person.trim());
    // Once per import, whatever else changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hasStored]);

  const submit = (event) => {
    event.preventDefault();
    void start({ collection, subjectId: person.trim(), bodyPart: bodyPart.trim().toUpperCase() || undefined, files });
  };
  let content;
  if (access?.mayWrite === false) content = <><p className="text-sm">{NO_WRITE}</p><button type="button" className={`${button} mt-4`} onClick={onClose}>Close</button></>;
  else if (hasStored) content = <Summary summary={summary} onOpen={onOpen} onClose={onClose} />;
  else if (busy) {
    content = <Progress share={progress.share} onCancel={() => {
      cancel();
      onClose();
    }} />;
  } else {
    content = (
      <form onSubmit={submit} className="space-y-4">
        <p className="text-sm text-ink-soft">The study is stored in the collection “{collection}”.</p>
        <div>
          <label htmlFor={`${id}-person`} className={label}>Patient ID</label>
          <input id={`${id}-person`} required maxLength={128} autoComplete="off" readOnly={Boolean(subjectId)} value={person} onChange={(e) => setPerson(e.target.value)} className={`${field} read-only:border-line read-only:text-ink-soft`} />
        </div>
        <div>
          <label htmlFor={`${id}-part`} className={label}>Body part (optional)</label>
          <input id={`${id}-part`} maxLength={16} pattern="[A-Za-z0-9 _]*" autoComplete="off" placeholder="ABDOMEN" value={bodyPart} onChange={(e) => setBodyPart(e.target.value)} className={field} />
          <p className="mt-1 text-xs text-ink-soft">Replaces what the files say. Letters, digits, spaces and underscores.</p>
        </div>
        <FileChoice files={files} onFiles={setFiles} />
        <ErrorNote error={error} />
        <div className="flex gap-2">
          <button type="submit" disabled={files.length === 0 || !person.trim()} className={primary}><Upload {...icon} /> Add study</button>
          <button type="button" className={button} onClick={onClose}>Cancel</button>
        </div>
      </form>
    );
  }
  return <Dialog title="Add a study" onClose={busy ? () => undefined : onClose}>{content}</Dialog>;
}
