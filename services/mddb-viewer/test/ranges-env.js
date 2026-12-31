// Made-up published values beside measurements, as the server gives them.
import { amount } from './systems-env';

export const STATEMENT = 'Reference ranges come from the cited study groups. The clinician decides what a value means.';
const study = (id, year, patch = {}) => ({
  id, citation: { authors: `${id} A, Other B`, title: 'Values of a made-up group', journal: 'Made-up J', year, volume: '1(2)', pages: '3-4', doi: `10.0000/${id}` }, checkedAgainst: 'abstract', population: { n: 1200, country: 'United States', description: 'Persons without a known disease.' }, ...patch,
});
const rank = (percent, edge) => ({ percent, ...(edge && { edge }) });
/** A study that says something about the patient; the measured value is 160 ± 6 ml unless it is replaced. */
export const applied = (id, patch = {}) => ({
  entryId: id, applicable: true, reasons: [], missingFacts: [], notes: [], study: study(id, 2020), definition: 'Volume of the outline.', unit: 'ml', group: { sex: 'M', strata: [{ covariate: 'ageYears', from: 45, to: 54 }], n: 174 }, compared: amount(160, 6),
  expected: { value: 170, low: 165, high: 175 }, zScore: { value: -0.3, low: -0.5, high: -0.1 }, percentile: { value: rank(38.2), low: rank(31), high: rank(46) }, range: { fromPercent: 2.5, toPercent: 97.5, from: 99, to: 250, side: 'within', beyondMeasurementError: true }, ...patch,
});
export const refusedStudy = (id, patch = {}) => ({ entryId: id, applicable: false, reasons: ['it is not known: the height of the patient', 'it is not known: the sex of the patient'], missingFacts: ['heightCm', 'sex', 'contrastAgent'], notes: [], study: study(id, 2015, { checkedAgainst: undefined }), definition: 'Depth in a slice.', unit: 'ml', ...patch });

export const assessment = (name, results, patch = {}) => ({ measurement: { name, value: amount(160, 6), ...patch.measurement }, results, statement: STATEMENT, ...(patch.agreement && { agreement: patch.agreement }) });
/** The volume of an organ in two studies that do not agree, and one that needs the height. */
export const volumeAssessment = () => assessment('volumeMl', [applied('first'), applied('second', { range: { fromPercent: 5, toPercent: 95, from: 170, to: 300, side: 'below', beyondMeasurementError: false }, percentile: { value: rank(5, 'below'), low: rank(5, 'below'), high: rank(5, 'below') }, zScore: undefined, expected: undefined }), refusedStudy('third')], { agreement: { studies: 2, lowest: rank(5, 'below'), highest: rank(38), differ: true } });
