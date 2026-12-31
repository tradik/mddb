import { useEffect, useRef } from 'react';
import { pictureAlt } from '../lib/dicom-format';
import { PLANES, colorOfAxis, pixelOf } from '../lib/plane-geometry';
import { pictureBox } from '../lib/plane-view';
import { drawMatrix, edgeLetters } from '../lib/reading-layout';

/** A shape drawn dark and, on top, thinner in its colour: visible on any picture. */
function TwoTone({ d, color }) {
  return (
    <>
      <path d={d} fill="none" stroke="black" strokeWidth="4" strokeOpacity="0.6" vectorEffect="non-scaling-stroke" />
      <path d={d} fill="none" stroke={color} strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
    </>
  );
}

/** Two lines that stop short of the voxel, each in the colour of the plane it stands for. */
function Crosshair({ at: { x, y }, geometry: { width, height, across, down }, gap }) {
  return (
    <>
      <TwoTone color={colorOfAxis(across.axis)} d={`M${x} 0V${Math.max(0, y - gap)}M${x} ${Math.min(height, y + gap)}V${height}`} />
      <TwoTone color={colorOfAxis(down.axis)} d={`M0 ${y}H${Math.max(0, x - gap)}M${Math.min(width, x + gap)} ${y}H${width}`} />
    </>
  );
}

/** A ring around a point of a region, with its number beside it. */
function Seed({ at: { x, y }, number, size }) {
  const r = size / 2;
  return (
    <>
      <TwoTone color="white" d={`M${x - r} ${y}a${r} ${r} 0 1 0 ${size} 0a${r} ${r} 0 1 0 ${-size} 0`} />
      <text x={x + size} y={y - r} fontSize={size * 1.4} paintOrder="stroke" strokeWidth={size / 4} className="fill-white stroke-black font-bold">{number}</text>
    </>
  );
}

const EDGES = {
  left: 'left-1 top-1/2 -translate-y-1/2', right: 'right-1 top-1/2 -translate-y-1/2', top: 'left-1/2 top-1 -translate-x-1/2', bottom: 'bottom-1 left-1/2 -translate-x-1/2',
};

/**
 * Draws one picture of a series in its true proportions, with the crosshair,
 * the points of a region that lie on it and the sides of the patient.
 * `picture` is an answer of the slice loader, `geometry` how it is displayed
 * (readingGeometry), `axes` those of the patient and `area` the pane's size.
 */
export default function ImagingPicture({ plane, picture: { bitmap, info }, geometry, axes, count, area, view, voxel, points }) {
  const canvasRef = useRef(null);
  const { width, height } = geometry;
  const box = pictureBox(area, geometry, view);
  const mark = Math.max(width, height) / 40 / view.zoom;
  const letters = edgeLetters(geometry, axes);

  const matrix = drawMatrix(geometry).join(' ');

  useEffect(() => {
    const canvas = canvasRef.current;
    canvas.width = width;
    canvas.height = height;
    const context = canvas.getContext('2d');
    context.setTransform(...matrix.split(' ').map(Number));
    context.drawImage(bitmap, 0, 0);
  }, [bitmap, width, height, matrix]);

  return (
    <>
      <canvas ref={canvasRef} role="img" aria-label={pictureAlt(PLANES[plane].label, info, count)} className="absolute max-w-none" style={box} />
      <svg viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="none" className="pointer-events-none absolute max-w-none" style={box} aria-hidden="true">
        <Crosshair at={pixelOf(voxel, geometry)} geometry={geometry} gap={mark} />
        {points.map((point, i) => point[PLANES[plane].axis] === info.index && (
          <Seed key={`${point.slice} ${point.row} ${point.column}`} at={pixelOf(point, geometry)} number={i + 1} size={mark} />
        ))}
      </svg>
      {letters && Object.entries(letters).map(([edge, letter]) => (
        <span key={edge} aria-hidden="true" className={`pointer-events-none absolute text-sm font-bold text-white [text-shadow:0_0_3px_black,0_0_3px_black] ${EDGES[edge]}`}>{letter}</span>
      ))}
    </>
  );
}
