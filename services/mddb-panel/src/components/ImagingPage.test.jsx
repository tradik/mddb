// @vitest-environment jsdom
// ImagingPage: choosing a subject, the timeline and the findings, and the way
// from both into the viewer. The parts with their own suites are used as they are.
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { apiFailure, descriptionOf, maskOf, seriesOf, studyOf, timelineOf, twoStudies } from '../../test/imaging-fixtures.js';
import { answerImage, stubViewerEnv } from '../../test/viewer-env.js';

vi.mock('../lib/mddb-client', () => ({ default: { search: vi.fn(), getDicomTimeline: vi.fn(), getDicomImage: vi.fn(), measureDicom: vi.fn(), listFeatures: vi.fn(), listImagingCollections: vi.fn(), listReadableCollections: vi.fn(), mayWriteCollection: vi.fn() } }));

const { default: client } = await import('../lib/mddb-client');
const { useStore } = await import('../lib/store');
const { default: ImagingPage } = await import('./ImagingPage');

const documents = [
  { meta: { subjectId: ['subject-1'], bodyPart: ['CHEST'], modality: ['CT'] } },
  { meta: { subjectId: ['subject-2'], bodyPart: ['HAND'], modality: ['DX'] } },
];

beforeEach(() => {
  for (const fn of Object.values(client)) vi.mocked(fn).mockReset();
  vi.mocked(client.search).mockResolvedValue({ documents, totalCount: 2 });
  vi.mocked(client.getDicomTimeline).mockResolvedValue(twoStudies());
  vi.mocked(client.getDicomImage).mockImplementation(answerImage({ 'dicom/s2/a': 60 }));
  vi.mocked(client.measureDicom).mockResolvedValue({ unit: 'HU' });
  vi.mocked(client.listFeatures).mockResolvedValue({ features: [] });
  vi.mocked(client.listImagingCollections).mockResolvedValue(null);
  vi.mocked(client.listReadableCollections).mockResolvedValue(['scans', 'other']);
  vi.mocked(client.mayWriteCollection).mockResolvedValue(true);
  stubViewerEnv();
  useStore.setState({ currentCollection: 'scans' });
});
afterEach(cleanup);

const type = (label, value) => fireEvent.change(screen.getByLabelText(label), { target: { value } });
const submit = () => act(async () => fireEvent.click(screen.getByRole('button', { name: 'Show studies' })));

async function open(timeline) {
  if (timeline) vi.mocked(client.getDicomTimeline).mockResolvedValue(timeline);
  await act(async () => render(<ImagingPage />));
  type('Subject ID', ' subject-1 ');
  await submit();
}

