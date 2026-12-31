/** The mark of the app: three crossing image planes. */
export default function Brand({ className = 'h-6 w-6' }) {
  return (
    <svg viewBox="0 0 24 24" className={className} aria-hidden="true" fill="none" strokeWidth="1.6" strokeLinejoin="round">
      <path d="M2.5 14.5 12 18.5l9.5-4L12 10.5Z" className="stroke-mark" />
      <path d="M12 3v15.500" className="stroke-ink-soft" />
      <path d="M12 3 4.500 6v11.500M12 3l7.500 3v11.500" className="stroke-ink-soft" />
    </svg>
  );
}
