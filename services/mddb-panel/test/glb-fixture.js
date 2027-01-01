// Surface files for the 3D view's suites: a small writer with the layout of
// services/mddbd/internal/mesh, and two files that package itself wrote.

/** A tetrahedron, in metres. */
export const TETRAHEDRON = {
  positions: [0, 0, 0, 0.1, 0, 0, 0, 0.2, 0, 0, 0, 0.3],
  normals: [-1, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1],
  indices: [0, 2, 1, 0, 1, 3, 0, 3, 2, 1, 2, 3],
};

/** The `asset.extras` of a surface of bone. */
const BONE = { intervalMin: 300, intervalMax: 3071 };

/** The description the server writes for `mesh`; without a mesh, that of an empty surface. */
export function describeMesh(mesh, extras = BONE) {
  const document = {
    asset: { version: '2.0', generator: 'mddb mesh', extras },
    scene: 0,
    scenes: [{ nodes: [0] }],
    nodes: [{}],
  };
  if (!mesh) return document;
  const vectorBytes = 4 * mesh.positions.length;
  const indexBytes = 4 * mesh.indices.length;
  const count = mesh.positions.length / 3;
  return {
    ...document,
    nodes: [{ mesh: 0 }],
    meshes: [{ primitives: [{ attributes: { POSITION: 0, NORMAL: 1 }, indices: 2, mode: 4 }] }],
    accessors: [
      { bufferView: 0, componentType: 5126, count, type: 'VEC3' },
      { bufferView: 1, componentType: 5126, count, type: 'VEC3' },
      { bufferView: 2, componentType: 5125, count: mesh.indices.length, type: 'SCALAR' },
    ],
    bufferViews: [
      { buffer: 0, byteOffset: 0, byteLength: vectorBytes, target: 34962 },
      { buffer: 0, byteOffset: vectorBytes, byteLength: vectorBytes, target: 34962 },
      { buffer: 0, byteOffset: 2 * vectorBytes, byteLength: indexBytes, target: 34963 },
    ],
    buffers: [{ byteLength: 2 * vectorBytes + indexBytes }],
  };
}

/** The bytes of the BIN chunk of `mesh`. */
export function meshBytes({ positions, normals, indices }) {
  const parts = [new Float32Array(positions), new Float32Array(normals), new Uint32Array(indices)];
  return new Uint8Array(parts.flatMap((part) => [...new Uint8Array(part.buffer)]));
}

/** A container around a description (an object, or raw text) and optional BIN bytes. */
export function container(description, bin) {
  const text = typeof description === 'string' ? description : JSON.stringify(description);
  const json = new TextEncoder().encode(text.padEnd(Math.ceil(text.length / 4) * 4));
  const size = 20 + json.length + (bin ? 8 + bin.length : 0);
  const bytes = new Uint8Array(size);
  const view = new DataView(bytes.buffer);
  [0x46546c67, 2, size, json.length, 0x4e4f534a].forEach((word, i) => view.setUint32(4 * i, word, true));
  bytes.set(json, 20);
  if (bin) {
    view.setUint32(20 + json.length, bin.length, true);
    view.setUint32(24 + json.length, 0x004e4942, true);
    bytes.set(bin, 28 + json.length);
  }
  return bytes.buffer;
}

/** The file of `mesh`, or of an empty surface without one. */
export const writeGlb = (mesh, extras) => container(describeMesh(mesh, extras), mesh && meshBytes(mesh));

const decode = (base64) => Uint8Array.from(Buffer.from(base64, 'base64')).buffer;

/** A ball of 56 triangles and 30 vertices around (2, 2, 2) mm, written by mesh.WriteGLB. */
export const goBallGlb = () => decode(GO_BALL);
/** A surface without voxels, written by mesh.WriteGLB. */
export const goEmptyGlb = () => decode(GO_EMPTY);

