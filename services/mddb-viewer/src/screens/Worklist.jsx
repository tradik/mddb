import { useId, useState } from 'react';
import { FilePlus, FolderSearch, LoaderCircle, Search } from 'lucide-react';
import { useImagingCollections } from '@panel/lib/use-imaging-collections';
import { useSubjectChoices } from '@panel/lib/use-subject-choices';
import { useSliceLoader } from '@panel/lib/use-pictures';
import Brand from '../ui/Brand';
import ErrorNote from '../ui/ErrorNote';
import TopBar from '../ui/TopBar';
import { button, field, icon, label, primary } from '../ui/styles';
import AddStudy, { NO_WRITE } from './AddStudy';
import StudyTable from './StudyTable';

/** A typed field with suggestions. */
function Suggested({ text, options, ...rest }) {
  const id = useId();
  return (
    <div className="w-64 max-w-full">
      <label htmlFor={id} className={label}>{text}</label>
      <input id={id} list={`${id}-list`} required autoComplete="off" spellCheck={false} className={field} {...rest} />
      <datalist id={`${id}-list`}>{options.map((option) => <option key={option} value={option} />)}</datalist>
    </div>
  );
}

/** The collections to choose from, or a typed field where the server does not list them. */
function CollectionField({ names, value, onChange, onBlur }) {
  const id = useId();
  if (!names?.length) return <Suggested text="Collection" options={[]} value={value} onChange={(e) => onChange(e.target.value)} onBlur={onBlur} />;
  return (
    <div className="w-64 max-w-full">
      <label htmlFor={id} className={label}>Collection</label>
      <select id={id} required value={value} onChange={(e) => onChange(e.target.value)} className={field}>
        <option value="" disabled>Choose a collection</option>
        {[...new Set([...names, value])].filter(Boolean).map((name) => <option key={name}>{name}</option>)}
      </select>
    </div>
  );
}

/**
 * Finds a patient and lists the studies. `query` is what was asked before,
 * `{ collection, subjectId }`; `collection` is null until one is chosen, and
 * the only one of the account is then filled in.
 */
export default function Worklist({ title, account, subject, query, onQuery, onOpen }) {
  const loader = useSliceLoader();
  const { names, access, busy: listing, error: listError } = useImagingCollections();
  const [typed, setTyped] = useState(query.collection);
  const [subjectId, setSubjectId] = useState(query.subjectId);
  const collection = typed ?? (names?.length === 1 ? names[0] : '');
  const [asked, setAsked] = useState(query.collection ?? '');
  const lookedUp = typed === null ? collection : asked;
  const { choices, note, error } = useSubjectChoices(lookedUp);
  const { timeline, busy, error: loadError, load } = subject;
  const mayWrite = access[collection.trim()];

  const choose = (name) => {
    setTyped(name);
    if (names?.includes(name)) {
      setAsked(name); // a typed name is looked up once it is complete
      onQuery({ collection: name, subjectId });
    }
  };
  const show = (next) => {
    onQuery(next);
    load({ ...next, mayWrite });
  };

  const [isAdding, setAdding] = useState(false);
  const isOpenPerson = timeline && timeline.collection === collection.trim() && timeline.subjectId === subjectId.trim();
  const isReadOnly = mayWrite === false || (isOpenPerson && timeline.readOnly);

  let hint = note;
  if (names?.length === 0 && !collection) hint = 'No collection you can read holds imaging studies.';
  else if (!hint && names === null && !listing) hint = 'Type the name of the collection an administrator gave you, then the patient ID.';

  const submit = (event) => {
    event.preventDefault();
    show({ collection: collection.trim(), subjectId: subjectId.trim() });
  };

  return (
    <>
      <TopBar {...account}><Brand /><h1 className="font-semibold">{title}</h1></TopBar>
      <main className="min-h-0 flex-1 overflow-y-auto">
        <form onSubmit={submit} aria-label="Find a patient" className="flex flex-wrap items-end gap-3 border-b border-line bg-panel px-4 pb-4 pt-3">
          <CollectionField names={names} value={collection} onChange={choose} onBlur={() => setAsked(collection.trim())} />
          <Suggested text="Patient ID" options={choices.subjects} value={subjectId} onChange={(e) => setSubjectId(e.target.value)} maxLength={128} />
          <button type="submit" disabled={busy || !collection.trim() || !subjectId.trim()} className={primary}>
            {busy ? <LoaderCircle {...icon} className="h-4 w-4 animate-spin motion-reduce:animate-none" /> : <Search {...icon} />} {busy ? 'Loading studies…' : 'Show studies'}
          </button>
          {!isReadOnly && <button type="button" disabled={busy || !collection.trim()} className={`${button} min-h-9!`} onClick={() => setAdding(true)}><FilePlus {...icon} /> Add study</button>}
          <p role="status" className="basis-full text-sm text-ink-soft">
            {!timeline && hint}
          </p>
          {isReadOnly && <p className="basis-full text-sm text-ink-soft">{NO_WRITE}</p>}
          <ErrorNote error={listError ?? error} className="basis-full" />
        </form>
        <div className="p-4">
          <ErrorNote error={loadError} />
          {timeline && !busy
            ? <StudyTable timeline={timeline} loader={loader} onOpen={onOpen} />
            : !busy && !loadError && (
              <div className="grid justify-items-center gap-3 py-20 text-center text-ink-soft">
                <FolderSearch aria-hidden="true" className="h-14 w-14 text-ink-faint" strokeWidth={1.2} />
                <p>Enter a collection and a patient ID to list the studies of that person.</p>
              </div>
            )}
        </div>
      </main>
      {isAdding && (
        <AddStudy collection={collection.trim()} mayWrite={mayWrite} subjectId={isOpenPerson ? timeline.subjectId : undefined} onOpen={onOpen} onClose={() => setAdding(false)}
          onStored={(person) => {
            setSubjectId(person);
            show({ collection: collection.trim(), subjectId: person });
          }} />
      )}
    </>
  );
}
