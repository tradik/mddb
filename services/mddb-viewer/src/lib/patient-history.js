/** The history of a patient as rows of a page. The server gives what is stored; what nobody measured yet is said so. */
import { formatValue } from '@panel/lib/dicom-format';
import { placeText } from './dense-foci';
import { eventFacts, eventRows, eventTitle, groupOf, organText } from './events';
import { measured, rounded } from './measurement-error';
import { shareText } from './hypotheses';

const NOT_MEASURED = 'not measured yet';
const STATES = {
  detected: 'seen', raisedDensity: 'not seen, density raised', notRaised: 'not seen, density not raised', notAssessable: 'cannot be judged',
  stale: 'the series changed after the outline was made', notAnalysed: NOT_MEASURED,
};
const FINDINGS = { denseFocus: 'Dense focus', densityArea: 'Area of another density', unusualRegion: 'Unusual region', liverDensity: 'Liver density' };
export const ANALYSES = { spine: 'Spine', aorta: 'Aorta', body: 'Body composition', wall: 'Abdominal wall', bowel: 'Bowel', vessels: 'Blood vessels', appendix: 'Appendix', entheses: 'Tendon attachments' };

const DAYS = { month: 30.44, year: 365.25 };
/** "10 days", "8 months" or "2.5 years". */
export function spanText(days) {
  const count = (value, unit) => `${formatValue(value)} ${unit}${value === 1 ? '' : 's'}`;
  if (days < 60) return count(days, 'day');
  return days < 2 * DAYS.year ? count(Math.round(days / DAYS.month), 'month') : count(rounded(days / DAYS.year), 'year');
}

const isExact = ({ datePrecision = 'day' }) => datePrecision === 'day';
/** The time since the entry shown before, or none; "about" where a date is known by month or year only. */
function gapText(entry, before) {
  if (entry.daysFromFirst === undefined || before?.daysFromFirst === undefined) return null;
  const days = entry.daysFromFirst - before.daysFromFirst;
  if (days === 0) return 'the same day';
  return `${isExact(entry) && isExact(before) ? '' : 'about '}${spanText(days)} later`;
}
/** When something was: its date, or in an export without dates the day counted from the first entry. */
export const whenText = ({ date, daysFromFirst }) => date ?? (daysFromFirst === undefined ? 'No date' : `Day ${daysFromFirst}`);

export const findingTitle = ({ kind, organ, position }) => [FINDINGS[kind] ?? kind, organText(organ).toLowerCase(), placeText(position)].filter(Boolean).join(', ');

/** A finding on a date in few words: "seen, 5.2 ± 0.4 mm, 900 HU". */
export function findingText({ state, reason, maxDiameterMm, peakHu, uncertainty = {} }) {
  return [
    STATES[state] ?? state, reason, maxDiameterMm !== undefined && measured(maxDiameterMm, 'mm', uncertainty.maxDiameterMm),
    peakHu !== undefined && `highest ${measured(peakHu, 'HU', uncertainty.peakHu)}`,
  ].filter(Boolean).join(', ');
}
export const organFact = ({ state, incomplete, volumeMl, meanHu, uncertainty = {} }) => (state === 'measured'
  ? [volumeMl !== undefined && `${incomplete ? 'at least ' : ''}${measured(volumeMl, 'ml', incomplete ? undefined : uncertainty.volumeMl)}`, meanHu !== undefined && `mean ${measured(meanHu, 'HU', uncertainty.meanHu)}`].filter(Boolean).join(', ')
  : STATES[state] ?? state);

/** What a study shows: `[name, text]` by organ, finding and whole-series analysis. */
function studyFacts({ ref, study }, { organs, findings }) {
  const on = (list, nameOf, textOf) => list.flatMap((item) => item.dates.filter(({ studyRef }) => studyRef === ref).map((date) => [nameOf(item), textOf(date)]));
  const analyses = Object.entries(ANALYSES).map(([id, name]) => {
    const own = study.series.flatMap((series) => series.analyses.filter(({ analysis }) => analysis === id));
    return own.length > 0 && [name, own.some(({ state }) => state === 'measured') ? 'measured' : NOT_MEASURED];
  });
  return [...on(organs, ({ organ }) => organText(organ), organFact), ...on(findings, findingTitle, findingText), ...analyses.filter(Boolean)];
}

const PLACE_STATES = { notListed: 'the place is not in the stored result any more', notAnalysed: 'no result is stored' };
/** A place that an analysis of the whole series listed: "Abdominal wall: possible wall defect". Its name holds the words of the server. */
function wholePlaceText({ analysis, state, name = '' }) {
  const words = name.replaceAll(/([a-z])([A-Z])/g, (_, last, first) => `${last} ${first.toLowerCase()}`);
  return `${ANALYSES[analysis] ?? analysis}: ${words || (PLACE_STATES[state] ?? state)}`;
}

