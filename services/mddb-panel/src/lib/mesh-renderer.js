/**
 * The renderer of the 3D view: draws up to MAX_SURFACES surfaces into a
 * canvas with WebGL2 and holds the camera. It draws only when something
 * changed; nothing turns or moves by itself.
 */
import { createMeshGpu, MAX_SURFACES } from './mesh-gpu';
import { createTriangleSorter, mergeMeshes } from './mesh-scene';
import {
  boundingSphere, cameraAxes, cameraMatrix, centreOf, fitCamera, looksPast, orbitCamera, panCamera, pictureOf, turnedCamera, zoomCamera,
} from './mesh-math';

/** From the front, slightly from above. */
const HOME = { target: [0, 0, 0], distance: 1, yaw: 0, pitch: 0.2 };
/** More device pixels than this cost time and show nothing. */
const MAX_PIXEL_RATIO = 2;

class MeshRenderer {
  #canvas;
  #gl;
  #onStatus;
  #gpu = null;
  #models = [];
  #centred = false;
  #background = [0, 0, 0];
  #scene = mergeMeshes([]);
  #sortTriangles = null;
  #sortedFor = null; // the direction the translucent triangles are sorted for
  #offsets = [];
  #sphere = null;
  #camera = HOME;
  #touched = false; // the user chose the distance or the target
  #frame = 0;
  #watcher = null;
  #observer;

