// @vitest-environment jsdom
// Machine-written descriptions: how they are labelled, asked for, refused and
// deleted. The model's text is shown as text, never as markup.
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { apiFailure, descriptionOf, seriesOf } from '../../test/imaging-fixtures.js';

vi.mock('../lib/mddb-client', () => ({ default: { listFeatures: vi.fn(), describeDicom: vi.fn(), deleteDocument: vi.fn() } }));

const { default: client } = await import('../lib/mddb-client');
const { resetFeatures } = await import('../lib/features');
const { default: ImagingDescriptions } = await import('./ImagingDescriptions');

const LABEL = 'Written by a language model from selected images. A draft for review by a qualified person, not a diagnosis.';
const actions = { add: vi.fn(), remove: vi.fn() };
const change = (label, value) => fireEvent.change(screen.getByLabelText(label), { target: { value } });
const press = (name) => act(async () => fireEvent.click(screen.getByRole('button', { name })));
const sent = () => client.describeDicom.mock.calls.at(-1)[0];
const open = (descriptions = [], props = {}) => act(async () => render(
  <ImagingDescriptions collection="scans" series={{ ...seriesOf(2, { sliceCount: 60, descriptions }), studyDate: '2025-07-09' }} slice={29} window={{}} actions={actions} {...props} />));

beforeEach(() => {
  resetFeatures();
  for (const fn of [...Object.values(actions), ...Object.values(client)]) vi.mocked(fn).mockReset();
  client.listFeatures.mockResolvedValue({ features: [], dicomDescribe: true });
  client.describeDicom.mockResolvedValue({ description: descriptionOf('new') });
  client.deleteDocument.mockResolvedValue({});
});
afterEach(cleanup);

describe('stored descriptions', () => {
  test('newest first, each with the label, the slices, the model and the date', async () => {
    await open([descriptionOf('old', { stale: true }), descriptionOf('young', { text: 'See <b>this</b>\n[link](http://x)', warning: 'Text may be burned in.' })]);
    const [young, old] = screen.getAllByRole('listitem').map((li) => within(li));
    for (const item of [young, old]) {
      expect(item.getByText(LABEL)).toBeTruthy();
      expect(item.getByText('Machine-written.')).toBeTruthy();
      for (const fact of ['10, 30', '40/400', 'model-x', 'candidate']) expect(item.getByText(fact)).toBeTruthy();
      expect(item.getByText(/Jun 2025/)).toBeTruthy();
    }
    const text = young.getByText(/See <b>this<\/b>/);
    expect([text.children.length, text.lang]).toEqual([0, 'en']);
    expect(young.getByText('Text may be burned in.')).toBeTruthy();
    expect([young.queryByText(/Out of date/), old.queryByText(/Out of date/) !== null]).toEqual([null, true]);
  });

  test('a side named in the text is not reliable unless the model saw the reading layout', async () => {
    await open([descriptionOf('laid out'), descriptionOf('as stored', { orientation: 'unknown' }), descriptionOf('silent', { orientation: undefined })]);
    const warned = screen.getAllByRole('listitem').filter((li) => /Do not rely on left or right/.test(li.textContent));
    expect(warned.map((li) => li.querySelector('p[lang]').textContent).sort()).toEqual(['Text as stored', 'Text silent']);
  });

  test('without the feature nothing can be asked for, and the stored ones stay', async () => {
    client.listFeatures.mockResolvedValue({ features: [] });
    await open([descriptionOf('old')]);
    expect(screen.queryByRole('button', { name: 'Generate description' })).toBeNull();
    expect(screen.getByText(/This server does not write descriptions/)).toBeTruthy();
    expect(screen.getByText('Text old')).toBeTruthy();
  });

  test('one is deleted after a question', async () => {
    await open([descriptionOf('old')]);
    await press(/^Delete the description of/);
    await press('Cancel');
    expect(client.deleteDocument).not.toHaveBeenCalled();
    await press(/^Delete the description of/);
    await press('Delete');
    expect(client.deleteDocument).toHaveBeenCalledWith({ collection: 'scans', key: descriptionOf('old').key, lang: 'en_US' });
    expect(actions.remove).toHaveBeenCalledWith('dicom/s2/a', descriptionOf('old').key);
    expect(document.activeElement.textContent).toBe('Descriptions of this series');
  });

  test('a refused deletion is readable', async () => {
    client.deleteDocument.mockRejectedValue(apiFailure(403, 'read only'));
    await open([descriptionOf('old')]);
    await press(/^Delete the description of/);
    await press('Delete');
    expect(screen.getByRole('alert').textContent).toBe('Access refusedread only');
    expect(actions.remove).not.toHaveBeenCalled();
  });
});

