/** The measured aorta as numbers, sentences and the points of its chart. */
import { formatValue } from '@panel/lib/dicom-format';
import { changeRange, changeText, measured, rounded, withError } from './measurement-error';
import { zoneName } from './system-reviews';
import { measurementText } from './systems';

const known = (value) => value ?? undefined;
const ratio = (value, uncertainty) => withError(formatValue(Number(value.toFixed(2))), '', uncertainty);
const isThoracic = (zone) => zone === 'thoracic' || zone === 'ascendingOrArch';

/** "thoracic part, at T10", for a cross-section. */
export const stationPlace = ({ zone, level }) => [zoneName(zone), level && `at ${level}`].filter(Boolean).join(', ') || 'part not known';

/** Where the vessel divides into the iliac arteries, and how that is known. */
function divisionText(bifurcation) {
  if (!bifurcation) return 'not in the scan';
  return `${bifurcation.certain ? 'seen' : 'estimated from the diameter'}, ${formatValue(Math.round(bifurcation.distanceMm))} mm along the vessel`;
}

/** The vessel as a whole: `[name, value]`. */
export function aortaSummary({ summary, calcium, stations, bifurcation, contrast }) {
  const widest = stations[summary.maxStation];
  return [
    ['Largest diameter', summary.maxMm > 0 ? `${measured(summary.maxMm, 'mm', summary.maxUncertainty)}, ${stationPlace(widest)}` : 'no clear edge to measure it at'],
    ...summary.zones.map(({ zone, maxMm, uncertainty }) => [`Largest, ${zoneName(zone) || 'part not known'}`, measured(maxMm, 'mm', uncertainty)]),
    ['Against the vessel beside it', summary.maxWideningRatio === null ? 'not compared' : `up to ${ratio(summary.maxWideningRatio, summary.maxWideningUncertainty)} times as wide`],
    ['Length in the scan', `${measured(summary.lengthMm, 'mm', summary.lengthUncertainty)}, ${measured(summary.clearMm, 'mm')} with a clear edge`],
    ['Tortuosity', summary.tortuosity > 0 ? `${ratio(summary.tortuosity, summary.tortuosityUncertainty)} (length by straight distance)` : 'not measured in the arch'],
    ['Calcium in the wall', `${measured(calcium.volumeMm3, 'mm³', calcium.volumeUncertainty)}, from ${formatValue(Math.round(calcium.thresholdHu))} HU`],
    ['Calcium score', calcium.score === null ? `none: ${calcium.noScoreReason}` : measured(calcium.score, '', known(calcium.scoreUncertainty))],
    ['Division into the iliac arteries', divisionText(bifurcation)],
    ['Contrast medium', contrast ? 'yes' : 'no, so only the outer wall shows'],
  ];
}

export const ZONE_NOTE = 'The parts of the vessel are estimated, because no named vertebrae show where they begin.';

/** What a chart of the diameter shows: `{ points, bands, limits }` along the vessel in millimetres. */
export function diameterChart({ stations, options }) {
  const points = stations.map(({ index, distanceMm, maxMm, diameterUncertainty: { plusMinus }, boundaryClear }) => ({ index, x: distanceMm, y: maxMm, low: maxMm - plusMinus, high: maxMm + plusMinus, isClear: boundaryClear }));
  const bands = [];
  for (const { distanceMm, zone } of stations) {
    const last = bands.at(-1);
    if (last?.zone === zone) last.end = distanceMm;
    else {
      if (last) last.end = distanceMm;
      bands.push({ zone, name: zoneName(zone) || 'part not known', start: distanceMm, end: distanceMm });
    }
  }
  return { points, bands, limits: bands.map(({ zone, start, end }) => ({ start, end, y: isThoracic(zone) ? options.maxThoracicMm : options.maxAbdominalMm })) };
}

const between = (a, b) => Math.hypot(...a.map((mm, axis) => mm - b[axis]));

/** The station whose centre lies nearest to a place in voxels, `spacing` being the size of one. */
export function nearestStation(stations, voxel, spacing) {
  const mm = (place) => ['slice', 'row', 'column'].map((axis) => place[axis] * (spacing?.[axis] ?? 1));
  const at = mm(voxel);
  return stations.reduce((best, station) => (between(mm(station.centre.voxel), at) < between(mm(best.centre.voxel), at) ? station : best));
}

/** How much of the edge shows, and how far the outline may reach where that is known. */
function edgeText(clearShare, upperLimitMm) {
  const reach = upperLimitMm === null ? '' : ` and may reach ${measured(upperLimitMm, 'mm')}`;
  return `The edge shows on ${Math.round(clearShare * 100)} % of the wall only, so the outline is an estimate${reach}`;
}

/** What is measured in one cross-section, as sentences. */
export function stationFacts({ maxMm, minMm, equivalentMm, areaMm2, diameterUncertainty, areaUncertainty, boundaryClear, clearShare, upperLimitMm, calciumMm3, calciumUncertainty, calciumHidden, metal }) {
  return [
    `Diameter ${formatValue(rounded(minMm))} to ${measured(maxMm, 'mm', diameterUncertainty)}, as a circle ${measured(equivalentMm, 'mm', diameterUncertainty)}`,
    `Area ${measured(areaMm2, 'mm²', areaUncertainty)}, calcium ${measured(calciumMm3, 'mm³', calciumUncertainty)}`,
    ...(boundaryClear ? [] : [edgeText(clearShare, upperLimitMm)]),
    ...(calciumHidden > 0.1 ? [`Calcium is not counted on ${Math.round(calciumHidden * 100)} % of the wall, where bone or another vessel touches it`] : []),
    ...(metal ? ['There is metal close by'] : []),
  ];
}

function rateText(perYear, unit) {
  if (!perYear) return '–';
  const change = changeText(perYear.value, `${unit} a year`, { uncertainty: perYear });
  return `${change}, ${changeRange(perYear)}`;
}
const changeRow = (place) => ({ measurement, unit, before, after, change, uncertainty, changePercent, beyondMeasurementError, perYear, marked }) => ({
  place, isCalcium: measurement === 'calciumMm3', name: measurementText(measurement), before: formatValue(before), after: formatValue(after), isMarked: marked, isWithin: !beyondMeasurementError,
  change: changeText(change, unit, { uncertainty, percent: changePercent }), perYear: rateText(perYear, unit),
});

/** The largest diameter and the calcium of the part both dates show, then every segment, marked ones first and diameters before calcium. */
export function aortaChanges({ maximum, calcium, segments }) {
  return {
    whole: [...maximum, ...(calcium ? [calcium] : [])].map(changeRow('Whole part both show')),
    segments: segments.flatMap(({ zone, level, stationsAfter, centreAfter, changes }) => changes.map((change) => ({ ...changeRow(stationPlace({ zone, level }))(change), id: `${stationsAfter[0]} ${change.measurement}`, centreAfter })))
      .toSorted((a, b) => b.isMarked - a.isMarked || a.isCalcium - b.isCalcium),
  };
}

const MATCHED = { bifurcation: 'the division into the iliac arteries', vertebrae: 'the vertebrae beside it', shape: 'its diameters only' };
export const aortaMatchText = ({ matchedBy, shiftUncertainty }) => `Places along the vessel were matched by ${MATCHED[matchedBy] ?? matchedBy}, to about ${formatValue(rounded(shiftUncertainty.plusMinus))} mm.`;

export const aortaFacts = (aorta) => [...aortaSummary(aorta).map(([name, value]) => `${name}: ${value}.`), ...(aorta.zonesCertain ? [] : [ZONE_NOTE]), ...aorta.warnings];