describe('choosing a subject', () => {
  test('suggests the subjects of the open collection, read from its study documents', async () => {
    vi.mocked(client.listReadableCollections).mockResolvedValue(['scans']);
    const listed = Promise.resolve({ documents, totalCount: 2 });
    let answer;
    vi.mocked(client.search).mockReturnValueOnce(listed).mockReturnValueOnce(new Promise((resolve) => { answer = resolve; }));
    let container;
    await act(async () => { ({ container } = render(<ImagingPage />)); });
    expect(screen.getByText('Reading the studies of this collection…')).toBeTruthy();
    await act(async () => answer({ documents, totalCount: 2 }));
    expect(client.search).toHaveBeenCalledWith({ collection: 'scans', filterMeta: { kind: ['dicomStudy'] }, sort: 'meta.studyDate', asc: false, limit: 500 });
    expect([...container.querySelectorAll('datalist option')].map((o) => o.value)).toEqual(['subject-1', 'subject-2', 'CHEST', 'HAND', 'CT', 'DX']);
    expect(screen.getByRole('button', { name: 'Show studies' }).disabled).toBe(true);
  });

  test('no collection open: nothing is asked until one is chosen', async () => {
    useStore.setState({ currentCollection: null });
    await act(async () => render(<ImagingPage />));
    const suggested = () => client.search.mock.calls.map(([q]) => q).filter(({ limit }) => limit === 500);
    expect(suggested()).toEqual([]);
    await act(async () => type('Collection', 'other'));
    expect(suggested().map(({ collection }) => collection)).toEqual(['other']);
  });

  test('another collection clears the fields', async () => {
    await act(async () => render(<ImagingPage />));
    type('Subject ID', 'subject-1');
    type('Body part (optional)', 'CHEST');
    await act(async () => type('Collection', 'other'));
    expect(screen.getByLabelText('Subject ID').value).toBe('');
    expect(screen.getByLabelText('Body part (optional)').value).toBe('');
  });

  test.each([
    [{ documents: [], totalCount: 0 }, 'This collection has no imaging studies.'],
    [{ documents, totalCount: 0 }, '', 'no total header'],
    [{ documents, totalCount: 900 }, 'The suggestions come from the newest 500 of 900 studies. Any other subject ID can be typed.'],
  ])('says what the suggestions are read from %#', async (answer, text) => {
    vi.mocked(client.search).mockResolvedValueOnce({ documents }).mockResolvedValueOnce({ documents }).mockResolvedValue(answer);
    await act(async () => render(<ImagingPage />));
    expect(screen.getAllByRole('status')[0].textContent).toBe(text);
  });

  test('a collection the user may not read says so', async () => {
    vi.mocked(client.search).mockRejectedValue(apiFailure(403, 'forbidden'));
    await act(async () => render(<ImagingPage />));
    expect(screen.getByRole('alert').textContent).toBe('Access refusedYour account has no permission for this in this collection. An administrator can grant it.');
  });

  test('the filters go with the request', async () => {
    await act(async () => render(<ImagingPage />));
    type('Subject ID', ' subject-1 ');
    type('Body part (optional)', 'CHEST ');
    type('Modality (optional)', 'CT');
    await submit();
    expect(client.getDicomTimeline).toHaveBeenCalledWith(
      { collection: 'scans', subjectId: 'subject-1', bodyPart: 'CHEST', modality: 'CT' }, { signal: expect.any(AbortSignal) });
  });
});

describe('the collections on offer', () => {
  const options = () => [...screen.getByLabelText('Collection').options].map((o) => o.textContent);

  test('only those with studies; a single one is chosen already', async () => {
    useStore.setState({ currentCollection: 'other' });
    vi.mocked(client.search).mockImplementation(async ({ collection }) => ({ documents: collection === 'scans' ? documents : [], totalCount: 0 }));
    render(<ImagingPage />);
    expect(options()).toEqual(['Looking for studies…']);
    await act(async () => {});
    expect(options()).toEqual(['Choose a collection', 'scans']);
    expect(screen.getByLabelText('Collection').value).toBe('scans');
  });

  test('none', async () => {
    vi.mocked(client.search).mockResolvedValue({ documents: [], totalCount: 0 });
    await act(async () => render(<ImagingPage />));
    expect(screen.getByText('No collection you can read holds imaging studies.')).toBeTruthy();
    expect(screen.getByLabelText('Collection').disabled).toBe(true);
  });

  test('an account that cannot list collections types the name', async () => {
    vi.mocked(client.listReadableCollections).mockResolvedValue(null);
    await act(async () => render(<ImagingPage />));
    const field = screen.getByLabelText('Collection');
    expect(field.getAttribute('aria-describedby')).toBe(screen.getByText(/Your account cannot list collections/).id);
    expect(client.search).not.toHaveBeenCalled();

    type('Collection', ' scans ');
    expect(client.search).not.toHaveBeenCalled(); // not for every letter
    await act(async () => fireEvent.blur(field));
    expect(client.search.mock.calls.map(([q]) => q.collection)).toEqual(['scans']);
    await act(async () => fireEvent.blur(field));
    expect(client.search).toHaveBeenCalledTimes(1);

    type('Collection', 'other');
    let wentOn;
    await act(async () => { wentOn = [fireEvent.keyDown(field, { key: 'a' }), fireEvent.keyDown(field, { key: 'Enter' })]; });
    expect(wentOn).toEqual([true, false]);
    expect(client.search.mock.calls.at(-1)[0].collection).toBe('other');
    expect(fireEvent.keyDown(field, { key: 'Enter' })).toBe(true); // now it sends the form
  });

  test('a list that cannot be read is reported, and the name can be typed', async () => {
    vi.mocked(client.listReadableCollections).mockRejectedValue(apiFailure(503, 'busy'));
    await act(async () => render(<ImagingPage />));
    expect(screen.getByRole('alert').textContent).toContain('The server is busy');
    expect(screen.getByLabelText('Collection').tagName).toBe('INPUT');
  });
});

