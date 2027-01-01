/** What the view over time can show, and what it says about each date. */
import { liveMasks } from '@panel/lib/dicom-masks';
import { areaName } from './areas';
import { focusName, isFocus, placeInShort, stateText } from './dense-foci';
import { ORGANS } from './organs';
import { measured } from './measurement-error';

const MS_PER_DAY = 86400000;
const DAYS_PER_MONTH = 30.4375;
const MONTHS = 12;

function count(n, unit) {
  if (n === 0) return '';
  return `${n} ${unit}${n === 1 ? '' : 's'}`;
}

/** "3 years 9 months earlier" than the newest date, or "the newest". */
export function beforeNewest(date, newest) {
  const days = Math.round((Date.parse(newest) - Date.parse(date)) / MS_PER_DAY);
  if (days === 0) return 'the newest';
  const months = Math.round(days / DAYS_PER_MONTH);
  const text = months === 0 ? count(days, 'day') : [count(Math.floor(months / MONTHS), 'year'), count(months % MONTHS, 'month')].filter(Boolean).join(' ');
  return `${text} earlier`;
}

/** The organs to choose from: the usual ones and every other stored outline. */
export function organChoices(seriesList, label) {
  const stored = seriesList.flatMap((series) => liveMasks(series).map((mask) => mask.label));
  return [...new Set([...ORGANS.map((organ) => organ.label), ...stored, label])];
}

/** "Possible stone, Right kidney, 2026-12-29". */
export const findingTitle = (area) => `${areaName(area) ?? 'Suspicious area'}, ${area.label}, ${area.date}`;

/** What the server found at the place of a dense focus on a date, or null when it says nothing about it. */
export function historyText(area, { key, date }) {
  if (!area || !isFocus(area)) return null;
  const entry = area.dates.find(({ seriesKey, studyDate }) => (seriesKey ? seriesKey === key : studyDate === date));
  if (!entry) return null;
  const { state, reason, focus = {}, place } = entry;
  if (state !== 'present') return `${focusName(area)}: ${[stateText(entry), reason, place && placeInShort(place)].filter(Boolean).join(', ')}`;
  const size = focus.maxDiameterMm === undefined ? '' : `, ${measured(focus.maxDiameterMm, 'mm', focus.uncertainty?.maxDiameterMm)}`;
  const density = focus.maxHu === undefined ? '' : `, highest ${measured(focus.maxHu, 'HU')}`;
  return `${focusName({ ...area, ...focus })}: seen${size}${density}`;
}
