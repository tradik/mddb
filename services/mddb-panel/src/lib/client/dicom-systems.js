/**
 * The spine, the aorta, the build of the trunk, the abdominal wall, the bowel, the blood vessels, the appendix and the attachments of tendons, measured by the server in a
 * CT series (module `dicom`). `references` of the first three is false to leave
 * out the published values beside the measurements. With `storeMasks` it also keeps the outlines as
 * masks, which needs write access; the last two have no outlines. The spine is best asked for first: the
 * server uses it for the others. A comparison takes the keys of two series
 * of one subject, the earlier one first.
 */
import { postJson } from './http';

function measure(name) {
  return function measureSystem({ collection, key, storeMasks, references }, { signal } = {}) {
    return postJson(this, `/dicom/${name}`, { collection, key, storeMasks, references }, { signal });
  };
}

function compare(name) {
  return function compareSystem({ collection, beforeKey, afterKey }, { signal } = {}) {
    return postJson(this, `/dicom/${name}/compare`, { collection, beforeKey, afterKey }, { signal });
  };
}

export const dicomSystemMethods = {
  /** `{ spine, masks, disclaimer }`: vertebral bodies and disc spaces. */
  getDicomSpine: measure('spine'),
  /** `{ aorta, spineUsed, masks, disclaimer }`: the vessel along its centreline. */
  getDicomAorta: measure('aorta'),
  /** `{ body, spineUsed, masks, stated, disclaimer }`: fat and muscle of the trunk. */
  getDicomBody: measure('body'),
  /** `{ wall, spineUsed, masks, disclaimer }`: the muscle and fascia around the abdomen. */
  getDicomWall: measure('wall'),
  /** `{ bowel, spineUsed, wallUsed, organsUsed, masks, disclaimer }`: what the bowel holds, and the parts that can be followed. */
  getDicomBowel: measure('bowel'),
  /** `{ vessels, organsUsed, spineUsed, masks, disclaimer }`: the branches of the aorta, the vena cava and the portal system, as far as contrast agent shows them. */
  getDicomVessels: measure('vessels'),
  /** `{ appendix, bowelUsed, spineUsed, disclaimer }`: a thin tube from the caecum, what it holds and what lies around it. */
  getDicomAppendix: measure('appendix'),
  /** `{ entheses, vesselsUsed, disclaimer }`: dense foci at attachments of tendons around the pelvis, and both iliopsoas muscles. */
  getDicomEntheses: measure('entheses'),
  compareDicomSpine: compare('spine'),
  compareDicomAorta: compare('aorta'),
  compareDicomBody: compare('body'),
  compareDicomWall: compare('wall'),
  compareDicomBowel: compare('bowel'),
  compareDicomVessels: compare('vessels'),
  compareDicomAppendix: compare('appendix'),
  compareDicomEntheses: compare('entheses'),
};
