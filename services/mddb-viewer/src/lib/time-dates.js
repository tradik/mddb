/** The dates of an organ, and the colour and the sign each has in every view. */
import { canSegment, mainSeries } from '@panel/lib/dicom-format';
import { liveMasks } from '@panel/lib/dicom-masks';

/** The name of what is shown when no organ is. */
export const WHOLE = 'Whole scan';

const COLORS = ['#90caf9', '#f48fb1', '#ffcc80', '#80cbc4', '#ce93d8', '#fff59d', '#ffab91', '#c5e1a5'];

/** The signs of marked areas, as paths around 0 0. */
const SIGNS = [
  { name: 'square', path: 'M-7 -7H7V7H-7Z' },
  { name: 'triangle', path: 'M0 -9L9 7H-9Z' },
  { name: 'circle', path: 'M8 0A8 8 0 1 1 -8 0A8 8 0 1 1 8 0Z' },
  { name: 'cross', path: 'M-9 0H9M0 -9V9' },
  { name: 'diamond', path: 'M0 -10L10 0L0 10L-10 0Z' },
  { name: 'saltire', path: 'M-7 -7L7 7M7 -7L-7 7' },
];

const inSeries = (series, label) => liveMasks(series).find((mask) => mask.label.toLowerCase() === label.toLowerCase());

/**
 * One entry per study date, oldest first: `{ key, date, series, mask, color,
 * sign }`. `mask` is undefined on a date where the organ is not extracted, and
 * a date without a CT series that could hold it is left out. The series
 * `chosenKey` stands for its date whether it has the organ or not.
 */
export function datesOf(studies, seriesList, label, chosenKey) {
  const own = ({ series }) => series.map(({ key }) => seriesList.find((item) => item.key === key));
  return studies
    .map((study) => {
      const all = own(study);
      const series = all.find(({ key }) => key === chosenKey) ?? all.find((item) => inSeries(item, label)) ?? mainSeries(all.filter((item) => canSegment(item) && item.sliceCount > 1));
      return series && { key: series.key, date: study.studyDate, series, mask: inSeries(series, label) };
    })
    .filter(Boolean)
    .map((entry, i) => ({ ...entry, color: COLORS[i % COLORS.length], sign: SIGNS[i % SIGNS.length] }));
}
