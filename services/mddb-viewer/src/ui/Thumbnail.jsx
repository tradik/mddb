import { useEffect, useRef } from 'react';
import { ImageOff } from 'lucide-react';
import { isUsable } from '@panel/lib/dicom-format';
import { drawMatrix, patientAxes, readingGeometry } from '@panel/lib/reading-layout';
import { useOnePicture } from '@panel/lib/use-pictures';

/** Longest side of the pictures asked for. */
const SIZE = 192;

/**
 * A small picture of a series: its middle image. `loader` is that of the
 * screen, which keeps few requests open at once.
 */
export default function Thumbnail({ loader, collection, series, className = 'h-16 w-16' }) {
  const canvasRef = useRef(null);
  const hasPicture = isUsable(series);
  const request = hasPicture ? { collection, key: series.key, plane: 'axial', index: Math.floor(series.sliceCount / 2), maxSize: SIZE } : null;
  const answer = useOnePicture(loader, `thumbnail ${series.key}`, request);
  const bitmap = answer?.bitmap;

  useEffect(() => {
    if (!bitmap) return;
    const geometry = readingGeometry(answer.geometry, patientAxes(series.orientation));
    const canvas = canvasRef.current;
    canvas.width = geometry.width;
    canvas.height = geometry.height;
    const context = canvas.getContext('2d');
    context.setTransform(...drawMatrix(geometry));
    context.drawImage(bitmap, 0, 0);
  }, [bitmap, answer, series.orientation]);

  return (
    <span className={`grid shrink-0 place-items-center overflow-hidden rounded-sm border border-line bg-black ${className}`}>
      {bitmap
        ? <span aria-hidden="true" className="contents"><canvas ref={canvasRef} className="max-h-full max-w-full object-contain" /></span>
        : <ImageOff aria-hidden="true" className={`h-5 w-5 text-ink-faint ${hasPicture && !answer ? 'animate-pulse motion-reduce:animate-none' : ''}`} />}
    </span>
  );
}
