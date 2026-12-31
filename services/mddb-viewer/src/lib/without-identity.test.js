import { expect, test } from 'vitest';
import { stoneFactsOf, stoneHistory } from '../../test/stone-env';
import { withoutIdentity } from './without-identity';

const finding = (patch) => ({ organ: 'left kidney', facts: [], ...patch });
const results = { header: [['Patient ID', 'x'], ['Modality', 'CT']], findings: [], refused: [], organs: [], overTime: [], densityOverTime: [] };

test('the name somebody made up for an outline does not leave the page', () => {
  const { findings: [made, known] } = withoutIdentity({ ...results, organs: [{ label: 'Made-up name' }, { label: 'Left kidney' }], findings: [finding({ organ: 'made-up name', note: 'typed' }), finding({ outline: 'typed' })] }, '2025-07-09');
  expect(made).toMatchObject({ organ: 'Other structure', note: '' });
  expect(known).toMatchObject({ organ: 'left kidney', outline: undefined });
});

test('the dates of a possible stone become times before the study', () => {
  const area = { stoneFacts: stoneFactsOf(), stoneHistory };
  const { findings: [stone, other], refused: [alone] } = withoutIdentity({ ...results, findings: [finding({ area }), finding({ area: { kind: 'area' } })], refused: [finding({ area: { stoneHistory: { ...stoneHistory, overall: null } } })] }, '2025-07-09');
  expect(stone.area.stoneHistory.dates.map(({ date }) => date)).toEqual(['about 18 months before this study', 'about 12 months before this study', 'about 6 months before this study', 'this study']);
  expect(stone.area.stoneHistory.overall).toMatchObject({ from: 'about 18 months before this study', to: 'this study' });
  expect(JSON.stringify(stone.area)).not.toMatch(/\d{4}-\d{2}-\d{2}/);
  expect(alone.area.stoneHistory.overall).toBeNull();
  expect(other.area).toEqual({ kind: 'area' });
});
