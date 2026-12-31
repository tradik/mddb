// @vitest-environment jsdom
// The abdominal wall and the bowel: what is listed, what is drawn, and what the page never leaves out.
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { openStation, patient, press, settle, stubStation } from '../../test/station-env';
import { errorOf, reportOf } from '../../test/report-env';
import { bowelComparison, bowelOf, wallBowelAnswers, wallBowelMasks, wallComparison, wallOf } from '../../test/wall-bowel-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const panel = () => within(screen.getByRole('region', { name: 'Spine, aorta and body' }));
const dock = (name) => within(screen.getByRole('region', { name: `${name}, measurements` }));
const measure = async (name) => {
  await press(new RegExp(`${name}$`), panel());
  await settle(12);
};
const open = (patch, options = {}) => openStation({ answers: wallBowelAnswers(patch), ...options });
const marks = (name) => [...document.querySelectorAll(`[data-system="${name}"]`)];
const axial = () => screen.getByRole('application', { name: '2025-07-09, axial, image' }).closest('section').textContent;
const stored = () => {
  const timeline = patient();
  timeline.studies[1].series[0].masks.push(...wallBowelMasks(2));
  return timeline;
};

describe('the abdominal wall', () => {
  test('its places say what was measured, how clear they are and that this is no probability', async () => {
    const { client } = await open();
    await measure('Examine the abdominal wall');
    expect(client.getDicomWall).toHaveBeenCalledWith({ collection: 'scans', key: 'dicom/s2/a', storeMasks: undefined }, expect.anything());
    const view = dock('Abdominal wall');
    expect(view.getByText('Width of the opening 18 ± 3 mm')).toBeTruthy();
    expect(view.getByText('Area of the opening 2.5 cm²')).toBeTruthy();
    expect(view.getByText('Holds fat 80 %, soft tissue 20 %, told by density')).toBeTruthy();
    expect(view.getByText('Clarity of the finding 0.86, no probability')).toBeTruthy();
    expect(view.getByText('Not met: gas beyond layer')).toBeTruthy();
    await press(/^1\. Possible opening in the abdominal wall, midline at the umbilicus, L3/, view);
    expect(axial()).toContain('41/80');
    await press('Confirm', dock('Abdominal wall'));
    expect(client.addDocument.mock.calls[0][0].key).toBe('dicom/s2/a/findings/wall-possiblewalldefect-midlineatumbilicus-l3-40-20-100');
  });

  test('what was not looked at and the limits stand there without any place, and unclear places are information', async () => {
    await open({ getDicomWall: async () => ({ wall: wallOf({ placesToReview: [] }) }) });
    await measure('Examine the abdominal wall');
    const view = dock('Abdominal wall');
    expect(view.getByText('No place is suggested. That does not mean that nothing is there.')).toBeTruthy();
    expect(view.getByText('82 % of the front and the sides of the abdominal wall was looked at.')).toBeTruthy();
    expect(view.getByText('Not looked at from 2:00 to 3:15 on a clock seen from the feet, over 30 mm of height: the arm lies beside it.')).toBeTruthy();
    expect(view.getByText('Contents with gas reach the skin through the wall at 1 place, as at a stoma.')).toBeTruthy();
    expect(view.getByText('A place that closes when lying down does not show.')).toBeTruthy();
    expect(view.getByText('Opening of the diaphragm for the oesophagus could not be assessed: the lower chest is not in the scan.')).toBeTruthy();
    expect(view.getByText('For information. These are no suggestions.')).toBeTruthy();
    await press(/^L1, 11:30 on a clock/, view);
    expect(axial()).toContain('61/80');
  });

  test('the chart explains the reference where the server has one', async () => {
    await open({ getDicomWall: async () => ({ wall: wallOf({ options: { midlineReferenceMm: 20 } }) }) });
    await measure('Examine the abdominal wall');
    expect(dock('Abdominal wall').getByText(/ Yellow: the reference\.$/)).toBeTruthy();
    expect(dock('Abdominal wall').getByText(/^20 mm is how the guideline of the European Hernia Society/)).toBeTruthy();
  });

  test('without an unclear place there is no list of them', async () => {
    await open({ getDicomWall: async () => ({ wall: wallOf({ unclearPlaces: [] }) }) });
    await measure('Examine the abdominal wall');
    expect(dock('Abdominal wall').queryByText('For information. These are no suggestions.')).toBeNull();
  });

  test('the layer is drawn solid where it shows, and the chart moves the images to a height', async () => {
    await open();
    expect(marks('wall')).toHaveLength(0);
    await measure('Examine the abdominal wall');
    expect(marks('wall')).toHaveLength(3);
    expect(document.querySelectorAll('[data-system="wall"] [stroke-dasharray]').length).toBeGreaterThan(0);
    const slider = dock('Abdominal wall').getByRole('slider');
    await act(async () => fireEvent.change(slider, { target: { value: '0' } }));
    await settle();
    expect(axial()).toContain('71/80');
    expect(marks('wall').some((group) => group.querySelector('g:not([stroke-dasharray])'))).toBe(true);
    await press('Close the measurements');
    expect(marks('wall')).toHaveLength(0);
  });

  test('two dates are compared place by place, and one that a single date shows may be due to the scan', async () => {
    const { client } = await open();
    await measure('Examine the abdominal wall');
    await press('Changes over time', dock('Abdominal wall'));
    await settle(12);
    const view = dock('Abdominal wall');
    expect(view.getByText('+8 ± 3 mm (+80 %)')).toBeTruthy();
    expect(view.getByText('+2 ± 3 mm (+9.1 %), within the measurement error')).toBeTruthy();
    expect(view.getByText('Listed on the later date only. The difference may be due to the scan.')).toBeTruthy();
    expect(view.getByText('The heights of both dates were matched by the vertebrae.')).toBeTruthy();
    client.compareDicomWall.mockImplementation(async () => ({ beforeDate: 'a', afterDate: 'b', comparison: wallComparison({ midline: null, places: [], alignedBy: 'other' }) }));
    await press('2025-07-09', view);
    await press('Changes over time', dock('Abdominal wall'));
    await settle(12);
    expect(dock('Abdominal wall').getByText(/^No place is suggested on either date\./)).toBeTruthy();
  });
});

