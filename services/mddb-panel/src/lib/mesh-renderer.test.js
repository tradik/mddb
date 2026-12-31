// The renderer against a WebGL2 context that only records: what is drawn, in
// which order, what is uploaded, and that a lost context comes back.
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { createMeshRenderer } from './mesh-renderer';
import { fakeWebGl2, stubAnimationFrames, stubResizeObserver } from '../../test/fake-webgl2';

/** A triangle facing the camera, at depth `y`. */
const meshAt = (y) => ({
  positions: new Float32Array([0, y, 0, 1, y, 0, 0, y, 1]),
  indices: new Uint32Array([0, 1, 2]),
  bounds: { min: [0, y, 0], max: [1, y, 1] },
});
const model = (mesh, opacity = 1, color = [1, 0, 0]) => ({ mesh, opacity, color });

let frames;
let observers;
let gl;
let canvas;
let onStatus;
let renderer;

function fakeCanvas(context) {
  return Object.assign(new EventTarget(), { width: 0, height: 0, clientWidth: 600, clientHeight: 400, getContext: vi.fn(() => context) });
}

beforeEach(() => {
  frames = stubAnimationFrames();
  observers = stubResizeObserver();
  gl = fakeWebGl2();
  canvas = fakeCanvas(gl);
  onStatus = vi.fn();
  renderer = createMeshRenderer(canvas, onStatus);
});

/** Shows `models` and draws the frame. */
function show(models, options) {
  renderer.setModels(models, options);
  frames.flush();
  return gl.lastFrame();
}
/** The camera matrix after `act`. */
function cameraAfter(act) {
  act();
  frames.flush();
  return [...gl.lastFrame().camera];
}

test('there is no renderer without WebGL2 or with a driver that refuses the shaders', () => {
  expect(createMeshRenderer(fakeCanvas(null), onStatus)).toBeNull();
  expect(createMeshRenderer(fakeCanvas(fakeWebGl2({ links: false })), onStatus)).toBeNull();
});

describe('drawing', () => {
  test('nothing to show clears the canvas with the background', () => {
    expect(show([], { background: [0.1, 0.2, 0.3] }).draws).toEqual([]);
    expect(gl.callsOf('clearColor').at(-1)).toEqual([0.1, 0.2, 0.3, 1]);
    show([]);
    expect(gl.callsOf('clearColor').at(-1)).toEqual([0, 0, 0, 1]);
  });

  test('opaque models are drawn one by one without blending', () => {
    const frame = show([model(meshAt(0)), model(meshAt(1), 1, [0, 1, 0])]);
    expect(frame.draws).toMatchObject([{ blended: false, count: 3, offset: 0 }, { blended: false, count: 3, offset: 12 }]);
    expect(frame.colors).toEqual([1, 0, 0, 1, 0, 1, 0, 1]);
    expect(gl.callsOf('viewport').at(-1)).toEqual([0, 0, 640, 384]);
  });

  test('translucent triangles follow the opaque ones, the farthest first, without writing depth', () => {
    const near = model(meshAt(0), 0.5);
    const far = model(meshAt(2), 0.5);
    const { draws } = show([near, model(meshAt(1)), far]);
    expect(draws).toMatchObject([{ blended: false, count: 3, offset: 12 }, { blended: true, count: 6, offset: 0 }]);
    expect([...draws[1].indices]).toEqual([6, 7, 8, 0, 1, 2]);
    expect(gl.callsOf('depthMask')).toEqual([[false], [true]]);
  });

  test('the order turns with the camera, and is kept while only the distance changes', () => {
    show([model(meshAt(0), 0.5), model(meshAt(2), 0.5)]);
    const uploads = () => gl.callsOf('bufferData').length;
    const before = uploads();
    renderer.zoom(0.9);
    frames.flush();
    expect(uploads()).toBe(before);
    renderer.orbit(Math.PI, 0); // from behind
    frames.flush();
    expect(uploads()).toBe(before + 1);
    expect([...gl.lastFrame().draws[0].indices]).toEqual([0, 1, 2, 3, 4, 5]);
  });

  test('a new opacity or colour does not upload the geometry again', () => {
    const mesh = meshAt(0);
    show([model(mesh)]);
    const statics = () => gl.callsOf('bufferData').filter(([, , usage]) => usage === 'STATIC_DRAW').length;
    const before = statics();
    expect(show([model(mesh, 0.3, [0, 0, 1])]).colors).toEqual([0, 0, 1, 0.3]);
    expect(statics()).toBe(before);
    show([model(meshAt(0))]);
    expect(statics()).toBe(before + 4);
  });

  test('"centred" moves every model to a common centre', () => {
    const models = [model(meshAt(0)), model(meshAt(4))];
    expect(show(models).offsets).toEqual([0, 0, 0, 0, 0, 0]);
    expect(show(models, { centred: true }).offsets.map((v) => v + 0)).toEqual([-0.5, 0, -0.5, -0.5, -4, -0.5]);
  });

  test('more models than colours are refused', () => {
    expect(() => renderer.setModels(Array.from({ length: 13 }, () => model(meshAt(0))))).toThrow('at most 12 models');
  });

  test('several changes make one frame', () => {
    renderer.setModels([model(meshAt(0))]);
    renderer.orbit(0.1, 0.1);
    renderer.pan(0.1, 0.1);
    expect(frames.size).toBe(1);
  });
});

