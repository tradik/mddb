// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, waitFor, within } from '@testing-library/react';
import { answerImage, apiFailure, boxMesh, gpu, key, mask, openStation, patient, press, renderer, seriesOf, settle, studyOf, stubStation, timelineOf, type, withFeatures } from '../../test/station-env';
import { areaCandidate, denseFocus, focusHistory, reviewOf } from '../../test/review-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const view = () => within(screen.getByRole('region', { name: /over time$/ }));
const cut = (name) => screen.getByRole('application', { name: new RegExp(`^${name}`) });
const open = async (options) => {
  const opened = await openStation(options);
  await press('The right kidney over time');
  await settle(20);
  return opened;
};
const choose = (label, value) => act(async () => fireEvent.change(screen.getByRole('combobox', { name: label }), { target: { value } }));

describe('an organ over time', () => {
  test('every date in one 3D view and as the same cut', async () => {
    await open();
    expect(renderer.setModels.mock.calls.at(-1)[0]).toHaveLength(2);
    expect(document.querySelectorAll('[data-outline]')).toHaveLength(2);
    expect(cut('2025-01-10').getAttribute('aria-label')).toBe('2025-01-10, axial cut, 0 mm');
    await press('1 mm on');
    await press('1 mm on');
    await press('1 mm back');
    expect(screen.getByText('1 mm towards the head')).toBeTruthy();
    await type('Level of the cut', '-5');
    expect(cut('2025-07-09').getAttribute('aria-label')).toMatch(/5 mm towards the feet/);
    for (const plane of ['Coronal', 'Sagittal', 'Axial']) await press(plane, view());
    await press('Middle of the organ');
    await press('Hide the crosshair');
    await press('Hide the outlines');
    expect(document.querySelectorAll('[data-outline]')).toHaveLength(0);
  });

  test('mouse and keys move, zoom and window all cuts together', async () => {
    await open();
    const pane = cut('2025-01-10');
    const drag = async (from, to) => {
      await act(async () => fireEvent.pointerDown(pane, { button: 0, pointerId: 1, clientX: from[0], clientY: from[1] }));
      await act(async () => fireEvent.pointerMove(pane, { pointerId: 1, clientX: to[0], clientY: to[1] }));
      await act(async () => fireEvent.pointerUp(pane, { pointerId: 1 }));
    };
    await drag([150, 160], [170, 180]);
    expect(screen.getByText(/^Crosshair: .*patient’s right, .*to the front/)).toBeTruthy();
    await key('ArrowUp', {}, pane);
    expect(cut('2025-07-09').getAttribute('aria-label')).toMatch(/1 mm towards/);
    await key('w');
    await drag([150, 160], [190, 160]);
    expect(screen.getByRole('option', { name: /^C 50 W 400$/ })).toBeTruthy();
    await key('ArrowLeft', { shiftKey: true });
    await key('c');
    await key('ArrowLeft', { shiftKey: true });
    await key('+');
    await key('Enter');
    await key('i');
    await choose('Window', 'Narrow');
    expect(screen.queryByText('In steps of 8 HU')).toBeNull();
  });

  test('the window for dense foci reads the images again', async () => {
    const { client } = await open();
    const calls = client.getDicomImage.mock.calls.length;
    await choose('Window', 'Dense foci');
    await settle(20);
    expect(screen.getByText('In steps of 8 HU')).toBeTruthy();
    expect(client.getDicomImage.mock.calls.slice(calls).every(([{ center }]) => center === 900)).toBe(true);
    await press('How to read this view');
    expect(screen.getByText(/shown in steps of 8 HU/)).toBeTruthy();
    await press('Close');
    await choose('Show', 'Liver');
    await settle(20);
    expect(screen.queryByRole('option', { name: 'Dense foci' })).toBeNull();
    await press('How to read this view');
    expect(screen.getByText(/laid onto one study \(2025-07-09\)/)).toBeTruthy();
    await press('Close');
  });

  test('the 3D view turns, shows sides and lets its parts be switched off', async () => {
    vi.stubGlobal('requestAnimationFrame', vi.fn((turn) => { if (!turn.done) { turn.done = true; turn(); } return 1; }));
    vi.stubGlobal('cancelAnimationFrame', vi.fn());
    await open();
    for (const name of ['Rotate', 'Front', 'Side', 'From the feet', 'Reset']) await press(name);
    expect(renderer.look).toHaveBeenCalledWith(0, 0);
    await press('Cut');
    expect(document.querySelector('[data-cut]')).toBeNull();
    await type('Opacity', '0.5', view());
    expect(renderer.setModels.mock.calls.at(-1)[0].every(({ opacity }) => opacity === 0.5)).toBe(true);
    await press('Surfaces');
    expect(renderer.setModels.mock.calls.at(-1)[0].every(({ opacity }) => opacity === 0)).toBe(true);
    await type('Scale', '3');
    expect(renderer.magnify).toHaveBeenCalledWith(3);
    await act(async () => fireEvent.click(screen.getByRole('checkbox', { name: '2025-01-10' })));
    expect(screen.getByRole('img', { name: 'Outlines of the right kidney on 2025-07-09' })).toBeTruthy();
    await act(async () => fireEvent.click(screen.getByRole('checkbox', { name: '2025-07-09' })));
    expect(screen.getByRole('img', { name: 'Outlines of the right kidney on no date' })).toBeTruthy();
    await act(async () => fireEvent.click(screen.getByRole('checkbox', { name: '2025-07-09' })));
    await act(async () => fireEvent.pointerDown(screen.getByRole('img', { name: /^Outlines/ })));
    await press('Back to the images');
    expect(screen.getByRole('application', { name: '2025-07-09, axial, image' })).toBeTruthy();
  });

  test('two dates over each other', async () => {
    await open();
    await press('Overlay', view());
    await type(/^Opacity/, '80', within(view().getByText('Below').closest('[data-own-keys]')));
    await press('Curtain', view());
    await press('Difference', view());
    expect(screen.getByText('denser on 2025-07-09')).toBeTruthy();
    await type(/^Show from/, '100');
    await key('i');
    await choose('Below', 'dicom/s1/a');
    await press('Hide the outlines');
    await press('All dates');
  });

  test('without WebGL and with a date that cannot be read', async () => {
    gpu.status = 'unavailable';
    let fails = true;
    await open({ answers: { fetchDicomSurface: async () => {
      if (fails) throw apiFailure(409, 'no surface');
      return boxMesh();
    } } });
    expect(view().getByText(/WebGL 2 is not available/)).toBeTruthy();
    expect(view().getAllByText(/: .*no surface/)).toHaveLength(2);
    fails = false;
    await act(async () => fireEvent.click(view().getAllByRole('button', { name: 'Try again' })[0]));
    await settle(20);
    expect(document.querySelectorAll('[data-outline]')).toHaveLength(2);
  });

  test('images that fail after the outline is placed', async () => {
    let count = 0;
    await open({ answers: { getDicomImage: async (request) => {
      if (request.width === 512 && ++count > 3) throw apiFailure(500, 'broken image');
      return answerImage({})({ plane: 'axial', ...request });
    } } });
    expect(view().getAllByText(/broken image/).length).toBeGreaterThan(0);
  });

  test('a date without the organ can be extracted from here, by the server or by hand', async () => {
    const timeline = () => timelineOf([
      studyOf(1, '2025-01-10', [seriesOf(1)]),
      studyOf(2, '2025-07-09', [seriesOf(2, { masks: [mask(2, 'Right kidney')] })]),
    ]);
    const { client } = await open({ timeline: timeline(), answers: withFeatures({ dicomLocate: true }) });
    // The left kidney, which both dates could have, is not there either: only the position in the scan is left.
    expect(screen.getByText(/Right kidney not extracted on this date\. Placed by the position in the scan only, not turned\./)).toBeTruthy();
    expect(screen.getByRole('img', { name: 'Cut through the study of 2025-01-10' })).toBeTruthy();
    await press('Extract on this date', view());
    await settle(20);
    expect(client.segmentDicom.mock.calls[0][0]).toMatchObject({ key: 'dicom/s1/a', organ: 'rightKidney' });
    cleanup();
    await open({ timeline: timeline() });
    await press('Extract on this date', view());
    expect(screen.getByText(/Click inside the right kidney/)).toBeTruthy();
    expect(screen.getByRole('application', { name: '2025-01-10, axial, image' })).toBeTruthy();
    cleanup();
    await open({ timeline: timeline(), readOnly: true });
    expect(screen.getByText(/A user with write access can extract it\./)).toBeTruthy();
  });

  test('five dates', async () => {
    const studies = [1, 2, 3, 4, 5].map((n) => studyOf(n, `202${n}-01-01`, [seriesOf(n, { masks: [mask(1, 'Right kidney', { key: `dicom/s${n}/a/masks/k` })] })]));
    await open({ timeline: timelineOf(studies), date: '2025-01-01' });
    expect(document.querySelectorAll('[data-outline]')).toHaveLength(5);
  });
});

