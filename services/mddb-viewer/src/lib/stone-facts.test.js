import { describe, expect, test } from 'vitest';
import { stoneFactsOf, stoneHistory } from '../../test/stone-env';
import { amount } from '../../test/systems-env';
import { directionText, estimatesOf, factorRows, historyChanges, historyRows, measureNotes, measureRows, positionTexts, rayRows, skinText, stoneLines } from './stone-facts';

const facts = stoneFactsOf();
const density = (patch) => ({ density: { ...facts.density, ...patch } });

describe('a focus measured as a possible stone', () => {
  test('its size and density have their errors, and what is missing its reason', () => {
    const rows = Object.fromEntries(measureRows(facts).map(({ name, value, from }) => [name, [value, from]]));
    expect(rows['Largest diameter']).toEqual(['5.2 ± 1.4 mm', 'the size of a cell']);
    expect(rows.Sphericity).toEqual(['0.9', '1 is a ball']);
    expect(rows['Density of the core']).toEqual(['not measured', 'the focus has no core at this size']);
    const small = measureRows({ size: { ...facts.size, sphericity: null, sphericityReason: 'too few voxels', volumeMm3: null }, density: facts.density });
    expect(small.find(({ name }) => name === 'Sphericity')).toMatchObject({ value: 'not measured', from: 'too few voxels' });
    expect(small.find(({ name }) => name === 'Volume')).toMatchObject({ value: 'not measured', from: '' });
  });

  test('says what limits the density', () => {
    expect(measureNotes(facts)).toEqual(['The focus is small for the voxels of this scan, so its density reads lower than it is. From 8 mm on the mean is reliable here.']);
    expect(measureNotes(density({ bias: '', saturated: true, contrastLimits: true, contrastReason: 'the urine is dense' }))).toEqual([expect.stringContaining('at the end of the scale'), 'The urine is dense.']);
    expect(measureNotes(density({ bias: '', contrastLimits: true }))).toEqual(['Contrast medium limits what the density says.']);
  });

  test('its ways to the skin say what they pass, and why one is missing', () => {
    expect(rayRows(facts)[1]).toEqual({ id: 45, name: 'To the back at 45°', value: '38 ± 2 mm', bone: 'Crosses a rib or another bone', passes: 'the focus 2 mm, fat 20 mm, soft tissue 18 mm, bone 7 mm' });
    const rays = [{ angleDegrees: 30, distanceMm: null, reason: 'outside the field' }, { angleDegrees: 0, distanceMm: null, crossesBone: true, bone: 'new' }];
    expect(rayRows({ skinDistance: { rays } })).toEqual([{ id: 30, name: 'At 30°', value: 'not measured', bone: '', passes: 'outside the field' }, { id: 0, name: 'To the side', value: 'not measured', bone: 'Crosses bone', passes: '' }]);
    expect(directionText(90)).toBe('Straight to the back');
    expect(skinText(facts)).toBe('Mean distance from the skin to the focus 36 ± 1 mm; the three ways differ by 10 mm.');
    expect(skinText({ skinDistance: { reason: 'notAllRays' } })).toBe('No mean distance from the skin: not every way reaches the skin.');
    expect(skinText({ skinDistance: { reason: 'something else' } })).toBe('No mean distance from the skin: something else.');
  });

  test('its place names the third, the region and the way out, or why they are not known', () => {
    expect(positionTexts(facts)).toEqual(['Lower third of the left kidney. Within the measurement error it can lie in the lower or middle third.', 'It lies in the collecting system.', 'The way out of the calyx was not measured: the collecting system is not outlined.']);
    const collectingSystem = { toOutletMm: amount(20, 2), neckWidthMm: amount(4, 1), neckLengthMm: null, angleDegrees: amount(60, 5), neckReason: 'the neck is short' };
    expect(positionTexts({ side: 'right', position: { third: 'upper', region: 'parenchyma' }, collectingSystem })).toEqual([
      'Upper third of the right kidney.', 'It lies in the tissue of the kidney.', 'Way to the outlet of the kidney: 20 ± 2 mm.', 'Width of the neck of the calyx: 4 ± 1 mm.', 'Angle between the lower calyx and the pelvis of the kidney: 60 ± 5 degrees.', 'Not all of the way out was measured: the neck is short.',
    ]);
    expect(positionTexts({ position: { reason: 'cut off', region: 'undetermined', regionReason: 'no outline' }, collectingSystem: {} })).toEqual(['The third of the kidney is not known: cut off.', 'Whether it lies in the collecting system or in the tissue is not known: no outline.']);
    expect(positionTexts({ position: {}, collectingSystem: {} })).toEqual(['The third of the kidney is not known.', 'Whether it lies in the collecting system or in the tissue is not known.']);
  });

  test('stands beside the marks used in planning', () => {
    expect(factorRows(facts).map(({ cells, note }) => [...cells, note])).toEqual([
      ['Largest diameter', '5.2 ± 1.4 mm', '10 and 20 mm', 'below', ''], ['Mean density', '480 ± 20 HU', '1,000 HU', 'below', 'The focus is small for the voxels.'], ['Third of the kidney', 'lower', 'lower', 'the same, within the measurement error', ''],
    ]);
    expect(factorRows({ planningFactors: [{ name: 'new', value: null, relation: 'newer' }] })[0].cells).toEqual(['new', '–', '–', 'newer']);
  });
});

