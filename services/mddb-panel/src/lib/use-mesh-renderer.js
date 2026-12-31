/** Runs the 3D renderer on a canvas for as long as the component is mounted. */
import { useEffect, useRef, useState } from 'react';
import { attachMeshControls } from './mesh-controls';
import { createMeshRenderer } from './mesh-renderer';

/**
 * @returns {{ canvasRef: { current: HTMLCanvasElement | null },
 *   renderer: object | null, status: 'ready' | 'lost' | 'unavailable' }}
 *   `status` is "lost" while the browser has taken the graphics context away
 *   and "unavailable" where WebGL2 does not work.
 */
export function useMeshRenderer() {
  const canvasRef = useRef(null);
  const [renderer, setRenderer] = useState(null);
  const [status, setStatus] = useState('ready');

  useEffect(() => {
    const canvas = canvasRef.current;
    const view = createMeshRenderer(canvas, setStatus);
    if (!view) {
      setStatus('unavailable');
      return undefined;
    }
    const detach = attachMeshControls(canvas, view);
    setRenderer(view);
    return () => {
      detach();
      view.dispose();
    };
  }, []);

  return { canvasRef, renderer, status };
}
