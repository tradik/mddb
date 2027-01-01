/**
 * Explanations for a dense focus seen again after a treatment, weighed by the
 * server. A clinician gives the inputs nobody measured or published; the page
 * never suggests one. Shares are fractions of 1 at the server and per cent here.
 */
import { formatValue } from '@panel/lib/dicom-format';
import { liveMasks } from '@panel/lib/dicom-masks';
import { kindText } from './events';
import { writtenAt } from '@panel/lib/dicom-description';
import { measured, rounded } from './measurement-error';

const HUNDRED = 100;
/** Priors are entered rounded; the server takes a sum this far off. */
const PRIORS_SLACK = 1;
const percent = (share) => formatValue(rounded(share * HUNDRED));
export const percentText = (share) => `${percent(share)} %`;

/** "67.5 % (37 to 80.5 %)", or the range alone while an input has no value. */
export const shareText = ({ value, low, high }) => (value === null || value === undefined ? `between ${percent(low)} and ${percent(high)} %` : `${percent(value)} % (${percent(low)} to ${percent(high)} %)`);

/** Where an input comes from; the classes also have their colours in every chart. */
export const CLASSES = {
  published: { name: 'Published', fill: 'fill-info', dot: 'bg-info' },
  measured: { name: 'Measured', fill: 'fill-mark', dot: 'bg-mark' },
  assumed: { name: 'Assumed', fill: 'fill-warn', dot: 'bg-warn' },
};

/** The explanations in the order of the server, told apart by colour and line. */
export const LINES = [{ color: '#ba68c8' }, { color: '#26a69a', dash: '8 4' }, { color: '#ff7043', dash: '2 4' }];
export const lineOf = (index) => LINES[index % LINES.length];

/** What names a focus of the review for the server: its place on the last date it is followed to. */
export function focusRequest(area, seriesList) {
  const last = area.dates.at(-1);
  const series = last && last.seriesKey !== area.seriesKey && seriesList.find(({ key }) => key === last.seriesKey);
  const mask = series && liveMasks(series, area.label)[0];
  const place = last?.focus?.centre ?? last?.place?.centre;
  return mask && place ? { mask: mask.key, centre: place } : { mask: area.organKey, centre: area.exact };
}

export const FIELDS = [['value', 'Value'], ['low', 'Lowest'], ['high', 'Highest']];
const toShare = (text) => Number((Number(text) / HUNDRED).toFixed(6));
const isGiven = (text) => text !== undefined && text.trim() !== '';

/** The typed per cents of stored settings, by factor. */
export const inputsOf = ({ factors = {} }) => Object.fromEntries(Object.entries(factors)
  .map(([id, estimate]) => [id, Object.fromEntries(Object.entries(estimate).map(([name, share]) => [name, String(Number((share * HUNDRED).toFixed(4)))]))]));

/** The settings for the server; a factor without anything typed is left out. */
export const settingsOf = (inputs) => ({
  factors: Object.fromEntries(Object.entries(inputs).map(([id, typed]) => [id, Object.fromEntries(Object.entries(typed).filter(([, text]) => isGiven(text)).map(([name, text]) => [name, toShare(text)]))])
    .filter(([, estimate]) => Object.keys(estimate).length > 0)),
});

/** What is wrong with the typed numbers of a factor, or null. */
export function problemOf(typed = {}) {
  const [value, low, high] = FIELDS.map(([name]) => (isGiven(typed[name]) ? Number(typed[name]) : null));
  if ((low === null) !== (high === null)) return 'Enter both ends of the range or neither.';
  if (low !== null && low > high) return 'The lowest value is above the highest.';
  return low !== null && value !== null && (value < low || value > high) ? 'The value lies outside its range.' : null;
}

/** "The priors add up to 140 %", as long as each has a value and they do not add up to one. */
export function priorsText({ hypotheses }, inputs) {
  const values = hypotheses.map(({ prior }) => inputs[prior]?.value);
  if (values.length === 0 || !values.every(isGiven)) return null;
  const sum = rounded(values.reduce((all, text) => all + Number(text), 0));
  return Math.abs(sum - HUNDRED) <= PRIORS_SLACK ? null : `The priors add up to ${formatValue(sum)} %. They must add up to 100 %.`;
}

/** The inputs by what a clinician does with them: `asked` are to be entered or were, `given` come from scans or studies, and `unused` do not count here. */
export const factorGroups = ({ factors }) => ({
  asked: factors.filter((factor) => factor.used && factor.class === 'assumed'), given: factors.filter((factor) => factor.used && factor.class !== 'assumed'), unused: factors.filter(({ used }) => !used),
});

