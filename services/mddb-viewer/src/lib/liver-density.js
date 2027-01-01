/**
 * The density of the liver, measured by the server on its outline and beside
 * the spleen of the same scan. A low value is a suggestion to look at, which
 * the clinician confirms or rejects.
 */
import { formatValue } from '@panel/lib/dicom-format';
import { changeText, differenceWithError, measured, withError } from './measurement-error';
import { slug } from './slug';

const NOT_KNOWN = '–';
const LIVER = 'liver';

const rounded = (value, scale = 10) => Math.round(value * scale) / scale;
const huText = (value, uncertainty) => measured(value, 'HU', uncertainty);
const differenceText = (value, uncertainty) => changeText(value, 'HU', { uncertainty });
/** Liver minus spleen on one date, which is no change over time. */
const signedText = (value, uncertainty) => (value === undefined ? NOT_KNOWN : differenceWithError(rounded(value), 'HU', uncertainty));
const ratioText = (value, uncertainty) => (value === undefined ? NOT_KNOWN : withError(formatValue(rounded(value, 100)), '', uncertainty));

export const isLiver = (label) => label.toLowerCase() === LIVER;
/** Whether something listed is the suggestion about the density of the liver; it has no place in the images. */
export const isLowDensity = ({ kind }) => kind === 'density';
export const LOW_DENSITY = 'Low liver density';
/** Said beside every suggestion. */
export const DENSITY_CAVEAT = 'Fat lowers the density of a liver, and so do other conditions. Iron, some medicines and contrast medium raise it.';

/** The parts of a liver, by the sides of the patient. */
const PARTS = { upperRight: 'upper right part', upperLeft: 'upper left part', lowerRight: 'lower right part', lowerLeft: 'lower left part' };
/** A reason of the server, such as "the mean is low", as a sentence. */
const sentence = (text) => `${text.charAt(0).toUpperCase()}${text.slice(1)}.`;
const partText = (name) => PARTS[name] ?? name;

/**
 * What one result of the review says about the density of the liver, or null.
 * Each of `suggestions` is for the whole liver or one part, and has what an
 * area has but a place, so that a decision about it is stored like any other.
 * `parts` are given only when they differ by as much as one is listed for, and
 * `limit` is why the values are not judged, or null.
 */
export function densityOf({ series, mask, answer }) {
  const measured = answer?.liverDensity;
  if (!measured) return null;
  const { meanHu, medianHu, spleen, liverMinusSpleenHu, liverToSpleenRatio, uncertainty = {}, parts, partSpreadHu, suggestions, contrastLimitsDensity, contrastReason = '', dates, changes, rules } = measured;
  return {
    series, uncertainty, references: (answer.references ?? []).filter(({ measurement: { name } }) => name !== 'volumeMl'), liver: { meanHu, medianHu, uncertainty }, spleen, difference: liverMinusSpleenHu, ratio: liverToSpleenRatio, dates, changes,
    parts: partSpreadHu >= rules.liverMinPartDifferenceHu ? parts : [],
    limit: contrastLimitsDensity ? contrastReason : null,
    suggestions: suggestions.map(({ part, reasons }) => ({
      kind: 'density', id: `${mask.key} density ${part ?? ''}`, label: [mask.label, part && partText(part)].filter(Boolean).join(', '), reasons: reasons.map(sentence),
      seriesKey: series.key, date: series.studyDate, findingKey: `${series.key}/findings/${['density-liver', part && slug(partText(part))].filter(Boolean).join('-')}`,
    })),
  };
}

export const densitiesOf = (results) => results.map(densityOf).filter(Boolean);

/** The values side by side: `{ name, mean, median }`. */
export function densityRows({ liver, spleen }) {
  return [['Liver', liver], ['Spleen', spleen]].filter(([, values]) => values).map(([name, { meanHu, medianHu, uncertainty = {} }]) => ({ name, mean: huText(meanHu, uncertainty.meanHu), median: huText(medianHu) }));
}

/** The liver beside the spleen in one sentence. */
export function besideSpleen({ spleen, difference, ratio, uncertainty }) {
  return spleen ? `Liver minus spleen: ${signedText(difference, uncertainty.liverMinusSpleenHu)}, liver to spleen ratio ${ratioText(ratio, uncertainty.liverToSpleenRatio)}.` : 'The spleen is not measured on this date, so the liver is not compared with it.';
}

/** The sentence for a scan in which nothing is suggested because contrast medium was used or may have been. */
export function limitText(limit) {
  const why = limit && `: ${limit}`;
  return `Nothing is suggested about the density of the liver in this scan${why}.`;
}

/** The parts of an uneven liver: `{ name, median, difference }`, the difference from the whole liver. */
export const partRows = ({ parts, liver }) => parts.map(({ name, medianHu }) => ({ name: partText(name), median: huText(medianHu), difference: signedText(medianHu - liver.medianHu) }));

/** One row per date, each with the change since the one before and what limits it. */
export function dateRows({ dates, changes }) {
  return dates.map(({ studyDate, meanHu, spleen, liverMinusSpleenHu, kvp, uncertainty = {} }, at) => {
    const change = changes[at - 1];
    const errors = change?.uncertainty ?? {};
    return {
      date: studyDate, liver: huText(meanHu, uncertainty.meanHu), change: differenceText(change?.meanDifferenceHu, errors.meanDifferenceHu), spleen: huText(spleen?.meanHu, spleen?.uncertainty?.meanHu),
      difference: signedText(liverMinusSpleenHu, uncertainty.liverMinusSpleenHu), differenceChange: differenceText(change?.liverMinusSpleenDifferenceHu, errors.liverMinusSpleenDifferenceHu),
      voltage: kvp === undefined ? NOT_KNOWN : `${kvp} kV`, note: change?.limits.join(' ') ?? '',
    };
  });
}
