import { expect, test } from 'vitest';
import { amount } from '../../test/systems-env';
import { errorOf } from '../../test/report-env';
import { amountText } from './measured-value';
import { amountOf } from './report';
import { changeRange, changeText, differenceWithError, isSignedMeasure, measured } from './measurement-error';

test('a quantity that cannot be below 0 has no error that reaches below it', () => {
  expect(measured(0, 'mm', errorOf(3.4))).toBe('up to 3.4 mm');
  expect(measured(2, 'mm', errorOf(3.4))).toBe('2 mm (up to 5.4 mm)');
  expect(measured(18, 'mm', errorOf(3))).toBe('18 ± 3 mm');
  expect(measured(3, 'mm', errorOf(3))).toBe('3 ± 3 mm');
  expect([amountText(amount(0, 11), 'mm³'), amountText(amount(4, 11), 'mm³')]).toEqual(['up to 11 mm³', '4 mm³ (up to 15 mm³)']);
});

test('densities, angles and differences can be below 0 and keep it', () => {
  expect([measured(0, 'HU', errorOf(3)), measured(1, 'degrees', errorOf(3)), measured(-2, '°', errorOf(3))]).toEqual(['0 ± 3 HU', '1 ± 3 degrees', '-2 ± 3 °']);
  expect(changeText(0, 'mm', { uncertainty: errorOf(3.4) })).toBe('0 ± 3.4 mm, within the measurement error');
});

test('a value below 0 or a signed measure never becomes an upper limit', () => {
  expect(measured(-2.8, 'cm²', errorOf(2.4))).toBe('-2.8 ± 2.4 cm²');
  expect(amountOf({ name: 'iliopsoasAreaDifferenceCm2', value: -2.8, unit: 'cm2', uncertainty: errorOf(3) })).toBe('-2.8 ± 3 cm²');
  expect(amountOf({ name: 'iliopsoasAreaDifferenceCm2', value: 0.5, unit: 'cm2', uncertainty: errorOf(3) })).toBe('0.5 ± 3 cm²');
  expect(['offsetForwardMm', 'groinAsymmetryMl', 'placeZRobust', 'zOfArea', 'cnr', 'skewness', 'maxDiameterMm', undefined].map((name) => isSignedMeasure({ name }))).toEqual([true, true, true, true, true, true, false, false]);
  expect(isSignedMeasure({ name: 'newMm', signed: true })).toBe(true);
  expect(['meanHu', 'noiseSdHu', 'sdHu', 'robustSdHu', 'iqrHu', 'partSpreadHu'].map((name) => isSignedMeasure({ name, unit: 'HU' }))).toEqual([true, false, false, false, false, false]);
  expect(amountOf({ name: 'noiseSdHu', value: 2, unit: 'HU', uncertainty: errorOf(3) })).toBe('2 HU (up to 5 HU)');
});

test('a change carries its sign on both ends of an uneven range, and a density does not', () => {
  const uneven = { bias: true, interval: { low: -1013, high: 223 } };
  expect(differenceWithError(68, 'HU', uneven)).toBe('+68 HU (-1,013 to +223)');
  expect(changeText(68, 'HU', { uncertainty: uneven, percent: 12 })).toMatch(/^\+68 HU \(-1,013 to \+223\) \(\+12/);
  expect(changeRange({ low: 0, high: 5 })).toBe('0 to +5');
  expect(measured(800, 'HU', { bias: true, interval: { low: 780, high: 1100 } })).toBe('800 HU (780 to 1,100)');
});
