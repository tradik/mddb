// @vitest-environment jsdom
// The viewer: how it opens and closes, the linked planes, the tools, the
// window and the list of series. Its other suites are ImagingViewerBeside and
// ImagingViewerAnswers.
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { imageInfo, seriesOf, studyOf, timelineOf } from '../../test/imaging-fixtures.js';
import { answerImage, stubViewerEnv } from '../../test/viewer-env.js';

vi.mock('../lib/mddb-client', () => ({
  default: { getDicomImage: vi.fn(), measureDicom: vi.fn(), listFeatures: vi.fn(async () => ({ features: [] })), dicomSurfaceUrl: ({ key }) => key, fetchDicomSurface: vi.fn() },
}));

const { default: client } = await import('../lib/mddb-client');
const { default: ImagingWorkspace } = await import('./ImagingWorkspace');

const COUNTS = { 'dicom/s1/a': 80, 'dicom/s2/a': 40 };
let env;
const settle = (ms = 400) => act(() => vi.advanceTimersByTimeAsync(ms));
const studies = (first = {}, second = {}) => [
  studyOf(1, '2025-01-10', [seriesOf(1, first), seriesOf(9, { hasPixels: false, sliceCount: 2, description: 'Report' })]),
  studyOf(2, '2025-07-09', [seriesOf(2, { sliceCount: 40, ...second })]),
];
const viewer = () => screen.getByRole('dialog', { name: 'Studies of subject-1' });
const button = (name) => within(viewer()).getByRole('button', { name });
const press = (name) => act(async () => fireEvent.click(button(name)));
const pane = (name) => screen.getByRole('application', { name: `${name} image` });
const slider = (name) => screen.getByRole('slider', { name: `${name}, position` });
const sliders = (...names) => names.map((name) => slider(name).value);
const point = (type, name, x, y) => fireEvent(pane(name), new PointerEvent(type, { pointerId: 1, clientX: x + 10, clientY: y + 20, bubbles: true }));
const position = (date = '2025-01-10') => screen.getByLabelText(`Position, ${date}`).textContent;
const imageCalls = (plane) => client.getDicomImage.mock.calls.map(([request]) => request).filter((r) => r.plane === plane && !r.maxSize);
const open = async (list = studies(), date = '2025-01-10') => {
  render(<ImagingWorkspace timeline={timelineOf(list)} />);
  const opener = screen.getByRole('button', { name: `Open study ${date} in viewer` });
  opener.focus();
  fireEvent.click(opener);
  await settle();
};

