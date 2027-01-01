import { Bone, LoaderCircle, MousePointerClick } from 'lucide-react';
import { formatValue } from '@panel/lib/dicom-format';
import ErrorNote from '../ui/ErrorNote';
import { button, icon } from '../ui/styles';

/** Further away than this an organ says less about where a place lies. */
const FAR_MM = 15;

/** How far away the organ or vertebra is; `better` is the place that would be more exact. */
function awayText(distanceMm, better) {
  const warning = distanceMm > FAR_MM ? `, which is less exact than ${better}` : '';
  return `${formatValue(Math.round(distanceMm))} mm away${warning}`;
}

/** Which organ or vertebra carries a chosen place to the other dates. */
function placeText({ date, guide, distanceMm, isLevel }) {
  const from = `The place chosen on ${date}`;
  if (!guide) return `${from}. No organ is extracted there, so the other dates are shown at the same position in the scan, which is only approximate.`;
  if (isLevel) {
    const away = distanceMm === 0 ? '' : `, about ${awayText(distanceMm, 'beside it')}`;
    return `${from}, carried to the other dates by the spine. The nearest vertebra is ${guide}${away}.`;
  }
  const where = distanceMm === 0 ? 'which holds it' : `the nearest organ, ${awayText(distanceMm, 'inside it')}`;
  return `${from}, carried to the other dates by the ${guide.toLowerCase()}, ${where}.`;
}

/** Below the bar: what is being looked for, what to click and where a chosen place comes from. */
export default function TargetNote({ station }) {
  const { overTime, review, systems, seriesList } = station;
  const { target, isPicking, isSeeking, isPlacing, placeError, change } = overTime;
  const isSearching = isSeeking && review.at;
  const isPlace = target?.kind === 'place';
  if (!isPicking && !isSearching && !isPlace && !isPlacing && !placeError) return null;
  /** Beside an organ the organ says more than the spine. A place without an organ has no distance. */
  const isNear = isPlace && target.place.distanceMm <= FAR_MM;
  const canUseSpine = isPlace && !target.place.isLevel && !target.place.isBySpine && !isNear && systems.systems.some(({ id }) => id === 'spine');
  const useSpine = () => overTime.openPlace(seriesList.find(({ key }) => key === target.place.seriesKey), { voxel: target.place.voxel }, true);
  let text = isPlace && placeText(target.place);
  if (isPicking) text = 'Click the place in any of the images. It is then shown on every date.';
  else if (isPlacing) text = 'Finding the place on every date…';
  else if (isSearching) text = `Looking for possible stones: ${review.at.label}, ${review.at.date}. The view moves to the first one, unless you move it before.`;
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-line bg-panel px-3 py-1.5 text-sm">
      {(isSearching || isPlacing) && <LoaderCircle className="h-4 w-4 animate-spin text-mark motion-reduce:animate-none" aria-hidden="true" />}
      <output className={isPicking ? 'font-semibold text-mark' : 'text-ink-soft'}>{text}</output>
      {isPicking && <button type="button" className={button} onClick={() => change({ isPicking: false })}>Cancel</button>}
      {isPlace && !isPicking && <button type="button" className={button} onClick={() => change({ isPicking: true })}><MousePointerClick {...icon} /> Click another place</button>}
      {canUseSpine && !isPicking && <button type="button" className={button} disabled={isPlacing} onClick={useSpine}><Bone {...icon} /> Use the spine</button>}
      <ErrorNote error={placeError} />
    </div>
  );
}
