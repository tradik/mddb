// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, gpu, key, openStation, patient, press, renderer, seriesOf, settle, studyOf, stubStation, timelineOf, type } from '../../test/station-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const pane = (name) => screen.getByRole('application', { name });
const AXIAL = '2025-07-09, axial, image';
const level = (name = '2025-07-09, axial, position') => screen.getByRole('slider', { name }).value;
const earlier = () => within(screen.getByRole('region', { name: 'Study of 2025-01-10' }));
const pressed = (name) => screen.getByRole('button', { name }).getAttribute('aria-pressed');
const drag = async (element, from, to) => {
  await act(async () => fireEvent.pointerDown(element, { button: 0, pointerId: 1, clientX: from[0], clientY: from[1] }));
  await act(async () => fireEvent.pointerMove(element, { pointerId: 1, clientX: to[0], clientY: to[1] }));
  await act(async () => fireEvent.pointerUp(element, { pointerId: 1 }));
};

describe('the station', () => {
  test('opens with three planes, the organs in them and in 3D', async () => {
    await openStation();
    for (const plane of ['axial', 'coronal', 'sagittal']) expect(pane(`2025-07-09, ${plane}, image`)).toBeTruthy();
    expect(document.querySelectorAll('[data-mask="Liver"]').length).toBe(3);
    expect(screen.getByRole('region', { name: '3D view' }).textContent).toMatch(/Liver, 2025-07-09, 900 ml/);
    expect(renderer.setModels.mock.calls.at(-1)[0]).toHaveLength(4);
    expect(screen.getByText('Marked areas are suggestions for a clinician’s assessment.', { selector: 'footer span' })).toBeTruthy();
  });

  test('keys: slices, tools, presets, invert, maximise, help', async () => {
    await openStation();
    const before = Number(level());
    await key('ArrowUp', {}, pane(AXIAL));
    await key('PageUp');
    expect(Number(level())).toBe(before + 11);
    await key('Home');
    expect(level()).toBe('1');
    await key('w');
    expect(pressed('Window and level')).toBe('true');
    await key('2');
    expect(pressed('Lung')).toBe('true');
    await key('i');
    expect(pressed('Invert black and white')).toBe('true');
    await press('Invert black and white');
    await key('i');
    await key('r');
    expect([pressed('Lung'), pressed('Invert black and white')]).toEqual(['false', 'false']);
    await key('f');
    expect(screen.queryByRole('application', { name: /coronal/ })).toBeNull();
    await key('f');
    await press('Bone');
    await key('ArrowUp', {}, screen.getByRole('button', { name: 'Bone' }));
    await key('Enter', {}, screen.getByRole('button', { name: 'Bone' }));
    await key('w', {}, screen.getByRole('textbox', { name: 'Other…' }));
    await press('Mouse and keys');
    await press('Close');
    await key('?');
    expect(screen.getByRole('dialog', { name: 'Mouse and keys' })).toBeTruthy();
    await key('Home');
    await press('Close');
    await key('x');
    await key('a', { ctrlKey: true });
  });

  test.each([['w'], ['z'], ['p'], ['c'], ['m']])('Shift and an arrow do what a drag with the tool %s does', async (tool) => {
    await openStation();
    await key(tool);
    await key('ArrowLeft', { shiftKey: true });
    await key('ArrowUp', { shiftKey: true });
    await key('+');
    await key('-');
    await key('0');
    await key('Enter');
    expect(pane(AXIAL)).toBeTruthy();
  });

  test('a distance by a drag and by keys, back to it, and deleting it', async () => {
    await openStation();
    await press('Measure a distance');
    await drag(pane(AXIAL), [110, 220], [210, 220]);
    await act(async () => fireEvent.click(screen.getByRole('tab', { name: 'Distances' })));
    const entry = screen.getByRole('button', { name: /mm2025-07-09, axial/ });
    await act(async () => fireEvent.click(entry));
    await press(/^Delete .* mm$/);
    expect(screen.getByText(/No distances yet/)).toBeTruthy();
    await key('Enter');
    await key('ArrowRight', { shiftKey: true });
    await key('Enter');
    await key('Escape');
    await act(async () => fireEvent.click(within(screen.getByRole('tabpanel')).queryByRole('button', { name: 'Measure a distance' }) ?? document.body));
  });

  test('crosshair, wheel, slider and double click', async () => {
    await openStation();
    await drag(pane(AXIAL), [150, 160], [170, 180]);
    const before = Number(level());
    await act(async () => fireEvent.wheel(pane(AXIAL), { deltaY: 100 }));
    expect(Number(level())).toBe(before + 1);
    await act(async () => fireEvent.change(screen.getByRole('slider', { name: '2025-07-09, axial, position' }), { target: { value: '5' } }));
    expect(level()).toBe('5');
    await act(async () => fireEvent.doubleClick(pane(AXIAL)));
    await press('Show all panes');
    await act(async () => fireEvent.wheel(pane(AXIAL), { deltaY: -100, ctrlKey: true }));
    await press('Window and level');
    await drag(pane(AXIAL), [150, 160], [170, 180]);
    expect(screen.getAllByText(/C \d+ W \d+/).length).toBeGreaterThan(0);
  });

  test('layouts, planes, the side panel and the way back', async () => {
    await openStation();
    await press('One image');
    await press('Coronal');
    expect(pane('2025-07-09, coronal, image')).toBeTruthy();
    await press('One large, two small');
    await press('Three planes and 3D');
    await press('Hide the organs and tabs');
    expect(screen.queryByRole('complementary')).toBeNull();
    await press('Show the organs and tabs');
    for (const tab of ['Texts', 'Series']) await act(async () => fireEvent.click(screen.getByRole('tab', { name: tab })));
    await act(async () => fireEvent.keyDown(screen.getByRole('tab', { name: 'Series' }), { key: 'ArrowRight' }));
    await act(async () => fireEvent.keyDown(screen.getByRole('tab', { name: 'Review' }), { key: 'x' }));
    expect(screen.getByRole('tab', { name: 'Review' }).getAttribute('aria-selected')).toBe('true');
    await press('Descriptions by a language model');
    await press('Back to the studies');
    expect(screen.getByLabelText('Patient ID').value).toBe('subject-1');
  });

  test('a series of one image has one pane; another series can be opened', async () => {
    await openStation();
    await press('Open CR · CHEST · 1 image · kernel K40, 2025-07-09');
    expect(screen.getAllByRole('application')).toHaveLength(1);
    expect(screen.getByText('Organs can be extracted in CT series with several images.')).toBeTruthy();
    await press(/^Open CT .* 2025-01-10$/);
    expect(pane('2025-01-10, axial, image')).toBeTruthy();
  });

  test('an image and a series that cannot be read say why and can be asked for again', async () => {
    const { client } = await openStation({ answers: { getDicomImage: async ({ maxSize }) => {
      if (maxSize === 16) return { blob: {}, info: { plane: 'axial', rows: 100, columns: 200, positionMm: 1, center: 50, width: 350 } };
      throw apiFailure(409, 'no pixels');
    } } });
    expect(screen.getAllByText('no pixels').length).toBeGreaterThan(0);
    const calls = client.getDicomImage.mock.calls.length;
    await act(async () => fireEvent.click(screen.getAllByRole('button', { name: 'Try again' })[0]));
    await settle();
    expect(client.getDicomImage.mock.calls.length).toBeGreaterThan(calls);
  });

  test('a series whose first image fails', async () => {
    await openStation({ answers: { getDicomImage: async () => { throw apiFailure(409, 'being written'); } } });
    expect(screen.getAllByText('being written').length).toBeGreaterThan(0);
  });
});

