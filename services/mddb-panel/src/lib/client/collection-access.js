/**
 * What the signed-in account may do with collections. For imaging the server
 * lists it; the other two answers are read off routes that check permissions.
 */

/** The most collections one answer of the filtered list holds. */
const LIST_LIMIT = 100;

/** What a server without a route answers. */
const ABSENT = new Set([404, 405, 501]);

/** Whether the server has no such route; one with the feature switched off names the feature. */
const isAbsent = ({ status, body }) => ABSENT.has(status) && !body?.feature;

/** Whether an error only says that this way of asking is not open to the caller. */
const isClosed = ({ status }) => status === 403 || status === 404;

export const collectionAccessMethods = {
  /**
   * The collections with imaging studies the caller may read, `[{ name,
   * studies, canWrite }]`, or null from a server that does not list them.
   */
  async listImagingCollections() {
    try {
      return await this.request('/dicom/collections', { method: 'GET' });
    } catch (error) {
      if (isAbsent(error)) return null;
      throw error;
    }
  },

  /**
   * The names of the collections the caller may read, or null when the server
   * does not say. /stats lists all of them and needs read on "*". The list of
   * the `vectorStores` module is filtered to the caller, but the module is off
   * by default.
   */
  async listReadableCollections() {
    try {
      const { collections } = await this.request('/stats', { method: 'GET' });
      return (collections ?? []).map(({ name }) => name);
    } catch (error) {
      if (!isClosed(error)) throw error;
    }
    try {
      const { data, has_more: isCut } = await this.request(`/vector_stores?limit=${LIST_LIMIT}`, { method: 'GET' });
      return isCut ? null : data.map(({ id }) => id);
    } catch (error) {
      if (!isClosed(error)) throw error;
      return null;
    }
  },

  /**
   * Whether the caller may write to a collection. A GET on a route that writes
   * is held to the write permission first (403) and refused for its method
   * after that (405), so it answers the question and can never change
   * anything. Any other failure counts as yes: the server decides at the write.
   */
  async mayWriteCollection(collection, { signal } = {}) {
    try {
      await this.request(`/update?collection=${encodeURIComponent(collection)}`, { method: 'GET', signal });
    } catch (error) {
      if (error.name === 'AbortError') throw error;
      return error.status !== 403;
    }
    return true;
  },
};
