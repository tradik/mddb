// Facts about a patient: what the screens do not reach.
import { expect, test } from 'vitest';
import { absenceText, answerText, derivedRows, factName, factText, patientRows, studyRows, limitText, reportedFacts, weightLine } from './facts';

test('facts and answers this page does not know keep their words', () => {
  expect(factName('shoeSizeMm')).toBe('Shoe size');
  expect(answerText('smoking', 'sometimes')).toBe('sometimes');
  expect(factText({ fact: 'other', value: 1200 })).toBe('1,200');
});

test('why an organ is not there', () => {
  const single = [{ fact: 'singleKidney', answer: 'yes', source: 'clinician' }];
  expect(absenceText(single, 'Left kidney')).toBe('the patient has a single kidney, as entered by a clinician');
  expect([absenceText(single, 'Liver'), absenceText([], 'Right kidney'), absenceText([{ ...single[0], answer: 'no' }], 'Right kidney')]).toEqual([null, null, null]);
});

test('the age band goes once the year of birth is known', () => {
  const header = [['Patient ID', 's'], ['Sex', 'female'], ['Age band', '50 to 54'], ['Weight', '80 kg']];
  const sex = { fact: 'patientSex', answer: 'M', source: 'clinician' };
  expect(studyRows(header)).toEqual([['Patient ID', 's']]);
  expect(patientRows(header)).toEqual(header.slice(1));
  expect(patientRows(header, { facts: [sex] })).toEqual([['Age band', '50 to 54'], ['Sex', 'Male, entered by a clinician']]);
  expect(patientRows(header, { facts: [{ fact: 'patientBirthYear', value: 1970, source: 'clinician' }] }).map(([name]) => name)).toEqual(['Year of birth']);
  expect(reportedFacts({ facts: [{ fact: 'smoking', answer: 'current', source: 'clinician' }] })).toEqual([['Known, as entered', 'smoker']]);
});

test('one weight is no line, other limits stay, and nothing is calculated without a report', () => {
  expect(weightLine([{ fact: 'patientWeightKg', date: '2025-01-01', value: 80, source: 'dicom' }])).toBeNull();
  expect(limitText('Common.')).toBe('Common.');
  expect(derivedRows(undefined)).toEqual([]);
});

test('a weight taken too long before the study says so', () => {
  const weight = { fact: 'patientWeightKg', value: 80, unit: 'kg', source: 'clinician', measuredDaysFromStudy: -400, outsideWindow: true, warning: 'It may no longer be right.' };
  expect(reportedFacts({ facts: [weight] })).toEqual([['Weight', '80 kg, entered by a clinician, 400 days before the study. It may no longer be right.']]);
});

test('a measured input of a calculated value has its error', () => {
  const [{ from }] = derivedRows({ derived: [{ name: 'muscleIndex', value: 37, unit: 'cm2/m2', formula: 'a / b', inputs: [{ name: 'muscleCm2', kind: 'measured', value: 120, unit: 'cm2', uncertainty: { plusMinus: 4 } }] }] });
  expect(from).toContain('120 ± 4 cm²');
});
