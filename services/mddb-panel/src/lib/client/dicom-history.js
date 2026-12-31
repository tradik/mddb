/**
 * What happened to a patient besides the scans, the facts about the patient,
 * and what might explain a finding seen again after a treatment (module
 * `dicom`). Changing an event or a fact and storing a calculation need write
 * access.
 */
import { getWithQuery, postJson } from './http';

export const dicomHistoryMethods = {
  /** `{ events }` of a subject, each with its earlier `versions` when `history` is set. */
  getDicomEvents({ collection, subjectId, history }, { signal } = {}) {
    return getWithQuery(this, '/dicom/events', { collection, subjectId, history }, { signal });
  },

  /** Stores a new event with the given `fields`. */
  addDicomEvent({ collection, subjectId, fields }) {
    return postJson(this, '/dicom/events/add', { ...fields, collection, subjectId });
  },

  /** Replaces all fields of the event `key`. With a `revision` that is no longer the current one it is refused. */
  updateDicomEvent({ collection, key, revision, fields }) {
    return postJson(this, '/dicom/events/update', { ...fields, collection, key, revision });
  },

  deleteDicomEvent({ collection, key }) {
    return postJson(this, '/dicom/events/delete', { collection, key });
  },

  /** `{ facts, kinds }` of a subject, from a clinician and from the files, with the kinds that can be entered. */
  getDicomFacts({ collection, subjectId }, { signal } = {}) {
    return getWithQuery(this, '/dicom/facts', { collection, subjectId }, { signal });
  },

  /** `{ needed }`: the facts nobody has given, each with the values of a report it `unlocks`. */
  getNeededDicomFacts({ collection, subjectId }, { signal } = {}) {
    return getWithQuery(this, '/dicom/facts/needed', { collection, subjectId }, { signal });
  },

  /** Enters `facts`; one that is there already is changed. */
  setDicomFacts({ collection, subjectId, facts }) {
    return postJson(this, '/dicom/facts/set', { collection, subjectId, facts });
  },

  deleteDicomFact({ collection, key }) {
    return postJson(this, '/dicom/facts/delete', { collection, key });
  },

  /** Studies, events, decisions and calculations in order of time, with organs and findings on every date. It measures nothing. */
  getDicomHistory({ collection, subjectId, deidentify }, { signal } = {}) {
    return getWithQuery(this, '/dicom/history', { collection, subjectId, deidentify }, { signal });
  },

  /** The history sorted by what it is about, with the results of other examinations grouped by type; `deidentify` leaves out who it is and what was typed. */
  getDicomCard({ collection, subjectId, deidentify }, { signal } = {}) {
    return getWithQuery(this, '/dicom/card', { collection, subjectId, deidentify }, { signal });
  },

  /** Weighs the explanations for a dense focus with the inputs in `settings`; `store` keeps the calculation. */
  weighDicomHypotheses({ collection, subjectId, focus, scenario, settings, store }, { signal } = {}) {
    return postJson(this, '/dicom/hypotheses', { collection, subjectId, focus, scenario, settings, store }, { signal });
  },

  /** `{ hypotheses }`: the stored calculations of a subject. */
  getStoredDicomHypotheses({ collection, subjectId }, { signal } = {}) {
    return getWithQuery(this, '/dicom/hypotheses/stored', { collection, subjectId }, { signal });
  },
};
