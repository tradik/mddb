// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, boxMesh, key, mask, openList, openStation, patient, press, renderer, seriesOf, settle, studyOf, stubStation, timelineOf, withFeatures } from '../../test/station-env';
import { raisedHistory } from '../../test/report-env';
import { denseFocus, focusHistory, reviewOf } from '../../test/review-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const target = () => screen.getByRole('combobox', { name: 'Show' });
const chosen = () => target().selectedOptions[0].textContent;
const choose = async (value) => {
  await act(async () => fireEvent.change(target(), { target: { value } }));
  await settle(20);
};
const view = () => within(screen.getByRole('group', { name: 'View' }));
const enter = async () => {
  await press('Over time', view());
  await settle(30);
};
const cut = (date) => screen.getByRole('application', { name: new RegExp(`^${date}, .* cut`) });
const clickOn = async (element, [clientX, clientY]) => {
  await act(async () => fireEvent.pointerDown(element, { button: 0, pointerId: 1, clientX, clientY }));
  await act(async () => fireEvent.pointerUp(element, { pointerId: 1 }));
  await settle(20);
};
/** Finds a possible stone in the right kidney of the dates in `on`. */
const reviewer = (on, isHeld = async () => {}) => async ({ key: series, mask: name }) => {
  await isHeld();
  const isHere = name.includes('Right') && on.includes(series);
  return reviewOf({ key: name, label: name.includes('Right') ? 'Right kidney' : 'Left kidney' }, [], isHere ? { denseFoci: [denseFocus()], focusHistory } : {});
};
const reviewing = (on, isHeld) => ({ ...withFeatures({ dicomReview: true }), reviewDicom: reviewer(on, isHeld) });
const bare = (patch = {}) => timelineOf([studyOf(1, '2025-01-10', [seriesOf(1, patch)]), studyOf(2, '2025-07-09', [seriesOf(2, patch)])]);

describe('entering', () => {
  test('the list of studies opens all dates at the first possible stone', async () => {
    await openList({ answers: reviewing(['dicom/s2/a']) });
    expect(screen.getByText('The same place on all 2 CT dates, side by side')).toBeTruthy();
    await press('Over time');
    await settle(40);
    expect(chosen()).toBe('Possible stone, Right kidney, 2025-07-09');
    expect(screen.getByText('Possible stone: not seen')).toBeTruthy();
    expect(screen.getByText('Possible stone: seen, 5.2 mm, highest 900 HU')).toBeTruthy();
    expect(screen.getByText('6 months earlier')).toBeTruthy();
    expect(screen.getByText('the newest')).toBeTruthy();
    await press('One study', view());
    expect(screen.queryByRole('combobox', { name: 'Show' })).toBeNull();
    await press('One study', view());
    await enter();
    expect(chosen()).toBe('Possible stone, Right kidney, 2025-07-09');
  });

  test('a stone the review has found already is shown at once', async () => {
    const { client } = await openStation({ answers: reviewing(['dicom/s2/a']) });
    await press('Analyse all dates');
    await settle(20);
    const calls = client.reviewDicom.mock.calls.length;
    await enter();
    expect(chosen()).toMatch(/^Possible stone/);
    expect(client.reviewDicom.mock.calls).toHaveLength(calls);
  });

  test('the first organ of two dates is shown while stones are looked for, and stays once it was moved', async () => {
    let release;
    const held = new Promise((resolve) => { release = resolve; });
    await openStation({ answers: reviewing(['dicom/s2/a'], () => held) });
    await enter();
    expect(chosen()).toBe('Left kidney');
    expect(screen.getByText(/^Looking for possible stones: Left kidney, 2025-07-09/)).toBeTruthy();
    await key('ArrowUp', {}, cut('2025-01-10'));
    await act(async () => release());
    await settle(20);
    expect(chosen()).toBe('Left kidney');
    expect(within(target()).getByRole('option', { name: 'Possible stone, Right kidney, 2025-07-09' })).toBeTruthy();
  });

  test('without any organ the whole scan is shown by its position', async () => {
    await openStation({ timeline: bare() });
    await enter();
    expect(chosen()).toBe('Whole scan');
    expect(screen.getByText(/^Approximate\./).parentElement.textContent).toContain('Placed by the position in the scan only');
    expect(screen.getByText(/^Extracted organs appear here in 3D/)).toBeTruthy();
    expect(screen.queryByRole('textbox', { name: 'Conclusion' })).toBeNull();
    await press('Middle of the scan');
  });

  test('one date has nothing to be compared with', async () => {
    await openList({ timeline: timelineOf([studyOf(1, '2025-01-10', [seriesOf(1)])]) });
    expect(screen.queryByRole('button', { name: 'Over time' })).toBeNull();
    await press('Open the study of 2025-01-10');
    await settle();
    expect(view().getByRole('button', { name: 'Over time' }).disabled).toBe(true);
    await act(async () => fireEvent.contextMenu(screen.getByRole('application', { name: /axial, image/ })));
    expect(screen.queryByRole('menu')).toBeNull();
  });
});

