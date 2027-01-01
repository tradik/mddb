import { Eye, EyeOff, LoaderCircle, ScanSearch, X } from 'lucide-react';
import { liveMasks } from '@panel/lib/dicom-masks';
import { changeText, falseMarkText } from '../lib/measurement-error';
import { contrastLimits, isFocus, isPossibleStone } from '../lib/dense-foci';
import { densitiesOf } from '../lib/liver-density';
import { demographicsText, isUnusual, notCompared, setText, spaceText, wholeDistances } from '../lib/novelty';
import { isFocusMask } from '../lib/focus-masks';
import { isSearchedInside } from '../lib/organ-groups';
import { SUGGESTIONS } from '../lib/statements';
import ErrorNote from '../ui/ErrorNote';
import IconButton from '../ui/IconButton';
import { button, icon, primary } from '../ui/styles';
import RangesSwitch from '../ranges/RangesSwitch';
import ReferenceRanges from '../ranges/ReferenceRanges';
import AreaItem from './AreaItem';
import LiverDensity from './LiverDensity';
import PancreasDensity from './PancreasDensity';
import ReferenceChoice from './ReferenceChoice';
import VectorChoice from './VectorChoice';
import ScoreControls from './ScoreControls';

/** How many unusual regions there are, or why single places were not compared. */
function regionsText({ regions, regionsTotal, cubes }) {
  if (cubes === 0) return 'Single places were not compared, because there are no vectors of them.';
  if (regionsTotal === 0) return 'No unusual region was found.';
  return `${regions.length} of ${regionsTotal} unusual regions listed.`;
}

/** What the comparison by vectors found in an organ, and which comparisons could not be made. */
function Comparison({ novelty, dateOf }) {
  const { sets, space } = novelty;
  return (
    <>
      {space && <p className="text-ink-soft">Compared by {spaceText(space)}.</p>}
      <p className="text-ink-soft">{regionsText(novelty)}</p>
      {notCompared(novelty).map(({ name, reason }) => <p key={name} className="text-ink-soft">Not compared with {setText(name)}: {reason}.</p>)}
      {wholeDistances(novelty, dateOf).map((text) => <p key={text} className="text-ink-soft">{text}</p>)}
      {sets.map(demographicsText).filter(Boolean).map((text) => <p key={text} className="text-ink-soft">{text}</p>)}
      {sets.filter(({ expectedFalseMarkRate }) => expectedFalseMarkRate).map(({ name, expectedFalseMarkRate }) => <p key={name} className="text-ink-soft">Compared with {setText(name)}: {falseMarkText(expectedFalseMarkRate)}.</p>)}
    </>
  );
}

/** What the server said about one organ besides its areas: the changes it flags, and what limits its answer. */
function Answer({ result: { series, mask, answer, error, noveltyError }, ranges, dateOf }) {
  const flagged = answer?.changes.filter((change) => change.flagged.length > 0) ?? [];
  return (
    <li className="space-y-1 py-2">
      <p className="flex justify-between gap-2"><span className="font-medium">{mask.label}</span><span className="font-mono text-ink-soft">{series.studyDate}</span></p>
      <ErrorNote error={error} />
      {answer && <p className="text-ink-soft">{answer.candidatesTotal === 0 ? 'No area stands out from the rest of the organ.' : `${answer.candidates.length} of ${answer.candidatesTotal} areas listed.`}{answer.denseFoci?.length === 0 && ' No dense focus was found.'}</p>}
      {answer?.novelty && <Comparison novelty={answer.novelty} dateOf={dateOf} />}
      {noveltyError && <><p className="text-warn">The organ was not compared by vectors.</p><ErrorNote error={noveltyError} /></>}
      {flagged.map(({ fromDate, toDate, volumePercent, meanDifferenceHu, uncertainty = {}, flagged: by, limits }) => (
        <p key={`${fromDate} ${toDate}`} className="text-warn">
          {fromDate} to {toDate}: {[by.includes('volume') && `volume ${changeText(volumePercent, '%', { uncertainty: uncertainty.volumePercent })}`, by.includes('meanHu') && `mean ${changeText(meanDifferenceHu, 'HU', { uncertainty: uncertainty.meanDifferenceHu })}`].filter(Boolean).join(', ')}.
          {limits.length > 0 && <span className="text-ink-soft"> {limits.join(' ')}</span>}
        </p>
      ))}
      <ReferenceRanges ranges={ranges} references={answer?.references?.filter(({ measurement: { name } }) => name === 'volumeMl')} />
      {answer?.caveats.map((caveat) => <p key={caveat} className="text-ink-soft">{caveat}</p>)}
    </li>
  );
}

