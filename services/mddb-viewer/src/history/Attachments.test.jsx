// @vitest-environment jsdom
// Files on the entries of a patient: added and deleted on the card, given out for saving everywhere.
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, openList, openStation, press, settle, stubStation, withFeatures } from '../../test/station-env';
import { ALL_EVENTS, NOTE, cardHistory, cardOf } from '../../test/card-env';

const saveBlob = vi.hoisted(() => vi.fn());
vi.mock('@panel/lib/download', async (load) => ({ ...await load(), saveBlob }));
vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(() => { stubStation(); saveBlob.mockClear(); });
afterEach(cleanup);

const FILE = { key: 'dicom/files/1', name: 'letter.pdf', type: 'application/pdf', sizeBytes: 2000, createdBy: 'ann' };
const withFiles = (files) => (event) => (event.key === NOTE.key ? { ...event, attachments: files } : event);
const answersOf = (files, patch) => ({
  ...withFeatures({ dicomEvents: true, dicomCard: true, dicomAttachments: true }), getDicomEvents: async () => ({ events: ALL_EVENTS.map(withFiles(files())) }), getDicomCard: async () => cardOf(),
  getDicomHistory: async () => { const all = cardHistory(); return { ...all, entries: all.entries.map((entry) => (entry.event ? { ...entry, event: withFiles(files())(entry.event) } : entry)) }; },
  getDicomAttachment: async () => new Blob(['x'], { type: 'application/pdf' }), addDicomAttachment: async () => FILE, deleteDicomAttachment: async () => ({}), ...patch,
});
const note = () => within(screen.getByRole('article', { name: '2025-07-10, Note' }));
const openCard = async (answers, options) => {
  const opened = await openList({ answers, ...options });
  await press('Patient card');
  await settle(4);
  return opened;
};
const choose = async (...files) => {
  await act(async () => fireEvent.change(note().getByLabelText('Files for this entry'), { target: { files } }));
  await settle(4);
};

test('files are added one after the other; one that is refused says why and keeps those before it', async () => {
  const stored = [];
  const addDicomAttachment = vi.fn(async ({ file }) => {
    if (file.name === 'page.html') throw apiFailure(415, 'not taken');
    stored.push({ ...FILE, key: file.name, name: file.name });
  });
  await openCard(answersOf(() => stored, { addDicomAttachment }));
  const clicked = vi.spyOn(window.HTMLInputElement.prototype, 'click').mockImplementation(() => {});
  await press('Add a file', note());
  expect(clicked).toHaveBeenCalled();
  await choose(new File(['x'], 'a.pdf'), new File(['x'], 'page.html'));
  expect(addDicomAttachment.mock.calls[0][0]).toMatchObject({ collection: 'scans', event: NOTE.key });
  expect(note().getByText('a.pdf')).toBeTruthy();
  expect(note().getByRole('alert')).toBeTruthy();
});

test('a file is saved as bytes, never opened, and deleted after a question', async () => {
  let files = [FILE];
  const { client } = await openCard(answersOf(() => files));
  expect(note().getByText('PDF, 2 kB, added by ann')).toBeTruthy();
  await press('Download letter.pdf', note());
  expect(saveBlob.mock.calls[0][0]).toMatchObject({ filename: 'letter.pdf', blob: { type: 'application/octet-stream' } });
  await press('Delete letter.pdf', note());
  await press('Keep it', note());
  await press('Delete letter.pdf', note());
  files = [];
  await press('Delete for everyone: letter.pdf', note());
  expect(client.deleteDicomAttachment).toHaveBeenCalledWith({ collection: 'scans', key: FILE.key });
  expect(note().queryByText('letter.pdf')).toBeNull();
});

test('an entry with files says so before it is deleted, and takes no more than 20', async () => {
  await openCard(answersOf(() => Array.from({ length: 20 }, (_, at) => ({ ...FILE, key: `k${at}`, name: `${at}.pdf` }))));
  expect(note().queryByRole('button', { name: 'Add a file' })).toBeNull();
  await act(async () => fireEvent.click(note().getAllByRole('button', { name: 'Delete' }).at(-1)));
  expect(note().getByText(/versions and files/)).toBeTruthy();
});

test('a reader can download only, and so can everybody in the station', async () => {
  await openCard(answersOf(() => [FILE]), { readOnly: true });
  expect(note().getByRole('button', { name: 'Download letter.pdf' })).toBeTruthy();
  expect(note().queryByRole('button', { name: /Add a file|Delete/ })).toBeNull();
  cleanup();
  await openStation({ answers: answersOf(() => [FILE]) });
  const entries = within(screen.getByRole('region', { name: 'Notes and results' }));
  expect(entries.getByRole('button', { name: 'Download letter.pdf' })).toBeTruthy();
  expect(entries.queryByRole('button', { name: /Add a file|Delete letter/ })).toBeNull();
});
