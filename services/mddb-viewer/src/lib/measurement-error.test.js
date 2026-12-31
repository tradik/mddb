import { expect, test } from 'vitest';
import { amount } from '../../test/systems-env';
import { errorOf } from '../../test/report-env';
import { amountText } from './measured-value';
import { changeText, measured } from './measurement-error';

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
