// @vitest-environment jsdom
// A dense focus measured as a possible stone: in the review, on the images, on the page of results and in its texts.
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { openStation, press, settle, stubStation, withFeatures } from '../../test/station-env';
import { stoneAnswers, stoneFactsOf } from '../../test/stone-env';
import { KINDS } from '../../test/facts-env';
import Estimates from './Estimates';
import StoneRays from './StoneRays';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

const writeText = vi.fn(async () => {});
beforeEach(() => {
  stubStation();
  writeText.mockClear();
  vi.stubGlobal('navigator', { clipboard: { writeText } });
});
afterEach(cleanup);

const open = () => openStation({ answers: stoneAnswers() });
const chooseFocus = async (name = /^1\. Possible stone/) => {
  await press('Analyse this date');
  await settle(12);
  await press(name);
};
const dialog = (name) => within(screen.getByRole('dialog', { name }));
const rays = () => [...document.querySelectorAll('[data-ray]')].map((ray) => [ray.dataset.ray, ray.querySelector('text').textContent]);

test('the review leads to its measurements and to what was published', async () => {
  await open();
  await chooseFocus();
  expect(screen.getByText(/^Mean distance from the skin to the focus 36 ± 1 mm/)).toBeTruthy();
  await press('Measurements for planning');
  const view = dialog('Measured as a possible stone, 2025-07-09');
  for (const name of ['Size and density', 'From the skin to the focus', 'Planning factors', 'The focus on every date', '2024-01-10 to 2025-07-09, 180 days']) expect(view.getByRole('table', { name })).toBeTruthy();
  expect(view.getByText('Crosses a rib or another bone')).toBeTruthy();
  expect(view.getByText('63.5 % (52.9 to 73 %)')).toBeTruthy();
  expect(view.getByText('Not applicable: largest diameter lies below 10 mm.')).toBeTruthy();
  expect(view.getAllByText(/^The rates are those of the study groups/)).toHaveLength(2);
  const link = view.getByRole('link', { name: /^doi:10\.0000\/made-up\.2020/ });
  expect([link.href, link.target, link.rel]).toEqual(['https://doi.org/10.0000/made-up.2020', '_blank', 'noreferrer noopener']);
  expect(view.getByText(/Numbers checked against the abstract\.$/)).toBeTruthy();
  expect(view.getByText(/Numbers checked against table 2\.$/)).toBeTruthy();
  await act(async () => fireEvent.click(view.getAllByRole('button', { name: 'Close' }).at(-1)));
  expect(screen.queryByRole('dialog', { name: /^Measured as/ })).toBeNull();
  await press('Measurements for planning');
  fireEvent(screen.getByRole('dialog', { name: /^Measured as/ }), new Event('cancel', { cancelable: true }));
  await settle();
  expect(screen.queryByRole('dialog', { name: /^Measured as/ })).toBeNull();
  await press(/^2\. Possible stone/);
  expect(screen.getByText('Not measured as a possible stone: it lies at the edge of the scan.')).toBeTruthy();
});

test('the ways to the skin are drawn on the axial image, the one through bone apart', async () => {
  await open();
  await chooseFocus();
  expect(rays()).toEqual([]);
  await press('Ways to the skin on the axial image');
  expect(rays()).toEqual([['free', '40 ± 2 mm'], ['bone', '38 ± 2 mm, bone'], ['free', '30 ± 2 mm']]);
  // The image is 400 pixels wide, so a text near its right edge stands on the other side.
  expect([...document.querySelectorAll('[data-ray] text')].map((text) => text.getAttribute('text-anchor'))).toContain('start');
  await press('Ways to the skin on the axial image');
  expect(rays()).toEqual([]);
});

