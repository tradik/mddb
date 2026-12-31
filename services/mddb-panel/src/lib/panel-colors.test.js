// @vitest-environment jsdom
// Colour tokens as numbers.
import { test, expect } from 'vitest';
import { parseHexColor, tokenColor } from './panel-colors';

test('hex colours, long and shortened', () => {
  expect(parseHexColor(' #0369a1 ')).toEqual([3 / 255, 0x69 / 255, 0xa1 / 255]);
  expect(parseHexColor('#fff')).toEqual([1, 1, 1]);
  expect(parseHexColor('rgb(1 2 3)')).toBeNull();
});

test('a token of the page, and grey for one that cannot be read', () => {
  document.documentElement.style.setProperty('--color-accent', '#ff0000');
  expect(tokenColor('accent')).toEqual([1, 0, 0]);
  expect(tokenColor('missing')).toEqual([0.5, 0.5, 0.5]);
});
