import { ScanSearch } from 'lucide-react';
import { ORGANS, organOf } from '../lib/organs';
import { isApproximate, placementText } from '../lib/registration';
import { button, icon } from '../ui/styles';

/** At the foot of a date that is not registered: how it was placed, and what to do about it. */
export default function DateNote({ station, date: { series }, placement }) {
  const { overTime: { label, isStoredFocus }, organs, readOnly, canLocate } = station;
  if (!isApproximate(placement)) return null;
  const { why } = placement;
  const isBusy = organs.locate.at?.key === series.key && organs.locate.at.label === label;
  const canExtract = why && why !== 'cut' && !isStoredFocus;
  let action = why === 'missing' ? 'Extract on this date' : 'Extract again';
  if (isBusy) action = 'Extracting…';
  const extract = () => {
    if (canLocate && organOf(label).name) organs.find(series, [label]);
    else {
      station.open(series.key);
      organs.arm(label);
    }
  };
  return (
    <div data-own-keys className="on-image absolute inset-x-2 bottom-8 mx-auto flex max-w-lg flex-wrap items-center justify-center gap-x-3 gap-y-1 rounded-sm bg-black/75 px-2 py-1 text-center text-xs">
      <p><strong className="font-semibold text-warn">Approximate.</strong> {placementText(placement, label)}{canExtract && readOnly && ORGANS.some((organ) => organ.label === label) && ` A user with write access can extract it${why === 'missing' ? '' : ' again'}.`}{isStoredFocus && ' The review of its organ on this date says whether it was seen there.'}</p>
      {canExtract && !readOnly && <button type="button" className={button} disabled={isBusy} onClick={extract}><ScanSearch {...icon} /> {action}</button>}
    </div>
  );
}
