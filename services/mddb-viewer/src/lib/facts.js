/**
 * Facts about a patient that measurements are read with, such as the height or
 * a removed organ: entered by a clinician or stated in the files. The server
 * says which there are (`kinds`) and calculates with them.
 */
import { formatValue } from '@panel/lib/dicom-format';
import { amountOf, nameText } from './report';

const NAMES = {
  patientSex: 'Sex', patientBirthYear: 'Year of birth', patientHeightM: 'Height', patientWeightKg: 'Weight', patientWaistCm: 'Waist', patientAgeBand: 'Age band',
  singleKidney: 'Single kidney', kidneySurgery: 'Kidney surgery', gallbladderRemoved: 'Gallbladder removed', spleenRemoved: 'Spleen removed', spineSurgery: 'Surgery or implants of the spine',
  vascularGraft: 'Graft or stent in the aorta or the iliac arteries', stoneDisease: 'Stone disease', diabetes: 'Diabetes', longTermSteroids: 'Long-term steroids', smoking: 'Smoking',
};
export const factName = (fact) => NAMES[fact] ?? nameText(fact);

const ANSWERS = { yes: 'Yes', no: 'No', unknown: 'Not known', never: 'Never', former: 'Stopped', current: 'Smokes' };
const SEXES = { F: 'Female', M: 'Male', O: 'Other' };
export const answerText = (fact, answer) => (fact === 'patientSex' ? SEXES[answer] : ANSWERS[answer]) ?? answer;
/** A year may stand with these: what happened, or when somebody stopped. */
export const mayHaveYear = ({ hasYear }, answer) => hasYear && ['yes', 'former'].includes(answer);

export const WEIGHT = 'patientWeightKg';
/** A year has no separator for thousands. */
const isYear = (fact) => fact === 'patientBirthYear';

/** "82.5 kg", "Yes, 2010" or "Female". */
export function factText({ fact, value, answer, year }, unit) {
  if (value === undefined) return [answerText(fact, answer), year].filter(Boolean).join(', ');
  const unitPart = unit ? ` ${unit}` : '';
  return `${isYear(fact) ? value : formatValue(value)}${unitPart}`;
}
export const sourceText = (source) => (source === 'clinician' ? 'entered by a clinician' : 'stated in the study');

/** An empty field, or one with what a clinician entered: `{ text, year, date }`. */
export const typedOf = ({ value, answer, year = '', date = '' } = {}) => ({ text: String(answer ?? value ?? ''), year: String(year), date });

/** What the server gets of a field, or null while it is empty. */
export function factOf({ fact, answers, dated, ...kind }, { text, year, date }) {
  if (text === '') return null;
  return { fact, ...(answers ? { answer: text } : { value: Number(text) }), ...(dated && { date }), ...(year !== '' && mayHaveYear(kind, text) && { year: Number(year) }) };
}

/** The facts as the dialog shows them: `{ single, dated }`, each `{ kind, entered, stated }` or `{ kind, entries }` with the newest entry first. */
export function factGroups({ kinds, facts }) {
  const of = (kind) => facts.filter(({ fact }) => fact === kind.fact);
  return {
    single: kinds.filter(({ dated }) => !dated).map((kind) => ({ kind, entered: of(kind).find(({ source }) => source === 'clinician'), stated: of(kind).findLast(({ source }) => source !== 'clinician') })),
    dated: kinds.filter(({ dated }) => dated).map((kind) => ({ kind, entries: of(kind).toSorted((a, b) => b.date.localeCompare(a.date)) })),
  };
}

/** The weight by date as the line of a chart, or null for fewer than two dates. What a clinician entered goes before the files. */
export function weightLine(facts) {
  const byDate = new Map(facts.filter(({ fact, date }) => fact === WEIGHT && date).toSorted((a, b) => b.source.localeCompare(a.source)).map(({ date, value }) => [date, { date, value, low: value, high: value }]));
  const points = [...byDate.values()].toSorted((a, b) => a.date.localeCompare(b.date));
  return points.length > 1 ? { name: 'Weight', color: '#90caf9', points } : null;
}

const isTrue = (facts, name) => facts.some(({ fact, answer, source }) => fact === name && answer === 'yes' && source === 'clinician');
const REMOVED = { gallbladder: 'gallbladderRemoved', spleen: 'spleenRemoved' };
/** Why an organ is not there, as a clinician entered it, or null. */
export function absenceText(facts, label) {
  const organ = label.toLowerCase();
  if (REMOVED[organ] && isTrue(facts, REMOVED[organ])) return 'removed, as entered by a clinician';
  return organ.endsWith('kidney') && isTrue(facts, 'singleKidney') ? 'the patient has a single kidney, as entered by a clinician' : null;
}

