// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { descriptionOf } from '@panel-test/imaging-fixtures.js';
import { apiFailure, key, mask, openStation, patient, press, renderer, seriesOf, settle, studyOf, stubStation, timelineOf, type, withFeatures } from '../../test/station-env';
import { areaCandidate, denseFocus, focusHistory, reviewOf } from '../../test/review-env';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const REVIEW = withFeatures({ dicomReview: true, dicomDescribe: true });
const side = () => within(screen.getByRole('complementary'));
const list = (name) => within(side().getByRole('region', { name }));
/** Answers with `byLabel` for the masks of a series and with nothing for the others. */
const reviewer = (byLabel, patch = {}) => async ({ key: series, mask: name }) => {
  const label = Object.keys(byLabel).find((item) => name.endsWith(item));
  const found = (series === 'dicom/s2/a' && byLabel[label]) || [];
  return reviewOf({ key: name, label: label ?? 'other' }, found.filter(({ z }) => z), { denseFoci: found.filter(({ z }) => !z), focusHistory, ...patch });
};
const analyse = async () => {
  await press('Analyse this date');
  await settle(10);
};

describe('suspicious areas', () => {
  test('possible stones come first, then the other dense foci, then the areas by how different they are', async () => {
    const neutral = denseFocus({ centre: { slice: 60, row: 20, column: 40 }, centreMm: [50, 0, 0], bounds: { slices: { start: 59, end: 62 }, rows: { start: 18, end: 22 }, columns: { start: 38, end: 42 } }, suggestion: 'vesselCalcification', position: { region: 'hilum' }, reasons: ['Lies next to a vessel.'] });
    const reviewDicom = reviewer({ 'Left kidney': [areaCandidate(), neutral, denseFocus()], Liver: [areaCandidate({ direction: 'higher', z: 5, differenceHu: 60 })] });
    await openStation({ answers: { ...REVIEW, reviewDicom } });
    await analyse();
    const stones = list('Possible stones');
    expect(stones.getAllByRole('listitem')).toHaveLength(1);
    expect(stones.getByText('in the collecting system, middle third, 5.2 mm, highest 900 HU')).toBeTruthy();
    expect(stones.getByText('mean 480 HU, 50 mm³, algorithm confidence 0.82')).toBeTruthy();
    expect(stones.getByText('Lies in the collecting system.')).toBeTruthy();
    expect(list('Dense foci').getByRole('button', { name: /^1\. Dense focus, Left kidney/ })).toBeTruthy();
    expect(list('Dense foci').getByText('Lies next to a vessel.')).toBeTruthy();
    expect(list('Other areas').getAllByRole('button').map((item) => item.textContent)).toEqual([expect.stringMatching(/^1\. Liver.*Denser/), expect.stringMatching(/^2\. Left kidney.*Less dense/)]);
    await act(async () => fireEvent.click(stones.getByRole('button', { name: /^1\. Possible stone, Left kidney/ })));
    await settle();
    expect(document.querySelectorAll('[data-focus="Left kidney"]')).toHaveLength(3);
    expect(document.querySelectorAll('[data-focus="Left kidney"] [data-stone]')).toHaveLength(3);
    expect(document.querySelectorAll('[data-stone]')).toHaveLength(4);
    expect(stones.getAllByRole('row').map((row) => row.textContent)).toEqual(['DateSizeHighestShiftSeen', '2025-01-10–––not seen', '2025-07-095.2 mm900 HU0 mmpresent']);
  });

  test('a scan with contrast says that and why, and an organ without dense foci says so', async () => {
    await openStation({ answers: { ...REVIEW, reviewDicom: reviewer({}, { contrastLimitsDenseFoci: true, contrastReason: 'The kidneys are filled with it.' }) } });
    await analyse();
    expect(side().getByText('2025-07-09: contrast in this scan limits the detection of dense foci. The kidneys are filled with it.')).toBeTruthy();
    expect(side().getAllByText(/No dense focus was found\./)).toHaveLength(3);
  });

  test('a focus is shown from close up until a plane is zoomed by hand', async () => {
    await openStation({ answers: { ...REVIEW, reviewDicom: reviewer({ Liver: [denseFocus(), areaCandidate()] }) } });
    await analyse();
    const zoom = () => within(screen.getByRole('region', { name: '2025-07-09, axial' })).getByText(/^Zoom/).textContent;
    expect(zoom()).toBe('Zoom 1.0×');
    await key('n');
    expect(zoom()).not.toBe('Zoom 1.0×');
    const close = zoom();
    await act(async () => fireEvent.wheel(screen.getByRole('application', { name: '2025-07-09, axial, image' }), { deltaY: -100, ctrlKey: true }));
    expect(zoom()).not.toBe(close);
    await key('n');
    await key('N', { shiftKey: true });
    await press('Reset zoom, position and window');
    expect(zoom()).toBe('Zoom 1.0×');
  });

  test('in 3D a focus is a body inside an organ that lets it show', async () => {
    await openStation({ answers: { ...REVIEW, reviewDicom: reviewer({ Liver: [denseFocus(), areaCandidate()] }) } });
    await analyse();
    const models = () => renderer.setModels.mock.calls.at(-1)[0];
    expect(models()).toHaveLength(5);
    expect([models()[0].opacity, models()[1].opacity]).toEqual([1, 0.35]);
    await type('Organ opacity', '60', within(screen.getByRole('region', { name: '3D view' })));
    expect(models()[1].opacity).toBe(0.6);
    expect(document.querySelectorAll('circle[data-area]')).toHaveLength(1);
    await key('n');
    expect(document.querySelectorAll('circle[data-area]')).toHaveLength(2);
    await press('Show the left kidney in 3D');
    expect(document.querySelectorAll('circle[data-area]')).toHaveLength(0);
    await press('Show the liver in 3D');
    expect(document.querySelectorAll('circle[data-area]')).toHaveLength(2);
    await press('Show all organs');
    await press('Show all panes');
    await press('Hide the marks on the images');
    expect(models()).toHaveLength(4);
    expect(document.querySelectorAll('[data-area], [data-focus]')).toHaveLength(0);
    await press('Show the marks on the images');
  });

  test('the decision and the note of a clinician are stored', async () => {
    const { client } = await openStation({ answers: { ...REVIEW, reviewDicom: reviewer({ Liver: [denseFocus(), areaCandidate()] }) } });
    await analyse();
    await key('n');
    await type('Note', 'Known before.');
    await press('Confirm');
    await settle();
    expect(client.addDocument.mock.calls[0][0]).toMatchObject({ key: 'dicom/s2/a/findings/focus-liver-41-26-51', meta: { reviewStatus: ['confirmed'], subjectId: ['subject-1'] }, contentMd: 'Possible stone in: Liver. Confirmed, by a clinician.\n\nKnown before.' });
    expect(side().getByText('Confirmed, by a clinician')).toBeTruthy();
    await key('n');
    await press('Not relevant');
    await settle();
    expect(client.addDocument.mock.calls[1][0].contentMd).toBe('Area in: Liver. Not relevant, by a clinician.');
    client.addDocument.mockImplementation(async () => { throw apiFailure(500, 'disk full'); });
    await press('Relevant');
    expect(side().getByText(/disk full/)).toBeTruthy();
  });

  test('a reader sees the decision but cannot make one', async () => {
    const timeline = patient();
    timeline.studies[1].series[0].findings = [{ key: 'dicom/s2/a/findings/area-liver-40-25-50', text: 'Seen before.', source: 'clinician', reviewStatus: 'notRelevant', sliceIndex: 40 }];
    await openStation({ timeline, readOnly: true, answers: { ...REVIEW, reviewDicom: reviewer({ Liver: [areaCandidate(), denseFocus()] }) } });
    await analyse();
    await key('n');
    expect(side().getByText('Your account cannot store a decision here.')).toBeTruthy();
    await key('n');
    expect(side().getByText('Not relevant, by a clinician')).toBeTruthy();
    expect(side().queryByRole('textbox', { name: 'Note' })).toBeNull();
    await press('Go to image 41');
  });

  test('answers without areas, with changes, and refusals', async () => {
    const reviewDicom = async ({ mask: name }) => {
      if (name.endsWith('Liver')) throw apiFailure(409, 'too small');
      return reviewOf({ key: name, label: 'x' }, [], {
        caveats: ['Measured only.'],
        changes: [
          { fromDate: '2025-01-10', toDate: '2025-07-09', flagged: ['volume', 'meanHu'], volumePercent: 12.34, meanDifferenceHu: -11.2, limits: ['Other contrast.'] },
          { fromDate: '2024-01-10', toDate: '2025-01-10', flagged: ['volume', 'meanHu'], volumePercent: -20, meanDifferenceHu: 15, limits: [] },
          { fromDate: '2023-01-10', toDate: '2024-01-10', flagged: [], limits: [] },
        ],
      });
    };
    await openStation({ answers: { ...REVIEW, reviewDicom } });
    await key('n');
    await analyse();
    expect(side().getAllByText('No area stands out from the rest of the organ.')).toHaveLength(2);
    expect(side().getAllByText(/volume \+12\.3 %, mean -11\.2 HU/)).toHaveLength(2);
    expect(side().getAllByText(/volume -20 %, mean \+15 HU/)).toHaveLength(2);
    expect(side().getByText(/too small/)).toBeTruthy();
  });

  test('the analysis says where it is and can be stopped', async () => {
    let answer;
    await openStation({ answers: { ...REVIEW, reviewDicom: () => new Promise((resolve) => { answer = resolve; }) } });
    await press('Analyse all dates');
    expect(side().getByText('Left kidney, 2025-01-10: 1 of 5')).toBeTruthy();
    await press('Stop the analysis');
    await act(async () => answer(reviewOf({ label: 'x' }, [areaCandidate()])));
    expect(side().queryByText(/1 of 5/)).toBeNull();
    expect(side().queryByRole('region', { name: 'Other areas' })).toBeNull();
  });

  test('needs an organ first', async () => {
    await openStation({ timeline: timelineOf([studyOf(2, '2025-07-09', [seriesOf(2)])]), answers: REVIEW });
    expect(side().getByText(/^Extract an organ first/)).toBeTruthy();
  });
});

