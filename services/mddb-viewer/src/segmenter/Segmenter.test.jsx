// @vitest-environment jsdom
// The segmentation model of the operator: running it, its job, and the outlines it adds beside those of the server.
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, openStation, press, settle, stubStation, type, withFeatures } from '../../test/station-env';
import { DUODENUM, KIDNEY, MODEL, SERIES, jobOf, modelMask, outlined, segmenterAnswers, statusOf } from '../../test/segmenter-env';
import { noveltyOf, reviewOf, unusualRegion } from '../../test/review-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));
// The job is asked about when a test says so.
const waiting = vi.hoisted(() => new Set());
vi.mock('../lib/when-free', async (load) => ({ ...await load(), pause: (_seconds, signal) => new Promise((resolve) => { waiting.add(() => !signal.aborted && resolve()); }) }));

beforeEach(() => { waiting.clear(); stubStation(); });
afterEach(cleanup);

const section = () => within(screen.getByRole('region', { name: 'Segmentation model' }));
const wait = async () => {
  await act(async () => {
    const due = [...waiting];
    waiting.clear();
    due.forEach((go) => go());
  });
  await settle();
};
const refusal = (reason, patch = {}) => apiFailure(patch.status ?? 409, reason, { error: reason, reason, ...patch });

describe('without a model', () => {
  test('nothing of it is there', async () => {
    const { client } = await openStation({ timeline: outlined(false), answers: { ...withFeatures({}), getDicomSegmenter: vi.fn() } });
    expect(screen.queryByRole('region', { name: 'Segmentation model' })).toBeNull();
    expect(screen.queryByText('by the server')).toBeNull();
    expect(client.getDicomSegmenter).not.toHaveBeenCalled();
  });
});