const probed = (focusHistory) => ({ ...withFeatures({ dicomReview: true }), reviewDicom: async ({ key: series, mask: name }) => reviewOf({ key: name, label: name.split('/').at(-1) }, [], series === 'dicom/s2/a' && name.includes('Right') ? { denseFoci: [denseFocus()], focusHistory } : {}) });
const rings = () => [...document.querySelectorAll('[data-searched]')].map((ring) => [ring.dataset.searched, ring.textContent]);

test('a date that does not show the stone has a ring where it would lie, and says what was measured there', async () => {
  await openStation({ answers: probed(raisedHistory) });
  await enter();
  expect(screen.getByText('Possible stone: raised density, 78 ± 9 HU, 45 HU above the tissue around it')).toBeTruthy();
  expect(rings()).toEqual([['raised', 'Raised density']]);
  for (let i = 0; i < 9; i += 1) await key('ArrowUp', {}, cut('2025-01-10'));
  expect(rings()).toEqual([]);
  cleanup();
  const [{ dates, ...history }] = raisedHistory;
  await openStation({ answers: probed([{ ...history, dates: dates.map((date) => (date.classification === 'raisedDensity' ? { ...date, classification: 'notRaised' } : date)) }]) });
  await enter();
  expect(rings()).toEqual([['even', '']]);
});

