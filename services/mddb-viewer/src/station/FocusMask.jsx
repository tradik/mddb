import { useState } from 'react';
import { Rotate3d, ScanSearch, TrendingUp } from 'lucide-react';
import { maskOfFocus } from '../lib/focus-masks';
import ErrorNote from '../ui/ErrorNote';
import { button, field, icon } from '../ui/styles';

/** Stores a dense focus as a mask of its own, on every date it was seen, and shows or renames it afterwards. */
export default function FocusMask({ station, area }) {
  const { organs, seriesList, readOnly, studies, overTime } = station;
  const mask = maskOfFocus(seriesList.find(({ key }) => key === area.seriesKey), area);
  const [typed, setTyped] = useState(null);
  const label = typed ?? mask?.label ?? '';
  if (readOnly && !mask) return null;
  const name = label.trim();
  const isTaken = name !== '' && name !== mask?.label && seriesList.some(({ masks }) => masks.some((other) => other.label.toLowerCase() === name.toLowerCase()));
  const extract = (event) => {
    event.preventDefault();
    void station.extractFocus(area, name || undefined);
  };
  let action = mask ? 'Rename' : 'Extract';
  if (organs.busy) action = 'Extracting…';
  return (
    <div className="space-y-2">
      {!readOnly && (
        <form onSubmit={extract} className="flex gap-2">
          <input aria-label="Name of the focus" placeholder="Name (optional)" required={Boolean(mask)} maxLength={64} value={label} onChange={(e) => setTyped(e.target.value)} className={field} />
          <button type="submit" disabled={organs.busy || isTaken || name === mask?.label} className={button}><ScanSearch {...icon} /> {action}</button>
        </form>
      )}
      {isTaken && <p className="text-warn">Another outline already has this name.</p>}
      {mask && (
        <div className="flex flex-wrap gap-2">
          <button type="button" className={button} onClick={() => station.focusOrgan(mask.label)}><Rotate3d {...icon} /> Alone in 3D</button>
          {studies.length > 1 && <button type="button" className={button} onClick={() => overTime.open(mask.label)}><TrendingUp {...icon} /> The focus over time</button>}
        </div>
      )}
      {!organs.armed && !organs.review && <ErrorNote error={organs.error} />}
    </div>
  );
}
