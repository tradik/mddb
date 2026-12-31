// The surface file reader: files of the server's own writer, and every kind
// of broken or foreign file refused before an offset is used.
import { describe, test, expect } from 'vitest';
import { parseGlb } from './glb';
import { TETRAHEDRON, container, describeMesh, goBallGlb, goEmptyGlb, meshBytes, writeGlb } from '../../test/glb-fixture';

describe('files the server wrote', () => {
  test('a ball: vertices, normals, triangles, bounds and description', () => {
    const mesh = parseGlb(goBallGlb());
    expect(mesh.positions).toHaveLength(90);
    expect(mesh.indices).toHaveLength(168);
    expect(mesh.meta).toMatchObject({
      intervalMin: 0, intervalMax: 2000, studyDate: '2026-01-02', report: { triangles: 56, vertices: 30, open: false },
    });
    for (let axis = 0; axis < 3; axis++) {
      expect(mesh.bounds.min[axis]).toBeCloseTo(0.0013, 3);
      expect(mesh.bounds.max[axis]).toBeCloseTo(0.0027, 3);
    }
    for (let i = 0; i < 90; i += 3) expect(Math.hypot(...mesh.normals.subarray(i, i + 3))).toBeCloseTo(1, 5);
    // The normals point out of the ball, so nothing is swapped.
    for (let i = 0; i < 90; i += 3) {
      const outward = [0, 1, 2].reduce((sum, axis) => sum + (mesh.positions[i + axis] - 0.002) * mesh.normals[i + axis], 0);
      expect(outward).toBeGreaterThan(0);
    }
  });

  test('a surface without voxels', () => {
    expect(parseGlb(goEmptyGlb())).toMatchObject({ empty: true, meta: { intervalMin: 0, intervalMax: 2000 } });
  });
});

describe('the fixture writer has the same layout', () => {
  test('a tetrahedron comes back as written', () => {
    const mesh = parseGlb(writeGlb(TETRAHEDRON));
    expect([...mesh.indices]).toEqual(TETRAHEDRON.indices);
    expect([...mesh.normals]).toEqual(TETRAHEDRON.normals);
    expect(mesh.bounds.min).toEqual([0, 0, 0]);
    expect(mesh.bounds.max).toEqual([0.1, 0.2, 0.3].map(Math.fround));
    expect(mesh.meta).toEqual({ intervalMin: 300, intervalMax: 3071 });
  });

  test('a file without extras has an empty description', () => {
    expect(parseGlb(container(describeMesh(null, null)))).toEqual({ empty: true, meta: {} });
  });
});

/** The tetrahedron's file with its description changed by `change`. */
function changed(change, bin = meshBytes(TETRAHEDRON)) {
  const document = describeMesh(TETRAHEDRON);
  change(document);
  return container(document, bin);
}

/** The tetrahedron's file with one 32-bit word of the container changed. */
function withWord(at, value) {
  const buffer = writeGlb(TETRAHEDRON);
  new DataView(buffer).setUint32(at, value, true);
  return buffer;
}

const jsonLength = new DataView(writeGlb(TETRAHEDRON)).getUint32(12, true);

