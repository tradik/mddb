/** Files added to an entry of a patient. */

/** What the file dialog offers; the server looks at the bytes. */
export const ACCEPTED = '.pdf,.png,.jpg,.jpeg,.txt';
/** The most files the server keeps for one entry. */
export const MAX_FILES = 20;

const TYPES = { 'application/pdf': 'PDF', 'image/png': 'PNG', 'image/jpeg': 'JPEG' };
const KB = 1000;
/** "1.2 MB", "340 kB" or "6 bytes" */
export function sizeText(bytes) {
  if (bytes < KB) return `${bytes} bytes`;
  if (bytes < KB * KB) return `${Math.round(bytes / KB)} kB`;
  return `${(bytes / KB / KB).toFixed(1)} MB`;
}
/** Its type, its size and who added it. */
export const fileFacts = ({ type, sizeBytes, createdBy }) => [TYPES[type] ?? 'text', sizeText(sizeBytes), createdBy && `added by ${createdBy}`].filter(Boolean).join(', ');
