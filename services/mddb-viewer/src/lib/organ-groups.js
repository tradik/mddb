/**
 * The structures the server can find, by group. The server says what there is:
 * one that is not named here is listed all the same, under "Other structures".
 */
import { canHoldFoci } from './dense-foci';
import { slug } from './slug';

const GROUPS = {
  solid: { title: 'Solid organs', organs: { liver: 'Liver', spleen: 'Spleen', leftKidney: 'Left kidney', rightKidney: 'Right kidney', pancreas: 'Pancreas, body and tail' } },
  hollow: { title: 'Hollow organs', organs: { gallbladder: 'Gallbladder', stomach: 'Stomach', urinaryBladder: 'Urinary bladder' } },
  lungs: { title: 'Lungs', organs: { leftLung: 'Left lung', rightLung: 'Right lung' }, isBackground: true },
  muscles: { title: 'Muscles', organs: { leftPsoas: 'Left psoas muscle', rightPsoas: 'Right psoas muscle' }, isBackground: true },
  bones: {
    title: 'Bones', isBackground: true,
    organs: { leftRibs: 'Left ribs', rightRibs: 'Right ribs', leftHipBone: 'Left hip bone', rightHipBone: 'Right hip bone', sacrum: 'Sacrum', leftFemoralHead: 'Left femoral head', rightFemoralHead: 'Right femoral head' },
  },
};
const OTHER = { title: 'Other structures' };

const KNOWN = Object.values(GROUPS).flatMap((group) => Object.entries(group.organs).map(([organ, label]) => ({ organ, label, group })));
const knownOf = (label) => KNOWN.find((item) => item.label.toLowerCase() === label.toLowerCase());

/** The labels the server gives to what it finds. */
export const isServerLabel = (label) => knownOf(label) !== undefined;
/** The label of an organ by the name the server has for it, or none. */
export const labelOfOrgan = (organ) => KNOWN.find((item) => item.organ === organ)?.label;
/** The organ whose name is written small in the key of a mask of the model. */
export const organOfTail = (name) => KNOWN.find(({ organ }) => organ.toLowerCase() === name);
/** The structure whose label was made part of a key, or none. */
export const labelOfSlug = (text) => KNOWN.find(({ label }) => slug(label) === text)?.label;
/** Whether a structure covers much of the images, so that it is drawn only when somebody asks for it. */
export const isBackground = (label) => Boolean(knownOf(label)?.group.isBackground);
/** Whether the server looks for places inside a structure. The stomach, the lungs and the bones are uneven by nature. */
export function isSearchedInside(label) {
  const { group } = knownOf(label) ?? {};
  return canHoldFoci(label) || !(group === GROUPS.lungs || group === GROUPS.bones || label.toLowerCase() === 'stomach');
}

/** The labels in their groups, `{ title, labels }`, without the groups that are empty. */
export const groupedLabels = (labels) => [...Object.values(GROUPS), OTHER]
  .map((group) => ({ title: group.title, labels: labels.filter((label) => (knownOf(label)?.group ?? OTHER) === group) })).filter((group) => group.labels.length > 0);

/** The start of a message that only repeats the status. */
const SAID = /^the organ was not found: /;
const STATUS = { notFound: 'not found', notAssessable: 'cannot be assessed in this scan' };
/** Reasons that lie with the search and say nothing about the scan. */
const UNFINISHED = { failed: 'the search failed', tooLong: 'the search took too long' };
/** What became of the search for a structure without an outline: the status, and the message without what it repeats of it. */
export function searchText({ status, reason, message = '' }) {
  const state = UNFINISHED[reason] ?? STATUS[status] ?? status;
  const said = message.replace(SAID, '');
  return said.startsWith(state) ? said : [state, said].filter(Boolean).join(': ');
}