describe('camera', () => {
  test('zoom, pan and turn change it, and reset brings it back', () => {
    const home = cameraAfter(() => renderer.setModels([model(meshAt(0))]));
    for (const act of [() => renderer.zoom(0.5), () => renderer.pan(0.1, 0), () => renderer.orbit(0.3, 0)]) {
      expect(cameraAfter(act)).not.toEqual(home);
      expect(cameraAfter(() => renderer.resetView())).toEqual(home);
    }
  });

  test('zoom and reset without a model do nothing harmful', () => {
    renderer.zoom(0.5);
    expect(frames.size).toBe(0);
    renderer.resetView();
    frames.flush();
    expect(gl.lastFrame().draws).toEqual([]);
  });

  test('the user\'s view survives another date at the same place, and not one placed elsewhere', () => {
    show([model(meshAt(0))]);
    const zoomed = cameraAfter(() => renderer.zoom(0.5));
    const samePlace = cameraAfter(() => renderer.setModels([model(meshAt(0))]));
    expect(samePlace).toEqual(zoomed);
    const elsewhere = cameraAfter(() => renderer.setModels([model(meshAt(50))]));
    renderer.resetView();
    frames.flush();
    expect(elsewhere).toEqual([...gl.lastFrame().camera]);
  });
});

describe('size', () => {
  test('follows the element in device pixels, up to twice its size', () => {
    vi.stubGlobal('devicePixelRatio', 1.5);
    show([model(meshAt(0))]);
    expect([canvas.width, canvas.height]).toEqual([900, 600]);
    vi.stubGlobal('devicePixelRatio', 4);
    observers[0].trigger();
    frames.flush();
    expect([canvas.width, canvas.height]).toEqual([1200, 800]);
  });

  test('a hidden canvas is one pixel', () => {
    canvas.clientWidth = 0;
    canvas.clientHeight = 0;
    vi.stubGlobal('devicePixelRatio', undefined);
    show([model(meshAt(0))]);
    expect([canvas.width, canvas.height]).toEqual([1, 1]);
  });
});

describe('context loss', () => {
  const lose = () => {
    const event = new Event('webglcontextlost', { cancelable: true });
    canvas.dispatchEvent(event);
    return event;
  };

  test('stops drawing, and draws the same models after the context is back', () => {
    const mesh = meshAt(0);
    show([model(mesh, 0.5)]);
    renderer.orbit(0.1, 0);
    expect(lose().defaultPrevented).toBe(true);
    expect(onStatus).toHaveBeenLastCalledWith('lost');
    expect(frames.size).toBe(0);
    renderer.orbit(0.1, 0);
    renderer.setModels([model(mesh, 0.5), model(meshAt(1), 0.5)]);
    expect(frames.size).toBe(0);

    gl.calls.length = 0;
    canvas.dispatchEvent(new Event('webglcontextrestored'));
    expect(onStatus).toHaveBeenLastCalledWith('ready');
    frames.flush();
    expect(gl.lastFrame().draws).toMatchObject([{ blended: true, count: 6 }]);
  });

  test('a context that comes back unusable is reported', () => {
    lose();
    gl.getProgramParameter.mockReturnValue(false);
    canvas.dispatchEvent(new Event('webglcontextrestored'));
    expect(onStatus).toHaveBeenLastCalledWith('unavailable');
    renderer.dispose(); // with nothing left to free
  });
});

test('dispose frees every object and stops listening', () => {
  renderer.setModels([model(meshAt(0))]);
  renderer.dispose();
  expect(gl.alive.size).toBe(0);
  expect(frames.size).toBe(0);
  expect(observers[0].disconnect).toHaveBeenCalled();
  canvas.dispatchEvent(new Event('webglcontextlost'));
  expect(onStatus).not.toHaveBeenCalled();
  renderer.resetView();
  expect(frames.size).toBe(0);
});

describe('marks over the canvas', () => {
  test('a watcher follows the camera until it leaves', () => {
    const watcher = vi.fn();
    renderer.watch(watcher);
    show([]);
    expect(watcher).not.toHaveBeenCalled();
    show([model(meshAt(0))]);
    expect(watcher.mock.calls.at(-1)[0].magnification).toBeCloseTo(1);
    const fitted = cameraAfter(() => renderer.look(1, 0.2));
    expect(watcher.mock.calls.at(-1)[0].camera).toMatchObject({ yaw: 1, pitch: 0.2 });
    expect(cameraAfter(() => renderer.magnify(3))).not.toEqual(fitted);
    expect(watcher.mock.calls.at(-1)[0].magnification).toBeCloseTo(3);
    const count = watcher.mock.calls.length;
    renderer.watch(null);
    frames.flush();
    expect(watcher).toHaveBeenCalledTimes(count);
  });

  test('there is nothing to magnify in an empty scene', () => {
    renderer.magnify(2);
    expect(frames.size).toBe(0);
  });
});
