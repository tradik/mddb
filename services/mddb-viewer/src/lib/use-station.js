import { useCallback, useMemo, useRef, useState } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { canSegment, isSolid } from '@panel/lib/dicom-format';
import { liveMasks } from '@panel/lib/dicom-masks';
import { useSeriesMasks } from '@panel/lib/use-series-masks';
import { useFeatures } from '@panel/lib/features';
import { useViewer } from '@panel/lib/use-viewer';
import { SURFACE, panesOf } from './layouts';
import { placeOfMask } from './mask-place';
import { ORGANS } from './organs';
import { choiceError, seriesOfMask } from './outlines';
import { sharedOrgans } from './organ-surface';
import { SEGMENT_TOOL } from './tools';
import { isFocus } from './dense-foci';
import { isUnusual } from './novelty';
import { maskOfFocus } from './focus-masks';
import { withSystemMasks } from './system-masks';
import { WHOLE, datesOf } from './time-dates';
import { useDistances } from './use-distances';
import { useFusion } from './use-fusion';
import { useEntries } from './use-entries';
import { useFacts } from './use-facts';
import { useSaveFinding } from './use-findings';
import { useMaskLooks } from './use-mask-looks';
import { useFindOrgans } from './use-find-organs';
import { useOrgans } from './use-organs';
import { useOverTime } from './use-over-time';
import { useReference } from './use-reference';
import { useReferenceRanges } from './use-reference-ranges';
import { useReview } from './use-review';
import { useSegmenter } from './use-segmenter';
import { useSystems } from './use-systems';
import { useTimeMode } from './use-time-mode';
import { counterpartOf } from './worklist';

/** The name the images of the view over time register under. */
export const OVER_TIME = 'over time';

/** How the open dates are shown: the planes of one, two laid over each other or side by side. */
function modeOf(second, isFused) {
  if (!second) return 'planes';
  return isFused ? 'fusion' : 'beside';
}

/** Which of the panes fills the station, if one does, those that show, and the one that is worked in. */
function shownPanes({ panes, series, maximised, activeId }) {
  const alone = maximised === SURFACE.id && isSolid(series) ? SURFACE : panes.find(({ id }) => id === maximised);
  const visible = alone ? [alone] : panes;
  return { alone, visible, active: visible.some(({ id }) => id === activeId) ? activeId : visible[0].id };
}

/** The names of the organs extracted on both open dates, the largest first. */
const sharedLabelsOf = (main, second) => (second ? sharedOrgans(main.series, second.series).map(({ label }) => label) : []);

/** The place of a close-up on the plane `on` of a series, or null where there is none or it was left. */
const placeUpClose = (closeUp, key, on) => (closeUp && closeUp.seriesKey === key && !closeUp.left.includes(on) ? closeUp.voxel : null);

/**
 * Everything the station shares between its parts: the open series and where
 * the crosshair is (`viewer`, the state the panel's viewer uses as well), the
 * layout, the masks and how they are drawn, the distances and the overlay of
 * two studies.
 */
