// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { apiFailure, expectFocusBack, key, mask, openList, openStation, patient, press, seriesOf, settle, studyOf, stubStation, timelineOf, type, withFeatures } from '../../test/station-env';
import { areaCandidate, denseFocus, noveltyOf, reviewOf, unusualRegion } from '../../test/review-env';
import { diametersText, longestMm } from '../lib/diameters';
import { outlinedBy } from '../lib/results';
import { intervalText } from '../lib/without-identity';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(() => {
  stubStation();
  window.print = vi.fn();
});
afterEach(cleanup);

const SERIES = 'dicom/s2/a';
const FEATURES = withFeatures({ dicomReview: true, dicomNovelty: true });
const stone = denseFocus({ sizeMm: [4, 3, 5] });
const vessel = denseFocus({ centre: { slice: 60, row: 20, column: 40 }, centreMm: [50, 0, 0], suggestion: 'vesselCalcification', position: { region: 'hilum' } });
const history = [
  { centreMm: [90, 0, 0], dates: [
    { studyDate: '2024-01-10', seriesKey: 'x', state: 'present', focus: { centreMm: [0, 0, 0], maxDiameterMm: 4, maxHu: 700 } },
    { studyDate: '2025-01-10', seriesKey: 'dicom/s1/a', state: 'absent' },
    { studyDate: '2025-07-09', seriesKey: SERIES, state: 'present', focus: stone },
  ] },
];
const area = areaCandidate({ centre: { slice: 20, row: 25, column: 50 } });
const reviewDicom = vi.fn();
const finding = (name, text, reviewStatus) => ({ key: `${SERIES}/findings/${name}`, text, source: 'clinician', reviewStatus });
/** The patient, with what clinicians stored for the newest study. */
const withNotes = (findings, masks = []) => {
  const timeline = patient();
  const [series] = timeline.studies[1].series;
  series.findings = findings;
  series.masks = [...series.masks, ...masks];
  return timeline;
};
const sheet = () => within(screen.getByRole('dialog', { name: 'Results' }));
const section = (name) => within(sheet().getByRole('region', { name }));
const textOf = (region) => region.getAllByRole('row').map((row) => [...row.cells].map((cell) => cell.textContent));

beforeEach(() => {
  reviewDicom.mockReset().mockImplementation(async ({ mask: name }) => (name === `${SERIES}/masks/Liver` || !name.startsWith(SERIES) || !name.endsWith('Left kidney')
  ? reviewOf({ key: name, label: name.split('/').at(-1) }, [], { novelty: noveltyOf([]) })
  : reviewOf({ key: name, label: 'Left kidney' }, [areaCandidate(), area], { denseFoci: [stone, vessel], focusHistory: history, novelty: noveltyOf([unusualRegion()]) })));
});

const open = async (options) => {
  const opened = await openStation({ ...options, answers: { ...FEATURES, reviewDicom, ...options?.answers } });
  await press('Results');
  await settle(12);
  return opened;
};