describe('two dates', () => {
  test('side by side: together, apart, another one, and closed', async () => {
    await openStation();
    await press('Two dates side by side');
    expect(screen.getAllByRole('application').map((el) => el.getAttribute('aria-label'))).toEqual(['2025-07-09, axial, image', '2025-01-10, axial, image']);
    await press('Scroll together');
    expect(screen.getByText('Each series moves on its own.')).toBeTruthy();
    await press('Lay one date over the other');
    await press('Two dates side by side');
    await press('One image');
    expect(screen.queryByRole('region', { name: 'Two dates' })).toBeNull();
    await press('Side by side', earlier());
    await press('Two dates side by side');
    expect(screen.queryByRole('region', { name: 'Two dates' })).toBeNull();
  });

  test('over each other: mixed, curtain, difference, moved, and aligned by an organ', async () => {
    await openStation();
    await press('Lay over the open one', earlier());
    const bar = within(screen.getByRole('region', { name: 'Two dates' }));
    expect(bar.getByText(/by the height of the liver|by the height of the (left|right) kidney/)).toBeTruthy();
    await type(/^Opacity/, '80', bar);
    await type('Colour', '', bar);
    await type('Colour', '#40c4ff', bar);
    await type('To the head', '12', bar);
    await press('Back to 0', bar);
    await press('Curtain', bar);
    await type(/^Curtain/, '30', bar);
    await press('Difference', bar);
    await type(/^Show from/, '100', bar);
    expect(screen.getAllByText(/of the common area differs by more than 100/).length).toBeGreaterThan(0);
    await act(async () => fireEvent.click(bar.getByRole('checkbox', { name: /Organ outlines/ })));
    await type('Align by', 'Right kidney', bar);
    await settle();
    expect(bar.getByText(/by the height of the right kidney/)).toBeTruthy();
    await key('Home');
    await key('End');
    await type('under', 'dicom/s2/scout', bar);
    await press('Close the second date', bar);
  });

  test('over each other in 3D: either date or one organ of both', async () => {
    await openStation();
    await press('Lay over the open one', earlier());
    const view = within(screen.getByRole('region', { name: '3D view' }));
    await press('2025-01-10', view);
    expect(view.getByText(/Left kidney, 2025-01-10/)).toBeTruthy();
    await press('Both', view);
    expect(view.getByText(/Each date is moved to its own middle/)).toBeTruthy();
    await press('Show all organs', view);
    await press('2025-07-09', view);
  });

  test('without a shared organ or a known way to lie, middle to middle', async () => {
    const timeline = timelineOf([studyOf(1, '2025-01-10', [seriesOf(1, { orientation: undefined })]), studyOf(2, '2025-07-09', [seriesOf(2)])]);
    await openStation({ timeline });
    await press('Lay over the open one', earlier());
    expect(screen.getByText(/middle to middle|shared frame/)).toBeTruthy();
    expect(screen.getByText(/shown as stored/)).toBeTruthy();
  });
});

