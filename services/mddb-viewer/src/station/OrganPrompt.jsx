import { Check, LoaderCircle, MousePointerClick, Plus, Trash2, X } from 'lucide-react';
import { cautionsOf, volumeText } from '../lib/mask-size';
import { clickPrompt, focusPrompt } from '../lib/organs';
import ErrorNote from '../ui/ErrorNote';
import { button, icon, primary } from '../ui/styles';

/** The stored result of an extraction, to keep, refine or discard. */
function Result({ canClick, organs: { canAddPoint, review, addPoint, keep, discard } }) {
  return (
    <>
      <span className="mr-auto text-sm">
        <strong className="font-semibold">{review.label}: {volumeText(review)}.</strong>{cautionsOf(review).map((caution) => ` ${caution}`)} {review.confidence !== undefined && ` Found by the server, algorithm confidence ${review.confidence.toFixed(2)}.`} Go through the images and check the outline: it can miss a part or run into a neighbour.
      </span>
      <button type="button" className={primary} onClick={keep}><Check {...icon} /> Keep</button>
      {canClick && canAddPoint && <button type="button" className={button} onClick={addPoint}><Plus {...icon} /> Add a point</button>}
      <button type="button" className={button} onClick={discard}><Trash2 {...icon} /> Discard</button>
    </>
  );
}

/** The search of the server: what it works on, or what it could not find and why. */
function Search({ organs: { locate, arm }, series, canClick }) {
  const { at, refusals, cancel, dismiss } = locate;
  if (at) {
    return (
      <output className="flex flex-wrap items-center gap-2">
        <LoaderCircle {...icon} className="h-5 w-5 animate-spin text-mark motion-reduce:animate-none" />
        <span className="mr-auto text-sm font-medium">Finding the {at.label.toLowerCase()}{at.total > 1 && `, ${at.place} of ${at.total}`}… This can take a minute.</span>
        <button type="button" className={button} onClick={cancel}><X {...icon} /> Cancel</button>
      </output>
    );
  }
  return (
    <>
      <ul className="space-y-2">
        {refusals.map(({ label, series: { key, studyDate }, error }) => (
          <li key={label} className="flex flex-wrap items-start gap-2">
            <h3 className="w-32 pt-2 text-sm font-medium">{label}, <span className="font-mono text-xs">{studyDate}</span></h3>
            <ErrorNote error={error} className="min-w-60 flex-1" />
            {canClick && key === series.key && <button type="button" className={button} onClick={() => arm(label)}><MousePointerClick {...icon} /> Point to it yourself</button>}
          </li>
        ))}
      </ul>
      <button type="button" className={button} onClick={dismiss}>Close</button>
    </>
  );
}

/** What to click for the organ, or that it is being extracted. */
function promptText({ armed, parent, busy, points }) {
  if (busy) return `Extracting the ${armed.toLowerCase()}…`;
  return parent ? focusPrompt(parent.label) : clickPrompt(armed, points.length);
}

/** One line above the images while an organ is extracted: what to click, the wait, and the result. */
export default function OrganPrompt({ station: { organs, main, overTime } }) {
  const { armed, busy, error, review, cancel, locate } = organs;
  if (locate.at || locate.refusals.length > 0) {
    return (
      <section aria-label="Extract an organ" className="space-y-2 border-b border-mark bg-panel px-3 py-2">
        <Search organs={organs} series={main.series} canClick={!overTime.isOpen} />
      </section>
    );
  }
  if (!armed && !review) return null;
  return (
    <section aria-label="Extract an organ" className="space-y-2 border-b border-mark bg-panel px-3 py-2">
      <output className="flex flex-wrap items-center gap-2">
        {armed ? (
          <>
            {busy ? <LoaderCircle {...icon} className="h-5 w-5 animate-spin text-mark motion-reduce:animate-none" /> : <MousePointerClick {...icon} className="h-5 w-5 text-mark" />}
            <span className="mr-auto text-sm font-medium">{promptText(organs)}</span>
            <button type="button" className={button} onClick={cancel}><X {...icon} /> Cancel</button>
          </>
        ) : <Result organs={organs} canClick={!overTime.isOpen} />}
      </output>
      <ErrorNote error={error} />
    </section>
  );
}
