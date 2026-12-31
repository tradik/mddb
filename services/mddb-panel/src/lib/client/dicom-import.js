/** Importing DICOM files (module `dicom`) through the ordinary upload route. */
import { apiError } from '../mddb-client';

export const dicomImportMethods = {
  /**
   * Sends DICOM files, or ZIPs of them, as the studies of `subjectId`; the
   * answer lists the stored `studies` and the `problems`. Files go without
   * their names, which often hold the person's. `onProgress(share)` is told
   * how much is sent, from 0 to 1; after 1 the server reads the files. fetch()
   * cannot report that, so this one request uses XMLHttpRequest.
   */
  importDicom({ collection, subjectId, bodyPart, files }, { signal, onProgress } = {}) {
    // The files last: the server limits how much it reads before it knows the collection.
    const form = new FormData();
    form.append('collection', collection);
    form.append('subjectId', subjectId);
    if (bodyPart) form.append('bodyPart', bodyPart);
    files.forEach((file, i) => form.append('files[]', file, `file-${i + 1}`));

    return new Promise((resolve, reject) => {
      const request = new XMLHttpRequest();
      request.open('POST', `${this.baseUrl}/upload`);
      for (const [name, value] of Object.entries(this.authHeaders())) request.setRequestHeader(name, value);
      request.upload.onprogress = ({ loaded, total }) => onProgress?.(total ? loaded / total : 0);
      request.onload = () => {
        const { status, responseText } = request;
        const headers = { 'Retry-After': request.getResponseHeader('Retry-After') ?? '' };
        const response = new Response(responseText, { status, headers });
        if (response.ok) response.json().then(resolve, reject);
        else apiError(response, 'Upload Error').then(reject);
      };
      request.onerror = () => reject(new Error('The connection broke off before the server answered. Nothing can be said about what was stored: send the files again.'));
      request.onabort = () => reject(signal.reason);
      signal?.addEventListener('abort', () => request.abort(), { once: true });
      request.send(form);
    });
  },
};
