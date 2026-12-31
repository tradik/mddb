import { useEffect, useMemo, useState } from 'react';
import { Box, LoaderCircle, Pause, Play, RotateCcw, Spline, SquareDashed } from 'lucide-react';
import { MAX_SURFACES } from '@panel/lib/mesh-gpu';
import { useMeshRenderer } from '@panel/lib/use-mesh-renderer';
import { areasOn } from '../lib/areas';
import { isFocus } from '../lib/dense-foci';
import { fociMesh } from '../lib/foci-mesh';
import { rgbOf } from '../lib/mask-picture';
import { button, icon } from '../ui/styles';
import SceneMarks from './SceneMarks';

/** Turning by itself, in radians per frame. */
const SPIN = 0.012;
const HALF = Math.PI / 2;
const SIDES = [['Front', 0, 0], ['Side', HALF, 0], ['From the feet', 0, -HALF]];
/** Several outlines lie inside each other and have to show through. */
const SEVERAL_OPACITY = 0.38;
const ONE_OPACITY = 0.6;
const share = (color) => rgbOf(color).map((part) => part / 255);
const MAGNIFY = { min: 1, max: 12 };

/** Turns the scene until it is switched off. */
function useSpin(renderer, isOn) {
  useEffect(() => {
    if (!isOn) return undefined;
    let frame;
    const turn = () => {
      renderer.orbit(-SPIN, 0);
      frame = requestAnimationFrame(turn);
    };
    frame = requestAnimationFrame(turn);
    return () => cancelAnimationFrame(frame);
  }, [renderer, isOn]);
}

/** The outlines of all chosen dates in one space, with the cut and the marked areas. */
export default function TimeScene({ station, isWaiting }) {
  const { overTime } = station;
  const { shown, regions, hasCut, change, label, opacity3d } = overTime;
  const { canvasRef, renderer, status } = useMeshRenderer();
  const [camera, setCamera] = useState(null);
  const [isTurning, setTurning] = useState(false);
  const [hasSurfaces, setSurfaces] = useState(true);
  useSpin(renderer, isTurning && Boolean(renderer));

  const drawn = useMemo(() => {
    const list = shown.filter(({ key }) => regions[key]?.mesh);
    const opacity = opacity3d ?? (list.length > 1 ? SEVERAL_OPACITY : ONE_OPACITY);
    return list.map(({ key, color }) => ({ mesh: regions[key].mesh, color: share(color), opacity: hasSurfaces ? opacity : 0 }));
  }, [shown, regions, hasSurfaces, opacity3d]);
  const fociText = JSON.stringify(shown.filter(({ key }) => regions[key]?.toCommon).map((date) => ({
    color: date.color, foci: areasOn(station, date).filter(({ area }) => isFocus(area)).map(({ area: { volumeMm3 }, point }) => ({ point, volumeMm3 })),
  })).filter(({ foci }) => foci.length > 0));
  const foci = useMemo(() => JSON.parse(fociText).map((date) => ({ mesh: fociMesh(date.foci), color: share(date.color), opacity: 1 })), [fociText]);
  useEffect(() => renderer?.setModels([...foci, ...drawn].slice(0, MAX_SURFACES), { background: [0, 0, 0] }), [renderer, drawn, foci]);
  useEffect(() => {
    renderer?.watch(setCamera);
    return () => renderer?.watch(null);
  }, [renderer]);

  const look = (yaw, pitch) => {
    setTurning(false);
    renderer.look(yaw, pitch);
  };
  return (
    <section aria-label={`${label} in 3D`} data-own-keys className="flex min-h-96 min-w-0 flex-col bg-black lg:min-h-0">
      <div className="relative min-h-0 flex-1">
        <h3 className="on-image absolute left-2 top-1.5 flex items-center gap-1.5 text-sm font-semibold"><Box {...icon} /> All dates in 3D</h3>
        <canvas ref={canvasRef} role="img" tabIndex={0} onPointerDown={() => setTurning(false)}
          aria-label={`Outlines of the ${label.toLowerCase()} on ${shown.filter(({ mask }) => mask).map(({ date }) => date).join(', ') || 'no date'}`}
          className="absolute inset-0 h-full w-full cursor-grab touch-none focus-visible:outline-2 focus-visible:-outline-offset-3 focus-visible:outline-mark active:cursor-grabbing" />
        {camera && drawn.length > 0 && <SceneMarks station={station} view={camera} />}
        {isWaiting && <p role="status" className="on-image absolute inset-x-0 top-1/2 flex items-center justify-center gap-2 text-sm text-ink-soft"><LoaderCircle className="h-4 w-4 animate-spin motion-reduce:animate-none" aria-hidden="true" /> Building the outlines…</p>}
        {!isWaiting && status !== 'unavailable' && !shown.some(({ key }) => regions[key]?.mesh) && <p className="absolute inset-x-4 top-1/2 text-center text-sm text-ink-soft">Extracted organs appear here in 3D. None of these dates has an outline of this place.</p>}
        {status === 'unavailable' && <p role="status" className="absolute inset-x-4 top-1/2 text-center text-sm text-warn">This browser cannot show the 3D view, because WebGL 2 is not available.</p>}
      </div>
      {renderer && (
        <div className="flex flex-wrap items-center gap-1.5 border-t border-line bg-panel px-3 py-2">
          <button type="button" aria-pressed={isTurning} className={button} onClick={() => setTurning(!isTurning)}>{isTurning ? <Pause {...icon} /> : <Play {...icon} />} Rotate</button>
          {SIDES.map(([name, yaw, pitch]) => <button key={name} type="button" className={button} onClick={() => look(yaw, pitch)}>{name}</button>)}
          <button type="button" className={button} onClick={() => {
            setTurning(false);
            renderer.resetView();
          }}><RotateCcw {...icon} /> Reset</button>
          <button type="button" aria-pressed={hasSurfaces} className={button} onClick={() => setSurfaces(!hasSurfaces)}><Spline {...icon} /> Surfaces</button>
          <button type="button" aria-pressed={hasCut} className={button} onClick={() => change({ hasCut: !hasCut })}><SquareDashed {...icon} /> Cut</button>
          <label className="flex items-center gap-2 text-sm text-ink-soft">Opacity
            <input type="range" min={0.05} max={1} step={0.05} disabled={!hasSurfaces} value={drawn[0]?.opacity || SEVERAL_OPACITY} onChange={(e) => change({ opacity3d: Number(e.target.value) })} className="w-24" />
          </label>
          <label className="flex min-w-40 flex-1 items-center gap-2 text-sm text-ink-soft">Scale
            <input type="range" {...MAGNIFY} step={0.1} value={Math.max(MAGNIFY.min, Math.min(MAGNIFY.max, camera?.magnification ?? 1))} onChange={(e) => renderer.magnify(Number(e.target.value))} className="min-w-0 flex-1" />
          </label>
        </div>
      )}
    </section>
  );
}
