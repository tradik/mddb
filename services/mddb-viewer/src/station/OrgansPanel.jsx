import { useId, useState } from 'react';
import { Plus, Rotate3d, ScanSearch, TrendingUp } from 'lucide-react';
import { canSegment } from '@panel/lib/dicom-format';
import { fociIn, freeName, isFocusMask, shortName } from '../lib/focus-masks';
import { absenceText } from '../lib/facts';
import { ORGANS, organOf } from '../lib/organs';
import ErrorNote from '../ui/ErrorNote';
import { button, field, icon, label as labelClass, primary } from '../ui/styles';
import OrganRow from './OrganRow';

/** A structure with a name of the person's own. */
function OtherOrgan({ onExtract }) {
  const id = useId();
  const [name, setName] = useState('');
  const submit = (event) => {
    event.preventDefault();
    onExtract(name.trim());
    setName('');
  };
  return (
    <form onSubmit={submit} className="px-2 pt-1">
      <label htmlFor={id} className={labelClass}>Other…</label>
      <div className="flex gap-2">
        <input id={id} required maxLength={64} pattern=".*\S.*" value={name} placeholder="Name of the structure" onChange={(e) => setName(e.target.value)} className={field} />
        <button type="submit" className={button}><Plus {...icon} /> Extract</button>
      </div>
    </form>
  );
}

/** The dense foci stored for an organ, below it. */
function FocusRows({ organ, masks, rowOf }) {
  if (masks.length === 0) return null;
  return <ul className="ml-5 border-l border-line pl-1">{masks.map((mask) => <OrganRow key={mask.key} {...rowOf(mask.label, mask)} name={shortName(mask.label, organ)} />)}</ul>;
}

/**
 * The organs of the open series: those stored and those that can be
 * extracted. Where the server can find an organ, one press is enough.
 */
export default function OrgansPanel({ station }) {
  const { main: { series }, organs, looks, readOnly, studies, canLocate, overTime, facts } = station;
  const possible = canSegment(series) && series.sliceCount > 1;
  const canExtract = possible && !readOnly;
  const maskOf = (label) => series.masks.find((mask) => mask.label.toLowerCase() === label.toLowerCase());
  const others = series.masks.filter((mask) => !isFocusMask(mask) && !ORGANS.some(({ label }) => label.toLowerCase() === mask.label.toLowerCase()));
  const labels = [...ORGANS.map(({ label }) => maskOf(label)?.label ?? label), ...others.map(({ label }) => label)];
  const { at } = organs.locate;
  const isMissing = (label) => organs.locate.isMissing(series, label);
  const missing = ORGANS.map(({ label }) => label).filter((label) => !maskOf(label) && !isMissing(label));
  const stateOf = (label) => {
    if (at?.key === series.key && at.label === label) return 'being extracted…';
    if (organs.armed === label) return 'waiting for your click';
    return absenceText(facts.facts, label) ?? (isMissing(label) ? 'not found, may be removed or collapsed' : null);
  };
  const extract = (label) => (canLocate && organOf(label).name ? organs.find(series, [label]) : organs.arm(label));

  const rowOf = (label, mask) => ({
    collection: station.collection, series, label, mask, look: looks.lookOf(label), onLook: (patch) => looks.change(label, patch),
    onShow3d: () => station.focusOrgan(label), onGoTo: () => void station.goToMask(mask), onOverTime: studies.length > 1 ? () => overTime.open(label) : undefined,
    onDelete: readOnly ? undefined : () => void organs.remove(series.key, mask),
  });
  return (
    <section aria-labelledby="organs-title" className="space-y-1 border-b border-line p-2">
      <div className="flex items-center justify-between px-2">
        <h2 id="organs-title" className="font-semibold">Organs</h2>
        <span className="font-mono text-xs text-ink-soft">{series.studyDate}</span>
      </div>
      {!possible && <p className="px-2 text-sm text-ink-soft">Organs can be extracted in CT series with several images.</p>}
      {possible && readOnly && series.masks.length === 0 && <p className="px-2 text-sm text-ink-soft">None is extracted yet. A user with write access to this collection can extract them.</p>}
      <ul>
        {labels.map((label) => {
          const mask = maskOf(label);
          return (
            <OrganRow key={label} {...rowOf(label, mask)} isWaiting={organs.armed === label || at?.label === label} state={stateOf(label)} onExtract={canExtract ? () => extract(label) : undefined}
              onPointAtFocus={canExtract ? () => organs.armFocus(mask, freeName(station.seriesList, label)) : undefined}>
              <FocusRows organ={label} masks={fociIn(series.masks, label)} rowOf={rowOf} />
            </OrganRow>
          );
        })}
      </ul>
      {canExtract && <OtherOrgan onExtract={organs.arm} />}
      {!organs.armed && !organs.review && <ErrorNote error={organs.error} />}
      <div className="flex flex-wrap gap-2 px-2 pt-2">
        {canExtract && canLocate && missing.length > 1 && <button type="button" className={primary} disabled={Boolean(at)} onClick={station.extractAll}><ScanSearch {...icon} /> Extract all {missing.length}</button>}
        {series.masks.length > 0 && <button type="button" className={button} onClick={() => station.showAllIn3d()}><Rotate3d {...icon} /> All in 3D</button>}
        {series.masks.length > 0 && studies.length > 1 && <button type="button" className={button} onClick={() => overTime.open(overTime.label ?? series.masks[0].label)}><TrendingUp {...icon} /> Over time</button>}
      </div>
    </section>
  );
}