const DECISIONS = { confirmed: 'Finding confirmed', rejected: 'Finding rejected' };
/** What an entry is, with the names of what it refers to: `{ title, facts, rows, texts }`. */
function contentOf(entry, history) {
  const { entries, findings } = history;
  const about = (ref) => findings.find((finding) => finding.ref === ref);
  const nameOf = (ref) => (about(ref) ? [`About: ${findingTitle(about(ref))}`] : []);
  const ofStudy = (ref) => entries.filter((item) => item.ref === ref).map((item) => (item.date ? `Study of ${item.date}` : `Study of ${whenText(item).toLowerCase()}`));
  const ofEvent = (ref) => entries.filter((item) => item.ref === ref).map((item) => `Belongs to: ${eventTitle(item.event)}, ${whenText(item).toLowerCase()}`);
  const { type, [type]: own } = entry;
  switch (type) {
    case 'study':
      return { title: ['Study', own.modality, own.bodyPart].filter(Boolean).join(', '), rows: studyFacts(entry, history) };
    case 'event':
      return { title: eventTitle(own), rows: eventRows(own), facts: [...eventFacts(own), ...nameOf(own.findingRef), ...ofStudy(own.studyRef), ...ofEvent(own.eventRef)], texts: [own.conclusion, own.note].filter(Boolean) };
    case 'decision':
      return { title: `${DECISIONS[own.status] ?? own.status} by a clinician`, facts: [...(own.decidedBy ? [`By ${own.decidedBy}`] : []), ...nameOf(own.findingRef), ...(own.place ? [`About: ${wholePlaceText(own.place)}`] : []), ...ofStudy(own.studyRef)] };
    case 'conclusion':
      return { title: 'Conclusion written', facts: ofStudy(own.studyRef) };
    case 'explanation':
      return { title: 'Explanation for the patient approved', facts: [own.approvedBy && `By ${own.approvedBy}`, ...ofStudy(own.studyRef)].filter(Boolean) };
    default:
      return {
        title: `Explanations compared, ${organText(own.organ).toLowerCase()}`, rows: own.explanations.map((item) => [item.name, shareText(item)]),
        facts: [...nameOf(own.findingRef), ...ofStudy(own.studyRef), ...(own.outdated.length > 0 ? ['Something changed since this was calculated'] : []), own.statement],
      };
  }
}

/** The series that shows a study best, or none. */
export const seriesOfStudy = ({ series }) => series.filter(({ hasPixels }) => hasPixels).toSorted((a, b) => b.sliceCount - a.sliceCount)[0]?.key;

/** The groups of the timeline; what a clinician decided or wrote about a study is a list of its own. */
export const GROUPS = { study: 'Studies', procedure: 'Procedures', event: 'Other events', result: 'Results', note: 'Notes' };
export const STATEMENTS = 'statement';
export function groupOfEntry({ type, event }) {
  if (type === 'study') return 'study';
  return event ? groupOf(event.kind) : STATEMENTS;
}

/** The entries of some groups in order of time, the oldest first: `{ ref, type, group, date, gap, title, facts, rows, texts, eventKey, studyKey, seriesKey }`. */
export function historyRows(history, groups) {
  return history.entries.filter((entry) => groups.includes(groupOfEntry(entry))).map((entry, i, all) => ({
    facts: [], rows: [], texts: [], ...contentOf(entry, history), ref: entry.ref, type: entry.type, group: groupOfEntry(entry), date: whenText(entry), gap: gapText(entry, all[i - 1]),
    eventKey: entry.event?.key, studyKey: entry.study?.key, seriesKey: entry.study && seriesOfStudy(entry.study),
  }));
}

/** The findings an event can belong to: those with a stored outline or a decision, as `{ key, title }`. */
export function findingChoices({ findings, entries }) {
  return findings.flatMap((finding) => {
    const decided = entries.find(({ ref }) => finding.decisionRefs?.includes(ref));
    const key = finding.maskKeys?.at(-1) ?? decided?.decision.key;
    return key ? [{ key, title: findingTitle(finding) }] : [];
  });
}

/** The newest outline of every organ, which an analysis starts from: `{ key, mask, organ }`. */
export const newestOutlines = ({ organs }) => organs.flatMap(({ organ, dates }) => {
  const mask = dates.findLast(({ state }) => state === 'measured')?.maskKey;
  return mask ? [{ key: mask.split('/masks/')[0], mask, organ }] : [];
});
