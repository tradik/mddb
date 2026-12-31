/**
 * What the signed-in account may do with collections. The server has no route
 * that says so, so both answers are read off routes that check permissions.
 */

/** The most collections one answer of the filtered list holds. */
const LIST_LIMIT = 100;

/** Whether an error only says that this way of asking is not open to the caller. */
const isClosed = ({ status }) => status === 403 || status === 404;

export const collectionAccessMethods = {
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
