/* global window */
// A station on made-up studies: the client answers from memory, and what jsdom
// lacks (a 2D canvas that keeps nothing but gives pixels, WebGL, dialogs) is
// stubbed. Every pane is 400 × 400 pixels.
import { expect, vi } from 'vitest';
import { act, fireEvent, render, screen } from '@testing-library/react';
import { apiFailure, maskOf, seriesOf, studyOf, timelineOf } from '@panel-test/imaging-fixtures.js';
import { answerImage, stubViewerEnv } from '@panel-test/viewer-env.js';
import mddbClient from '@panel/lib/mddb-client';
import { resetFeatures } from '@panel/lib/features';
import { ORGANS } from '../src/lib/organs';
import SignedIn from '../src/screens/SignedIn';
import { gpu } from './mesh-stub';

export { gpu, renderer } from './mesh-stub';
export { answerImage, apiFailure, maskOf, seriesOf, studyOf, timelineOf };

const ORIGIN = [10, -20, -40];
/** A box as an organ: 40 mm wide, 24 mm deep and 30 mm high around `centre`, in the scanner's millimetres. */
export function boxMesh(centre = ORIGIN, half = [20, 12, 15]) {
  const corners = Array.from({ length: 8 }, (_, i) => [0, 1, 2].map((axis) => (centre[axis] + ((i >> axis) & 1 ? 1 : -1) * half[axis]) / 1000));
  const sides = [[0, 1, 3, 2], [4, 6, 7, 5], [0, 4, 5, 1], [2, 3, 7, 6], [0, 2, 6, 4], [1, 5, 7, 3]];
  // A ring of vertices at the height of the middle, as a real surface has at every height.
  const ring = [0, 1, 2, 3].map((i) => [corners[i][0], corners[i][1], centre[2] / 1000]);
  return {
    positions: new Float32Array([...corners, ...ring].flat()), normals: new Float32Array(36), indices: new Uint32Array(sides.flatMap(([a, b, c, d]) => [a, b, c, a, c, d])),
    bounds: { min: corners[0], max: corners[7] }, meta: {},
  };
}

/** Pixels with a white frame in the middle, which serves as an outline, on an even grey. */
export function pixels(width, height) {
  const data = new Uint8ClampedArray(width * height * 4);
  for (let y = 0; y < height; y += 1) {
    for (let x = 0; x < width; x += 1) {
      const [left, right, top, bottom] = [Math.floor(width * 0.4), Math.floor(width * 0.6), Math.floor(height * 0.4), Math.floor(height * 0.6)];
      const isIn = x >= left && x <= right && y >= top && y <= bottom;
      const isFrame = isIn && (x === left || x === right || y === top || y === bottom);
      data.set([isFrame ? 255 : 90, 0, 0, 255], (y * width + x) * 4);
    }
  }
  return data;
}

/** Dialogs with the focus of a browser: it goes into the window, and back only when that is closed while still on the page. */
function stubDialogs() {
  const openers = new WeakMap();
  window.HTMLDialogElement.prototype.showModal = function showModal() {
    openers.set(this, document.activeElement);
    this.open = true;
    this.querySelector('button:enabled')?.focus();
  };
  window.HTMLDialogElement.prototype.close = function close() {
    this.open = false;
    if (this.isConnected) openers.get(this)?.focus();
  };
}

export function stubStation() {
  stubViewerEnv();
  gpu.status = 'ready';
  vi.spyOn(window.HTMLCanvasElement.prototype, 'getContext').mockImplementation((kind) => (kind === '2d' ? {
    drawImage: vi.fn(), setTransform: vi.fn(), resetTransform: vi.fn(), transform: vi.fn(), clearRect: vi.fn(), fillRect: vi.fn(), putImageData: vi.fn(),
    getImageData: (_x, _y, width, height) => ({ width, height, data: pixels(width, height) }),
    createImageData: (width, height) => ({ width, height, data: new Uint8ClampedArray(width * height * 4) }),
  } : null));
  stubDialogs();
  // The settings of the viewer: none, as of a server that does not have them.
  vi.stubGlobal('fetch', vi.fn(async () => ({ ok: false, status: 404 })));
  vi.spyOn(console, 'error').mockImplementation(() => {});
}

export const mask = (n, label, patch = {}) => maskOf(n, label, { volumeMm3: 100000 - n * 20000, ...patch });

