// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { apiFailure, mask, openStation, patient, press, renderer, seriesOf, settle, studyOf, stubStation, type } from '../../test/station-env';
import { aortaOf, bodyComparison, bodyOf, spineComparison, spineOf, systemAnswers, systemMasks } from '../../test/systems-env';
import BodyDates from './BodyDates';
import LineChart from './LineChart';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const panel = () => within(screen.getByRole('region', { name: 'Spine, aorta and body' }));
const dock = (name) => within(screen.getByRole('region', { name: `${name}, measurements` }));
const measure = async (name) => {
  await press(new RegExp(`${name}$`), panel());
  await settle(12);
};
const open = (answers, options = {}) => openStation({ answers: systemAnswers(answers), ...options });
const image = (name) => screen.getByRole('application', { name: `${name}, image` });
const marks = (name) => document.querySelectorAll(`[data-system="${name}"]`);

/** Two dates, the newest with the outlines of all three. */
const stored = () => {
  const timeline = patient();
  timeline.studies[1].series[0].masks.push(...systemMasks(2));
  return timeline;
};

describe('the spine', () => {
  test('one press measures it, draws its levels and lists what to look at', async () => {
    const { client } = await open();
    await measure('Measure the spine');
    expect(client.getDicomSpine).toHaveBeenCalledWith({ collection: 'scans', key: 'dicom/s2/a', storeMasks: undefined }, expect.anything());
    const view = dock('Spine');
    expect(view.getByText(/^22.6 mm; 28.6 mm at the levels beside it, marked below 80 % of that$/)).toBeTruthy();
    expect(view.getByText('0.72; marked below 0.8')).toBeTruthy();
    expect(view.getByText('4.2 mm; marked from 3 mm')).toBeTruthy();
    expect(view.getByText(/^Lumbar curve, L1 to L3: 31.3° from the side \(opens to the front\), 2° from the front\.$/)).toBeTruthy();
    expect(view.getByText(/^Algorithm confidence 0.71/)).toBeTruthy();
    expect(view.getByText(/Measurements and marks for a clinician to assess\.$/)).toBeTruthy();
    expect(marks('spine')).toHaveLength(3);
    await press('Hide the lines on the images', panel());
    expect(marks('spine')).toHaveLength(0);
  });

  test('a level moves all images there, and a decision about one is stored', async () => {
    const { client } = await open();
    await measure('Measure the spine');
    await press('L3', dock('Spine'));
    expect(image('2025-07-09, axial').closest('section').textContent).toContain('16/80');
    await press(/^1\. Height of the vertebral body, L1/, dock('Spine'));
    expect(image('2025-07-09, axial').closest('section').textContent).toContain('66/80');
    expect(document.querySelectorAll('[data-area="L1"]').length).toBeGreaterThan(0);
    await press('Confirm', dock('Spine'));
    const [[document_]] = client.addDocument.mock.calls;
    expect(document_).toMatchObject({ key: 'dicom/s2/a/findings/spine-vertebra-bodyheight-l1-65-60-100', meta: { reviewStatus: ['confirmed'] } });
    expect(dock('Spine').getByText('Confirmed, by a clinician')).toBeTruthy();
  });

  test('levels without a certain name say so, and nothing marked is not called healthy', async () => {
    await open({ getDicomSpine: async () => ({ spine: spineOf({ labelsCertain: false, levelsToReview: [], discs: [], alignments: [] }) }) });
    await measure('Measure the spine');
    expect(dock('Spine').getByText(/numbered from the top of the scan/)).toBeTruthy();
    expect(dock('Spine').getByText('No level reaches a limit. That does not mean that nothing is there.')).toBeTruthy();
    expect(panel().getByText('measured, no place reaches a limit')).toBeTruthy();
  });

  test('what changed between two dates stands level by level, marked ones first', async () => {
    const { client } = await open();
    await measure('Measure the spine');
    await press('Changes over time');
    await settle();
    expect(client.compareDicomSpine).toHaveBeenCalledWith({ collection: 'scans', beforeKey: 'dicom/s1/a', afterKey: 'dicom/s2/a' }, expect.anything());
    const names = [...document.querySelectorAll('section[aria-label="Changes between two dates"] summary')].map((item) => item.textContent);
    expect(names).toEqual(['L1', 'Curve L1 to L3', 'L3', 'L1/L2, offset']);
    await act(async () => fireEvent.click(dock('Spine').getAllByRole('button', { name: 'Height of the vertebral body' })[0]));
    expect(image('2025-07-09, axial').closest('section').textContent).toContain('66/80');
    await press('2025-07-09', dock('Spine'));
    expect(dock('Spine').getByText('Levels to review')).toBeTruthy();
  });

  test('two other dates can be compared, always the earlier with the later', async () => {
    const timeline = patient();
    timeline.studies.push(studyOf(3, '2026-01-05', [seriesOf(3)]));
    const { client } = await open({ getDicomSpine: async () => ({ spine: spineOf({ levelsToReview: spineOf().levelsToReview.slice(0, 1) }) }), compareDicomSpine: async () => ({ beforeDate: 'a', afterDate: 'b', comparison: spineComparison({ levels: spineComparison().levels.slice(1, 3) }) }) }, { timeline, date: '2026-01-05' });
    await measure('Measure the spine');
    expect(panel().getByText('measured, 1 place to review')).toBeTruthy();
    await press('Changes over time');
    await settle();
    expect(dock('Spine').getByText('No level changed by as much as the limit.')).toBeTruthy();
    for (const [label, key] of [['From', 'dicom/s1/a'], ['to', 'dicom/s2/a'], ['From', 'dicom/s2/a'], ['to', 'dicom/s2/a']]) {
      await type(label, key, dock('Spine'));
      await settle();
    }
    expect(client.compareDicomSpine.mock.calls.map(([{ beforeKey, afterKey }]) => `${beforeKey[7]}${afterKey[7]}`)).toEqual(['23', '13', '12', '23', '12']);
  });

  test('a refusal says why and can be tried again', async () => {
    let answer = async () => { throw apiFailure(422, 'slices of 6 mm are too thick', { error: 'slices of 6 mm are too thick', reason: 'thickSlices' }); };
    await open({ getDicomSpine: (...request) => answer(...request) });
    await measure('Measure the spine');
    expect(dock('Spine').getByRole('alert').textContent).toMatch(/slices of 6 mm are too thick/);
    expect(panel().getByText('could not be measured')).toBeTruthy();
    answer = async () => ({ spine: spineOf() });
    await press('Try again', dock('Spine'));
    await settle();
    expect(dock('Spine').getByText('Levels to review')).toBeTruthy();
    await press('Close the measurements');
    expect(screen.queryByRole('region', { name: 'Spine, measurements' })).toBeNull();
    await press(/Show$/, panel());
    expect(dock('Spine')).toBeTruthy();
  });
});

