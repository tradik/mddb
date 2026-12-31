import { CalendarRange, Image } from 'lucide-react';
import { focusRing, icon } from '../ui/styles';

const NO_DATES = 'There is only one date with CT images of several slices.';

/** One study, or the same place on all dates of the person. */
export default function ModeSwitch({ station: { overTime, timeMode } }) {
  const modes = [
    { label: 'One study', icon: Image, isOn: !overTime.isOpen, choose: overTime.close },
    { label: 'Over time', icon: CalendarRange, isOn: overTime.isOpen, choose: timeMode.enter, isOff: !timeMode.isPossible },
  ];
  return (
    <div role="group" aria-label="View" className="flex overflow-hidden rounded-sm border border-mark">
      {modes.map(({ label, icon: Icon, isOn, isOff, choose }) => (
        <button key={label} type="button" aria-pressed={isOn} disabled={isOff} title={isOff ? NO_DATES : undefined} onClick={() => !isOn && choose()}
          className={`flex min-h-8 items-center gap-1.5 px-3 text-sm font-semibold text-ink hover:bg-lifted disabled:text-ink-faint aria-pressed:bg-mark aria-pressed:text-black ${focusRing}`}>
          <Icon {...icon} /> {label}
        </button>
      ))}
    </div>
  );
}
