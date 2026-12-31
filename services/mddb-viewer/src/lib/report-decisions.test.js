// Who decided about a finding or a place, as the report of the server says it.
import { expect, test } from 'vitest';
import { analysisSections, placeDecisions, reportedFindings } from './report';

test('a decision names who made it and when, as far as the report says', () => {
  expect(placeDecisions([
    { place: 'L3, height in front.', status: 'confirmed', decidedAt: '2025-07-10T08:00:00Z', decidedBy: 'ann' }, { place: 'Midline', status: 'rejected' }, { place: 'Groin', status: 'confirmed', decidedBy: 'ben' },
  ])).toEqual(['L3, height in front: confirmed by a clinician. Decided by ann on 2025-07-10.', 'Midline: rejected by a clinician.', 'Groin: confirmed by a clinician. Decided by ben.']);
  expect(analysisSections({ wall: { notes: ['A note.'], decisions: [{ place: 'Midline', status: 'rejected' }] } })).toEqual([{ title: 'Abdominal wall', measures: [], notes: ['A note.', 'Midline: rejected by a clinician.'] }]);
  const findings = { confirmed: [{ id: 'F1', meaning: 'dense focus', measures: [], decidedAt: '2025-07-10T08:00:00Z' }], unconfirmed: [], rejected: [], seenBeforeOnly: [] };
  expect(reportedFindings(findings)[0].notes).toEqual(['Decided on 2025-07-10.']);
});