describe('running it', () => {
  test('says which model it is, what it outlines and what leaves the server', async () => {
    await openStation({ answers: segmenterAnswers() });
    expect(section().getByText('made-up 2')).toBeTruthy();
    expect(section().getByText(/leave this server and go to the service that its operator set up/)).toBeTruthy();
    expect(section().getAllByRole('listitem', { hidden: true }).map(({ textContent }) => textContent)).toEqual(['Left kidney', 'small bowel, not stored on this server']);
    expect(section().queryByRole('button', { name: 'Outline the whole study' })).toBeNull();
  });

  test('a series: its progress, the outlines it stored and what it left out', async () => {
    let hasRun = false;
    let answer = () => jobOf('running', { state: 'running', progress: 0.4 });
    const { client } = await openStation({ timeline: outlined(false), answers: segmenterAnswers({ getDicomTimeline: async () => outlined(hasRun), getDicomSegmenterJob: async () => answer() }) });
    await press('Outline this series');
    await wait();
    expect(client.runDicomSegmenter.mock.calls[0][0]).toEqual({ collection: 'scans', key: SERIES });
    expect(section().getByRole('status').textContent).toBe('The model is working, 0 of 1 series done.');
    expect(section().getByRole('progressbar').value).toBe(0.4);
    expect(section().getByRole('button', { name: 'Outline this series' }).disabled).toBe(true);
    hasRun = true;
    answer = () => jobOf('done', { masks: [{ key: KIDNEY.key }, { key: DUODENUM.key }], notStored: [{ name: 'small_bowel', reason: 'empty', message: 'nothing was outlined' }] });
    await wait();
    expect(section().getByRole('status').textContent).toBe('The model has finished.');
    expect(section().getByText(/2 outlines stored/)).toBeTruthy();
    expect(section().getByText('small bowel: nothing was outlined')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'More about the duodenum' })).toBeTruthy();
    expect(screen.getByText('by the server, 1 other outline')).toBeTruthy();
    await press('Close', section());
    expect(section().queryByRole('status')).toBeNull();
  });

  test('a whole study, which can be cancelled', async () => {
    const timeline = outlined(false);
    timeline.studies[1].series.push({ ...timeline.studies[1].series[0], key: 'dicom/s2/b', masks: [] });
    let state = 'running';
    const { client } = await openStation({ timeline, answers: segmenterAnswers({ getDicomSegmenterJob: async () => jobOf(state) }) });
    await press('Outline the whole study');
    expect(client.runDicomSegmenter.mock.calls[0][0]).toEqual({ collection: 'scans', study: 'dicom/s2' });
    await press('Cancel the job');
    expect(client.cancelDicomSegmenterJob.mock.calls[0][0]).toEqual({ collection: 'scans', id: 'job1' });
    expect(section().getByRole('status').textContent).toBe('Cancelling…');
    state = 'cancelled';
    await wait();
    expect(section().getByRole('status').textContent).toBe('Cancelled.');
  });

  test('images that can show who it is are sent only after a second question', async () => {
    const runDicomSegmenter = vi.fn(async ({ allowRecognizable }) => {
      if (!allowRecognizable) throw refusal('recognizable');
      return jobOf('done');
    });
    await openStation({ answers: segmenterAnswers({ runDicomSegmenter }) });
    await press('Outline this series');
    await press('Send it all the same');
    expect(runDicomSegmenter.mock.calls[1][0]).toEqual({ collection: 'scans', key: SERIES, allowRecognizable: true });
    expect(section().queryByRole('button', { name: 'Send it all the same' })).toBeNull();
  });

  test('refusals say why, and the job of somebody else is followed', async () => {
    let error = refusal('noSeries', { messages: ['The one series has too few slices.'] });
    const { client } = await openStation({ answers: segmenterAnswers({ runDicomSegmenter: async () => { throw error; }, getDicomSegmenterJob: async ({ id }) => ({ ...jobOf('running'), id }) }) });
    await press('Outline this series');
    expect(section().getByText('The one series has too few slices.')).toBeTruthy();
    error = refusal('noAuth', { status: 503 });
    error.status = 403;
    await press('Outline this series');
    expect(section().getByRole('alert')).toBeTruthy();
    error = refusal('running', { job: 'theirs' });
    await press('Outline this series');
    await wait();
    expect(client.getDicomSegmenterJob.mock.calls[0][0]).toEqual({ collection: 'scans', id: 'theirs' });
    expect(section().getByRole('status').textContent).toMatch(/The model is working/);
  });

  test('a job started before is found again; one of another patient is not', async () => {
    const other = { ...jobOf('running'), id: 'other', series: [{ key: 'dicom/x/y', state: 'queued', masks: [], notStored: [] }] };
    const own = jobOf('running', { state: 'waiting' }, { series: [{ key: SERIES, state: 'done', masks: [], notStored: [] }, { key: 'dicom/gone', state: 'waiting', masks: [], notStored: [] }] });
    await openStation({ answers: segmenterAnswers({ getDicomSegmenter: async () => statusOf({ jobs: [other, own] }), getDicomSegmenterJob: async () => own }) });
    await wait();
    expect(section().getByRole('status').textContent).toBe('The model is working, 1 of 2 series done.');
    expect(section().getByText(/nothing to store/)).toBeTruthy();
    expect(section().getByText('A series')).toBeTruthy();
  });

  test('a job the server no longer knows, before and after its first answer', async () => {
    let answers = [];
    await openStation({ answers: segmenterAnswers({ getDicomSegmenterJob: async () => {
      if (answers.length === 0) throw apiFailure(404, 'gone');
      return answers.shift();
    } }) });
    await press('Outline this series');
    await wait();
    expect(section().getByRole('status').textContent).toMatch(/^The job is gone/);
    answers = [jobOf('running', { masks: [{ key: DUODENUM.key }] })];
    await press('Outline this series');
    await wait();
    await wait();
    expect(section().getByText(/1 outline stored/)).toBeTruthy();
  });

  test('leaving the page does not end the job', async () => {
    const { client } = await openStation({ answers: segmenterAnswers({ getDicomSegmenterJob: (_request, { signal }) => new Promise((_resolve, reject) => { signal.addEventListener('abort', () => reject(signal.reason)); }) }) });
    await press('Outline this series');
    await wait();
    cleanup();
    await settle();
    expect(client.getDicomSegmenterJob).toHaveBeenCalledTimes(1);
    expect(client.cancelDicomSegmenterJob).not.toHaveBeenCalled();
  });

  test('a connection that broke can be taken up again', async () => {
    let fails = true;
    await openStation({ answers: segmenterAnswers({ getDicomSegmenterJob: async () => {
      if (fails) throw apiFailure(500, 'broken');
      return jobOf('failed', { state: 'failed', message: 'The model stopped.' });
    } }) });
    await press('Outline this series');
    await wait();
    fails = false;
    await press(/again/i, section());
    await wait();
    expect(section().getByText('The model stopped.')).toBeTruthy();
    expect(section().getByRole('status').textContent).toBe('The model could not outline this.');
  });

  test('a model that does not answer, and an account that may only read', async () => {
    let answer = () => { throw refusal('notConfigured'); };
    await openStation({ readOnly: true, answers: segmenterAnswers({ getDicomSegmenter: async () => answer() }) });
    answer = () => statusOf({ ready: false, problem: 'connection refused', structures: [], jobs: [jobOf('running')] });
    await press(/again/i, section());
    expect(section().getByText(/busy or still starting/)).toBeTruthy();
    expect(section().getByText(/connection refused/)).toBeTruthy();
    expect(section().getByText(/A user with write access/)).toBeTruthy();
    expect(section().queryByRole('button', { name: /Outline|Cancel/ })).toBeNull();
  });
});

