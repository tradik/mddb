import { dicomErrorLine } from './dicom-error';
import mddbClient from './mddb-client';

/** Reads a surface file with the sign-in of the app; a refusal becomes one readable line. */
export async function fetchSurface(url, options) {
  try {
    return await mddbClient.fetchDicomSurface(url, options);
  } catch (error) {
    throw new Error(dicomErrorLine(error), { cause: error });
  }
}
