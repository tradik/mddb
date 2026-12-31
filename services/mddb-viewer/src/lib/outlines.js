/**
 * The outlines of one organ in one series. The server and the segmentation
 * model of the operator can both have made one; reports and comparisons use the
 * current one, and the others stay stored.
 */
import { labelOfOrgan, organOfTail } from './organ-groups';

const MADE_BY = { builtin: 'the server', seeds: 'a click', imported: 'imported' };
export const modelName = ({ id, version }) => [id, version].filter(Boolean).join(' ');

/** What made an outline, or null for a mask of an older server. */
export const madeBy = ({ source, model }) => (model ? `model ${modelName(model)}` : MADE_BY[source] ?? null);

/** Whether a mask is stored beside the one in use. An older server does not say. */
export const isSpare = ({ current }) => current === false;

const isSameOrgan = (one, other) => (one.organ && other.organ ? one.organ === other.organ : one.label.toLowerCase() === other.label.toLowerCase());
/** All outlines of the organ of `mask` in its series, the one in use first. */
export const outlinesOf = ({ spareMasks }, mask) => [mask, ...spareMasks.filter((spare) => isSameOrgan(mask, spare))];

/** Why an outline that is out of date can be neither drawn nor put to use. */
export const OUT_OF_DATE = 'Out of date: the series changed after this outline was made. Extract the organ again.';
const REFUSED = {
  rejected: 'This outline was rejected by a clinician, so it cannot be used.',
  noOrgan: 'This outline shows no organ the server knows, so it cannot be used in place of another.',
};
/** The refusal to put an outline to use in plain words; any other failure as it is. The server gives no reason for one it cannot use as it is stored. */
export function choiceError(error) {
  if (error.status !== 409) return error;
  return new Error(REFUSED[error.body?.reason] ?? 'This outline cannot be used: it is out of date, or it changed in the meantime. Reload the page to see how it stands.');
}

/** The key of the series a mask belongs to. */
export const seriesOfMask = ({ key }) => key.slice(0, key.lastIndexOf('/masks/'));

/** The name of a structure of the model: the organ it is stored as, or the model's own word. */
export const structureText = ({ name, organ }) => labelOfOrgan(organ) ?? name.replaceAll('_', ' ');

const MODEL_KEY = /^model-[0-9a-f]{8}-/;
/** The last part of the key of a mask as the server's own outline of that organ has it. */
export function plainTail(tail) {
  if (!MODEL_KEY.test(tail)) return tail;
  const name = tail.replace(MODEL_KEY, '');
  return organOfTail(name)?.label ?? name;
}