describe('changes between the dates', () => {
  const measure = (name, patch) => ({ measure: name, value: 10, ...patch });
  const compared = {
    summary: { statement: 'Two dates.', caveats: ['Outlined separately.'] },
    points: [
      { seriesKey: 'a', studyDate: '2025-01-10', baseline: true, statement: 'First.', comparability: [], measures: [measure('volumeMm3', { value: 0 })] },
      {
        seriesKey: 'b', studyDate: '2025-07-09', status: 'comparable', statement: 'Compared.', comparability: [{ code: 'kernel', outcome: 'pass', statement: 'Same kernel.' }],
        outline: { dice: 0.9, grown: { volumeMl: 4.04, maxMm: 6, places: [] }, shrunk: { volumeMl: 1, maxMm: 2.5, places: [] } }, registration: { status: 'registered', meanMm: 1, p95Mm: 2, rotationDegrees: 3 },
        measures: [
          measure('volumeMm3', { basis: 'minChangePercent', previous: { studyDate: '2025-01-10', difference: 5, percent: 11 }, reviewCandidate: true, statement: 'Above the limit.' }),
          measure('meanHu', { basis: 'minChangePercent', fromBaseline: { studyDate: '2025-01-10', difference: 5, percent: 11, uncertainty: { plusMinus: 7, basis: [] }, beyondMeasurementError: false } }), measure('minHu'),
        ],
      },
    ],
  };

  test('where the outline moved is told apart by how well the dates fit', async () => {
    const [first, second] = compared.points;
    await openStation({ answers: { compareDicom: async () => ({ ...compared, points: [first, { ...second, registration: { status: 'unreliable' } }] }) } });
    await press('Full comparison', within(side().getByRole('heading', { name: 'Left kidney' }).closest('li')));
    await settle();
    expect(side().getByText('Position of this date: the fit is not reliable.').className).toBe('text-warn');
  });

  test('a volume that is a lower bound is not marked as changed', async () => {
    const timeline = patient();
    for (const { masks } of timeline.studies.map(({ series }) => series[0])) masks[0].incomplete = true;
    await openStation({ timeline });
    expect(side().getAllByText('To review')).toHaveLength(1);
    expect(side().getByText('2025-07-09: The scan ends inside this organ, so its volume is a lower bound.')).toBeTruthy();
  });

  test('volumes, the full comparison, and either way to lay the dates over each other', async () => {
    const { client } = await openStation();
    await type(/^Mark a volume change from/, '50');
    expect(side().queryByText('To review')).toBeNull();
    await type(/^Mark a volume change from/, '');
    const organ = within(side().getByRole('heading', { name: 'Left kidney' }).closest('li'));
    let arrive;
    client.compareDicom.mockImplementationOnce(() => new Promise((resolve) => { arrive = resolve; }));
    await press('Full comparison', organ);
    expect(organ.getByText('Comparing the dates…')).toBeTruthy();
    await act(async () => arrive(compared));
    expect(organ.getByText('Two dates.')).toBeTruthy();
    expect(organ.getByText('Outline against the first date: 4 ml outside it, up to 6 mm away; 1 ml of it no longer covered, up to 2.5 mm deep.')).toBeTruthy();
    expect(organ.getByText(/Candidate for review\. Above the limit\./)).toBeTruthy();
    expect(organ.getByText(/^\+5 ± 7 \(\+11 %\) from 2025-01-10, within the measurement error; rule/)).toBeTruthy();
    client.compareDicom.mockImplementation(async () => { throw apiFailure(409, 'one date only'); });
    await type(/^Mark a volume change from/, '20');
    await settle();
    expect(organ.getByText(/one date only/)).toBeTruthy();
    await press('Full comparison', organ);
    await press('Lay over', organ);
    await settle();
    expect(screen.getByRole('region', { name: 'Two dates' })).toBeTruthy();
    await press('Lay over', organ);
    await press('Over time', organ);
    expect(screen.getByRole('region', { name: 'Left kidney over time' })).toBeTruthy();
  });

  test('laying over from a third date goes to the latest two', async () => {
    const own = (n, date, labels) => studyOf(n, date, [seriesOf(n, { masks: labels.map((label) => mask(n, label)) })]);
    await openStation({ timeline: timelineOf([own(1, '2025-01-10', ['Spleen']), own(2, '2025-07-09', ['Spleen']), own(3, '2025-10-01', ['Liver'])]), date: '2025-10-01' });
    await press('Lay over', side());
    await settle();
    expect(within(screen.getByRole('region', { name: 'Two dates' })).getByText('2025-07-09')).toBeTruthy();
  });

  test('without volumes there is no chart, and one date has no change', async () => {
    const plain = { volumeMm3: undefined, meanHu: undefined };
    const timeline = timelineOf([studyOf(1, '2025-01-10', [seriesOf(1, { masks: [mask(1, 'Liver', plain)] })]), studyOf(2, '2025-07-09', [seriesOf(2, { masks: [mask(2, 'Liver', plain)] })])]);
    await openStation({ timeline, answers: { measureDicom: async () => ({ statistics: null }) } });
    expect(side().queryByRole('img', { name: /^Volume by date/ })).toBeNull();
    cleanup();
    await openStation({ timeline: timelineOf([studyOf(2, '2025-07-09', [seriesOf(2)])]) });
    expect(side().getByText(/^No organ is extracted on two dates yet/)).toBeTruthy();
  });

  test('months without room under the chart are left out', async () => {
    const study = (n, date) => studyOf(n, date, [seriesOf(n, { masks: [mask(n, 'Liver')] })]);
    await openStation({ timeline: timelineOf([study(1, '2021-08-10'), study(2, '2021-10-10'), study(3, '2025-10-10')]), date: '2025-10-10' });
    const chart = within(side().getByRole('img', { name: /^Volume by date/ }));
    expect(chart.queryByText('2021-10')).toBeNull();
    expect(chart.getByText('2025-10')).toBeTruthy();
  });

  test('two studies of one day and an organ of no volume', async () => {
    const study = (n, ml) => studyOf(n, '2025-01-10', [seriesOf(n, { masks: [mask(n, 'Liver', { volumeMm3: ml })] })]);
    const later = studyOf(3, '2025-02-10', [seriesOf(3, { masks: [mask(3, 'Liver', { volumeMm3: 0 })] })]);
    await openStation({ timeline: timelineOf([study(1, 0), study(2, 0), later]), date: '2025-02-10', answers: { measureDicom: async () => { throw apiFailure(500, 'x'); } } });
    expect(side().getByRole('img', { name: 'Volume by date: 2025-01-10 0 ml, 2025-02-10 0 ml' })).toBeTruthy();
  });
});

