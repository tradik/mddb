// The words and numbers of the appendix and of the attachments of tendons, and the lines on the images.
import { describe, expect, test } from 'vitest';
import { appendixComparison, appendixOf, enthesesOf, noAppendix, noEntheses } from '../../test/appendix-tendon-env';
import { placeAt } from '../../test/systems-env';
import { appendixChanges, appendixPlaces, appendixReview, appendixRows, appendixTexts, crossSectionText, diameterPoints } from './appendix';
import { appendixMarks, enthesesMarks } from './appendix-tendon-marks';
import { enthesesFacts, enthesisReview, focusRows, muscleRows, muscleTexts } from './entheses';

const volume = { spacing: { slice: 1, row: 0.8, column: 0.8 } };

describe('the appendix', () => {
  test('names what the server adds later by its own word', () => {
    expect(appendixReview(appendixOf().placesToReview[1])).toEqual({ name: 'newKind', label: 'appendix', isWithinError: false, slug: 'newKind', facts: ['Clarity of the finding 0.30, no probability'] });
    expect(crossSectionText(appendixOf().centreline[4])).toBe('16 mm from the caecum: 8 ± 0.8 mm, holds newContent');
    expect(appendixChanges(appendixComparison({ status: 'newStatus' })).statement).toBe('newStatus');
    expect(appendixTexts(appendixOf({ position: { name: 'newPlace' } }))).toContain('It runs newPlace.');
  });

  test('says why something was not measured', () => {
    const { fat, wall } = appendixOf();
    const valuesOf = (patch) => Object.fromEntries(appendixRows(appendixOf(patch)).map(({ name, value }) => [name, value]));
    expect(valuesOf({ fat: { ...fat, aroundHu: null, differenceHu: null, raised: null, reason: 'too little fat' }, wall: { ...wall, reason: 'newReason' }, largestDiameterMm: null })).toMatchObject({
      'Fat around it less fat elsewhere': 'not measured, too little fat', 'Fat around it': 'not measured', 'Thickness of the wall': 'not measured, newReason', 'Largest outer diameter': 'not measured',
    });
    const texts = appendixTexts(appendixOf({ position: { name: null, reason: 'it is not certain' }, content: { gasShare: 0, fluidShare: 0, denseShare: 0, softTissueOrCollapsedShare: 0 } }));
    expect(texts[0]).toBe('Its position is not given: it is not certain.');
    expect(texts.join(' ')).not.toMatch(/Along its length/);
  });

  test('without a tube has no numbers and no places', () => {
    expect([appendixRows(noAppendix()), appendixTexts(noAppendix()), appendixPlaces(noAppendix()), diameterPoints(noAppendix())]).toEqual([[], [], [], []]);
  });

  test('leaves out cross-sections without a diameter and marks what follows them', () => {
    expect(diameterPoints(appendixOf()).map(({ index, isClear }) => [index, isClear])).toEqual([[0, true], [1, true], [3, false], [4, true]]);
  });

  test('is drawn along an image and dashed where its diameter was not measured', () => {
    const lines = appendixMarks(appendixOf(), volume, 'axial', 40);
    expect(lines.map(({ isClear }) => isClear)).toEqual([true, false, false, true]);
    expect(lines[0].color).toBeUndefined();
    expect(appendixMarks(appendixOf(), volume, 'axial', 60)).toEqual([]);
  });
});

describe('the attachments of tendons', () => {
  test('name what the server adds later by its own word', () => {
    expect(enthesisReview({ kind: 'newKind', site: 'newSite', side: 'middle', measurements: {}, reasons: [], confidence: 0.2 })).toMatchObject({ name: 'newKind', label: 'newSite', slug: 'newKind middle newSite' });
    expect(focusRows(enthesesOf())[2].cells.slice(0, 2)).toEqual(['3, right newSite', 'newkind']);
  });

  test('say what differs between the sides and what does not', () => {
    const [area, density] = muscleRows(enthesesOf());
    expect([area.isMuted, area.cells[3]]).toEqual([false, '1 ± 0.7 cm² (+12.5 %)']);
    expect(density.isMuted).toBe(true);
    expect(density.cells[3]).toMatch(/within the measurement error$/);
    expect(muscleRows(noEntheses())[0].cells).toEqual(['Cross-section', '–', '–', '–']);
    expect(muscleTexts(noEntheses())).toEqual(['The right muscle was not measured: the scan does not show the level.', 'The left muscle was not measured: the scan does not show the level.']);
  });

  test('as sentences name what was left out', () => {
    const facts = enthesesFacts(enthesesOf());
    expect(facts).toContain('Something counts as dense here from 180 HU.');
    expect(facts).toContain('Left out as contents of the bowel, because gas lies beside them: 2.');
    expect(facts).toContain('Right iliac crest: not assessed, it lies outside the scan.');
    expect(facts.some((fact) => fact.startsWith('Left greater trochanter:'))).toBe(false);
  });

  test('are drawn as a ring around each focus near an image', () => {
    const foci = enthesesOf({}).foci;
    expect(enthesesMarks({ foci }, volume, 'axial', 22).map(({ id }) => id)).toEqual([0, 1]);
    expect(enthesesMarks({ foci: [{ ...foci[2], centre: placeAt(22, 40, 60) }] }, volume, 'axial', 22)[0].color).toBeUndefined();
  });

});
