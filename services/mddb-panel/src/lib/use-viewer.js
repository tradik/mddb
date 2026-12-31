import { useState } from 'react';
import { placed } from './plane-geometry';
import { START_VIEW } from './plane-view';
import { matchedVoxel, syncRule } from './series-sync';
import { useSliceLoader, useVolume } from './use-pictures';
import { isUnset, moveSide, openMain, openedViewer, setLocked, toggleBeside } from './viewer-state';

/**
 * Everything the panes of the viewer share: the open series with their size
 * and place, the tool, the window and the zoom of each plane. `start` is
 * `{ key, index }` of the series to open first.
 */
export function useViewer(collection, seriesList, start) {
  const loader = useSliceLoader();
  const [state, setState] = useState(() => openedViewer(start));
  const [tool, setTool] = useState('crosshair');
  const [window, setWindow] = useState({});
  const [views, setViews] = useState({});

  const seriesOf = (slot) => seriesList.find(({ key }) => key === state.sides[slot]?.key);
  const [main, second] = [seriesOf(0), seriesOf(1)];
  const volumes = [useVolume(loader, collection, main), useVolume(loader, collection, second)];
  const [a, b] = volumes.map(({ volume }) => volume);
  const rule = second && a && b ? syncRule(main, a, second, b) : null;

  const voxels = state.sides.map((side, slot) => volumes[slot].volume && placed(side.voxel, volumes[slot].volume.size));
  if (rule && state.locked && isUnset(state.sides[1])) voxels[1] = matchedVoxel(rule, voxels[0], a, b);
  const sides = [main, second].filter(Boolean).map((series, slot) => ({ slot, series, ...volumes[slot], voxel: voxels[slot] }));

  /** The place on the other side, once both sizes are known. */
  const matchFrom = (slot) => rule && ((voxel) => matchedVoxel(rule, voxel, volumes[slot].volume, volumes[1 - slot].volume));

  return {
    loader,
    sides,
    rule,
    locked: state.locked,
    only: state.only,
    tool,
    setTool,
    window,
    setWindow,
    viewOf: (plane) => views[plane] ?? START_VIEW,
    setView: (plane, view) => setViews((all) => ({ ...all, [plane]: view })),
    move: (slot, voxel) => setState((s) => moveSide(s, slot, voxel, matchFrom(slot))),
    open: (key) => setState((s) => openMain(s, key)),
    toggleBeside: (key) => setState((s) => toggleBeside(s, key)),
    setLocked: (locked) => setState((s) => setLocked(s, locked, voxels[1])),
    setOnly: (only) => setState((s) => ({ ...s, only })),
    /** Puts zoom, pan and window back; the place stays. */
    reset() {
      setViews({});
      setWindow({});
    },
  };
}