/** The areas of one kind, numbered from 1. */
function AreaList({ title, areas, station }) {
  if (areas.length === 0) return null;
  return (
    <section aria-label={title} className="mt-3">
      <h4 className="font-medium">{title}</h4>
      <ol className="divide-y divide-line">{areas.map((area, i) => <AreaItem key={area.id} station={station} area={area} number={i + 1} />)}</ol>
    </section>
  );
}

/** Suspicious areas: asking for them, the possible stones, the dense foci, the other areas with the most different first, the unusual regions, the density of the liver, and what the server says about each organ. */
export default function AreasSection({ station }) {
  const { review, main, seriesList, canReview } = station;
  const { areas, at, results, hasMarks } = review;
  const organsOf = (series) => liveMasks(series).filter((mask) => !isFocusMask(mask) && isSearchedInside(mask.label)).map((mask) => ({ series, mask }));
  const isLeftOut = seriesList.flatMap((series) => liveMasks(series)).some(({ label }) => !isSearchedInside(label));
  const own = organsOf(main.series);
  const all = seriesList.flatMap(organsOf);
  const limits = contrastLimits(results);
  const dateOf = (maskKey) => seriesList.find(({ key }) => maskKey.startsWith(`${key}/`))?.studyDate;
  const disclaimer = results.find(({ answer }) => answer)?.answer.disclaimer;
  return (
    <section aria-labelledby="areas-title">
      <div className="flex items-center justify-between">
        <h3 id="areas-title" className="font-semibold">Suspicious areas</h3>
        {areas.length > 0 && <IconButton icon={hasMarks ? Eye : EyeOff} label={hasMarks ? 'Hide the marks on the images' : 'Show the marks on the images'} place="left" aria-pressed={hasMarks} onClick={() => review.setMarks(!hasMarks)} />}
      </div>
      <p className="text-xs text-ink-soft">{SUGGESTIONS} {disclaimer}</p>
      {!canReview && <p className="mt-2 text-ink-soft">This server does not look for areas inside an organ. The changes between the dates are listed below.</p>}
      {canReview && all.length === 0 && <p className="mt-2 text-ink-soft">Extract an organ first. The search looks inside its outline.</p>}
      {canReview && all.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-2">
          {own.length > 0 && <button type="button" className={primary} disabled={Boolean(at)} onClick={() => void review.analyse(own)}><ScanSearch {...icon} /> Analyse this date</button>}
          <button type="button" className={button} disabled={Boolean(at)} onClick={() => { void review.analyse(all); station.systems.measureAll(station.systemDates); }}>Analyse all dates</button>
        </div>
      )}
      {canReview && all.length > 0 && <div className="mt-2"><RangesSwitch ranges={station.ranges} /></div>}
      {station.canFindSimilar && all.length > 0 && <ReferenceChoice reference={station.reference} />}
      {station.canFindSimilar && all.length > 0 && <VectorChoice station={station} />}
      {isLeftOut && <p className="mt-2 text-xs text-ink-soft">The stomach, the lungs and the bones are not searched, because they are uneven by nature. That says nothing about what is in them.</p>}
      {at && (
        <output className="mt-2 flex items-center gap-2">
          <LoaderCircle {...icon} className="h-4 w-4 animate-spin text-mark motion-reduce:animate-none" />
          <span className="flex-1">{at.label}, {at.date}: {at.place} of {at.total}</span>
          <IconButton icon={X} label="Stop the analysis" place="left" onClick={review.cancel} />
        </output>
      )}
      {limits.map(({ date, reason }) => <p key={date} className="mt-2 text-xs text-warn">{date}: contrast in this scan limits the detection of dense foci. {reason}</p>)}
      <AreaList title="Possible stones" areas={areas.filter(isPossibleStone)} station={station} />
      <AreaList title="Dense foci" areas={areas.filter((area) => isFocus(area) && !isPossibleStone(area))} station={station} />
      <AreaList title="Other areas" areas={areas.filter((area) => !isFocus(area) && !isUnusual(area))} station={station} />
      <AreaList title="Unusual regions" areas={areas.filter(isUnusual)} station={station} />
      {densitiesOf(results).map((density) => <LiverDensity key={density.series.key} station={station} density={density} />)}
      {results.filter(({ answer }) => answer?.pancreasDensity).map(({ series, answer }) => <PancreasDensity key={series.key} series={series} density={answer.pancreasDensity} />)}
      <ScoreControls review={review} />
      {results.length > 0 && (
        <details className="mt-2" open={areas.length === 0}>
          <summary className="cursor-pointer text-ink-soft focus-visible:outline-2 focus-visible:outline-mark">Answers by organ</summary>
          <ul className="divide-y divide-line text-xs">{results.map((result) => <Answer key={result.mask.key} result={result} ranges={station.ranges} dateOf={dateOf} />)}</ul>
        </details>
      )}
    </section>
  );
}
