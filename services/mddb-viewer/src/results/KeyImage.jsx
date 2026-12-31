import { pixelOf } from '@panel/lib/plane-geometry';
import { pictureBox } from '@panel/lib/plane-view';
import { patientAxes, readingGeometry } from '@panel/lib/reading-layout';
import { useOnePicture } from '@panel/lib/use-pictures';
import { closeView } from '../lib/close-up';
import ImageMarks from '../station/ImageMarks';
import PictureCanvas from '../station/PictureCanvas';

const SIDE = { width: 192, height: 192 };
/** What the image shows along its side, in millimetres: enough to recognise the organ. */
const SPAN_MM = 120;
/** Soft tissue, in which a dense focus is white. */
const WINDOW = { center: 50, width: 360 };

/** The slice through the middle of a finding, with its marker. */
export default function KeyImage({ loader, collection, finding: { id, area, series, voxel, name, organ } }) {
  const answer = useOnePicture(loader, `key image ${id}`, { collection, key: series.key, plane: 'axial', index: voxel.slice, ...(series.calibrated && WINDOW) });
  if (!answer?.bitmap) return <span className="block h-48 w-48 bg-black" />;
  const geometry = readingGeometry(answer.geometry, patientAxes(series.orientation));
  const { x, y } = pixelOf(voxel, geometry);
  const box = pictureBox(SIDE, geometry, closeView(SIDE, geometry, { x: x / geometry.width, y: y / geometry.height }, SPAN_MM));
  return (
    <span role="img" aria-label={`Image ${voxel.slice + 1} of ${series.sliceCount}: ${name}, ${organ}`} className="relative block h-48 w-48 overflow-hidden bg-black">
      <PictureCanvas bitmap={answer.bitmap} geometry={geometry} box={box} />
      <ImageMarks box={box} geometry={geometry} voxel={voxel} hasCrosshair={!area} distances={[]} seeds={[]} areas={area ? [area] : []} selected={area} />
      <span className="on-image absolute bottom-1 left-1.5 font-mono text-xs text-white">{voxel.slice + 1}/{series.sliceCount}</span>
    </span>
  );
}
