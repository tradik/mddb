/** A page with nothing but a sentence or two, for when there is nothing to show. */
export default function Message({ title, children }) {
  return (
    <main className="flex min-h-screen items-center justify-center bg-surface-muted p-4">
      <div className="w-full max-w-md rounded-lg bg-surface p-8 shadow-lg">
        <h1 className="mb-3 text-xl font-bold text-fg">{title}</h1>
        <div className="space-y-3 text-sm text-fg-muted">{children}</div>
      </div>
    </main>
  );
}
