// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, key, mask, openStation, patient, press, seriesOf, settle, studyOf, stubStation, timelineOf, type, withFeatures } from '../../test/station-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const LOCATE = withFeatures({ dicomLocate: true });
const AXIAL = { name: '2025-07-09, axial, image' };
const empty = () => timelineOf([studyOf(2, '2025-07-09', [seriesOf(2)])]);
const prompt = () => within(screen.getByRole('region', { name: 'Extract an organ' }));
const click = async () => {
  const pane = screen.getByRole('application', AXIAL);
  await act(async () => fireEvent.pointerDown(pane, { button: 0, pointerId: 1, clientX: 200, clientY: 210 }));
  await act(async () => fireEvent.pointerUp(pane, { pointerId: 1 }));
  await settle();
};
const statistics = (patch) => async () => ({ statistics: { mean: 30, stdDev: 9, ...patch } });

describe('organs the server finds', () => {
  test('all at once, one after the other; a gallbladder that is not there is an answer', async () => {
    const segmentDicom = vi.fn(async ({ organ, key: series }) => {
      if (organ === 'gallbladder') throw apiFailure(409, 'nothing found', { error: 'nothing found', reason: 'notFound' });
      if (organ === 'spleen') throw apiFailure(409, 'two candidates', { error: 'two candidates', reason: 'ambiguous' });
      return { ...mask(2, { liver: 'Liver', leftKidney: 'Left kidney', rightKidney: 'Right kidney' }[organ], { key: `${series}/masks/${organ}` }), incomplete: organ === 'liver' };
    });
    await openStation({ timeline: empty(), answers: { ...LOCATE, segmentDicom } });
    await press('Extract all 5');
    await settle(10);
    expect(segmentDicom.mock.calls.map(([{ organ }]) => organ)).toEqual(['leftKidney', 'rightKidney', 'spleen', 'liver', 'gallbladder']);
    expect(screen.getByRole('button', { name: /^Gallbladder.*not found, may be removed or collapsed.*Search again/ })).toBeTruthy();
    expect(screen.getByText(/^at least \d/, { selector: 'p span' })).toBeTruthy();
    expect(prompt().getAllByRole('listitem')).toHaveLength(1);
    expect(prompt().getByText(/two candidates/)).toBeTruthy();
    await press('More about the liver');
    expect(screen.getByText('The scan ends inside this organ, so its volume is a lower bound.')).toBeTruthy();
    await press('Point to it yourself', prompt());
    expect(prompt().getByText(/Click inside the spleen/)).toBeTruthy();
    await press('Cancel', prompt());
  });

  test('one, with its confidence; a refusal can be closed', async () => {
    let fails = false;
    const segmentDicom = async () => {
      if (fails) throw apiFailure(409, 'outside', { error: 'outside', reason: 'outsideRange' });
      return { ...mask(2, 'Spleen'), confidence: 0.82, incomplete: true };
    };
    await openStation({ answers: { ...LOCATE, segmentDicom } });
    await press(/^Spleen/);
    expect(prompt().getByText(/algorithm confidence 0\.82/).textContent).toMatch(/lower bound/);
    await press('Keep', prompt());
    fails = true;
    await press(/^Gallbladder/);
    expect(prompt().getByText(/does not reach the whole organ/)).toBeTruthy();
    await press('Close', prompt());
    expect(screen.queryByRole('region', { name: 'Extract an organ' })).toBeNull();
  });

  test('the search says where it is and can be stopped', async () => {
    const segmentDicom = vi.fn((_request, { signal }) => new Promise((_resolve, reject) => { signal.addEventListener('abort', () => reject(signal.reason)); }));
    await openStation({ timeline: empty(), answers: { ...LOCATE, segmentDicom } });
    await press('Extract all 5');
    expect(prompt().getByText(/Finding the left kidney, 1 of 5/)).toBeTruthy();
    expect(screen.getByRole('button', { name: /^Left kidney.*being extracted/ })).toBeTruthy();
    await press('Cancel', prompt());
    expect(screen.queryByRole('region', { name: 'Extract an organ' })).toBeNull();
    await press('Extract all 5');
    segmentDicom.mockImplementation(async () => mask(2, 'Left kidney'));
    await key('Escape');
    await settle();
    expect(screen.queryByRole('region', { name: 'Extract an organ' })).toBeNull();
  });

  test('an answer after the search was stopped is dropped', async () => {
    let answer;
    await openStation({ timeline: empty(), answers: { ...LOCATE, segmentDicom: () => new Promise((resolve) => { answer = resolve; }) } });
    await press('Extract all 5');
    await press('Cancel', prompt());
    await act(async () => answer(mask(2, 'Left kidney')));
    expect(screen.queryByRole('button', { name: 'Hide the left kidney' })).toBeNull();
  });
});