describe('an account that may only read', () => {
  const REASON = /^Your account can read this collection but not change it, so/;
  const mask = maskOf(2, 'left');
  const studies = () => timelineOf([
    studyOf(1, '2025-01-10', [seriesOf(1)]), studyOf(2, '2025-07-09', [seriesOf(2, { sliceCount: 60, masks: [mask], descriptions: [descriptionOf('old')] })]),
  ]);

  test('is asked for with the studies, of the same collection', async () => {
    await open();
    expect(client.mayWriteCollection).toHaveBeenCalledWith('scans', { signal: expect.any(AbortSignal) });
    expect(screen.getByRole('region', { name: 'Import a mask' })).toBeTruthy();
    expect(screen.queryByText(REASON)).toBeNull();
  });

  test('sees everything, and a reason where a control is missing', async () => {
    vi.mocked(client.mayWriteCollection).mockResolvedValue(false);
    await open(studies());
    expect(screen.queryByRole('region', { name: 'Import a mask' })).toBeNull();
    expect(screen.getByText(REASON).textContent).toContain('imported or deleted here');
    expect(screen.getByRole('region', { name: 'Compare dates' })).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Open study 2025-07-09 in viewer' }));
    const image = await screen.findByRole('application', { name: 'Axial image' });
    const viewer = within(screen.getByRole('dialog'));
    expect(viewer.getAllByText(REASON).map((p) => p.textContent.split('so ')[1])).toEqual(['masks cannot be made or deleted.', 'descriptions cannot be generated or deleted.']);
    fireEvent.click(viewer.getByRole('tab', { name: 'Masks' }));
    fireEvent.keyDown(image, { key: 'Enter' });
    expect(viewer.queryByText(/Points set/)).toBeNull();
    expect(viewer.getByRole('button', { name: 'Show outline: left' })).toBeTruthy();
    fireEvent.click(viewer.getByRole('tab', { name: 'Descriptions' }));
    expect(viewer.getByText('Text old')).toBeTruthy();
    expect(viewer.queryByRole('button', { name: /Delete|Generate|Segment|Create mask/ })).toBeNull();
  });
});

describe('loading the studies', () => {
  test('the subject before is not left on screen while the next one loads', async () => {
    await open();
    expect(screen.getByRole('heading', { name: 'Studies of subject-1' })).toBeTruthy();
    vi.mocked(client.getDicomTimeline).mockReturnValue(new Promise(() => {}));
    type('Subject ID', 'subject-2');
    await submit();
    expect(screen.queryByText('Studies of subject-1')).toBeNull();
    expect(screen.getByRole('button', { name: 'Loading studies…' }).disabled).toBe(true);
  });

  test('a server without authentication refuses, in its own words', async () => {
    vi.mocked(client.getDicomTimeline).mockRejectedValue(apiFailure(403, 'the dicom module needs authentication'));
    await open();
    expect(screen.getByRole('alert').textContent).toBe('Access refusedthe dicom module needs authentication');
  });

  test('no match', async () => {
    await open(timelineOf([]));
    expect(screen.getByText('No studies match this subject and these filters.')).toBeTruthy();
  });
});

