/** The results of a study as plain text, section by section, for a report written elsewhere. */
import { CHANGE_PRECISION, PRECISION } from './results';
import { systemLines } from './results-systems';
import { derivedRows, patientRows, studyRows } from './facts';
import { referenceLines } from './reference-ranges';
import { ERROR_NOTE } from './measurement-error';
import { stoneLines } from './stone-facts';
import { DECISION_SUPPORT, SUGGESTIONS } from './statements';

const section = (title, lines) => (lines.length > 0 ? [title, ...lines, ''] : []);
const indented = (text) => `  ${text}`;

/** One line that names a finding, with its status. */
export const findingTitle = ({ name, organ, place }) => [name, organ, place].filter(Boolean).join(', ');

/** The heading of a history: what it is about, and the name somebody gave it in quotes. */
export function historyTitle({ title, outline }) {
  const mask = outline ? ` (mask “${outline}”)` : '';
  return `${title}${mask}`;
}

/** `timeOf(key)` says when a decision was stored, or nothing. */
export function statusText({ status, decisionKey }, timeOf) {
  if (!decisionKey) return status;
  const at = timeOf(decisionKey);
  const when = at ? `, ${at}` : '';
  return `${status} by a clinician${when}`;
}

/** One date of a history of a size and a density. */
function historyLine({ sizeHead, densityHead }, { date, state, size, density, change }) {
  const seen = state ? `${state}, ` : '';
  return indented(`${date}: ${seen}${sizeHead.toLowerCase()} ${size}, ${densityHead.toLowerCase()} ${density}, change ${change}`);
}

export function resultsText({ header, organs, findings, refused, otherAreas, overTime, conclusion, conclusions, notes, densityFacts, densityOverTime, systems, isSized, hasErrors, patient, missing = [], hasRanges, hasEstimates }, timeOf) {
  const ranged = hasRanges ? [...organs, ...systems.map(({ label, data: { references } }) => ({ label, references }))].filter(({ references }) => references?.length > 0) : [];
  const stoneOf = ({ stoneFacts, stoneHistory, stoneFactsReason } = {}) => {
    if (stoneFacts) return stoneLines(stoneFacts, stoneHistory, hasEstimates);
    return stoneFactsReason ? [`Not measured as a possible stone: ${stoneFactsReason}.`] : [];
  };
  const lineOf = (finding) => [`- ${findingTitle(finding)}: ${statusText(finding, timeOf)}`, ...finding.facts.map(indented), ...stoneOf(finding.area).map(indented), ...(finding.note ? [indented(`Note: ${finding.note}`)] : [])];
  return [
    ...section('RESULTS', studyRows(header).map(([name, value]) => `${name}: ${value}`)),
    ...section('PATIENT', [...[...patientRows(header, patient), ...derivedRows(patient).map(({ name, value }) => [name, value])].map(([name, value]) => `${name}: ${value}`), ...missing.map(({ text }) => text)]),
    ...section('ORGANS', organs.flatMap(({ label, volume, density, outlined, cautions }) => [`- ${label}: ${volume}, mean ${density}, outlined ${outlined}`, ...cautions.map(indented)])),
    ...section('LIVER DENSITY', densityFacts),
    ...systems.flatMap((system) => section(system.label.toUpperCase(), systemLines(system))),
    ...section('AGAINST PUBLISHED VALUES', ranged.length > 0 ? [...ranged.flatMap(({ label, references: list }) => [label, ...referenceLines(list).map(indented)]), ranged[0].references[0].statement] : []),
    ...section('FINDINGS', [
      ...(findings.length > 0 ? findings.flatMap(lineOf) : ['None listed.']),
      ...(isSized ? [PRECISION] : []),
      ...(otherAreas > 0 ? [`Areas of another density without a decision, not listed here: ${otherAreas}`] : []),
    ]),
    ...section('REJECTED BY A CLINICIAN', refused.flatMap(lineOf)),
    ...section('OVER TIME', [...overTime.flatMap((history) => [historyTitle(history), ...history.rows.map((row) => historyLine(history, row))]), ...(overTime.some(({ isFocus }) => isFocus) ? [CHANGE_PRECISION] : [])]),
    ...section('LIVER DENSITY OVER TIME', densityOverTime.flatMap(({ rows }) => rows.flatMap(({ date, liver, change, spleen, difference, differenceChange, voltage, note }) => [`${date}: liver ${liver}, change ${change}, spleen ${spleen}, liver minus spleen ${difference}, change ${differenceChange}, tube voltage ${voltage}`, ...(note ? [indented(note)] : [])]))),
    ...section('CONCLUSION', [...(conclusion ? [conclusion] : []), ...conclusions.map(({ label, text }) => `${label}: ${text}`)]),
    ...section('OTHER STORED NOTES', notes.map(({ text, reviewStatus }) => `- ${text} (${reviewStatus})`)),
    ...(hasErrors ? [ERROR_NOTE] : []),
    `${SUGGESTIONS} ${DECISION_SUPPORT}`,
  ].join('\n');
}
