import { useState } from 'react';
import { ChevronDown, Crosshair, Eye, EyeOff, MousePointerClick, Rotate3d, ScanSearch, Trash2, TrendingUp } from 'lucide-react';
import { maskFacts } from '@panel/lib/dicom-masks';
import { canHoldFoci } from '../lib/dense-foci';
import { isFocusMask } from '../lib/focus-masks';
import { cautionsOf, volumeText } from '../lib/mask-size';
import { isOversized } from '../lib/organs';
import { madeBy } from '../lib/outlines';
import { plural } from '../lib/worklist';
import Outlines from '../segmenter/Outlines';
import IconButton from '../ui/IconButton';
import { button, icon } from '../ui/styles';
import FocusSize from './FocusSize';
import OrganIcon from './OrganIcon';

function Details({ mask, caveats = [], outlines, previews, onPreview, onUse, collection, series, look, onLook, onGoTo, onExtract, onPointAtFocus, onDelete }) {
  const [isDeleting, setDeleting] = useState(false);
  return (
    <div className="space-y-3 border-l-2 border-line pb-3 pl-3 text-sm">
      <div className="flex items-center gap-3 text-ink-soft">
        <label className="flex items-center gap-2">Colour <input type="color" value={look.color} onChange={(e) => onLook({ color: e.target.value })} className="h-6 w-8 cursor-pointer rounded-sm border border-edge bg-black" /></label>
        <label className="flex min-w-0 flex-1 items-center gap-2">Opacity <input type="range" min={10} max={100} step={5} value={look.opacity} onChange={(e) => onLook({ opacity: Number(e.target.value) })} className="min-w-0 flex-1" /></label>
      </div>
      {cautionsOf(mask).map((caution) => <p key={caution} className="text-xs text-warn">{caution}</p>)}
      {caveats.map((caveat) => <p key={caveat} className="text-xs text-ink-soft">{caveat}</p>)}
      {isFocusMask(mask) && <FocusSize collection={collection} series={series} mask={mask} />}
      <ul className="text-xs text-ink-soft">{maskFacts(mask).map((fact) => <li key={fact}>{fact}</li>)}</ul>
      {outlines.length > 1 && <Outlines label={mask.label} outlines={outlines} previews={previews} onPreview={onPreview} onUse={onUse} />}
      <div className="flex flex-wrap gap-2">
        <button type="button" className={button} onClick={onGoTo}><Crosshair {...icon} /> Go to</button>
        {onExtract && <button type="button" className={button} onClick={onExtract}><ScanSearch {...icon} /> Extract again</button>}
        {onPointAtFocus && canHoldFoci(mask.label) && <button type="button" className={button} onClick={onPointAtFocus}><MousePointerClick {...icon} /> Extract a dense focus in it</button>}
        {onDelete && <button type="button" className={button} onClick={() => (isDeleting ? onDelete() : setDeleting(true))}><Trash2 {...icon} /> {isDeleting ? 'Delete for everyone?' : 'Delete'}</button>}
      </div>
    </div>
  );
}

/** One organ of the open series: extracted, with its volume and how it is drawn, or not yet. `children` are the foci in it. */
export default function OrganRow({ label, name = label, mask, look, state, isWaiting, onOverTime, onShow3d, onExtract, hasMaker, children, ...details }) {
  const { onLook } = details;
  const [isOpen, setOpen] = useState(false);
  if (!mask) {
    return (
      <li>
        <button type="button" disabled={!onExtract} aria-pressed={isWaiting} onClick={onExtract}
          className="flex w-full items-center gap-2.5 rounded-sm px-2 py-1.5 text-left hover:bg-lifted focus-visible:outline-2 focus-visible:outline-mark disabled:hover:bg-transparent aria-pressed:bg-lifted">
          <OrganIcon label={label} color="var(--color-ink-faint)" />
          <span className="min-w-0 flex-1"><span className="block text-sm font-medium">{label}</span><span className="block text-xs text-ink-soft">{state ?? 'not extracted'}</span></span>
          {onExtract && <span className="flex items-center gap-1.5 text-sm text-mark"><ScanSearch {...icon} /> {state && !isWaiting ? 'Search again' : 'Extract'}</span>}
        </button>
        {children}
      </li>
    );
  }
  return (
    <li>
      <div className="flex items-center gap-1 rounded-sm px-2 py-1.5">
        <OrganIcon label={label} color={look.color} />
        <p className="ml-1.5 min-w-0 flex-1"><span className="block truncate text-sm font-medium first-letter:uppercase">{name}</span><span className="block font-mono text-xs text-ink-soft">{mask.stale ? 'out of date' : volumeText(mask)}</span>{(hasMaker || mask.model) && madeBy(mask) && <span className="block text-xs text-ink-soft">by {madeBy(mask)}{details.outlines.length > 1 && `, ${plural(details.outlines.length - 1, 'other outline')}`}</span>}{isOversized(mask) && <span className="block text-xs text-warn">Check the outline</span>}</p>
        {onOverTime && <button type="button" aria-label={`The ${label.toLowerCase()} over time`} className="flex min-h-7 items-center gap-1 rounded-sm border border-edge px-1.5 text-xs hover:border-mark hover:text-mark focus-visible:outline-2 focus-visible:outline-mark" onClick={onOverTime}><TrendingUp className="h-3.5 w-3.5" aria-hidden="true" /> Over time</button>}
        <IconButton icon={look.isShown ? Eye : EyeOff} label={`${look.isShown ? 'Hide' : 'Show'} the ${label.toLowerCase()}`} place="left" aria-pressed={look.isShown} className="aria-pressed:bg-transparent! aria-pressed:text-mark!" onClick={() => onLook({ isShown: !look.isShown })} />
        <IconButton icon={Rotate3d} label={`Show the ${label.toLowerCase()} in 3D`} place="left" onClick={onShow3d} />
        <IconButton icon={ChevronDown} label={`More about the ${label.toLowerCase()}`} place="left" aria-expanded={isOpen} className={isOpen ? '[&>svg]:rotate-180' : ''} onClick={() => setOpen(!isOpen)} />
      </div>
      {isOpen && <Details mask={mask} look={look} onExtract={onExtract} {...details} />}
      {children}
    </li>
  );
}