  constructor(canvas, gl, onStatus) {
    this.#canvas = canvas;
    this.#gl = gl;
    this.#onStatus = onStatus;
    this.#gpu = createMeshGpu(gl);
    canvas.addEventListener('webglcontextlost', this.#lost);
    canvas.addEventListener('webglcontextrestored', this.#restored);
    this.#observer = new ResizeObserver(() => this.#requestDraw());
    this.#observer.observe(canvas);
  }

  /**
   * Says what is on screen; a surface that is not listed is not drawn.
   *
   * @param {{ mesh: object, color: number[], opacity: number }[]} models at
   *   most MAX_SURFACES; `mesh` as parseGlb returns it (normals optional),
   *   `color` as [r, g, b], 0 to 1.
   * @param {{ centred?: boolean, background?: number[] }} [options] `centred`
   *   moves every surface to a common centre, for display only.
   */
  setModels(models, { centred = false, background = [0, 0, 0] } = {}) {
    if (models.length > MAX_SURFACES) throw new Error(`The 3D view shows at most ${MAX_SURFACES} models at once.`);
    const sameMeshes = models.length === this.#models.length && models.every(({ mesh }, i) => mesh === this.#models[i].mesh);
    const moved = !sameMeshes || centred !== this.#centred;
    this.#models = models;
    this.#centred = centred;
    this.#background = background;
    this.#sortedFor = null;
    if (!sameMeshes) {
      this.#scene = mergeMeshes(models.map(({ mesh }) => mesh));
      this.#sortTriangles = createTriangleSorter(this.#scene);
      this.#gpu?.upload(this.#scene);
    }
    if (moved) this.#place();
    this.#requestDraw();
  }

  /** Turns the scene, in radians; see orbitCamera. */
  orbit(right, down) {
    this.#camera = orbitCamera(this.#camera, right, down);
    this.#requestDraw();
  }

  /** Looks from another direction, in radians; the distance stays. */
  look(yaw, pitch) {
    this.#camera = turnedCamera(this.#camera, yaw, pitch);
    this.#requestDraw();
  }

  /** Shows the scene `times` as large as when it is fitted. */
  magnify(times) {
    if (!this.#sphere) return;
    this.#camera = { ...this.#camera, distance: this.#fitDistance() / times };
    this.#touched = true;
    this.#requestDraw();
  }

  /**
   * Calls `watcher` after every drawing, for marks laid over the canvas, with
   * `{ camera, magnification, project, metresPerPixel }`; see pictureOf. Null
   * ends it.
   */
  watch(watcher) {
    this.#watcher = watcher;
    this.#requestDraw();
  }

  /** Multiplies the camera's distance; below 1 moves closer. */
  zoom(factor) {
    if (!this.#sphere) return;
    this.#camera = zoomCamera(this.#camera, factor, this.#sphere);
    this.#touched = true;
    this.#requestDraw();
  }

  /** Moves the scene by fractions of the view's height. */
  pan(right, down) {
    this.#camera = panCamera(this.#camera, right, down);
    this.#touched = true;
    this.#requestDraw();
  }

  /** Back to the first direction, with every surface on screen. */
  resetView() {
    this.#camera = HOME;
    this.#touched = false;
    this.#fit();
    this.#requestDraw();
  }

  /** Stops drawing and frees every GL object. */
  dispose() {
    cancelAnimationFrame(this.#frame);
    this.#observer.disconnect();
    this.#canvas.removeEventListener('webglcontextlost', this.#lost);
    this.#canvas.removeEventListener('webglcontextrestored', this.#restored);
    this.#gpu?.dispose();
    this.#gpu = null;
  }

  /** Works out where the surfaces are, and keeps the user's view while it still shows them. */
  #place() {
    const boxes = this.#models.map(({ mesh }) => mesh.bounds);
    this.#offsets = boxes.map((box) => (this.#centred ? centreOf(box).map((value) => -value) : [0, 0, 0]));
    this.#sphere = boundingSphere(boxes, this.#offsets);
    if (this.#sphere && this.#touched && looksPast(this.#camera, this.#sphere)) this.#touched = false;
    this.#fit();
  }

  #fit() {
    if (this.#sphere && !this.#touched) this.#camera = fitCamera(this.#camera, this.#sphere, this.#aspect());
  }

  #fitDistance() {
    return fitCamera(this.#camera, this.#sphere, this.#aspect()).distance;
  }

  #aspect() {
    const { clientWidth, clientHeight } = this.#canvas;
    return clientWidth && clientHeight ? clientWidth / clientHeight : 1;
  }

  #requestDraw() {
    if (this.#frame || !this.#gpu) return;
    this.#frame = requestAnimationFrame(() => {
      this.#frame = 0;
      this.#draw();
    });
  }

  /** Gives the canvas the size it has on screen, in device pixels. */
  #resize() {
    const ratio = Math.min(globalThis.devicePixelRatio || 1, MAX_PIXEL_RATIO);
    const width = Math.max(1, Math.round(this.#canvas.clientWidth * ratio));
    const height = Math.max(1, Math.round(this.#canvas.clientHeight * ratio));
    if (this.#canvas.width === width && this.#canvas.height === height) return;
    this.#canvas.width = width;
    this.#canvas.height = height;
    this.#fit();
  }

  #sort(forward) {
    if (this.#sortedFor && forward.every((value, axis) => value === this.#sortedFor[axis])) return;
    const translucent = this.#scene.parts.filter(({ slot }) => this.#models[slot].opacity < 1);
    this.#gpu.sort(translucent.length ? this.#sortTriangles(translucent, this.#offsets, forward) : new Uint32Array(0));
    this.#sortedFor = forward;
  }

  #draw() {
    this.#resize();
    const { forward } = cameraAxes(this.#camera);
    if (this.#sphere) this.#sort(forward);
    this.#gpu.draw({
      width: this.#gl.drawingBufferWidth,
      height: this.#gl.drawingBufferHeight,
      background: this.#background,
      camera: this.#sphere && cameraMatrix(this.#camera, this.#sphere, this.#aspect()),
      forward,
      offsets: this.#offsets,
      colors: this.#models.map(({ color, opacity }) => [...color, opacity]),
      opaque: this.#scene.parts.filter(({ slot }) => this.#models[slot].opacity >= 1),
    });
    if (!this.#watcher || !this.#sphere) return;
    const { clientWidth, clientHeight } = this.#canvas;
    this.#watcher({ camera: this.#camera, magnification: this.#fitDistance() / this.#camera.distance, ...pictureOf(this.#camera, clientWidth, clientHeight) });
  }

  #lost = (event) => {
    event.preventDefault(); // without this the browser never restores the context
    cancelAnimationFrame(this.#frame);
    this.#frame = 0;
    this.#gpu = null; // its objects are gone with the context
    this.#onStatus('lost');
  };

  #restored = () => {
    try {
      this.#gpu = createMeshGpu(this.#gl);
    } catch {
      this.#onStatus('unavailable');
      return;
    }
    this.#gpu.upload(this.#scene);
    this.#sortedFor = null;
    this.#requestDraw();
    this.#onStatus('ready');
  };
}

/**
 * Starts a renderer on `canvas`, or returns null where WebGL2 does not work.
 *
 * @param {HTMLCanvasElement} canvas
 * @param {(status: 'ready' | 'lost' | 'unavailable') => void} onStatus told
 *   when the context is lost, comes back, or cannot be used after all.
 */
export function createMeshRenderer(canvas, onStatus) {
  const gl = canvas.getContext('webgl2', { alpha: false, antialias: true });
  if (!gl) return null;
  try {
    return new MeshRenderer(canvas, gl, onStatus);
  } catch {
    return null;
  }
}
