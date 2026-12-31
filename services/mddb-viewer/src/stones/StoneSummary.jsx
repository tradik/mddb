import { useState } from 'react';
import { ListTree, MoveUpRight } from 'lucide-react';
import { skinText } from '../lib/stone-facts';
import Dialog from '../ui/Dialog';
import { button, icon } from '../ui/styles';
import Estimates from './Estimates';
import StoneFacts from './StoneFacts';

/** Below a chosen focus: the way to everything measured of it as a possible stone, and the ways to the skin on the images; or why nothing was measured. */
export default function StoneSummary({ station, area }) {
  const [isOpen, setOpen] = useState(false);
  const { stoneFacts: facts, stoneFactsReason: reason, stoneHistory: history } = area;
  if (!facts) return reason ? <p className="text-ink-soft">Not measured as a possible stone: {reason}.</p> : null;
  /** The whole image, so that the skin is in view. */
  const switchRays = () => {
    if (!station.hasRays) station.goTo(area.seriesKey, area.centre);
    station.setRays(!station.hasRays);
  };
  const enter = () => {
    setOpen(false);
    station.ranges.onEnter();
  };
  return (
    <div className="space-y-2">
      <p className="text-ink-soft">{skinText(facts)}</p>
      <div className="flex flex-wrap gap-2">
        <button type="button" className={button} onClick={() => setOpen(true)}><ListTree {...icon} /> Measurements for planning</button>
        {!station.overTime.isOpen && <button type="button" aria-pressed={station.hasRays} className={button} onClick={switchRays}><MoveUpRight {...icon} /> Ways to the skin on the axial image</button>}
      </div>
      {isOpen && (
        <Dialog title={`Measured as a possible stone, ${area.date}`} className="w-[min(60rem,94vw)]" onClose={() => setOpen(false)}>
          <StoneFacts facts={facts} history={history} />
          <h3 className="mb-2 mt-5 border-t border-line pt-4 font-semibold">Published estimates</h3>
          <Estimates facts={facts} onEnter={station.ranges.onEnter && enter} />
          <button type="button" className={`${button} mt-4`} onClick={() => setOpen(false)}>Close</button>
        </Dialog>
      )}
    </div>
  );
}
