/**
 * Reader of the surface files the server writes (services/mddbd/internal/mesh).
 *
 * It is not a general glTF reader. It accepts the one layout the server
 * produces and refuses everything else, so no offset, length or index from
 * the file reaches the GPU unchecked:
 *
 *   header, JSON chunk, BIN chunk with
 *   accessor 0  POSITION  float32 VEC3    (metres, +z towards the head)
 *   accessor 1  NORMAL    float32 VEC3
 *   accessor 2  indices   uint32 SCALAR   (triangles)
 *
 * A surface without voxels has a node without a mesh and no BIN chunk.
 */

const GLB_MAGIC = 0x46546c67; // "glTF"
const CHUNK_JSON = 0x4e4f534a;
const CHUNK_BIN = 0x004e4942;
const HEADER_BYTES = 12;
const CHUNK_HEAD_BYTES = 8;
const FLOAT32 = 5126;
const UINT32 = 5125;
const TRIANGLES = 4;
/** Bytes of one vertex: position and normal. */
const VERTEX_BYTES = 24;

function malformed(what) {
  return new Error(`Not a valid surface file: ${what}.`);
}

function check(condition, what) {
  if (!condition) throw malformed(what);
}

/** The `{ json, bin }` byte ranges of the container; `bin` is null without a BIN chunk. */
function splitChunks(view) {
  const size = view.byteLength;
  const word = (at) => view.getUint32(at, true);
  check(size >= HEADER_BYTES + CHUNK_HEAD_BYTES && word(0) === GLB_MAGIC, 'the GLB header is missing');
  check(word(4) === 2, 'the GLB version is not 2');
  check(word(8) === size, `the header states ${word(8)} bytes and the file has ${size}`);

  const chunks = [];
  let at = HEADER_BYTES;
  for (const kind of [CHUNK_JSON, CHUNK_BIN]) {
    if (at === size) break; // no BIN chunk
    check(size - at >= CHUNK_HEAD_BYTES && word(at + 4) === kind, 'a chunk is missing or out of order');
    const start = at + CHUNK_HEAD_BYTES;
    const length = word(at);
    check(length % 4 === 0 && length <= size - start, 'a chunk is longer than the file');
    chunks.push({ start, length });
    at = start + length;
  }
  check(at === size, 'there is data after the last chunk');
  return { json: chunks[0], bin: chunks[1] ?? null };
}

function readDocument(buffer, { start, length }) {
  let document;
  try {
    document = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(new Uint8Array(buffer, start, length)));
  } catch {
    throw malformed('its description is not JSON');
  }
  check(document?.asset?.version === '2.0', 'it is not glTF 2.0');
  check(document.scenes?.length === 1 && document.nodes?.length === 1, 'it does not hold exactly one surface');
  return document;
}

/** Checks accessor and buffer view `index`, and that they cover exactly `byteLength` bytes at `byteOffset`. */
function checkAccessor(document, index, { componentType, type, byteOffset, byteLength }) {
  const accessor = document.accessors[index];
  const view = document.bufferViews[index];
  check(
    accessor?.bufferView === index && accessor.componentType === componentType && accessor.type === type
      && !accessor.byteOffset && !accessor.normalized && !accessor.sparse,
    `accessor ${index} has an unknown layout`,
  );
  check(
    view?.buffer === 0 && (view.byteOffset ?? 0) === byteOffset && view.byteLength === byteLength && !view.byteStride,
    `buffer view ${index} does not match the data`,
  );
}

/** Checks the description against the BIN chunk and returns the vertex and index counts. */
function checkLayout(document, binLength) {
  const { nodes, meshes, accessors, bufferViews, buffers } = document;
  const primitive = meshes?.[0]?.primitives?.[0];
  check(nodes[0].mesh === 0 && meshes?.length === 1 && meshes[0].primitives?.length === 1, 'it does not hold exactly one mesh');
  check(
    primitive.mode === TRIANGLES && primitive.indices === 2
      && primitive.attributes?.POSITION === 0 && primitive.attributes.NORMAL === 1,
    'the mesh is not an indexed triangle surface with normals',
  );
  check(accessors?.length === 3 && bufferViews?.length === 3 && buffers?.length === 1, 'it has an unknown set of buffers');

  const vertexCount = accessors[0]?.count;
  const indexCount = accessors[2]?.count;
  check(Number.isSafeInteger(vertexCount) && vertexCount > 0 && accessors[1]?.count === vertexCount, 'the vertex count is wrong');
  check(Number.isSafeInteger(indexCount) && indexCount > 0 && indexCount % 3 === 0, 'the index count is wrong');
  const vectorBytes = (VERTEX_BYTES / 2) * vertexCount;
  const indexBytes = 4 * indexCount;
  check(2 * vectorBytes + indexBytes === binLength && buffers[0]?.byteLength === binLength, 'the counts do not match the size of the data');

  checkAccessor(document, 0, { componentType: FLOAT32, type: 'VEC3', byteOffset: 0, byteLength: vectorBytes });
  checkAccessor(document, 1, { componentType: FLOAT32, type: 'VEC3', byteOffset: vectorBytes, byteLength: vectorBytes });
  checkAccessor(document, 2, { componentType: UINT32, type: 'SCALAR', byteOffset: 2 * vectorBytes, byteLength: indexBytes });
  return { vertexCount, indexCount };
}

/** The corners of the box around `positions`; throws on a coordinate that is not a finite number. */
function measureBounds(positions) {
  const min = [Infinity, Infinity, Infinity];
  const max = [-Infinity, -Infinity, -Infinity];
  for (let i = 0; i < positions.length; i++) {
    const value = positions[i];
    check(Number.isFinite(value), 'a vertex has no finite position');
    const axis = i % 3;
    if (value < min[axis]) min[axis] = value;
    if (value > max[axis]) max[axis] = value;
  }
  return { min, max };
}

/**
 * Reads a surface file.
 *
 * @param {ArrayBuffer} buffer the whole file
 * @returns {{ empty: true, meta: object } | { positions: Float32Array, normals: Float32Array,
 *   indices: Uint32Array, bounds: { min: number[], max: number[] }, meta: object }}
 *   coordinates in metres; the arrays are views into `buffer`. `meta` is the
 *   file's `asset.extras` (intervalMin, intervalMax, studyDate, report…).
 * @throws {Error} when the file is truncated or has any other layout
 */
export function parseGlb(buffer) {
  check(Object.prototype.toString.call(buffer) === '[object ArrayBuffer]', 'it is not binary data');
  const { json, bin } = splitChunks(new DataView(buffer));
  const document = readDocument(buffer, json);
  const meta = document.asset.extras ?? {};

  if (document.nodes[0]?.mesh === undefined) {
    check(bin === null && !document.meshes && !document.accessors, 'it has data without a mesh');
    return { empty: true, meta };
  }
  check(bin !== null, 'the mesh has no data');
  const { vertexCount, indexCount } = checkLayout(document, bin.length);

  // Chunks start at multiples of four, so the views are always aligned.
  const vectorBytes = (VERTEX_BYTES / 2) * vertexCount;
  const positions = new Float32Array(buffer, bin.start, 3 * vertexCount);
  const normals = new Float32Array(buffer, bin.start + vectorBytes, 3 * vertexCount);
  const indices = new Uint32Array(buffer, bin.start + 2 * vectorBytes, indexCount);
  check(indices.every((index) => index < vertexCount), 'a triangle points at a missing vertex');
  return { positions, normals, indices, bounds: measureBounds(positions), meta };
}
