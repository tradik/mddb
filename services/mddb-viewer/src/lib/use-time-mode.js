import { useEffect } from 'react';
import { liveMasks } from '@panel/lib/dicom-masks';
import { canHoldFoci, isPossibleStone } from './dense-foci';
import { guidesOf } from './guides';
import { ORGANS } from './organs';
import { WHOLE, datesOf } from './time-dates';

/** The first organ with a usable outline on two dates, or the whole scan. */
function firstOrgan(dates) {
  const labels = dates.flatMap(({ series }) => guidesOf(series).map(({ label }) => label));
  const isShared = (label) => labels.filter((item) => item === label).length > 1;
  return [...ORGANS.map(({ label }) => label), ...labels].find(isShared) ?? WHOLE;
}

/**
 * How the station enters the view over time. `enter()` goes back to what was
 * shown there, or else to a possible stone, the first organ two dates have, or
 * the whole scan. The organs that can hold stones are analysed for that, newest date
 * first, and the view moves to the first possible stone unless the person has
 * moved it by then. `isPossible` says that there are two dates to show.
 */
export function useTimeMode({ studies, seriesList, overTime, review, canReview }) {
  const dates = datesOf(studies, seriesList, WHOLE);
  const stone = review.areas.find(isPossibleStone);
  /** The jobs of the review that were not done yet. */
  const analyse = (jobs) => {
    const done = new Set(review.results.map(({ mask }) => mask.key));
    const open = jobs.filter(({ mask }) => !done.has(mask.key));
    if (open.length > 0) void review.analyse(open);
  };
  const { isOpen, isSeeking } = overTime;
  useEffect(() => {
    if (isOpen && isSeeking && stone) review.select(stone);
  });

  return {
    isPossible: dates.length > 1,
    enter: () => {
      if (overTime.label !== null) overTime.resume();
      else if (stone) overTime.openAt(stone);
      else {
        overTime.open(firstOrgan(dates), true);
        if (canReview) analyse(dates.toReversed().flatMap(({ series }) => guidesOf(series).filter(({ label }) => canHoldFoci(label)).map((mask) => ({ series, mask }))));
      }
    },
    /** The place of an area on every date. The other dates are analysed too, for their own signs. */
    showArea: (area) => {
      analyse(seriesList.flatMap((series) => liveMasks(series, area.label).map((mask) => ({ series, mask }))));
      overTime.openAt(area);
    },
  };
}