test('nothing is drawn away from the focus, and a text near the right edge stands inside the picture', () => {
  const axis = (patient) => ({ patient, sign: 1 });
  const volume = { spacing: { slice: 1, row: 0.8, column: 0.8 }, axes: { slice: axis(2), row: axis(1), column: axis(0) } };
  const image = { facts: stoneFactsOf(), volume, box: { left: 0, top: 0, width: 200, height: 200 }, geometry: { width: 200, height: 100, across: { axis: 'column', start: 0, step: 1 }, down: { axis: 'row', start: 0, step: 1 } } };
  const anchors = (patch) => {
    const { container } = render(<StoneRays index={41} {...image} {...patch} />);
    return [...container.querySelectorAll('text')].map((text) => text.getAttribute('text-anchor'));
  };
  expect(anchors({ index: 60 })).toEqual([]);
  expect(anchors({ volume: { ...volume, axes: null } })).toEqual([]);
  expect(anchors({})).toContain('end');
  expect(anchors({ box: { ...image.box, width: 900 } })).toContain('start');
});

const sheet = () => within(screen.getByRole('dialog', { name: 'Results' }));
const copied = async () => {
  await press('Copy this page as text');
  return writeText.mock.calls.at(-1)[0];
};

test('the page of results has the estimates in print and text only when they are included', async () => {
  await open();
  await press('Results');
  await settle(20);
  const estimates = () => sheet().getByText('Published estimates').closest('details');
  expect(sheet().getByText('Measured as a possible stone')).toBeTruthy();
  expect(sheet().getByText('Not measured as a possible stone: it lies at the edge of the scan.')).toBeTruthy();
  expect([estimates().open, estimates().className]).toEqual([false, 'print:hidden']);
  expect(sheet().getByText('Published estimates of treatments were left out of this print.')).toBeTruthy();
  const without = await copied();
  expect(without).toContain('Largest diameter: 5.2 ± 1.4 mm.');
  expect(without).toContain('Not measured as a possible stone: it lies at the edge of the scan.');
  expect(without).not.toContain('Success in the study group');
  await act(async () => fireEvent.click(sheet().getByRole('checkbox', { name: /^Include published estimates/ })));
  expect([estimates().open, estimates().className]).toEqual([true, '']);
  expect(await copied()).toContain('Success in the study group: 63.5 % (52.9 to 73 %). Score 1.');
});

test.each(['age not known', 'age not known exactly enough: a limit of the study group lies within the age band of the patient'])('an estimate left out for "%s" leads to the year of birth', async (reason) => {
  const facts = stoneFactsOf();
  const [first] = facts.outcomeEstimates;
  const needsAge = { ...facts, outcomeEstimates: [{ ...first, applicable: false, reasons: [reason], estimate: null }] };
  const onEnter = vi.fn();
  const { rerender } = render(<Estimates facts={needsAge} onEnter={onEnter} />);
  expect(screen.getByText(`Not applicable: ${reason}.`)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Enter year of birth' }));
  expect(onEnter).toHaveBeenCalledOnce();
  rerender(<Estimates facts={needsAge} />);
  expect(screen.queryByRole('button')).toBeNull();
  rerender(<Estimates facts={facts} onEnter={onEnter} />);
  expect(screen.queryByRole('button')).toBeNull();
});

test('the year of birth can be entered from the window of a stone', async () => {
  const outcomeEstimates = stoneFactsOf().outcomeEstimates.map((item) => ({ ...item, applicable: false, reasons: ['age not known'] }));
  await openStation({ answers: { ...stoneAnswers(stoneFactsOf({ outcomeEstimates })), ...withFeatures({ dicomReview: true, dicomStoneFacts: true, dicomFacts: true }), getDicomFacts: async () => ({ facts: [], kinds: KINDS, needed: [] }) } });
  await chooseFocus();
  await press('Measurements for planning');
  await press('Enter year of birth');
  await settle(6);
  expect(screen.queryByRole('dialog', { name: /^Measured as/ })).toBeNull();
  expect(screen.getByRole('dialog', { name: /patient/i })).toBeTruthy();
});
