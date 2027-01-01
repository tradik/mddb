import { appendixMarks, enthesesMarks } from '../lib/appendix-tendon-marks';
import { bowelMarks } from '../lib/bowel-marks';
import { voxelIn } from '../lib/image-place';
import { spineMarks } from '../lib/spine-marks';
import { systemOf } from '../lib/systems';
import { vesselMarks } from '../lib/vessel-marks';
import { vesselsMarks } from '../lib/vessels-marks';
import { wallMarks } from '../lib/wall-marks';

/** A line over a picture: dark below, its colour on top, dashed where what it follows does not show. */
function Path({ d, color, isClear = true, width = 1.5 }) {
  return (
    <g fill="none" strokeDasharray={isClear ? undefined : '4 4'}>
      <path d={d} stroke="black" strokeOpacity="0.65" strokeWidth={width + 2} />
      <path d={d} stroke={color} strokeWidth={width} />
    </g>
  );
}

const lineOf = (points) => points.map(({ x, y }, at) => `${at ? 'L' : 'M'}${x} ${y}`).join('');

function Spine({ data, plane, index, placeOf }) {
  const { centreline, plates, labels } = spineMarks(data, plane, index);
  const { color } = systemOf('spine');
  return (
    <g data-system="spine">
      {centreline.length > 0 && <Path d={lineOf(centreline.map(placeOf))} color={color} width={1} />}
      {plates.map(({ id, from, to }) => <Path key={id} d={lineOf([from, to].map((voxel) => placeOf(voxel)))} color={color} />)}
      {labels.map(({ level, label, at, isMarked }) => {
        const { x, y } = placeOf(at);
        return <text key={level} x={x + 6} y={y + 4} fontSize="12" paintOrder="stroke" stroke="black" strokeWidth="3" fill={isMarked ? 'var(--color-warn)' : color} className="font-mono">{label}{isMarked && ' !'}</text>;
      })}
    </g>
  );
}

function Aorta({ data, volume, plane, index, placeOf }) {
  const { centreline, walls, outlines } = vesselMarks(data, volume, plane, index);
  const { color } = systemOf('aorta');
  const draw = (list, width, end = '') => list.map(({ id, points, isClear }) => <Path key={id} d={lineOf(points.map(placeOf)) + end} color={color} isClear={isClear} width={width} />);
  return <g data-system="aorta">{draw(centreline, 0.75)}{draw(walls, 1.5)}{draw(outlines, 1.5, 'Z')}</g>;
}

const Lines = ({ id, lines, color, placeOf }) => (
  <g data-system={id}>{lines.map((line) => <Path key={line.id} d={lineOf(line.points.map(placeOf))} color={line.color ?? color} isClear={line.isClear} />)}</g>
);
const ALONE = { wall: wallMarks, bowel: bowelMarks, vessels: vesselsMarks, appendix: appendixMarks, entheses: enthesesMarks };

/** What was measured in a series where an image goes through it: the spine and the aorta, and the abdominal wall, the bowel, the other vessels, the appendix or the attachments of tendons while it is on screen. */
export default function SystemMarks({ systems, series, volume, plane, index, box, geometry }) {
  const placeOf = voxelIn(box, geometry);
  const [spine, aorta] = ['spine', 'aorta'].map((id) => systems.dataOf(id, series));
  const alone = ALONE[systems.shown] && systems.dataOf(systems.shown, series);
  const shared = { volume, plane, index, placeOf };
  return (
    <svg className="pointer-events-none absolute inset-0 h-full w-full" aria-hidden="true">
      {spine && <Spine data={spine} {...shared} />}
      {aorta && <Aorta data={aorta} {...shared} />}
      {alone && <Lines id={systems.shown} lines={ALONE[systems.shown](alone, volume, plane, index)} color={systemOf(systems.shown).color} placeOf={placeOf} />}
    </svg>
  );
}