describe('published estimates', () => {
  const [first, plain, other, unmeasured] = estimatesOf(facts);
  test('give the rate of a study group with its interval, and each score that is possible', () => {
    expect(first).toMatchObject({ rate: '63.5 % (52.9 to 73 %)', score: 'Score 1', reason: '', about: 'Shock wave lithotripsy. Counted as success: stone free after a single session.' });
    expect(first.notes).toEqual(['61 of 96 patients with this score.', '95 % interval of a share.', 'Within the measurement errors the score can be 1, 63.5 % (52.9 to 73 %) or 2, 80 %.', 'The source states no limits of stone size.']);
    expect(first.inputs).toEqual(['Volume from the three diameters 42 ± 15 mm³, below 150 mm³', 'Distance to the skin: not measured', 'Outside the lower third: no, within the measurement error']);
    expect(first.group).toBe('Study group of 116 patients. Patients of one centre. Limits: stones from 5 mm up to 20 mm, ages from 18, a single stone.');
    expect(plain).toMatchObject({ rate: '41.3 %', notes: ['The checked source gives no interval.'], group: 'Study group of 133 patients. Patients treated at one centre.' });
  });
  test('say why one does not apply', () => {
    expect(other).toMatchObject({ rate: null, score: '', reason: 'Not applicable: largest diameter lies below 10 mm.', group: expect.stringContaining('ages up to 80') });
    expect(unmeasured).toMatchObject({ rate: null, reason: 'Not applicable: a measurement is missing.', inputs: ['newMeasure 2 ± 1, not below 1'] });
  });
});

describe('the dates of a focus', () => {
  test('and what changed between them', () => {
    expect(historyRows(stoneHistory).map(({ cells }) => cells.slice(0, 3))).toEqual([['2024-01-10', 'seen', '4 ± 1 mm'], ['2024-07-10', 'somethingNew', 'not measured'], ['2025-01-10', 'not seen', 'not measured'], ['2025-07-09', 'seen', '5.2 ± 1.4 mm']]);
    const [whole, ...steps] = historyChanges(stoneHistory);
    expect([whole.title, steps.length]).toEqual(['2024-01-10 to 2025-07-09, 180 days', 2]);
    expect(whole.rows.map(({ cells: [, , , change, perYear], isMuted, note }) => [change, perYear, isMuted, note])).toEqual([
      ['+1.2 ± 2 mm (+30 %), within the measurement error', '+2.4 mm (0 to +4)', true, ''], ['+30 ± 15 mm³ (+30 %)', '+60 mm³ (0 to +4)', false, ''], ['+80 ± 30 HU', '–', false, 'Not judged: the tube voltage differs.'],
    ]);
    expect(historyChanges({ intervals: [], overall: null })).toEqual([]);
  });

  test('all of it is text, the estimates only when asked for', () => {
    const lines = stoneLines(facts, stoneHistory, true).join('\n');
    for (const text of ['To the back at 45°: 38 ± 2 mm, through the focus 2 mm, fat 20 mm, soft tissue 18 mm, bone 7 mm. Crosses a rib or another bone.', 'Mean density against the mark used in planning: 480 ± 20 HU, mark 1,000 HU, below. The focus is small', 'Success in the study group: 63.5 % (52.9 to 73 %). Score 1.', 'doi:10.0000/made-up.2020', 'Not applicable: ', '2025-01-10: at its place not seen', 'mean density 400 ± 1 HU to 480 ± 1 HU, change +80 ± 30 HU, per year –. Not judged']) expect(lines).toContain(text);
    const short = stoneLines(stoneFactsOf({ skinDistance: { rays: [{ angleDegrees: 0, distanceMm: null }], reason: 'noTrunk' } }), undefined, false);
    expect(short.join('\n')).not.toMatch(/Success|doi:|per year/);
    expect(short).toContain('To the side: not measured.');
    expect(short.at(-1)).toBe(facts.statement);
  });
});

test('a change with an uneven error has its signs in the table and in the text', () => {
  const side = (value) => ({ value, uncertainty: { low: value - 5, high: value + 5 } });
  const step = { from: '2024-01-10', to: '2025-01-10', days: 366, changes: [{ measure: 'meanHu', unit: 'HU', before: side(400), after: side(468), change: 68, uncertainty: { low: -1013, high: 223 }, percent: 17, beyondMeasurementError: false, perYear: { perYear: 68, low: -1013, high: 223 } }] };
  const [{ rows: [{ cells }] }] = historyChanges({ intervals: [step], overall: null });
  expect(cells.slice(3)).toEqual([expect.stringMatching(/^\+68 HU \(-1,013 to \+223\)/), '+68 HU (-1,013 to +223)']);
  const text = stoneLines(facts, { ...stoneHistory, intervals: [step], overall: null }, false).join('\n');
  expect(text).toMatch(/change \+68 HU \(-1,013 to \+223\).*per year \+68 HU \(-1,013 to \+223\)/);
});