describe('its outlines', () => {
  const MORE = 'More about the left kidney';
  const list = () => within(screen.getByRole('region', { name: 'Outlines of the left kidney' }));

  test('stand beside that of the server until another is chosen', async () => {
    const setCurrentDicomMask = vi.fn(async () => ({ outlines: [{ maskKey: 'dicom/s2/a/masks/Left kidney', current: false }, { maskKey: KIDNEY.key, current: true, currentSince: 1700000001 }] }));
    await openStation({ timeline: outlined(), answers: segmenterAnswers({ setCurrentDicomMask }) });
    await press(MORE);
    expect(list().getAllByRole('listitem').map(({ textContent }) => textContent)).toEqual([expect.stringMatching(/^the server.*In use/), expect.stringMatching(/^model made-up 2.*140/)]);
    await press('Show the outline by model made-up 2', list());
    await settle();
    await press('Hide the outline by model made-up 2', list());
    await press('Show the outline by model made-up 2', list());
    await press('Use the outline by model made-up 2', list());
    expect(setCurrentDicomMask).toHaveBeenCalledWith({ collection: 'scans', mask: KIDNEY.key });
    expect(screen.getByText('by model made-up 2, 1 other outline')).toBeTruthy();
    expect(list().getAllByRole('listitem')[0].textContent).toMatch(/^model made-up 2.*In use/);
    expect(list().getByRole('button', { name: 'Show the outline by the server' })).toBeTruthy();
  });

  test('a refusal is shown, and a reader cannot choose', async () => {
    await openStation({ timeline: outlined(), answers: segmenterAnswers({ setCurrentDicomMask: async () => { throw refusal('rejected'); } }) });
    await press(MORE);
    await press('Use the outline by model made-up 2', list());
    expect(list().getByRole('alert').textContent).toBe('This outline was rejected by a clinician, so it cannot be used.');
    cleanup();
    await openStation({ readOnly: true, timeline: outlined(), answers: segmenterAnswers() });
    await press(MORE);
    expect(list().queryByRole('button', { name: /^Use/ })).toBeNull();
  });

  test('one that is out of date says so and can be neither drawn nor used', async () => {
    await openStation({ timeline: outlined(true, { stale: true, current: false }), answers: segmenterAnswers() });
    await press(MORE);
    for (const name of ['Show the outline by the server', 'Use the outline by the server']) {
      const refused = list().getByRole('button', { name });
      expect(refused.disabled).toBe(true);
      expect(document.getElementById(refused.getAttribute('aria-describedby')).textContent).toMatch(/^Out of date: the series changed/);
    }
  });

  test('the outline of the server comes back when that of the model is deleted', async () => {
    let timeline = outlined(true, { current: false });
    const { client } = await openStation({ timeline, answers: segmenterAnswers({ getDicomTimeline: async () => timeline }) });
    await press(MORE);
    timeline = outlined(false);
    await press(/^Delete/, within(screen.getByRole('region', { name: 'Organs' })));
    await press(/^Delete/, within(screen.getByRole('region', { name: 'Organs' })));
    await settle();
    expect(client.deleteDocument).toHaveBeenCalled();
    expect(screen.getAllByText('by the server').length).toBeGreaterThan(0);
  });
});