describe('refused files', () => {
  test.each([
    ['no binary data', '{"error":"no"}', 'not binary data'],
    ['nothing', undefined, 'not binary data'],
    ['an empty file', new ArrayBuffer(0), 'GLB header'],
    ['another format', withWord(0, 1), 'GLB header'],
    ['glTF 1', withWord(4, 1), 'version'],
    ['a wrong total size', withWord(8, 12), 'the header states 12 bytes'],
    ['a first chunk that is not JSON', withWord(16, 7), 'a chunk is missing'],
    ['a second chunk that is not BIN', withWord(24 + jsonLength, 7), 'a chunk is missing'],
    ['a chunk length beyond the file', withWord(12, 0xfffffffc), 'longer than the file'],
    ['a chunk length off the grid', withWord(12, 6), 'longer than the file'],
    ['a BIN chunk that ends early', withWord(20 + jsonLength, 8), 'after the last chunk'],
    ['text that is not JSON', container('{nonsense'), 'not JSON'],
    ['a JSON null', container('null'), 'glTF 2.0'],
    ['a JSON object without an asset', container({}), 'glTF 2.0'],
    ['two nodes', changed((d) => d.nodes.push({})), 'exactly one surface'],
    ['no scene', changed((d) => { delete d.scenes; }), 'exactly one surface'],
    ['no nodes', changed((d) => { delete d.nodes; }), 'exactly one surface'],
    ['data without a mesh', container(describeMesh(null), new Uint8Array(4)), 'data without a mesh'],
    ['a mesh the node does not name', changed((d) => { d.nodes = [null]; }, undefined), 'data without a mesh'],
    ['a mesh without data', container(describeMesh(TETRAHEDRON)), 'the mesh has no data'],
    ['a missing mesh list', changed((d) => { delete d.meshes; }), 'exactly one mesh'],
    ['a mesh without primitives', changed((d) => { d.meshes = [{}]; }), 'exactly one mesh'],
    ['two primitives', changed((d) => d.meshes[0].primitives.push({})), 'exactly one mesh'],
    ['the wrong mesh index', changed((d) => { d.nodes[0].mesh = 3; }), 'exactly one mesh'],
    ['lines instead of triangles', changed((d) => { d.meshes[0].primitives[0].mode = 1; }), 'triangle surface'],
    ['no indices', changed((d) => { delete d.meshes[0].primitives[0].indices; }), 'triangle surface'],
    ['no attributes', changed((d) => { delete d.meshes[0].primitives[0].attributes; }), 'triangle surface'],
    ['no normals', changed((d) => { delete d.meshes[0].primitives[0].attributes.NORMAL; }), 'triangle surface'],
    ['a further accessor', changed((d) => d.accessors.push({})), 'unknown set of buffers'],
    ['no accessors', changed((d) => { delete d.accessors; }), 'unknown set of buffers'],
    ['no buffer views', changed((d) => { delete d.bufferViews; }), 'unknown set of buffers'],
    ['no buffers', changed((d) => { delete d.buffers; }), 'unknown set of buffers'],
    ['a null accessor', changed((d) => { d.accessors[0] = null; }), 'vertex count'],
    ['no vertices', changed((d) => { d.accessors[0].count = 0; }), 'vertex count'],
    ['fewer normals than vertices', changed((d) => { d.accessors[1] = null; }), 'vertex count'],
    ['a fractional index count', changed((d) => { d.accessors[2].count = 1.5; }), 'index count'],
    ['no index accessor', changed((d) => { d.accessors[2] = null; }), 'index count'],
    ['a negative index count', changed((d) => { d.accessors[2].count = -3; }), 'index count'],
    ['two thirds of a triangle', changed((d) => { d.accessors[2].count = 11; }), 'index count'],
    ['counts beyond the data', changed((d) => { d.accessors[0].count = d.accessors[1].count = 1e9; }), 'size of the data'],
    ['a wrong buffer size', changed((d) => { d.buffers[0].byteLength = 4; }), 'size of the data'],
    ['a null buffer', changed((d) => { d.buffers[0] = null; }), 'size of the data'],
    ['half floats', changed((d) => { d.accessors[0].componentType = 5131; }), 'accessor 0'],
    ['short indices', changed((d) => { d.accessors[2].componentType = 5123; }), 'accessor 2'],
    ['an accessor offset', changed((d) => { d.accessors[1].byteOffset = 4; }), 'accessor 1'],
    ['a normalised accessor', changed((d) => { d.accessors[1].normalized = true; }), 'accessor 1'],
    ['a sparse accessor', changed((d) => { d.accessors[1].sparse = {}; }), 'accessor 1'],
    ['a null buffer view', changed((d) => { d.bufferViews[0] = null; }), 'buffer view 0'],
    ['an offset beyond the data', changed((d) => { d.bufferViews[2].byteOffset = 1e9; }), 'buffer view 2'],
    ['interleaved data', changed((d) => { d.bufferViews[0].byteStride = 24; }), 'buffer view 0'],
    ['a position that is not a number', changed(() => {}, meshBytes({ ...TETRAHEDRON, positions: [NaN, ...TETRAHEDRON.positions.slice(1)] })), 'finite'],
    ['a triangle with a missing vertex', changed(() => {}, meshBytes({ ...TETRAHEDRON, indices: [0, 1, 4, ...TETRAHEDRON.indices.slice(3)] })), 'missing vertex'],
  ])('%s', (_name, file, message) => {
    expect(() => parseGlb(file)).toThrow(message);
  });

  test('every truncation of a real file', () => {
    const file = goBallGlb();
    for (let size = 0; size < file.byteLength; size += 7) {
      expect(() => parseGlb(file.slice(0, size))).toThrow('Not a valid surface file');
    }
  });

  test('a first buffer view may leave out its zero offset', () => {
    expect(parseGlb(changed((d) => { delete d.bufferViews[0].byteOffset; })).indices).toHaveLength(12);
  });
});
