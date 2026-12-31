/**
 * What the server measures in a whole series besides single organs. `method`
 * and `compare` are the calls of the client, `area` the kind its places to
 * review have, and `color` draws it on every image. `hasOutlines` is false
 * where the server stores none.
 */
export const SYSTEMS = [
  { id: 'spine', label: 'Spine', measure: 'Measure the spine', method: 'getDicomSpine', compare: 'compareDicomSpine', color: '#82b1ff' },
  { id: 'aorta', label: 'Aorta', measure: 'Measure the aorta', method: 'getDicomAorta', compare: 'compareDicomAorta', color: '#ff6e6e' },
  { id: 'body', label: 'Body composition', measure: 'Measure body composition', method: 'getDicomBody', compare: 'compareDicomBody', color: '#ffd54f' },
  { id: 'wall', label: 'Abdominal wall', measure: 'Examine the abdominal wall', method: 'getDicomWall', compare: 'compareDicomWall', color: '#ce93d8' },
  { id: 'bowel', label: 'Bowel', measure: 'Examine the bowel', method: 'getDicomBowel', compare: 'compareDicomBowel', color: '#aed581' },
  { id: 'vessels', label: 'Blood vessels', measure: 'Examine the blood vessels', method: 'getDicomVessels', compare: 'compareDicomVessels', color: '#ff6e6e' },
  { id: 'appendix', label: 'Appendix', measure: 'Look for the appendix', method: 'getDicomAppendix', compare: 'compareDicomAppendix', color: '#80deea', hasOutlines: false },
  { id: 'entheses', label: 'Tendon attachments', measure: 'Examine the attachments', method: 'getDicomEntheses', compare: 'compareDicomEntheses', color: '#ffb74d', hasOutlines: false },
];

export const systemOf = (id) => SYSTEMS.find((system) => system.id === id);

/** The algorithm says how clearly it saw what it measured, and nothing about a disease. */
export const confidenceText = (confidence) => `Algorithm confidence ${confidence.toFixed(2)}: how clearly the edges show in this scan. It is no probability of a disease.`;

const WORDS = {
  bodyHeight: 'Height of the vertebral body', wedgeRatio: 'Front against back height', biconcavityRatio: 'Middle against edge height', trabecularHu: 'Density inside the vertebral body',
  canalMm: 'Depth of the spinal canal', upperRimMm: 'Bone beyond the upper edge', lowerRimMm: 'Bone beyond the lower edge', discHeight: 'Height of the disc space',
  discGasMl: 'Gas in the disc space', discCalciumMl: 'Calcium in the disc space', sagittalOffsetMm: 'Offset to the front', coronalOffsetMm: 'Offset to the left', endplateUnclear: 'Endplates that do not show',
  anteriorMm: 'Height in front', middleMm: 'Height in the middle', posteriorMm: 'Height at the back', sagittalDegrees: 'Angle from the side', coronalDegrees: 'Angle from the front',
  maxMm: 'Largest diameter', equivalentMm: 'Diameter of a circle of the same area', wideningRatio: 'Width against the vessel beside it', layerThicknessMm: 'Layer inside the wall', secondChannelMm2: 'Second channel',
  denseLayerHu: 'Dense part of the wall', gasMm2: 'Gas', calciumShare: 'Calcium around the wall', unclearMm: 'Length without a clear edge', calciumMm3: 'Calcium in the wall',
  bodyAreaCm2: 'Cross-section of the body', circumferenceMm: 'Circumference', anteroposteriorMm: 'Front to back', transverseMm: 'Side to side', subcutaneousFatCm2: 'Fat under the skin', visceralFatCm2: 'Fat in the belly',
  visceralToSubcutaneous: 'Belly fat against fat under the skin', intermuscularFatCm2: 'Fat between the muscles', muscleCm2: 'Muscle', muscleHu: 'Density of the muscle',
  bodyMl: 'Trunk, volume', subcutaneousFatMl: 'Fat under the skin, volume', visceralFatMl: 'Fat in the belly, volume', weight: 'Weight', height: 'Height', bodyMassIndex: 'Body mass index',
  openingWidthMm: 'Width of the opening', openingLengthMm: 'Length of the opening', openingAreaCm2: 'Area of the opening', protrusionMl: 'Volume beyond the wall', protrusionHeightMm: 'Height beyond the wall',
  sacWidthMm: 'Width beyond the wall', sacLengthMm: 'Length beyond the wall', neckToSacRatio: 'Opening over the width beyond it', excessOverOtherSideMl: 'Volume above that of the other side',
  aboveDiaphragmMm: 'Height above the diaphragm', hiatusWidthMm: 'Width of the opening of the diaphragm', midlineWidthMm: 'Largest distance between the rectus muscles',
  separationWidthMm: 'Largest distance between the rectus muscles', separationLengthMm: 'Height of the part above the reference',
  calibreMm: 'Calibre', calibreRatio: 'Wide over narrow side', widerSideMm: 'Calibre of the wide side', narrowerSideMm: 'Calibre of the narrow side', count: 'Number', widestLevelMm: 'Width of the widest level',
  volumeMl: 'Volume', largestMm: 'Largest extent', wallThicknessMm: 'Thickness of the wall', fatHu: 'Density of the fat around it', fatElsewhereHu: 'Density of the fat elsewhere', fatRiseHu: 'Difference of the two densities',
  largestDiameterMm: 'Largest outer diameter', appendixLengthMm: 'Length that was followed', fatDifferenceHu: 'Fat around it less fat elsewhere', longestMm: 'Longest extent', volumeMm3: 'Volume', meanHu: 'Mean density', maxHu: 'Highest density', distanceToBoneMm: 'Distance to the bone',
};
/** What the server calls a measurement, in words. */
export const measurementText = (name) => WORDS[name] ?? name;
