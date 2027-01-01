/**
 * Plain wording for the imaging page. It describes measurements and technical
 * properties; what they mean is left to the person reading them.
 */
import { firstMeta } from './image-meta';

/** The value ranges the server uses by default, named by their bounds. */
export const HU_RANGES = [
  [-1024, -900], [-900, -500], [-500, -150], [-150, -20], [-20, 100], [100, 300], [300, 3071],
].map(([min, max]) => ({ min, max, label: rangeLabel(min, max) }));

/** Common display windows for calibrated values. */
export const WINDOW_PRESETS = [
  { label: 'Soft tissue 40/400', center: 40, width: 400 },
  { label: 'Lung -600/1500', center: -600, width: 1500 },
  { label: 'Bone 400/1800', center: 400, width: 1800 },
  { label: 'Brain 40/80', center: 40, width: 80 },
];

const GEOMETRY_LABELS = {
  sliceGap: 'slices missing',
  irregularSpacing: 'uneven slice spacing',
  duplicatePosition: 'more than one slice at the same position',
};

const BURNED_IN_LABELS = {
  yes: 'Burned-in text: yes',
  no: 'Burned-in text: no',
};

export function rangeLabel(min, max) {
  return `${min}..${max}`;
}

const numberFormat = (options) => new Intl.NumberFormat('en-US', options);
const valueFormat = numberFormat({ maximumSignificantDigits: 5 });
const signedFormat = numberFormat({ maximumSignificantDigits: 5, signDisplay: 'exceptZero' });
const percentFormat = numberFormat({ maximumFractionDigits: 1, signDisplay: 'exceptZero' });
const countFormat = numberFormat();

const present = (format, suffix = '') => (value) => (value === undefined || value === null ? '—' : format.format(value) + suffix);

/** Numbers for display; a value the server left out is a dash. */
export const formatValue = present(valueFormat);
export const formatDifference = present(signedFormat);
export const formatPercent = present(percentFormat, ' %');
export const formatCount = present(countFormat);

/** Burned-in text as the source states it. */
export function burnedInLabel(state) {
  return BURNED_IN_LABELS[state] ?? 'Burned-in text: not stated';
}

/** The geometry codes of a series in words; an unknown code stays as it is. */
export function geometryLabel(codes) {
  return codes.map((code) => GEOMETRY_LABELS[code] ?? code).join(', ');
}

/** One line naming a series: date, modality, body part, slices, kernel. */
export function seriesLabel({ studyDate, modality, bodyPart, sliceCount, kernel }) {
  const slices = `${sliceCount} ${sliceCount === 1 ? 'image' : 'slices'}`;
  return [studyDate, modality, bodyPart, slices, kernel && `kernel ${kernel}`].filter(Boolean).join(' · ');
}

/** What tells a series from the others of its study: its description, or its properties. */
export function seriesName({ description, modality, bodyPart, sliceCount, kernel }) {
  return description || seriesLabel({ modality, bodyPart, sliceCount, kernel });
}

/** The technical properties and states of a series, one short text each. */
export function seriesFacts(series) {
  return [
    series.sliceThickness !== undefined && `Slice thickness ${formatValue(series.sliceThickness)} mm`,
    series.pixelSpacing && `Pixel spacing ${series.pixelSpacing.map(formatValue).join(' × ')} mm`,
    series.coverageMm !== undefined && `Scanned length ${formatValue(series.coverageMm)} mm`,
    series.kvp !== undefined && `Tube voltage ${formatValue(series.kvp)} kV`,
    `Contrast agent: ${series.contrast === 'unknown' ? 'not stated' : series.contrast}`,
    series.calibrated ? 'Values in HU' : 'Values not calibrated',
    burnedInLabel(series.burnedIn),
    series.geometryIssues.length > 0 && `Geometry: ${geometryLabel(series.geometryIssues)}`,
    series.importState === 'complete' ? 'Import complete' : 'Import not finished',
    series.hasPixels ? 'Images stored' : 'No images stored',
  ].filter(Boolean);
}

/** Whether images and measurements of a series can be requested. */
export function isUsable(series) {
  return series.hasPixels && series.importState === 'complete';
}

/** Why a series cannot be opened, as far as the server has stored it. */
export function unusableReason(series) {
  return series.importState === 'complete' ? 'No images stored' : 'Import not finished';
}

/** The series of a study that shows most: the usable one with the most slices, or undefined. */
export function mainSeries(seriesList) {
  return seriesList.filter(isUsable).reduce((best, series) => (best?.sliceCount >= series.sliceCount ? best : series), undefined);
}

/** Whether a 3D surface of a series can be requested. */
export function isSolid(series) {
  return isUsable(series) && series.calibrated && series.sliceCount > 1;
}

/** Whether a region can be grown in a series: a usable CT with HU values. */
export function canSegment(series) {
  return isUsable(series) && series.calibrated && series.modality === 'CT';
}

/** Every series of a timeline with the date of its study, oldest first. */
export function allSeries(studies) {
  return studies.flatMap((study) => study.series.map((series) => ({ ...series, studyDate: study.studyDate })));
}

/** Alternative text of a drawn picture at `index` of `count`; `outline` is the label of the mask drawn on it. */
export function pictureAlt(planeLabel, { index, center, width, outline }, count) {
  const mask = outline ? `, outline of the mask "${outline}"` : '';
  return `${planeLabel} image ${index + 1} of ${count}, window ${center}/${width}${mask}`;
}

/** The order of two different texts by character code, the same in every language of the browser. */
export const byCharacterCode = (a, b) => (a < b ? -1 : 1);

/** The distinct subjects, body parts and modalities of study documents. */
export function studyChoices(documents) {
  const distinct = (name) => [...new Set(documents.map(({ meta }) => firstMeta(meta, name)).filter(Boolean))].sort(byCharacterCode);
  return { subjects: distinct('subjectId'), bodyParts: distinct('bodyPart'), modalities: distinct('modality') };
}