export function useStation({ timeline, startKey }) {
  const { collection, subjectId, studies, readOnly } = timeline;
  const { dicomLocate, dicomReview, dicomNovelty, dicomReport, dicomExplain, dicomSpine, dicomAorta, dicomBody, dicomWall, dicomBowel, dicomEvents, dicomFacts, dicomCard, dicomHypotheses, dicomReferences, dicomStoneFacts, dicomVessels, dicomAppendix, dicomEntheses, dicomSegmenter, dicomAttachments, dicomOrgans } = useFeatures();
  const { series: listed, version, masks, descriptions, findings } = useSeriesMasks(studies);
  const seriesList = useMemo(() => listed.map(withSystemMasks), [listed]);
  const viewer = useViewer(collection, seriesList, { key: startKey });
  const [main, second] = viewer.sides;
  const [layout, setLayout] = useState('grid');
  const [plane, setPlane] = useState('axial');
  const [maximised, setMaximised] = useState(null);
  const [activeId, setActiveId] = useState('0 axial');
  const [isInverted, setInverted] = useState(false);
  const [isFused, setFused] = useState(false);
  const [focused, setFocused] = useState(null);
  const [isCardOpen, setCardOpen] = useState(false);
  const [hasRays, setHasRays] = useState(false);
  const [closeUp, setCloseUp] = useState(null);
  const distances = useDistances();
  const facts = useFacts({ collection, subjectId, isOn: dicomFacts });
  const entries = useEntries({ collection, subjectId, isOn: dicomCard });
  const labels = useMemo(() => seriesList.flatMap((series) => liveMasks(series).map(({ label }) => label)), [seriesList]);
  const looks = useMaskLooks(labels);
  /** The timeline says which outlines the server has stored, and which of them are in use. */
  const readMasks = async (keys) => {
    const { studies: now } = await mddbClient.getDicomTimeline({ collection, subjectId });
    for (const series of now.flatMap((study) => study.series).filter(({ key }) => keys.includes(key))) masks.add(series.key, series.masks);
  };
  /** Which outline of an organ is in use can change with one that comes or goes. */
  const readSpares = async (mask) => {
    const own = seriesList.find(({ key }) => key === seriesOfMask(mask));
    if (own && [...own.masks, ...own.spareMasks].some(({ model }) => model)) await readMasks([own.key]);
  };
  const segmenter = useSegmenter({ collection, isOn: dicomSegmenter, seriesKeys: seriesList.map(({ key }) => key), onStored: readMasks });
  const finder = useFindOrgans({ collection, onStored: readMasks });
  const [previews, setPreviews] = useState([]);
  const [vectors, setVectors] = useState('');
  const fusion = useFusion({ isOn: isFused && Boolean(second), collection, sides: viewer.sides, rule: viewer.rule });
  const available = [dicomSpine && 'spine', dicomAorta && 'aorta', dicomBody && 'body', dicomWall && 'wall', dicomBowel && 'bowel', dicomVessels && 'vessels', dicomAppendix && 'appendix', dicomEntheses && 'entheses'].filter(Boolean);
  const ranges = useReferenceRanges(dicomReferences);
  const systems = useSystems({
    collection, available, references: ranges.option, onSelect: (area) => goTo(area.seriesKey, area.centre),
    onStored: ({ key }) => readMasks([key]),
  });
  const overTime = useOverTime({ collection, studies, seriesList, spineOf: (series) => systems.dataOf('spine', series) });
  const reference = useReference(collection);
  const [hasCalipers, setHasCalipers] = useState(false);
  const saveFinding = useSaveFinding(collection, findings);
  const organs = useOrgans({ collection, masks, onRemoved: readSpares, onStored: (mask) => {
    looks.change(mask.label, { isShown: true });
    void readSpares(mask);
  } });

  const review = useReview({ collection, seriesList, hasNovelty: dicomNovelty, space: vectors, referenceCollection: reference.name, references: ranges.option, onSelect: (area) => {
    looks.change(area.label, { isShown: true });
    if (overTime.isOpen) overTime.openAt(area);
    else goTo(area.seriesKey, area.centre, isFocus(area) || isUnusual(area));
  } });

  const timeMode = useTimeMode({ studies, seriesList, overTime, review, canReview: dicomReview });

  const isMeasurable = canSegment(main.series) && main.series.sliceCount > 1;
  /** One series of every date that can be measured, oldest first; the open one stands for its own date. */
  const systemDates = datesOf(studies, seriesList, WHOLE, isMeasurable ? main.series.key : undefined).map(({ series }) => series);

  const isFlat = main.series.sliceCount === 1 || second?.series.sliceCount === 1;
  const mode = modeOf(second, isFused);
  const panes = panesOf({ layout, plane, isFlat, beside: mode === 'beside' });
  const { alone, visible, active } = shownPanes({ panes, series: main.series, maximised, activeId });

  const paneRefs = useRef({});
  const register = useCallback((id, pane) => {
    paneRefs.current[id] = pane;
    return () => delete paneRefs.current[id];
  }, []);

  const endCompare = () => second && viewer.toggleBeside(second.series.key);
  const compareWith = (key, isOver) => {
    overTime.close();
    if (second?.series.key !== key) viewer.toggleBeside(key);
    setFused(isOver);
    setMaximised(null);
  };
  /** Turns side by side or the overlay on, with the date chosen before or the nearest other one, or off again. */
  const toggleCompare = (isOver) => {
    if (second && isFused === isOver) endCompare();
    else compareWith(second?.series.key ?? counterpartOf(studies, main.series).key, isOver);
  };

  /** Opens a series, or stays in it, at the voxel nearest to a place or to some of its coordinates, from close up when asked to. */
  function goTo(key, exact, isClose = false) {
    const place = Object.fromEntries(Object.entries(exact).map(([axis, at]) => [axis, Math.round(at)]));
    overTime.close();
    setCloseUp(isClose ? { seriesKey: key, voxel: place, left: [] } : null);
    setMaximised(null);
    if (key === main.series.key) viewer.move(0, { ...main.voxel, ...place });
    else {
      endCompare(); // the place is that of one series
      viewer.open(key);
      viewer.move(0, place);
    }
  }
  /** Opens a place like an area: beside the area when it lies in another series, where each then moves on its own. */
  function showBeside(area, { seriesKey, centre }) {
    if (seriesKey === area.seriesKey) goTo(seriesKey, centre);
    else {
      goTo(area.seriesKey, area.centre);
      if (second?.series.key !== seriesKey || main.series.key !== area.seriesKey) viewer.toggleBeside(seriesKey);
      setFused(false);
      viewer.setLocked(false);
      viewer.move(1, centre);
    }
  }
  const goToMask = async (mask) => {
    const voxel = await placeOfMask(collection, mask).catch(() => null);
    if (voxel) viewer.move(0, voxel);
    return voxel !== null;
  };
  /** Lays the two latest dates of an organ over each other, with the crosshair inside it. */
  const overlayOrgan = async ({ label, points }) => {
    const base = points.find(({ series }) => series.key === main.series.key) ?? points.at(-1);
    const other = points.findLast((point) => point !== base);
    if (base.series.key !== main.series.key) viewer.open(base.series.key);
    if (second?.series.key !== other.series.key) viewer.toggleBeside(other.series.key);
    setFused(true);
    setMaximised(null);
    looks.change(label, { isShown: true });
    await goToMask(base.mask);
  };

  /** Extracts the organs the open series does not have yet: the server finds them, or the first one waits for a click. */
  const extractAll = () => {
    if (dicomOrgans && canSegment(main.series)) {
      finder.find(main.series);
      return;
    }
    const missing = ORGANS.map(({ label }) => label).filter((label) => !main.series.masks.some((mask) => mask.label.toLowerCase() === label.toLowerCase()) && !organs.locate.isMissing(main.series, label));
    if (missing.length === 0 || !canSegment(main.series)) return;
    if (dicomLocate) organs.find(main.series, missing);
    else organs.arm(missing[0]);
  };

  return {
    extractAll,
    collection, subjectId, studies, seriesList, version, readOnly, masks, descriptions, saveFinding, viewer, main, second, mode, looks, review, overTime, timeMode,
    canLocate: dicomLocate, canFindAll: dicomOrgans, finder, canReview: dicomReview, canFindSimilar: dicomNovelty, canReport: dicomReport, canExplain: dicomExplain, canWeigh: dicomHypotheses, card: { events: dicomEvents, card: dicomCard, review: dicomReview, weigh: dicomHypotheses, attach: dicomAttachments }, reference, hasCalipers, setCalipers: setHasCalipers,
    fusion, organs, distances, segmenter,
    /** Whose vectors the organs are compared by: empty for those of the server. */
    vectors, setVectors,
    /** Outlines beside the ones in use that are drawn as well, by key. */
    previews, togglePreview: ({ key }) => setPreviews((all) => (all.includes(key) ? all.filter((item) => item !== key) : [...all, key])),
    /** Makes another stored outline of an organ the one that everything uses. */
    chooseOutline: async (series, mask) => {
      const { outlines } = await mddbClient.setCurrentDicomMask({ collection, mask: mask.key }).catch((error) => { throw choiceError(error); });
      const now = new Map(outlines.map(({ maskKey, current, currentSince }) => [maskKey, { current, currentSince }]));
      masks.add(series.key, [...series.masks, ...series.spareMasks].filter(({ key }) => now.has(key)).map((item) => ({ ...item, ...now.get(item.key) })));
      setPreviews((all) => all.filter((key) => key !== mask.key));
    },
    systems, isMeasurable, systemDates, facts, entries,
    isCardOpen, setCardOpen, hasStoneFacts: dicomStoneFacts, hasRays, setRays: setHasRays,
    /** Published values beside the measurements; `onEnter` opens the form for the facts of the patient they wait for. */
    ranges: {
      ...ranges, onEnter: dicomFacts && !readOnly ? () => setCardOpen(true) : undefined,
      setShown: (next) => {
        ranges.setShown(next);
        if (!next) return;
        review.addReferences();
        systems.addReferences();
      },
    },
    /** Shows what was measured of a system in the open series, and measures it first where that was not done. */
    showSystem: (id) => {
      overTime.close();
      if (systems.dataOf(id, main.series)) systems.setShown(id);
      else systems.measure(id, [main.series]);
    },
    panes: visible, isAlone: Boolean(alone), layout, plane, setPlane, active, setActive: setActiveId, register, activePane: () => paneRefs.current[overTime.isOpen ? OVER_TIME : active]?.current,
    isFlat, isInverted, setInverted, focused, endCompare, compareWith, toggleCompare, toggleMaximised: (id) => setMaximised((now) => (now === id ? null : id)),
    counterpart: counterpartOf(studies, main.series),
    tool: organs.armed ? SEGMENT_TOOL.id : viewer.tool,
    setTool: (id) => {
      if (organs.armed) organs.cancel();
      viewer.setTool(id);
    },
    setLayout: (name) => {
      overTime.close();
      if (mode === 'beside') endCompare();
      setLayout(name);
      setMaximised(null);
    },
    /** Opens a series; the window goes back when its values are of another kind. */
    open: (key) => {
      const next = seriesList.find((series) => series.key === key);
      if (next.calibrated !== main.series.calibrated || next.modality !== main.series.modality) viewer.setWindow({});
      overTime.close();
      organs.cancel();
      viewer.open(key);
    },
    /** The place a plane of a series shows from close up, until it is zoomed or moved by hand. */
    closeUpOf: (key, on) => placeUpClose(closeUp, key, on),
    setView: (on, view) => {
      setCloseUp((now) => now && { ...now, left: [...now.left, on] });
      viewer.setView(on, view);
    },
    setFocused,
    /** The organs extracted on both open dates, the largest first. */
    sharedLabels: sharedLabelsOf(main, second),
    /** Shows an organ alone in the 3D view, which fills the station. */
    focusOrgan: (label) => {
      setFocused(label);
      looks.change(label, { isShown: true });
      setMaximised(SURFACE.id);
    },
    showAllIn3d: () => {
      setFocused(null);
      setMaximised(SURFACE.id);
    },
    goToMask,
    goTo,
    showBeside,
    showOverTime: timeMode.showArea,
    /** Shows a place of an image on all dates. */
    showPlace: ({ series, voxel }) => overTime.openPlace(series, { voxel }),
    /** Stores a focus, under a name if there is one, on its own date and on every other one where it was seen. */
    extractFocus: (area, label) => {
      const others = area.dates.filter(({ state, seriesKey }) => state === 'present' && seriesKey !== area.seriesKey);
      return organs.takeFocus([{ seriesKey: area.seriesKey, focus: { ...area, centre: area.exact } }, ...others].map(({ seriesKey, focus }) => {
        const series = seriesList.find(({ key }) => key === seriesKey);
        return { series, label, centre: focus.centre, organ: liveMasks(series, area.label)[0], stored: maskOfFocus(series, focus) };
      }));
    },
    overlayOrgan,
    reset: () => {
      viewer.reset();
      setCloseUp(null);
      setInverted(false);
    },
    escape: () => {
      organs.locate.cancel();
      distances.cancel();
      if (organs.armed) organs.cancel();
    },
  };
}
