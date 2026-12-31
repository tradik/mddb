import { useCallback } from 'react';
import { liveMasks } from '@panel/lib/dicom-masks';
import { PLANES } from '@panel/lib/plane-geometry';
import { readingGeometry } from '@panel/lib/reading-layout';
import { useOnePicture } from '@panel/lib/use-pictures';
import { acrossSecond, overlayBox } from '../lib/alignment';
import DifferenceMap from './DifferenceMap';
import MaskLayer from './MaskLayer';
import PictureCanvas from './PictureCanvas';

/** The outlines of the second date, whatever the organ. */
export const SECOND_COLOR = '#4dd0e1';

const planeAcross = (axis) => Object.keys(PLANES).find((plane) => PLANES[plane].axis === axis);

/**
 * The second study over an image of the first: mixed in by its opacity, on
 * one side of a curtain, or as a map of the differences. It lies where the
 * alignment of the station puts it, in the scale of the image below.
 */
export default function FusionLayer({ station, axis, voxel, picture, geometry, box, area }) {
  const { viewer, collection, fusion, second, main, looks } = station;
  const { alignment, mode, tint } = fusion;
  const ready = alignment && second.volume;
  const secondAxis = ready ? acrossSecond(alignment, axis) : 'slice';
  const index = ready ? Math.round(alignment.toSecond(voxel)[secondAxis]) : -1;
  const isInside = ready && index >= 0 && index < second.volume.size[secondAxis];
  const request = isInside ? { collection, key: second.series.key, plane: planeAcross(secondAxis), index } : null;
  const window = second.series.calibrated === main.series.calibrated ? { center: picture.info.center, width: picture.info.width } : {};
  const answer = useOnePicture(viewer.loader, `over ${axis}`, request && { ...request, ...window });
  const paint = useCallback((context, width, height) => {
    if (!tint) return;
    context.globalCompositeOperation = 'multiply';
    context.fillStyle = tint;
    context.fillRect(0, 0, width, height);
  }, [tint]);

  if (ready && !isInside) return <p className="on-image absolute inset-x-0 bottom-1/3 text-center text-sm text-warn">The study of {second.series.studyDate} does not reach this image.</p>;
  if (!answer?.bitmap) return null;
  const overlay = readingGeometry(answer.geometry, second.volume.axes);
  const share = overlayBox(alignment, geometry, overlay);
  const place = { left: box.left + share.left * box.width, top: box.top + share.top * box.height, width: share.width * box.width, height: share.height * box.height };
  if (mode === 'difference') return <DifferenceMap first={picture} geometry={geometry} box={box} second={answer.bitmap} overlay={overlay} share={share} threshold={fusion.threshold} />;

  const isCurtain = mode === 'curtain';
  const masks = fusion.hasOutlines ? liveMasks(second.series).filter(({ label }) => looks.lookOf(label).isShown) : [];
  return (
    <div className="pointer-events-none absolute inset-0" style={{ clipPath: isCurtain ? `inset(0 0 0 ${fusion.curtain}%)` : undefined }}>
      {isCurtain && <div className="absolute inset-0 bg-black" />}
      <PictureCanvas bitmap={answer.bitmap} geometry={overlay} box={place} paint={paint} aria-hidden="true" style={{ opacity: isCurtain ? 1 : fusion.opacity / 100 }} />
      {masks.map((mask) => (
        <MaskLayer key={mask.key} loader={viewer.loader} name={`mask over ${axis} ${mask.key}`} request={request} mask={mask} axes={second.volume.axes} box={place} color={SECOND_COLOR} filled={false} />
      ))}
      {isCurtain && <div className="absolute inset-y-0 w-0.5 bg-mark" style={{ left: (fusion.curtain / 100) * area.width }} />}
    </div>
  );
}
