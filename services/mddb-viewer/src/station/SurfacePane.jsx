import { useEffect, useMemo, useState } from 'react';
import { Bone, Box, Maximize2, Minimize2, Minus, Plus, RotateCcw, RotateCcwSquare, RotateCwSquare, ScanSearch } from 'lucide-react';
import { isSolid } from '@panel/lib/dicom-format';
import { liveMasks } from '@panel/lib/dicom-masks';
import { fetchSurface } from '@panel/lib/fetch-surface';
import { TURN_STEP, ZOOM_STEP } from '@panel/lib/mesh-controls';
import { MAX_SURFACES } from '@panel/lib/mesh-gpu';
import { describeScene } from '@panel/lib/mesh-text';
import { rangeModels } from '@panel/lib/surface-models';
import { useMeshModels } from '@panel/lib/use-mesh-models';
import { useMeshRenderer } from '@panel/lib/use-mesh-renderer';
import { FOCUS_COLOR, isFocus, isPossibleStone } from '../lib/dense-foci';
import { isFocusMask, maskOfFocus } from '../lib/focus-masks';
import { SURFACE } from '../lib/layouts';
import { rgbOf } from '../lib/mask-picture';
import { volumeText } from '../lib/mask-size';
import { maskSurface } from '../lib/organ-surface';
import { bowelLook, masksOfSystem, mergedMesh } from '../lib/system-masks';
import { systemOf } from '../lib/systems';
import { vesselTubes } from '../lib/tube-mesh';
import { useFociMesh } from '../lib/use-foci-mesh';
import ErrorNote from '../ui/ErrorNote';
import IconButton from '../ui/IconButton';
import { button, icon } from '../ui/styles';
import { SECOND_COLOR } from './FusionLayer';
import { AREA_COLOR } from './ImageMarks';
import StoneArrow from './StoneArrow';

/** Bone, by its values in HU. */
const BONE = { min: 250, max: 3071 };
const BONE_COLOR = '#e8e0d0';
/** Bones around organs let them show through. */
const BONE_OPACITY = 25;

/** An organ around dense foci, so that they show. */
const AROUND_FOCI = 35;

/** The blood in a vessel lets the calcium of its wall show through. */
const VESSEL_OPACITY = 45;
const CALCIUM = { label: 'Aortic calcium', color: '#ffffff', opacity: 100 };

/** The trunk is one slice, which has no surface. */
const IN_3D = ['spine', 'aorta', 'wall', 'bowel'];

const share = (color) => rgbOf(color).map((part) => part / 255);

const STATUS = {
  lost: 'The browser has paused the 3D view. It continues when the graphics device is available again.',
  unavailable: 'This browser cannot show the 3D view, because WebGL 2 is not available.',
};

/** How an outline of a system is drawn; null leaves it out. */
function lookOfMask(id, mask, segments) {
  if (id === 'bowel') {
    const look = bowelLook(mask, segments);
    return look.isInside ? null : { ...look, opacity: 100 };
  }
  const { label, color } = systemOf(id);
  return mask.label === CALCIUM.label ? CALCIUM : { label, color, opacity: id === 'aorta' ? VESSEL_OPACITY : 100 };
}

/** The stored outlines of the systems but the trunk. Those with the same `group` are drawn as one, and it names them. */
function systemScene(collection, series, systems) {
  return IN_3D.filter((id) => systems.solid.includes(id)).flatMap((id) => masksOfSystem(series, id).map((mask) => {
    const look = lookOfMask(id, mask, systems.dataOf(id, series)?.segments);
    return look && { ...look, url: maskSurface(collection, series, mask), label: `${look.label}, ${series.studyDate}`, group: look.label };
  }).filter(Boolean));
}

/** The models that are read, with those of a group as one surface. */
function merged(models) {
  const groups = Map.groupBy(models, ({ group, url }) => group ?? url);
  return [...groups.values()].map((items) => (items.length === 1 ? items[0] : { ...items[0], mesh: mergedMesh(items.map(({ mesh }) => mesh)) }));
}

/** What is drawn: the organs switched on, the bones, and with `both` one organ on both dates. */
function sceneOf({ collection, first, second, looks, focused, both, hasBones }) {
  const organ = (series, mask, color) => ({
    isOrgan: !isFocusMask(mask), isStored: isFocusMask(mask),
    url: maskSurface(collection, series, mask), label: `${mask.label}, ${series.studyDate}, ${volumeText(mask)}`, color: color ?? looks.lookOf(mask.label).color, opacity: looks.lookOf(mask.label).opacity,
  });
  if (both) {
    return [...liveMasks(first, focused).map((mask) => organ(first, mask)), ...liveMasks(second, focused).map((mask) => ({ ...organ(second, mask, SECOND_COLOR), opacity: 55 }))];
  }
  const organs = liveMasks(first).filter(({ label }) => (focused ? label === focused : looks.lookOf(label).isShown)).map((mask) => organ(first, mask));
  const [{ url }] = rangeModels(collection, [first], BONE);
  if (focused && organs.some(({ isStored }) => isStored)) return organs; // a focus alone, as large as the pane allows
  return hasBones ? [...organs, { url, label: `Bones, ${first.studyDate}`, color: BONE_COLOR, opacity: organs.length > 0 ? BONE_OPACITY : 100 }] : organs;
}

