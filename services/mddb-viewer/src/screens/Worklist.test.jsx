// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { apiFailure, maskOf, openList, patient, press, seriesOf, settle, stubClient, studyOf, stubStation, timelineOf, type } from '../../test/station-env';
import { resetFeatures } from '@panel/lib/features';
import SignedIn from './SignedIn';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const show = async (answers, timeline) => {
  resetFeatures();
  const client = stubClient(timeline, answers);
  render(<SignedIn title="Viewer" onEnd={vi.fn()} />);
  await settle();
  return client;
};
const dialog = () => within(screen.getByRole('dialog', { name: 'Add a study' }));
/** A file that starts like a DICOM file, or like anything else. */
const file = (name, isDicom = true) => new File([new Uint8Array(isDicom ? 128 : 4), isDicom ? 'DICM' : 'text'], name);
const stored = (n, patch = {}) => ({ key: `dicom/s2/${n}`, sliceCount: 80, hasPixels: true, importState: 'complete', ...patch });
const answerOf = (series, patch = {}) => ({ studies: [{ key: 'dicom/s2', series }], problems: [], skipped: 0, ...patch });
const choose = (label, files) => act(async () => fireEvent.change(dialog().getByLabelText(label), { target: { files } }));

describe('the worklist', () => {
  test('fills in the only collection and lists the studies, newest first', async () => {
    await openList();
    expect(screen.getByLabelText('Collection').value).toBe('scans');
    const rows = screen.getAllByRole('row').map((row) => row.textContent);
    expect(rows[1]).toMatch(/2025-07-09.*3 series.*3 in 3D/);
    expect(rows[2]).toMatch(/2025-01-10.*1 series.*2 in 3D/);
  });

  test('offers several collections and stays with the choice', async () => {
    const client = await show({ listImagingCollections: async () => [{ name: 'a', studies: 1, canWrite: true }, { name: 'b', studies: 1, canWrite: false }] });
    expect(screen.getByLabelText('Collection').value).toBe('');
    await type('Collection', 'b');
    await type('Patient ID', 'subject-1');
    await press('Show studies');
    expect(client.getDicomTimeline.mock.calls[0][0]).toMatchObject({ collection: 'b', subjectId: 'subject-1' });
    expect(client.mayWriteCollection).not.toHaveBeenCalled();
    expect(screen.queryByRole('button', { name: 'Add study' })).toBeNull();
    expect(screen.getByText(/^Your account can read this collection\./)).toBeTruthy();
  });

  test('takes a typed collection where the server lists none', async () => {
    const client = await show({ listImagingCollections: async () => null, listReadableCollections: async () => null });
    expect(screen.getByText(/^Type the name of the collection/)).toBeTruthy();
    await type('Collection', ' scans ');
    await act(async () => fireEvent.blur(screen.getByLabelText('Collection')));
    await type('Patient ID', 'subject-1');
    await press('Show studies');
    expect(client.mayWriteCollection).toHaveBeenCalled();
  });

  test('says when there is nothing to read, and when the request fails', async () => {
    await show({ listImagingCollections: async () => [], getDicomTimeline: async () => { throw apiFailure(403, 'forbidden'); } });
    expect(screen.getByText('No collection you can read holds imaging studies.')).toBeTruthy();
    await type('Collection', 'x');
    await type('Patient ID', 'y');
    await press('Show studies');
    expect(screen.getByRole('alert').textContent).toMatch(/Access refused/);
  });

  test('a patient without studies, a shortened list and a study without images', async () => {
    await openList({ timeline: timelineOf([]) });
    expect(screen.getByText(/^No studies are stored/)).toBeTruthy();
    cleanup();
    await openList({ timeline: timelineOf([studyOf(1, '2025-01-10', [seriesOf(1, { hasPixels: false })], { bodyPart: '', description: 'Follow-up' })], { truncated: true, total: 9 }) });
    expect(screen.getByText('The newest 1 of 9 studies are shown.')).toBeTruthy();
    expect(screen.getByText('No images stored')).toBeTruthy();
    expect(screen.getByText('Follow-up')).toBeTruthy();
  });

  test('says when the module is off', async () => {
    await show({ listFeatures: async () => ({ features: [{ name: 'dicom', enabled: false }] }) });
    expect(screen.getByRole('status').textContent).toMatch(/^Medical imaging is switched off/);
  });
});

