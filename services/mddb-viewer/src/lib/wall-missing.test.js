import { expect, test } from 'vitest';
import { wallOf } from '../../test/wall-bowel-env';
import { wallNotes, wallTables } from './wall';

test('a groin without a structure that can be measured says why, and never 0', () => {
  const wall = wallOf();
  const groin = { ...wall.groin, left: { ...wall.groin.left, calibreMm: null, areaCm2: null, reason: 'No structure was found.' }, right: { ...wall.groin.right, calibreMm: null } };
  const { rows } = wallTables({ ...wall, groin }).find(({ title }) => title === 'Groins');
  expect(rows[0]).toEqual({ name: 'Left, thickest structure', value: 'not measured', from: 'No structure was found' });
  expect(rows[2]).toEqual({ name: 'Right, thickest structure', value: 'not measured', from: '' });
});

test('a doubtful umbilicus says why', () => {
  expect(wallNotes(wallOf({ umbilicus: { reason: 'the patient lies on the front.' } }))).toContain('The place of the umbilicus: the patient lies on the front.');
});
