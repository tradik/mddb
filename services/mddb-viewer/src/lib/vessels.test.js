import { describe, expect, test } from 'vitest';
import { amount, aortaOf, placeAt } from '../../test/systems-env';
import { plainVessels, vesselsAnswers, vesselsComparison, vesselsOf } from '../../test/vessels-env';
import { tubeMesh, vesselTubes } from './tube-mesh';
import { bloodRows, calciumPlaces, contrastTexts, coverageTexts, lookOf, pairRows, segmentTexts, segmentsOf, unresolvedPlaces, vesselChanges, vesselChart, vesselFacts, vesselName, vesselReview, vesselRows, vesselStationText } from './vessels';
import { vesselsMarks } from './vessels-marks';

const data = vesselsOf();
const VOLUME = { spacing: { slice: 1, row: 0.8, column: 0.8 } };

describe('the vessels in words', () => {
  test('have their names and the colour of their system', () => {
    expect(['renalArteryLeft', 'aorta', 'unnamed'].map(vesselName)).toEqual(['left renal artery', 'aorta', 'vessel without a name']);
    expect([lookOf('portal').name, lookOf('arterial', 'unnamed').name, lookOf('other').name]).toEqual(['Portal veins', 'Vessels without a name', 'Vessels without a name']);
  });

  test('a scan without contrast agent says plainly what cannot be followed', () => {
    expect(contrastTexts(plainVessels())).toEqual([expect.stringMatching(/^No contrast agent: branches cannot be followed\./), 'The blood is as dense as soft tissue.', 'No branch was followed.']);
    expect(coverageTexts(plainVessels())).toEqual([]);
    expect(contrastTexts(data)).toEqual(['The arteries are filled.', 'The branches were followed.']);
    expect(coverageTexts(data)).toEqual(['Arteries: Two segments were followed.', 'Portal veins: Not filled.']);
  });

  test('a place to look at gives its measurement, the limit and whether the error reaches it', () => {
    const [narrow, calcium, other] = data.placesToReview.map(vesselReview);
    expect(narrow).toMatchObject({ name: 'Narrow place', label: 'left renal artery, 12 mm from its beginning', isWithinError: false });
    expect(narrow.facts).toEqual(['The vessel changes here.', 'Narrowing of the diameter 55 ± 8 %, listed from 50 %', 'The vessel before and behind it measures 6 ± 0.8 mm', 'Clarity of the finding 0.50, no probability', 'Met: edge clear']);
    expect(calcium.facts.slice(1, 3)).toEqual(['Part of the wall with calcium 60 ± 12 %, listed from 50 %', 'The limit lies within the measurement error']);
    expect(other).toMatchObject({ name: 'New kind', facts: expect.arrayContaining(['New measure 2 ± 1 times, listed from 1 times']) });
    expect(vesselReview({ ...data.placesToReview[0], measurement: 'newMeasure', unit: '' }).facts[1]).toMatch(/^New measure 55 ± 8, listed from 50/);
  });

  test('parts that were not measured and calcium have a place', () => {
    expect(unresolvedPlaces(data)).toEqual([{ voxel: { slice: 48, row: 45, column: 80 }, text: 'Right renal artery, 12 mm: it touches a vein.' }]);
    expect(calciumPlaces(data).map(({ text }) => text)).toEqual(['Where branches leave the aorta: 12.3 mm³, up to 700 HU', 'Where no vessel is known to run: 4 mm³, up to 500 HU, can be something else and is not counted', 'Splenic artery: 4 mm³, up to 500 HU']);
  });

  test('the tables have every vessel, both sides and the blood', () => {
    const [aorta, renal] = vesselRows(data);
    expect(aorta.cells).toEqual(['Aorta', '32 ± 2 mm', 'not measured', 'not measured', '–', '–', '3 ± 1 mm³']);
    expect(renal.cells).toEqual(['Left renal artery', '32 ± 2 mm', '6 ± 0.8 mm', '5.6 ± 0.8 mm', '4 ± 0.8 mm, 30 ± 12 % narrower', '7 ± 0.8 mm, 1.2 ± 0.2 times', '3 ± 1 mm³']);
    expect(pairRows(data).map(({ cells: [name, , , difference] }) => [name, difference])).toEqual([['Renal arteries', '-3 ± 1 mm (-33 %)'], ['Gonadal vein', '0 ± 1 mm, within the measurement error']]);
    expect(bloodRows(data).find(({ name }) => name.startsWith('Vena cava'))).toMatchObject({ name: 'Vena cava, narrowest to widest, approximate', value: '17 ± 2 mm to 19 ± 2 mm' });
    expect(bloodRows(vesselsOf({ venaCava: { stations: [{ equivalentMm: amount(19, 2) }] } })).map(({ name }) => name)).toContain('Vena cava, narrowest to widest');
    expect(bloodRows(plainVessels()).filter(({ value }) => value === 'not measured')).toHaveLength(2);
    expect(vesselFacts(data)).toEqual(expect.arrayContaining(['Renal arteries: left 6 ± 1 mm, right 9 ± 1 mm, difference -3 ± 1 mm (-33 %).', 'Small vessels are not followed.', 'Two arteries reach the left kidney.']));
  });

  test('a segment has its chart, its stations and its end', () => {
    const [, renal] = segmentsOf(data);
    expect(segmentsOf(data).map(({ id, title }) => [id, title])).toEqual([['arterial 0', 'Aorta'], ['arterial 1', 'Left renal artery']]);
    const { lines: [{ points }], limits } = vesselChart(data, renal);
    expect(points.map(({ isClear }) => isClear)).toEqual([true, true, true, true, false]);
    expect(limits).toEqual([{ start: 0, end: 25.6, y: 4 }]);
    expect(vesselStationText(renal.stations[4])).toBe('26 mm from its beginning: 6 ± 0.8 mm, new reason, below what this scan can measure');
    expect(vesselStationText({ ...renal.stations[1], disturbed: 'metal' })).toBe('6 mm from its beginning: 6 ± 0.8 mm, metal close by');
    expect(segmentTexts(renal)).toEqual(['It is taken for the renalArteryLeft.', '12 mm before it hold no contrast agent; they are drawn with gaps.', 'End: It gets thinner than the scan shows.']);
    expect(segmentTexts({ basis: 'Known.', end: 'newEnd' })).toEqual(['Known.', 'End: new end']);
    expect(segmentTexts({ basis: 'Known.' })).toEqual(['Known.']);
  });

  test('changes leave out vessels without one, and a vessel on one date is no change', () => {
    const { vessels, calcium: [calcium], texts } = vesselChanges(vesselsComparison());
    expect(vessels).toEqual([{ name: 'Left renal artery', rows: [expect.objectContaining({ isMuted: true, note: '' }), expect.objectContaining({ isMuted: false, note: 'Not judged: the edge is unclear.' })] }]);
    expect(vessels[0].rows[0].cells).toEqual(['Usual diameter', '5 ± 1 mm', '6 ± 1 mm', '+1 ± 1.4 mm (+20 %), within the measurement error', '–']);
    expect(calcium).toMatchObject({ isMarked: true, cells: ['Calcium', '10 ± 1 mm³', '14 ± 1 mm³', '+4 ± 1.4 mm³ (+20 %)', '+8 mm³ (+5 to +11)'] });
    expect(texts).toEqual(['Followed on the earlier date only: right renal artery.', 'Followed on the later date only: splenic artery.', 'A vessel followed on one date only may be due to the contrast agent of that scan.', 'The scans differ.']);
    expect(vesselChanges(vesselsComparison({ phase: 'none', onlyBefore: [], onlyAfter: [], warnings: [] })).texts).toEqual(['Neither scan holds contrast agent, so only calcium is compared.']);
  });
});