describe('the aorta', () => {
  test('the spine is asked first, and the chart, the images and the cross-section move together', async () => {
    const { client } = await open();
    await measure('Measure the aorta');
    expect(client.getDicomSpine.mock.invocationCallOrder[0]).toBeLessThan(client.getDicomAorta.mock.invocationCallOrder[0]);
    const view = dock('Aorta');
    expect(view.getByText('34 ± 2.1 mm, abdominal part, at L2')).toBeTruthy();
    expect(view.getByText('none: the scan holds contrast agent')).toBeTruthy();
    expect(view.getByText('60 ± 12 %; marked from 50 %')).toBeTruthy();
    expect(view.getAllByText('The limit lies within the measurement error')).toHaveLength(2);
    expect(document.querySelectorAll('[data-limit="40"], [data-limit="30"]')).toHaveLength(3);
    expect(document.querySelectorAll('[data-clear="false"]')).toHaveLength(1);
    const slider = view.getByRole('slider', { name: /^Largest diameter along the vessel/ });
    await act(async () => fireEvent.change(slider, { target: { value: '7' } }));
    await act(async () => new Promise((resolve) => { setTimeout(resolve, 300); }));
    await settle(12);
    expect(image('2025-07-09, axial').closest('section').textContent).toContain('29/80');
    expect(slider.getAttribute('aria-valuetext')).toBe('42 mm along the vessel, part not known: 22 ± 2.1 mm, edge not clear');
    expect(view.getByRole('img', { name: 'Cross-section of the aorta, 42 mm along the vessel' })).toBeTruthy();
    expect(view.getByText(/^The edge shows on 30 % of the wall only.* may reach 26 mm$/)).toBeTruthy();
    const chart = view.getByRole('img', { name: /^Largest diameter along the vessel/ });
    chart.getBoundingClientRect = () => ({ left: 0, width: 640 });
    await act(async () => fireEvent.click(chart, { clientX: 40 }));
    expect(image('2025-07-09, axial').closest('section').textContent).toContain('71/80');
    expect(view.getByText('There is metal close by')).toBeTruthy();
  });

  test('a cross-section that cannot be read says so', async () => {
    const { client } = await open();
    client.getDicomImage.mockImplementation(async () => { throw apiFailure(500, 'broken'); });
    await measure('Measure the aorta');
    await act(async () => new Promise((resolve) => { setTimeout(resolve, 300); }));
    await settle();
    expect(within(dock('Aorta').getByRole('region', { name: 'Cross-section' })).getByRole('alert')).toBeTruthy();
  });

  test('without certain parts, a score or a clear edge the view says so', async () => {
    const plain = aortaOf();
    await open({ getDicomAorta: async () => ({ spineUsed: true, aorta: aortaOf({
      zonesCertain: false, contrast: false, bifurcation: null, placesToReview: null,
      summary: { ...plain.summary, maxMm: 0, maxWideningRatio: null, tortuosity: 0 }, calcium: { ...plain.calcium, score: 80, scoreUncertainty: null },
    }) }) });
    await measure('Measure the aorta');
    for (const text of ['no clear edge to measure it at', 'not compared', 'not measured in the arch', '80', 'not in the scan', 'no, so only the outer wall shows', /^The parts of the vessel are estimated/]) expect(dock('Aorta').getAllByText(text).length).toBeGreaterThan(0);
  });

  test('in a series at an angle only its own planes are shown', async () => {
    const timeline = patient();
    timeline.studies[1].series[0].orientation = [0.8, 0.6, 0, 0, 0, 1];
    await open({}, { timeline });
    await measure('Measure the aorta');
    expect(dock('Aorta').getByText(/^This series lies at an angle to the body/)).toBeTruthy();
    await measure('Measure body composition');
    expect(dock('Body composition').getByText('Fat and muscle along the scan, cm²')).toBeTruthy();
  });

  test('changes of the whole and of its parts, with the range per year', async () => {
    const { client } = await open();
    await measure('Measure the aorta');
    await press('Changes over time');
    await settle(12);
    expect(client.getDicomSpine.mock.calls.map(([{ key: series }]) => series)).toContain('dicom/s1/a');
    const view = dock('Aorta');
    expect(view.getAllByText('+12 ± 3 mm a year, +9 to +15')).toHaveLength(2);
    expect(view.getByText('+1 ± 3 mm, within the measurement error')).toBeTruthy();
    expect(view.getByText('Places along the vessel were matched by the division into the iliac arteries, to about 9.1 mm.')).toBeTruthy();
    await press('Calcium in the wall', view);
    expect(image('2025-07-09, axial').closest('section').textContent).toContain('41/80');
  });

  test('a comparison that fails names the date it is about', async () => {
    await open({
      getDicomSpine: async () => { throw apiFailure(422, 'no spine', { error: 'no spine', reason: 'noSpine' }); },
      compareDicomAorta: async () => { throw apiFailure(422, 'not in view', { error: 'not in view', reason: 'notInView', series: 'before' }); },
    });
    await measure('Measure the aorta');
    await press('Changes over time');
    await settle(12);
    expect(dock('Aorta').getByText('This is about the study of 2025-01-10.')).toBeTruthy();
    await press('Try again', dock('Aorta'));
    await settle();
    expect(dock('Aorta').getByRole('alert')).toBeTruthy();
  });

  test('and so for the later date', async () => {
    await open({ compareDicomAorta: async () => { throw apiFailure(422, 'not in view', { error: 'not in view', series: 'after' }); } });
    await measure('Measure the aorta');
    await press('Changes over time');
    await settle(12);
    expect(dock('Aorta').getByText('This is about the study of 2025-07-09.')).toBeTruthy();
  });
});

