// A WebGL2RenderingContext that draws nothing: it records every call and
// keeps count of the objects that are alive, so a suite can check what was
// drawn and that everything was freed. Object kinds: Shader, Program,
// Buffer, VertexArray.
import { vi } from 'vitest';

const CONSTANTS = [
  'ARRAY_BUFFER', 'ELEMENT_ARRAY_BUFFER', 'STATIC_DRAW', 'DYNAMIC_DRAW', 'FLOAT', 'UNSIGNED_BYTE', 'UNSIGNED_INT',
  'TRIANGLES', 'BLEND', 'DEPTH_TEST', 'ONE', 'ONE_MINUS_SRC_ALPHA', 'VERTEX_SHADER', 'FRAGMENT_SHADER',
  'COMPILE_STATUS', 'LINK_STATUS',
];
const PLAIN_CALLS = [
  'shaderSource', 'compileShader', 'attachShader', 'linkProgram', 'useProgram', 'bindVertexArray', 'vertexAttribPointer',
  'vertexAttribIPointer', 'enableVertexAttribArray', 'enable', 'disable', 'blendFunc', 'depthMask', 'viewport',
  'clearColor', 'clear', 'uniformMatrix4fv', 'uniform3fv', 'uniform4fv',
];

/** `compiles` and `links` say what the driver answers. */
export function fakeWebGl2({ compiles = () => true, links = true } = {}) {
  const alive = new Set();
  const calls = [];
  const bound = {};
  const gl = { alive, calls, drawingBufferWidth: 640, drawingBufferHeight: 384, COLOR_BUFFER_BIT: 1, DEPTH_BUFFER_BIT: 2 };
  CONSTANTS.forEach((name) => { gl[name] = name; });
  const record = (name, act) => { gl[name] = vi.fn((...args) => { calls.push([name, ...args]); return act?.(...args); }); };
  PLAIN_CALLS.forEach((name) => record(name));
  for (const kind of ['Shader', 'Program', 'Buffer', 'VertexArray']) {
    record(`create${kind}`, (type) => {
      const object = { kind, type };
      alive.add(object);
      return object;
    });
    record(`delete${kind}`, (object) => { alive.delete(object); });
  }
  record('bindBuffer', (target, buffer) => { bound[target] = buffer; });
  record('bufferData', (target, data) => { bound[target].data = data.slice(); });
  record('drawElements');
  record('getUniformLocation', (_program, name) => name);
  record('getShaderParameter', (shader) => compiles(shader.type));
  record('getShaderInfoLog', () => 'shader log');
  record('getProgramParameter', () => links);
  record('getProgramInfoLog', () => 'link log');
  /** Arguments of all calls of `name`, oldest first. */
  gl.callsOf = (name) => calls.filter(([called]) => called === name).map(([, ...args]) => args);
  /** What the last drawn frame did: draws as `{ blended, count, offset, indices }`. */
  gl.lastFrame = () => {
    const frame = calls.slice(calls.findLastIndex(([name]) => name === 'clear'));
    let blended = false;
    let indices;
    const draws = [];
    for (const [name, a, b, , d] of frame) {
      if (a === 'BLEND') blended = name === 'enable';
      if (name === 'bindBuffer' && a === 'ELEMENT_ARRAY_BUFFER') indices = b.data;
      if (name === 'drawElements') draws.push({ blended, count: b, offset: d, indices });
    }
    const uniform = (called, location) => frame.find(([name, at]) => name === called && at === location)?.at(-1);
    return { draws, colors: uniform('uniform4fv', 'colors'), offsets: uniform('uniform3fv', 'offsets'), camera: uniform('uniformMatrix4fv', 'camera') };
  };
  return gl;
}

/** Collects animation frames; `flush()` runs those that wait. */
export function stubAnimationFrames() {
  const waiting = new Map();
  let id = 0;
  vi.stubGlobal('requestAnimationFrame', (run) => { waiting.set(++id, run); return id; });
  vi.stubGlobal('cancelAnimationFrame', (at) => waiting.delete(at));
  return {
    get size() { return waiting.size; },
    flush() {
      const runs = [...waiting.values()];
      waiting.clear();
      runs.forEach((run) => run());
    },
  };
}

/** A ResizeObserver whose instances are listed in the returned array; `trigger()` reports a change. */
export function stubResizeObserver() {
  const observers = [];
  vi.stubGlobal('ResizeObserver', class {
    constructor(run) { this.trigger = run; this.observe = vi.fn(); this.disconnect = vi.fn(); observers.push(this); }
  });
  return observers;
}
