/**
 * Settings the operator gives the running viewer. server.js and the dev server
 * answer with them at CONFIG_PATH; anybody who can open the page can read them.
 */
export const CONFIG_PATH = '/viewer-config.json';

/** `referenceCollection` holds studies of other patients to compare organs with; empty for none. */
export const viewerConfig = (env) => ({ referenceCollection: (env.VIEWER_REFERENCE_COLLECTION ?? '').trim() });