describe('the bowel', () => {
  test('it starts with how much was followed, and a value is set beside what it was compared with', async () => {
    const { client } = await open();
    await measure('Examine the bowel');
    const view = dock('Bowel');
    expect(view.getByText('Followed: 25 % of what may be bowel, at most 35 %. Nothing is said about the rest.')).toBeTruthy();
    expect(view.getByText('Calibre 34 ± 2 mm, compared with 30 mm (commonly used starting point, not validated as a cut-off)')).toBeTruthy();
    expect(view.getByText('Number 3 ± 1, compared with 2 (least number that is listed)')).toBeTruthy();
    expect(view.getByText('3. Gas that may lie outside bowel, upper right, under the diaphragm')).toBeTruthy();
    expect(view.getByText('Fluid collects in the direction of the arrow, taken as lying on the back, because the scan does not state it.')).toBeTruthy();
    expect(view.getByText('Loops without gas are not followed.')).toBeTruthy();
    await press(/^1\. Wide lumen, lower left, like small bowel/, view);
    await press('Reject', dock('Bowel'));
    expect(client.addDocument.mock.calls[0][0].key).toBe('dicom/s2/a/findings/bowel-widecalibre-calibremm-lowerleft-smallbowellike-50-40-80');
  });

  test('a part shows its calibre along the way, and a place on the chart moves the images', async () => {
    await open();
    await measure('Examine the bowel');
    expect(dock('Bowel').getByText('Calibre along part 1, mm')).toBeTruthy();
    await act(async () => fireEvent.change(dock('Bowel').getByRole('slider'), { target: { value: '2' } }));
    await settle();
    expect(axial()).toContain('51/80');
    expect(dock('Bowel').getByText('10 mm along the part: 22 ± 2 mm, wall 2.4 mm')).toBeTruthy();
    expect(marks('bowel').some((group) => group.childElementCount > 0)).toBe(true);
    await press('2, class not clear', dock('Bowel'));
    expect(axial()).toContain('21/80');
    expect(dock('Bowel').queryByRole('slider')).toBeNull();
    await press(/^upper left, 3 ± 1 ml: no wall shows/, dock('Bowel'));
    expect(axial()).toContain('67/80');
  });

  test('without any part there is no chart and no table of parts', async () => {
    await open({ getDicomBowel: async () => ({ bowel: bowelOf({ segments: [], placesToReview: [], levels: [], gasUnclear: [], stomaLike: [] }) }) });
    await measure('Examine the bowel');
    expect(dock('Bowel').queryByText('Parts that could be followed')).toBeNull();
    expect(dock('Bowel').queryByText(/These are no suggestions/)).toBeNull();
  });

  test('what differs from hour to hour stands apart and is not judged', async () => {
    const { client } = await open();
    await measure('Examine the bowel');
    await press('Changes over time', dock('Bowel'));
    await settle(12);
    const view = dock('Bowel');
    const hourly = view.getByRole('table', { name: 'Differs from hour to hour' });
    expect(hourly.textContent).toContain('Widest calibre, like small bowel');
    expect(hourly.textContent).toContain('Not judged: it differs from hour to hour.');
    expect(hourly.textContent).not.toContain('To review');
    expect(view.getByRole('table', { name: 'Compared between the dates' }).textContent).toContain('Outpouchings, lower left');
    expect(view.getByText(/^Part like large bowel: found on the earlier date only\./)).toBeTruthy();
    client.compareDicomBowel.mockImplementation(async () => ({ beforeDate: 'a', afterDate: 'b', comparison: bowelComparison({ outpouchings: [], calibreChanges: [] }) }));
    await press('2025-07-09', view);
    await press('Changes over time', dock('Bowel'));
    await settle(12);
    expect(dock('Bowel').queryByRole('table', { name: 'Compared between the dates' })).toBeNull();
  });
});