describe('texts and distances', () => {
  const tab = (name) => act(async () => fireEvent.click(screen.getByRole('tab', { name })));

  test('a stored description, and a new one with a second question for recognisable images', async () => {
    const timeline = patient();
    timeline.studies[1].series[0].descriptions = [descriptionOf('a', { warning: 'Check the side.' })];
    let first = true;
    const describeDicom = vi.fn(async () => {
      if (first) { first = false; throw apiFailure(409, 'a face', { error: 'a face', reason: 'recognizable' }); }
      return { description: descriptionOf('b') };
    });
    await openStation({ timeline, answers: { ...REVIEW, describeDicom } });
    await tab('Texts');
    expect(side().getByText('Text a')).toBeTruthy();
    await type(/^Number/, '3');
    await type('Language code', 'pl');
    await type(/^What to look at/, 'the spine');
    await act(async () => fireEvent.click(side().getByRole('radio', { name: 'The axial image at the crosshair' })));
    await act(async () => fireEvent.click(side().getByRole('radio', { name: 'Spread over the series' })));
    await press('Generate a description');
    await press('Send the images all the same');
    await settle();
    expect(side().getByText('Text b')).toBeTruthy();
  });

  test('waiting for the model', async () => {
    await openStation({ answers: { ...REVIEW, describeDicom: () => new Promise(() => {}) } });
    await tab('Texts');
    await press('Generate a description');
    expect(side().getByRole('button', { name: 'Waiting for the model…' })).toBeTruthy();
  });

  test('a reader cannot ask for a description, and distances start with the tool', async () => {
    await openStation({ readOnly: true });
    await tab('Texts');
    expect(side().getByText(/cannot ask for a new one/)).toBeTruthy();
    await tab('Distances');
    await press('Measure a distance', side());
    expect(screen.getAllByRole('button', { name: 'Measure a distance', pressed: true })).toHaveLength(1);
    await press('Two dates side by side');
    expect(side().getByText(/, on both dates/)).toBeTruthy();
  });
});
