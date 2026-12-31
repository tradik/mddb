import { Check, Eye, EyeOff } from 'lucide-react';
import { useAction } from '@panel/lib/use-action';
import { madeBy } from '../lib/outlines';
import { volumeText } from '../lib/mask-size';
import ErrorNote from '../ui/ErrorNote';
import { button, icon } from '../ui/styles';

const small = `${button} min-h-7! px-2! text-xs!`;

/**
 * The outlines stored for one organ, the one in use first. Another one can be
 * laid over the images as a white line, and with write access be put to use.
 */
export default function Outlines({ label, outlines, previews, onPreview, onUse }) {
  const { busy, error, run } = useAction();
  return (
    <section aria-label={`Outlines of the ${label.toLowerCase()}`} className="space-y-2 text-xs">
      <h4 className="font-medium">Outlines of this organ</h4>
      <ul className="space-y-2">
        {outlines.map((mask, at) => {
          const isShown = previews.includes(mask.key);
          const name = `the outline by ${madeBy(mask)}`;
          return (
            <li key={mask.key} className="space-y-1">
              <p><span className="font-medium first-letter:uppercase inline-block">{madeBy(mask)}</span>, {volumeText(mask)}, {mask.reviewStatus}</p>
              {at === 0 ? <p className="flex items-center gap-1.5 text-mark"><Check {...icon} /> In use for measurements, reports and comparisons</p> : (
                <div className="flex flex-wrap gap-2">
                  <button type="button" aria-pressed={isShown} aria-label={`${isShown ? 'Hide' : 'Show'} ${name}`} className={small} onClick={() => onPreview(mask)}>{isShown ? <EyeOff {...icon} /> : <Eye {...icon} />} {isShown ? 'Hide' : 'Show as a white line'}</button>
                  {onUse && <button type="button" disabled={busy} aria-label={`Use ${name}`} className={small} onClick={() => void run(() => onUse(mask))}>Use this one</button>}
                </div>
              )}
            </li>
          );
        })}
      </ul>
      <ErrorNote error={error} />
    </section>
  );
}
