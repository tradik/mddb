// Which files of a study disc are sent.
import { deflateRawSync } from 'node:zlib';
import { describe, expect, test } from 'vitest';
import { isDicomHead } from './dicom-head';
import { pickDicom } from './dicom-files';

const text = (value) => new TextEncoder().encode(value);
const dicom = new Uint8Array([...new Uint8Array(128), ...text('DICM'), ...new Uint8Array(6000).map((_, i) => (i * 7919) % 251)]);
const numbers = (...pairs) => Uint8Array.from(pairs.flatMap(([value, bytes]) => Array.from({ length: bytes }, (_, i) => Math.floor(value / 256 ** i) % 256)));
const joined = (parts) => Uint8Array.from(parts.flatMap((part) => [...part]));

/** A ZIP of `[name, bytes]`; `patch` changes the fields of its list and its end. */
function zip(entries, { isPacked = true, size, method = isPacked ? 8 : 0, cut = 0 } = {}) {
  const files = [];
  const list = [];
  let offset = 0;
  for (const [name, bytes] of entries) {
    const data = isPacked ? deflateRawSync(bytes) : bytes;
    const label = text(name);
    const local = joined([numbers([0x04034b50, 4], [20, 2], [0, 2], [method, 2], [0, 8], [data.length, 4], [bytes.length, 4], [label.length, 2], [0, 2]), label, data]);
    list.push(joined([numbers([0x02014b50, 4], [20, 2], [20, 2], [0, 2], [method, 2], [0, 8], [data.length, 4], [bytes.length, 4], [label.length, 2], [0, 12], [offset, 4]), label]));
    files.push(local);
    offset += local.length;
  }
  const directory = joined(list);
  const end = numbers([0x06054b50, 4], [0, 4], [entries.length, 2], [entries.length, 2], [size ?? directory.length, 4], [offset, 4], [0, 2]);
  const all = joined([...files, directory, end]);
  return all.subarray(0, all.length - cut);
}
const picked = async (...contents) => {
  const { files, skipped } = await pickDicom(contents.map((bytes, i) => new File([bytes], String(i))));
  return [files.map(({ name }) => Number(name)), skipped];
};

describe('the files that are sent', () => {
  test('DICOM files, and ZIPs that hold some', async () => {
    const document = zip([['word/document.xml', text('<w/>')]]);
    const nested = zip([['inner.zip', zip([['1.dcm', dicom]])]]);
    expect(await picked(dicom, zip([['readme.txt', text('Hello')], ['1.dcm', dicom]]), zip([['1.dcm', dicom]], { isPacked: false }), document, nested, text('notes'))).toEqual([[0, 1, 2], 3]);
  });

  test('a ZIP that is cut off or damaged is not sent, one of the largest kind is', async () => {
    const broken = zip([['1.dcm', dicom]], { isPacked: false, method: 8 });
    expect(await picked(zip([['1.dcm', dicom]], { cut: 10 }), broken, zip([['1.dcm', dicom]], { size: 0xffffffff }))).toEqual([[2], 2]);
  });

  test('an entry that points beyond the file holds nothing', async () => {
    const bytes = zip([['1.dcm', dicom]]);
    const at = bytes.length - 22 - 46 - 5 + 42;
    bytes.set(numbers([bytes.length - 4, 4]), at);
    expect(await picked(bytes)).toEqual([[], 1]);
  });
});

test('old files without the marker are known by their first two elements', () => {
  const element = (number, length) => joined([numbers([8, 2], [number, 2], [length, 4]), new Uint8Array(length)]);
  expect(isDicomHead(joined([element(0, 4), element(1, 2), new Uint8Array(200)]))).toBe(true);
  expect(isDicomHead(joined([element(1, 4), element(0, 2), new Uint8Array(200)]))).toBe(false);
  expect(isDicomHead(joined([element(0, 3), new Uint8Array(200)]))).toBe(false);
  expect(isDicomHead(element(0, 4))).toBe(false);
});
