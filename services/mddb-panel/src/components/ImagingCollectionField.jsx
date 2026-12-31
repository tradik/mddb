import { useId, useState } from 'react';
import { hintClass, inputClass, labelClass } from './training-styles';

/** The name typed by hand; it counts once the field is left or Enter is pressed. */
function TypedCollection({ id, value, onChange }) {
  const [draft, setDraft] = useState(value);
  const commit = () => {
    if (draft.trim() !== value) onChange(draft.trim());
  };
  const onKeyDown = (e) => {
    if (e.key !== 'Enter' || draft.trim() === value) return;
    e.preventDefault(); // the first Enter chooses the collection, it does not send the form
    commit();
  };
  return (
    <input id={id} value={draft} onChange={(e) => setDraft(e.target.value)} onBlur={commit} onKeyDown={onKeyDown}
      autoComplete="off" spellCheck={false} required aria-describedby={`${id}-hint`} className={inputClass} />
  );
}

/**
 * Chooses the collection of the studies: from `names`, or typed where the
 * server does not list collections for this account (`names` is null).
 */
export default function ImagingCollectionField({ names, busy, value, onChange }) {
  const id = useId();
  const isTyped = names === null && !busy;
  return (
    <div>
      <label htmlFor={id} className={labelClass}>Collection</label>
      {isTyped ? <TypedCollection id={id} value={value} onChange={onChange} /> : (
        <select id={id} value={value} disabled={!names?.length} onChange={(e) => onChange(e.target.value)} className={inputClass}>
          <option value="">{busy ? 'Looking for studies…' : 'Choose a collection'}</option>
          {names?.map((name) => <option key={name}>{name}</option>)}
        </select>
      )}
      {isTyped && <p id={`${id}-hint`} className={`${hintClass} mt-1`}>Your account cannot list collections. Type the name an administrator gave you.</p>}
    </div>
  );
}
