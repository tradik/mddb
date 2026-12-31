import AreasSection from './AreasSection';
import ChangesSection from './ChangesSection';
import EntriesSection from './EntriesSection';

/** Everything to look at: areas inside the organs, the changes between the dates, and what clinicians entered. */
export default function ReviewTab(props) {
  return (
    <div className="space-y-5 text-sm">
      <AreasSection {...props} />
      <ChangesSection {...props} />
      <EntriesSection {...props} />
    </div>
  );
}
