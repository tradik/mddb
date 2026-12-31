import mddbClient from '@panel/lib/mddb-client';
import ExportServer from '../ui/ExportServer';

/** The report of the server about a study, for a language model or a program. */
export default function ExportReport({ request }) {
  return (
    <ExportServer id={JSON.stringify(request)} name="report" title="Report as text" identity="Include patient ID, keys and dates" warning="The text now tells whose study this is."
      text={(options, init) => mddbClient.getDicomReportText({ ...request, ...options }, init)} json={(options, init) => mddbClient.getDicomReport({ ...request, ...options }, init)} />
  );
}
