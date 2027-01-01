/**
 * Results of other examinations, as a clinician enters them. The lists hold
 * the words the server knows; other names and units are kept as typed. Values,
 * ranges and marks are those of the laboratory: nothing here judges a value.
 */
export const EXAMINATIONS = {
  blood: 'Blood', urine: 'Urine', urine24h: 'Urine of 24 hours', stoneComposition: 'Composition of a stone', histology: 'Histology', ultrasound: 'Ultrasound', xray: 'X-ray', mri: 'MRI',
  densitometry: 'Bone densitometry', endoscopy: 'Endoscopy', ecg: 'ECG', echocardiography: 'Echocardiography', other: 'Another examination',
};
export const TESTS = {
  creatinine: 'Creatinine', egfr: 'eGFR', urea: 'Urea', uricAcid: 'Uric acid', calcium: 'Calcium', phosphate: 'Phosphate', magnesium: 'Magnesium', sodium: 'Sodium', potassium: 'Potassium',
  parathyroidHormone: 'Parathyroid hormone', vitaminD: 'Vitamin D', crp: 'CRP', leukocytes: 'Leukocytes', haemoglobin: 'Haemoglobin', glucose: 'Glucose', bilirubin: 'Bilirubin', alt: 'ALT', ast: 'AST', psa: 'PSA',
  urinePh: 'Urine pH', urineVolume: 'Urine volume', urineCalcium: 'Calcium in urine', urineOxalate: 'Oxalate in urine', urineCitrate: 'Citrate in urine', urineUricAcid: 'Uric acid in urine', urineSodium: 'Sodium in urine',
  stoneAnalysis: 'Stone analysis', other: 'Another test',
};
/** The names an item of a result can have in a de-identified export; any other is replaced there. */
export const ITEM_NAMES = {
  ...TESTS, citrate: 'Citrate', oxalate: 'Oxalate', cystine: 'Cystine', volume: 'Volume', ph: 'pH', density: 'Density', erythrocytes: 'Erythrocytes', platelets: 'Platelets', hba1c: 'HbA1c',
  calciumOxalate: 'Calcium oxalate', calciumOxalateMonohydrate: 'Calcium oxalate monohydrate', calciumOxalateDihydrate: 'Calcium oxalate dihydrate', calciumPhosphate: 'Calcium phosphate', struvite: 'Struvite',
  boneMineralDensity: 'Bone mineral density', tScore: 'T-score', zScore: 'Z-score', ejectionFraction: 'Ejection fraction', heartRate: 'Heart rate', size: 'Size', length: 'Length', width: 'Width',
};
/** The server calls a value without a unit "1". */
const NO_UNIT = '1';
export const UNITS = Object.fromEntries([
  'mg/dL', 'g/dL', 'g/L', 'mg/L', 'µg/L', 'ng/L', 'ng/mL', 'pg/mL', 'mmol/L', 'µmol/L', 'nmol/L', 'pmol/L', 'mEq/L', 'U/L', 'IU/L', '10^9/L', 'mL/min', 'mL/min/1.73m2',
  'mg/24h', 'g/24h', 'mmol/24h', 'L/24h', 'mL/24h', '%', NO_UNIT,
].map((unit) => [unit, unit === NO_UNIT ? 'No unit' : unit]));
export const FLAGS = { low: 'Low', normal: 'Normal', high: 'High', unknown: 'Not clear' };

export const examinationText = (examination) => EXAMINATIONS[examination] ?? examination;
export const itemName = (name) => ITEM_NAMES[name] ?? name;
/** The server's word for a typed name, or the name as it is. */
export const itemId = (typed) => Object.entries(ITEM_NAMES).find(([id, label]) => [id, label].some((known) => known.toLowerCase() === typed.toLowerCase()))?.[0] ?? typed;

/** A value as it was entered, not rounded. */
export function valueText({ value, text, unit }) {
  if (value === undefined && !text) return '';
  const unitPart = unit && unit !== NO_UNIT ? ` ${unit}` : '';
  return `${value ?? text}${unitPart}`;
}
/** The range printed on the result, in its own words where they were kept. */
export function statedRange({ low, high, rangeText }) {
  if (rangeText) return rangeText;
  if (low !== undefined && high !== undefined) return `${low} to ${high}`;
  if (low !== undefined) return `from ${low}`;
  return high === undefined ? '' : `up to ${high}`;
}
const MARKS = { low: 'marked low by the laboratory', normal: 'marked normal by the laboratory', high: 'marked high by the laboratory', unknown: 'mark of the laboratory not clear' };
export const flagText = (flag) => MARKS[flag] ?? '';
/** "3.1 mmol/L, stated range 3.5 to 5.1, marked low by the laboratory" */
export function itemText(item) {
  const range = statedRange(item);
  return [valueText(item), range && `stated range ${range}`, flagText(item.flag)].filter(Boolean).join(', ');
}

/** The values of an entry: the items of a result, or the one of a laboratory value. */
export function itemsOf({ items = [], test, value, unit }) {
  return test ? [{ name: test, value, unit }, ...items] : items;
}
