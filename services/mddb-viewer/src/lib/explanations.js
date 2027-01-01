/**
 * Explanations of the results for the patient. A language model drafts one
 * from the measurements, and only the text a clinician approved is for the
 * patient.
 */
import { writtenAt } from '@panel/lib/dicom-description';

const LANGUAGES = ['ar', 'cs', 'da', 'de', 'el', 'en', 'es', 'fi', 'fr', 'he', 'hi', 'hu', 'it', 'ja', 'ko', 'nl', 'no', 'pl', 'pt', 'ro', 'ru', 'sk', 'sv', 'tr', 'uk', 'vi', 'zh'];

/** How hard the text may be to read. */
export const LEVELS = [
  { id: 'simple', label: 'Simple: very easy words and short sentences' },
  { id: 'standard', label: 'Everyday: for an adult without medical knowledge' },
];

/** The name of a language in the language itself, or its code. */
export const languageName = (code) => new Intl.DisplayNames([code, 'en'], { type: 'language' }).of(code) ?? code;

/** The language of the browser, without its region. */
export const ownLanguage = () => navigator.language.split('-')[0];

/** The codes to choose from, that of the browser among them, by name. */
export const languageCodes = () => [...new Set([...LANGUAGES, ownLanguage()])].toSorted((a, b) => languageName(a).localeCompare(languageName(b)));

export const isApproved = ({ status }) => status === 'approved';
/** A text of the model. An approved one is stored beside it, with its key in `draftKey`. */
export const isDraft = ({ draftKey }) => !draftKey;
/** An approved text that somebody changed in the store afterwards counts as approved by nobody. */
export const isAltered = ({ status, draftKey }) => status === 'altered' && Boolean(draftKey);

export const approvalText = ({ approvedBy, approvedAt }) => `Approved by ${approvedBy}, ${writtenAt(approvedAt)}`;
export const draftText = ({ createdAt }) => `Drafted ${writtenAt(createdAt)}`;

/** What an approved explanation says on paper, for the clipboard. */
export const patientText = (explanation) => [explanation.text, explanation.disclaimer, `${approvalText(explanation)}.`].join('\n\n');
