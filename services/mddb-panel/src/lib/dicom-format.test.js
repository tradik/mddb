// dicom-format and dicom-error: the plain wording of the Imaging page.
import { describe, test, expect } from 'vitest';
import {
  HU_RANGES, allSeries, burnedInLabel, formatCount, formatDifference, formatPercent, formatValue, geometryLabel,
  isUsable, mainSeries, pictureAlt, seriesFacts, seriesLabel, studyChoices, unusableReason,
} from './dicom-format';
import { dicomErrorLine, dicomErrorParts } from './dicom-error';
import { apiFailure, seriesOf, twoStudies } from '../../test/imaging-fixtures.js';

describe('numbers', () => {
  test('a value the server left out is a dash, zero is a number', () => {
    expect([formatValue(undefined), formatValue(null), formatValue(0)]).toEqual(['—', '—', '0']);
    expect(formatCount(1234567)).toBe('1,234,567');
    expect(formatValue(91699.234)).toBe('91,699');
  });

  test('differences and percents carry their sign', () => {
    expect([formatDifference(0.07), formatDifference(-3), formatDifference(0)]).toEqual(['+0.07', '-3', '0']);
    expect([formatPercent(35), formatPercent(-12.34), formatPercent(undefined)]).toEqual(['+35 %', '-12.3 %', '—']);
  });
});

test('the ranges are named by their bounds', () => {
  expect(HU_RANGES.map((r) => r.label)).toEqual(['-1024..-900', '-900..-500', '-500..-150', '-150..-20', '-20..100', '100..300', '300..3071']);
});

describe('series', () => {
  test('the label names what is known', () => {
    expect(seriesLabel({ ...seriesOf(1), studyDate: '2025-01-10' })).toBe('2025-01-10 · CT · CHEST · 80 slices · kernel K40');
    expect(seriesLabel({ modality: 'DX', bodyPart: '', sliceCount: 1 })).toBe('DX · 1 image');
  });

  test('the facts of a complete CT series', () => {
    expect(seriesFacts(seriesOf(1))).toEqual([
      'Slice thickness 1 mm', 'Pixel spacing 0.8 × 0.8 mm', 'Scanned length 80 mm', 'Tube voltage 120 kV', 'Contrast agent: no',
      'Values in HU', 'Burned-in text: no', 'Import complete', 'Images stored',
    ]);
  });

  test('the facts of a series that says little and is not finished', () => {
    const series = {
      contrast: 'unknown', burnedIn: 'unknown', calibrated: false, geometryIssues: ['sliceGap', 'other'], importState: 'partial', hasPixels: false,
    };
    expect(seriesFacts(series)).toEqual([
      'Contrast agent: not stated', 'Values not calibrated', 'Burned-in text: not stated', 'Geometry: slices missing, other', 'Import not finished', 'No images stored',
    ]);
  });

  test('only a finished series with pixels is usable', () => {
    expect(isUsable(seriesOf(1))).toBe(true);
    expect(isUsable(seriesOf(1, { importState: 'partial' }))).toBe(false);
    expect(isUsable(seriesOf(1, { hasPixels: false }))).toBe(false);
  });

  test('allSeries carries the date of the study', () => {
    expect(allSeries(twoStudies().studies).map((s) => [s.key, s.studyDate])).toEqual([['dicom/s1/a', '2025-01-10'], ['dicom/s2/a', '2025-07-09']]);
  });
});

test('burned-in state and geometry codes', () => {
  expect(burnedInLabel('yes')).toBe('Burned-in text: yes');
  expect(geometryLabel(['irregularSpacing', 'duplicatePosition'])).toBe('uneven slice spacing, more than one slice at the same position');
});

test('the alternative text counts from 1 and names the mask', () => {
  const info = { index: 11, center: 40, width: 400 };
  expect(pictureAlt('Coronal', info, 80)).toBe('Coronal image 12 of 80, window 40/400');
  expect(pictureAlt('Axial', { ...info, outline: 'left' }, 80)).toBe('Axial image 12 of 80, window 40/400, outline of the mask "left"');
});

test('the series that shows most opens for a study', () => {
  const list = [seriesOf(1, { sliceCount: 1 }), seriesOf(2), seriesOf(3), seriesOf(4, { sliceCount: 900, hasPixels: false })];
  expect(mainSeries(list)).toBe(list[1]);
  expect(mainSeries([list[3]])).toBeUndefined();
  expect([unusableReason(list[3]), unusableReason(seriesOf(1, { importState: 'partial' }))]).toEqual(['No images stored', 'Import not finished']);
});

test('studyChoices lists each value once, sorted, without empty ones', () => {
  const documents = [
    { meta: { subjectId: ['b'], bodyPart: ['CHEST'], modality: ['CT'] } },
    { meta: { subjectId: ['a'], modality: ['CT'] } },
    { meta: { subjectId: ['b'], bodyPart: [''], modality: ['DX'] } },
  ];
  expect(studyChoices(documents)).toEqual({ subjects: ['a', 'b'], bodyParts: ['CHEST'], modalities: ['CT', 'DX'] });
  const subjects = ['b', 'B', 'a', 'a10', 'a2', 'ą'].map((id) => ({ meta: { subjectId: [id] } }));
  expect(studyChoices(subjects).subjects).toEqual(['B', 'a', 'a10', 'a2', 'b', 'ą']); // by character code
});

describe('refusals', () => {
  test.each([
    [403, 'Access refused'],
    [404, 'Not found'],
    [409, 'Not available for this series'],
    [501, 'This server cannot do this yet'],
    [500, 'The request failed'],
  ])('%i', (status, title) => {
    expect(dicomErrorParts(apiFailure(status, 'why'))).toEqual({ title, detail: 'why' });
  });

  test.each([
    ['notConfigured', 'No language model is set up for descriptions'],
    ['burnedIn', 'Not sent: the images contain burned-in text'],
    ['something new', 'Not available for this series'],
  ])('a reason says more than the status: %s', (reason, title) => {
    expect(dicomErrorParts(apiFailure(409, 'why', { error: 'why', reason })).title).toBe(title);
  });

  test('a module that is off, and an error without a body', () => {
    expect(dicomErrorParts(apiFailure(404, 'feature disabled', { error: 'feature disabled', feature: 'dicom' })).title)
      .toBe('Medical imaging is switched off on this server');
    expect(dicomErrorLine(new Error('Failed to fetch'))).toBe('The request failed: Failed to fetch');
    expect(dicomErrorParts(apiFailure(503, 'x', null)).detail).toBe('API Error (503): x');
  });
});
