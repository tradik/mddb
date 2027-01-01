/**
 * The files of a study a person chose or dropped. Only DICOM files and ZIPs
 * that hold some are sent; everything else in a folder stays on the computer.
 */
import { HEAD_BYTES, isDicomHead } from './dicom-head';
import { zipHoldsDicom } from './zip-dicom';

const ZIP = 'PK\u0003\u0004';
/** The server takes 1000 parts and 1000 MiB beyond its limit for one file; this stays below both. */
const MAX_FILES = 900;
const MAX_BYTES = 800 * 1024 * 1024;
/** Files whose first bytes are read at the same time. */
const PEEK = 64;

/** Whether a file is DICOM, or a ZIP with DICOM in it. */
async function isUseful(file) {
  const head = new Uint8Array(await file.slice(0, HEAD_BYTES).arrayBuffer());
  if (isDicomHead(head)) return true;
  return [...ZIP].every((char, i) => head[i] === char.codePointAt(0)) && zipHoldsDicom(file);
}

/** Splits files into those to send and the number of the others: `{ files, skipped }`. */
export async function pickDicom(all) {
  const files = [];
  for (let at = 0; at < all.length; at += PEEK) {
    const part = all.slice(at, at + PEEK);
    const useful = await Promise.all(part.map(isUseful));
    files.push(...part.filter((_, i) => useful[i]));
  }
  return { files, skipped: all.length - files.length };
}

/** Groups files into requests the server accepts. */
export function batchesOf(files) {
  const batches = [];
  let bytes = 0;
  for (const file of files) {
    const last = batches.at(-1);
    if (!last || last.length === MAX_FILES || bytes + file.size > MAX_BYTES) {
      batches.push([file]);
      bytes = file.size;
    } else {
      last.push(file);
      bytes += file.size;
    }
  }
  return batches;
}

const fileOf = (entry) => new Promise((resolve, reject) => entry.file(resolve, reject));

/** All files below a dropped folder. The browser gives its entries in parts, until one is empty. */
async function filesIn(entry) {
  if (entry.isFile) return [await fileOf(entry)];
  const reader = entry.createReader();
  const files = [];
  for (;;) {
    const entries = await new Promise((resolve, reject) => reader.readEntries(resolve, reject));
    if (entries.length === 0) return files;
    for (const child of entries) files.push(...await filesIn(child));
  }
}

/** The files of a drop, those in folders included. */
export async function droppedFiles({ items }) {
  // The list is emptied after the event, so the entries are taken at once.
  const entries = [...items].map((item) => item.webkitGetAsEntry()).filter(Boolean);
  return (await Promise.all(entries.map(filesIn))).flat();
}
