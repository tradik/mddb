import Brand from '../ui/Brand';

/** A screen with nothing but a sentence or two, for when there is nothing to show. */
export default function Message({ title, children }) {
  return (
    <main className="grid min-h-dvh place-items-center bg-black p-4">
      <div className="w-full max-w-md">
        <Brand className="mb-4 h-12 w-12" />
        <h1 className="mb-3 text-xl font-semibold">{title}</h1>
        <div className="space-y-4 text-sm text-ink-soft">{children}</div>
      </div>
    </main>
  );
}
