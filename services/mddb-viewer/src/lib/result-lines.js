/**
 * Reads lines such as "Potassium 3.1 mmol/L [3.5–5.1] L" into the fields of a
 * form, which a person checks before anything is stored. A field holds text as
 * it stands on the result.
 */
import { itemId, itemName, statedRange } from './laboratory';

const NUMBER = String.raw`-?\d+(?:[.,]\d+)?`;
const isNumber = (text) => new RegExp(`^${NUMBER}$`).test(text);
const numberOf = (text) => Number(text.replace(',', '.'));
const LIMIT = new RegExp(`^([<>≤≥]=?)(${NUMBER})$`);
const BETWEEN = new RegExp(String.raw`^(${NUMBER})\s*(?:[-–—]|to)\s*(${NUMBER})$`);
const MARKS = { l: 'low', low: 'low', '↓': 'low', h: 'high', high: 'high', '↑': 'high', n: 'normal', normal: 'normal' };

export const EMPTY_ROW = { name: '', value: '', unit: '', range: '', flag: '' };

/** The limits a printed range names: "3.5–5.1", "< 5" or words, which stay words. */
export function rangeOf(typed) {
  const text = typed.trim();
  if (text === '') return {};
  const between = BETWEEN.exec(text);
  if (between) return { low: numberOf(between[1]), high: numberOf(between[2]) };
  const [, sign, limit] = LIMIT.exec(text.replaceAll(' ', '')) ?? [];
  return { ...(sign && { [sign.startsWith('<') || sign.startsWith('≤') ? 'high' : 'low']: numberOf(limit) }), rangeText: text };
}

/** What the server gets of a row. A value that is no number is kept in words. */
export function itemOf({ name, value, unit, range, flag }) {
  const typed = value.trim();
  return {
    name: itemId(name.trim()), ...(isNumber(typed) ? { value: numberOf(typed) } : { text: typed }), ...(unit.trim() && { unit: unit.trim() }), ...rangeOf(range), ...(flag && { flag }),
  };
}
/** The fields of a stored item. */
export function rowOf(item) {
  const { name, value, text, unit = '', low, high, rangeText, flag = '' } = item;
  const range = rangeText === undefined && low !== undefined && high !== undefined ? `${low}–${high}` : statedRange(item);
  return { name: itemName(name), value: String(value ?? text), unit, range, flag };
}

/** Takes the mark of the laboratory off the end; "2 L" is an amount. */
function takeFlag(words) {
  const flag = MARKS[words.at(-1).toLowerCase()];
  return flag && !isNumber(words.at(-2) ?? '') ? { flag, rest: words.slice(0, -1) } : { flag: '', rest: words };
}
const isRange = (word) => BETWEEN.test(word);

/** One line as a row, or null where no value can be told from the name. */
export function rowOfLine(line) {
  const bracket = /[[(]([^[\]()\d]*\d[^[\]()]*)[\])]/.exec(line);
  const text = (bracket ? line.replace(bracket[0], ' ') : line).replaceAll(/(\d)\s*[–—-]\s+(\d)/g, '$1–$2').replaceAll(/([<>≤≥]=?)\s+/g, '$1').trim();
  const { flag, rest } = takeFlag(text.split(/\s+/));
  const limitAt = rest.findIndex((word, i) => i > 0 && LIMIT.test(word));
  const numberAt = rest.findLastIndex((word, i) => i > 0 && isNumber(word));
  const at = numberAt > 0 ? numberAt : limitAt;
  if (at > 0) {
    const after = rest.slice(at + 1);
    const printed = after.find((word) => isRange(word) || LIMIT.test(word)) ?? '';
    return { name: rest.slice(0, at).join(' ').replace(/:$/, ''), value: rest[at], unit: after.filter((word) => word !== printed).join(' '), range: bracket?.[1].trim() ?? printed, flag };
  }
  const [, name, words] = /^([^:]+):\s*(\S.*)$/.exec(line.trim()) ?? [];
  return name ? { ...EMPTY_ROW, name: name.trim(), value: words } : null;
}

/** All lines: the `rows` that were read, and the lines `left` over. */
export function readLines(text) {
  const lines = text.split('\n').filter((line) => line.trim() !== '').map((line) => ({ line, row: rowOfLine(line) }));
  return { rows: lines.flatMap(({ row }) => row ?? []), left: lines.filter(({ row }) => !row).map(({ line }) => line) };
}
