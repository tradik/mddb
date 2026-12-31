/** Files added to a clinical event (module `dicom`): a PDF, a PNG, a JPEG or plain text. The server finds the type in the bytes. */
import { postJson, withQuery } from './http';

export const dicomAttachmentMethods = {
  /** Adds `file` to the event `event`: `{ key, name, type, sizeBytes, createdBy, createdAt }`. The server needs the file last. */
  addDicomAttachment({ collection, event, file }) {
    const form = new FormData();
    form.append('collection', collection);
    form.append('event', event);
    form.append('name', file.name);
    form.append('file', file);
    return this.postForm('/dicom/attachments/add', form);
  },

  /** The bytes of an attachment, for saving. */
  async getDicomAttachment({ collection, key }, { signal } = {}) {
    const { blob } = await this.requestBlob(withQuery('/dicom/attachments', { collection, key }), { signal });
    return blob;
  },

  deleteDicomAttachment({ collection, key }) {
    return postJson(this, '/dicom/attachments/delete', { collection, key });
  },
};
