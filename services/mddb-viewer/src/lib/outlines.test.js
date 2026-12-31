import { describe, expect, test } from 'vitest';
import { choiceError, madeBy, modelName, outlinesOf, plainTail, seriesOfMask, structureText } from './outlines';
import { jobText, seriesText } from './segmenter-job';
import { fileFacts, sizeText } from './attachments';

describe('outlines', () => {
  test('what made one', () => {
    expect([{ source: 'builtin' }, { source: 'seeds' }, { source: 'imported' }, {}, { source: 'segmenter', model: { id: 'm' } }].map(madeBy)).toEqual(['the server', 'a click', 'imported', null, 'model m']);
    expect(modelName({ id: 'm', version: '3' })).toBe('m 3');
  });
  test('those of one organ, by its name or by the label', () => {
    const spareMasks = [{ label: 'x', organ: 'liver' }, { label: 'DUODENUM' }];
    expect(outlinesOf({ spareMasks }, { label: 'Liver', organ: 'liver' })).toHaveLength(2);
    expect(outlinesOf({ spareMasks }, { label: 'duodenum' })).toHaveLength(2);
  });
  test('a refused choice is said in plain words', () => {
    const failed = Object.assign(new Error('x'), { status: 500 });
    expect(choiceError(failed)).toBe(failed);
    const refused = (body) => choiceError({ status: 409, body });
    expect(refused({ reason: 'noOrgan' }).message).toMatch(/no organ the server knows/);
    expect([refused({ error: 'the series changed' }), refused()].map(({ message }) => message)).toEqual([expect.stringMatching(/it is out of date/), expect.stringMatching(/it is out of date/)]);
  });
  test('names and keys', () => {
    expect(structureText({ name: 'lung_upper_lobe' })).toBe('lung upper lobe');
    expect(seriesOfMask({ key: 'dicom/a/b/masks/c' })).toBe('dicom/a/b');
    expect(['liver', 'model-0a1b2c3d-leftkidney', 'model-0a1b2c3d-duodenum'].map(plainTail)).toEqual(['liver', 'Left kidney', 'duodenum']);
  });
});

test('states a later server may add are shown as they are', () => {
  expect(jobText({ state: 'paused', series: [] })).toBe('paused');
  expect(seriesText({ state: 'paused', masks: [] })).toBe('paused');
});

test('the size and type of a file', () => {
  expect([6, 340000, 1234567].map(sizeText)).toEqual(['6 bytes', '340 kB', '1.2 MB']);
  expect(fileFacts({ type: 'application/pdf', sizeBytes: 6, createdBy: 'ann' })).toBe('PDF, 6 bytes, added by ann');
  expect(fileFacts({ type: 'text/plain', sizeBytes: 6 })).toBe('text, 6 bytes');
});