describe('the results of a study', () => {
  test('are analysed first and list organs, findings with sizes, and both over time', async () => {
    await open();
    expect(reviewDicom.mock.calls.map(([{ mask: name }]) => name)).toEqual(['Left kidney', 'Right kidney', 'Liver'].map((label) => `${SERIES}/masks/${label}`));
    expect(sheet().getAllByRole('definition').map((item) => item.textContent)).toEqual(['subject-1', '2025-07-09', 'CT', 'CHEST', expect.stringMatching(/slices 1 mm apart$/)]);
    expect(textOf(section('Organs')).slice(1)).toEqual([['Left kidney', '60 ml', '33 HU', 'by click'], ['Right kidney', '60 ml', '33 HU', 'by click'], ['Liver', '900 ml', '33 HU', 'by click']]);
    const findings = section('Findings');
    expect(findings.getAllByRole('heading', { level: 4 }).map((item) => item.textContent)).toEqual(['Possible stone, Left kidney, in the collecting system, middle third', 'Dense focus, Left kidney, at the hilum', 'Unusual region, Left kidney']);
    expect(findings.getByText('Largest diameter 5.2 mm: 5 mm head to feet (slices 1 mm apart), 4 mm left to right, 3 mm front to back')).toBeTruthy();
    expect(findings.getAllByText('Volume 50 mm³, highest 900 HU, mean 480 HU')).toHaveLength(2);
    expect(findings.getAllByText('Suggested')).toHaveLength(3);
    expect(findings.getByText(/without a decision are listed under Review only: 2\./)).toBeTruthy();
    expect(findings.getByRole('img', { name: 'Image 42 of 80: Possible stone, Left kidney' }).querySelector('[data-focus]')).toBeTruthy();
    const overTime = section('Over time');
    expect(textOf(within(overTime.getByRole('table', { name: 'Left kidney' }))).slice(1)).toEqual([['2025-01-10', '80 ml', '33 HU', '–'], ['2025-07-09', '60 ml', '33 HU', '-20 ml (-25 %)']]);
    expect(textOf(within(overTime.getByRole('table', { name: 'Possible stone, left kidney' }))).slice(1)).toEqual([['2024-01-10', 'present', '4 mm', '700 HU', '–'], ['2025-01-10', 'not seen', 'not measured', '–', '–'], ['2025-07-09', 'present', '5.2 mm', '900 HU', '+1.2 mm (+30 %)']]);
    expect(sheet().getByText(/no diagnosis\. It has not undergone conformity assessment/)).toBeTruthy();
    await press('Print or save as PDF');
    expect(window.print).toHaveBeenCalled();
  });

  test('a finding opens in the station', async () => {
    await open();
    await press(/^Open in the station: Possible stone/);
    expect(screen.queryByRole('dialog', { name: 'Results' })).toBeNull();
    expect(screen.getByRole('slider', { name: '2025-07-09, axial, position' }).value).toBe('42');
    await press('Results');
    await settle();
    expect(reviewDicom).toHaveBeenCalledTimes(3); // nothing is analysed twice
    await act(async () => fireEvent(screen.getByRole('dialog', { name: 'Results' }), new Event('cancel', { cancelable: true })));
    expect(screen.queryByRole('dialog', { name: 'Results' })).toBeNull();
  });

  test('Escape gives the focus back to the button that opened it', async () => {
    await openStation({ answers: { ...FEATURES, reviewDicom } });
    await expectFocusBack('Results', 'Results');
  });

  test('decisions stand with their time and note, and rejected findings apart', async () => {
    const timeline = withNotes([
      finding('focus-left-kidney-41-26-51', 'Possible stone in: Left kidney. Confirmed, by a clinician.\n\nKnown before.', 'confirmed'),
      finding('focus-left-kidney-60-20-40', 'Dense focus in: Left kidney. Rejected, by a clinician.', 'rejected'),
      finding('area-left-kidney-20-25-50', 'Area in: Left kidney. Relevant, by a clinician.', 'relevant'),
      finding('conclusion', 'Nothing urgent.', 'written'), finding('conclusion-liver', 'Even.', 'written'), finding('x', 'Differs.', 'candidate'),
    ]);
    const getDocument = async ({ key: name }) => {
      if (name.endsWith('60-20-40')) throw apiFailure(500, 'x');
      return { updatedAt: 1751970000 };
    };
    await open({ timeline, readOnly: true, answers: { getDocument } });
    const findings = section('Findings');
    expect(findings.getByText(/^Confirmed by a clinician, .*2025/)).toBeTruthy();
    expect(findings.getByText('Note: Known before.')).toBeTruthy();
    expect(findings.getByText('Area of another density, Left kidney')).toBeTruthy();
    expect(within(findings.getByRole('group')).getByText('Rejected by a clinician')).toBeTruthy();
    expect(section('Conclusion').getByText('Nothing urgent.')).toBeTruthy();
    expect(section('Conclusion').getByText('Even.')).toBeTruthy();
    expect(section('Conclusion').queryByRole('textbox')).toBeNull();
    expect(section('Other stored notes').getAllByRole('listitem').map((item) => item.textContent)).toEqual(['Differs. (candidate)']);
    const writeText = vi.fn(async () => {});
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    await act(async () => fireEvent.click(sheet().getByRole('checkbox', { name: /^Include patient ID, dates/ })));
    expect(sheet().getByText('The text now tells whose study this is.')).toBeTruthy();
    await press('Copy this page as text');
    expect(sheet().getByText('Copied')).toBeTruthy();
    const [[text]] = writeText.mock.calls;
    for (const line of ['RESULTS\nPatient ID: subject-1', '- Liver: 900 ml, mean 33 HU, outlined by click', '  Note: Known before.', 'REJECTED BY A CLINICIAN\n- Dense focus', '  2025-07-09: present, largest diameter 5.2 mm, highest 900 HU, change +1.2 mm (+30 %)', 'CONCLUSION\nNothing urgent.\nLiver: Even.', '- Differs. (candidate)', 'not listed here: 1']) expect(text).toContain(line);
  });

  test('the text for a language model does not tell whose study it is, unless asked to', async () => {
    const timeline = withNotes([finding('focus-left-kidney-41-26-51', 'Possible stone in: Left kidney.\n\nMr Known.', 'confirmed'), finding('conclusion', 'Mr Known is well.', 'written')]);
    await open({ timeline, answers: { getDocument: async () => ({ updatedAt: 1751970000 }) } });
    const blobs = [];
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: vi.fn((blob) => { blobs.push(blob); return `blob:${blobs.length}`; }), revokeObjectURL: vi.fn() }));
    const link = sheet().getByRole('link', { name: 'Download this page as text' });
    await act(async () => fireEvent.click(link));
    expect(link.getAttribute('href')).toBe('blob:1');
    const text = await blobs[0].text();
    for (const secret of ['subject-1', 'Known', '2025', '2024']) expect(text).not.toContain(secret);
    for (const line of ['Possible stone, Left kidney, in the collecting system, middle third: Confirmed by a clinician\n', '  about 6 months before this study: volume 80 ml', '  this study: volume 60 ml']) expect(text).toContain(line);
    expect(['2025-07-01', '2025-06-08', '2025-09-10', 'x'].map((date) => intervalText(date, '2025-07-09'))).toEqual(['less than a month before this study', 'about 1 month before this study', 'about 2 months after this study', 'another study']);
  });

  test('a conclusion about the study is written and kept', async () => {
    const { client } = await open();
    await type('About the study', 'Check in a year. ', section('Conclusion'));
    await press('Save', section('Conclusion'));
    await settle();
    expect(client.addDocument.mock.calls[0][0]).toMatchObject({ key: `${SERIES}/findings/conclusion`, contentMd: 'Check in a year.', meta: { parent: [SERIES], studyDate: ['2025-07-09'] } });
    expect(client.addDocument.mock.calls[0][0].meta.label).toBeUndefined();
    expect(section('Conclusion').getByText('Check in a year.', { selector: 'p' })).toBeTruthy();
  });

  test('an organ that could not be analysed is named', async () => {
    reviewDicom.mockImplementation(async () => { throw apiFailure(409, 'too small'); });
    await open();
    expect(sheet().getByText(/^Liver could not be analysed: .*too small/)).toBeTruthy();
    expect(section('Findings').getByText('None is listed.')).toBeTruthy();
  });

  test('the sheet says while the organs are analysed', async () => {
    reviewDicom.mockImplementation(() => new Promise(() => {}));
    await open();
    expect(sheet().getByText(/^Analysing Left kidney: 1 of 3\./)).toBeTruthy();
    expect(sheet().getByRole('button', { name: 'Print or save as PDF' }).disabled).toBe(true);
    expect(sheet().queryByRole('button', { name: 'Copy this page as text' })).toBeNull(); // nor anything else incomplete
  });

  test('without the analysis the stored outlines are listed, and the text can be copied by hand', async () => {
    const clicked = mask(2, 'Mark', { key: `${SERIES}/masks/focus-liver-30-20-40`, volumeMm3: 12, sizeMm: [3, 2, 2], meanHu: undefined });
    const placed = mask(2, 'Liver focus 1', { key: `${SERIES}/masks/liver-focus-1`, volumeMm3: undefined, focus: { parentMask: `${SERIES}/masks/Liver`, centreMm: [0, 0, 0], maxDiameterMm: 4, maxHu: 600, suggestion: 'possibleStone', position: { region: 'lumen' } } });
    await open({ timeline: withNotes([], [clicked, placed]), answers: withFeatures({}) });
    expect(sheet().getByText(/^This server does not look for findings/)).toBeTruthy();
    const findings = section('Findings');
    expect(findings.getByText('Dense focus, Liver')).toBeTruthy();
    expect(findings.getByText('Diameters 3 mm left to right, 2 mm front to back, 2 mm head to feet (slices 1 mm apart)')).toBeTruthy();
    expect(findings.getByText('Possible stone, Liver, inside the organ')).toBeTruthy();
    expect(findings.getByText('Stored as “Mark”')).toBeTruthy();
    expect(findings.getByText('Volume –, highest 600 HU, mean 33 HU')).toBeTruthy();
    vi.stubGlobal('navigator', {});
    await press('Copy this page as text');
    const text = sheet().getByLabelText('Results as text');
    fireEvent.focus(text);
    expect(text.value).toContain('- Dense focus, Liver: Outlined');
    await press(/^Open in the station: Dense focus, Liver/);
    expect(screen.getByRole('slider', { name: '2025-07-09, axial, position' }).value).toBe('31');
  });

  test('a stored outline of a listed finding is not listed twice', async () => {
    const stored = mask(2, 'Left kidney focus 1', { key: `${SERIES}/masks/left-kidney-focus-1`, focus: { parentMask: `${SERIES}/masks/Left kidney`, centreMm: stone.centreMm, maxDiameterMm: 5.2, maxHu: 900 } });
    await open({ timeline: withNotes([], [stored]) });
    expect(section('Findings').getAllByRole('heading', { level: 4 })).toHaveLength(3);
    expect(section('Findings').getByText('Stored as “Left kidney focus 1”')).toBeTruthy();
    expect(section('Over time').getByRole('table', { name: 'Possible stone, left kidney (mask “Left kidney focus 1”)' })).toBeTruthy();
    // The name is the text of a person, so it stays out of the text that tells nobody's name.
    vi.stubGlobal('navigator', {});
    await press('Copy this page as text');
    expect(sheet().getByLabelText('Results as text').value).toContain('Possible stone, left kidney\n');
    expect(sheet().getByLabelText('Results as text').value).not.toContain('focus 1');
    await act(async () => fireEvent.click(sheet().getByRole('checkbox', { name: /^Include patient ID, dates/ })));
    expect(sheet().getByLabelText('Results as text').value).toContain('Possible stone, left kidney (mask “Left kidney focus 1”)\n');
  });

  test('a lower bound has no change, and a study without organs says so', async () => {
    const study = (n, date, masks, patch) => studyOf(n, date, [seriesOf(n, { masks, coverageMm: undefined })], patch);
    const timeline = timelineOf([study(1, '2025-01-10', [mask(1, 'Spleen', { incomplete: true })]), study(2, '2025-07-09', [mask(2, 'Spleen', { volumeMm3: undefined })]), study(3, '2025-08-09', [mask(3, 'Spleen', { volumeMm3: 0, meanHu: undefined })]), study(4, '2025-09-09', [mask(4, 'Spleen')]), study(6, '2025-09-19', [mask(6, 'Spleen', { volumeMm3: 5e6 })]), study(5, '2025-10-09', [], { bodyPart: '' })]);
    await open({ timeline, date: '2025-09-19' });
    expect(section('Organs').getByText(/^Unusually large for this organ/)).toBeTruthy();
    expect(section('Over time').getByText('5,000 ml, check the outline')).toBeTruthy();
    expect(textOf(within(section('Over time').getByRole('table'))).slice(1).map((row) => row[3])).toEqual(['–', '–', '–', '+20 ml', '–']);
    cleanup();
    await open({ timeline, date: '2025-10-09' });
    expect(section('Organs').getByText('No organ is extracted in this study.')).toBeTruthy();
    expect(sheet().queryByRole('region', { name: 'Over time' })).toBeNull();
  });

  test('open from the list, the analysis waits for the setting of the reference collection', async () => {
    let answer;
    globalThis.fetch.mockImplementation(() => new Promise((resolve) => { answer = resolve; }));
    await openList({ answers: { ...FEATURES, reviewDicom, listImagingCollections: async () => ['scans', 'normal'].map((name) => ({ name, canWrite: true })) } });
    await type('Collection', 'scans');
    await press('Show studies');
    await press('Results of the study of 2025-07-09');
    await settle(12);
    expect(reviewDicom).not.toHaveBeenCalled();
    await act(async () => answer({ ok: true, json: async () => ({ referenceCollection: 'normal' }) }));
    await settle(12);
    expect(reviewDicom.mock.calls[0][0].novelty).toEqual({ referenceCollection: 'normal' });
  });

  test('open from the list of studies as well', async () => {
    await openList({ answers: { ...FEATURES, reviewDicom } });
    await press('Results of the study of 2025-07-09');
    await settle(12);
    expect(section('Findings').getAllByRole('heading', { level: 4 })).toHaveLength(3);
    await press('Close the results');
    expect(screen.getByRole('toolbar', { name: 'Tools' })).toBeTruthy();
  });
});