/** Turning and zooming without a drag. */
function ViewButtons({ view }) {
  return (
    <div role="group" aria-label="3D view" className="flex">
      <IconButton icon={RotateCcwSquare} label="Turn left" onClick={() => view.orbit(-TURN_STEP, 0)} />
      <IconButton icon={RotateCwSquare} label="Turn right" onClick={() => view.orbit(TURN_STEP, 0)} />
      <IconButton icon={Plus} label="Move closer" onClick={() => view.zoom(1 / ZOOM_STEP)} />
      <IconButton icon={Minus} label="Move away" onClick={() => view.zoom(ZOOM_STEP)} />
      <IconButton icon={RotateCcw} label="Reset the 3D view" onClick={() => view.resetView()} />
    </div>
  );
}

function Empty({ station }) {
  const { readOnly } = station;
  return (
    <div className="pointer-events-auto max-w-sm rounded-sm bg-black/80 p-2 text-sm">
      <p>No organs are extracted from this series yet.</p>
      {readOnly
        ? <p className="text-ink-soft">A user with write access to this collection can extract them.</p>
        : <button type="button" className={`${button} mt-2`} onClick={station.extractAll}><ScanSearch {...icon} /> Extract the organs</button>}
    </div>
  );
}

/**
 * The 3D view: the organs of the open series, each in its colour, with the
 * bones around them. While two dates are open it shows either, or one organ
 * of both.
 */
