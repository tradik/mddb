/** Recognises DICOM files by their first bytes, as the server does. */
export const HEAD_BYTES = 4096;

const MARKER_AT = 128;
const MARKER = 'DICM';
/** Far above any length found in the first two elements of a file without the marker. */
const MAX_LENGTH = 1024;

/** The element of group 0008 at an offset: `{ number, next }`, or null for anything else. */
function elementAt(view, at) {
  if (view.byteLength < at + 8 || view.getUint16(at, true) !== 0x0008) return null;
  const length = view.getUint32(at + 4, true);
  return length % 2 === 0 && length <= MAX_LENGTH ? { number: view.getUint16(at + 2, true), next: at + 8 + length } : null;
}

/** Whether the bytes start a DICOM file. Old exports have no marker and begin with their first two elements. */
export function isDicomHead(head) {
  if ([...MARKER].every((char, i) => head[MARKER_AT + i] === char.codePointAt(0))) return true;
  const view = new DataView(head.buffer, head.byteOffset, head.byteLength);
  const first = elementAt(view, 0);
  const second = first && elementAt(view, first.next);
  return Boolean(second) && second.number > first.number;
}
