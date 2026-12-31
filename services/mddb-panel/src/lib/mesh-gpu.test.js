// The GL objects of the 3D view: refused shaders leave nothing behind.
import { describe, test, expect } from 'vitest';
import { createMeshGpu } from './mesh-gpu';
import { fakeWebGl2 } from '../../test/fake-webgl2';

describe('createMeshGpu', () => {
  test.each([
    ['a vertex shader', { compiles: (type) => type !== 'VERTEX_SHADER' }, 'does not compile: shader log'],
    ['a program', { links: false }, 'does not link: link log'],
  ])('reports %s the driver refuses and frees it', (_name, driver, message) => {
    const gl = fakeWebGl2(driver);
    expect(() => createMeshGpu(gl)).toThrow(message);
    expect(gl.alive.size).toBe(0);
  });

  test('keeps no shader objects, and dispose frees the rest', () => {
    const gl = fakeWebGl2();
    const gpu = createMeshGpu(gl);
    expect([...gl.alive].map(({ kind }) => kind).sort()).toEqual([...Array(5).fill('Buffer'), 'Program', 'VertexArray']);
    gpu.dispose();
    expect(gl.alive.size).toBe(0);
  });
});
