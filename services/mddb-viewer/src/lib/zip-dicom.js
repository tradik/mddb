/**
 * Whether a ZIP holds a DICOM file. Discs with studies also hold programs and
 * documents that are ZIPs themselves, and the server refuses a whole request
 * for one of them, so they are told apart before anything is sent.
 */
import { HEAD_BYTES, isDicomHead } from './dicom-head';

const END = { signature: 0x06054b50, bytes: 22, maxComment: 0xffff };
const ENTRY = { signature: 0x02014b50, bytes: 46 };
const LOCAL_BYTES = 30;
const LARGE = 0xffffffff;
const DEFLATED = 8;
/** The server looks at no more entries than this. */
const MAX_ENTRIES = 20_000;

const read = async (file, start, length) => new Uint8Array(await file.slice(start, start + length).arrayBuffer());
const viewOf = (bytes) => new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);

/** Where the list of entries lies: `{ offset, size }`, or null in a file that is cut off. */
async function directoryOf(file) {
  const start = Math.max(0, file.size - END.bytes - END.maxComment);
  const view = viewOf(await read(file, start, file.size - start));
  for (let at = view.byteLength - END.bytes; at >= 0; at -= 1) {
    if (view.getUint32(at, true) === END.signature) return { size: view.getUint32(at + 12, true), offset: view.getUint32(at + 16, true) };
  }
  return null;
}

/** The files of the list: `{ method, packed, offset }`. */
function entriesOf(bytes) {
  const view = viewOf(bytes);
  const entries = [];
  for (let at = 0; at + ENTRY.bytes <= bytes.length && view.getUint32(at, true) === ENTRY.signature && entries.length < MAX_ENTRIES;) {
    entries.push({ method: view.getUint16(at + 10, true), packed: view.getUint32(at + 20, true), offset: view.getUint32(at + 42, true) });
    at += ENTRY.bytes + view.getUint16(at + 28, true) + view.getUint16(at + 30, true) + view.getUint16(at + 32, true);
  }
  return entries;
}

/** The first bytes of deflated data, as many as there are before the end or an error. */
async function inflated(bytes) {
  const reader = new Response(bytes).body.pipeThrough(new DecompressionStream('deflate-raw')).getReader();
  const head = new Uint8Array(HEAD_BYTES);
  let length = 0;
  try {
    while (length < HEAD_BYTES) {
      const { done, value } = await reader.read();
      if (done) break;
      const part = value.subarray(0, HEAD_BYTES - length);
      head.set(part, length);
      length += part.length;
    }
  } catch {
    // The data was cut off on purpose, or it is damaged: what came out counts.
  }
  reader.cancel().catch(() => {});
  return head.subarray(0, length);
}

async function headOf(file, { method, packed, offset }) {
  const local = viewOf(await read(file, offset, LOCAL_BYTES));
  if (local.byteLength < LOCAL_BYTES) return new Uint8Array();
  const start = offset + LOCAL_BYTES + local.getUint16(26, true) + local.getUint16(28, true);
  const bytes = await read(file, start, Math.min(packed, HEAD_BYTES));
  return method === DEFLATED ? inflated(bytes) : bytes;
}

/** One of the largest kind, whose list lies elsewhere, is left to the server. */
export async function zipHoldsDicom(file) {
  const directory = await directoryOf(file);
  if (!directory) return false;
  if (directory.offset === LARGE || directory.size === LARGE) return true;
  for (const entry of entriesOf(await read(file, directory.offset, directory.size))) {
    if (isDicomHead(await headOf(file, entry))) return true;
  }
  return false;
}