describe('dates without a usable outline', () => {
  const large = { volumeMm3: 900000 };
  const withLarge = () => timelineOf([
    studyOf(1, '2025-01-10', [seriesOf(1, { masks: [mask(1, 'Left kidney'), mask(1, 'Right kidney', large), mask(1, 'Liver')] })]),
    studyOf(2, '2025-07-09', [seriesOf(2, { masks: [mask(2, 'Left kidney'), mask(2, 'Right kidney'), mask(2, 'Liver')] })]),
  ]);

  test('an outline that is far too large is left out, and can be made again', async () => {
    const { client } = await openStation({ timeline: withLarge(), answers: withFeatures({ dicomLocate: true }) });
    await press('The right kidney over time');
    await settle(20);
    expect(document.querySelectorAll('[data-outline]')).toHaveLength(1);
    expect(screen.getByText('Check the outline')).toBeTruthy();
    // A server that does not register: the middle of the other kidney has to do.
    expect(screen.getByText(/Placed by the middle of the left kidney/)).toBeTruthy();
    expect(screen.getByText(/The stored outline is far too large and left out/)).toBeTruthy();
    await press('Overlay');
    expect(screen.getByText(/^The two dates lie only roughly on each other\./)).toBeTruthy();
    await press('All dates');
    await press('How to read this view');
    expect(screen.getByText(/A date marked as approximate could not be registered/)).toBeTruthy();
    await press('Close');
    await press('Extract again');
    await settle(20);
    expect(client.segmentDicom.mock.calls[0][0]).toMatchObject({ key: 'dicom/s1/a', organ: 'rightKidney' });
  });

  test('a person who may only read is told who can', async () => {
    await openStation({ timeline: withLarge(), readOnly: true });
    await press('The right kidney over time');
    await settle(20);
    expect(screen.getByText(/A user with write access can extract it again\./)).toBeTruthy();
  });

  test('an organ no date has starts in the middle of the scan', async () => {
    await openStation();
    await enter();
    await choose('Gallbladder');
    expect(screen.getByText(/Gallbladder not extracted on this date, so the middle of the scan is shown\./)).toBeTruthy();
    expect(screen.getAllByRole('button', { name: 'Extract on this date' })).toHaveLength(2);
  });

  test('an organ whose outline cannot be read guides nothing', async () => {
    const timeline = timelineOf([
      studyOf(1, '2025-01-10', [seriesOf(1, { masks: [mask(1, 'Left kidney'), mask(1, 'Liver')] })]),
      studyOf(2, '2025-07-09', [seriesOf(2, { masks: [mask(2, 'Left kidney'), mask(2, 'Liver'), mask(2, 'Spleen')] })]),
    ]);
    const isDown = (url) => url.includes('Left') || (url.includes('Liver') && url.includes('s1'));
    await openStation({ timeline, answers: { fetchDicomSurface: async (url) => { if (isDown(url)) throw apiFailure(500, 'disk full'); return boxMesh(); } } });
    await press('The spleen over time');
    await settle(20);
    expect(screen.getByText(/laced by the position in the scan only/)).toBeTruthy();
  });
});

describe('any place', () => {
  const outline = (date) => within(screen.getByRole('region', { name: date }));

  test('the place of the crosshair is carried over by the organ that holds it', async () => {
    await openStation();
    await press('This place on all dates');
    await settle(20);
    expect(chosen()).toBe('A place I click');
    expect(screen.getByText(/^The place chosen on 2025-07-09, carried to the other dates by the (left|right) kidney/)).toBeTruthy();
    await press('Chosen place');
    await press('Click another place');
    expect(screen.getByText(/^Click the place in any of the images/)).toBeTruthy();
    await press('Cancel');
    await choose('place');
    await clickOn(cut('2025-01-10'), [210, 190]);
    expect(screen.getByText(/^The place chosen on 2025-01-10/)).toBeTruthy();
  });

  test('a right click offers the place, and far from every organ the images are placed around it', async () => {
    await openStation({ answers: { fetchDicomSurface: async () => boxMesh([10, -20, -40], [4, 3, 3]) } });
    const pane = screen.getByRole('application', { name: '2025-07-09, axial, image' });
    const openMenu = () => act(async () => fireEvent.contextMenu(pane, { clientX: 390, clientY: 200 }));
    await openMenu();
    const item = () => screen.getByRole('menuitem', { name: 'Show this place on all dates' });
    await key('a', {}, item());
    for (const name of ['Escape', 'Tab']) {
      await key(name, {}, item());
      expect(screen.queryByRole('menu')).toBeNull();
      expect(document.activeElement).toBe(pane);
      await openMenu();
    }
    await act(async () => item().blur());
    expect(screen.queryByRole('menu')).toBeNull();
    await openMenu();
    await act(async () => fireEvent.click(item()));
    await settle(30);
    expect(screen.getByText(/the nearest organ, \d+ mm away, which is less exact than inside it\./)).toBeTruthy();
    expect(outline('2025-07-09').getByText('the others are laid onto it')).toBeTruthy();
    expect(outline('2025-01-10').getByText(/Placed by the middle of the/)).toBeTruthy();
    await press('Click another place');
    await clickOn(cut('2025-07-09'), [200, 200]);
    expect(screen.getByText(/^The place chosen on 2025-07-09/)).toBeTruthy();
  });

  test('dates the server registers lead back to the place that was clicked', async () => {
    const region = { values: new Int16Array(41 ** 3).fill(40), dimensions: [41, 41, 41], spacingMm: 1, originMm: [-10, -40, -60], transform: [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1], registration: { status: 'registered', meanMm: 1, p95Mm: 2, rotationDegrees: 3 } };
    const surface = (url) => {
      if (url.includes('Left')) throw apiFailure(500, 'disk full');
      return url.includes('Liver') ? boxMesh([300, 0, 0]) : boxMesh([10, -20, -40], [6, 6, 6]);
    };
    await openStation({ answers: { getDicomRegion: async () => region, fetchDicomSurface: async (url) => surface(url) } });
    await enter();
    await choose('Right kidney');
    await choose('place');
    await clickOn(cut('2025-01-10'), [280, 200]);
    // Just beside the organ, and inside of what the server gives around it.
    expect(screen.getByText(/by the right kidney, the nearest organ, \d mm away\.$/)).toBeTruthy();
    expect(screen.getAllByText('registered, fit 1 mm')).toHaveLength(2);
    // The liver is only on one date, so the other is moved like the kidney, which lies far away from it.
    await choose('Liver');
    expect(outline('2025-01-10').getByText(/Placed by the right kidney \(fit 1 mm\)/)).toBeTruthy();
  });

  test('without any organ it is shown at the same position in the scan', async () => {
    await openStation({ timeline: bare() });
    await press('This place on all dates');
    await settle(20);
    expect(screen.getByText(/No organ is extracted there, so the other dates are shown at the same position in the scan/)).toBeTruthy();
    expect(renderer.setModels.mock.calls.at(-1)[0]).toHaveLength(0);
  });
});

