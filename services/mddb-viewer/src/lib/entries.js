/** What clinicians entered that belongs to something on screen: a finding, an organ or a study. */
import { findingKeyOf } from './areas';
import { isFocus } from './dense-foci';
import { groupOf, sideOfOrgan } from './events';
import { maskOfFocus } from './focus-masks';
import { ORGANS } from './organs';

/**
 * The keys an entry can name a finding by: its outlines and the places of its
 * decisions, on every date it was seen. `link` is the one a new entry gets, or
 * undefined while neither an outline nor a decision is stored.
 */
export function keysOfFinding(area, seriesList) {
  const dates = isFocus(area) ? [{ seriesKey: area.seriesKey, focus: area }, ...area.dates.filter(({ focus }) => focus)] : [];
  const found = dates.flatMap(({ seriesKey, focus }) => {
    const series = seriesList.find(({ key }) => key === seriesKey);
    return series ? [{ mask: maskOfFocus(series, focus)?.key, decision: findingKeyOf(seriesKey, 'focus', area.label, focus.centre) }] : [];
  });
  const masks = found.flatMap(({ mask }) => mask ?? []);
  const isDecided = seriesList.some(({ findings }) => findings.some(({ key }) => key === area.findingKey));
  return { keys: [area.findingKey, ...masks, ...found.map(({ decision }) => decision)], link: masks[0] ?? (isDecided ? area.findingKey : undefined) };
}

/** Notes and results; what happened besides them stands in the timeline of the patient. */
const isStated = ({ kind }) => ['note', 'result'].includes(groupOf(kind));
export const entriesAbout = (events, { keys }) => events.filter((event) => isStated(event) && keys.includes(event.finding));

/** Whether an entry about "kidney, left side" is one about "Left kidney". */
function isOrgan({ organ, side }, label) {
  const own = ORGANS.find(({ name }) => name === organ)?.label;
  if (own) return own.toLowerCase() === label.toLowerCase();
  const name = ORGANS.find((item) => item.label.toLowerCase() === label.toLowerCase())?.name;
  return organ === 'kidney' && Boolean(sideOfOrgan(name)) && [undefined, 'both', sideOfOrgan(name)].includes(side);
}
/** The notes and results for a study or one of its organs, without those that already `stand` beside a finding. */
export const entriesOfStudy = (events, { study, labels, standing }) => events.filter((event) => isStated(event) && !standing.includes(event.key)
  && (event.study === study.key || (event.organ && labels.some((label) => isOrgan(event, label)))));