describe('the timeline', () => {
  test('lists studies by date with the state of each series', async () => {
    await open(timelineOf([
      studyOf(1, '2025-01-10', [seriesOf(1, { importState: 'partial', geometryIssues: ['sliceGap'], burnedIn: 'yes', description: 'Thin slices' })], { description: 'Follow-up' }),
      studyOf(2, '2025-07-09', [], { bodyPart: '' }),
      studyOf(3, '2025-08-01', [seriesOf(3, { findings: [
        { key: 'f1', reviewStatus: 'candidate', text: 'One' }, { key: 'f2', sliceIndex: 0, reviewStatus: 'candidate', text: 'Two' },
      ] })]),
    ], { total: 620, truncated: true }));
    expect(screen.getByText('The newest 3 of 620 studies are shown.')).toBeTruthy();
    const timeline = within(screen.getByRole('region', { name: 'Studies of subject-1' }));
    expect(timeline.getAllByRole('heading', { level: 4 }).map((h) => h.textContent)).toEqual(['2025-01-10CT · CHEST', '2025-07-09CT', '2025-08-01CT · CHEST']);
    for (const text of ['Import not finished', 'Geometry: slices missing', 'Burned-in text: yes', 'Thin slices', 'Follow-up', 'No series stored.', '2 findings']) {
      expect(timeline.getByText(text)).toBeTruthy();
    }
    expect(timeline.getAllByRole('button').map((b) => b.getAttribute('aria-label'))).toEqual([ // only the finished series has images
      'Open study 2025-08-01 in viewer', 'Open in viewer: 2025-08-01 · CT · CHEST · 80 slices · kernel K40']);
  });

  test('a series opens in the viewer', async () => {
    await open();
    expect(client.getDicomImage).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Open in viewer: 2025-01-10 · CT · CHEST · 80 slices · kernel K40' }));
    expect((await screen.findByRole('slider', { name: 'Axial, position' })).value).toBe('41');
    expect(screen.getByRole('button', { name: /^Open CT.*2025-01-10/ }).getAttribute('aria-pressed')).toBe('true');
  });

  test('without any stored image there is nothing to view, measure or compare', async () => {
    await open(timelineOf([studyOf(1, '2025-01-10', [seriesOf(1, { hasPixels: false, findings: [{ key: 'f', sliceIndex: 3, reviewStatus: 'candidate', text: 'Note' }] })])]));
    expect(screen.getAllByRole('region').map((r) => r.getAttribute('aria-labelledby'))).toEqual(['imaging-timeline-title', 'imaging-findings-title']);
    expect(screen.queryByRole('button', { name: /slice/ })).toBeNull();
  });
});

describe('findings', () => {
  test('each one names its series and leads to its slice', async () => {
    await open();
    const findings = within(screen.getByRole('region', { name: 'Findings' }));
    expect(findings.getByText('Differs from the slices around it.')).toBeTruthy();
    expect(findings.getByText('2025-07-09 · CT · CHEST · 60 slices · kernel K40 · source: agent · review status: candidate')).toBeTruthy();
    fireEvent.click(findings.getByRole('button', { name: 'Show slice 12 of 2025-07-09' }));
    expect((await screen.findByRole('slider', { name: 'Axial, position' })).value).toBe('12');
  });

  test('no findings, no section', async () => {
    await open(timelineOf([studyOf(1, '2025-01-10', [seriesOf(1)])]));
    expect(screen.queryByRole('region', { name: 'Findings' })).toBeNull();
    expect(screen.queryByRole('region', { name: 'Compare dates' })).toBeNull(); // one series only
    expect(screen.getByRole('region', { name: '3D view' })).toBeTruthy();
  });

  test('an X-ray has no 3D view', async () => {
    await open(timelineOf([studyOf(1, '2025-01-10', [seriesOf(1, { modality: 'DX', calibrated: false, sliceCount: 1 })])]));
    expect(screen.getByRole('button', { name: /^Open in viewer/ })).toBeTruthy();
    expect(screen.queryByRole('region', { name: '3D view' })).toBeNull();
  });
});
