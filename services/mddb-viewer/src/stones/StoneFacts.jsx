import { CHANGE_HEADS, HISTORY_HEADS, factorRows, historyChanges, historyRows, measureNotes, measureRows, positionTexts, rayRows, skinText } from '../lib/stone-facts';
import Table from '../ui/Table';

const Sentences = ({ texts }) => <div className="mt-1 space-y-0.5 text-xs text-ink-soft">{texts.map((text) => <p key={text}>{text}</p>)}</div>;

/** The focus on every date, and what changed between those that measured it. */
function StoneHistory({ history }) {
  return (
    <>
      <div className="overflow-x-auto"><Table caption="The focus on every date" heads={HISTORY_HEADS} rows={historyRows(history)} /></div>
      {historyChanges(history).map(({ id, title, rows }) => <div key={id} className="overflow-x-auto"><Table caption={title} heads={CHANGE_HEADS} rows={rows} /></div>)}
    </>
  );
}

/** What was measured of a focus as a possible stone, without the published estimates. A way to the skin through bone says so in words. */
export default function StoneFacts({ facts, history }) {
  const rays = rayRows(facts).map(({ id, name, value, passes, bone }) => ({ id, cells: [name, value, passes], note: bone && <span className="font-semibold text-warn">{bone}</span> }));
  return (
    <div className="space-y-4">
      <div className="overflow-x-auto"><Table caption="Size and density" heads={['Measure', 'Value', 'Error from']} rows={measureRows(facts).map(({ name, value, from }) => ({ id: name, cells: [name, value, from] }))} /><Sentences texts={measureNotes(facts)} /></div>
      <div className="overflow-x-auto"><Table caption="From the skin to the focus" heads={['Way', 'Length', 'Passes']} rows={rays} /><Sentences texts={[skinText(facts)]} /></div>
      <div><h4 className="text-sm font-semibold">Place in the kidney</h4><Sentences texts={positionTexts(facts)} /></div>
      <div className="overflow-x-auto"><Table caption="Planning factors" heads={['Factor', 'Value', 'Mark', 'The value is']} rows={factorRows(facts)} /></div>
      {history?.dates.length > 1 && <StoneHistory history={history} />}
      <p className="border-l-2 border-line pl-2 text-xs">{facts.statement}</p>
    </div>
  );
}
