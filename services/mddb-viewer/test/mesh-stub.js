// Stands in for the 3D renderer, which needs WebGL.
import { vi } from 'vitest';

/** What useMeshRenderer hands out here: a renderer that only remembers. */
export const renderer = {
  watcher: null,
  setModels: vi.fn(), orbit: vi.fn(), zoom: vi.fn(), pan: vi.fn(), look: vi.fn(), magnify: vi.fn(), resetView: vi.fn(),
  watch: vi.fn((watcher) => {
    renderer.watcher = watcher;
    watcher?.(renderer.view);
  }),
  view: { camera: { yaw: 0.4, pitch: 0.3, distance: 1, target: [0, 0, 0] }, magnification: 1.5, metresPerPixel: 0.0005, project: ([x, , z]) => ({ x: 200 + x * 1000, y: 200 - z * 1000 }) },
};
/** The module for vi.mock('@panel/lib/use-mesh-renderer'). `gpu.status` is what it reports. */
export const gpu = { status: 'ready' };
export const meshRendererModule = () => ({
  useMeshRenderer: () => ({ canvasRef: { current: null }, renderer: gpu.status === 'unavailable' ? null : renderer, status: gpu.status }),
});

