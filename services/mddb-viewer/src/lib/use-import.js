import { useState } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import { batchesOf, pickDicom } from './dicom-files';
import { mergedAnswer, summaryOf } from './import-summary';
import { whenFree } from './when-free';

const NOTHING = 'None of the chosen files is a DICOM file or a ZIP with DICOM files. Unpack a ZIP that lies inside another ZIP first.';

/** The server takes files it does not recognise for documents and then names fields nobody could fill in here. */
const isUnrecognised = ({ status, message }) => status === 400 && message.includes('missing required fields');

const OTHER_PATIENT = 'This study is already stored under another patient ID. Add it with that ID, or have it removed there first.';
const isOfAnother = ({ status, message }) => status === 409 && message.includes('another subject');

async function send(ask, signal) {
  try {
    return await whenFree(ask, signal);
  } catch (error) {
    if (isUnrecognised(error)) throw new Error(NOTHING, { cause: error });
    if (isOfAnother(error)) throw new Error(OTHER_PATIENT, { cause: error });
    throw error;
  }
}

/**
 * Imports the files of a study: `start({ collection, subjectId, bodyPart,
 * files })` sends them in as many requests as they need. `progress` is
 * `{ share }` of what is sent, and `share` is 1 while the server reads it;
 * `summary` is what was stored (see summaryOf).
 */
export function useImport() {
  const { data: summary, busy, error, run, cancel } = useLatest();
  const [progress, setProgress] = useState({ share: 0 });
  const start = ({ files: chosen, ...target }) => run(async (signal) => {
    setProgress({ share: 0 });
    const { files, skipped } = await pickDicom(chosen);
    if (files.length === 0) throw new Error(NOTHING);
    const batches = batchesOf(files);
    const answers = [];
    for (const [i, batch] of batches.entries()) {
      answers.push(await send(() => mddbClient.importDicom({ ...target, files: batch }, {
        signal, onProgress: (share) => !signal.aborted && setProgress({ share: (i + share) / batches.length }),
      }), signal));
    }
    return { ...summaryOf(mergedAnswer(answers)), skipped };
  });
  return { summary, busy, error, progress, start, cancel };
}