describe('adding a study', () => {
  test('sends the DICOM files, says what was stored and goes on to the organs', async () => {
    const importDicom = vi.fn(async (_request, { onProgress }) => {
      onProgress(1);
      return answerOf([stored('a'), stored('c', { sliceCount: 20 }), stored('b', { hasPixels: false, reason: 'an unknown compression', sliceCount: undefined })], { problems: [{ message: 'not readable' }, { message: 'not readable' }] });
    });
    const { client } = await openList({ answers: { importDicom, getDicomTimeline: async () => patient() } });
    await press('Add study');
    expect(dialog().getByLabelText('Patient ID').readOnly).toBe(true);
    await type('Body part (optional)', 'abdomen ', dialog());
    await choose('DICOM files or a ZIP', [file('1.dcm'), file('2.dcm'), file('notes.txt', false)]);
    expect(dialog().getByText('3 files chosen')).toBeTruthy();
    await press('Add study', dialog());
    await settle(10);
    expect(importDicom.mock.calls[0][0]).toMatchObject({ collection: 'scans', subjectId: 'subject-1', bodyPart: 'ABDOMEN' });
    expect(importDicom.mock.calls[0][0].files).toHaveLength(2);
    expect(dialog().getByText('2 series with images stored.')).toBeTruthy();
    expect(dialog().getByText('0 images: an unknown compression')).toBeTruthy();
    expect(dialog().getByText('2 files: not readable')).toBeTruthy();
    expect(dialog().getByText('1 other file not sent.')).toBeTruthy();
    expect(client.getDicomTimeline).toHaveBeenCalledTimes(2);
    await press('Open the study', dialog());
    await settle();
    expect(screen.getByRole('application', { name: '2025-07-09, axial, image' })).toBeTruthy();
  });

  test('a new series opens once the list has it', async () => {
    await openList({ answers: { importDicom: async () => answerOf([stored('a')]) } });
    await press('Add study');
    await choose('Folder with DICOM files', [file('1.dcm')]);
    await press('Add study', dialog());
    await settle(10);
    await press('Extract organs', dialog());
    await settle();
    expect(screen.getByRole('region', { name: 'Extract an organ' }).textContent).toMatch(/Click inside the spleen/);
  });

  test('there is nothing to extract from a study with every organ', async () => {
    const labels = ['Left kidney', 'Right kidney', 'Spleen', 'Liver', 'Gallbladder'];
    const timeline = timelineOf([studyOf(2, '2025-07-09', [seriesOf(2, { masks: labels.map((label) => maskOf(2, label)) })])]);
    const { client } = await openList({ timeline, answers: { importDicom: async () => answerOf([stored('a')]) } });
    await press('Add study');
    await choose('DICOM files or a ZIP', [file('1.dcm')]);
    await press('Add study', dialog());
    await settle(10);
    await press('Extract organs', dialog());
    await settle();
    expect(screen.getByRole('application', { name: '2025-07-09, axial, image' })).toBeTruthy();
    expect(client.segmentDicom).not.toHaveBeenCalled();
  });

  test('takes a drop, folders included, for a new patient', async () => {
    const importDicom = vi.fn(async () => answerOf([]));
    await show({ importDicom });
    await press('Add study');
    await type('Patient ID', 'subject-9', dialog());
    const entryOf = (item) => ({ isFile: true, file: (resolve) => resolve(item) });
    const parts = [[entryOf(file('a')), entryOf(file('b'))], []];
    const folder = { isFile: false, createReader: () => ({ readEntries: (resolve) => resolve(parts.shift()) }) };
    const zone = dialog().getByText('Drop a ZIP or a folder with DICOM files here');
    await act(async () => fireEvent.dragOver(zone));
    await act(async () => fireEvent.dragLeave(zone));
    await act(async () => fireEvent.drop(zone, { dataTransfer: { items: [{ webkitGetAsEntry: () => folder }, { webkitGetAsEntry: () => null }] } }));
    expect(dialog().getByText('2 files chosen')).toBeTruthy();
    for (const name of ['Choose files', 'Choose a folder']) await press(name, dialog());
    await press('Add study', dialog());
    await settle(10);
    expect(importDicom.mock.calls[0][0]).toMatchObject({ subjectId: 'subject-9', bodyPart: undefined });
    expect(dialog().getByText('No series with images was stored.')).toBeTruthy();
    await press('Back to the list', dialog());
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  test('refuses files that are no DICOM, and shows and stops a running upload', async () => {
    let seen;
    const importDicom = vi.fn((_request, options) => new Promise(() => { seen = options; }));
    await openList({ answers: { importDicom } });
    await press('Add study');
    await choose('DICOM files or a ZIP', [file('a.txt', false)]);
    await press('Add study', dialog());
    await settle(10);
    expect(dialog().getByText(/^None of the chosen files is a DICOM file/)).toBeTruthy();
    await choose('DICOM files or a ZIP', [file('a')]);
    await press('Add study', dialog());
    await settle(10);
    expect(dialog().getByText('Sending, 0 %')).toBeTruthy();
    await act(async () => seen.onProgress(0.5));
    expect(dialog().getByText('Sending, 50 %')).toBeTruthy();
    await act(async () => seen.onProgress(1));
    expect(dialog().getByText('The server is reading the images…')).toBeTruthy();
    await act(async () => fireEvent(screen.getByRole('dialog'), new Event('cancel', { cancelable: true })));
    expect(screen.getByRole('dialog')).toBeTruthy();
    await press('Cancel', dialog());
    expect(seen.signal.aborted).toBe(true);
    await act(async () => seen.onProgress(1));
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  test.each([
    [400, 'missing required fields: collection, lang', /^None of the chosen files is a DICOM file/],
    [409, 'the study is already stored for another subject', /^This study is already stored under another patient ID/],
  ])('a refusal with %i is said in words that help', async (status, message, shown) => {
    await openList({ answers: { importDicom: async () => { throw apiFailure(status, message); } } });
    await press('Add study');
    await choose('DICOM files or a ZIP', [file('a')]);
    await press('Add study', dialog());
    await settle(10);
    expect(dialog().getByText(shown)).toBeTruthy();
    expect(dialog().queryByText(/lang|subject/)).toBeNull();
  });

  test('other refusals keep the words of the server', async () => {
    await openList({ answers: { importDicom: async () => { throw apiFailure(413, 'the upload is too large'); } } });
    await press('Add study');
    await choose('DICOM files or a ZIP', [file('a')]);
    await press('Add study', dialog());
    await settle(10);
    expect(dialog().getByText('the upload is too large')).toBeTruthy();
  });

  test('says so when the account may not write', async () => {
    await show({ listImagingCollections: async () => [{ name: 'scans', studies: 1, canWrite: false }] });
    expect(screen.getByText(/Adding studies needs write access/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Add study' })).toBeNull();
  });

  test('asks the server about write access where the list does not say', async () => {
    const client = await show({ listImagingCollections: async () => null, listReadableCollections: async () => ['scans'], mayWriteCollection: async () => false });
    await press('Add study');
    await settle();
    expect(client.mayWriteCollection).toHaveBeenCalled();
    expect(dialog().getByText(/Adding studies needs write access/)).toBeTruthy();
    await press('Close', dialog());
    expect(screen.queryByRole('dialog')).toBeNull();
  });
});
