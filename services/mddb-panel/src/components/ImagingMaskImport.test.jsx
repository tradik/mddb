// @vitest-environment jsdom
// ImagingMaskImport: the label rows, the file, and what the server stored.
import { test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { apiFailure, maskOf, seriesOf } from '../../test/imaging-fixtures.js';

vi.mock('../lib/mddb-client', () => ({ default: { importDicomMask: vi.fn() } }));

const { default: client } = await import('../lib/mddb-client');
const { default: ImagingMaskImport } = await import('./ImagingMaskImport');

const file = new File(['ab'], 'labels.raw');
const onImported = vi.fn();
const change = (label, value) => fireEvent.change(screen.getByLabelText(label), { target: { value } });
const pick = (files) => fireEvent.change(screen.getByLabelText('Mask file'), { target: { files } });
const button = () => screen.getByRole('button', { name: 'Import mask' });
// jsdom does not see files set by a test, so its form check would stop a click.
const submit = () => act(async () => fireEvent.submit(button().form));

beforeEach(() => {
  onImported.mockReset();
  vi.mocked(client.importDicomMask).mockReset().mockResolvedValue({
    masks: [maskOf(1, 'left', { method: 'imported' })], problems: [{ value: 2, label: 'right', message: 'no voxel has this value' }],
  });
  render(<ImagingMaskImport collection="scans" onImported={onImported}
    seriesList={[{ ...seriesOf(1), studyDate: '2025-01-10' }, { ...seriesOf(2), studyDate: '2025-07-09' }]} />);
});
afterEach(cleanup);

test('sends the label map and the file, and shows what was stored and what not', async () => {
  expect(screen.queryByRole('button', { name: 'Remove label 1' })).toBeNull();
  change('Series of the mask', 'dicom/s1/a');
  change('Label 1', ' left ');
  fireEvent.click(screen.getByRole('button', { name: 'Add a label' }));
  change('Value 2', '02');
  change('Label 2', 'right');
  expect(button().disabled).toBe(true);
  pick([file]);
  await submit();
  expect(client.importDicomMask).toHaveBeenCalledWith({ collection: 'scans', key: 'dicom/s1/a', labels: { 1: 'left', 2: 'right' }, file });
  expect(onImported).toHaveBeenCalledWith('dicom/s1/a', [expect.objectContaining({ label: 'left' })]);
  expect(screen.getByText('Masks stored as candidates for review: 1')).toBeTruthy();
  expect(screen.getByText('An imported mask')).toBeTruthy();
  expect(within(screen.getByRole('list', { name: 'Not stored' })).getByRole('listitem').textContent).toBe('Value 2, right: no voxel has this value');
});

test('rows can be removed; a value has one label', async () => {
  client.importDicomMask.mockResolvedValue({ masks: [], problems: [] });
  change('Label 1', 'left');
  pick([file]);
  fireEvent.click(screen.getByRole('button', { name: 'Add a label' }));
  change('Label 2', 'right');
  change('Value 2', '1');
  expect(screen.getByText('Each value can have one label only.')).toBeTruthy();
  expect(button().disabled).toBe(true);
  fireEvent.click(screen.getByRole('button', { name: 'Remove label 2' }));
  expect(document.activeElement.textContent).toBe('Add a label');
  await submit();
  expect(client.importDicomMask.mock.calls[0][0]).toMatchObject({ key: 'dicom/s2/a', labels: { 1: 'left' } });
  expect(screen.queryByRole('list', { name: 'Not stored' })).toBeNull();
  pick([]);
  expect(button().disabled).toBe(true);
});

test('shows a running import and a refusal', async () => {
  let refuse;
  client.importDicomMask.mockReturnValue(new Promise((_, reject) => { refuse = reject; }));
  change('Label 1', 'left');
  pick([file]);
  await submit();
  expect(screen.getByRole('button', { name: 'Importing…' }).disabled).toBe(true);
  await act(async () => refuse(apiFailure(400, 'the file has the wrong size')));
  expect(screen.getByRole('alert').textContent).toBe('The server did not accept these valuesthe file has the wrong size');
  expect(onImported).not.toHaveBeenCalled();
});