describe('asking for one', () => {
  test('says where the images go; by default slices spread over the series', async () => {
    await open();
    expect(screen.getByText('No descriptions stored.')).toBeTruthy();
    expect(screen.getByText(/sent as images to the model provider/)).toBeTruthy();
    expect(screen.getByLabelText('What to look at (optional)').maxLength).toBe(500);
    await press('Generate description');
    expect(client.describeDicom).toHaveBeenCalledWith({ collection: 'scans', key: 'dicom/s2/a', count: 8, language: 'en' }, { signal: expect.any(AbortSignal) });
    expect(actions.add).toHaveBeenCalledWith('dicom/s2/a', [descriptionOf('new')]);
  });

  test('the slice on screen in the window on screen, with a language and a focus', async () => {
    await open([], { window: { center: 40, width: 80 } });
    change('Number of slices', '3');
    fireEvent.click(screen.getByLabelText('The slice on screen (30)'));
    expect(screen.queryByLabelText('Number of slices')).toBeNull();
    change('Language code', ' pl ');
    change('What to look at (optional)', ' the spine ');
    await press('Generate description');
    expect(sent()).toEqual({ collection: 'scans', key: 'dicom/s2/a', slices: [29], window: { center: 40, width: 80 }, language: 'pl', focus: 'the spine' });
    fireEvent.click(screen.getByLabelText('Spread over the series'));
    expect(screen.getByLabelText('Number of slices').value).toBe('3');
  });

  test('waits for the size of the series and for a running request', async () => {
    await open([], { slice: undefined });
    expect(screen.getByLabelText('The slice on screen')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Generate description' }).disabled).toBe(true);
    cleanup();
    client.describeDicom.mockReturnValue(new Promise(() => {}));
    await open();
    await press('Generate description');
    expect(screen.getByRole('button', { name: 'Waiting for the model…' }).disabled).toBe(true);
    expect(screen.getByText('This can take up to two minutes.')).toBeTruthy();
  });

  test.each([
    [409, 'notConfigured', 'No language model is set up for descriptions'],
    [409, 'burnedIn', 'Not sent: the images contain burned-in text'],
    [403, 'off', 'Descriptions are switched off on this server'],
    [502, undefined, 'The language model did not answer as expected'],
  ])('a refusal is plain (%i %s)', async (status, reason, title) => {
    client.describeDicom.mockRejectedValue(apiFailure(status, 'why', { error: 'why', reason }));
    await open();
    await press('Generate description');
    expect(screen.getByRole('alert').textContent).toBe(`${title}why`);
    expect(screen.queryByRole('button', { name: /all the same/ })).toBeNull();
  });

  test('a head or a face is sent only after an explicit choice', async () => {
    client.describeDicom.mockRejectedValueOnce(apiFailure(409, 'why', { error: 'why', reason: 'recognizable' }));
    await open();
    await press('Generate description');
    expect(sent().allowRecognizable).toBeUndefined();
    expect(screen.getByText(/The person can be recognised in these images/)).toBeTruthy();
    await press('Send the images all the same');
    expect(sent().allowRecognizable).toBe(true);
    expect(actions.add).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('button', { name: /all the same/ })).toBeNull();
  });
});
