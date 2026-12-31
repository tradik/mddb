import { useState } from 'react';
import { Blend, CircleQuestionMark, Diff, Grid2x2, SquareSplitHorizontal, X } from 'lucide-react';
import IconButton from '../ui/IconButton';
import { button, icon } from '../ui/styles';
import OrganIcon from '../station/OrganIcon';
import Sign from './Sign';
import TargetPicker from './TargetPicker';
import TimeHelp from './TimeHelp';

const MODES = [
  { id: 'dates', label: 'All dates', icon: Grid2x2 },
  { id: 'blend', label: 'Overlay', icon: Blend },
  { id: 'curtain', label: 'Curtain', icon: SquareSplitHorizontal },
  { id: 'difference', label: 'Difference', icon: Diff },
];

/** What is shown, its dates and how they are shown. */
export default function TimeBar({ station }) {
  const [isHelpOpen, setHelpOpen] = useState(false);
  const { overTime, looks } = station;
  const { label, dates, hidden, mode, change, placed } = overTime;
  return (
    <header data-own-keys className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-line bg-panel px-3 py-2">
      <div className="flex items-center gap-2">
        <OrganIcon label={label} color={looks.lookOf(label).color} />
        <TargetPicker station={station} />
      </div>
      <fieldset className="flex flex-wrap items-center gap-x-4 gap-y-1">
        <legend className="sr-only">Dates in the 3D view</legend>
        {dates.map(({ key, date, color, sign, mask }) => (
          <label key={key} className="flex min-h-6 items-center gap-1.5 font-mono text-sm" style={{ color }}>
            <input type="checkbox" checked={Boolean(mask) && !hidden.includes(key)} disabled={!mask} onChange={() => overTime.toggleDate(key)} />
            <svg viewBox="-12 -12 24 24" aria-hidden="true" className="h-4 w-4"><Sign sign={sign} color={color} /></svg>
            {date}
          </label>
        ))}
      </fieldset>
      <div role="group" aria-label="Images" className="ml-auto flex flex-wrap gap-1">
        {MODES.map(({ id: name, label: text, icon: Icon }) => (
          <button key={name} type="button" aria-pressed={mode === name} disabled={name !== 'dates' && placed.length < 2} className={button} onClick={() => change({ mode: name })}><Icon {...icon} /> {text}</button>
        ))}
      </div>
      <div className="flex">
        <IconButton icon={CircleQuestionMark} label="How to read this view" place="end" onClick={() => setHelpOpen(true)} />
        <IconButton icon={X} label="Back to the images" place="end" onClick={overTime.close} />
      </div>
      {isHelpOpen && <TimeHelp overTime={overTime} onClose={() => setHelpOpen(false)} />}
    </header>
  );
}