export default function SurfacePane({ station }) {
  const { collection, main, second, looks, focused, isAlone, review } = station;
  const canBones = main.series.recognizable !== 'yes';
  const [hasBones, setBones] = useState(canBones);
  const [date, setDate] = useState('first');
  const [aroundFoci, setAroundFoci] = useState(AROUND_FOCI);
  const { canvasRef, renderer, status } = useMeshRenderer();
  const [view, setView] = useState(null);

  const isBoth = date === 'both' && Boolean(second && focused && liveMasks(second.series, focused).length > 0);
  const shown = date === 'second' && second && isSolid(second.series) ? second.series : main.series;
  const text = JSON.stringify(sceneOf({ collection, first: isBoth ? main.series : shown, second: second?.series, looks, focused, both: isBoth, hasBones }).concat(isBoth || focused ? [] : systemScene(collection, shown, station.systems)));
  const scene = useMemo(() => JSON.parse(text), [text]);
  const { results, retry } = useMeshModels(scene, fetchSurface);

  const areas = !isBoth && review.hasMarks ? review.areas.filter(({ seriesKey, label }) => seriesKey === shown.key && looks.lookOf(label).isShown && (!focused || focused === label)) : [];
  const hasAreas = areas.length > 0;
  const foci = useFociMesh(areas.filter((area) => !maskOfFocus(shown, area))); // a stored one has its own shape
  const vessels = station.systems.solid.includes('vessels') && !isBoth && !focused ? station.systems.dataOf('vessels', shown) : undefined;
  const aorta = station.systems.dataOf('aorta', shown);
  /** The vessels are drawn from their measured course, which needs no stored outline. */
  const tubes = useMemo(() => (vessels ? vesselTubes(vessels, aorta) : []), [vessels, aorta]);
  const hasFoci = Boolean(foci) || scene.some(({ isStored }) => isStored);
  useEffect(() => {
    if (!renderer) return;
    const drawn = merged(scene.map((item) => ({ ...item, mesh: results[item.url]?.mesh })).filter(({ mesh }) => mesh && !mesh.empty))
      .map(({ mesh, color, opacity, isOrgan }) => ({ mesh, color: share(color), opacity: (hasFoci && isOrgan ? Math.min(opacity, aroundFoci) : opacity) / 100 }));
    renderer.setModels((foci ? [{ mesh: foci, color: share(FOCUS_COLOR), opacity: 1 }] : []).concat(tubes.map(({ mesh, color }) => ({ mesh, color: share(color), opacity: 1 })), drawn).slice(0, MAX_SURFACES), { centred: isBoth, background: [0, 0, 0] });
  }, [renderer, scene, results, isBoth, foci, hasFoci, aroundFoci, tubes]);

  useEffect(() => {
    if (!renderer || !hasAreas) return undefined;
    renderer.watch(setView);
    return () => renderer.watch(null);
  }, [renderer, hasAreas]);

  const dates = second ? [['first', main.series.studyDate], ['second', second.series.studyDate], ['both', 'Both']] : [];
  const failed = scene.filter(({ url }) => results[url]?.error);
  const isLoading = scene.some(({ url }) => !results[url]);
  const chooseDate = (id) => {
    setDate(id);
    if (id === 'both' && !focused) station.setFocused(station.sharedLabels[0]);
  };
  return (
    <section aria-label="3D view" data-own-keys onPointerDownCapture={() => station.setActive(SURFACE.id)} onFocusCapture={() => station.setActive(SURFACE.id)}
      className={`relative min-h-0 min-w-0 overflow-hidden bg-black outline-1 -outline-offset-1 ${station.active === SURFACE.id ? 'outline-mark' : 'outline-line'}`}>
      <canvas ref={canvasRef} role="img" tabIndex={0} onDoubleClick={() => station.toggleMaximised(SURFACE.id)}
        aria-label={describeScene(scene.map((model) => ({ model: { date: model.label }, result: results[model.url] })))}
        className="absolute inset-0 h-full w-full cursor-grab touch-none focus-visible:outline-2 focus-visible:-outline-offset-3 focus-visible:outline-mark active:cursor-grabbing" />
      {hasAreas && view && (
        <svg aria-hidden="true" className="pointer-events-none absolute inset-0 h-full w-full" fill="none">
          {areas.map((area) => {
            const { id, centreMm } = area;
            const { x, y } = view.project(centreMm.map((mm) => mm / 1000));
            const isSelected = id === review.selected?.id;
            const hasRing = isSelected || !isFocus(area); // a focus is a body of its own
            return (
              <g key={id}>
                {hasRing && <circle data-area={id} cx={x} cy={y} r={isSelected ? 10 : 5} stroke={isFocus(area) ? FOCUS_COLOR : AREA_COLOR} strokeWidth={isSelected ? 3 : 1.75} />}
                {isPossibleStone(area) && <StoneArrow x={x} y={y} gap={6} color={FOCUS_COLOR} />}
              </g>
            );
          })}
        </svg>
      )}
      <div className="absolute left-1 top-1 z-10 flex flex-wrap items-center gap-1">
        <h2 className="on-image mx-1.5 flex items-center gap-1.5 text-sm font-semibold"><Box {...icon} /> 3D</h2>
        {renderer && <ViewButtons view={renderer} />}
        {canBones && <IconButton icon={Bone} label={hasBones ? 'Hide the bones' : 'Show the bones'} aria-pressed={hasBones} onClick={() => setBones(!hasBones)} />}
        {dates.map(([id, name]) => <button key={id} type="button" aria-pressed={date === id} disabled={id === 'both' && station.sharedLabels.length === 0} onClick={() => chooseDate(id)} className={`${button} min-h-7! px-2! font-mono text-xs!`}>{name}</button>)}
        {focused && <button type="button" className={`${button} min-h-7! px-2!`} onClick={() => station.setFocused(null)}>Show all organs</button>}
      </div>
      <IconButton icon={isAlone ? Minimize2 : Maximize2} label={isAlone ? 'Show all panes' : 'Fill the station'} shortcut="F" place="left" className="absolute! right-0 top-0 z-10" onClick={() => station.toggleMaximised(SURFACE.id)} />
      <div className="pointer-events-none absolute inset-x-2 bottom-2 space-y-1">
        {STATUS[status] && <p role="status" className="on-image text-sm text-warn">{STATUS[status]}</p>}
        {isLoading && status === 'ready' && <p role="status" className="on-image animate-pulse text-sm text-ink-soft motion-reduce:animate-none">Building the 3D surfaces…</p>}
        {failed.map(({ url, label }) => <div key={url} className="pointer-events-auto max-w-md"><ErrorNote error={{ message: `${label}: ${results[url].error}` }} onRetry={() => retry(url)} /></div>)}
        {isBoth && <p className="on-image text-xs text-warn">Each date is moved to its own middle. An offset between them is not a measured change.</p>}
        {liveMasks(shown).length === 0 && tubes.length === 0 && !scene.some(({ group }) => group) && <Empty station={station} />}
        {hasFoci && scene.some(({ isOrgan }) => isOrgan) && (
          <label className="on-image pointer-events-auto flex w-fit items-center gap-2 text-xs">Organ opacity
            <input type="range" min={5} max={100} step={5} value={aroundFoci} onChange={(e) => setAroundFoci(Number(e.target.value))} className="w-32" />
          </label>
        )}
        <ul className="on-image flex flex-wrap gap-x-3 gap-y-0.5 text-xs">
          {scene.filter(({ label }, at) => scene.findIndex((item) => item.label === label) === at).map(({ url, label, color }) => <li key={url} className="flex items-center gap-1.5"><span aria-hidden="true" className="h-2.5 w-2.5 rounded-full" style={{ backgroundColor: color }} />{label}</li>)}
          {tubes.map(({ name, color }) => <li key={name} className="flex items-center gap-1.5"><span aria-hidden="true" className="h-2.5 w-2.5 rounded-full" style={{ backgroundColor: color }} />{name}, {shown.studyDate}</li>)}
          {foci && <li className="flex items-center gap-1.5"><span aria-hidden="true" className="h-2.5 w-2.5 rounded-full" style={{ backgroundColor: FOCUS_COLOR }} />Dense foci, as balls of the same volume</li>}
        </ul>
      </div>
    </section>
  );
}
