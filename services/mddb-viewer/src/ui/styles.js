/** Class names the controls of the app share; README.md describes the palette. */
export const focusRing = 'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mark';
export const button = `inline-flex min-h-8 items-center justify-center gap-2 rounded-sm border border-edge bg-raised px-3 py-1 text-sm font-medium text-ink hover:border-ink-soft hover:bg-lifted disabled:border-line disabled:text-ink-faint disabled:hover:bg-raised aria-pressed:border-mark aria-pressed:text-mark ${focusRing}`;
export const primary = `inline-flex min-h-9 items-center justify-center gap-2 rounded-sm bg-mark px-4 py-1.5 text-sm font-semibold text-black hover:bg-mark-strong disabled:bg-lifted disabled:text-ink-soft ${focusRing}`;
export const iconButton = `relative inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-sm text-ink-soft hover:bg-lifted hover:text-ink disabled:text-ink-faint disabled:hover:bg-transparent aria-pressed:bg-mark aria-pressed:text-black ${focusRing}`;
export const field = `min-h-9 w-full rounded-sm border border-edge bg-black px-2.5 text-sm text-ink placeholder:text-ink-faint ${focusRing}`;
export const label = 'mb-1 block text-xs font-medium text-ink-soft';
export const heading = 'text-xs font-semibold tracking-wide text-ink-soft';
export const icon = { className: 'h-4 w-4 shrink-0', 'aria-hidden': true };
