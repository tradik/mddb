import { useRef } from 'react';

/**
 * An ARIA tab list: the selected tab is the one in the tab order, the arrow
 * keys, Home and End move between tabs, and each tab names the panel it
 * controls, `<prefix>-panel-<id>`. `tabs` is `[{ id, label }]`.
 */
export default function TabList({ label, prefix, tabs, tab, onChange, className = 'mb-4' }) {
  const refs = useRef({});
  const onKeyDown = (e, index) => {
    const moves = { ArrowRight: index + 1, ArrowLeft: index - 1, Home: 0, End: tabs.length - 1 };
    if (!(e.key in moves)) return;
    e.preventDefault();
    const next = tabs[(moves[e.key] + tabs.length) % tabs.length];
    onChange(next.id);
    refs.current[next.id].focus();
  };
  return (
    <div role="tablist" aria-label={label} className={`flex flex-wrap gap-0.5 border-b border-line-strong ${className}`}>
      {tabs.map((t, i) => (
        <button
          key={t.id}
          ref={(el) => { refs.current[t.id] = el; }}
          type="button"
          role="tab"
          id={`${prefix}-tab-${t.id}`}
          aria-selected={tab === t.id}
          aria-controls={`${prefix}-panel-${t.id}`}
          tabIndex={tab === t.id ? 0 : -1}
          onClick={() => onChange(t.id)}
          onKeyDown={(e) => onKeyDown(e, i)}
          className={`-mb-px border-b-2 px-2.5 py-2 text-sm font-medium focus:outline-none focus:ring-2 focus:ring-focus ${tab === t.id ? 'border-primary-700 text-accent-strong' : 'border-transparent text-fg-muted hover:text-fg'}`}
        >
          {t.label}
        </button>
      ))}
    </div>
  );
}
