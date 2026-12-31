import { useState } from 'react';
import { ChevronDown, Flag, Layers2, TrendingUp } from 'lucide-react';
import { formatValue } from '@panel/lib/dicom-format';
import { cautionsOf } from '../lib/mask-size';
import { changeText, rounded, withError } from '../lib/measurement-error';
import { button, icon } from '../ui/styles';
import OrganIcon from './OrganIcon';
import ServerComparison from './ServerComparison';
import VolumeChart from './VolumeChart';

const valueText = (value, uncertainty) => (value === undefined ? '—' : withError(formatValue(rounded(value)), '', uncertainty));

/** One organ on its dates: the volumes as a small chart and in numbers, and the change to the latest date. */
export default function OrganHistory({ station, history, threshold, marked }) {
  const [isOpen, setOpen] = useState(false);
  const { label, points, volume, density } = history;
  const { color } = station.looks.lookOf(label);
  const cautions = points.flatMap(({ date, mask }) => cautionsOf(mask).map((caution) => `${date}: ${caution}`));
  return (
    <li className="space-y-2 py-3">
      <div className="flex items-center gap-2">
        <OrganIcon label={label} color={color} />
        <h4 className="min-w-0 flex-1 truncate font-semibold">{label}</h4>
        {marked && <span className="flex items-center gap-1 rounded-sm bg-warn px-1.5 py-0.5 text-xs font-semibold text-black"><Flag className="h-3 w-3" aria-hidden="true" /> To review</span>}
      </div>
      <VolumeChart points={points} color={color} />
      <table className="w-full font-mono text-xs">
        <thead className="text-ink-soft"><tr><th scope="col" className="text-left font-normal">Date</th><th scope="col" className="text-right font-normal">Volume, ml</th><th scope="col" className="text-right font-normal">Mean, HU</th></tr></thead>
        <tbody>
          {points.map(({ date, ml, mean, errors }) => <tr key={date}><th scope="row" className="text-left font-normal">{date}</th><td className="text-right">{valueText(ml, errors.ml)}</td><td className="text-right">{valueText(mean, errors.mean)}</td></tr>)}
          <tr className={`border-t border-line align-top ${marked ? 'text-warn' : ''}`}><th scope="row" className="text-left font-normal">Change</th><td className="text-right">{volume ? changeText(volume.difference, 'ml', volume) : '—'}</td><td className="text-right">{density ? changeText(density.difference, 'HU', { uncertainty: density.uncertainty }) : '—'}</td></tr>
        </tbody>
      </table>
      {cautions.map((caution) => <p key={caution} className="text-xs text-warn">{caution}</p>)}
      <div className="flex flex-wrap gap-2">
        <button type="button" className={button} onClick={() => station.overTime.open(label)}><TrendingUp {...icon} /> Over time</button>
        <button type="button" className={button} onClick={() => void station.overlayOrgan(history)}><Layers2 {...icon} /> Lay over</button>
        <button type="button" className={button} aria-expanded={isOpen} onClick={() => setOpen(!isOpen)}><ChevronDown {...icon} className={`h-4 w-4 ${isOpen ? 'rotate-180' : ''}`} /> Full comparison</button>
      </div>
      {isOpen && <ServerComparison collection={station.collection} history={history} threshold={threshold} />}
    </li>
  );
}