/** Two CT studies with two kidneys each, the second also with a liver, and an X-ray image. */
export const patient = (patch = {}) => timelineOf([
  studyOf(1, '2025-01-10', [seriesOf(1, { masks: [mask(1, 'Left kidney'), mask(1, 'Right kidney')] })]),
  studyOf(2, '2025-07-09', [
    seriesOf(2, { frameOfReferenceUid: 'f2', masks: [mask(2, 'Left kidney'), mask(2, 'Right kidney'), mask(2, 'Liver', { volumeMm3: 900000 })] }),
    seriesOf(2, { key: 'dicom/s2/scout', sliceCount: 1, modality: 'CR', calibrated: false }),
    seriesOf(2, { key: 'dicom/s2/empty', hasPixels: false }),
  ]),
], patch);

/** Answers of the client by method; a test replaces those it is about. */
export function stubClient(timeline = patient(), answers = {}) {
  const server = {
    getMe: async () => ({ username: 'ann' }),
    listFeatures: async () => ({ features: [{ name: 'dicom', enabled: true }] }),
    listImagingCollections: async () => [{ name: 'scans', studies: 2, canWrite: true }],
    search: async () => ({ documents: [{ meta: { subjectId: ['subject-1'] } }], totalCount: 1 }),
    getDicomTimeline: async () => timeline,
    mayWriteCollection: async () => true,
    getDicomImage: async (request) => {
      const counts = Object.fromEntries(timeline.studies.flatMap(({ series }) => series.map(({ key, sliceCount }) => [key, sliceCount])));
      return answerImage(counts)(request);
    },
    // A server that does not register the dates; registration has its own tests.
    getDicomRegion: async () => { throw apiFailure(404, 'not found'); },
    fetchDicomSurface: async () => boxMesh(),
    measureDicom: async () => ({ statistics: { mean: 30, stdDev: 9, min: -10, max: 80, count: 1000 } }),
    getDocument: async () => ({ meta: { seeds: ['40,25,50'] } }),
    segmentDicom: async ({ key, organ, label = ORGANS.find(({ name }) => name === organ).label }) => ({ ...maskOf(1, label, { key: `${key}/masks/${label}`, volumeMm3: 120000 }) }),
    deleteDocument: async () => ({}),
    addDocument: async () => ({}),
    getDicomExplanations: async () => [],
    compareDicom: async () => ({ summary: { statement: 'Two dates.', caveats: ['Outlined separately.'] }, points: [] }),
    ...answers,
  };
  return Object.fromEntries(Object.entries(server).map(([name, answer]) => [name, vi.spyOn(mddbClient, name).mockImplementation(answer)]));
}

export const withFeatures = (flags) => ({ listFeatures: async () => ({ features: [{ name: 'dicom', enabled: true }], ...flags }) });

/** Lets answers arrive and what waits for them. */
export const settle = async (rounds = 6) => {
  for (let i = 0; i < rounds; i += 1) await act(async () => new Promise((resolve) => { setTimeout(resolve, 0); }));
};
export const press = async (name, within = screen) => {
  await act(async () => fireEvent.click(within.getByRole('button', { name })));
  await settle(3);
};
/** Opens the dialog `title` with the button `name`, closes it with Escape and expects the focus on that button again. */
export const expectFocusBack = async (name, title, within = screen) => {
  const opener = within.getByRole('button', { name });
  opener.focus();
  await press(name, within);
  const dialog = screen.getByRole('dialog', { name: title });
  expect(dialog.contains(document.activeElement)).toBe(true);
  await act(async () => fireEvent(dialog, new Event('cancel', { cancelable: true })));
  expect(screen.queryByRole('dialog', { name: title })).toBeNull();
  expect(document.activeElement).toBe(opener);
};
export const type = (label, value, within = screen) => act(async () => fireEvent.change(within.getByLabelText(label), { target: { value } }));
export const key = (name, options = {}, target = document.body) => act(async () => fireEvent.keyDown(target, { key: name, ...options }));

/** The signed-in app with the list of the patient on screen. */
export async function openList({ timeline, answers, readOnly = false } = {}) {
  resetFeatures();
  const client = stubClient(timeline, { ...(readOnly && { listImagingCollections: async () => [{ name: 'scans', canWrite: false }] }), ...answers });
  const onEnd = vi.fn();
  render(<SignedIn title="Viewer" onEnd={onEnd} />);
  await settle();
  await type('Patient ID', 'subject-1');
  await press('Show studies');
  return { client, onEnd };
}

/** The station with the newest study open, or the one of `date`. */
export async function openStation(options = {}) {
  const opened = await openList(options);
  await press(`Open the study of ${options.date ?? '2025-07-09'}`);
  await settle();
  return opened;
}
