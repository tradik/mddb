/**
 * The results of a study without what tells whose they are: no patient ID, no
 * dates and none of the texts people typed. Another date becomes the time
 * between it and the study.
 */
import { isServerLabel } from './organ-groups';

const DAYS_PER_MONTH = 30.44;
const MS_PER_DAY = 86400000;

/** How long before or after the study something was, such as "about 12 months before this study". */
export function intervalText(date, studyDate) {
  if (date === studyDate) return 'this study';
  const months = Math.round((Date.parse(studyDate) - Date.parse(date)) / MS_PER_DAY / DAYS_PER_MONTH);
  if (Number.isNaN(months)) return 'another study';
  const count = Math.abs(months);
  const unit = count === 1 ? 'month' : 'months';
  const size = count === 0 ? 'less than a month' : `about ${count} ${unit}`;
  return `${size} ${date < studyDate ? 'before' : 'after'} this study`;
}

/** A year of birth tells more than the server lets out, and the age with it. */
const TELLING = new Set(['patientBirthYear', 'ageYears']);

const IDENTIFYING = new Set(['Patient ID', 'Study date', 'Series']);

/** The history of a possible stone names its dates; they become times before the study as well. */
function withoutDates(area, studyDate) {
  if (!area?.stoneHistory) return area;
  const { dates, intervals, overall } = area.stoneHistory;
  const when = (item) => ({ ...item, from: intervalText(item.from, studyDate), to: intervalText(item.to, studyDate) });
  return { ...area, stoneHistory: { ...area.stoneHistory, dates: dates.map((item) => ({ ...item, date: intervalText(item.date, studyDate) })), intervals: intervals.map(when), overall: overall && when(overall) } };
}

export function withoutIdentity(results, studyDate) {
  const rowsOf = (rows) => rows.map((row) => ({ ...row, date: intervalText(row.date, studyDate) }));
  const madeUp = new Set(results.organs.map(({ label }) => label.toLowerCase()).filter((label) => !isServerLabel(label)));
  /** The name of an outline, unless somebody made it up. */
  const labelOf = (label) => (madeUp.has(label?.toLowerCase()) ? 'Other structure' : label);
  const withoutNote = (finding) => ({ ...finding, organ: labelOf(finding.organ), note: '', outline: undefined, area: withoutDates(finding.area, studyDate) });
  return {
    ...results,
    header: results.header.filter(([name]) => !IDENTIFYING.has(name)),
    findings: results.findings.map(withoutNote),
    refused: results.refused.map(withoutNote),
    organs: results.organs.map((organ) => ({ ...organ, label: labelOf(organ.label) })),
    patient: results.patient && { facts: results.patient.facts.filter(({ fact }) => !TELLING.has(fact)), derived: results.patient.derived.filter(({ name }) => !TELLING.has(name)).map((item) => ({ ...item, at: labelOf(item.at) })) },
    missing: results.missing?.filter(({ fact }) => fact !== 'patientBirthYear'),
    overTime: results.overTime.map((history) => ({ ...history, title: labelOf(history.title), outline: undefined, rows: rowsOf(history.rows) })),
    densityOverTime: results.densityOverTime.map((item) => ({ ...item, rows: rowsOf(item.rows) })),
    conclusion: '', conclusions: [], notes: [],
  };
}