describe('its vectors', () => {
  const PART = { source: 'segmenter', model: MODEL.id, modelVersion: MODEL.version, dimension: 4 };
  const analyse = async (novelty) => {
    const reviewDicom = vi.fn(async ({ mask: key }) => reviewOf({ key, label: 'Left kidney' }, [], { novelty: noveltyOf([], novelty) }));
    const opened = await openStation({ timeline: outlined(), answers: segmenterAnswers({ reviewDicom }) });
    await type(/Compare by the vectors of/, 'segmenter');
    await press('Analyse this date');
    await settle(20);
    return { ...opened, reviewDicom };
  };

  test('can be the ones compared by', async () => {
    const sets = [{ name: 'self', structureDistances: [{ maskKey: 'dicom/s1/a/masks/Left kidney', distance: 0.12345 }, { maskKey: 'elsewhere/masks/x', distance: 0.5 }] }];
    const { reviewDicom } = await analyse({ space: PART, cubes: 0, sets });
    expect(reviewDicom.mock.calls[0][0].novelty).toEqual({ space: 'segmenter' });
    expect(screen.getAllByText('Compared by the vectors of the model made-up 2.').length).toBeGreaterThan(0);
    expect(screen.getAllByText(/^Single places were not compared/).length).toBeGreaterThan(0);
    expect(screen.getAllByText(/The organ as a whole and .*, 2025-01-10: distance 0\.123, where 0 is the same\./).length).toBeGreaterThan(0);
    expect(screen.queryByText('No unusual region was found.')).toBeNull();
  });

  test('or those of the server, which the result says as well', async () => {
    await analyse({ space: { source: 'builtin', dimension: 32 }, regions: [unusualRegion()], regionsTotal: 1 });
    expect(screen.getAllByText('Compared by the vectors of the server.').length).toBeGreaterThan(0);
  });

  test('are no choice where the model gives none', async () => {
    await openStation({ timeline: outlined(), answers: segmenterAnswers({ getDicomSegmenter: async () => statusOf({ embeddingDimension: 0 }) }) });
    expect(screen.queryByLabelText(/Compare by the vectors of/)).toBeNull();
    cleanup();
    await openStation({ timeline: outlined(), answers: segmenterAnswers({ getDicomSegmenter: async () => statusOf({ embeddingDimension: undefined }) }) });
    expect(screen.queryByLabelText(/Compare by the vectors of/)).toBeNull();
  });
});

test('a focus of an outline of the model is listed below its organ', async () => {
  const timeline = outlined(true, { current: false });
  timeline.studies[1].series[0].masks.push(modelMask('x', 'Left kidney focus 1', { key: `${SERIES}/masks/focus-left-kidney-40-25-50`, method: 'threshold', model: undefined, focus: { parentMask: KIDNEY.key, centreMm: [12, -18, -38], maxDiameterMm: 5.2, maxHu: 900 }, sizeMm: [5, 5, 5] }));
  await openStation({ timeline, answers: segmenterAnswers() });
  const row = screen.getByRole('button', { name: 'More about the left kidney' }).closest('li');
  expect(row.textContent).toMatch(/focus|dense/i);
  fireEvent.blur(row);
});