/** "50 % after 5 years", or the range of the rate where the source gives no more. */
function studyRate({ years, percent: rate, lowPercent, highPercent }) {
  const share = rate === null || rate === undefined ? `${formatValue(lowPercent)} to ${formatValue(highPercent)}` : formatValue(rate);
  if (!years) return `${share} %`;
  return `${share} % after ${formatValue(years)} ${years === 1 ? 'year' : 'years'}`;
}

/** The studies behind the inputs, each once: `{ id, text, rates, about }`. */
export function sourcesOf({ factors }) {
  const studies = new Map(factors.flatMap(({ studies: list = [] }) => list).map((study) => [`${study.citation.doi} ${study.outcome}`, study]));
  return [...studies].map(([id, { citation: { authors, title, journal, year, volume, pages, doi }, patients, population, outcome, derivation, rates, checkedAgainst }]) => ({
    id, doi, text: `${authors}. ${title}${/[?.]$/.test(title) ? '' : '.'} ${journal} ${year};${volume}:${pages}.`,
    rates: rates.map((rate) => studyRate(rate)).join(', '),
    about: [`${formatValue(patients)} patients. ${population}`, `Counted: ${outcome}`, derivation, `Checked against: ${checkedAgainst}.`].filter(Boolean).join(' '),
  }));
}

const STATES = { detected: 'dense focus seen', raisedDensity: 'raised density', notRaised: 'density not raised', notAssessable: 'cannot be judged' };
const REASONS = { otherOrgan: 'it is about another organ', otherSide: 'it is about the other side', otherFocus: 'it is about another finding' };

/** What one scan showed of the focus. */
function seenText({ studyDate, state, reason }) {
  const why = reason ? `, ${reason}` : '';
  return `${studyDate}: ${STATES[state] ?? state}${why}`;
}

/** An entered event, the day it was counted as, and why it was not used. */
function eventText({ date, usedDate, datePrecision, kind, used, reason }) {
  const counted = datePrecision === 'day' ? '' : `, counted as ${usedDate}`;
  const unused = used ? '' : `. Not used: ${REASONS[reason] ?? reason}`;
  return `${date}: ${kindText(kind)}${counted}${unused}`;
}

/** What the scans and the entered events say: `{ dates, events, distance, notes }` as texts. */
export function evidenceTexts({ dates, events, displacementMm, matchMm, notes }) {
  return {
    dates: dates.map((seen) => seenText(seen)),
    events: events.map((event) => ({ key: event.key, isUsed: event.used, text: eventText(event) })),
    distance: displacementMm
      ? `The focus lies ${measured(displacementMm.value, 'mm')} (${formatValue(displacementMm.uncertainty.low)} to ${formatValue(displacementMm.uncertainty.high)}) from its place before the treatment. Places up to ${formatValue(matchMm)} mm apart are followed as one.`
      : 'How far the focus lies from its place before the treatment is not known.',
    notes,
  };
}

const OUTDATED = { mask: 'the outline of the organ was made again', laterScan: 'there is a later scan', events: 'the events were changed' };
/** "Since then: there is a later scan.", or null. */
export const outdatedText = (list) => (list.length > 0 ? `Calculate it again. Since then: ${list.map((name) => OUTDATED[name] ?? name).join(', ')}.` : null);

/** The rows of the chart of influences for one explanation, the largest first. Inputs that move nothing are named in `still`. */
export function influenceRows({ sensitivity }, index) {
  const all = sensitivity.map(({ factor, name, class: kind, low, high, atLow, atHigh }) => ({ id: factor, name, kind, low, high, from: atLow[index], to: atHigh[index], swing: Math.abs(atHigh[index] - atLow[index]) }));
  return { rows: all.filter(({ swing }) => swing > 0).toSorted((a, b) => b.swing - a.swing), still: all.filter(({ swing }) => swing === 0).map(({ name }) => name) };
}

/** The results over one input that say something: at least one point has a value. */
export const shownFunctions = ({ functions }) => functions.filter(({ points }) => points.some(({ hypotheses }) => hypotheses.some(({ value }) => value !== null)));

/** When a calculation was stored, and by whom. */
export const storedText = ({ createdAt, createdBy }) => [writtenAt(createdAt), createdBy].filter(Boolean).join(', ');
