import { useEffect, useState } from 'react';
import { ArrowLeft, PanelRight } from 'lucide-react';
import { useIsPaused, useWarnings } from '@panel/lib/use-pictures';
import { storedLayoutNote } from '@panel/lib/reading-layout';
import { stationKey } from '../lib/station-keys';
import { useShortcuts } from '../lib/use-shortcuts';
import { useStation } from '../lib/use-station';
import { presetsFor } from '../lib/window-presets';
import CompareBar from '../station/CompareBar';
import HelpDialog from '../station/HelpDialog';
import NeededFacts from '../facts/NeededFacts';
import PatientCard from '../card/PatientCard';
import ResultsSheet from '../results/ResultsSheet';
import OrganPrompt from '../station/OrganPrompt';
import OrgansPanel from '../station/OrgansPanel';
import SeriesRail from '../station/SeriesRail';
import OverTime from '../time/OverTime';
import SideTabs from '../station/SideTabs';
import SystemDock from '../systems/SystemDock';
import SystemsPanel from '../systems/SystemsPanel';
import StatusBar from '../station/StatusBar';
import Toolbar from '../station/Toolbar';
import ViewportGrid from '../station/ViewportGrid';
import IconButton from '../ui/IconButton';
import TopBar from '../ui/TopBar';

/**
 * The reading station: the images of a person's studies and everything done
 * with them. `isExtracting` starts with the search for the organs, as after an
 * import, `hasResults` with the sheet of results open and `isOverTime` with
 * all dates at once.
 */
export default function Station({ timeline, startKey, isExtracting, hasResults = false, isOverTime, account, onClose }) {
  const station = useStation({ timeline, startKey });
  const [isPanelOpen, setPanelOpen] = useState(true);
  const [isHelpOpen, setHelpOpen] = useState(false);
  const [isResultsOpen, setResultsOpen] = useState(hasResults);
  const [tab, setTab] = useState('review');
  /** From the results to the list where findings are decided. */
  const review = () => {
    setResultsOpen(false);
    setPanelOpen(true);
    setTab('review');
  };
  const { viewer, main, second, facts, isCardOpen, setCardOpen } = station;
  const presets = presetsFor(main.series, main.volume?.window);
  useShortcuts((event) => stationKey(event, { station, pane: station.activePane(), presets, onHelp: () => setHelpOpen(true) }));

  useEffect(() => {
    if (isExtracting) station.extractAll();
    if (isOverTime) station.timeMode.enter();
    // Once, when the station opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  /** What was entered on the card also stands beside the findings here. */
  const closeCard = () => {
    setCardOpen(false);
    if (station.entries.isOn) void station.entries.load();
  };
  const openFromCard = (key, centre) => {
    setResultsOpen(false);
    if (centre) station.goTo(key, centre, true);
    else station.open(key);
  };

  const warnings = useWarnings(viewer.loader);
  const notes = [main, second].filter(Boolean).map(({ series }) => storedLayoutNote(series)).filter(Boolean);
  return (
    <>
      <TopBar {...account}>
        <IconButton icon={ArrowLeft} label="Back to the studies" place="bottom" className="[&>span]:left-0 [&>span]:translate-x-0" onClick={onClose} />
        <h1 className="sr-only">Studies of {timeline.subjectId}</h1>
        <Toolbar station={station} presets={presets} onHelp={() => setHelpOpen(true)} onResults={() => setResultsOpen(true)} onCard={() => setCardOpen(true)} />
        <IconButton icon={PanelRight} label={isPanelOpen ? 'Hide the organs and tabs' : 'Show the organs and tabs'} aria-pressed={isPanelOpen} onClick={() => setPanelOpen(!isPanelOpen)} />
      </TopBar>
      <div className="flex min-h-0 flex-1">
        {!station.overTime.isOpen && <SeriesRail station={station} />}
        <main className="flex min-w-0 flex-1 flex-col bg-black" aria-label="Images">
          <OrganPrompt station={station} />
          {station.overTime.isOpen ? <OverTime station={station} /> : (
            <>
              {station.mode !== 'planes' && <CompareBar station={station} />}
              <ViewportGrid station={station} subjectId={timeline.subjectId} />
              <SystemDock station={station} />
            </>
          )}
        </main>
        {isPanelOpen && (
          <aside data-own-keys aria-label="Organs and measurements" className="flex w-88 shrink-0 flex-col overflow-y-auto border-l border-line bg-panel">
            <OrgansPanel station={station} />
            <SystemsPanel station={station} />
            <SideTabs station={station} tab={tab} onTab={setTab} />
          </aside>
        )}
      </div>
      <StatusBar isPaused={useIsPaused(viewer.loader)} notes={[...notes, ...warnings]} readOnly={timeline.readOnly} />
      {isResultsOpen && !facts.isLoading && (facts.isAsking
        ? <NeededFacts needed={facts.needed} readOnly={timeline.readOnly} onSave={facts.save} onContinue={facts.skip} onClose={() => setResultsOpen(false)} />
        : <ResultsSheet station={station} onClose={() => setResultsOpen(false)} onReview={review} onPatient={() => setCardOpen(true)} />)}
      {isCardOpen && <PatientCard patient={timeline} facts={facts} can={station.card} seriesKeys={station.seriesList.map(({ key }) => key)} onClose={closeCard} onOpen={openFromCard} />}
      {isHelpOpen && <HelpDialog onClose={() => setHelpOpen(false)} />}
    </>
  );
}