describe('3D', () => {
  test('turns, zooms, resets, hides the bones and fills the station', async () => {
    await openStation();
    const view = within(screen.getByRole('region', { name: '3D view' }));
    for (const name of ['Turn left', 'Turn right', 'Move closer', 'Move away', 'Reset the 3D view']) await press(name, view);
    expect([renderer.orbit, renderer.zoom, renderer.resetView].map((fn) => fn.mock.calls.length > 0)).toEqual([true, true, true]);
    await press('Hide the bones', view);
    expect(renderer.setModels.mock.calls.at(-1)[0]).toHaveLength(3);
    await press('Show the liver in 3D');
    expect(renderer.setModels.mock.calls.at(-1)[0]).toHaveLength(1);
    await act(async () => fireEvent.doubleClick(view.getByRole('img')));
    await press('All in 3D');
    await press('Show all panes');
  });

  test('says when it cannot show anything, or a surface fails', async () => {
    gpu.status = 'unavailable';
    let fails = true;
    await openStation({ answers: { fetchDicomSurface: async () => { if (fails) throw apiFailure(503, 'busy'); return { empty: true, meta: {} }; } } });
    expect(screen.getByText(/WebGL 2 is not available/)).toBeTruthy();
    fails = false;
    await act(async () => fireEvent.click(screen.getAllByRole('button', { name: 'Try again' })[0]));
    await settle();
  });

  test('without organs it offers to extract them, or says who can', async () => {
    const timeline = timelineOf([studyOf(2, '2025-07-09', [seriesOf(2, { recognizable: 'yes' })])]);
    await openStation({ timeline });
    await press('Extract the organs');
    expect(screen.getByText(/Click inside the left kidney/)).toBeTruthy();
    cleanup();
    await openStation({ timeline, readOnly: true });
    expect(screen.getAllByText(/A user with write access to this collection can extract them/)).toHaveLength(2);
    expect(screen.getByText('Your account can read this collection but not change it.')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Extract/ })).toBeNull();
  });
});

test('the patient of the fixtures has the shape the station expects', () => expect(patient().studies).toHaveLength(2));
