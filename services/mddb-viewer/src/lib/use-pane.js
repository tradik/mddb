import { useEffect, useRef } from 'react';
import { attachPaneInput, DRAGS, PRESSES } from '@panel/lib/pane-input';
import { movedTo, pixelOf, voxelAt } from '@panel/lib/plane-geometry';
import { pictureBox } from '@panel/lib/plane-view';

const OPTIONS = {
  drags: { ...DRAGS, measure: (pane, _start, _travel, point) => pane.extendDistance(point) },
  presses: { ...PRESSES, measure: (pane, point) => pane.beginDistance(point), segment: (pane, point) => pane.pick(point) },
  keys: () => undefined, // the station has the keys, see station-keys
};

/**
 * Connects the mouse, and through `station.register` the keys, to one image
 * pane. `shown` is what is on screen: `{ picture, geometry, area, view,
 * index, count, axis }`.
 */
export function usePane({ frameRef, station, pane: { id, plane }, side, shown }) {
  const { viewer, distances, organs, register } = station;
  const { slot, series, volume, voxel } = side;
  const { picture, geometry, area, view, index, count, axis } = shown;

  /** A point of the pane as shares of the picture's sides, or null before there is one. */
  const shareOf = ({ x, y }) => {
    if (!picture || !area) return null;
    const box = pictureBox(area, geometry, view);
    return { x: (x - box.left) / box.width, y: (y - box.top) / box.height };
  };
  const at = (use) => (point) => {
    const share = shareOf(point);
    if (share) use(share);
  };
  const toVoxel = (share) => voxelAt(share, geometry, voxel, volume.size);
  const place = () => ({ seriesKey: series.key, studyDate: series.studyDate, plane, index, widthMm: geometry.widthMm, heightMm: geometry.heightMm });
  const isScaled = picture && picture.info.pixelWidthMm !== null;
  const markDistance = () => {
    const { x, y } = pixelOf(voxel, geometry);
    distances.mark(place(), { x: x / geometry.width, y: y / geometry.height });
  };

  const current = useRef(null);
  useEffect(() => {
    current.current = {
      tool: station.tool, index, last: count - 1, view, area: area ?? { width: 1, height: 1 }, window: picture?.info,
      moveTo: (target) => viewer.move(slot, movedTo(voxel, axis, target, volume.size)),
      pointTo: at((share) => viewer.move(slot, toVoxel(share))),
      setView: (next) => station.setView(plane, next),
      setWindow: viewer.setWindow,
      beginDistance: at((share) => isScaled && distances.begin(place(), share)),
      extendDistance: at(distances.extend),
      pick: at((share) => {
        viewer.move(slot, toVoxel(share));
        organs.click(side, toVoxel(share));
      }),
      /** Moves the crosshair by a pixel of the picture, for the keyboard. */
      step(dx, dy) {
        if (!picture) return;
        const { across, down } = geometry;
        const moved = movedTo(voxel, across.axis, voxel[across.axis] + Math.sign(across.step) * dx, volume.size);
        viewer.move(slot, movedTo(moved, down.axis, voxel[down.axis] + Math.sign(down.step) * dy, volume.size));
      },
      mark() {
        if (organs.armed) organs.click(side, voxel);
        else if (station.tool === 'measure' && isScaled) markDistance();
      },
    };
  });
  useEffect(() => attachPaneInput(frameRef.current, () => current.current, OPTIONS), [frameRef]);
  useEffect(() => register(id, { get current() { return current.current; } }), [register, id]);
}
