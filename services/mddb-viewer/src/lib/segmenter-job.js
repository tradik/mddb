/** A job of the segmentation model in words. */
import { plural } from './worklist';

export const isRunning = (job) => job?.state === 'running';

const JOB_STATES = { done: 'The model has finished', failed: 'The model could not outline this', cancelled: 'Cancelled', lost: 'The job is gone, because the server was started again' };
const SERIES_STATES = {
  waiting: 'waiting', sending: 'being sent to the model', queued: 'waiting at the model', running: 'being outlined', storing: 'outlines being stored',
  done: 'done', failed: 'failed', skipped: 'not sent', cancelled: 'cancelled',
};
const isOver = ({ state }) => ['done', 'failed', 'skipped', 'cancelled'].includes(state);

/** "Outlining, 1 of 2 series done", or how the job ended. */
export function jobText({ state, series }) {
  if (state !== 'running') return JOB_STATES[state] ?? state;
  return `The model is working, ${series.filter(isOver).length} of ${series.length} series done`;
}

/** What happened to a series of a job. */
export function seriesText({ state, masks }) {
  if (state === 'done') return masks.length > 0 ? `${plural(masks.length, 'outline')} stored` : 'nothing to store';
  return [SERIES_STATES[state] ?? state, masks.length > 0 && `${plural(masks.length, 'outline')} stored`].filter(Boolean).join(', ');
}

/** The share a progress bar shows, or undefined while nobody knows it. */
export const shareOf = ({ state, progress }) => (state === 'running' ? progress : undefined);
export const isAtWork = (series) => !isOver(series) && series.state !== 'waiting';
