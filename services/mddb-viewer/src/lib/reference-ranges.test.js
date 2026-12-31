import { describe, expect, test } from 'vitest';
import { STATEMENT, applied, assessment, refusedStudy, volumeAssessment } from '../../test/ranges-env';
import { amount } from '../../test/systems-env';
import { agreementText, assessmentOf, barOf, factsToEnter, groupText, idOf, measurementName, measurementValue, ordinal, percentileText, populationText, rangeText, referenceLines, shortTexts, studiesOf, zText } from './reference-ranges';
import { checkedText, shortName } from './citation';

const first = (result) => studiesOf({ results: [result] }).applied[0];

describe('a value among the persons of a study group', () => {
  test('is given by its percentile, with the measurement error where it matters', () => {
    expect([1, 2, 3, 11, 12, 22, 47, 97.5, 112].map(ordinal)).toEqual(['1st', '2nd', '3rd', '11th', '12th', '22nd', '47th', '97.5th', '112th']);
    const rank = (percent, edge) => ({ percent, edge });
    expect(percentileText({ value: rank(47.3), low: rank(25, 'below'), high: rank(83) })).toBe('at the 47th percentile (below the 25th percentile to 83rd percentile with the measurement error)');
    expect(percentileText({ value: rank(99.6), low: rank(99.6), high: rank(99.6) })).toBe('at the 99.6th percentile');
    expect(percentileText({ value: rank(5, 'below'), low: rank(5, 'below'), high: rank(5, 'below') })).toBe('below the 5th percentile');
    expect(percentileText(undefined)).toBe('');
    expect([zText({ value: 0.8, low: 0.6, high: 1 }), zText({ value: 2, low: 2, high: 2 }), zText({ value: 3, low: 2.5, high: null }), zText()]).toEqual(['z-score 0.8 (0.6 to 1)', 'z-score 2', 'z-score at least 2.5', '']);
  });

  test('lies within, above or below a range, never in a normal one', () => {
    const range = { fromPercent: 2.5, toPercent: 97.5, from: 99, to: 250, side: 'within', beyondMeasurementError: true };
    expect(rangeText(range, 'ml')).toBe('Within the central 95 % of the cited study group (99 to 250 ml), also with the measurement error');
    expect(rangeText({ ...range, side: 'above', beyondMeasurementError: false, fromPercent: 5, toPercent: 95 }, '')).toBe('Above the range from the 5th to the 95th percentile of the cited study group (99 to 250), but the measurement error reaches across a limit');
    expect(rangeText({ ...range, fromPercent: 5 }, 'ml')).toContain('from the 5th to the 97.5th');
    expect(rangeText({ toPercent: 95, to: 30, side: 'below', beyondMeasurementError: true }, 'mm')).toBe('Below the values up to the 95th percentile of the cited study group (30 mm), also with the measurement error');
    expect(rangeText({ fromPercent: 5, from: 30, side: 'below', beyondMeasurementError: true }, 'mm')).toContain('the values from the 5th percentile of the cited study group on (30 mm)');
    const texts = JSON.stringify([studiesOf(volumeAssessment()), referenceLines([volumeAssessment()])]);
    expect(texts).not.toMatch(/normal/i);
  });

  test('names the group, the study and what is measured', () => {
    expect(groupText(applied('a'))).toBe('Men, 45 to 54 years, n = 174, United States');
    const of = (sex, ...strata) => groupText({ group: { sex, strata }, study: { population: { country: 'Japan' } } });
    expect(of('F', { covariate: 'ageYears', from: 60 }, { covariate: 'bmi', to: 25 })).toBe('Women, from 60 years, up to 25 kg/m², Japan');
    expect(of(undefined, { covariate: 'other', from: 1, to: 2 })).toBe('Women and men, 1 to 2 other, Japan');
    expect(populationText(applied('a'))).toBe('Study of 1,200 persons, United States: Persons without a known disease.');
    expect([{ name: 'equivalentMm', place: 'aortaBelowRenalArteries' }, { name: 'trabecularHu', place: 'L1' }, { name: 'newOne' }].map(measurementName)).toEqual(['Diameter of the circle of the same area, aorta below the renal arteries', 'Density of the trabecular bone, L1', 'newOne']);
    expect([{ name: 'muscleCm2', value: amount(160, 6) }, { name: 'newOne', value: amount(2, 1) }].map(measurementValue)).toEqual(['160 ± 6 cm²', '2 ± 1']);
    expect(shortName({ authors: 'Alone A', year: 2001 })).toBe('Alone A 2001');
    expect([checkedText(), checkedText('fullText')]).toEqual(['', 'Numbers checked against the full text.']);
  });
});

