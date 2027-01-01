import { TrendingUp } from 'lucide-react';
import { decisionText } from '../lib/areas';
import { DENSITY_CAVEAT, LOW_DENSITY, besideSpleen, densityRows, limitText, partRows } from '../lib/liver-density';
import ReferenceRanges from '../ranges/ReferenceRanges';
import { button, icon } from '../ui/styles';
import Decision from './Decision';

/** A small table with names in front of numbers. */
function Values({ caption, heads, rows }) {
  return (
    <table className="w-full">
      <caption className="pb-1 text-left text-ink-soft">{caption}</caption>
      <thead className="text-ink-soft"><tr>{heads.map((head, i) => <th key={head} scope="col" className={`font-normal ${i === 0 ? 'text-left' : 'text-right'}`}>{head}</th>)}</tr></thead>
      <tbody>
        {rows.map(([name, ...values]) => <tr key={name} className="border-t border-line"><th scope="row" className="py-1 text-left font-normal">{name}</th>{values.map((value, i) => <td key={heads[i + 1]} className="text-right font-mono">{value}</td>)}</tr>)}
      </tbody>
    </table>
  );
}

/** One suggestion about the density, with the reasons of the server and the decision. */
function Suggestion({ station, suggestion }) {
  const { label, reasons, seriesKey, findingKey } = suggestion;
  const stored = station.seriesList.find(({ key }) => key === seriesKey).findings.find(({ key }) => key === findingKey);
  return (
    <fieldset aria-label={`${LOW_DENSITY}, ${label}`} className="min-w-0 space-y-2 border-l-2 border-l-mark pl-2">
      <p className="text-sm font-medium">{LOW_DENSITY}, {label}</p>
      {reasons.map((reason) => <p key={reason} className="text-ink-soft">{reason}</p>)}
      {stored && <p className="font-medium text-info">{decisionText(suggestion, stored.reviewStatus)}, by a clinician</p>}
      <Decision station={station} area={suggestion} stored={stored} />
    </fieldset>
  );
}

/** The density of the liver on one date: the values, the spleen beside it, its parts when they differ, and the suggestions. */
export default function LiverDensity({ station, density }) {
  const { series, limit, suggestions, parts, references } = density;
  const { studies, overTime } = station;
  return (
    <section aria-label={`Liver density, ${series.studyDate}`} className="mt-3 space-y-2 border-t border-line pt-2 text-xs">
      <h4 className="flex justify-between gap-2 text-sm font-medium"><span>Liver density</span><span className="font-mono text-xs text-ink-soft">{series.studyDate}</span></h4>
      <Values caption="Away from the surface, without vessels and foci" heads={['Organ', 'Mean', 'Median']} rows={densityRows(density).map(({ name, mean, median }) => [name, mean, median])} />
      <p>{besideSpleen(density)}</p>
      {limit !== null && <p className="text-warn">{limitText(limit)}</p>}
      <ReferenceRanges ranges={station.ranges} references={references} />
      {parts.length > 0 && <Values caption="The density is uneven. Right and left are those of the patient." heads={['Part', 'Median', 'From the whole']} rows={partRows(density).map(({ name, median, difference }) => [name, median, difference])} />}
      {suggestions.map((suggestion) => <Suggestion key={suggestion.id} station={station} suggestion={suggestion} />)}
      {suggestions.length > 0 && <p className="text-ink-soft">{DENSITY_CAVEAT}</p>}
      {studies.length > 1 && !overTime.isOpen && <button type="button" className={button} onClick={() => overTime.open('Liver')}><TrendingUp {...icon} /> Density over time</button>}
    </section>
  );
}
