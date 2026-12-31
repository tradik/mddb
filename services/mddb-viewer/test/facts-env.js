// Made-up answers of /v1/dicom/facts and the part of a report about the patient.
import { errorOf } from './report-env';

const flag = (fact, question) => ({ fact, question, dated: false, hasYear: true, answers: ['yes', 'no', 'unknown'] });
const SEX = { fact: 'patientSex', question: 'Sex', dated: false, hasYear: false, answers: ['F', 'M', 'O'] };
const BORN = { fact: 'patientBirthYear', question: 'Year of birth', dated: false, hasYear: false, low: 1900, high: 9999 };
const HEIGHT = { fact: 'patientHeightM', question: 'Height', unit: 'm', dated: true, hasYear: false, low: 0.2, high: 2.6 };
const WEIGHT = { fact: 'patientWeightKg', question: 'Weight', unit: 'kg', dated: true, maxDays: 180, hasYear: false, low: 0.3, high: 400 };
const REMOVED = flag('gallbladderRemoved', 'Was the gallbladder removed?');
const SINGLE = flag('singleKidney', 'Does the patient have a single kidney?');
const SMOKING = { fact: 'smoking', question: 'Does the patient smoke?', dated: false, hasYear: true, answers: ['never', 'former', 'current', 'unknown'] };
export const KINDS = [SEX, BORN, HEIGHT, WEIGHT, REMOVED, SINGLE, SMOKING];

const entered = (fact, rest) => ({ source: 'clinician', key: `dicom/facts/s/${fact}/${rest.date ?? ''}`, fact, ...rest });
const stated = (fact, date, rest) => ({ source: 'dicom', studyKey: `dicom/${date}`, fact, date, ...rest });
export const FACTS = [
  entered('patientBirthYear', { value: 1970 }), entered('gallbladderRemoved', { answer: 'yes', year: 2010 }), entered('patientWeightKg', { date: '2025-07-01', value: 82.5 }),
  stated('patientBirthYear', '2025-07-09', { value: 1971 }), stated('patientSex', '2025-07-09', { answer: 'F' }), stated('patientWeightKg', '2025-01-10', { value: 90 }), stated('patientWeightKg', '2025-07-01', { value: 80 }),
];

export const NEEDED = [
  { ...BORN, unlocks: ['ageYears'] }, { ...WEIGHT, unlocks: ['bodyMassIndex', 'organVolumeIndex'], studies: [{ key: 'dicom/s1', studyDate: '2025-01-10' }, { key: 'dicom/s2' }] },
  { ...HEIGHT, unlocks: ['muscleIndex'], studies: [{ key: 'dicom/s1', studyDate: '2025-01-10' }] }, { ...REMOVED, unlocks: [] },
];

const height = { name: 'patientHeightM', kind: 'stated', source: 'clinician', value: 1.8, unit: 'm', measuredDaysFromStudy: -9 };
const derived = (name, value, unit, input, patch) => ({ name, value, unit, formula: 'a / b', inputs: [height, ...(input ? [{ kind: 'measured', ...input }] : [])], ...patch });
export const reportedPatient = {
  facts: [
    { fact: 'patientSex', answer: 'F', source: 'dicom' }, { fact: 'patientBirthYear', value: 1970, source: 'clinician' }, { fact: 'patientHeightM', value: 1.8, unit: 'm', source: 'clinician', measuredDaysFromStudy: -9, statedInFiles: { fact: 'patientHeightM', value: 1.79 } },
    { fact: 'patientWeightKg', value: 82.5, unit: 'kg', source: 'clinician', measuredDaysFromStudy: 3 }, { fact: 'gallbladderRemoved', answer: 'yes', year: 2010, source: 'clinician' }, { fact: 'singleKidney', answer: 'no', source: 'clinician' }, { fact: 'smoking', answer: 'former', source: 'clinician' },
  ],
  derived: [
    { name: 'ageYears', value: 55, unit: 'years', uncertainty: errorOf(1), formula: 'year of the study - year of birth', inputs: [{ name: 'patientBirthYear', kind: 'stated', source: 'clinician', value: 1970 }] },
    derived('organVolumeIndex', 78.8, 'ml/m2', { name: 'volumeMl', value: 159, unit: 'ml' }, { at: 'left kidney', uncertainty: errorOf(5) }), derived('aortaHeightIndex', 18.9, 'mm/m', { name: 'aortaMaxMm', value: 34, unit: 'mm' }),
    derived('muscleIndex', 37, 'cm2/m2', { name: 'muscleCm2', value: 120, unit: 'cm2' }, { lowerBound: true }),
  ],
};