test('stored outlines are laid over the images while the system is on screen, and go into the 3D view without the gas', async () => {
  await open({}, { timeline: stored() });
  await measure('Examine the bowel');
  await settle(12);
  const labels = () => [...document.querySelectorAll('[data-mask]')].map(({ dataset }) => dataset.mask);
  expect(new Set(labels())).toContain('Part like small bowel, bowel segment 1');
  await press('In 3D', panel());
  await settle(12);
  expect(panel().getByRole('button', { name: 'In 3D' }).getAttribute('aria-pressed')).toBe('true');
  await measure('Examine the abdominal wall');
  await settle(12);
  expect(labels()).toContain('Possible opening');
  await press(/In 3D/, within(panel().getByRole('button', { name: /Abdominal wall/ }).closest('li')));
  await settle(12);
  await press('Hide the lines on the images', panel());
  expect(labels()).not.toContain('Possible opening');
});

test('the page of results has both, and their history from the report', async () => {
  const measureOf = (name, value, patch = {}) => ({ name, value, unit: '', ...patch });
  const at = (studyDate, measures, toReview = []) => ({ studyDate, when: 'x', measures, toReview });
  const wall = {
    measures: [], notes: ['Limit: a note of the server.'], overTime: {
      dates: [
        at('2025-01-10', [measureOf('wallPlacesToReview', 0), measureOf('midlineWidestMm', 22, { unit: 'mm' })]),
        at('2025-07-09', [measureOf('wallPlacesToReview', 1), measureOf('midlineWidestMm', 24, { unit: 'mm' }), measureOf('openingWidthMm', 18, { unit: 'mm', at: 'midline at the umbilicus, L3' })], ['midline at the umbilicus, L3, possible opening in the abdominal wall: The layer is open.']),
      ], changes: [], trends: [], trendNote: 'A trend needs values from at least 3 dates.',
    },
  };
  await open({ listFeatures: async () => ({ features: [{ name: 'dicom', enabled: true }], dicomWall: true, dicomBowel: true, dicomReport: true }), getDicomReport: async () => reportOf({ wall }), getDicomReportText: async () => 'REPORT' });
  await measure('Examine the abdominal wall');
  await measure('Examine the bowel');
  await press('Results');
  await settle(20);
  const page = within(screen.getByRole('dialog', { name: 'Results' }));
  expect(page.getByRole('table', { name: 'Groins' })).toBeTruthy();
  expect(page.getByRole('table', { name: 'What the bowel holds' })).toBeTruthy();
  expect(page.getAllByText('A place that closes when lying down does not show.').length).toBeGreaterThan(0);
  const history = within(page.getByRole('region', { name: 'Abdominal wall, history' }));
  expect(history.getByRole('img', { name: 'Largest distance between the rectus muscles by date, mm' })).toBeTruthy();
  expect(history.getByText('midline at the umbilicus, L3, width of the opening')).toBeTruthy();
});