describe('the build of the body', () => {
  test('values with their errors, the stated weight and the chart along the scan', async () => {
    await open();
    await measure('Measure body composition');
    const view = dock('Body composition');
    expect(view.getByText('130.9 ± 11 cm²')).toBeTruthy();
    expect(view.getByText('at least 679 mm')).toBeTruthy();
    expect(view.getByText('0.74 (0.7 to 0.9)')).toBeTruthy();
    expect(view.getByText('92.5 kg')).toBeTruthy();
    expect(view.getByText(/^Store the outlines to see the image/)).toBeTruthy();
    const slider = view.getByRole('slider', { name: /^Fat and muscle along the scan/ });
    await act(async () => fireEvent.change(slider, { target: { value: '7' } }));
    expect(slider.getAttribute('aria-valuetext')).toBe('Image 11: fat under the skin at least 130 cm², fat in the belly at least 97 cm², muscle at least 75 cm²');
    await press('Show image 41, where it is measured', view);
    expect(image('2025-07-09, axial').closest('section').textContent).toContain('41/80');
  });

  test('an estimated level, arms and a body beyond the field are said', async () => {
    const plain = bodyOf();
    await open({ getDicomBody: async () => ({ spineUsed: true, body: bodyOf({
      position: 'askew', armsBeside: true, outlineCut: true, profile: plain.profile.map((step) => ({ ...step, counted: false })),
      reference: { ...plain.reference, levelCertain: false, basis: 'elsewhere' },
    }) }) });
    await measure('Measure body composition');
    const view = dock('Body composition');
    expect(view.getByText(/^The level of L3 is estimated from elsewhere/)).toBeTruthy();
    expect(view.getByText('The arms lie beside the trunk and are left out.')).toBeTruthy();
    expect(view.getByText(/lower bounds/)).toBeTruthy();
    expect(view.queryByText('Stated with the scan, not measured')).toBeNull();
  });

  test('every measured date, and the changes beside the stated weight', async () => {
    await open();
    await press('On every date', panel());
    await settle(20);
    await press(/Body composition/, panel());
    await press('Changes over time');
    await settle(12);
    const view = dock('Body composition');
    expect(view.getByRole('img', { name: 'Fat and muscle at the level by date, cm²' })).toBeTruthy();
    expect(view.getAllByText('92.5 kg').length).toBeGreaterThan(1);
    expect(view.getByText('+63 ± 15 cm² (+10 %)')).toBeTruthy();
    expect(view.getByText('-1 ± 17 cm², within the measurement error')).toBeTruthy();
    expect(view.getByText('Not judged: the scan does not show all of it.')).toBeTruthy();
    expect(view.getByText('+12.5 kg')).toBeTruthy();
    await press('Aorta', dock('Body composition'));
    expect(dock('Aorta')).toBeTruthy();
  });

  test('dates of one day, an estimated level and no stated weight still make a chart', () => {
    const list = ['a', 'b'].map((name) => ({ key: name, studyDate: '2025-01-10' }));
    const plain = bodyOf();
    const data = bodyOf({ reference: { ...plain.reference, levelCertain: false } });
    render(<BodyDates station={{ systems: { dataOf: () => data } }} list={list} />);
    expect(screen.getAllByText('level estimated')).toHaveLength(2);
  });

  test('a scan of one step has a chart of one point', () => {
    const [step] = bodyOf().profile;
    render(<LineChart title="Fat" note="One step" lines={[{ name: 'Fat', color: '#fff', points: [{ index: 0, x: 0, y: step.muscleCm2, isClear: true }] }]} at={0} textOf={() => 'Image 1'} />);
    expect(screen.getByRole('slider', { name: 'Fat, place' }).getAttribute('aria-valuetext')).toBe('Image 1');
  });

  test('a comparison without a common range or a stated weight leaves both out', async () => {
    await open({ compareDicomBody: async () => ({ comparison: bodyComparison({ overRange: [], matchedBy: 'other' }), sideBySide: { rows: [], notes: [] } }) });
    await measure('Measure body composition');
    await press('Changes over time');
    await settle(12);
    expect(dock('Body composition').queryByText(/both dates show/)).toBeNull();
    expect(dock('Body composition').getByText('Both dates are compared at the same height, by other.')).toBeTruthy();
  });
});

