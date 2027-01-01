import { useCallback, useMemo } from 'react';
import { volumeText } from '../lib/mask-size';
import { nearText } from '../lib/near-values';
import { isOversized } from '../lib/organs';
import { fitText, isApproximate } from '../lib/registration';
import { CUTS, cutLevels, paintLevels } from '../lib/region-planes';
import { beforeNewest, historyText } from '../lib/time-target';
import CutSigns from './CutSigns';
import CutFrame from './CutFrame';
import CutOutline from './CutOutline';
import DateNote from './DateNote';
import LevelsCanvas from './LevelsCanvas';

/** One date: the cut through its images, the outline of the organ and its marked areas. */
export default function CutPane({ station, date, isFirst }) {
  const { overTime, isInverted, review } = station;
  const { plane, point, grid, regions, window, hasOutlines, target, dates } = overTime;
  const region = regions[date.key];
  const { cube, done, total, stored, placement } = region;
  const cut = CUTS[plane];
  const mm = point[cut.through];
  // `done` says that the cube, which is filled in place, has new slices.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const levels = useMemo(() => cutLevels(cube, grid, cut, mm), [cube, grid, cut, mm, done]);
  const paint = useCallback((pixels) => paintLevels(pixels, levels, stored, window), [levels, stored, window]);
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const near = useMemo(() => nearText(region, grid, point), [cube, grid, point, done]);
  const isReading = !region.error && done !== total;
  const finding = target.kind === 'finding' ? review.areas.find(({ id }) => id === target.id) : null;
  const found = historyText(finding, date);
  /** What lies on the images, once the frame knows their place. */
  const marks = ({ placeOf, box, geometry }) => (
    <>
      {hasOutlines && region.mesh && <CutOutline region={region} overTime={overTime} color={date.color} box={box} geometry={geometry} />}
      <CutSigns station={station} date={date} placeOf={placeOf} />
    </>
  );
  return (
    <CutFrame station={station} dateKey={date.key} label={date.date} color={date.color} isFirst={isFirst}
      title={(
        <>
          <h3 className="text-sm font-semibold" style={{ color: date.color }}>{date.date}</h3>
          <p>{beforeNewest(date.date, dates.at(-1).date)}</p>
          {found && <p className="font-semibold" style={{ color: date.color }}>{found}</p>}
          {date.mask && <p>{volumeText(date.mask)}</p>}
          {date.mask && isOversized(date.mask) && <p className="text-warn">Check the outline</p>}
          {!isApproximate(placement) && <p className="text-ink-soft">{fitText(placement)}</p>}
          {!isReading && <p>{near}</p>}
          {isReading && <output className="block text-ink-soft">Reading{total && ` ${Math.round((done / total) * 100)} %`}</output>}
        </>
      )}
      note={<DateNote station={station} date={date} placement={placement} />}
      marks={marks}>
      {(box, geometry) => <LevelsCanvas geometry={geometry} box={box} paint={paint} role="img" aria-label={`Cut through the study of ${date.date}`} style={{ filter: isInverted ? 'invert(1)' : undefined }} />}
    </CutFrame>
  );
}
