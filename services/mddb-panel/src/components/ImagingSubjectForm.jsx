import { useEffect, useId, useState } from 'react';
import mddbClient from '../lib/mddb-client';
import { useStore } from '../lib/store';
import { useLatest } from '../lib/use-latest';
import { studyChoices } from '../lib/dicom-format';
import { STUDY_FILTER, useImagingCollections } from '../lib/use-imaging-collections';
import ImagingCollectionField from './ImagingCollectionField';
import ImagingError from './ImagingError';
import { cardClass, hintClass, inputClass, labelClass, primaryButton } from './training-styles';

/** How many study documents the suggestions are read from, newest first. */
const STUDY_LIMIT = 500;

const noChoices = { subjects: [], bodyParts: [], modalities: [], total: 0 };

/** The collection to start with: the open one, or the only one there is. */
function startCollection(names, current) {
  if (names?.includes(current)) return current;
  return names?.length === 1 ? names[0] : '';
}

/** A text field with suggestions. */
function SuggestField({ label, value, onChange, options, ...rest }) {
  const id = useId();
  return (
    <div>
      <label htmlFor={id} className={labelClass}>{label}</label>
      <input id={id} list={`${id}-list`} value={value} onChange={(e) => onChange(e.target.value)} autoComplete="off" className={inputClass} {...rest} />
      <datalist id={`${id}-list`}>
        {options.map((option) => <option key={option} value={option} />)}
      </datalist>
    </div>
  );
}

/**
 * Picks whose studies to show: a collection with imaging studies, a subject ID (typed, or chosen
 * from the collection's study documents) and optional filters.
 */
export default function ImagingSubjectForm({ busy, onSubmit }) {
  const currentCollection = useStore((s) => s.currentCollection);
  const { names, busy: listing, error: listError } = useImagingCollections();
  const [picked, setPicked] = useState(null);
  const collection = picked ?? startCollection(names, currentCollection);
  const [subjectId, setSubjectId] = useState('');
  const [bodyPart, setBodyPart] = useState('');
  const [modality, setModality] = useState('');
  const { data, busy: searching, error, run } = useLatest();
  const choices = data ?? noChoices;

  useEffect(() => {
    if (!collection) return;
    void run(async () => {
      const { documents, totalCount } = await mddbClient.search({
        collection, filterMeta: STUDY_FILTER, sort: 'meta.studyDate', asc: false, limit: STUDY_LIMIT,
      });
      return { ...studyChoices(documents), total: Math.max(totalCount, documents.length) };
    });
  }, [collection, run]);

  const pickCollection = (name) => {
    setPicked(name);
    setSubjectId('');
    setBodyPart('');
    setModality('');
  };
  const submit = (e) => {
    e.preventDefault();
    onSubmit({ collection, subjectId: subjectId.trim(), bodyPart: bodyPart.trim(), modality: modality.trim() });
  };
  const found = data && !searching;

  return (
    <form className={cardClass} onSubmit={submit} aria-label="Choose a subject">
      <div className="grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <ImagingCollectionField names={names} busy={listing} value={collection} onChange={pickCollection} />
        <SuggestField label="Subject ID" value={subjectId} onChange={setSubjectId} options={choices.subjects} maxLength={128} required />
        <SuggestField label="Body part (optional)" value={bodyPart} onChange={setBodyPart} options={choices.bodyParts} maxLength={64} />
        <SuggestField label="Modality (optional)" value={modality} onChange={setModality} options={choices.modalities} maxLength={16} />
      </div>
      <p role="status" className={`${hintClass} mt-2`}>
        {searching && 'Reading the studies of this collection…'}
        {names?.length === 0 && 'No collection you can read holds imaging studies.'}
        {found && choices.total === 0 && 'This collection has no imaging studies.'}
        {found && choices.total > STUDY_LIMIT && `The suggestions come from the newest ${STUDY_LIMIT} of ${choices.total} studies. Any other subject ID can be typed.`}
      </p>
      <ImagingError error={listError ?? error} />
      <button type="submit" className={`${primaryButton} mt-3`} disabled={busy || !collection || !subjectId.trim()}>
        {busy ? 'Loading studies…' : 'Show studies'}
      </button>
    </form>
  );
}
