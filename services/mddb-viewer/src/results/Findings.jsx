import { ExternalLink } from 'lucide-react';
import { findingTitle, statusText } from '../lib/results-text';
import Estimates from '../stones/Estimates';
import StoneFacts from '../stones/StoneFacts';
import { button, icon } from '../ui/styles';
import AddEntry from '../history/AddEntry';
import LinkedEntries from '../history/LinkedEntries';
import { entriesAbout } from '../lib/entries';
import KeyImage from './KeyImage';

const fold = 'cursor-pointer font-medium focus-visible:outline-2 focus-visible:outline-mark';

/** A focus as a possible stone. The published estimates stay folded, and go on paper only when they are included. */
function StoneResult({ area: { stoneFacts: facts, stoneHistory: history }, hasEstimates, onEnter }) {
  return (
    <>
      <details open><summary className={fold}>Measured as a possible stone</summary><div className="mt-2"><StoneFacts facts={facts} history={history} /></div></details>
      <details key={String(hasEstimates)} open={hasEstimates} className={hasEstimates ? '' : 'print:hidden'}><summary className={fold}>Published estimates</summary><div className="mt-2"><Estimates facts={facts} onEnter={onEnter} /></div></details>
      {!hasEstimates && <p className="hidden text-xs print:block">Published estimates of treatments were left out of this print.</p>}
    </>
  );
}

function Finding({ finding, station, timeOf, hasEstimates, onOpen }) {
  const { facts, note, outline, voxel, about, area } = finding;
  const title = findingTitle(finding);
  return (
    <li className="flex break-inside-avoid gap-4 border-t border-line py-4 first:border-0">
      {voxel && <KeyImage loader={station.viewer.loader} collection={station.collection} finding={finding} />}
      <div className="min-w-0 flex-1 space-y-1 text-sm">
        <h4 className="text-base font-semibold">{title}</h4>
        <p className="font-medium text-info">{statusText(finding, timeOf)}</p>
        {facts.map((fact) => <p key={fact}>{fact}</p>)}
        {outline && <p className="text-ink-soft">Stored as “{outline}”</p>}
        {note && <p className="whitespace-pre-wrap">Note: {note}</p>}
        {area?.stoneFacts && <StoneResult area={area} hasEstimates={hasEstimates} onEnter={station.ranges.onEnter} />}
        {area?.stoneFactsReason && !area.stoneFacts && <p className="text-ink-soft">Not measured as a possible stone: {area.stoneFactsReason}.</p>}
        <LinkedEntries collection={station.collection} entries={entriesAbout(station.entries.events, about)} />
        {about.link && <AddEntry station={station} belongs={{ finding: about.link }} findings={[{ key: about.link, title }]} />}
        {voxel && <button type="button" aria-label={`Open in the station: ${title}`} className={`${button} mt-2 print:hidden`} onClick={() => onOpen(finding)}><ExternalLink {...icon} /> Open in the station</button>}
      </div>
    </li>
  );
}

/** Findings with their key images; `onOpen(finding)` goes to one in the station. */
export default function Findings({ findings, ...rest }) {
  return <ul>{findings.map((finding) => <Finding key={finding.id} finding={finding} {...rest} />)}</ul>;
}
