// @vitest-environment jsdom
// Measurement errors beside the values, and the place of a focus on dates that do not show it.
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { mask, openStation, patient, press, settle, stubStation, withFeatures } from '../../test/station-env';
import { errorOf, measuredFocus, measuredLiver, measuredRegion, measuredSets, raisedHistory } from '../../test/report-env';
import { areaCandidate, noveltyOf, reviewOf } from '../../test/review-env';
import { demographicsText } from '../lib/novelty';

vi.mock('@panel/lib/use-mesh-renderer', async () => (await import('../../test/mesh-stub')).meshRendererModule());
vi.mock('@panel/lib/glb', () => ({ parseGlb: (mesh) => mesh }));

beforeEach(stubStation);
afterEach(cleanup);

const side = () => within(screen.getByRole('complementary'));
const answers = {
  ...withFeatures({ dicomReview: true, dicomNovelty: true }),
  reviewDicom: async ({ key, mask: name }) => {
    const label = name.split('/').at(-1);
    const more = {
      'Left kidney': { denseFoci: [measuredFocus], focusHistory: raisedHistory, novelty: noveltyOf([measuredRegion], { sets: measuredSets }) },
      Liver: { liverDensity: measuredLiver, changes: [{ fromDate: '2025-01-10', toDate: '2025-07-09', flagged: ['volume', 'meanHu'], volumePercent: 12, meanDifferenceHu: -11, uncertainty: { volumePercent: errorOf(4), meanDifferenceHu: errorOf(5) }, limits: [] }] },
    }[key === 'dicom/s2/a' ? label : ''];
    return reviewOf({ key: name, label }, label === 'Liver' ? [areaCandidate({ uncertainty: { volumeMl: errorOf(0.3), meanHu: errorOf(2) }, deviation: { cnr: 2.5 } })] : [], more);
  },
};
const analyse = async () => {
  await openStation({ answers });
  await press('Analyse this date');
  await settle(10);
};

test('a focus has its errors, its change, and its place on the dates that do not show it', async () => {
  await analyse();
  expect(side().getByText('in the collecting system, middle third, 5.2 ± 1.4 mm, highest 900 HU')).toBeTruthy();
  expect(side().getByText('densest part 800 HU (780 to 1,100)')).toBeTruthy();
  expect(side().getByText('21 robust standard deviations from the organ, tissue next to it 31 HU, contrast to noise 40')).toBeTruthy();
  await act(async () => fireEvent.click(side().getByRole('button', { name: /^1\. Possible stone/ })));
  const rows = side().getByRole('table', { name: 'This focus on every date' });
  expect(within(rows).getAllByRole('row').slice(3).map(({ cells }) => [...cells].map(({ textContent }) => textContent))).toEqual([['2025-01-10', '–', '78 HU', '–', 'raised density'], ['2025-07-09', '5.2 ± 1.4 mm', '900 HU', '1 mm (up to 3 mm)', 'present']]);
  expect(side().getByText('2025-07-09 against 2023-01-10: largest diameter +1.2 ± 2 mm, within the measurement error; volume +30 ± 17 mm³; densest part +5 ± 29 HU, within the measurement error.')).toBeTruthy();
  const places = within(side().getByRole('list', { name: 'Its place on dates that do not show it' }));
  expect(places.getAllByRole('listitem')).toHaveLength(2);
  expect(places.getByText(/The place cannot be judged: contrast medium\.$/, { selector: 'p' })).toBeTruthy();
  expect(places.getByText(/No dense focus, but the density at its place is raised\.$/, { selector: 'p' })).toBeTruthy();
  expect(places.getByText('highest 78 HU over 2 mm, 3 HU below the tissue around it')).toBeTruthy();
  const errors = within(side().getByText('Measurement errors').closest('details'));
  expect(errors.getAllByRole('listitem').map(({ textContent }) => textContent)).toEqual(['Largest diameter ± 1.4 mm: voxel size 1.2, other 0.72', 'Volume ± 12 mm³: voxel size 12', 'Densest part ± 20 HU: voxel size 20']);
  await press('Show the place of 2025-01-10');
  expect(screen.getByRole('region', { name: 'Two dates' })).toBeTruthy();
});

test('other areas, unusual regions and the liver have theirs', async () => {
  await analyse();
  expect(side().getByText(/^Less dense than the rest of the organ: -24 HU, mean 8 ± 2 HU$/)).toBeTruthy();
  expect(side().getByText(/^3\.1 times the spread of the organ, 1\.2 ± 0\.3 ml$/)).toBeTruthy();
  expect(side().getByText('the score is above that of 99.2 % of 1,340 cubes: its earlier dates')).toBeTruthy();
  expect(side().getByText('Other patients: 2 left out for another sex or a distant age band; sex or age not known for 1.')).toBeTruthy();
  expect(side().getByText(/^Compared with its earlier dates: 2 % of 140 comparable places without a finding/)).toBeTruthy();
  expect(side().getByText('Liver minus spleen: -13.8 ± 2.5 HU, liver to spleen ratio 0.74 ± 0.05.')).toBeTruthy();
  expect(side().getByText(/volume \+12 ± 4 %, mean -11 ± 5 HU/)).toBeTruthy();
  expect(demographicsText({ demographics: { filter: 'none', reason: 'the study does not state both', leftOut: 0, unknown: 0 } })).toBe('Other patients: not limited to patients of the same sex and a similar age: the study does not state both.');
  expect(demographicsText({ demographics: { filter: 'none', leftOut: 0, unknown: 0 } })).toBe('Other patients: not limited to patients of the same sex and a similar age.');
});

test('a change of an organ within its error is not marked, and the chart has a bar for it', async () => {
  const timeline = patient();
  const [before, now] = timeline.studies.map(({ series }) => series[0].masks);
  before[0] = mask(1, 'Left kidney', { uncertainty: { volumeMm3: errorOf(20000), meanHu: errorOf(1) } });
  now[0] = mask(2, 'Left kidney', { uncertainty: { volumeMm3: errorOf(20000), meanHu: errorOf(1) } });
  await openStation({ timeline });
  const kidney = within(side().getByRole('heading', { name: 'Left kidney' }).closest('li'));
  expect(kidney.queryByText('To review')).toBeNull();
  expect(kidney.getByRole('row', { name: /^Change -20 ± 28 ml \(-25 %\), within the measurement error/ })).toBeTruthy();
  expect(document.querySelectorAll('[data-error]')).toHaveLength(2);
});