describe('stored outlines', () => {
  test('are asked for twice, then shown in 3D and as colours', async () => {
    const timeline = patient();
    const { client } = await open({}, { timeline });
    await measure('Measure the spine');
    client.getDicomTimeline.mockImplementation(async () => stored());
    const [store] = panel().getAllByRole('button', { name: 'Store outlines' });
    await act(async () => fireEvent.click(store));
    await press('Store them for everyone?', panel());
    await settle(12);
    expect(client.getDicomSpine).toHaveBeenLastCalledWith({ collection: 'scans', key: 'dicom/s2/a', storeMasks: true }, expect.anything());
    const drawn = () => renderer.setModels.mock.calls.at(-1)[0];
    const before = drawn().length;
    await press('In 3D', panel());
    expect(drawn()).toHaveLength(before - 1);
    expect(panel().getAllByRole('button', { name: 'Store outlines again' }).length).toBeGreaterThan(0);
  });

  test('that could not be stored leave what was measured', async () => {
    const { client } = await open();
    await measure('Measure the spine');
    client.getDicomSpine.mockImplementation(async () => { throw apiFailure(403, 'no'); });
    await press('Store outlines', panel());
    await press('Store them for everyone?', panel());
    await settle();
    expect(dock('Spine').getByRole('alert')).toBeTruthy();
    expect(dock('Spine').getByText('Levels to review')).toBeTruthy();
  });

  test('of the vessel and its calcium are two bodies, and the tissues colour their image', async () => {
    await open({}, { timeline: stored() });
    await press('Measure all', panel());
    await settle(20);
    await press(/^One image/);
    for (const button of panel().getAllByRole('button', { name: 'In 3D' })) await act(async () => fireEvent.click(button));
    await settle(12);
    expect(screen.getByText('Aortic calcium, 2025-07-09')).toBeTruthy();
    expect(screen.getAllByText('Spine, 2025-07-09')).toHaveLength(1);
    await press(/^Body composition/, panel());
    await press('Show image 41, where it is measured');
    await settle(12);
    expect(marks('body').length).toBe(1);
    await press('Colours on the image');
    expect(marks('body')).toHaveLength(0);
  });

  test('cannot be made by an account that only reads', async () => {
    await open({}, { readOnly: true });
    await measure('Measure body composition');
    expect(panel().queryByRole('button', { name: /Store outlines/ })).toBeNull();
    expect(dock('Body composition').getByText(/^The image is coloured by tissue once a user with write access/)).toBeTruthy();
  });
});