describe('the vessels on an image', () => {
  test('are a ring where they run through it, and a line where they run along it', () => {
    const axial = vesselsMarks(data, VOLUME, 'axial', 48);
    expect(axial.map(({ id, points }) => [id, points.length])).toEqual([['arterial 0 2', 25], ...[0, 1, 2, 3].map((at) => [`arterial 1 ${at}`, 2])]);
    expect(axial[0].points[0]).toEqual({ slice: 48, row: 56.25, column: 100 });
    expect(axial.at(-1).isClear).toBe(false);
    expect(vesselsMarks(data, VOLUME, 'axial', 5)).toEqual([]);
    expect(vesselsMarks(data, VOLUME, 'sagittal', 101).filter(({ id }) => id.startsWith('arterial 0')).map(({ points }) => points.length)).toEqual([2, 2, 2, 2, 2]);
    const still = { stations: [data.systems[0].segments[0].stations[0], data.systems[0].segments[0].stations[0]], id: 9, name: 'aorta' };
    expect(vesselsMarks({ systems: [{ system: 'arterial', segments: [still] }] }, VOLUME, 'axial', 70)).toEqual([]);
    const slanted = { id: 3, name: 'aorta', stations: [{ centre: placeAt(20, 45, 100), radiusMm: 4 }, { centre: placeAt(20, 45, 120), radiusMm: 4 }] };
    expect(vesselsMarks({ systems: [{ system: 'arterial', segments: [slanted] }] }, VOLUME, 'axial', 60)).toEqual([]);
  });
});

describe('the vessels in 3D', () => {
  test('a tube has rings of its radius around the line', () => {
    const { positions, normals, indices, bounds } = tubeMesh([{ mm: [0, 0, 0], radiusMm: 5 }, { mm: [0, 0, 20], radiusMm: 5 }, { mm: [20, 0, 40], radiusMm: 5 }]);
    expect([positions.length, normals.length, indices.length]).toEqual([14 * 3 * 3, 14 * 3 * 3, 14 * 2 * 6]);
    expect(Math.hypot(...positions.slice(0, 3))).toBeCloseTo(0.005, 6);
    expect([bounds.min[2], bounds.max[0]]).toEqual([-0.005, 0.025]);
    // One that starts out straight up needs another direction to begin with than one to the side.
    expect(Math.hypot(...tubeMesh([{ mm: [0, 0, 0], radiusMm: 1 }, { mm: [9, 0, 0], radiusMm: 1 }]).normals.slice(0, 3))).toBeCloseTo(1, 6);
  });

  test('every system has a colour, and a stretch without contrast agent is broken into pieces', () => {
    const [arteries] = vesselTubes(data);
    const [, renal] = data.systems[0].segments;
    const without = vesselTubes({ ...data, systems: [{ system: 'arterial', segments: [data.systems[0].segments[0], { ...renal, gapMm: 0 }] }] })[0];
    expect(arteries.name).toBe('Arteries');
    expect(arteries.mesh.positions.length).toBeGreaterThan(without.mesh.positions.length);
    expect(vesselTubes({ treeAvailable: true, systems: [{ system: 'venous', segments: [{ ...renal, stations: [], name: 'renalVeinLeft' }] }] })).toEqual([]);
  });

  test('without contrast agent the iliac arteries show as far as the aorta was measured', async () => {
    const { aorta } = await vesselsAnswers().getDicomAorta();
    expect(vesselTubes(plainVessels(), aorta).map(({ name, mesh }) => [name, mesh.positions.length])).toEqual([['Arteries', 14 * 3 * 4]]);
    expect(vesselTubes(plainVessels(), aortaOf({ bifurcation: null }))).toEqual([]);
    expect(vesselTubes(plainVessels())).toEqual([]);
  });
});
