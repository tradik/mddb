import { Info, Ruler, ScanSearch, StickyNote } from 'lucide-react';
import { icon } from '../ui/styles';
import DescriptionsTab from './DescriptionsTab';
import DistancesTab from './DistancesTab';
import ReviewTab from './ReviewTab';
import SeriesTab from './SeriesTab';

const TABS = [
  { id: 'review', label: 'Review', icon: ScanSearch, Panel: ReviewTab },
  { id: 'distances', label: 'Distances', icon: Ruler, Panel: DistancesTab },
  { id: 'descriptions', label: 'Texts', icon: StickyNote, Panel: DescriptionsTab },
  { id: 'series', label: 'Series', icon: Info, Panel: SeriesTab },
];

const STEPS = { ArrowRight: 1, ArrowLeft: -1 };

/** The tabs below the organs. */
export default function SideTabs({ station, tab, onTab }) {
  const onKeyDown = (event) => {
    const step = STEPS[event.key];
    if (!step) return;
    event.preventDefault();
    const next = TABS.at((TABS.findIndex(({ id }) => id === tab) + step) % TABS.length);
    onTab(next.id);
    document.getElementById(`tab-${next.id}`).focus();
  };
  const { Panel } = TABS.find(({ id }) => id === tab);
  return (
    <>
      <div role="tablist" aria-label="Measurements and notes" onKeyDown={onKeyDown} className="grid grid-cols-4 border-b border-line">
        {TABS.map(({ id, label, icon: Icon }) => (
          <button key={id} type="button" role="tab" id={`tab-${id}`} aria-selected={tab === id} aria-controls="side-panel" tabIndex={tab === id ? 0 : -1} onClick={() => onTab(id)}
            className="flex min-h-12 flex-col items-center justify-center gap-0.5 border-b-2 border-transparent text-xs text-ink-soft hover:bg-lifted hover:text-ink focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-mark aria-selected:border-mark aria-selected:text-mark">
            <Icon {...icon} />{label}
          </button>
        ))}
      </div>
      <div role="tabpanel" id="side-panel" aria-labelledby={`tab-${tab}`} className="p-3"><Panel station={station} onTab={onTab} /></div>
    </>
  );
}