test('says how much of a date is read', async () => {
  let asked = 0;
  const image = answerImage({ 'dicom/s1/a': 80, 'dicom/s2/a': 80 });
  await open({ answers: { getDicomImage: async (request) => {
    if (request.plane === 'axial' && request.width === 512) asked += 1;
    return asked > 8 ? new Promise(() => {}) : image(request);
  } } });
  expect(screen.getAllByText(/^Reading \d+ %$/).length).toBeGreaterThan(0);
});

describe('dates the server registers', () => {
  const size = [21, 21, 21];
  const region = (patch = {}) => ({
    values: new Int16Array(21 ** 3).fill(40), dimensions: size, spacingMm: 2, originMm: [-10, -40, -60], transform: [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1],
    registration: { status: 'identity', meanMm: 0, p95Mm: 0, rotationDegrees: 0, translationMm: [0, 0, 0] }, ...patch,
  });
  const fit = (status) => ({ status, meanMm: 1.2, p95Mm: 3, rotationDegrees: 4, translationMm: [1, 2, 3] });
  const help = () => within(screen.getByRole('dialog', { name: 'How to read this view' }));

  test('come in one frame without a single slice, and say how well they fit', async () => {
    const getDicomRegion = vi.fn(async ({ reference }) => region(reference && { registration: fit('registered'), transform: [0, -1, 0, 5, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1] }));
    const { client } = await open({ answers: { getDicomRegion } });
    expect(getDicomRegion.mock.calls.map(([{ key: series, reference }]) => [series, reference?.startsWith('dicom/s2/a')])).toEqual([['dicom/s2/a', undefined], ['dicom/s1/a', true]]);
    expect(client.fetchDicomSurface.mock.calls.some(([url]) => url.includes('reference='))).toBe(true);
    expect(screen.queryByText(/^Reading/)).toBeNull();
    await press('How to read this view');
    expect(help().getByText(/outlines 1\.2 mm apart on average, 95 % within 3 mm, turned by 4°/)).toBeTruthy();
    await press('Close', help());
    await press('Overlay');
    expect(screen.getByText(/^2025-01-10: Registered: outlines 1\.2 mm/)).toBeTruthy();
  });

  test('an area of a registered date lies where the server turned it', async () => {
    const shifted = [0, -1, 0, 5, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1];
    const reviewDicom = async ({ key: series, mask: name }) => reviewOf({ key: name, label: 'Right kidney' }, [], series === 'dicom/s1/a' ? { denseFoci: [denseFocus({ centreMm: [25, 5, -40] })] } : {});
    await openStation({ answers: { ...withFeatures({ dicomReview: true }), reviewDicom, getDicomRegion: async ({ reference }) => region(reference && { transform: shifted }) } });
    await press('Analyse all dates');
    await settle(20);
    await key('n');
    await press('The same place on every date');
    await settle(20);
    // The reference has (5, -20, -40) there, 5 mm to the right of the middle of the organ at (10, -20, -40).
    await press('Sagittal', view());
    expect(cut('2025-07-09').getAttribute('aria-label')).toMatch(/5 mm to the .*right/);
    expect(screen.queryByText('This focus on every date')).toBeNull();
  });

  test('a poor fit is marked on the date', async () => {
    await open({ answers: { getDicomRegion: async ({ key: series, mask: name, reference }) => region(reference && series === 'dicom/s1/a' && { registration: fit(name.includes('Right') ? 'unreliable' : 'registered') }) } });
    expect(screen.getByText(/The outline does not fit the other dates\. Placed by the left kidney \(fit 1\.2 mm\), not turned\./)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Extract again' })).toBeTruthy();
    cleanup();
    const timeline = patient();
    timeline.studies[0].series[0].masks[1].incomplete = true;
    await open({ timeline, answers: { getDicomRegion: async ({ mask: name, reference }) => region(reference && { registration: fit(name.includes('Right') ? 'unreliable' : 'registered') }) } });
    expect(screen.getByText(/The scans hold different parts of the right kidney/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Extract again' })).toBeNull();
  });

  test('a date that fails is named, and the next newest takes its place as the reference', async () => {
    let isNewestDown = true;
    await open({ answers: { getDicomRegion: async ({ key: series }) => {
      if (series === 'dicom/s2/a' === isNewestDown) throw apiFailure(500, 'disk full');
      return region();
    } } });
    expect(screen.getAllByText(/disk full/).length).toBeGreaterThan(0);
    // Its outline still shows where it is.
    expect(screen.getByText(/The outline could not be read or placed/)).toBeTruthy();
    expect(document.querySelectorAll('[data-outline]')).toHaveLength(2);
    cleanup();
    isNewestDown = false;
    await open({ answers: { getDicomRegion: async ({ key: series }) => {
      if (series === 'dicom/s1/a') throw apiFailure(500, 'disk full');
      return region();
    }, fetchDicomSurface: async () => boxMesh() } });
    expect(document.querySelectorAll('[data-outline]')).toHaveLength(2);
    cleanup();
    await open({ answers: { getDicomRegion: async () => region(), fetchDicomSurface: async () => ({ empty: true, meta: {} }) } });
    expect(screen.getAllByText(/outline of this organ is empty/).length).toBeGreaterThan(0);
  });
});

describe('the conclusion', () => {
  test('is stored with the newest study', async () => {
    const { client } = await open();
    await act(async () => fireEvent.change(screen.getByRole('textbox', { name: 'Conclusion' }), { target: { value: 'Same shape.' } }));
    await press('Save');
    await waitFor(() => expect(screen.getByText('Saved')).toBeTruthy());
    expect(client.addDocument.mock.calls[0][0]).toMatchObject({ collection: 'scans', meta: { source: ['clinician'] } });
  });

  test('is only read without write access', async () => {
    const findings = [{ key: 'dicom/s2/a/findings/conclusion-right-kidney', text: 'Stored text', source: 'clinician', reviewStatus: 'reviewed' }];
    const timeline = patient();
    timeline.studies[1].series[0].findings = findings;
    await open({ timeline, readOnly: true });
    expect(view().queryByRole('textbox')).toBeNull();
  });
});

describe('areas and dense foci over time', () => {
  const found = { denseFoci: [denseFocus()], focusHistory };
  const options = { answers: { ...withFeatures({ dicomReview: true }), reviewDicom: async ({ mask: name }) => reviewOf({ key: name, label: 'Right kidney' }, name.includes('Right') ? [areaCandidate()] : [], name.includes('Right') ? found : {}) } };

  test('the dates that were not analysed are, once an area is shown on all of them', async () => {
    const { client } = await openStation(options);
    await press('Analyse this date');
    await settle(20);
    const before = client.reviewDicom.mock.calls.length;
    await key('n');
    await press('The same place on every date');
    await settle(20);
    expect(client.reviewDicom.mock.calls.slice(before).map(([{ key: series }]) => series)).toEqual(['dicom/s1/a']);
  });

  test('each date has its sign, and the focus is shown from close up', async () => {
    await openStation(options);
    await press('Analyse all dates');
    await settle(20);
    await act(async () => fireEvent.click(screen.getAllByRole('button', { name: /1\. Right kidney/ })[0]));
    await settle();
    await press('The same place on every date');
    await settle(20);
    expect(renderer.setModels.mock.calls.at(-1)[0]).toHaveLength(4);
    expect(document.querySelectorAll('svg [data-area]').length).toBeGreaterThan(2);
    await press('Focus level');
    const zoomOf = () => Number.parseFloat(cutImage().style.width);
    const cutImage = () => screen.getByRole('img', { name: 'Cut through the study of 2025-07-09' });
    const close = zoomOf();
    await press('Middle of the organ');
    await press('Suspicious area');
    expect(zoomOf()).toBeLessThan(close);
    await press('Hide the marks on the images');
    expect(document.querySelectorAll('svg [data-area]')).toHaveLength(0);
    await press('Show the marks on the images');
    await press('Next area');
    await press('Previous area');
    await press('Focus level');
    await press('Overlay');
    expect(within(cut('2025-01-10 and 2025-07-09')).getByRole('img', { name: 'Cut through the study of 2025-01-10' })).toBeTruthy();
    expect(cut('2025-01-10 and 2025-07-09').parentElement.querySelectorAll('[data-stone]').length).toBeGreaterThan(0);
    await press('All dates');
    await key('-');
    expect(zoomOf()).toBeLessThan(close);
  });
});