describe('organs from a click', () => {
  test('is grown, refined with another point and kept', async () => {
    const { client } = await openStation({ timeline: empty() });
    await press(/^Liver/);
    const { segmentDicom } = client;
    const answer = segmentDicom.getMockImplementation();
    let arrive;
    segmentDicom.mockImplementationOnce((request) => new Promise((resolve) => { arrive = () => resolve(answer(request)); }));
    await click();
    await click();
    expect(prompt().getByText('Extracting the liver…')).toBeTruthy();
    expect(segmentDicom).toHaveBeenCalledTimes(1);
    await act(async () => arrive());
    await settle();
    expect(prompt().getByText(/^Liver: 120 ml\./)).toBeTruthy();
    await press('Add a point', prompt());
    expect(prompt().getByText('Click another part of the liver to add it.')).toBeTruthy();
    await press('Cancel', prompt());
    await press('Add a point', prompt());
    await key('Enter');
    await settle();
    expect(client.segmentDicom.mock.calls.at(-1)[0].seeds).toHaveLength(2);
    await press('Discard', prompt());
    await settle();
    expect(client.deleteDocument).toHaveBeenCalled();
    expect(screen.queryByRole('region', { name: 'Extract an organ' })).toBeNull();
  });

  test('tries other settings, takes the largest answer, or says why not', async () => {
    let answer = () => { throw apiFailure(409, 'leaks', { error: 'leaks', report: {} }); };
    const segmentDicom = vi.fn(async (request) => answer(request));
    const { client } = await openStation({ timeline: empty(), answers: { segmentDicom } });
    await press(/^Liver/);
    await click();
    expect(segmentDicom).toHaveBeenCalledTimes(5);
    expect(prompt().getByText(/leaks/)).toBeTruthy();
    answer = () => mask(2, 'Liver', { volumeMm3: 200 });
    await click();
    expect(segmentDicom).toHaveBeenCalledTimes(10);
    await press('Discard', prompt());
    await press(/^Liver/);
    answer = () => { throw apiFailure(500, 'disk full'); };
    await click();
    expect(prompt().getByText(/disk full/)).toBeTruthy();
    client.measureDicom.mockImplementation(statistics({ stdDev: 80 }));
    await click();
    expect(prompt().getByText(/differ too much/)).toBeTruthy();
    client.measureDicom.mockImplementation(async () => ({ statistics: null }));
    await click();
    expect(prompt().getByText(/outside the scanned area/)).toBeTruthy();
    await press('Window and level');
    expect(screen.queryByRole('region', { name: 'Extract an organ' })).toBeNull();
  });

  test('a region that ran into the neighbours is grown again from fewer values', async () => {
    const volumes = [890000, 700000, 210000];
    const segmentDicom = vi.fn(async () => mask(2, 'Left kidney', { volumeMm3: volumes.shift() }));
    await openStation({ timeline: empty(), answers: { segmentDicom } });
    await press(/^Left kidney/);
    await click();
    const widths = segmentDicom.mock.calls.map(([{ huMin, huMax }]) => huMax - huMin);
    expect(widths).toEqual(widths.toSorted((a, b) => b - a));
    expect(prompt().getByText(/^Left kidney: 210 ml\./)).toBeTruthy();
    expect(prompt().queryByText(/Unusually large/)).toBeNull();
  });

  test('a structure with a name of its own', async () => {
    await openStation();
    await type('Other…', 'Aorta');
    await act(async () => fireEvent.submit(screen.getByLabelText('Other…').closest('form')));
    expect(prompt().getByText(/^Click inside the aorta/)).toBeTruthy();
    await click();
    await press('Keep', prompt());
    expect(screen.getByRole('button', { name: 'Hide the aorta' })).toBeTruthy();
  });
});

describe('the organs of a series', () => {
  test('look, place, 3D and deletion', async () => {
    const { client } = await openStation();
    await press('Hide the liver');
    expect(document.querySelector('[data-mask="Liver"]')).toBeNull();
    await press('Show the liver');
    await press('More about the liver');
    await type('Colour', '#ff0000');
    await type('Opacity', '40');
    await press('Go to');
    expect(screen.getByRole('slider', { name: '2025-07-09, axial, position' }).value).toBe('41');
    client.getDocument.mockImplementation(async () => ({ meta: {} }));
    await press('Go to');
    client.getDocument.mockImplementation(async () => { throw apiFailure(500, 'x'); });
    await press('Go to');
    await press('Extract again');
    await press('Cancel', prompt());
    await press('All in 3D');
    await press('Delete');
    client.deleteDocument.mockImplementationOnce(async () => { throw apiFailure(403, 'forbidden'); });
    await press('Delete for everyone?');
    expect(screen.getByText(/Your account has no permission/)).toBeTruthy();
    await press('Delete for everyone?');
    await settle();
    expect(screen.queryByRole('button', { name: 'Hide the liver' })).toBeNull();
    await press('Over time', within(screen.getByRole('region', { name: 'Organs' })));
  });

  test('an outdated organ and one of unknown size', async () => {
    const masks = [mask(2, 'Liver', { stale: true }), mask(2, 'Spleen', { volumeMm3: undefined })];
    await openStation({ timeline: timelineOf([studyOf(2, '2025-07-09', [seriesOf(2, { masks })])]) });
    expect(screen.getByText('out of date')).toBeTruthy();
    expect(screen.getByText('volume unknown')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /over time/ })).toBeNull();
  });
});

test('an outline that ran into its neighbours is pointed out wherever its volume is shown', async () => {
  const timeline = patient();
  timeline.studies[1].series[0].masks[0].volumeMm3 = 890000;
  await openStation({ timeline });
  expect(screen.getAllByText('Check the outline')).toHaveLength(1);
  expect(screen.getByText(/^2025-07-09: Unusually large for this organ/)).toBeTruthy();
  await press('More about the left kidney');
  expect(screen.getByText(/^Unusually large for this organ/)).toBeTruthy();
  await press('The left kidney over time');
  await settle(20);
  expect(screen.getAllByText('Check the outline')).toHaveLength(2);
});
