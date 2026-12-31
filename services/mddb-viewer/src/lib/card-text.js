/** The history of a patient as text for a language model, as the server gave it: with or without what tells who it is. */
import { derivedRows, factName, factText } from './facts';
import { GROUPS, STATEMENTS, historyRows, whenText } from './patient-history';
import { analysisTables } from './patient-card';

const HEAD = 'PATIENT CARD\nWhat is stored and entered about one patient. "Not measured yet" says nothing about what a scan shows. Results of other examinations stand as they were entered, with the ranges and marks of the laboratory.';
const DAYS = 'Dates are left out: day 0 is the day of the first entry. Notes and texts of reports are left out too, and so are names and units the server does not know.';

const section = (title, lines) => (lines.length > 0 ? `\n${title}\n${lines.join('\n')}` : null);
const line = (text, depth = 1) => `${'  '.repeat(depth)}${text}`;

const factLine = (fact) => line(`${factName(fact.fact)}: ${factText(fact, fact.unit)}${fact.date || fact.daysFromFirst !== undefined ? `, ${whenText(fact).toLowerCase()}` : ''}`);
const entryLines = ({ date, title, rows, facts, texts }) => [line(`${date}: ${title}`), ...rows.map(([name, text]) => line(`${name}: ${text || 'given in words, left out'}`, 2)), ...facts.map((fact) => line(fact, 2)), ...texts.map((text) => line(text.replaceAll('\n', `\n${line('', 2)}`), 2))];
const tableLines = ({ title, dates, rows }) => [line(title), ...rows.map((row) => line(`${row.title}: ${row.cells.map(({ text }, at) => `${text} (${whenText(dates[at]).toLowerCase()})`).join('; ')}`, 2))];

export function cardText(history) {
  const { subjectId, deidentified, patient = { facts: [], studies: [] }, entries, disclaimer } = history;
  const dayOf = (studyRef) => whenText(entries.find(({ ref }) => ref === studyRef));
  const calculated = patient.studies.flatMap((study) => ['patient', 'organs', 'aorta', 'body'].flatMap((place) => derivedRows(study, place)).map(({ name, value }) => line(`${name}: ${value}, study of ${dayOf(study.studyRef).toLowerCase()}`)));
  return [
    HEAD, deidentified ? DAYS : `Patient ID: ${subjectId}`,
    section('ABOUT THE PATIENT', patient.facts.map(factLine)), section('CALCULATED FROM THESE FACTS AND THE SCANS', calculated),
    section('IN ORDER OF TIME', historyRows(history, Object.keys(GROUPS)).flatMap(entryLines)),
    section('MEASURED IN THE SCANS', analysisTables(history).flatMap(tableLines)),
    section('DECISIONS AND WHAT WAS WRITTEN', historyRows(history, [STATEMENTS]).flatMap(entryLines)),
    disclaimer && `\n${disclaimer}`,
  ].filter(Boolean).join('\n');
}