beforeEach(() => {
  vi.useFakeTimers();
  env = stubViewerEnv();
  vi.mocked(client.getDicomImage).mockReset().mockImplementation(answerImage(COUNTS));
  vi.mocked(client.measureDicom).mockReset().mockResolvedValue({ statistics: { mean: 43 }, unit: 'HU' });
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe('opening and closing', () => {
  test('covers the panel and gives the focus back', async () => {
    const root = document.createElement('div');
    root.id = 'root';
    document.body.append(root);
    await open();
    expect(root.hasAttribute('inert')).toBe(true);
    expect(document.activeElement.textContent).toBe('Studies of subject-1');
    expect(screen.queryByRole('button', { name: 'Full screen' })).toBeNull(); // not every browser can
    fireEvent.click(screen.getByRole('button', { name: 'Close viewer' }));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(root.hasAttribute('inert')).toBe(false);
    expect(document.activeElement.textContent).toBe('Open study in viewer');
    root.remove();
  });

  test('fills the screen on request', async () => {
    const element = { requestFullscreen: vi.fn(), exitFullscreen: vi.fn(), current: null };
    Object.defineProperties(document, {
      fullscreenEnabled: { value: true, configurable: true },
      fullscreenElement: { get: () => element.current, configurable: true },
      exitFullscreen: { value: element.exitFullscreen, configurable: true },
    });
    Element.prototype.requestFullscreen = element.requestFullscreen;
    await open();
    await press('Full screen');
    expect(element.requestFullscreen.mock.contexts).toEqual([viewer().firstElementChild]);
    expect(element.requestFullscreen.mock.contexts[0].matches('dialog')).toBe(false); // a browser refuses that element
    element.current = viewer().firstElementChild;
    fireEvent(document, new Event('fullscreenchange'));
    expect(button('Full screen').getAttribute('aria-pressed')).toBe('true');
    await press('Full screen');
    expect(element.exitFullscreen).toHaveBeenCalled();
    for (const name of ['fullscreenEnabled', 'fullscreenElement', 'exitFullscreen']) delete document[name];
    delete Element.prototype.requestFullscreen;
  });
});

describe('three linked planes', () => {
  test('open in the middle, in true proportions, with the sides of the patient', async () => {
    await open();
    expect(sliders('Axial', 'Coronal', 'Sagittal')).toEqual(['41', '51', '101']);
    const picture = screen.getByRole('img', { name: 'Coronal image 51 of 100, window 50/350' });
    expect(['Axial', 'Coronal', 'Sagittal'].map((name) => pane(name).tabIndex)).toEqual([0, 0, 0]);
    expect(picture.style).toMatchObject({ width: '400px', height: '200px', top: '100px' }); // 160 × 80 mm
    expect([...pane('Coronal').querySelectorAll('span[aria-hidden]')].map((s) => s.textContent)).toEqual(['R', 'L', 'H', 'F']);
    expect([...picture.nextSibling.querySelectorAll('path')].map((p) => p.getAttribute('stroke'))).toEqual(['black', '#f472b6', 'black', '#fbbf24']);
    expect(screen.getByRole('region', { name: '3D surface' })).toBeTruthy();
  });

  test('a click in one plane moves the other two', async () => {
    await open();
    point('pointerdown', 'Coronal', 100, 150); // a quarter across, a quarter down
    point('pointerup', 'Coronal', 100, 150);
    expect(sliders('Axial', 'Coronal', 'Sagittal')).toEqual(['61', '51', '51']);
    await settle();
    expect(screen.getByRole('img', { name: /^Axial image 61 of 80/ })).toBeTruthy();
    expect(position()).toBe('Study2025-01-10Slice, row, column61/80, 51/100, 51/200From the first voxel60, 40, 40 mmSlice position-20 mmValue at the crosshairValue 43 HU');
    expect(client.measureDicom.mock.calls.at(-1)[0]).toEqual({
      collection: 'scans', key: 'dicom/s1/a', slices: { start: 60, end: 61 }, box: { rows: { start: 50, end: 51 }, columns: { start: 50, end: 51 } },
    });
  });

  test('a click before the first picture does nothing', async () => {
    vi.mocked(client.getDicomImage).mockImplementation((request) => (request.maxSize ? answerImage(COUNTS)(request) : new Promise(() => {})));
    await open();
    point('pointerdown', 'Axial', 10, 10);
    expect(sliders('Axial', 'Coronal', 'Sagittal')).toEqual(['41', '51', '101']);
    expect(screen.getAllByRole('status', { name: 'Loading image' })).toHaveLength(3);
  });

  test('wheel, slider and keys move one plane, and neighbours are there already', async () => {
    await open();
    expect(imageCalls('axial').map(({ index }) => index).sort((a, b) => a - b)).toEqual([34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46]);
    fireEvent.wheel(pane('Axial'), { deltaY: 200 });
    expect(slider('Axial').value).toBe('43');
    expect(screen.getByRole('img', { name: /^Axial image 43 of 80/ })).toBeTruthy(); // without waiting
    fireEvent.change(slider('Axial'), { target: { value: '1' } });
    fireEvent.keyDown(pane('Sagittal'), { key: 'End' });
    expect(sliders('Axial', 'Coronal', 'Sagittal')).toEqual(['1', '51', '200']);
  });

  test('the picture before stays, marked, until the next one is there', async () => {
    await open();
    let arrive;
    vi.mocked(client.getDicomImage).mockImplementation(() => new Promise((resolve) => { arrive = () => resolve({ blob: imageInfo({ index: 0 }), info: imageInfo({ index: 0 }) }); }));
    fireEvent.keyDown(pane('Axial'), { key: 'Home' });
    expect(screen.getByRole('img', { name: /^Axial image 41 of 80/ })).toBeTruthy();
    expect(screen.getByRole('status', { name: 'Loading image' })).toBeTruthy();
    await act(async () => arrive());
    expect(screen.getByRole('img', { name: /^Axial image 1 of 80/ })).toBeTruthy();
    expect(screen.queryByRole('status', { name: 'Loading image' })).toBeNull();
  });

  test('one plane or the 3D surface alone, and back', async () => {
    await open();
    await press('Show only coronal');
    expect(screen.getAllByRole('application')).toHaveLength(1);
    expect(screen.queryByRole('region', { name: '3D surface' })).toBeNull();
    fireEvent.keyDown(pane('Coronal'), { key: 'm' });
    expect(screen.getAllByRole('application')).toHaveLength(3);
    await press('Show only 3D');
    expect(screen.queryByRole('application')).toBeNull();
    await press('Show all panes');
    expect(screen.getAllByRole('application')).toHaveLength(3);
  });

  test('one image alone has one plane and no 3D surface', async () => {
    await open(studies({ sliceCount: 1, modality: 'DX', calibrated: false, pixelSpacing: undefined, orientation: undefined }));
    expect(screen.getAllByRole('application')).toHaveLength(1);
    expect(slider('Axial').disabled).toBe(true);
    expect(within(viewer()).queryByRole('button', { name: /only/ })).toBeNull();
    expect(screen.queryByRole('region', { name: '3D surface' })).toBeNull();
    expect(position()).toContain('0, —, — mm');
  });
});

describe('the reading layout', () => {
  const letters = (name) => [...pane(name).querySelectorAll('span[aria-hidden]')].map((s) => s.textContent).join('');

  test('a series stored turned by half a circle is turned back, and clicks still find the voxel', async () => {
    await open(studies({ orientation: [-1, 0, 0, 0, -1, 0] }));
    expect(['Axial', 'Coronal', 'Sagittal'].map(letters)).toEqual(['RLAP', 'RLHF', 'APHF']);
    expect(env.setTransform.mock.calls).toEqual(expect.arrayContaining([[-1, 0, 0, -1, 100, 50], [-1, 0, 0, 1, 100, 0], [-1, 0, 0, 1, 50, 0]]));
    point('pointerdown', 'Axial', 101, 151); // a quarter across and down, counted from the other corner of the stored slice
    expect(sliders('Axial', 'Coronal', 'Sagittal')).toEqual(['41', '75', '150']);
    expect(screen.queryByText(/shown as stored/)).toBeNull();
  });

  test('an oblique series is shown as stored, without letters, and the viewer says so', async () => {
    await open(studies({ orientation: [0.8, 0.6, 0, -0.6, 0.8, 0] }));
    expect(letters('Axial')).toBe('');
    expect(screen.getByText(/^The series of 2025-01-10 is shown as stored, without side letters, because it was scanned at an angle/)).toBeTruthy();
  });
});

describe('the tools', () => {
  test('one is in use; a key chooses another', async () => {
    await open();
    expect(button('Crosshair').getAttribute('aria-pressed')).toBe('true');
    await press('Pan');
    expect([button('Crosshair'), button('Pan')].map((b) => b.getAttribute('aria-pressed'))).toEqual(['false', 'true']);
    fireEvent.keyDown(pane('Axial'), { key: 'z' });
    expect(button('Zoom').getAttribute('aria-pressed')).toBe('true');
    expect(screen.getByText('Page Up, Page Down')).toBeTruthy(); // the help lists the keys
  });

  test('a window drag applies to every plane, zoom to its own; Reset puts both back', async () => {
    await open();
    await press('Window');
    point('pointerdown', 'Axial', 0, 0);
    point('pointermove', 'Axial', 50, 10);
    point('pointerup', 'Axial', 50, 10);
    fireEvent.keyDown(pane('Coronal'), { key: '+' });
    await settle();
    expect(imageCalls('sagittal').at(-1)).toMatchObject({ center: 60, width: 400 });
    expect(screen.getByLabelText('Window width').value).toBe('400');
    const width = (plane) => screen.getByRole('img', { name: new RegExp(`^${plane}`) }).style.width;
    expect([width('Axial'), width('Coronal')]).toEqual(['400px', '500px']);
    await press('Reset');
    await settle();
    expect(width('Coronal')).toBe('400px');
    expect(screen.getByRole('img', { name: /^Sagittal.*window 50\/350$/ })).toBeTruthy(); // kept from before
  });
});

describe('the window fields', () => {
  const field = (name) => screen.getByLabelText(name);
  const type = (name, value) => fireEvent.change(field(name), { target: { value } });

  test('start with the stored one; a preset replaces it and back', async () => {
    await open();
    expect([field('Window centre').value, field('Window width').value]).toEqual(['50', '350']);
    await press('Lung -600/1500');
    await settle();
    expect(imageCalls('axial').at(-1)).toMatchObject({ center: -600, width: 1500 });
    expect(button('Lung -600/1500').getAttribute('aria-pressed')).toBe('true');
    expect(field('Window centre').value).toBe('-600');
    await press('Stored window');
    expect(field('Window centre').value).toBe('50');
  });

  test('typed numbers apply when both are valid', async () => {
    await open();
    for (const [name, value] of [['Window width', '0'], ['Window width', ''], ['Window centre', ''], ['Window width', '99999999']]) {
      type(name, value);
      expect(within(viewer()).getByRole('alert').textContent).toContain('width of at least 1');
      expect(field(name).getAttribute('aria-invalid')).toBe('true');
    }
    type('Window centre', '20');
    type('Window width', '80');
    expect(within(viewer()).queryByRole('alert')).toBeNull();
    await settle();
    expect(imageCalls('axial').at(-1)).toMatchObject({ center: 20, width: 80 });
  });

  test('uncalibrated values have the stored window only', async () => {
    await open(studies({ calibrated: false }));
    expect(within(within(viewer()).getByRole('group', { name: 'Window' })).getAllByRole('button')).toHaveLength(1);
  });
});

describe('the series list', () => {
  test('names every series by study; one without images cannot be opened and says why', async () => {
    await open();
    const list = within(screen.getByRole('navigation', { name: 'Series' }));
    expect(list.getAllByRole('heading').map((h) => h.textContent)).toEqual(['2025-01-10 CHEST', '2025-07-09 CHEST']);
    expect(button('Open Report, 2025-01-10, 2 slices, No images stored').disabled).toBe(true);
    await press(/^Open CT.*2025-07-09/);
    await settle();
    expect(slider('Axial').value).toBe('21');
    expect(button(/^Open CT.*2025-07-09/).getAttribute('aria-pressed')).toBe('true');
  });

  test('with one series there is nothing to compare with', async () => {
    await open(studies().slice(0, 1));
    fireEvent.click(screen.getByRole('tab', { name: 'Compare' }));
    expect(screen.getByText(/no second series with images/)).toBeTruthy();
    cleanup();
    await open();
    fireEvent.click(screen.getByRole('tab', { name: 'Compare' }));
    expect(within(viewer()).getByRole('region', { name: 'Compare dates' })).toBeTruthy();
  });
});