const GO_BALL = [
  'Z2xURgIAAACACgAA9AQAAEpTT057ImFzc2V0Ijp7InZlcnNpb24iOiIyLjAiLCJnZW5lcmF0b3IiOiJtZGRiIG1lc2giLCJleHRyYXMiOnsiaW50ZXJ2YWxNaW4iOjAsImludGVydmFsTWF4IjoyMDAwLCJzZXJp',
  'ZXNLZXkiOiJkaWNvbS9zdHVkeS9zZXJpZXMiLCJzdHVkeURhdGUiOiIyMDI2LTAxLTAyIiwicmVwb3J0Ijp7InRyaWFuZ2xlcyI6NTYsInZlcnRpY2VzIjozMCwic2xpY2VzVXNlZCI6NSwiaW5QbGFuZUZhY3Rv',
  'ciI6MSwic2xpY2VGYWN0b3IiOjEsInRyaWFuZ2xlTGltaXRBY3RlZCI6ZmFsc2UsIm1lc2hWb2x1bWVNbTMiOjEuNDE0OTQzOTIwNjIzNzgwOCwidm94ZWxzIjo3LCJ2b3hlbFZvbHVtZU1tMyI6NywiYXJlYU1t',
  'MiI6Ny4yMDgxMDIzNzEyMDI4NjQsIm9wZW4iOmZhbHNlfSwidW5pdHMiOiJtZXRyZXM7IDEgdW5pdCBpcyAxMDAwIG1tIiwiYXhlcyI6InBhdGllbnQgZnJhbWUgb2YgdGhlIHNjYW5uZXIsIHJpZ2h0LWhhbmRl',
  'ZDogK3ggbGVmdCwgK3kgYmFjaywgK3ogaGVhZCIsImFsaWdubWVudCI6Im5vdCBhbGlnbmVkIHdpdGggb3RoZXIgc3R1ZGllcyJ9fSwic2NlbmUiOjAsInNjZW5lcyI6W3sibm9kZXMiOlswXX1dLCJub2RlcyI6',
  'W3sibWVzaCI6MH1dLCJtZXNoZXMiOlt7InByaW1pdGl2ZXMiOlt7ImF0dHJpYnV0ZXMiOnsiUE9TSVRJT04iOjAsIk5PUk1BTCI6MX0sImluZGljZXMiOjIsIm1vZGUiOjR9XX1dLCJhY2Nlc3NvcnMiOlt7ImJ1',
  'ZmZlclZpZXciOjAsImNvbXBvbmVudFR5cGUiOjUxMjYsImNvdW50IjozMCwidHlwZSI6IlZFQzMiLCJtaW4iOlswLjAwMDk4MDAwMDAxMTYyMjkwNTcsMC4wMDA5ODAwMDAwMTE2MjI5MDU3LDAuMDAwOTgwMDAw',
  'MDExNjIyOTA1N10sIm1heCI6WzAuMDAzMDE5OTk5OTQ1NTM2MjU2LDAuMDAzMDE5OTk5OTQ1NTM2MjU2LDAuMDAzMDE5OTk5OTQ1NTM2MjU2XX0seyJidWZmZXJWaWV3IjoxLCJjb21wb25lbnRUeXBlIjo1MTI2',
  'LCJjb3VudCI6MzAsInR5cGUiOiJWRUMzIn0seyJidWZmZXJWaWV3IjoyLCJjb21wb25lbnRUeXBlIjo1MTI1LCJjb3VudCI6MTY4LCJ0eXBlIjoiU0NBTEFSIn1dLCJidWZmZXJWaWV3cyI6W3siYnVmZmVyIjow',
  'LCJieXRlT2Zmc2V0IjowLCJieXRlTGVuZ3RoIjozNjAsInRhcmdldCI6MzQ5NjJ9LHsiYnVmZmVyIjowLCJieXRlT2Zmc2V0IjozNjAsImJ5dGVMZW5ndGgiOjM2MCwidGFyZ2V0IjozNDk2Mn0seyJidWZmZXIi',
  'OjAsImJ5dGVPZmZzZXQiOjcyMCwiYnl0ZUxlbmd0aCI6NjcyLCJ0YXJnZXQiOjM0OTYzfV0sImJ1ZmZlcnMiOlt7ImJ5dGVMZW5ndGgiOjEzOTJ9XX0gIHAFAABCSU4A48IBO28SAztvEoM6bxIDO28SAztYc4A6',
  'bxIDO+PCATtvEoM6+mEEO28SAztvEoM6bxIDO/phBDtvEoM648IBO28SgzpvEgM7bxIDO28SgzrjwgE7bxIDO1hzgDpvEgM7+mEEO28SgzpvEgM7WHOAOm8SAztvEgM7bxKDOm8SAzvjwgE7bxKDOuPCATtvEgM7',
  'pptEO28SAzvjwgE7pptEO+PCATtvEgM7MetFO28SAztvEgM7bxKDOvphBDtvEgM748IBO6abRDtvEgM7bxIDO6abRDvjwgE7+mEEO6abRDtvEgM7pptEO/phBDtvEgM7bxIDOzHrRTtvEgM7bxIDO28Sgzr6YQQ7',
  'bxKDOm8SAzv6YQQ7bxIDO+PCATumm0Q748IBO28SAzumm0Q7pptEO28SAzv6YQQ7+mEEO28SAzumm0Q7bxIDO6abRDv6YQQ7bxIDO/phBDumm0Q7bxIDO28SAzsx60U78wQ1vwAAAADzBDW/AAAAAAAAAAAAAIC/',
  'oelgPJUANb+VADW/8wQ1PwAAAADzBDW/tOlgvJUANT+VADW/+DAwv/gwML/162q+3NwPv3e7Fb93uxW/AAAAAAAAgL8AAAAAqLsVP6i7Fb913A+/AACAvwAAAAAAAAAAo3IXv605DL+jche/MakVvzGpFb/eAhA/',
  'o3IXP6w5DD+jche/tZUXP7WVF7/N7Qu/AACAPwAAAAAAAAAAtZUXv7WVFz/N7Qu/qLsVv6i7FT913A+/3dwPP3a7FT92uxW/+DAwP/gwMD/162q+MqkVPzKpFT/dAhA/AAAAAAAAgD8AAAAAoelgPJUANb+VADU/',
  'd7sVv93cDz93uxU/3dwPv3e7Fb93uxU/FJYXv//sCz8Ulhc/d7sVP9zcD793uxU/FJYXPwDtC78Ulhc/selgvJUANT+VADU/3dwPP3a7FT92uxU/AAAAAAAAAAAAAIA/AAAAAAEAAAACAAAAAwAAAAIAAAABAAAA',
  'AAAAAAQAAAABAAAAAwAAAAEAAAAEAAAABQAAAAYAAAAHAAAACAAAAAcAAAAGAAAACQAAAAoAAAALAAAAAAAAAAIAAAAKAAAAAgAAAAYAAAAKAAAABgAAAAUAAAAKAAAABQAAAAsAAAAKAAAAAwAAAAwAAAACAAAA',
  'DAAAAA0AAAACAAAADQAAAAgAAAACAAAACAAAAAYAAAACAAAADgAAAA0AAAAMAAAACQAAAA8AAAAKAAAAAAAAAAoAAAAEAAAACgAAAA8AAAAEAAAADwAAABAAAAAEAAAAEAAAABEAAAAEAAAAAwAAAAQAAAAMAAAA',
  'BAAAABEAAAAMAAAAEQAAABIAAAAMAAAAEgAAABMAAAAMAAAADgAAAAwAAAATAAAAEAAAABQAAAARAAAAEgAAABEAAAAUAAAABQAAAAcAAAAVAAAACAAAABUAAAAHAAAACQAAAAsAAAAWAAAABQAAABUAAAALAAAA',
  'FQAAABcAAAALAAAAFwAAABgAAAALAAAAGAAAABYAAAALAAAACAAAAA0AAAAVAAAADQAAABkAAAAVAAAAGQAAABoAAAAVAAAAGgAAABcAAAAVAAAADgAAABkAAAANAAAACQAAABYAAAAPAAAAEAAAAA8AAAAbAAAA',
  'DwAAABYAAAAbAAAAFgAAABgAAAAbAAAAGAAAABwAAAAbAAAAEgAAABsAAAATAAAAGwAAABwAAAATAAAAHAAAABoAAAATAAAAGgAAABkAAAATAAAADgAAABMAAAAZAAAAEAAAABsAAAAUAAAAEgAAABQAAAAbAAAA',
  'GAAAABcAAAAdAAAAGgAAAB0AAAAXAAAAGAAAAB0AAAAcAAAAGgAAABwAAAAdAAAA',
].join('');
const GO_EMPTY = [
  'Z2xURgIAAAA8AgAAKAIAAEpTT057ImFzc2V0Ijp7InZlcnNpb24iOiIyLjAiLCJnZW5lcmF0b3IiOiJtZGRiIG1lc2giLCJleHRyYXMiOnsiaW50ZXJ2YWxNaW4iOjAsImludGVydmFsTWF4IjoyMDAwLCJzZXJp',
  'ZXNLZXkiOiJkaWNvbS9zdHVkeS9zZXJpZXMiLCJzdHVkeURhdGUiOiIyMDI2LTAxLTAyIiwicmVwb3J0Ijp7InRyaWFuZ2xlcyI6MCwidmVydGljZXMiOjAsInNsaWNlc1VzZWQiOjAsImluUGxhbmVGYWN0b3Ii',
  'OjAsInNsaWNlRmFjdG9yIjowLCJ0cmlhbmdsZUxpbWl0QWN0ZWQiOmZhbHNlLCJtZXNoVm9sdW1lTW0zIjowLCJ2b3hlbHMiOjAsInZveGVsVm9sdW1lTW0zIjowLCJhcmVhTW0yIjowLCJvcGVuIjpmYWxzZX0s',
  'InVuaXRzIjoibWV0cmVzOyAxIHVuaXQgaXMgMTAwMCBtbSIsImF4ZXMiOiJwYXRpZW50IGZyYW1lIG9mIHRoZSBzY2FubmVyLCByaWdodC1oYW5kZWQ6ICt4IGxlZnQsICt5IGJhY2ssICt6IGhlYWQiLCJhbGln',
  'bm1lbnQiOiJub3QgYWxpZ25lZCB3aXRoIG90aGVyIHN0dWRpZXMifX0sInNjZW5lIjowLCJzY2VuZXMiOlt7Im5vZGVzIjpbMF19XSwibm9kZXMiOlt7fV19ICA=',
].join('');
