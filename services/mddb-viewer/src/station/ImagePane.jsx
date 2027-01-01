import { useRef, useState } from 'react';
import { CalendarRange, LoaderCircle, Maximize2, Minimize2 } from 'lucide-react';
import { canSegment, formatValue, pictureAlt, seriesName } from '@panel/lib/dicom-format';
import { liveMasks } from '@panel/lib/dicom-masks';
import { PLANES, pixelOf } from '@panel/lib/plane-geometry';
import { pictureBox } from '@panel/lib/plane-view';
import { readingGeometry } from '@panel/lib/reading-layout';
import { useElementSize } from '@panel/lib/use-element-size';
import { usePicture } from '@panel/lib/use-pictures';
import { reaches } from '../lib/areas';
import { closeView } from '../lib/close-up';
import { SEGMENT_TOOL, TOOLS } from '../lib/tools';
import { usePane } from '../lib/use-pane';
import { bowelLook, masksOfSystem } from '../lib/system-masks';
import { systemOf } from '../lib/systems';
import BodyLayer from '../systems/BodyLayer';
import StoneRays from '../stones/StoneRays';
import SystemMarks from '../systems/SystemMarks';
import ErrorNote from '../ui/ErrorNote';
import IconButton from '../ui/IconButton';
import PaneFrame from '../ui/PaneFrame';
import { button, icon } from '../ui/styles';
import CrosshairValue from './CrosshairValue';
import FusionLayer from './FusionLayer';
import ImageMarks from './ImageMarks';
import MaskLayer from './MaskLayer';
import PaneOverlay from './PaneOverlay';
import PlaceMenu from './PlaceMenu';
import PictureCanvas from './PictureCanvas';
import ScoreLayer from './ScoreLayer';

/** Images longer than this are asked for at the most the server draws. */
const PLAIN_SIZE = 1024;
const FULL_SIZE = 2048;

/** Outlines stored beside the ones in use. */
const SPARE_COLOR = '#ffffff';

const cursorOf = (tool) => [...TOOLS, SEGMENT_TOOL].find(({ id }) => id === tool).cursor;

const shareOf = ({ x, y }, { width, height }) => ({ x: x / width, y: y / height });

/** Where an image lies, for its corner: along the scan, or from the edge of the volume. */
function positionText({ positionMm }, axis, index, { spacing }) {
  if (positionMm !== null) return `${formatValue(positionMm)} mm`;
  return axis !== 'slice' && spacing[axis] ? `${formatValue(index * spacing[axis])} mm from edge` : null;
}

/** The outlines of the series: those switched on, and the stored ones beside them that are previewed. */
function outlinesOn({ looks, mode, fusion, previews }, { series }) {
  const isFused = mode === 'fusion';
  return {
    masks: isFused && !fusion.hasOutlines ? [] : liveMasks(series).filter((mask) => looks.lookOf(mask.label).isShown),
    spares: isFused ? [] : series.spareMasks.filter(({ key }) => previews.includes(key)),
  };
}

/** The points clicked for an extraction that lie on this image, with their numbers. */
function seedsOn({ organs }, { series, axis, index }) {
  if (organs.seriesKey !== series.key) return [];
  return organs.points.map((point, i) => ({ point, number: i + 1 })).filter(({ point }) => point[axis] === index);
}

/** Whether the marks of the systems lie on the images; over two dates they do not. */
const hasSystemMarks = ({ systems, mode }) => systems.hasMarks && mode !== 'fusion';

/** The marked areas that reach this image, and the chosen place of a system. */
function areasOn(station, { series, plane, index }) {
  const { review, looks, systems: { selected } } = station;
  const areas = review.hasMarks ? review.areas.filter((area) => area.seriesKey === series.key && looks.lookOf(area.label).isShown && reaches(area, plane, index)) : [];
  const hasSelected = hasSystemMarks(station) && selected?.seriesKey === series.key && reaches(selected, plane, index);
  return hasSelected ? [...areas, selected] : areas;
}

/** The outlines of fat and muscle, on the one image they are measured on. */
function tissueOn({ systems, mode }, { series, plane, index }) {
  const isShown = systems.hasTissue && mode !== 'fusion' && plane === 'axial' && systems.dataOf('body', series)?.reference.slice === index;
  return isShown ? masksOfSystem(series, 'body') : [];
}

