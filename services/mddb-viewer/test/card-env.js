// Made-up notes, results of other examinations and the answer of /v1/dicom/card
// for the patient of station-env.
import { errorOf } from './report-env';
import { EVENTS, SHOCK_WAVE, historyOf } from './history-env';

const by = { createdBy: 'ann', createdAt: 1700000000, revision: 'r1' };
const FOCUS_MASK = 'dicom/s2/a/masks/focus-left-kidney-40-25-50';
const potassium = (value, patch) => ({ name: 'potassium', value, unit: 'mmol/L', low: 3.5, high: 5.1, ...patch });
export const NOTE = { ...by, key: 'dicom/events/n1', date: '2025-07-10', kind: 'note', study: 'dicom/s2', note: 'Typed after the scan.' };
export const AFTER = { ...by, key: 'dicom/events/n2', date: '2025-01-22', kind: 'note', event: SHOCK_WAVE.key, note: 'Typed after the treatment.' };
export const BLOOD = { ...by, key: 'dicom/events/r1', date: '2025-01-15', kind: 'result', examination: 'blood', items: [potassium(3.1, { flag: 'low' }), { name: 'crp', text: '<0.5', unit: 'mg/L', high: 5, rangeText: '<5' }] };
export const LATER = { ...by, key: 'dicom/events/r2', date: '2025-07-08', kind: 'result', examination: 'blood', study: 'dicom/s2', items: [potassium(4.2), { name: 'zinc', value: 12 }] };
export const STONE = { ...by, key: 'dicom/events/r3', date: '2025-07-12', kind: 'result', examination: 'stoneComposition', finding: FOCUS_MASK, items: [{ name: 'calciumOxalate', value: 80, unit: '%' }], conclusion: 'Mostly one component.' };
export const KIDNEY = { ...by, key: 'dicom/events/r4', date: '2025-07-11', kind: 'result', examination: 'ultrasound', organ: 'kidney', side: 'left', conclusion: 'No widening.' };
const ENTERED = [NOTE, AFTER, BLOOD, LATER, STONE, KIDNEY];
export const ALL_EVENTS = [...EVENTS, ...ENTERED];

const refs = { [NOTE.key]: { ref: 'event11', studyRef: 'study2' }, [AFTER.key]: { ref: 'event12', eventRef: 'event1' }, [LATER.key]: { ref: 'event14', studyRef: 'study2' }, [STONE.key]: { ref: 'event15', findingRef: 'finding1' } };
const entryOf = (event) => {
  const { ref = event.key, ...own } = refs[event.key] ?? {};
  return { type: 'event', ref, date: event.date, datePrecision: 'day', daysFromFirst: Math.round((Date.parse(event.date) - Date.parse('2024')) / 86400000), event: { ...event, ...own } };
};
const measure = (name, value, unit, plusMinus) => ({ name, value, unit, uncertainty: errorOf(plusMinus) });

export function cardHistory(patch = {}) {
  const base = historyOf();
  const entries = base.entries.map((entry) => (entry.ref === 'study1' ? { ...entry, study: { ...entry.study, series: entry.study.series.map((series, at) => ({ ...series, analyses: at === 0 ? [{ analysis: 'aorta', state: 'measured', measures: [measure('aortaMaxMm', 31, 'mm', 1), measure('aortaLengthMm', 300, 'mm', 4)] }] : [{ analysis: 'aorta', state: 'measured', measures: [measure('aortaMaxMm', 32, 'mm', 1)] }] })) } } : entry))
    .map((entry) => (entry.ref === 'study2' ? { ...entry, study: { ...entry.study, series: [{ ...entry.study.series[0], analyses: [{ analysis: 'aorta', state: 'measured', measures: [measure('aortaMaxMm', 33, 'mm', 1)] }] }] } } : entry));
  return {
    ...base, subjectId: 'subject-1', disclaimer: 'For a clinician to assess.', entries: [...entries, ...ENTERED.map(entryOf)],
    patient: {
      facts: [{ fact: 'patientHeightM', value: 1.8, unit: 'm', date: '2025-07-01', source: 'clinician' }, { fact: 'gallbladderRemoved', answer: 'yes', year: 2010, source: 'clinician' }],
      studies: [{ studyRef: 'study2', derived: [{ name: 'bodyMassIndex', value: 25.4, unit: 'kg/m2', formula: 'a / b', inputs: [] }] }],
    },
    ...patch,
  };
}
const seriesOf = (name, unit, points) => ({ name, unit, points });
export const cardOf = () => ({
  results: [
    { examination: 'blood', entries: [BLOOD, LATER].map(entryOf), series: [
      seriesOf('potassium', 'mmol/L', [{ date: '2025-01-15', value: 3.1, low: 3.5, high: 5.1, flag: 'low' }, { date: '2025-07-08', value: 4.2, low: 3.5 }, { value: 4 }]), seriesOf('zinc', undefined, [{ date: '2025-07-08', value: 12 }]),
    ] },
    { examination: 'stoneComposition', entries: [entryOf(STONE)], series: [] }, { examination: 'ultrasound', entries: [entryOf(KIDNEY)], series: [] },
  ],
});
/** The history as the server gives it without identity. */
export const anonymousHistory = () => {
  const { entries, patient, ...rest } = cardHistory();
  const left = (item, ...names) => Object.fromEntries(Object.entries(item).filter(([name]) => !names.includes(name)));
  return {
    ...rest, subjectId: undefined, deidentified: true, entries: entries.map((entry) => ({ ...left(entry, 'date'), ...(entry.event && { event: left(entry.event, 'note', 'conclusion') }) })),
    patient: { ...patient, facts: patient.facts.map(({ date, ...fact }) => ({ ...fact, ...(date && { daysFromFirst: 547 }) })) },
  };
};