describe('the studies of a measurement', () => {
  test('stand one below another, with what they say in sentences and in short', () => {
    const { applied: [one, two], others: [none] } = studiesOf(volumeAssessment());
    expect(one.lines).toEqual(['Within the central 95 % of the cited study group (99 to 250 ml), also with the measurement error.', 'In this group the value lies at the 38th percentile (31st percentile to 46th percentile with the measurement error), z-score -0.3 (-0.5 to -0.1).', 'Expected in this group: 170 ml (165 to 175).']);
    expect([one.short, two.short]).toEqual(['first A et al. 2020: at the 38th percentile', 'second A et al. 2020: below the 5th percentile']);
    expect(none.reason).toBe('Not applicable: height not known; sex not known.');
    expect(agreementText(volumeAssessment())).toBe('2 studies give a percentile, from below the 5th percentile to 38th percentile. They place the value on different sides of their ranges.');
    expect(agreementText({ agreement: { studies: 2, lowest: { percent: 30 }, highest: { percent: 38 } } })).toBe('2 studies give a percentile, from 30th percentile to 38th percentile.');
    expect(agreementText({})).toBe('');
    const waiting = (missingFacts) => factsToEnter({ results: [{ missingFacts }] });
    expect([waiting(['ageYears']), waiting(['weightKg', 'heightCm']), waiting(['sex', 'kvp'])]).toEqual([['patientBirthYear'], ['patientWeightKg', 'patientHeightM'], ['patientSex']]);
  });

  test('a cut-off, a value divided by the height and notes have their own sentences', () => {
    const cutOff = { value: 110, marks: 'below', derivedAgainst: 'a bone scan', side: 'above', beyondMeasurementError: true };
    const bone = first(applied('bone', { unit: 'HU', range: undefined, percentile: undefined, zScore: undefined, expected: undefined, cutOffs: [cutOff, { ...cutOff, value: 200, side: 'below', beyondMeasurementError: false }], notes: ['read in one slice.'] }));
    expect(bone.lines).toEqual([
      'Above the cut-off of 110 HU, also with the measurement error. It was derived against a bone scan; the study marks values below it.', 'Below the cut-off of 200 HU, but the measurement error reaches across a limit. It was derived against a bone scan; the study marks values below it.', 'read in one slice.',
    ]);
    expect(bone.short).toBe('bone A et al. 2020: above 110, below 200');
    const muscle = first(applied('muscle', { unit: 'cm²/m²', percentile: undefined, expected: { value: 50, low: 50, high: 50 } }));
    expect(muscle.lines[0]).toBe('Divided by the square of the height, as in the study: 160 ± 6 cm²/m².');
    expect(muscle.lines.at(-1)).toBe('Expected in this group: 50 cm²/m².');
    expect(muscle.short).toBe('muscle A et al. 2020: within the range');
  });

  test('in a table say when there is none, and which facts can be entered', () => {
    expect(shortTexts(assessment('volumeMl', []))).toEqual(['no published values']);
    expect(shortTexts(assessment('volumeMl', [refusedStudy('a')]))).toEqual(['no study applies']);
    expect(shortTexts(volumeAssessment())).toHaveLength(2);
    expect(factsToEnter(volumeAssessment())).toEqual(['patientHeightM', 'patientSex']);
    const list = [assessment('equivalentMm', [], { measurement: { place: 'L1' } }), volumeAssessment()];
    expect(assessmentOf(list, 'volumeMl')).toBe(list[1]);
    expect([assessmentOf(list, 'equivalentMm', 'L1'), assessmentOf(list, 'equivalentMm', 'L2'), assessmentOf(undefined, 'a')]).toEqual([list[0], undefined, undefined]);
    expect(idOf(list[0])).toBe('equivalentMm L1');
  });

  test('are lines of the text', () => {
    expect(referenceLines()).toEqual([]);
    const lines = referenceLines([volumeAssessment()]);
    expect([lines[0], lines[1], lines.at(-1)]).toEqual(['Volume: 160 ± 6 ml', '  first A et al. 2020. Men, 45 to 54 years, n = 174, United States.', expect.stringMatching(/^ {2}2 studies give/)]);
    expect(lines.join()).toContain('  third A et al. 2015: Not applicable');
    expect(STATEMENT).toContain('clinician');
  });
});

describe('the bar', () => {
  test('sets the value with its error beside the range, open where the study gives no end', () => {
    const bar = barOf(applied('a'));
    expect(bar.range.start).toBeLessThan(bar.low);
    expect(bar.low).toBeLessThan(bar.value);
    expect(bar.value).toBeLessThan(bar.expected);
    expect(bar.high).toBeLessThan(bar.range.end);
    expect(barOf(applied('a', { range: { from: 100 } })).range).toMatchObject({ end: 100, isOpenAbove: true, isOpenBelow: false });
    expect(barOf(applied('a', { range: { to: 200 }, expected: undefined }))).toMatchObject({ expected: null, range: { start: 0, isOpenBelow: true } });
  });
  test('needs something to set the value beside', () => {
    expect(barOf(applied('a', { compared: undefined }))).toBeNull();
    expect(barOf(applied('a', { range: undefined }))).toBeNull();
    const zero = { value: 0, uncertainty: { low: 0, high: 0 } };
    expect(barOf({ unit: '', compared: zero, cutOffs: [{ value: 0 }] })).toMatchObject({ value: 50, cutOffs: [{ at: 50, value: 0 }] });
    expect(barOf({ unit: '', compared: { value: 5, uncertainty: { low: 5, high: 5 } }, cutOffs: [{ value: 5 }] }).value).toBeCloseTo(50);
  });
});
