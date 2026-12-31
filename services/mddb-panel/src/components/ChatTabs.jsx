import TabList from './TabList';

// #404: the Chat page's tabs — scenarios, skills and (#406) the log.
const chatTabs = [
  { id: 'scenarios', label: 'Scenarios' },
  { id: 'skills', label: 'Skills' },
  { id: 'log', label: 'Log' }, // #406
];

export default function ChatTabs({ tab, onChange }) {
  return <TabList label="Chat" prefix="chat" tabs={chatTabs} tab={tab} onChange={onChange} />;
}