describe('rectus muscles farther apart than the reference', () => {
  const part = { topZMm: -20, bottomZMm: -40, topLevel: 'L1', bottomLevel: 'L3', lengthMm: { value: 182, unit: 'mm', uncertainty: errorOf(6) }, widestMm: 82.2, atLeast: false };
  const wideWall = (beyondMeasurementError) => {
    const segment = { ...part, beyondMeasurementError };
    const { centre, box } = wallOf().placesToReview[0];
    const place = {
      kind: 'midlineSeparation', location: 'midlineAboveUmbilicus', level: 'L2', clock: 12, centre, box, contents: null, reasons: ['From L1 to L3 the rectus muscles are more than 20 mm apart.'], confidence: 1, checks: [{ name: 'endsSeen', passed: true }],
      measurements: { separationWidthMm: { value: 82.2, unit: 'mm', uncertainty: errorOf(4) }, separationLengthMm: segment.lengthMm }, midlineSegment: segment,
    };
    return wallOf({ placesToReview: beyondMeasurementError ? [place] : [], midline: { ...wallOf().midline, aboveReference: [segment] }, options: { midlineReferenceMm: 20 } });
  };
  const openWall = async (isReviewed) => {
    const opened = await open({ getDicomWall: async () => ({ wall: wideWall(isReviewed) }) });
    await measure('Examine the abdominal wall');
    return opened;
  };

  test('are a place to review, marked on the chart, that can be confirmed and is in the results', async () => {
    const { client } = await openWall(true);
    const view = dock('Abdominal wall');
    expect(document.querySelectorAll('rect[data-marked="true"]')).toHaveLength(1);
    expect(screen.getByText('measured, 1 place to review')).toBeTruthy();
    await press(/^1\. Rectus muscles farther apart than the reference, midline above the umbilicus, L2/, view);
    expect(view.getByText('Largest distance between the rectus muscles 82.2 ± 4 mm')).toBeTruthy();
    expect(view.getByRole('button', { name: 'Reject' })).toBeTruthy();
    await press('Confirm', dock('Abdominal wall'));
    expect(client.addDocument.mock.calls[0][0].key).toMatch(/^dicom\/s2\/a\/findings\/wall-midlineseparation-midlineaboveumbilicus-l2-/);
    const writeText = vi.fn(async () => {});
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    await press('Results');
    await settle(20);
    await press('Copy this page as text');
    const text = writeText.mock.calls[0][0];
    expect(text).toContain('- Rectus muscles farther apart than the reference, midline above the umbilicus, L2: Confirmed by a clinician');
    expect(text).not.toMatch(/None listed|Nothing reached a limit|[Pp]laces to review: 0|lists nothing for review/);
  });

  test('by no more than the error are said on the panel, and no place reaches a limit is not', async () => {
    await openWall(false);
    expect(screen.getByText('measured, the rectus muscles are farther apart than the reference')).toBeTruthy();
    expect(screen.queryByText(/no place reaches a limit/)).toBeNull();
    expect(document.querySelectorAll('rect[data-marked="false"]')).toHaveLength(1);
  });
});