describe('sizes', () => {
  test('the size of a focus stands at its marker, and its diameters can be drawn', async () => {
    await openStation({ answers: { ...FEATURES, reviewDicom } });
    await press('Analyse this date');
    await settle(12);
    await key('n');
    expect([...document.querySelectorAll('[data-focus] text')].map(({ textContent }) => textContent)).toContain('5.2 mm');
    await press('Diameters on the images');
    const calipers = [...document.querySelectorAll('[data-calipers]')].map((group) => [...group.querySelectorAll('text')].map(({ textContent }) => textContent));
    expect(calipers).toEqual([['4 mm', '3 mm'], ['4 mm', '5 mm'], ['3 mm', '5 mm']]);
    await press('Diameters on the images');
    expect(document.querySelectorAll('[data-calipers]')).toHaveLength(0);
  });

  test('are named by the axes of the patient where these are known', () => {
    expect(diametersText([1, 2, 3], { orientation: undefined, sliceCount: 3 })).toBe('3 mm across the slices, 2 mm down the image, 1 mm across the image');
    expect([longestMm({ sizeMm: [1, 4, 2] }), longestMm({})]).toEqual([4, undefined]);
    expect([{ method: 'imported' }, { method: 'regionGrow', located: 'automatic' }, { method: 'regionGrow' }].map(outlinedBy)).toEqual(['imported', 'automatic', 'by click']);
  });
});