test('a finding is chosen from the list, also one whose place the outline cannot give', async () => {
  const one = (n, date, masks) => studyOf(n, date, [seriesOf(n, { masks })]);
  const timeline = timelineOf([one(1, '2025-01-10', []), one(2, '2025-07-09', [mask(2, 'Right kidney', { volumeMm3: 900000 })])]);
  await openStation({ timeline, answers: reviewing(['dicom/s2/a']) });
  await press('Analyse all dates');
  await settle(20);
  await enter();
  expect(chosen()).toMatch(/^Possible stone/);
  const finding = target().value;
  await choose('Liver');
  await choose(finding);
  expect(chosen()).toMatch(/^Possible stone/);
  expect(screen.getAllByText(/far too large/).length).toBeGreaterThan(0);
});

test('a reference that is registered but cannot be found in its images keeps the dates that fit', async () => {
  const identity = [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1];
  const region = { values: new Int16Array(21 ** 3), dimensions: [21, 21, 21], spacingMm: 2, originMm: [-10, -40, -60], transform: identity, registration: { status: 'identity' } };
  const timeline = timelineOf([studyOf(1, '2025-01-10', [seriesOf(1)]), studyOf(2, '2025-07-09', [seriesOf(2, { masks: [mask(2, 'Liver')] })])]);
  const { client } = await openStation({ timeline, answers: { getDicomRegion: async () => region } });
  client.getDicomImage.mockImplementation(async () => { throw apiFailure(500, 'disk full'); });
  await press('The liver over time');
  await settle(20);
  expect(screen.getByText(/^2025-01-10: .*disk full/)).toBeTruthy();
  expect(cut('2025-07-09')).toBeTruthy();
});

test('dates that cannot be placed at all are named', async () => {
  await openStation({ timeline: bare({ orientation: undefined }) });
  await enter();
  expect(screen.getAllByText('This date cannot be shown here. The reason is above.')).toHaveLength(2);
  expect(screen.getAllByText(/scanned at an angle/)).toHaveLength(2);
  cleanup();
  const { client } = await openStation({ timeline: patient() });
  client.getDicomImage.mockImplementation(async () => { throw apiFailure(500, 'disk full'); });
  await enter();
  expect(screen.getAllByText(/disk full/).length).toBeGreaterThan(1);
});
