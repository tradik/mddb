/**
 * Clinical events: what happened to a patient besides the scans, as a
 * clinician enters it. The lists hold what the server takes, with its words.
 */
import { examinationText, itemName, itemText, itemsOf } from './laboratory';
import { labelOfOrgan } from './organ-groups';
import { ORGANS } from './organs';
import { itemOf, rowOf } from './result-lines';

const TREATMENTS = { shockWave: 'Shock wave treatment', ureteroscopy: 'Ureteroscopy', percutaneous: 'Percutaneous treatment', spontaneousPassage: 'Stone passed by itself' };
export const KINDS = {
  ...TREATMENTS, none: 'No treatment was given', symptom: 'Symptom', procedure: 'Other procedure', laboratory: 'Laboratory value',
  medication: 'Medication', diagnosisByClinician: 'Diagnosis by a clinician', other: 'Other',
};
/** Entries with a form of their own. */
const TEXTS = { note: 'Note', result: 'Result' };
export const SIDES = { left: 'Left', right: 'Right', both: 'Both' };
/** The organs of a pair say their side themselves. */
const SIDE_OF = { leftKidney: 'left', rightKidney: 'right' };
export const EVENT_ORGANS = {
  ...Object.fromEntries(ORGANS.map(({ name, label }) => [name, label])), kidney: 'Kidney', ureter: 'Ureter', bladder: 'Bladder', aorta: 'Aorta', spine: 'Spine',
  lung: 'Lung', heart: 'Heart', pancreas: 'Pancreas', bowel: 'Bowel', other: 'Another organ',
};
export const CLEARED = { yes: 'Yes', no: 'No', unknown: 'Not known' };
export const MAX_NOTE = 2000;
export const MAX_CONCLUSION = 5000;
export const DATE_PATTERN = String.raw`\d{4}(-\d{2}(-\d{2})?)?`;

export const mayBeCleared = (kind) => kind in TREATMENTS;
export const isLaboratory = (kind) => kind === 'laboratory';
export const isNote = (kind) => kind === 'note';
export const isResult = (kind) => kind === 'result';
/** What a clinician can tell apart in the order of time. */
export function groupOf(kind) {
  if (isNote(kind)) return 'note';
  if (isResult(kind) || isLaboratory(kind)) return 'result';
  return kind in TREATMENTS || kind === 'procedure' ? 'procedure' : 'event';
}
export const sideOfOrgan = (organ) => SIDE_OF[organ];

/** An empty form, or one with the fields of an event. */
export const formOf = ({ date = '', kind = '', side = '', organ = '', finding = '', study = '', event = '', clearedConfirmedByImaging = '', test = '', value = '', unit = '', examination = '', items = [], conclusion = '', note = '' } = {}) => (
  { date, kind, side, organ, finding, study, event, clearedConfirmedByImaging, test, value: String(value), unit, examination, items: items.map((item) => rowOf(item)), conclusion, note });

const isFilled = ({ name, value }) => name.trim() !== '' || value.trim() !== '';
/** What the server gets of a form: only what is filled in and belongs to the kind. */
export function fieldsOf({ value, unit, test, clearedConfirmedByImaging, examination, items, conclusion, side, note, ...rest }) {
  const { kind, organ } = rest;
  const fields = {
    ...rest, side: sideOfOrgan(organ) ?? side, note: note.trim(),
    ...(mayBeCleared(kind) && { clearedConfirmedByImaging }),
    ...(isLaboratory(kind) && { test, ...(value !== '' && { value: Number(value), unit }) }),
    ...(isResult(kind) && { examination, conclusion: conclusion.trim(), items: items.filter(isFilled).map(itemOf) }),
  };
  return Object.fromEntries(Object.entries(fields).filter(([, item]) => item.length !== 0));
}

export const organText = (organ) => EVENT_ORGANS[organ] ?? labelOfOrgan(organ) ?? organ;
export const kindText = (kind) => KINDS[kind] ?? TEXTS[kind] ?? kind;

/** "left side" or "both sides", or null where no side is stated or the organ says it. */
function sideText(side, organ) {
  if (!side || sideOfOrgan(organ)) return null;
  return `${SIDES[side].toLowerCase()} ${side === 'both' ? 'sides' : 'side'}`;
}

/** What an event was, in one line: "Shock wave treatment, left kidney" or "Result, composition of a stone". */
export function eventTitle({ kind, organ, side, examination }) {
  return [kindText(kind), examination && inSentence(examinationText(examination)), organ && organText(organ).toLowerCase(), sideText(side, organ)].filter(Boolean).join(', ');
}
/** "MRI" stays, "Blood" becomes "blood". */
const inSentence = (text) => (/^[A-Z][a-z]/.test(text) ? text.charAt(0).toLowerCase() + text.slice(1) : text);

/** The values of an entry, `[name, value]`. */
export const eventRows = (event) => itemsOf(event).map((item) => [itemName(item.name), itemText(item)]);

/** What else is known of it, as short texts. */
export const eventFacts = ({ clearedConfirmedByImaging }) => (clearedConfirmedByImaging ? [`A scan afterwards showed no stone: ${CLEARED[clearedConfirmedByImaging].toLowerCase()}`] : []);

/** All of an entry in one paragraph. */
export const eventText = (event) => [eventTitle(event), ...eventRows(event).map((row) => row.filter(Boolean).join(': ')), ...eventFacts(event), event.conclusion, event.note].filter(Boolean).join('. ');

/** What an entry can belong to, `{ studies, events }` with `{ key, title }` each. */
export const linksOf = (studies, events) => ({
  studies: studies.map(({ key, date }) => ({ key, title: `Study of ${date}` })),
  events: events.filter(({ kind }) => !isNote(kind)).map((event) => ({ key: event.key, title: `${event.date}, ${eventTitle(event)}` })),
});

const two = (number) => String(number).padStart(2, '0');
/** The day it is here, as the date of a new note. */
export const today = (now = new Date()) => `${now.getFullYear()}-${two(now.getMonth() + 1)}-${two(now.getDate())}`;
