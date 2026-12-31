import { useState } from 'react';
import { Ruler, Scale, TrendingUp } from 'lucide-react';
import { areaFacts, areaName, decisionText } from '../lib/areas';
import HypothesesDialog from '../hypotheses/HypothesesDialog';
import { isFocus } from '../lib/dense-foci';
import { focusRequest } from '../lib/hypotheses';
import { entriesAbout, keysOfFinding } from '../lib/entries';
import AddEntry from '../history/AddEntry';
import LinkedEntries from '../history/LinkedEntries';
import StoneSummary from '../stones/StoneSummary';
import ErrorRows from '../ui/ErrorRows';
import { button, icon } from '../ui/styles';
import Decision from './Decision';
import FocusMask from './FocusMask';
import FocusTable from './FocusTable';
import OrganIcon from './OrganIcon';
import SimilarPlaces from './SimilarPlaces';

/** One area of the list. Choosing it moves all images and the 3D view there. */
export default function AreaItem({ station, area, number }) {
  const { review, seriesList, studies, looks, overTime } = station;
  const [isWeighing, setWeighing] = useState(false);
  const isSelected = review.selected?.id === area.id;
  const stored = seriesList.find(({ key }) => key === area.seriesKey).findings.find(({ key }) => key === area.findingKey);
  const about = keysOfFinding(area, seriesList);
  const linked = entriesAbout(station.entries.events, about);
  const [first, ...rest] = areaFacts(area);
  return (
    <li className={`py-2 ${isSelected ? 'border-l-2 border-l-mark pl-2' : ''}`}>
      <button type="button" aria-pressed={isSelected} onClick={() => review.select(area)} className="flex w-full items-start gap-2 text-left hover:text-mark focus-visible:outline-2 focus-visible:outline-mark">
        <OrganIcon label={area.label} color={looks.lookOf(area.label).color} className="mt-0.5 h-5 w-5" />
        <span className="min-w-0 flex-1">
          <span className="flex justify-between gap-2 font-medium"><span>{number}. {[areaName(area), area.label].filter(Boolean).join(', ')}</span><span className="font-mono text-xs text-ink-soft">{area.date}</span></span>
          <span className="block text-xs text-ink-soft">{first}</span>
          {rest.map((fact) => <span key={fact} className="block text-xs text-ink-soft">{fact}</span>)}
          {stored && <span className="text-xs font-medium text-info">{decisionText(area, stored.reviewStatus)}, by a clinician</span>}
        </span>
      </button>
      {linked.length > 0 && <div className="mt-1 ml-7"><LinkedEntries collection={station.collection} entries={linked} /></div>}
      {isSelected && (
        <div className="mt-2 space-y-2 text-xs">
          {studies.length > 1 && !overTime.isOpen && <button type="button" className={button} onClick={() => station.showOverTime(area)}><TrendingUp {...icon} /> The same place on every date</button>}
          {isFocus(area) && !overTime.isOpen && <button type="button" aria-pressed={station.hasCalipers} className={button} onClick={() => station.setCalipers(!station.hasCalipers)}><Ruler {...icon} /> Diameters on the images</button>}
          {isFocus(area) && station.canWeigh && <button type="button" className={button} onClick={() => setWeighing(true)}><Scale {...icon} /> Compare explanations</button>}
          {isWeighing && <HypothesesDialog collection={station.collection} subjectId={station.subjectId} readOnly={station.readOnly} focus={focusRequest(area, seriesList)} onClose={() => setWeighing(false)} />}
          {isFocus(area) && <FocusMask station={station} area={area} />}
          {isFocus(area) && <StoneSummary station={station} area={area} />}
          {isFocus(area) && <FocusTable station={station} focus={area} />}
          <ErrorRows uncertainty={area.uncertainty} />
          {station.canFindSimilar && <SimilarPlaces station={station} area={area} />}
          <Decision station={station} area={area} stored={stored} />
          {about.link && <AddEntry station={station} belongs={{ finding: about.link }} findings={[{ key: about.link, title: [areaName(area) ?? 'Area', area.label].join(', ') }]} />}
        </div>
      )}
    </li>
  );
}
