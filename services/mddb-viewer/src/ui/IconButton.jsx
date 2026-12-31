import { icon as iconProps, iconButton } from './styles';

const PLACES = {
  bottom: 'left-1/2 top-full mt-1.5 -translate-x-1/2',
  left: 'right-full top-1/2 mr-1.5 -translate-y-1/2',
  end: 'right-0 top-full mt-1.5',
};

/**
 * A button that shows an icon only. Its name is read out and shown beside it
 * on hover and focus, with the key that does the same.
 */
export default function IconButton({ icon: Icon, label, hint, shortcut, place = 'bottom', className = '', ...rest }) {
  return (
    <button type="button" aria-label={label} aria-keyshortcuts={shortcut} className={`group ${iconButton} ${className}`} {...rest}>
      <Icon {...iconProps} />
      <span aria-hidden="true" className={`pointer-events-none absolute z-40 hidden w-max max-w-64 rounded-sm border border-edge bg-lifted px-2 py-1 text-left text-xs font-normal text-ink shadow-lg group-hover:block group-focus-visible:block ${PLACES[place]}`}>
        {label}{shortcut && <kbd className="ml-2 font-mono text-mark">{shortcut}</kbd>}
        {hint && <span className="block text-ink-soft">{hint}</span>}
      </span>
    </button>
  );
}