/** The outlines of the abdominal wall or the bowel while it is on screen, those that reach this image. */
function partsOn(station, { series, axis, index }) {
  const { systems } = station;
  if (!hasSystemMarks(station) || !['wall', 'bowel'].includes(systems.shown)) return [];
  const lookOf = (mask) => (systems.shown === 'wall' ? systemOf('wall') : bowelLook(mask, systems.dataOf('bowel', series)?.segments));
  return masksOfSystem(series, systems.shown).map((mask) => ({ mask, look: lookOf(mask) }))
    .filter(({ look: { box: { [`${axis}s`]: range } = {} } }) => !range || (index >= range.start && index < range.end));
}

/** The organs whose map of scores is switched on. */
function scoredOn({ review, looks }, { series }) {
  if (!review.scoreSet) return [];
  return review.results.filter(({ series: { key }, mask, scoreMap }) => scoreMap && key === series.key && looks.lookOf(mask.label).isShown);
}

/** The facts of the chosen stone, whose rays are drawn on axial images. */
const raysOn = ({ hasRays, review: { selected } }, { series, plane }) => hasRays && plane === 'axial' && selected?.seriesKey === series.key && selected.stoneFacts;

/** One plane of one series, with its masks, what was measured on it and, in the overlay mode, the second study. */
export default function ImagePane({ station, pane, side, subjectId }) {
  const { viewer, collection, looks, distances, mode, review, systems } = station;
  const { series, volume, voxel, slot } = side;
  const { plane, id } = pane;
  const { label, axis, color } = PLANES[plane];
  const frameRef = useRef(null);
  const area = useElementSize(frameRef);
  const count = volume.size[axis];
  const index = voxel[axis];
  const planeLabel = count === 1 ? 'image' : label.toLowerCase();
  const base = { collection, key: series.key, plane, ...(Math.max(volume.size.row, volume.size.column) > PLAIN_SIZE && { maxSize: FULL_SIZE }) };
  // The window belongs to the values of the first series.
  const window = series.calibrated === station.main.series.calibrated ? viewer.window : {};
  const { picture, isCurrent, error, retry } = usePicture(viewer.loader, `${slot} ${series.key} ${plane}`, { ...base, ...window }, index, count);
  const geometry = picture && readingGeometry(picture.geometry, volume.axes);
  const closeUp = geometry && area && station.closeUpOf(series.key, plane);
  const view = closeUp ? closeView(area, geometry, shareOf(pixelOf(closeUp, geometry), geometry)) : viewer.viewOf(plane);
  const box = geometry && area && pictureBox(area, geometry, view);
  usePane({ frameRef, station, pane, side, shown: { picture, geometry, area, view, index, count, axis } });

  const [menuAt, setMenuAt] = useState(null);
  const hasPlaces = station.timeMode.isPossible && canSegment(series) && count > 1;
  /** A right click moves the crosshair there and offers the place on all dates. */
  const openMenu = (event) => {
    if (!hasPlaces || !box) return;
    event.preventDefault();
    const { left, top } = frameRef.current.getBoundingClientRect();
    const at = { x: event.clientX - left, y: event.clientY - top };
    station.activePane().pointTo(at);
    setMenuAt(at);
  };

  const isActive = station.active === id;
  const name = `${series.studyDate}, ${planeLabel}`;
  const isFused = mode === 'fusion';
  const image = { series, plane, axis, index };
  const { masks, spares } = outlinesOn(station, image);
  const onImage = ({ seriesKey, plane: on, index: at }) => seriesKey === series.key && on === plane && at === index;
  const seeds = seedsOn(station, image);
  const areas = areasOn(station, image);
  const tissue = tissueOn(station, image);
  const parts = partsOn(station, image);
  const scored = scoredOn(station, image);
  const rays = raysOn(station, image);
  const facts = {
    subjectId, date: series.studyDate, name: seriesName(series), modality: series.modality, planeLabel, color, index, count,
    position: picture && positionText(picture.info, axis, index, volume),
  };

  return (
    <section aria-label={name} onPointerDownCapture={() => station.setActive(id)} onFocusCapture={() => station.setActive(id)}
      className={`@container relative min-h-0 min-w-0 overflow-hidden bg-black outline-1 -outline-offset-1 ${isActive ? 'outline-mark' : 'outline-line'}`}>
      <PaneFrame frameRef={frameRef} cursor={cursorOf(station.tool)} role="application" tabIndex={0} aria-label={`${name}, image`} onDoubleClick={() => station.toggleMaximised(id)} onPointerUp={distances.finish} onContextMenu={openMenu}>
        {box && (
          <>
            <PictureCanvas bitmap={picture.bitmap} geometry={geometry} box={box} style={{ filter: station.isInverted ? 'invert(1)' : undefined }} role="img" aria-label={pictureAlt(label, picture.info, count)} />
            {isFused && <FusionLayer station={station} plane={plane} axis={axis} voxel={voxel} picture={picture} geometry={geometry} box={box} area={area} />}
            {scored.map(({ mask, scoreMap }) => <ScoreLayer key={mask.key} map={scoreMap} set={review.scoreSet} label={mask.label} plane={plane} index={index} volume={volume} geometry={geometry} box={box} />)}
            {masks.map((mask) => {
              const look = looks.lookOf(mask.label);
              return <MaskLayer key={mask.key} loader={viewer.loader} name={`mask ${slot} ${plane} ${mask.key}`} request={{ ...base, index }} mask={mask} axes={volume.axes} box={box} color={look.color} opacity={look.opacity} filled={!isFused && !review.scoreSet} />;
            })}
            {spares.map((mask) => <MaskLayer key={mask.key} loader={viewer.loader} name={`spare ${slot} ${plane} ${mask.key}`} request={{ ...base, index }} mask={mask} axes={volume.axes} box={box} color={SPARE_COLOR} filled={false} />)}
            {parts.map(({ mask, look }) => <MaskLayer key={mask.key} loader={viewer.loader} name={`part ${slot} ${plane} ${mask.key}`} request={{ ...base, index }} mask={mask} axes={volume.axes} box={box} color={look.color} />)}
            {tissue.length > 0 && <BodyLayer key={tissue.map(({ key, voxelCount }) => `${key} ${voxelCount}`).join(' ')} request={{ ...base, index }} masks={tissue} axes={volume.axes} box={box} />}
            {hasSystemMarks(station) && <SystemMarks systems={systems} series={series} volume={volume} plane={plane} index={index} box={box} geometry={geometry} />}
            {rays && <StoneRays facts={rays} volume={volume} index={index} box={box} geometry={geometry} />}
            <ImageMarks box={box} geometry={geometry} voxel={voxel} seeds={seeds} areas={areas} selected={review.selected} hasCalipers={station.hasCalipers} hasCrosshair={station.panes.length > 1 || ['crosshair', 'measure'].includes(station.tool)}
              distances={[...distances.list, distances.draft].filter((item) => item && onImage(item))} />
          </>
        )}
        <PaneOverlay facts={facts} picture={picture} geometry={geometry} axes={volume.axes} box={box ?? { width: 0 }} zoom={view.zoom} area={area ?? { width: 0 }}>
          {isActive && <CrosshairValue collection={collection} seriesKey={series.key} voxel={voxel} />}
        </PaneOverlay>
        {!isCurrent && !error && (
          <output className="on-image pointer-events-none absolute inset-x-0 bottom-1/4 flex items-center justify-center gap-2 text-sm text-ink-soft">
            <LoaderCircle className="h-4 w-4 animate-spin motion-reduce:animate-none" aria-hidden="true" /> {picture ? <span className="sr-only">Loading image</span> : 'Loading image…'}
          </output>
        )}
      </PaneFrame>
      {error && <ErrorNote error={error} onRetry={retry} className="absolute inset-x-6 top-1/3 mx-auto max-w-md" />}
      <input type="range" min={1} max={count} value={index + 1} disabled={count === 1} aria-label={`${name}, position`} aria-valuetext={`${index + 1} of ${count}`}
        onChange={(e) => viewer.move(slot, { ...voxel, [axis]: Number(e.target.value) - 1 })}
        className="slice-slider absolute bottom-2 right-0 top-9 w-6 opacity-70 hover:opacity-100 focus-visible:opacity-100 focus-visible:outline-2 focus-visible:outline-mark disabled:hidden" />
      {menuAt && <PlaceMenu at={menuAt} openerRef={frameRef} onShow={() => station.showPlace(side)} onClose={() => setMenuAt(null)} />}
      {isActive && hasPlaces && <button type="button" title="Shows the place of the crosshair on every date. A right click on the image does the same for the place clicked." className={`${button} absolute left-2 top-16 min-h-7! bg-black/60! px-2! text-xs!`} onClick={() => station.showPlace(side)}><CalendarRange {...icon} /> This place on all dates</button>}
      {(station.isAlone || station.panes.length > 1) && (
        <IconButton icon={station.isAlone ? Minimize2 : Maximize2} label={station.isAlone ? 'Show all panes' : 'Fill the station'} shortcut="F" place="left" className="absolute! right-0 top-0" onClick={() => station.toggleMaximised(id)} />
      )}
    </section>
  );
}