/** "muscle index, visceral fat index" */
export const unlockText = (names) => [...new Set(names.map((name) => nameText(name).toLowerCase()))].join(', ');
/** The missing facts in two groups: those a value of the report waits for, and those that explain what a scan shows. */
export function neededGroups(needed) {
  const adds = ({ unlocks, references = [] }) => unlocks.length + references.length > 0;
  return { values: needed.filter(adds), background: needed.filter((need) => !adds(need)) };
}

/** How far from the study something was measured, or nothing on its own day. */
function apartText(days) {
  if (!days) return '';
  return `, ${formatValue(Math.abs(days))} days ${days < 0 ? 'before' : 'after'} the study`;
}
const CLEAR = new Set(['no', 'never', 'unknown']);
const SMOKERS = { former: 'former smoker', current: 'smoker' };

/** An operation or a condition: "diabetes (2010)". */
function knownText({ fact, answer, year }) {
  const since = year ? ` (${year})` : '';
  return `${fact === 'smoking' ? SMOKERS[answer] : factName(fact).toLowerCase()}${since}`;
}

/** What was entered or stated, where it comes from and what disagrees with it. */
function entryText(fact) {
  const { unit, source, measuredDaysFromStudy, statedInFiles, warning } = fact;
  const stated = statedInFiles ? `; the study states ${factText(statedInFiles, unit)}` : '';
  const warned = warning ? `. ${warning}` : '';
  return `${factText(fact, unit)}, ${sourceText(source)}${apartText(measuredDaysFromStudy)}${stated}${warned}`;
}

/** The facts of a report for its header, `[name, text]`; operations and conditions share one line. */
export function reportedFacts({ facts }) {
  const isBackground = ({ fact, answer }) => answer !== undefined && fact !== 'patientSex';
  const known = facts.filter((fact) => isBackground(fact) && !CLEAR.has(fact.answer)).map((fact) => knownText(fact));
  return [
    ...facts.filter((fact) => !isBackground(fact)).map((fact) => [factName(fact.fact), entryText(fact)]),
    ...(known.length > 0 ? [['Known, as entered', known.join('; ')]] : []),
  ];
}

const FROM_SCAN = new Set(['Sex', 'Age band', 'Weight', 'Height']);
/** The header of the results without what it says about the patient. */
export const studyRows = (header) => header.filter(([name]) => !FROM_SCAN.has(name));
/** What is known of the patient: from the report, or as stored with the scan while there is none. The age band stays unless the year of birth is known. */
export function patientRows(header, patient) {
  const stored = header.filter(([name]) => FROM_SCAN.has(name));
  if (!patient) return stored;
  const rows = reportedFacts(patient);
  return [...stored.filter(([name]) => name === 'Age band' && !rows.some(([other]) => other === 'Year of birth')), ...rows];
}

/** What a calculated value rests on: "height 1.8 m, stated; muscle 120 ± 4 cm², measured". */
function inputText({ name, kind, signed, value, unit, uncertainty, source, measuredDaysFromStudy }) {
  const origin = kind === 'measured' ? 'measured' : `stated, ${sourceText(source)}${apartText(measuredDaysFromStudy)}`;
  return `${factName(name).toLowerCase()} ${isYear(name) ? value : amountOf({ signed, value, unit, uncertainty })}, ${origin}`;
}

/** A place in words of the server keeps its level: "at L2". */
const placeName = (at) => (at.includes(' ') ? `${at.charAt(0).toUpperCase()}${at.slice(1)}` : nameText(at));

/** The values calculated from facts and measurements. */
export function derivedRows({ derived = [] } = {}) {
  return derived.map((item) => ({
    id: `${item.name} ${item.at ?? ''}`, name: [item.at && placeName(item.at), item.at ? nameText(item.name).toLowerCase() : nameText(item.name)].filter(Boolean).join(', '),
    value: `${item.lowerBound ? 'at least ' : ''}${amountOf(item)}`, from: item.inputs.map(inputText).join('; '), formula: item.formula,
  }));
}

const NO_FACT = /^Not calculated, because the report needs (\w+): (.+)\.$/;
const missingFact = (fact, names) => ({ fact, name: factName(fact).toLowerCase(), text: `${factName(fact)} is not entered. Needed for: ${unlockText(names)}.` });
/** What nobody entered and which values wait for it: `{ fact, name, text }`. */
export const missingFacts = (limits = []) => limits.flatMap((limit) => {
  const [, fact, names] = NO_FACT.exec(limit) ?? [];
  return fact ? [missingFact(fact, names.split(', '))] : [];
});
/** The same before there is a report. */
export const missingOf = (needed) => neededGroups(needed).values.filter(({ unlocks }) => unlocks.length > 0).map(({ fact, unlocks }) => missingFact(fact, unlocks));
/** A limit of the report in words: the server names missing facts and values by their fields. */
export function limitText(limit) {
  const [, fact, names] = NO_FACT.exec(limit) ?? [];
  return fact ? `Not calculated, because nobody entered: ${factName(fact).toLowerCase()}. Missing for it: ${unlockText(names.split(', '))}.` : limit;
}