describe('the panel', () => {
  test('is missing on a server that measures none of them', async () => {
    await openStation();
    expect(screen.queryByRole('region', { name: 'Spine, aorta and body' })).toBeNull();
  });

  test('says where they can be measured', async () => {
    await open();
    await measure('Measure the spine');
    await press('Open CR · CHEST · 1 image · kernel K40, 2025-07-09');
    expect(panel().getByText('They can be measured in CT series with several images.')).toBeTruthy();
    expect(screen.queryByRole('region', { name: 'Spine, measurements' })).toBeNull();
  });

  test('an aorta measured before the spine is measured again with it', async () => {
    let isFailing = true;
    const answers = systemAnswers();
    const { client } = await open({ ...answers, getDicomSpine: async (request) => { if (isFailing) throw apiFailure(500, 'broken'); return answers.getDicomSpine(request); } });
    await measure('Measure the aorta');
    expect(client.getDicomAorta).toHaveBeenCalledTimes(1);
    isFailing = false;
    await measure('Measure the spine');
    expect(client.getDicomAorta).toHaveBeenCalledTimes(2);
  });

  test('measuring can be stopped, and another study is measured by itself', async () => {
    let answer;
    await open({ getDicomSpine: () => new Promise((resolve) => { answer = resolve; }) });
    await press(/Measure the spine$/, panel());
    expect(panel().getByText('Spine, 2025-07-09: 1 of 1')).toBeTruthy();
    expect(dock('Spine').getByText(/^Measuring: Spine/)).toBeTruthy();
    await press('Stop measuring');
    await act(async () => answer({ spine: spineOf() }));
    expect(panel().queryByText('Spine, 2025-07-09: 1 of 1')).toBeNull();
    expect(dock('Spine').getByRole('button', { name: 'Measure the spine' })).toBeTruthy();
    await press('Measure the spine', dock('Spine'));
    expect(panel().getByText('Spine, 2025-07-09: 1 of 1')).toBeTruthy();
  });

  test('analysing all dates measures them too', async () => {
    const { client } = await open({ listFeatures: async () => ({ features: [{ name: 'dicom', enabled: true }], dicomReview: true, dicomSpine: true }), reviewDicom: async ({ mask: name }) => ({ mask: mask(2, name), candidates: [], candidatesTotal: 0, changes: [], caveats: [] }) });
    await press('Analyse all dates');
    await settle(20);
    expect(client.getDicomSpine).toHaveBeenCalledTimes(2);
    await press('Analyse all dates');
    expect(client.getDicomSpine).toHaveBeenCalledTimes(2);
  });
});
