/** What a scan says about the body of the patient, where the scanner or the person who added the study noted it. */
import { changeText } from './measurement-error';

const SEXES = { F: 'female', M: 'male', O: 'other' };

/** The facts of a study, for its header: `[name, value]`. */
export function patientFacts({ patientSex, patientAgeBand, patientWeightKg, patientHeightM }) {
  return [
    ['Sex', SEXES[patientSex] ?? patientSex], ['Age band', patientAgeBand],
    ['Weight', patientWeightKg && `${patientWeightKg} kg`], ['Height', patientHeightM && `${patientHeightM} m`],
  ].filter(([, value]) => value);
}

/** The weight on the dates that have one, as a table over time, or nothing for fewer than two. */
export function bodyHistory(studies) {
  const known = studies.filter(({ patientWeightKg }) => patientWeightKg);
  if (known.length < 2) return [];
  return [{
    id: 'body weight', title: 'Body weight, as stored with the scans', sizeHead: 'Weight', densityHead: 'Height',
    rows: known.map(({ studyDate, patientWeightKg, patientHeightM }, at) => {
      const before = known[at - 1]?.patientWeightKg;
      return {
        date: studyDate, size: `${patientWeightKg} kg`, density: patientHeightM ? `${patientHeightM} m` : '–',
        change: before ? changeText(patientWeightKg - before, 'kg', { percent: ((patientWeightKg - before) / before) * 100 }) : '–',
      };
    }),
  }];
}
