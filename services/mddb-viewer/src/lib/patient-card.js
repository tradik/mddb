/** The tables and charts of the patient card, from the history of a patient and the results grouped by the server. */
import { itemName, itemsOf, statedRange, flagText, valueText } from './laboratory';
import { organText } from './events';
import { ANALYSES, findingText, findingTitle, organFact, seriesOfStudy } from './patient-history';
import { amountOf, nameText } from './report';

const DASH = '–';
/** Rows with one cell for every date. `find(date)` gives a cell `{ text, isMuted, place }` or nothing. */
const cellsOf = (dates, find) => dates.map(({ ref }) => find(ref) ?? { text: DASH, isMuted: true });

/** The dates of organs or findings, the oldest first. */
function datesIn(items) {
  const dates = new Map(items.flatMap((item) => item.dates).map((date) => [date.studyRef, date]));
  return [...dates].map(([ref, { studyDate }]) => ({ ref, date: studyDate })).toSorted((a, b) => a.date.localeCompare(b.date));
}
function datesTable(items, titleOf, cellOf) {
  const dates = datesIn(items);
  return { dates, rows: items.map((item, at) => ({ id: item.ref ?? `${item.organ} ${at}`, title: titleOf(item), cells: cellsOf(dates, (ref) => {
    const found = item.dates.find(({ studyRef }) => studyRef === ref);
    return found && cellOf(found);
  }) })) };
}

/** The findings against the dates; `place` is where one lies in a series. */
export const findingTable = ({ findings }) => datesTable(findings, findingTitle, (found) => ({ text: findingText(found), isMuted: found.state !== 'detected', place: found.centre && { seriesKey: found.seriesKey, centre: found.centre } }));
export const organTable = ({ organs }) => datesTable(organs, ({ organ }) => organText(organ), (found) => ({ text: organFact(found), isMuted: found.state !== 'measured' }));

/** The analysis of a study with the most values: a study can have more than one measured series. */
const measuresOf = ({ study }, id) => study.series.flatMap(({ analyses }) => analyses.filter(({ analysis, measures = [] }) => analysis === id && measures.length > 0)).toSorted((a, b) => b.measures.length - a.measures.length)[0]?.measures;

/** A table for each of the spine, the aorta and the other analyses that has a value on any date: `{ id, title, dates, rows }`. */
export function analysisTables({ entries }) {
  const studies = entries.filter(({ study }) => study);
  return Object.entries(ANALYSES).flatMap(([id, title]) => {
    const measured = studies.map((entry) => ({ ref: entry.ref, date: entry.date, daysFromFirst: entry.daysFromFirst, measures: measuresOf(entry, id) })).filter(({ measures }) => measures);
    const names = [...new Set(measured.flatMap(({ measures }) => measures.map(({ name }) => name)))];
    const rows = names.map((name) => ({ id: name, title: nameText(name), cells: measured.map(({ measures }) => {
      const measure = measures.find((item) => item.name === name);
      return { text: measure ? amountOf(measure) : DASH, isMuted: !measure };
    }) }));
    return rows.length > 0 ? [{ id, title, dates: measured, rows }] : [];
  });
}

/** The studies that can be opened: `{ ref, date, seriesKey }`. */
export const studyLinks = ({ entries }) => entries.filter(({ study }) => study).map(({ ref, date, study }) => ({ ref, date, seriesKey: seriesOfStudy(study) }));

const seriesName = ({ name, unit = '' }) => `${name}\n${unit}`.toLowerCase();
/** The values of one type of examination, one row for each name and unit: `{ dates, rows }` with cells `{ text, range, flag }`. */
export function resultTable({ entries }) {
  const items = entries.map(({ ref, event }) => ({ ref, items: itemsOf(event) }));
  const rows = [...new Map(items.flatMap(({ items: own }) => own).map((item) => [seriesName(item), item]))];
  return {
    dates: entries.filter(({ event }) => itemsOf(event).length > 0).map(({ ref, date }) => ({ ref, date })),
    rows: rows.map(([id, { name }]) => ({ id, title: itemName(name), of: (ref) => items.find((entry) => entry.ref === ref).items.filter((item) => seriesName(item) === id).map((item) => ({ text: valueText(item), range: statedRange(item), flag: flagText(item.flag) })) })),
  };
}

/** The values with more than one date, for a chart: `{ id, title, points }`. */
export const resultCharts = ({ series }) => series.map(({ name, unit, points }) => ({ id: seriesName({ name, unit }), title: valueText({ text: itemName(name), unit: unit && `(${unit})` }), points: points.filter(({ date }) => date) })).filter(({ points }) => new Set(points.map(({ date }) => date)).size > 1);
